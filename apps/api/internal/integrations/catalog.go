package integrations

import (
	"context"
	_ "embed"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"

	"company-brain/api/internal/connector/domain"
	"company-brain/api/internal/connector/nango"

	"github.com/google/uuid"
)

// The browsable catalog is Nango's provider list (~1,000 APIs). It's read
// live from the configured Nango server when there is one, and otherwise
// from a snapshot of Nango's providers.yaml shipped with Breno, so the
// catalog can be browsed before Nango is set up. A provider is:
//
//	connected       — this workspace has a live connection to it
//	available       — this server has a Nango integration (OAuth app / key
//	                  setup) for it, so anyone allowed can connect now
//	setup_required  — Nango supports it, but this server has no integration
//	                  yet; members can request it
//
//go:embed catalog/nango_providers.json
var providerSnapshot []byte

// CatalogProvider is one browsable app.
type CatalogProvider struct {
	Key            string   `json:"key"`
	Name           string   `json:"name"`
	Category       string   `json:"category"`
	Categories     []string `json:"categories"`
	Description    string   `json:"description"`
	AuthMode       string   `json:"auth_mode"`
	LogoURL        string   `json:"logo_url"`
	Popular        bool     `json:"popular"`
	Status         string   `json:"status"`
	IntegrationKey string   `json:"integration_key,omitempty"`
	ConnectionID   string   `json:"connection_id,omitempty"`
	// What connecting it does (derived from the sync implementations; see
	// capability.go): connects is always true for a Nango provider.
	domain.SourceCapability
}

// CatalogQuery filters and pages the catalog. Limit 0 returns every match.
type CatalogQuery struct {
	Q        string // matches name, key or category, case-insensitively
	Category string // a filter-chip group ("CRM", "Email", …); "" or "All" = any
	Status   string // connected | available | setup_required; "" or "all" = any
	Ingests  *bool  // only apps that do (or don't) bring knowledge in
	Popular  bool   // only Nango's "popular" apps
	Limit    int
	Offset   int
}

// CatalogResult is one page of the catalog plus where it came from.
type CatalogResult struct {
	Providers       []CatalogProvider `json:"providers"`
	Source          string            `json:"source"` // nango | snapshot
	NangoConfigured bool              `json:"nango_configured"`
	Total           int               `json:"total"`       // matches for the query
	TotalAll        int               `json:"total_all"`   // the whole catalog
	IngestsCount    int               `json:"ingests_all"` // apps in the catalog that bring knowledge in
	Offset          int               `json:"offset"`
	Limit           int               `json:"limit"`
	NextOffset      *int              `json:"next_offset"` // nil on the last page
}

// MaxCatalogPage caps one page of the catalog.
const MaxCatalogPage = 200

func (q CatalogQuery) matches(p CatalogProvider) bool {
	if q.Category != "" && q.Category != "All" && p.Category != q.Category {
		return false
	}
	if q.Status != "" && q.Status != "all" && p.Status != q.Status {
		return false
	}
	if q.Ingests != nil && p.Ingests != *q.Ingests {
		return false
	}
	if q.Popular && !p.Popular {
		return false
	}
	if term := strings.ToLower(strings.TrimSpace(q.Q)); term != "" {
		return strings.Contains(strings.ToLower(p.Name), term) || strings.Contains(p.Key, term) ||
			strings.Contains(strings.ToLower(p.Category), term)
	}
	return true
}

// categoryGroups map Nango categories onto the catalog's filter chips.
var categoryGroups = []struct {
	group string
	cats  []string
}{
	{"CRM", []string{"crm"}},
	{"Communication", []string{"communication"}},
	{"Development", []string{"dev-tools", "mcp"}},
	{"Finance", []string{"accounting", "payment", "banking", "invoicing", "erp"}},
	{"Marketing", []string{"marketing", "social", "surveys"}},
	{"Productivity", []string{"productivity", "knowledge-base", "storage", "cms", "search"}},
	{"Analytics", []string{"analytics"}},
	{"Support", []string{"support", "ticketing"}},
	{"HR", []string{"hr", "ats"}},
	{"E-commerce", []string{"e-commerce"}},
	{"Design", []string{"design", "video"}},
	{"Legal", []string{"legal"}},
	{"Security", []string{"iam"}},
}

func groupFor(name string, cats []string) string {
	lname := strings.ToLower(name)
	if strings.Contains(lname, "mail") || strings.Contains(lname, "smtp") || lname == "outlook" || strings.Contains(lname, "inbox") {
		return "Email"
	}
	for _, g := range categoryGroups {
		for _, c := range cats {
			for _, gc := range g.cats {
				if c == gc {
					return g.group
				}
			}
		}
	}
	return "Other"
}

var groupBlurb = map[string]string{
	"CRM":           "contacts, companies and deals",
	"Communication": "messages, channels and conversations",
	"Development":   "code, issues and deployments",
	"Email":         "email threads, drafts and sending",
	"Finance":       "invoices, payments and accounts",
	"Marketing":     "campaigns, audiences and performance",
	"Productivity":  "documents, tasks and files",
	"Analytics":     "metrics, events and reports",
	"Support":       "tickets and customer conversations",
	"HR":            "people, hiring and time off",
	"E-commerce":    "orders, products and customers",
	"Design":        "designs, assets and media",
	"Legal":         "contracts and matters",
	"Security":      "users, access and audit events",
	"Other":         "its data",
}

