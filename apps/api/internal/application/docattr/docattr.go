// Package docattr carries who added a knowledge item, how it was added and
// who may see it, from the entry point (HTTP handler, connector sync,
// webhook) down to the services that create the documents row
// (DocumentIngestionService.Ingest, CaptureService.queueCapture), without
// widening every ingestion signature.
//
// Every create path either has an authenticated request identity (used by
// default) or sets the creator explicitly: the browser extension (token
// identity), WhatsApp (the linked user), Zoom (no user), connector sync
// (the connection's creator, or unknown).
package docattr

import (
	"context"
	"strings"

	"company-brain/api/internal/shared/types"
	"github.com/google/uuid"
)

// Visibility values (documents.visibility).
const (
	VisibilityWorkspace = "workspace"
	VisibilityPrivate   = "private"
)

// Source types (documents.source_type).
const (
	SourceUpload    = "upload"
	SourceNote      = "note"
	SourceLink      = "link"
	SourceMeeting   = "meeting"
	SourceVoice     = "voice"
	SourcePhoto     = "photo"
	SourceImport    = "import"
	SourceConnector = "connector"
)

var sourceTypes = map[string]bool{
	SourceUpload: true, SourceNote: true, SourceLink: true, SourceMeeting: true,
	SourceVoice: true, SourcePhoto: true, SourceImport: true, SourceConnector: true,
}

// ValidSourceType reports whether s is a known source type.
func ValidSourceType(s string) bool { return sourceTypes[s] }

// NormalizeVisibility maps "" to workspace and returns ok=false for anything
// other than workspace/private.
func NormalizeVisibility(v string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", VisibilityWorkspace:
		return VisibilityWorkspace, true
	case VisibilityPrivate:
		return VisibilityPrivate, true
	}
	return "", false
}

// Attribution is what the create path records on the new document.
type Attribution struct {
	// CreatedBy is the creator's user id ("" = unknown → NULL).
	CreatedBy string
	// Visibility is workspace or private. Private without a creator is
	// downgraded to workspace (nobody could ever read it).
	Visibility string
	// SourceType is "" when the entry point did not say (the service picks
	// one from the acquisition source).
	SourceType string
}

type ctxKey struct{}

type stored struct {
	creator    *string
	visibility string
	sourceType string
}

func get(ctx context.Context) stored {
	if s, ok := ctx.Value(ctxKey{}).(stored); ok {
		return s
	}
	return stored{}
}

// WithCreator pins the creator, overriding the request identity. An empty
// or malformed id records "unknown" (NULL) — used by background paths whose
// actor is not the request user (connector sync).
func WithCreator(ctx context.Context, userID string) context.Context {
	s := get(ctx)
	id := ""
	if u, err := uuid.Parse(strings.TrimSpace(userID)); err == nil && u != uuid.Nil {
		id = u.String()
	}
	s.creator = &id
	return context.WithValue(ctx, ctxKey{}, s)
}

// WithVisibility sets the requested visibility (validated by the caller).
func WithVisibility(ctx context.Context, v string) context.Context {
	s := get(ctx)
	s.visibility = v
	return context.WithValue(ctx, ctxKey{}, s)
}

// WithSourceType sets the source type when the entry point knows it better
// than the acquisition source does (a note uploaded as Markdown, a voice
// transcript, an import).
func WithSourceType(ctx context.Context, sourceType string) context.Context {
	s := get(ctx)
	if ValidSourceType(sourceType) {
		s.sourceType = sourceType
	}
	return context.WithValue(ctx, ctxKey{}, s)
}

// From resolves the attribution for a document created under ctx: an
// explicit creator wins, else the authenticated request user.
func From(ctx context.Context) Attribution {
	s := get(ctx)
	a := Attribution{SourceType: s.sourceType}
	switch {
	case s.creator != nil:
		a.CreatedBy = *s.creator
	default:
		if rc := types.FromContext(ctx); rc != nil && rc.Identity != nil && rc.Identity.UserID != uuid.Nil {
			a.CreatedBy = rc.Identity.UserID.String()
		}
	}
	a.Visibility, _ = NormalizeVisibility(s.visibility)
	if a.Visibility == "" || a.CreatedBy == "" {
		a.Visibility = VisibilityWorkspace
	}
	return a
}

// CreatedByPtr is CreatedBy as a nullable column value.
func (a Attribution) CreatedByPtr() *string {
	if a.CreatedBy == "" {
		return nil
	}
	v := a.CreatedBy
	return &v
}

// SourceTypeOr returns the attribution's source type, or fallback.
func (a Attribution) SourceTypeOr(fallback string) string {
	if a.SourceType != "" {
		return a.SourceType
	}
	return fallback
}
