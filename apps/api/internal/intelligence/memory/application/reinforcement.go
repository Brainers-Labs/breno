package application

import (
	"context"
	"fmt"
	"math"
	"time"

	"company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

func (e *MemoryEngine) ProcessFeedback(ctx context.Context, orgID uuid.UUID, memoryID uuid.UUID, rating string, correctionVal string) error {
	rec, err := e.repo.GetRecordByID(ctx, orgID, memoryID)
	if err != nil {
		return fmt.Errorf("memory record not found: %w", err)
	}

	var feedbackType string
	var delta float64

	switch rating {
	case "thumbs_up":
		feedbackType = "thumbs_up"
		delta = 0.1
	case "thumbs_down":
		feedbackType = "thumbs_down"
		delta = -0.1
	case "accepted":
		feedbackType = "accepted"
		delta = 0.2
	case "rejected":
		feedbackType = "rejected"
		delta = -0.2
	case "correction":
		feedbackType = "correction"
		delta = -0.3
	default:
		feedbackType = "unknown"
	}

	// Save feedback to Postgres
	if e.db != nil {
		query := `
			INSERT INTO memory_feedback (memory_id, org_id, feedback_type, correction_value)
			VALUES ($1, $2, $3, $4)`
		_, _ = e.db.Exec(ctx, query, memoryID, rec.OrgID, feedbackType, correctionVal)
	}

	// Adjust confidence and usage
	if delta > 0 {
		rec.Confidence = math.Min(1.0, rec.Confidence+delta)
		rec.UsageCount++
		rec.Freshness = math.Min(1.0, rec.Freshness+0.05)
		rec.Authority = math.Min(1.0, rec.Authority+0.05)
	} else {
		rec.Confidence = math.Max(0.0, rec.Confidence+delta)
		if feedbackType == "thumbs_down" || feedbackType == "rejected" {
			rec.ConflictScore = math.Min(1.0, rec.ConflictScore+0.2)
		}
	}

	rec.UpdatedAt = time.Now()
	return e.repo.SaveRecord(ctx, rec)
}

func (e *MemoryEngine) AdjustConfidence(ctx context.Context, orgID uuid.UUID, memoryID uuid.UUID, confidence float64) error {
	rec, err := e.repo.GetRecordByID(ctx, orgID, memoryID)
	if err != nil {
		return err
	}
	rec.Confidence = confidence
	rec.UpdatedAt = time.Now()
	return e.repo.SaveRecord(ctx, rec)
}

func (e *MemoryEngine) ApplyAdaptiveDecay(ctx context.Context, orgID uuid.UUID) error {
	records, err := e.repo.ListRecords(ctx, orgID, domain.LayerLongTerm)
	if err != nil {
		return err
	}

	now := time.Now()
	for _, rec := range records {
		// Determine decay factor (lambda) based on source / provenance
		lambda := 0.02 // Default medium
		source := rec.Provenance.ConnectorID

		if rec.Status == domain.StatusPreferred {
			lambda = 0.005
		} else if rec.Status == domain.StatusContested {
			lambda = 0.06 // 3x faster decay
		}

		if source == "slack" {
			lambda = 0.05
		} else if source == "policy" || source == "pdf" {
			lambda = 0.001
		} else if source == "meeting" {
			lambda = 0.02
		}

		// Adjust lambda for frequently accessed memories
		if rec.UsageCount > 0 {
			lambda = lambda / (1.0 + 0.1*float64(rec.UsageCount))
		}

		// Calculate decayed score
		daysElapsed := now.Sub(rec.UpdatedAt).Hours() / 24.0
		oldScore := rec.Confidence
		newScore := oldScore * math.Exp(-lambda*daysElapsed)

		if newScore < 0.1 {
			newScore = 0.1
		}

		if oldScore != newScore {
			rec.Confidence = newScore
			rec.UpdatedAt = now
			_ = e.repo.SaveRecord(ctx, rec)

			// Log to memory_decay_history
			if e.db != nil {
				query := `
					INSERT INTO memory_decay_history (entity_id, old_score, new_score, reason, timestamp)
					VALUES ($1, $2, $3, $4, $5)`
				_, _ = e.db.Exec(ctx, query, rec.ID, oldScore, newScore, fmt.Sprintf("Adaptive decay with lambda: %f", lambda), now)
			}
		}
	}

	return nil
}

// GetDecayHistory returns decay history for one of orgID's memory records.
// memory_decay_history carries no org_id, so tenancy is enforced by joining
// to the owning record — history for another org's record returns empty.
func (e *MemoryEngine) GetDecayHistory(ctx context.Context, orgID uuid.UUID, id uuid.UUID) ([]map[string]interface{}, error) {
	if e.db == nil {
		return []map[string]interface{}{}, nil
	}

	query := `SELECT h.id, h.entity_id, h.old_score, h.new_score, h.reason, h.timestamp
		FROM memory_decay_history h
		JOIN memory_records m ON m.id = h.entity_id
		WHERE h.entity_id = $1 AND m.org_id = $2
		  AND (m.scope <> 'private' OR m.owner_id = $3)
		ORDER BY h.timestamp DESC`
	rows, err := e.db.Query(ctx, query, id, orgID, domain.ViewerFrom(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []map[string]interface{}
	for rows.Next() {
		var histID, entityID uuid.UUID
		var oldScore, newScore float64
		var reason string
		var timestamp time.Time

		err := rows.Scan(&histID, &entityID, &oldScore, &newScore, &reason, &timestamp)
		if err != nil {
			return nil, err
		}

		results = append(results, map[string]interface{}{
			"id":        histID,
			"entity_id": entityID,
			"old_score": oldScore,
			"new_score": newScore,
			"reason":    reason,
			"timestamp": timestamp,
		})
	}
	return results, nil
}
