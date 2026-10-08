package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"company-brain/api/internal/application/docattr"
	"company-brain/api/internal/application/dto"
	"company-brain/api/internal/application/services"
	"company-brain/api/internal/application/sources"
	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/interfaces/mcp/registry"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// NoteIngestor is the ingestion pipeline (*services.DocumentIngestionService):
// validate → hash → dedupe → store → extract → queue, with ingestion billing.
type NoteIngestor interface {
	Ingest(ctx context.Context, source sources.DocumentSource) (*dto.UploadResponse, error)
}

// LinkCapturer is the link capture pipeline (*services.CaptureService).
type LinkCapturer interface {
	QueueCaptureReportingDuplicate(ctx context.Context, orgID, targetURL, depth string, tags []string) (*entities.Document, *entities.ProcessingJob, bool, error)
}

// MemberRole returns the user's role in the workspace ("" when not a member).
type MemberRole func(ctx context.Context, orgID, userID uuid.UUID) (string, error)

// Capture backs the write-scope tools. Items are created by the existing
// ingestion and capture services, owned by the token's user.
type Capture struct {
	Notes NoteIngestor
	Links LinkCapturer
	// Role refuses viewers, exactly as the REST surface does.
	Role MemberRole
}

// maxNoteChars bounds a captured note (the upload limit is 25 MB; a note
// arriving over MCP is text a model wrote, so a far smaller cap applies).
const maxNoteChars = 200000

// writer checks the session may create items: a member who is not a viewer.
func (c *Capture) writer(ctx context.Context, caller access.Caller) (uuid.UUID, uuid.UUID, error) {
	org, err1 := uuid.Parse(caller.OrgID)
	user, err2 := uuid.Parse(caller.UserID)
	if err1 != nil || err2 != nil {
		return uuid.Nil, uuid.Nil, fmt.Errorf("capturing needs a signed-in member")
	}
	if c.Role != nil {
		role, err := c.Role(ctx, org, user)
		if err != nil {
			return uuid.Nil, uuid.Nil, fmt.Errorf("could not verify workspace membership")
		}
		switch strings.ToLower(role) {
		case "":
			return uuid.Nil, uuid.Nil, fmt.Errorf("the token's owner is no longer a member of this workspace")
		case "viewer":
			return uuid.Nil, uuid.Nil, fmt.Errorf("viewers can't add knowledge to this workspace")
		}
	}
	return org, user, nil
}

// attributed pins the owner, visibility and source type for the new item.
func attributed(ctx context.Context, user uuid.UUID, visibility, sourceType string) (context.Context, string, error) {
	vis, ok := docattr.NormalizeVisibility(visibility)
	if !ok {
		return ctx, "", fmt.Errorf("visibility must be \"workspace\" or \"private\"")
	}
	ctx = docattr.WithCreator(ctx, user.String())
	ctx = docattr.WithVisibility(ctx, vis)
	if sourceType != "" {
		ctx = docattr.WithSourceType(ctx, sourceType)
	}
	return ctx, vis, nil
}

