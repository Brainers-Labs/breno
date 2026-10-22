// Package meetings implements PE Phase E: turning a meeting transcript (pasted,
// uploaded, or produced by the transcription pipeline from audio) into minutes —
// a summary, the decisions made, and action items with owners. The transcript is
// also ingested as a normal document so the meeting becomes searchable knowledge.
package meetings

import (
	"company-brain/api/internal/application/docattr"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"company-brain/api/internal/ai/prompts"
	aiProviders "company-brain/api/internal/ai/providers"
	"company-brain/api/internal/infrastructure/database/postgres"
	memoryDom "company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

var (
	// ErrEmptyTranscript: nothing to make minutes from.
	ErrEmptyTranscript = errors.New("a non-empty transcript is required")
	// ErrTranscriptionUnavailable: audio was supplied but no transcriber is wired.
	ErrTranscriptionUnavailable = errors.New("audio transcription is not configured on this deployment")
	// ErrMeetingNotFound: unknown meeting for this org.
	ErrMeetingNotFound = errors.New("meeting not found")
)

// transcriber turns an audio file into text. providers.Transcriber satisfies it;
// kept minimal + optional so meetings work from transcripts with no audio stack.
type transcriber interface {
	Transcribe(ctx context.Context, req aiProviders.TranscribeRequest) (aiProviders.TranscribeResponse, error)
}

// textIngestor re-ingests the transcript as a searchable document, returning
// its new document id so the caller can act on that specific document.
type textIngestor interface {
	IngestTextWithID(ctx context.Context, orgID, provider, filename, content string) (docID string, err error)
}

// docTagger sets a document's tags — used to mark ingested transcripts as
// `meeting` so they're filterable in Library, without a new metadata column.
type docTagger interface {
	UpdateTags(ctx context.Context, id string, orgID string, tags []string) error
}

// decisionRecorder records a meeting's decisions with their lineage (the
// memory engine). Optional: without it decisions stay notes in memory only.
type decisionRecorder interface {
	RecordDecision(ctx context.Context, d *memoryDom.DecisionMemory) error
}

// memoryBridger writes meeting decisions and action items to Personal Memory taxonomy.
type memoryBridger interface {
	ObserveWithEnvelope(ctx context.Context, orgID uuid.UUID, layer memoryDom.MemoryLayer, key string, val json.RawMessage, prov memoryDom.Provenance, env memoryDom.Envelope) error
}

type Service struct {
	pg          *postgres.Client
	provider    aiProviders.ModelProvider
	transcriber transcriber
	ingestor    textIngestor
	tagger      docTagger
	memEngine   memoryBridger
	// autoAnalysis starts the analysis of every meeting once it has a transcript.
	autoAnalysis bool
}

func NewService(pg *postgres.Client, provider aiProviders.ModelProvider, ingestor textIngestor) *Service {
	return &Service{pg: pg, provider: provider, ingestor: ingestor}
}

// SetTranscriber wires audio transcription (optional).
func (s *Service) SetTranscriber(t transcriber) { s.transcriber = t }

// SetDocTagger wires the `meeting` auto-tag onto ingested transcripts (optional).
func (s *Service) SetDocTagger(t docTagger) { s.tagger = t }

// SetMemoryEngine wires the personal memory taxonomy bridge (optional).
func (s *Service) SetMemoryEngine(eng memoryBridger) { s.memEngine = eng }

type ActionItem struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Owner  string `json:"owner,omitempty"`
	Status string `json:"status"`
}

type Meeting struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	Summary     string       `json:"summary"`
	Decisions   []string     `json:"decisions"`
	ActionItems []ActionItem `json:"action_items,omitempty"`
	OpenItems   int          `json:"open_items"`
	Transcript  string       `json:"transcript,omitempty"`
	CreatedAt   time.Time    `json:"created_at"`
	// Status is processing (still being transcribed), ready or failed.
	Status string `json:"status"`
	// Error says why the meeting failed, or why its minutes are empty.
	Error string `json:"error,omitempty"`
	// HeldOn is the day the meeting took place (YYYY-MM-DD).
	HeldOn string `json:"held_on"`
}

// minutes is the LLM's structured extraction.
type minutes struct {
	Summary     string   `json:"summary"`
	Decisions   []string `json:"decisions"`
	ActionItems []struct {
		Text  string `json:"text"`
		Owner string `json:"owner"`
	} `json:"action_items"`
}

