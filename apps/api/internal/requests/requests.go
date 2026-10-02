// Package requests records what a workspace asks Breno's team for: a new
// integration ("Don't see your tool here? Request integration") and white
// label access (apply, then Breno staff review the use case). Both are
// real records with a status the workspace can follow; the review itself
// happens outside the product.
package requests

import (
	"context"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/shared/httpx"

	"github.com/google/uuid"
)

// Notifier tells Breno staff about a new request (optional; e.g. email).
type Notifier interface {
	NotifyStaff(ctx context.Context, subject, body string) error
}

// Service stores requests.
type Service struct {
	pool   httpx.Pool
	audit  *httpx.Audit
	notify Notifier
}

func NewService(pool httpx.Pool) *Service { return &Service{pool: pool, audit: httpx.NewAudit(pool)} }

// SetNotifier forwards new requests to staff.
func (s *Service) SetNotifier(n Notifier) { s.notify = n }

func text(s string, max int, field string, required bool) (string, error) {
	s = strings.TrimSpace(s)
	if required && s == "" {
		return "", httpx.Invalid("%s is required", field)
	}
	if utf8.RuneCountInString(s) > max {
		return "", httpx.Invalid("%s must be at most %d characters", field, max)
	}
	return s, nil
}

/* ------------------------------------------------------ integration requests */

// IntegrationRequest asks for an app Breno doesn't connect yet.
type IntegrationRequest struct {
	ID          uuid.UUID `json:"id"`
	AppName     string    `json:"app_name"`
	AppURL      string    `json:"app_url"`
	UseCase     string    `json:"use_case"`
	ProviderKey string    `json:"provider_key"`
	Status      string    `json:"status"`
	RequestedBy string    `json:"requested_by"`
	CreatedAt   time.Time `json:"created_at"`
}

type IntegrationInput struct {
	AppName     string `json:"app_name"`
	AppURL      string `json:"app_url"`
	UseCase     string `json:"use_case"`
	ProviderKey string `json:"provider_key"`
}

func (s *Service) RequestIntegration(ctx context.Context, a httpx.Actor, in IntegrationInput) (*IntegrationRequest, error) {
	var err error
	if in.AppName, err = text(in.AppName, 120, "app name", true); err != nil {
		return nil, err
	}
	if in.AppURL, err = text(in.AppURL, 500, "app website", false); err != nil {
		return nil, err
	}
	if in.UseCase, err = text(in.UseCase, 2000, "what you'd use it for", false); err != nil {
		return nil, err
	}
	if in.ProviderKey, err = text(in.ProviderKey, 120, "provider", false); err != nil {
		return nil, err
	}
	ctx = postgres.ScopeToOrg(ctx, a.OrgID)
	var id uuid.UUID
	if err := s.pool.QueryRow(ctx, `INSERT INTO integration_requests (org_id, requested_by, app_name, app_url, use_case, provider_key)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`, a.OrgID, a.UserID, in.AppName, in.AppURL, in.UseCase, in.ProviderKey).Scan(&id); err != nil {
		return nil, err
	}
	s.audit.Write(ctx, a.OrgID, a.UserID, "integration.requested", "integration_request", id.String(), map[string]any{"app": in.AppName})
	if s.notify != nil {
		_ = s.notify.NotifyStaff(ctx, "Integration request: "+in.AppName, "Workspace "+a.OrgID.String()+" asked for "+in.AppName+" ("+in.AppURL+").\n\n"+in.UseCase)
	}
	list, err := s.IntegrationRequests(ctx, a)
	if err != nil {
		return nil, err
	}
	for _, r := range list {
		if r.ID == id {
			return r, nil
		}
	}
	return nil, httpx.NotFound("request")
}

