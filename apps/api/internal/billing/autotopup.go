package billing

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Auto top-up: when the balance drops below the threshold, the owner's
// saved card (Stripe) is charged for the chosen pack. Coins arrive through
// the payment_intent.succeeded webhook like any purchase.

// Settings is a workspace's auto top-up configuration.
type Settings struct {
	AutoTopUpEnabled   bool       `json:"auto_topup_enabled"`
	Threshold          int64      `json:"auto_topup_threshold"`
	PackID             string     `json:"auto_topup_pack_id"`
	CardLabel          string     `json:"card_label"`
	HasCard            bool       `json:"has_card"`
	LastAutoTopUpAt    *time.Time `json:"last_auto_topup_at,omitempty"`
	LastAutoTopUpError string     `json:"last_auto_topup_error,omitempty"`
	CardSetupAvailable bool       `json:"card_setup_available"`

	customerID, paymentMethodID string
}

// Errors.
var (
	ErrNeedsCard = errors.New("save a card first — auto top-up charges a saved card")
	ErrUSDOnly   = errors.New("auto top-up uses USD packs (Stripe)")
)

// GetSettings returns the workspace's auto top-up settings (defaults when unset).
func (s *Service) GetSettings(ctx context.Context, orgID uuid.UUID) (*Settings, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	st := &Settings{Threshold: 100, PackID: "usd-20"}
	err := s.pool.QueryRow(ctx, `SELECT auto_topup_enabled, auto_topup_threshold, auto_topup_pack_id, card_label,
		stripe_customer_id, stripe_payment_method_id, last_auto_topup_at, last_auto_topup_error
		FROM billing_settings WHERE org_id = $1`, orgID).
		Scan(&st.AutoTopUpEnabled, &st.Threshold, &st.PackID, &st.CardLabel, &st.customerID, &st.paymentMethodID,
			&st.LastAutoTopUpAt, &st.LastAutoTopUpError)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	st.HasCard = st.paymentMethodID != ""
	return st, nil
}

// SaveAutoTopUp sets enabled/threshold/pack. Enabling needs a saved card.
func (s *Service) SaveAutoTopUp(ctx context.Context, orgID uuid.UUID, enabled bool, threshold int64, packID string) (*Settings, error) {
	pack, ok := FindPack(packID)
	if !ok || pack.Currency != "usd" {
		return nil, ErrUSDOnly
	}
	if threshold < 0 || threshold > 1_000_000 {
		return nil, fmt.Errorf("threshold must be between 0 and 1,000,000 credits")
	}
	cur, err := s.GetSettings(ctx, orgID)
	if err != nil {
		return nil, err
	}
	if enabled && !cur.HasCard {
		return nil, ErrNeedsCard
	}
	ctx = postgres.ScopeToOrg(ctx, orgID)
	_, err = s.pool.Exec(ctx, `INSERT INTO billing_settings (org_id, auto_topup_enabled, auto_topup_threshold, auto_topup_pack_id)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (org_id) DO UPDATE SET auto_topup_enabled = $2, auto_topup_threshold = $3, auto_topup_pack_id = $4,
			last_auto_topup_error = CASE WHEN $2 THEN '' ELSE billing_settings.last_auto_topup_error END, updated_at = NOW()`,
		orgID, enabled, threshold, packID)
	if err != nil {
		return nil, err
	}
	return s.GetSettings(ctx, orgID)
}

// saveCustomer records the Stripe customer before the card is saved.
func (s *Service) saveCustomer(ctx context.Context, orgID uuid.UUID, customerID string) error {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	_, err := s.pool.Exec(ctx, `INSERT INTO billing_settings (org_id, stripe_customer_id) VALUES ($1, $2)
		ON CONFLICT (org_id) DO UPDATE SET stripe_customer_id = $2, updated_at = NOW()`, orgID, customerID)
	return err
}

// SaveCard stores the card a setup session produced.
func (s *Service) SaveCard(ctx context.Context, orgID uuid.UUID, customerID, paymentMethodID, label string) error {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	_, err := s.pool.Exec(ctx, `INSERT INTO billing_settings (org_id, stripe_customer_id, stripe_payment_method_id, card_label)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (org_id) DO UPDATE SET stripe_customer_id = COALESCE(NULLIF($2, ''), billing_settings.stripe_customer_id),
			stripe_payment_method_id = $3, card_label = $4, updated_at = NOW()`, orgID, customerID, paymentMethodID, label)
	return err
}

// RemoveCard forgets the saved card and turns auto top-up off.
func (s *Service) RemoveCard(ctx context.Context, orgID uuid.UUID) (*Settings, error) {
	sctx := postgres.ScopeToOrg(ctx, orgID)
	if _, err := s.pool.Exec(sctx, `UPDATE billing_settings SET stripe_payment_method_id = '', card_label = '',
		auto_topup_enabled = FALSE, updated_at = NOW() WHERE org_id = $1`, orgID); err != nil {
		return nil, err
	}
	return s.GetSettings(ctx, orgID)
}

// AutoTopUp charges every workspace whose balance fell below its threshold.
// At most one attempt per workspace per 30 minutes; the Stripe idempotency
// key is per workspace and half-hour, so a retried tick can't double-charge.
func (s *Service) AutoTopUp(ctx context.Context, stripe *StripeProvider, log *slog.Logger) {
	if stripe == nil || !stripe.Configured() {
		return
	}
	rows, err := s.pool.Query(ctx, `SELECT org_id FROM coin_wallets`)
	if err != nil {
		return
	}
	var orgs []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if rows.Scan(&id) == nil {
			orgs = append(orgs, id)
		}
	}
	rows.Close()
	now := time.Now()
	for _, org := range orgs {
		st, err := s.GetSettings(ctx, org)
		if err != nil || !st.AutoTopUpEnabled || !st.HasCard {
			continue
		}
		if st.LastAutoTopUpAt != nil && now.Sub(*st.LastAutoTopUpAt) < 30*time.Minute {
			continue
		}
		bal, err := s.Balance(ctx, org)
		if err != nil || bal >= st.Threshold {
			continue
		}
		pack, ok := FindPack(st.PackID)
		if !ok {
			continue
		}
		key := fmt.Sprintf("autotopup_%s_%d", org, now.Unix()/1800)
		_, chargeErr := stripe.ChargeOffSession(ctx, org, st.customerID, st.paymentMethodID, pack, key)
		msg := ""
		if chargeErr != nil {
			msg = chargeErr.Error()
			log.Warn("billing: auto top-up charge failed", "org", org, "error", chargeErr)
		}
		_, _ = s.pool.Exec(postgres.ScopeToOrg(ctx, org), `UPDATE billing_settings SET last_auto_topup_at = $2, last_auto_topup_error = $3 WHERE org_id = $1`, org, now, msg)
	}
}

// Leader gates background billing work to one replica.
type Leader interface {
	DoIfLeader(ctx context.Context, key int64, fn func())
}

// RunAutoTopUp ticks every interval until ctx ends.
func (s *Service) RunAutoTopUp(ctx context.Context, stripe *StripeProvider, leader Leader, key int64, every time.Duration, log *slog.Logger) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		leader.DoIfLeader(ctx, key, func() { s.AutoTopUp(ctx, stripe, log) })
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