// CreateFromAudio transcribes an audio file, then builds minutes from the text.
func (s *Service) CreateFromAudio(ctx context.Context, orgID, userID uuid.UUID, title, filePath string) (*Meeting, error) {
	if s.transcriber == nil {
		return nil, ErrTranscriptionUnavailable
	}
	resp, err := s.transcriber.Transcribe(ctx, aiProviders.TranscribeRequest{FilePath: filePath})
	if err != nil {
		return nil, fmt.Errorf("transcription failed: %w", err)
	}
	return s.CreateFromTranscript(ctx, orgID, userID, title, resp.Text)
}

// CreateFromTranscript is the core path: extract minutes and persist them.
func (s *Service) CreateFromTranscript(ctx context.Context, orgID, userID uuid.UUID, title, transcript string) (*Meeting, error) {
	transcript = strings.TrimSpace(transcript)
	if transcript == "" {
		return nil, ErrEmptyTranscript
	}
	if strings.TrimSpace(title) == "" {
		title = "Meeting on " + time.Now().Format("Jan 2, 2006")
	}

	return s.finish(ctx, orgID, userID, uuid.Nil, title, transcript)
}

// finish extracts the minutes and saves the meeting: as a new row, or into the
// placeholder row `existing` that a recording's upload created.
func (s *Service) finish(ctx context.Context, orgID, userID, existing uuid.UUID, title, transcript string) (*Meeting, error) {
	minutesNote := ""
	m, err := s.extract(ctx, title, transcript)
	if err != nil {
		// Extraction failed (no model, an outage, no credit) - still save the
		// meeting with the transcript so nothing is lost, and say so on the
		// meeting instead of leaving a silently empty summary.
		m = &minutes{Summary: ""}
		minutesNote = describeErr(err)
		slog.Warn("meeting minutes could not be generated", "org_id", orgID, "error", err)
	}

	tx, err := s.pg.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	decisionsJSON, _ := json.Marshal(m.Decisions)
	if m.Decisions == nil {
		decisionsJSON = []byte("[]")
	}

	var meetingID uuid.UUID
	var createdAt time.Time
	if existing != uuid.Nil {
		if err := tx.QueryRow(ctx, `
			UPDATE meetings SET transcript = $3, summary = $4, decisions = $5, status = 'ready', error = NULLIF($6, '')
			WHERE id = $1 AND org_id = $2
			RETURNING id, created_at`,
			existing, orgID, transcript, m.Summary, decisionsJSON, minutesNote,
		).Scan(&meetingID, &createdAt); err != nil {
			return nil, fmt.Errorf("failed to save meeting: %w", err)
		}
	} else if err := tx.QueryRow(ctx, `
		INSERT INTO meetings (org_id, title, transcript, summary, decisions, created_by, error)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''))
		RETURNING id, created_at`,
		orgID, title, transcript, m.Summary, decisionsJSON, userID, minutesNote,
	).Scan(&meetingID, &createdAt); err != nil {
		return nil, fmt.Errorf("failed to save meeting: %w", err)
	}

	items := make([]ActionItem, 0, len(m.ActionItems))
	for _, ai := range m.ActionItems {
		text := strings.TrimSpace(ai.Text)
		if text == "" {
			continue
		}
		var itemID uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO meeting_action_items (meeting_id, org_id, text, owner)
			VALUES ($1, $2, $3, $4) RETURNING id`,
			meetingID, orgID, text, strings.TrimSpace(ai.Owner)).Scan(&itemID); err != nil {
			return nil, err
		}
		items = append(items, ActionItem{ID: itemID.String(), Text: text, Owner: strings.TrimSpace(ai.Owner), Status: "open"})
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	// Best-effort: ingest the transcript as a searchable document so the meeting
	// joins the knowledge base, tagged `meeting` so it's filterable in Library.
	// A failure here never fails the meeting itself.
	if s.ingestor != nil {
		// The person who added the meeting owns its transcript item; a Zoom
		// webhook has no user (uuid.Nil → no owner).
		ictx := docattr.WithSourceType(docattr.WithCreator(ctx, userID.String()), docattr.SourceMeeting)
		docID, err := s.ingestor.IngestTextWithID(ictx, orgID.String(), "meeting", title+".md", transcript)
		if err != nil {
			// Logged, not swallowed: a transcript that never reaches the
			// knowledge base is invisible to search, so the failure must be
			// findable even though the meeting itself still saves.
			slog.Warn("meeting transcript ingest failed", "meeting_id", meetingID, "org_id", orgID, "error", err)
		} else if docID != "" && s.tagger != nil {
			_ = s.tagger.UpdateTags(ctx, docID, orgID.String(), []string{"meeting"})
		}
	}

	// Bridge into Personal Memory taxonomy (P2):
	// 1. Decisions -> what_happened
	// 2. Action items -> what_i_promised
	if s.memEngine != nil {
		for i, dec := range m.Decisions {
			decTrimmed := strings.TrimSpace(dec)
			if decTrimmed == "" {
				continue
			}
			decVal, _ := json.Marshal(map[string]interface{}{
				"meeting_id":    meetingID.String(),
				"meeting_title": title,
				"decision":      decTrimmed,
				"created_at":    createdAt,
			})
			_ = s.memEngine.ObserveWithEnvelope(
				ctx, orgID, memoryDom.LayerLongTerm,
				fmt.Sprintf("meeting:decision:%s:%d", meetingID.String(), i),
				json.RawMessage(decVal),
				memoryDom.Provenance{CreatedBy: userID, Reason: "meeting_decision"},
				memoryDom.Envelope{
					WorkspaceID: orgID,
					Sensitivity: "internal",
					Scope:       "organization",
					Category:    memoryDom.CategoryWhatHappened,
				},
			)
			// Decision lineage (docs 07 §2): the decision, when it was made
			// and the meeting it came from, so "why did we…" can be traced.
			if rec, ok := s.memEngine.(decisionRecorder); ok {
				name := decTrimmed
				if len([]rune(name)) > 200 {
					name = string([]rune(name)[:200]) + "…"
				}
				_ = rec.RecordDecision(ctx, &memoryDom.DecisionMemory{
					ID: uuid.New(), OrgID: orgID, DecisionName: name, DecidedBy: userID,
					Description:  fmt.Sprintf("Decided in the meeting “%s”", title),
					EvidenceRefs: []string{"meeting:" + meetingID.String()},
					DecidedAt:    createdAt, CreatedAt: time.Now(), UpdatedAt: time.Now(),
					Status: "active", SourceType: "meeting", SourceID: meetingID.String(),
				})
			}
		}

		for _, item := range items {
			aiVal, _ := json.Marshal(map[string]interface{}{
				"id":            item.ID,
				"text":          item.Text,
				"owner":         item.Owner,
				"meeting_id":    meetingID.String(),
				"meeting_title": title,
				"status":        "pending",
				"created_at":    createdAt,
			})
			_ = s.memEngine.ObserveWithEnvelope(
				ctx, orgID, memoryDom.LayerLongTerm,
				fmt.Sprintf("commitment:%s", item.ID),
				json.RawMessage(aiVal),
				memoryDom.Provenance{CreatedBy: userID, Reason: "action_item"},
				memoryDom.Envelope{
					WorkspaceID: orgID,
					OwnerID:     &userID,
					Sensitivity: "internal",
					Scope:       memoryDom.ScopePrivate,
					Category:    memoryDom.CategoryWhatIPromised,
				},
			)
		}
	}

	// Post-Meeting Alert into notifications inbox
	notifMsg := fmt.Sprintf("Meeting recap ready with %d decisions recorded and %d action items.", len(m.Decisions), len(items))
	_, _ = s.pg.Pool.Exec(ctx, `
		INSERT INTO notifications (user_id, title, message)
		VALUES ($1, $2, $3)`,
		userID, "Meeting Recap: "+title, notifMsg)

	if s.autoAnalysis {
		// Analysed in the background; a failure is visible on the analysis page.
		if _, err := s.StartAnalysis(ctx, orgID, meetingID); err != nil {
			slog.Warn("meeting analysis could not be started", "meeting_id", meetingID, "error", err)
		}
	}

	return &Meeting{
		ID:          meetingID.String(),
		Title:       title,
		Summary:     m.Summary,
		Decisions:   m.Decisions,
		ActionItems: items,
		CreatedAt:   createdAt,
		Status:      "ready",
		Error:       minutesNote,
		HeldOn:      createdAt.Format("2006-01-02"),
	}, nil
}

// extract runs the LLM minutes prompt and parses its JSON.
func (s *Service) extract(ctx context.Context, title, transcript string) (*minutes, error) {
	if s.provider == nil {
		return nil, errors.New("no model provider configured")
	}
	p := prompts.BuildMinutesPrompt(title, transcript)
	resp, err := s.provider.Generate(ctx, aiProviders.GenerateRequest{
		SystemPrompt: p.System,
		UserPrompt:   p.User,
		MaxTokens:    2000,
		Temperature:  0.2,
		JSONMode:     true,
	})
	if err != nil {
		return nil, err
	}
	var m minutes
	if err := json.Unmarshal([]byte(stripJSONFences(resp.Content)), &m); err != nil {
		return nil, fmt.Errorf("could not parse minutes JSON: %w", err)
	}
	return &m, nil
}

// interruptedIfStale reports a meeting still "processing" long after any
// background work could be running (the server restarted under it) as failed,
// so the page never shows a spinner that will not finish.
func interruptedIfStale(m *Meeting) {
	if m.Status == "processing" && time.Since(m.CreatedAt) > backgroundTimeout+10*time.Minute {
		m.Status, m.Error = "failed", "Processing was interrupted. Add the meeting again."
	}
}

// stripJSONFences removes ```json ... ``` wrappers some models add despite the
// JSON-mode request, so parsing doesn't fail on an otherwise-valid body.
func stripJSONFences(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	return strings.TrimSpace(s)
}

// ListMeetings returns the org's meetings (no transcript body).
func (s *Service) ListMeetings(ctx context.Context, orgID uuid.UUID) ([]Meeting, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT m.id, m.title, m.summary, m.decisions, m.created_at,
		       m.status, COALESCE(m.error, ''), COALESCE(to_char(m.held_on, 'YYYY-MM-DD'), to_char(m.created_at, 'YYYY-MM-DD')),
		       COUNT(a.id) FILTER (WHERE a.status = 'open') AS open_items
		FROM meetings m
		LEFT JOIN meeting_action_items a ON a.meeting_id = m.id
		WHERE m.org_id = $1
		GROUP BY m.id
		ORDER BY m.created_at DESC`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Meeting, 0)
	for rows.Next() {
		var m Meeting
		var decisionsJSON []byte
		if err := rows.Scan(&m.ID, &m.Title, &m.Summary, &decisionsJSON, &m.CreatedAt, &m.Status, &m.Error, &m.HeldOn, &m.OpenItems); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(decisionsJSON, &m.Decisions)
		interruptedIfStale(&m)
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetMeeting returns one meeting with its action items and transcript.
func (s *Service) GetMeeting(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*Meeting, error) {
	var m Meeting
	var decisionsJSON []byte
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT id, title, summary, decisions, transcript, created_at,
		       status, COALESCE(error, ''), COALESCE(to_char(held_on, 'YYYY-MM-DD'), to_char(created_at, 'YYYY-MM-DD'))
		FROM meetings WHERE id = $1 AND org_id = $2`, id, orgID).
		Scan(&m.ID, &m.Title, &m.Summary, &decisionsJSON, &m.Transcript, &m.CreatedAt, &m.Status, &m.Error, &m.HeldOn)
	if err != nil {
		return nil, ErrMeetingNotFound
	}
	_ = json.Unmarshal(decisionsJSON, &m.Decisions)
	interruptedIfStale(&m)

	// Id breaks the tie: the items of one meeting are inserted in a single
	// transaction, so `created_at` (CURRENT_TIMESTAMP, i.e. transaction time)
	// is identical for every one of them, and a sort on it alone is free to
	// reorder them between reads — a status update moving a row's heap tuple
	// is enough to flip it. Without the tie-break the same meeting's list
	// comes back in a different order each time it is read.
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT id, text, owner, status FROM meeting_action_items
		WHERE meeting_id = $1 ORDER BY created_at, id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m.ActionItems = make([]ActionItem, 0)
	for rows.Next() {
		var a ActionItem
		var owner *string
		if err := rows.Scan(&a.ID, &a.Text, &owner, &a.Status); err != nil {
			return nil, err
		}
		if owner != nil {
			a.Owner = *owner
		}
		m.ActionItems = append(m.ActionItems, a)
	}
	return &m, nil
}

// SetActionItemStatus toggles an action item open/done, org-scoped.
func (s *Service) SetActionItemStatus(ctx context.Context, orgID, itemID uuid.UUID, status string) error {
	if status != "open" && status != "done" {
		return errors.New("status must be open or done")
	}
	ct, err := s.pg.Pool.Exec(ctx, `
		UPDATE meeting_action_items SET status = $1
		WHERE id = $2 AND org_id = $3`, status, itemID, orgID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrMeetingNotFound
	}
	return nil
}
