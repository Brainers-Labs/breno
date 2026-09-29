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
	ProcessFeedback(ctx context.Context, orgID uuid.UUID, memoryID uuid.UUID, rating string, correctionVal string) error
	Forget(ctx context.Context, orgID uuid.UUID, layer memDomain.MemoryLayer, key string) error
}

// ConflictLogger opens an attributed knowledge conflict (trust layer).
// Satisfied by trust.TrustEngine.
type ConflictLogger interface {
	DetectAndLogConflict(ctx context.Context, entityID, entityType, propName, valA, srcAID, srcAType, valB, srcBID, srcBType string) error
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
	pg        *postgres.Client
	memory    LearningMemory
	conflicts ConflictLogger // optional — P6 contested-fact detection
	log       *slog.Logger
}

func NewLearningService(pg *postgres.Client, memory LearningMemory, log *slog.Logger) *LearningService {
	return &LearningService{pg: pg, memory: memory, log: log}
}

// SetConflictLogger enables user-vs-user contested-correction detection.
func (s *LearningService) SetConflictLogger(c ConflictLogger) { s.conflicts = c }

// ProcessAnswerFeedback applies a user's rating/correction for one answered
// question to the memory layer. Never fails the feedback request: the
// search_history rating update is the caller's source of truth.
func (s *LearningService) ProcessAnswerFeedback(ctx context.Context, orgID, historyID, rating, correction, userID string) error {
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
				if err := s.memory.ProcessFeedback(ctx, orgUUID, rec.ID, rating, correction); err != nil {
					s.log.Warn("learning: memory feedback failed", "memory", rec.ID, "error", err)
				}
			}
		}
	}

	// 2. A correction becomes durable, ATTRIBUTED knowledge (Gate G4/G6):
	// long-term layer, recalled above prior answers, authored by its user.
	if rating == "correction" && strings.TrimSpace(correction) != "" {
		// P6.3: a differing prior correction for the same question is a
		// CONTESTED FACT — open an attributed conflict instead of letting
		// the newest voice silently win.
		if s.conflicts != nil {
			if prev := s.findPriorCorrection(ctx, orgUUID, question, correction); prev != nil {
				if err := s.conflicts.DetectAndLogConflict(ctx,
					historyID, "question", question,
					prev.text, prev.author, "user",
					correction, userID, "user"); err != nil {
					s.log.Warn("learning: conflict logging failed", "error", err)
				} else {
					s.log.Info("learning: contested correction — conflict opened",
						"question", truncate(question, 60), "author_a", prev.author, "author_b", userID)
				}
			}
		}

		val, err := json.Marshal(map[string]interface{}{
			"question":         question,
			"correction":       correction,
			"corrected_answer": truncate(answer, 400),
		})
		if err != nil {
			return err
		}
		prov := memDomain.Provenance{
			Reason:         "user correction of an answer",
			ConversationID: historyID,
		}
		if u, err := uuid.Parse(userID); err == nil {
			prov.CreatedBy = u
		}
		// Key includes the author: two users correcting the same answer are
		// two CLAIMS, not one overwritten record (ADR-009).
		if err := s.memory.Observe(ctx, orgUUID, memDomain.LayerLongTerm, "correction:"+historyID+":"+userID, val, prov); err != nil {
			return fmt.Errorf("learning: store correction: %w", err)
		}
		s.log.Info("learning: user correction stored", "history_id", historyID, "author", userID)
	}

	return nil
}

type priorCorrection struct {
	key    string
	text   string
	author string
}

// findPriorCorrection returns an existing correction for (semantically) the
// same question whose text differs — a contested fact.
func (s *LearningService) findPriorCorrection(ctx context.Context, orgID uuid.UUID, question, newCorrection string) *priorCorrection {
	recs, err := s.memory.Recall(ctx, orgID, memDomain.LayerLongTerm, question)
	if err != nil {
		return nil
	}
	for _, r := range recs {
		if !strings.HasPrefix(r.Key, "correction:") {
			continue
		}
		var v struct {
			Question   string `json:"question"`
			Correction string `json:"correction"`
		}
		if json.Unmarshal(r.Value, &v) != nil {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(v.Correction), strings.TrimSpace(newCorrection)) {
			continue // same claim — corroboration, not conflict
		}
		return &priorCorrection{key: r.Key, text: v.Correction, author: r.Provenance.CreatedBy.String()}
	}
	return nil
}

// ResolveKnowledgeConflict finalizes a contested fact (Gate G6): the
// resolver's statement becomes the authoritative correction memory (attributed
// to the resolver), and both contested correction memories are forgotten so
// the orchestrator recalls only the resolution.
func (s *LearningService) ResolveKnowledgeConflict(ctx context.Context, orgID, conflictID, resolution, resolvedBy string) error {
	orgUUID, err := uuid.Parse(orgID)
	if err != nil {
		return err
	}
	var question, valA, valB string
	if err := s.pg.Pool.QueryRow(ctx, `
		SELECT property_name, val_a, val_b FROM knowledge_conflicts
		WHERE id = $1 AND org_id = $2 AND entity_type = 'question'`, conflictID, orgID).
		Scan(&question, &valA, &valB); err != nil {
		return fmt.Errorf("learning: conflict not found: %w", err)
	}

	val, _ := json.Marshal(map[string]interface{}{
		"question":   question,
		"correction": resolution,
	})
	prov := memDomain.Provenance{Reason: "conflict resolution", ConversationID: conflictID}
	if u, err := uuid.Parse(resolvedBy); err == nil {
		prov.CreatedBy = u
	}
	if err := s.memory.Observe(ctx, orgUUID, memDomain.LayerLongTerm, "correction:resolution:"+conflictID, val, prov); err != nil {
		return fmt.Errorf("learning: store resolution: %w", err)
	}

	// Forget the contested corrections — the resolution supersedes them.
	recs, err := s.memory.Recall(ctx, orgUUID, memDomain.LayerLongTerm, question)
	if err == nil {
		for _, r := range recs {
			if strings.HasPrefix(r.Key, "correction:") && r.Key != "correction:resolution:"+conflictID {
				var v struct {
					Correction string `json:"correction"`
				}
				if json.Unmarshal(r.Value, &v) == nil &&
					(strings.EqualFold(strings.TrimSpace(v.Correction), strings.TrimSpace(valA)) ||
						strings.EqualFold(strings.TrimSpace(v.Correction), strings.TrimSpace(valB))) {
					_ = s.memory.Forget(ctx, orgUUID, memDomain.LayerLongTerm, r.Key)
				}
			}
		}
	}
	s.log.Info("learning: knowledge conflict resolved", "conflict", conflictID, "resolver", resolvedBy)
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