func describe(name, group string) string {
	return "Connect " + name + " to your workspace: " + groupBlurb[group] + "."
}

// NangoLogo is Nango's public logo for a provider.
func NangoLogo(provider string) string {
	return "https://app.nango.dev/images/template-logos/" + provider + ".svg"
}

var (
	snapshotOnce sync.Once
	snapshotList []nango.Provider
)

func snapshotProviders() []nango.Provider {
	snapshotOnce.Do(func() {
		var rows [][]json.RawMessage
		if json.Unmarshal(providerSnapshot, &rows) != nil {
			return
		}
		for _, r := range rows {
			if len(r) < 4 {
				continue
			}
			var p nango.Provider
			_ = json.Unmarshal(r[0], &p.Name)
			_ = json.Unmarshal(r[1], &p.DisplayName)
			_ = json.Unmarshal(r[2], &p.Categories)
			_ = json.Unmarshal(r[3], &p.AuthMode)
			snapshotList = append(snapshotList, p)
		}
	})
	return snapshotList
}

type providerLister interface {
	ListProviders(ctx context.Context) ([]nango.Provider, error)
}

var (
	liveMu     sync.Mutex
	liveCache  []nango.Provider
	liveCached time.Time
)

func (s *Service) providerList(ctx context.Context) ([]nango.Provider, string) {
	if lp, ok := s.nango.(providerLister); ok && s.Configured() {
		liveMu.Lock()
		defer liveMu.Unlock()
		if liveCache != nil && time.Since(liveCached) < time.Hour {
			return liveCache, "nango"
		}
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		list, err := lp.ListProviders(cctx)
		cancel()
		if err == nil && len(list) > 0 {
			liveCache, liveCached = list, time.Now()
			return list, "nango"
		}
	}
	return snapshotProviders(), "snapshot"
}

// Providers is the browsable catalog with this workspace's status per app,
// filtered and paged server-side.
func (s *Service) Providers(ctx context.Context, orgID uuid.UUID, q CatalogQuery) (*CatalogResult, error) {
	list, source := s.providerList(ctx)
	integrationFor := map[string]nango.Integration{} // provider → configured integration
	connected := map[string]string{}                 // integration key → connection id
	if s.Configured() {
		if ints, err := s.nango.ListIntegrations(ctx); err == nil {
			for _, in := range ints {
				if _, ok := integrationFor[in.Provider]; !ok {
					integrationFor[in.Provider] = in
				}
			}
		}
		if conns, err := s.store.List(ctx, orgID); err == nil {
			for _, c := range conns {
				if c.State != "Disconnected" {
					connected[c.Integration] = c.ID.String()
				}
			}
		}
	}
	out := make([]CatalogProvider, 0, len(list))
	for _, p := range list {
		if p.Name == "" {
			continue
		}
		name := p.DisplayName
		if name == "" {
			name = p.Name
		}
		group := groupFor(name, p.Categories)
		cp := CatalogProvider{
			Key: p.Name, Name: name, Category: group, Categories: p.Categories, AuthMode: p.AuthMode,
			Description: describe(name, group), LogoURL: p.LogoURL, Status: "setup_required",
			SourceCapability: Capability(p.Name),
		}
		if cp.LogoURL == "" {
			cp.LogoURL = NangoLogo(p.Name)
		}
		for _, c := range p.Categories {
			if c == "popular" {
				cp.Popular = true
			}
		}
		if in, ok := integrationFor[p.Name]; ok {
			cp.Status, cp.IntegrationKey = "available", in.UniqueKey
			if in.Logo != "" {
				cp.LogoURL = in.Logo
			}
			if id, ok := connected[in.UniqueKey]; ok {
				cp.Status, cp.ConnectionID = "connected", id
			}
		}
		out = append(out, cp)
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return page(out, q, source, s.Configured()), nil
}

func page(all []CatalogProvider, q CatalogQuery, source string, configured bool) *CatalogResult {
	res := &CatalogResult{Source: source, NangoConfigured: configured, TotalAll: len(all), Offset: q.Offset, Limit: q.Limit}
	matched := make([]CatalogProvider, 0, len(all))
	for _, p := range all {
		if p.Ingests {
			res.IngestsCount++
		}
		if q.matches(p) {
			matched = append(matched, p)
		}
	}
	res.Total = len(matched)
	if q.Offset < 0 {
		q.Offset, res.Offset = 0, 0
	}
	if q.Offset > len(matched) {
		q.Offset = len(matched)
	}
	end := len(matched)
	if q.Limit > 0 && q.Offset+q.Limit < end {
		end = q.Offset + q.Limit
		next := end
		res.NextOffset = &next
	}
	res.Providers = matched[q.Offset:end]
	return res
}