func (s *Service) IntegrationRequests(ctx context.Context, a httpx.Actor) ([]*IntegrationRequest, error) {
	ctx = postgres.ScopeToOrg(ctx, a.OrgID)
	rows, err := s.pool.Query(ctx, `SELECT r.id, r.app_name, r.app_url, r.use_case, r.provider_key, r.status, COALESCE(u.name, ''), r.created_at
		FROM integration_requests r LEFT JOIN users u ON u.id = r.requested_by
		WHERE r.org_id = $1 ORDER BY r.created_at DESC LIMIT 100`, a.OrgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*IntegrationRequest{}
	for rows.Next() {
		var r IntegrationRequest
		if err := rows.Scan(&r.ID, &r.AppName, &r.AppURL, &r.UseCase, &r.ProviderKey, &r.Status, &r.RequestedBy, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &r)
	}
	return out, rows.Err()
}

/* ------------------------------------------------------------- white label */

// WhiteLabelApplication is a request to offer Breno under the workspace's
// own brand.
type WhiteLabelApplication struct {
	ID              uuid.UUID `json:"id"`
	CompanyName     string    `json:"company_name"`
	Website         string    `json:"website"`
	ContactName     string    `json:"contact_name"`
	ContactEmail    string    `json:"contact_email"`
	ExpectedClients string    `json:"expected_clients"`
	UseCase         string    `json:"use_case"`
	CustomDomain    string    `json:"custom_domain"`
	Status          string    `json:"status"`
	ReviewNote      string    `json:"review_note"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type WhiteLabelInput struct {
	CompanyName     string `json:"company_name"`
	Website         string `json:"website"`
	ContactName     string `json:"contact_name"`
	ContactEmail    string `json:"contact_email"`
	ExpectedClients string `json:"expected_clients"`
	UseCase         string `json:"use_case"`
	CustomDomain    string `json:"custom_domain"`
}

// ApplyWhiteLabel submits an application. Owner or super admin; one open
// application per workspace.
func (s *Service) ApplyWhiteLabel(ctx context.Context, a httpx.Actor, in WhiteLabelInput) (*WhiteLabelApplication, error) {
	if a.Role != "owner" && a.Role != "super_admin" {
		return nil, httpx.Forbidden("only the owner or a super admin can apply for white label access")
	}
	var err error
	if in.CompanyName, err = text(in.CompanyName, 160, "company name", true); err != nil {
		return nil, err
	}
	if in.Website, err = text(in.Website, 300, "website", false); err != nil {
		return nil, err
	}
	if in.ContactName, err = text(in.ContactName, 120, "contact name", true); err != nil {
		return nil, err
	}
	if in.ContactEmail, err = text(in.ContactEmail, 200, "contact email", true); err != nil {
		return nil, err
	}
	if _, err := mail.ParseAddress(in.ContactEmail); err != nil {
		return nil, httpx.Invalid("contact email isn't a valid address")
	}
	if in.ExpectedClients, err = text(in.ExpectedClients, 60, "expected clients", false); err != nil {
		return nil, err
	}
	if in.UseCase, err = text(in.UseCase, 3000, "use case", true); err != nil {
		return nil, err
	}
	if in.CustomDomain, err = text(in.CustomDomain, 200, "custom domain", false); err != nil {
		return nil, err
	}
	if cur, _ := s.WhiteLabel(ctx, a); cur != nil && (cur.Status == "submitted" || cur.Status == "reviewing") {
		return nil, httpx.Conflict("your application is already being reviewed")
	}
	ctx = postgres.ScopeToOrg(ctx, a.OrgID)
	var id uuid.UUID
	if err := s.pool.QueryRow(ctx, `INSERT INTO white_label_applications (org_id, submitted_by, company_name, website, contact_name,
		contact_email, expected_clients, use_case, custom_domain) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
		a.OrgID, a.UserID, in.CompanyName, in.Website, in.ContactName, in.ContactEmail, in.ExpectedClients, in.UseCase, in.CustomDomain).Scan(&id); err != nil {
		return nil, err
	}
	s.audit.Write(ctx, a.OrgID, a.UserID, "white_label.applied", "white_label_application", id.String(), map[string]any{"company": in.CompanyName})
	if s.notify != nil {
		_ = s.notify.NotifyStaff(ctx, "White label application: "+in.CompanyName,
			in.ContactName+" <"+in.ContactEmail+">\nWebsite: "+in.Website+"\nExpected clients: "+in.ExpectedClients+"\n\n"+in.UseCase)
	}
	return s.WhiteLabel(ctx, a)
}

// WhiteLabel returns the workspace's latest application (nil if none).
func (s *Service) WhiteLabel(ctx context.Context, a httpx.Actor) (*WhiteLabelApplication, error) {
	ctx = postgres.ScopeToOrg(ctx, a.OrgID)
	var x WhiteLabelApplication
	err := s.pool.QueryRow(ctx, `SELECT id, company_name, website, contact_name, contact_email, expected_clients, use_case,
		custom_domain, status, review_note, created_at, updated_at FROM white_label_applications
		WHERE org_id = $1 ORDER BY created_at DESC LIMIT 1`, a.OrgID).
		Scan(&x.ID, &x.CompanyName, &x.Website, &x.ContactName, &x.ContactEmail, &x.ExpectedClients, &x.UseCase,
			&x.CustomDomain, &x.Status, &x.ReviewNote, &x.CreatedAt, &x.UpdatedAt)
	if err != nil {
		return nil, nil
	}
	return &x, nil
}
