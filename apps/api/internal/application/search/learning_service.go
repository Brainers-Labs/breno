package search

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"company-brain/api/internal/infrastructure/database/postgres"
	memDomain "company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

// LearningMemory is the slice of the memory engine the learning loop needs.
// Satisfied by memoryApp.MemoryEngine.
type LearningMemory interface {
	Observe(ctx context.Context, orgID uuid.UUID, layer memDomain.MemoryLayer, key string, val json.RawMessage, prov memDomain.Provenance) error
	Recall(ctx context.Context, orgID uuid.UUID, layer memDomain.MemoryLayer, query string) ([]*memDomain.MemoryRecord, error)
	ProcessFeedback(ctx context.Context, memoryID uuid.UUID, rating string, correctionVal string) error
}

// LearningService closes the loop between user feedback on answers and the
// memory that shapes future answers (P4.3/P4.4, Gate G4):
//
//   - negative feedback demotes the answer's working memory (confidence down,
//     conflict up) so it stops being recalled favorably;
//   - positive feedback reinforces it (implicit learning);
//   - a correction becomes a durable long-term memory with authority — the
//     orchestrator surfaces it above prior answers on the next related ask.
type LearningService struct {
	pg     *postgres.Client
	memory LearningMemory
	log    *slog.Logger
}

func NewLearningService(pg *postgres.Client, memory LearningMemory, log *slog.Logger) *LearningService {
	return &LearningService{pg: pg, memory: memory, log: log}
}

// ProcessAnswerFeedback applies a user's rating/correction for one answered
// question to the memory layer. Never fails the feedback request: the
// search_history rating update is the caller's source of truth.
func (s *LearningService) ProcessAnswerFeedback(ctx context.Context, orgID, historyID, rating, correction string) error {
	orgUUID, err := uuid.Parse(orgID)
	if err != nil {
		return fmt.Errorf("learning: bad org id: %w", err)
	}

	var question, answer string
	err = s.pg.Pool.QueryRow(ctx, `
		SELECT question, answer FROM search_history
		WHERE id = $1 AND org_id = $2`, historyID, orgID).Scan(&question, &answer)
	if err != nil {
		return fmt.Errorf("learning: history entry not found: %w", err)
	}

	rating = normalizeRating(rating)

	// 1. Propagate the signal to the answer's working memory (implicit
	// learning, P4.4): the qa:<historyID> record was written by the
	// orchestrator when the answer was produced.
	recs, err := s.memory.Recall(ctx, orgUUID, memDomain.LayerWorking, historyID)
	if err == nil {
		for _, rec := range recs {
			if strings.HasPrefix(rec.Key, "qa:") {
				if err := s.memory.ProcessFeedback(ctx, rec.ID, rating, correction); err != nil {
					s.log.Warn("learning: memory feedback failed", "memory", rec.ID, "error", err)
				}
			}
		}
	}

	// 2. A correction becomes durable, authoritative knowledge (Gate G4):
	// long-term layer (no TTL), recalled by the orchestrator above prior
	// answers on the next related question.
	if rating == "correction" && strings.TrimSpace(correction) != "" {
		val, err := json.Marshal(map[string]interface{}{
			"question":         question,
			"correction":       correction,
			"corrected_answer": truncate(answer, 400),
		})
		if err != nil {
			return err
		}
		if err := s.memory.Observe(ctx, orgUUID, memDomain.LayerLongTerm, "correction:"+historyID, val, memDomain.Provenance{
			Reason:         "user correction of an answer",
			ConversationID: historyID,
		}); err != nil {
			return fmt.Errorf("learning: store correction: %w", err)
		}
		s.log.Info("learning: user correction stored", "history_id", historyID)
	}

	return nil
}

func normalizeRating(r string) string {
	switch strings.ToLower(strings.TrimSpace(r)) {
	case "thumb_up", "thumbs_up", "up", "positive", "helpful":
		return "thumbs_up"
	case "thumb_down", "thumbs_down", "down", "negative", "unhelpful":
		return "thumbs_down"
	case "correction", "correct", "fix":
		return "correction"
	default:
		return r
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
