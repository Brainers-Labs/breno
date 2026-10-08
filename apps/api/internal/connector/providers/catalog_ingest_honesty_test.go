package providers

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"company-brain/api/internal/connector/domain"
)

// recordingTransport answers nothing: it records that a provider really
// tried to call its API and fails the request, so no test touches the
// network.
type recordingTransport struct {
	mu    sync.Mutex
	calls int
}

func (t *recordingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	t.mu.Lock()
	t.calls++
	t.mu.Unlock()
	return nil, errors.New("offline (test)")
}

func (t *recordingTransport) take() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	n := t.calls
	t.calls = 0
	return n
}

// testConfig satisfies every provider's Initialize (each reads only its keys).
func testConfig() *domain.ConnectorConfiguration {
	return &domain.ConnectorConfiguration{Config: map[string]interface{}{
		"repository": "acme/api", "project_key": "ENG", "base_url": "https://acme.atlassian.net",
		"project": "acme/api", "project_gid": "1", "list_id": "1", "subdomain": "acme",
		"team_id": "t", "channel_id": "c", "site_id": "s", "query": "label:team", "space_key": "ENG",
		"instance_url": "https://acme.my.salesforce.com", "channels": []interface{}{"C1"},
	}}
}

func syncKind(ctx context.Context, p domain.ConnectorProvider, kind string) (res *domain.SyncResult, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errors.New("panic")
		}
	}()
	cp := &domain.SyncCheckpoint{ConnectorID: "c", ObjectType: kind}
	switch kind {
	case "documents":
		return p.SyncDocuments(ctx, cp)
	case "messages":
		return p.SyncMessages(ctx, cp)
	case "issues":
		return p.SyncIssues(ctx, cp)
	case "comments":
		return p.SyncComments(ctx, cp)
	case "attachments":
		return p.SyncAttachments(ctx, cp)
	}
	return nil, errors.New("unknown kind")
}

func itemCount(r *domain.SyncResult) int {
	if r == nil {
		return 0
	}
	return len(r.Documents) + len(r.Messages) + len(r.Issues) + len(r.WikiPages) + r.ItemsTotal
}

// The "Ingests knowledge" badge is derived from Capabilities().IngestKinds,
// so the declaration must match what each Sync* method really does:
//
//   - a declared kind must really try to read the source: it calls the API
//     (observed through the transport), or fails for a reason other than
//     "not implemented". A NotImplemented error or a silent empty success
//     (Google Calendar's old SyncDocuments) fails the test.
//   - an undeclared kind must do nothing: NotImplemented or an empty
//     success, never an API call — otherwise real ingestion is hidden from
//     the catalog and skipped by the engine.
//
// Both ways a provider can be used are checked: natively (Implemented
// providers, default HTTP transport) and through a Nango proxy client
// (Proxied providers).
func TestCatalogHonesty_IngestClaimsMatchSyncBehavior(t *testing.T) {
	rt := &recordingTransport{}
	orig := http.DefaultTransport
	http.DefaultTransport = rt
	t.Cleanup(func() { http.DefaultTransport = orig })

	check := func(t *testing.T, mode string, p domain.ConnectorProvider) {
		caps := p.Capabilities()
		for _, kind := range domain.ContentKinds {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			rt.take()
			res, err := syncKind(ctx, p, kind)
			cancel()
			called := rt.take() > 0
			notImpl := errors.Is(err, domain.ErrNotImplemented)
			if caps.DeclaresKind(kind) {
				switch {
				case notImpl:
					t.Errorf("%s/%s: declares %q but its sync returns NotImplemented", mode, p.Manifest().ProviderName, kind)
				case err == nil && !called && itemCount(res) == 0:
					t.Errorf("%s/%s: declares %q but its sync returns an empty result without reading anything", mode, p.Manifest().ProviderName, kind)
				case err != nil && err.Error() == "panic":
					t.Errorf("%s/%s: %q sync panicked", mode, p.Manifest().ProviderName, kind)
				}
				continue
			}
			if called || (err != nil && !notImpl) || itemCount(res) > 0 {
				t.Errorf("%s/%s: %q isn't declared in IngestKinds, but its sync does work (api call=%v err=%v) — declare it or remove it",
					mode, p.Manifest().ProviderName, kind, called, err)
			}
		}
	}

	for _, f := range All() {
		p := f()
		name := p.Manifest().ProviderName
		if p.Manifest().Implemented {
			t.Run("native/"+name, func(t *testing.T) {
				p := f()
				_ = p.Initialize(context.Background(), testConfig())
				_ = p.Authenticate(context.Background(), &domain.ConnectorCredential{EncryptedPayload: []byte(`{"token":"t","access_token":"t","api_key":"t","email":"a@b.c"}`)})
				check(t, "native", p)
			})
		}
		if _, ok := p.(Proxied); ok {
			t.Run("proxy/"+name, func(t *testing.T) {
				p := f()
				_ = p.Initialize(context.Background(), testConfig())
				if err := p.(Proxied).UseProxy(&http.Client{Transport: rt}, map[string]string{"cloudId": "cloud-1"}); err != nil {
					t.Fatalf("UseProxy: %v", err)
				}
				check(t, "proxy", p)
			})
		}
	}
}

// The resulting truth table, pinned so a change to what Breno ingests is a
// deliberate, reviewed edit (and the M3 report can quote it).
func TestCatalogHonesty_IngestingProviders(t *testing.T) {
	var native, proxied, connectsOnly []string
	for _, f := range All() {
		p := f()
		name := p.Manifest().ProviderName
		if c := domain.NativeCapability(p); c.Ingests {
			native = append(native, name+":"+strings.Join(c.IngestKinds, "+"))
		} else if c.Connects {
			connectsOnly = append(connectsOnly, name)
		}
		if c := domain.ProxyCapability(p); c.Ingests {
			proxied = append(proxied, name)
		}
	}
	sort.Strings(native)
	sort.Strings(proxied)
	want := "asana:issues clickup:issues confluence:documents dropbox:documents github:documents+issues gitlab:issues " +
		"google_drive:documents hubspot:documents jira:issues linear:issues microsoft_teams:messages notion:documents " +
		"onedrive:documents outlook:messages salesforce:documents sharepoint:documents slack:messages zendesk:issues"
	if got := strings.Join(native, " "); got != want {
		t.Errorf("native ingesting providers changed:\n got %s\nwant %s", got, want)
	}
	if got := strings.Join(proxied, " "); got != "github gmail google_drive jira linear notion slack" {
		t.Errorf("proxy-ingesting providers changed: %s", got)
	}
	if strings.Join(connectsOnly, " ") != "google_calendar" {
		t.Errorf("connects-only native providers: %v", connectsOnly)
	}
}