func argTags(args map[string]interface{}) []string {
	var out []string
	if raw, ok := args["tags"].([]interface{}); ok {
		for _, v := range raw {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
	}
	return out
}

// noteFilename makes a safe .md filename from a title (the title becomes
// the item's name).
func noteFilename(title string) string {
	r := strings.NewReplacer("/", "-", "\\", "-", "\x00", "", "\n", " ", "\r", " ")
	t := strings.TrimSpace(r.Replace(title))
	if utf8.RuneCountInString(t) > 120 {
		t = string([]rune(t)[:120])
	}
	if t == "" {
		t = "Note"
	}
	return t + ".md"
}

var visibilityProp = map[string]interface{}{"type": "string", "enum": []string{"workspace", "private"},
	"description": "workspace (default): readable by the workspace under its normal rules; private: only the token's owner"}

func registerCaptureTools(r *registry.ToolRegistry, deps KnowledgeDeps) {
	c := deps.Capture
	if c.Notes != nil {
		r.Register(registry.Tool{
			Name:  "capture_note",
			Title: "Save a note",
			Description: "Save a note (Markdown or plain text) into the workspace's knowledge, owned by the token's owner. " +
				"Returns {id,status,duplicate,url}; duplicate=true means identical content was already saved and that existing item is returned.",
			InputSchema: schema([]string{"title", "content"}, map[string]interface{}{
				"title":      map[string]interface{}{"type": "string", "description": "The note's title"},
				"content":    map[string]interface{}{"type": "string", "description": "The note body (Markdown)"},
				"visibility": visibilityProp,
			}),
			Annotations: &registry.ToolAnnotations{Title: "Save a note"},
			Handler: func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
				caller, err := mcpCaller(ctx, deps)
				if err != nil {
					return nil, err
				}
				org, user, err := c.writer(ctx, caller)
				if err != nil {
					return nil, err
				}
				title, content := argString(args, "title"), argString(args, "content")
				if title == "" || content == "" {
					return nil, fmt.Errorf("a title and content are required")
				}
				if utf8.RuneCountInString(content) > maxNoteChars {
					return nil, fmt.Errorf("the note is too long (max %d characters) — split it into several notes", maxNoteChars)
				}
				ctx, vis, err := attributed(ctx, user, argString(args, "visibility"), docattr.SourceNote)
				if err != nil {
					return nil, err
				}
				body := content
				if !strings.HasPrefix(strings.TrimSpace(content), "#") {
					body = "# " + title + "\n\n" + content
				}
				src := sources.NewUploadSource(org.String(), noteFilename(title), "text/markdown", int64(len(body)), strings.NewReader(body))
				res, err := c.Notes.Ingest(ctx, src)
				if err != nil {
					return nil, fmt.Errorf("could not save the note: %v", err)
				}
				logCall(deps, caller, "capture_note", "document_id", res.ID, "duplicate", res.Duplicate)
				return jsonText(captureResult(deps, res.ID, res.Status, res.Duplicate, vis))
			},
		})
	}
	if c.Links != nil {
		r.Register(registry.Tool{
			Name:  "capture_url",
			Title: "Save a link",
			Description: "Save a web page, video or file link into the workspace's knowledge (Breno fetches and reads it in the background), " +
				"owned by the token's owner. Returns {id,status,duplicate,url}; duplicate=true means the link was already saved.",
			InputSchema: schema([]string{"url"}, map[string]interface{}{
				"url":        map[string]interface{}{"type": "string", "description": "The http(s) link to save"},
				"tags":       map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}, "description": "Optional tags"},
				"visibility": visibilityProp,
			}),
			Annotations: &registry.ToolAnnotations{Title: "Save a link", OpenWorldHint: true, IdempotentHint: true},
			Handler: func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
				caller, err := mcpCaller(ctx, deps)
				if err != nil {
					return nil, err
				}
				org, user, err := c.writer(ctx, caller)
				if err != nil {
					return nil, err
				}
				link := argString(args, "url")
				if link == "" {
					return nil, fmt.Errorf("a url is required")
				}
				ctx, vis, err := attributed(ctx, user, argString(args, "visibility"), "")
				if err != nil {
					return nil, err
				}
				doc, job, dup, err := c.Links.QueueCaptureReportingDuplicate(ctx, org.String(), link, "detailed", argTags(args))
				if err != nil {
					var unsupported *services.ErrUnsupportedContent
					switch {
					case errors.Is(err, services.ErrUploadLimitReached):
						return nil, fmt.Errorf("the workspace has reached its plan's monthly upload limit")
					case errors.As(err, &unsupported), errors.Is(err, services.ErrSpotifyUnresolved), errors.Is(err, services.ErrTranscriptionUnavailable):
						return nil, fmt.Errorf("Breno can't capture this link: %v", err)
					}
					return nil, fmt.Errorf("could not save the link: %v", err)
				}
				status := doc.Status
				if job != nil && job.Status != "" && status == "" {
					status = job.Status
				}
				logCall(deps, caller, "capture_url", "document_id", doc.ID, "duplicate", dup)
				return jsonText(captureResult(deps, doc.ID, status, dup, vis))
			},
		})
	}
}

func captureResult(deps KnowledgeDeps, id, status string, duplicate bool, visibility string) map[string]interface{} {
	out := map[string]interface{}{"id": id, "status": status, "duplicate": duplicate, "visibility": visibility}
	if u, ok := deps.Knowledge.(interface{ ItemURL(string) string }); ok {
		out["url"] = u.ItemURL(id)
	}
	if duplicate {
		out["message"] = "Already in your knowledge — the existing item is returned."
	} else {
		out["message"] = "Saved. Processing continues in the background; it becomes searchable once processed."
	}
	return out
}

// RowQuerier is the single-row query surface of *pgxpool.Pool.
type RowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// MemberRoleFromDB reads the user's live membership role (not cached:
// a demotion to viewer or a removal applies on the next call).
func MemberRoleFromDB(db RowQuerier) MemberRole {
	return func(ctx context.Context, orgID, userID uuid.UUID) (string, error) {
		var role *string
		err := db.QueryRow(ctx, `SELECT role FROM organization_members
			WHERE org_id = $1 AND user_id = $2 AND deleted_at IS NULL`, orgID, userID).Scan(&role)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		if role == nil {
			return "", nil
		}
		return *role, nil
	}
}
