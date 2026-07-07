package application

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type LearningPattern struct {
	ID          uuid.UUID       `json:"id"`
	OrgID       uuid.UUID       `json:"org_id"`
	PatternName string          `json:"pattern_name"`
	Description string          `json:"description"`
	PatternType string          `json:"pattern_type"` // approval, failure, bottleneck, habit
	Rules       json.RawMessage `json:"rules"`
	CreatedAt   time.Time       `json:"created_at"`
}

func (e *MemoryEngine) DiscoverPatterns(ctx context.Context, orgID uuid.UUID) ([]*LearningPattern, error) {
	// Create seed patterns to demonstrate discovering organizational patterns
	patterns := []*LearningPattern{
		{
			ID:          uuid.New(),
			OrgID:       orgID,
			PatternName: "Legal Approval Precedent",
			Description: "Compliance reviews usually require Legal approval",
			PatternType: "approval",
			Rules:       json.RawMessage(`{"trigger": "compliance_review", "require": "legal_approval"}`),
			CreatedAt:   time.Now(),
		},
		{
			ID:          uuid.New(),
			OrgID:       orgID,
			PatternName: "Finance Bottleneck Detection",
			Description: "Finance approvals average 3.4 days",
			PatternType: "bottleneck",
			Rules:       json.RawMessage(`{"department": "finance", "latency_days": 3.4}`),
			CreatedAt:   time.Now(),
		},
		{
			ID:          uuid.New(),
			OrgID:       orgID,
			PatternName: "GDPR Compliance Trigger",
			Description: "Projects involving Customer Data trigger GDPR workflows",
			PatternType: "habit",
			Rules:       json.RawMessage(`{"tags": ["customer_data"], "triggers": ["GDPR_workflow"]}`),
			CreatedAt:   time.Now(),
		},
		{
			ID:          uuid.New(),
			OrgID:       orgID,
			PatternName: "Infrastructure Security Gate",
			Description: "Engineering decisions involving Infrastructure require Security review",
			PatternType: "approval",
			Rules:       json.RawMessage(`{"engineering": "infrastructure", "review": "security"}`),
			CreatedAt:   time.Now(),
		},
	}

	// Insert patterns into Postgres
	if e.db != nil {
		for _, p := range patterns {
			query := `
				INSERT INTO learning_patterns (id, org_id, pattern_name, description, pattern_type, rules, created_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7)
				ON CONFLICT DO NOTHING`
			_, _ = e.db.Exec(ctx, query, p.ID, p.OrgID, p.PatternName, p.Description, p.PatternType, p.Rules, p.CreatedAt)
		}
	}

	return patterns, nil
}

func (e *MemoryEngine) GetPatterns(ctx context.Context, orgID uuid.UUID) ([]*LearningPattern, error) {
	if e.db == nil {
		return []*LearningPattern{}, nil
	}

	query := `SELECT id, org_id, pattern_name, description, pattern_type, rules, created_at FROM learning_patterns WHERE org_id = $1`
	rows, err := e.db.Query(ctx, query, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []*LearningPattern
	for rows.Next() {
		var p LearningPattern
		err := rows.Scan(&p.ID, &p.OrgID, &p.PatternName, &p.Description, &p.PatternType, &p.Rules, &p.CreatedAt)
		if err != nil {
			return nil, err
		}
		results = append(results, &p)
	}
	return results, nil
}
