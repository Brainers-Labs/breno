package integrations

import (
	"context"
	_ "embed"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"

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
}

// CatalogResult is the catalog plus where it came from.
type CatalogResult struct {
	Providers       []CatalogProvider `json:"providers"`
	Source          string            `json:"source"` // nango | snapshot
	NangoConfigured bool              `json:"nango_configured"`
	Total           int               `json:"total"`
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
	return "Connect " + name + " so your agents can read and act on " + groupBlurb[group] + "."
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

// Providers is the browsable catalog with this workspace's status per app.
func (s *Service) Providers(ctx context.Context, orgID uuid.UUID) (*CatalogResult, error) {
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
	return &CatalogResult{Providers: out, Source: source, NangoConfigured: s.Configured(), Total: len(out)}, nil
}
