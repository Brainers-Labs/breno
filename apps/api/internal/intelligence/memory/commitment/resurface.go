package commitment

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

// Recaller is the narrow port for commitment resurface.
type Recaller interface {
	Recall(ctx context.Context, orgID uuid.UUID, layer domain.MemoryLayer, query string) ([]*domain.MemoryRecord, error)
}

// ArtifactFinder optionally returns artifactID for keyword match.
type ArtifactFinder interface {
	FindArtifact(ctx context.Context, workspaceID uuid.UUID, text string) (string, bool)
}

// DocSummary is a light representation of a document for keyword matching.
type DocSummary struct {
	ID    string
	Title string
}

// DocumentSummaryLister is the narrow port for looking up candidate artifacts.
type DocumentSummaryLister interface {
	ListDocumentSummaries(ctx context.Context, workspaceID uuid.UUID) ([]DocSummary, error)
}

type EnrichedArtifactFinder interface {
	FindArtifactWithTitle(ctx context.Context, workspaceID uuid.UUID, text string) (id, title string, ok bool)
}

// DocArtifactFinder resolves matching documents by keyword from a DocumentSummaryLister.
type DocArtifactFinder struct {
	lister DocumentSummaryLister
}

func NewDocArtifactFinder(lister DocumentSummaryLister) *DocArtifactFinder {
	return &DocArtifactFinder{lister: lister}
}

func (f *DocArtifactFinder) FindArtifact(ctx context.Context, workspaceID uuid.UUID, text string) (string, bool) {
	id, _, ok := f.FindArtifactWithTitle(ctx, workspaceID, text)
	return id, ok
}

func (f *DocArtifactFinder) FindArtifactWithTitle(ctx context.Context, workspaceID uuid.UUID, text string) (string, string, bool) {
	if f == nil || f.lister == nil {
		return "", "", false
	}
	docs, err := f.lister.ListDocumentSummaries(ctx, workspaceID)
	if err != nil || len(docs) == 0 {
		return "", "", false
	}
	lowerText := strings.ToLower(text)
	for _, doc := range docs {
		if doc.Title != "" && strings.Contains(lowerText, strings.ToLower(doc.Title)) {
			return doc.ID, doc.Title, true
		}
	}
	nouns := []string{"proposal", "contract", "roadmap", "spec", "plan", "report", "presentation", "deck", "notes"}
	for _, noun := range nouns {
		if strings.Contains(lowerText, noun) {
			for _, doc := range docs {
				if strings.Contains(strings.ToLower(doc.Title), noun) {
					return doc.ID, doc.Title, true
				}
			}
		}
	}
	return "", "", false
}

// ListDueCommitments returns pending commitments due within horizon (default 24h).
// Every call is explicit about workspace_id, actor, scope per arch §4.
func ListDueCommitments(ctx context.Context, r Recaller, workspaceID, actorID uuid.UUID, asOf time.Time) ([]*domain.MemoryRecord, error) {
	return ListDueWithHorizon(ctx, r, workspaceID, actorID, asOf, 24*time.Hour, nil)
}

// ListDueWithHorizon allows custom horizon and artifact finder.
func ListDueWithHorizon(ctx context.Context, rec Recaller, workspaceID, actorID uuid.UUID, asOf time.Time, horizon time.Duration, finder ArtifactFinder) ([]*domain.MemoryRecord, error) {
	if rec == nil {
		return nil, fmt.Errorf("recaller required")
	}
	if workspaceID == uuid.Nil {
		return nil, fmt.Errorf("workspace_id required")
	}
	if actorID == uuid.Nil {
		return nil, fmt.Errorf("actor_id required")
	}
	if horizon <= 0 {
		horizon = 24 * time.Hour
	}
	records, err := rec.Recall(ctx, workspaceID, domain.LayerLongTerm, Prefix)
	if err != nil {
		return nil, err
	}
	var out []*domain.MemoryRecord
	for _, recd := range records {
		if recd.WorkspaceIDOrOrg() != workspaceID {
			continue
		}
		if !isCommitmentKey(recd.Key) {
			continue
		}
		cv, err := parseCommitmentValue(recd.Value)
		if err != nil {
			continue
		}
		if cv.Status != StatusPending {
			continue
		}
		if !IsDue(cv.Due, asOf, horizon) {
			continue
		}
		if finder != nil {
			if artID, ok := finder.FindArtifact(ctx, workspaceID, cv.Text); ok {
				// Log artifact attachment for observability
				slog.Info("commitment artifact attached", slog.String("workspace_id", workspaceID.String()), slog.String("commitment_id", cv.ID), slog.String("artifact_id", artID))
			}
		}
		out = append(out, recd)
	}
	slog.Info("commitments due listed", slog.String("workspace_id", workspaceID.String()), slog.String("actor_id", actorID.String()), slog.Int("count", len(out)))
	return out, nil
}

// IsDue reports whether due is within [asOf - horizon? no, <= asOf+horizon] and not nil.
// Overdue commitments (due <= asOf) are included; future beyond horizon excluded.
func IsDue(due *time.Time, asOf time.Time, horizon time.Duration) bool {
	if due == nil {
		return false
	}
	if horizon <= 0 {
		horizon = 24 * time.Hour
	}
	cutoff := asOf.Add(horizon)
	return !due.After(cutoff)
}

func isCommitmentKey(k string) bool {
	return strings.HasPrefix(k, Prefix)
}

func parseCommitmentValue(raw json.RawMessage) (commitmentValue, error) {
	var cv commitmentValue
	err := json.Unmarshal(raw, &cv)
	return cv, err
}

// ResurfaceWithArtifact enriches due commitments with artifactID if finder matches.
// Returns Commitment structs with ArtifactID and ArtifactTitle filled when available.
func ResurfaceWithArtifact(ctx context.Context, rec Recaller, workspaceID, actorID uuid.UUID, asOf time.Time, horizon time.Duration, finder ArtifactFinder) ([]*Commitment, error) {
	records, err := ListDueWithHorizon(ctx, rec, workspaceID, actorID, asOf, horizon, finder)
	if err != nil {
		return nil, err
	}
	var out []*Commitment
	for _, r := range records {
		cv, err := parseCommitmentValue(r.Value)
		if err != nil {
			continue
		}
		c := &Commitment{
			ID:            cv.ID,
			WorkspaceID:   workspaceID,
			Text:          cv.Text,
			DueAt:         cv.Due,
			Context:       cv.Context,
			SourceEventID: cv.SourceEventID,
			Source:        r.Source,
			Sensitivity:   r.Sensitivity,
			Status:        cv.Status,
			CreatedAt:     cv.CreatedAt,
			ArtifactID:    cv.ArtifactID,
			ArtifactTitle: cv.ArtifactTitle,
		}
		if finder != nil {
			if ef, ok := finder.(EnrichedArtifactFinder); ok {
				if artID, title, matched := ef.FindArtifactWithTitle(ctx, workspaceID, cv.Text); matched {
					c.ArtifactID = &artID
					c.ArtifactTitle = &title
				}
			} else if art, ok := finder.FindArtifact(ctx, workspaceID, cv.Text); ok {
				c.ArtifactID = &art
			}
		}
		out = append(out, c)
	}
	return out, nil
}
