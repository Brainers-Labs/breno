package administration

import (
	"context"

	"company-brain/api/internal/intelligence/policy/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PolicyAdministrationPoint struct {
	pool *pgxpool.Pool
}

func NewPAP(pool *pgxpool.Pool) *PolicyAdministrationPoint {
	return &PolicyAdministrationPoint{pool: pool}
}

func (pap *PolicyAdministrationPoint) CreatePolicy(ctx context.Context, p *domain.Policy) error {
	q := `INSERT INTO compliance_policies (id, org_id, name, version, status, policy_type, risk_threshold)
	      VALUES ($1, $2, $3, $4, $5, $6, $7)`
	_, err := pap.pool.Exec(ctx, q, p.ID, p.OrgID, p.Name, p.Version, p.Status, p.PolicyType, p.RiskThreshold)
	return err
}

func (pap *PolicyAdministrationPoint) ListActivePolicies(ctx context.Context, orgID uuid.UUID) ([]*domain.Policy, error) {
	q := `SELECT id, org_id, name, version, status, policy_type, risk_threshold
	      FROM compliance_policies WHERE org_id = $1 AND status = 'Published'`
	rows, err := pap.pool.Query(ctx, q, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []*domain.Policy
	for rows.Next() {
		p := &domain.Policy{}
		if err := rows.Scan(&p.ID, &p.OrgID, &p.Name, &p.Version, &p.Status, &p.PolicyType, &p.RiskThreshold); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, nil
}
