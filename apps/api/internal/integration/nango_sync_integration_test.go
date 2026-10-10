package integration

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	connApp "company-brain/api/internal/connector/application"
	connDomain "company-brain/api/internal/connector/domain"
	connInfra "company-brain/api/internal/connector/infrastructure"
	"company-brain/api/internal/connector/nango"
	"company-brain/api/internal/connector/providers"
	"company-brain/api/internal/integrations"
)

type capturedSink struct {
	mu    sync.Mutex
	items []string
}

func (s *capturedSink) IngestItem(_ context.Context, orgID string, it connDomain.SourceItem) (connDomain.ItemOutcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items = append(s.items, orgID+"|"+it.Provider+"|"+it.ExternalID+"|"+it.SourceURL+"|"+it.Content)
	return connDomain.ItemCreated, nil
}

func (s *capturedSink) ReconcileListing(context.Context, string, string, string, []string) (int, error) {
	return 0, nil
}

// fakeNangoGitHub is Nango (providers, connections, proxy) in front of a
// GitHub repository, recording every proxied request.
func fakeNangoGitHub(t *testing.T) (*httptest.Server, *[]*http.Request) {
	var mu sync.Mutex
	var proxied []*http.Request
	now := time.Now().UTC().Format(time.RFC3339)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/providers/github-pat":
			w.Write([]byte(`{"data":{"proxy":{"base_url":"https://api.github.com"}}}`))
		case r.URL.Path == "/connection/n-gh":
			w.Write([]byte(`{"connection_id":"n-gh","provider_config_key":"github-pat","provider":"github-pat","connection_config":{}}`))
		case strings.HasPrefix(r.URL.Path, "/proxy/"):
			mu.Lock()
			proxied = append(proxied, r.Clone(context.Background()))
			mu.Unlock()
			switch strings.TrimPrefix(r.URL.Path, "/proxy") {
			case "/repos/acme/core":
				w.Write([]byte(`{"full_name":"acme/core","description":"Core API","html_url":"https://github.com/acme/core","pushed_at":"` + now + `","language":"Go"}`))
			case "/repos/acme/core/readme":
				w.Write([]byte("# Core\n\nDeploys go through the release train every Tuesday."))
			case "/repos/acme/core/commits":
				w.Write([]byte(`[{"sha":"abc123","commit":{"message":"Switch pricing to policy B","author":{"name":"Maya","date":"` + now + `"}}}]`))
			case "/repos/acme/core/issues":
				w.Write([]byte(`[{"number":7,"title":"Checkout fails on retry","body":"Steps to reproduce…","state":"open","html_url":"https://github.com/acme/core/issues/7","created_at":"` + now + `","updated_at":"` + now + `","user":{"login":"ben"}}]`))
			default:
				w.WriteHeader(http.StatusNotFound)
				w.Write([]byte(`{"message":"Not Found"}`))
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &proxied
}

// A Nango-backed GitHub connection syncs through the native GitHub provider:
// due by its policy, every API call goes through Nango's proxy with the
// connection's headers (never a token of Breno's), the content reaches
// ingestion for the right workspace, and the job is recorded.
func TestNangoConnectionSyncsThroughProxy(t *testing.T) {
	pool := outboxTestPool(t)
	ctx := context.Background()
	org := uuid.New()
	mustExec(t, context.Background(), pool, `INSERT INTO organizations (id, name) VALUES ($1, 'Nango Sync Org')`, org)

	intRepo := integrations.NewRepository(pool)
	if err := intRepo.Upsert(ctx, org, "github-pat", "github-pat", "GitHub (token)", "n-gh", nil); err != nil {
		t.Fatal(err)
	}
	conns, _ := intRepo.List(ctx, org)
	conn := conns[0]
	if !conn.Sync.Syncable || conn.Sync.Policy != "ManualOnly" || conn.Sync.Last != nil {
		t.Fatalf("new connection sync info %+v", conn.Sync)
	}

	nangoSrv, proxied := fakeNangoGitHub(t)
	nangoClient := nango.New(nangoSrv.URL, "sk-env-secret")
	svc := integrations.NewService(nangoClient, intRepo, nil)

	registry := connApp.NewConnectorRegistry()
	registry.RegisterFactory(func() connDomain.ConnectorProvider { return providers.NewGitHubProvider() })
	repo := connInfra.NewPostgresConnectorRepository(pool)
	engine := connApp.NewSyncEngine(registry, repo, connApp.NewEventBus(), slog.Default())
	sink := &capturedSink{}
	engine.SetContentSink(sink)
	engine.SetProxyBinder(integrations.NewSyncBinder(intRepo, nangoClient))
	queue := connInfra.NewPGQueue(pool, connInfra.QueueConfig{})
	engine.SetQueue(queue)
	svc.SetSyncTrigger(engine)

	admin := integrations.Actor{OrgID: org, UserID: uuid.New(), Role: "admin"}
	if _, err := svc.SetSync(ctx, admin, conn.ID, integrations.SyncInput{Policy: "EveryHour", Config: map[string]any{"repository": "not a repo"}}); err == nil {
		t.Fatal("a malformed repository must be refused")
	}
	info, err := svc.SetSync(ctx, admin, conn.ID, integrations.SyncInput{Policy: "EveryHour", Config: map[string]any{"repository": "acme/core", "ignored": "x"}})
	if err != nil || info.Policy != "EveryHour" || info.Config["repository"] != "acme/core" || info.Config["ignored"] != nil {
		t.Fatalf("sync settings %+v %v", info, err)
	}

	// Due by policy (no sync yet).
	due, err := queue.DueForSync(ctx, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !containsConnector(due, conn.ID.String()) {
		t.Fatalf("connection should be due: %+v", due)
	}

	job, err := svc.SyncNow(ctx, admin, conn.ID)
	if err != nil {
		t.Fatal(err)
	}
	final := drainJob(t, queue, engine, job.ID)
	if final.State != connDomain.SyncJobCompleted || final.ItemsProcessed < 2 {
		t.Fatalf("job %+v", final)
	}

	if len(*proxied) < 4 {
		t.Fatalf("expected the provider's calls through the proxy, got %d", len(*proxied))
	}
	for _, r := range *proxied {
		if r.Header.Get("Connection-Id") != "n-gh" || r.Header.Get("Provider-Config-Key") != "github-pat" || r.Header.Get("Authorization") != "Bearer sk-env-secret" {
			t.Fatalf("proxied request headers %v", r.Header)
		}
		if r.Header.Get("Nango-Proxy-Authorization") != "" || r.Header.Get("Nango-Proxy-X-Github-Api-Version") != "2022-11-28" {
			t.Fatalf("provider headers must be prefixed, never its Authorization: %v", r.Header)
		}
	}
	sink.mu.Lock()
	joined := strings.Join(sink.items, "\n")
	sink.mu.Unlock()
	if !strings.Contains(joined, org.String()+"|github|") || !strings.Contains(joined, "release train every Tuesday") || !strings.Contains(joined, "Checkout fails on retry") ||
		!strings.Contains(joined, "|github-issue-acme-core-7|https://github.com/acme/core/issues/7|") {
		t.Fatalf("ingested:\n%s", joined)
	}

	// Just synced: not due again within the hour.
	due, _ = queue.DueForSync(ctx, time.Now())
	if containsConnector(due, conn.ID.String()) {
		t.Fatal("a connection synced just now must not be due")
	}
	if due, _ = queue.DueForSync(ctx, time.Now().Add(61*time.Minute)); !containsConnector(due, conn.ID.String()) {
		t.Fatal("due again after its interval")
	}

	conns, _ = intRepo.List(ctx, org)
	if last := conns[0].Sync.Last; last == nil || last.State != string(connDomain.SyncJobCompleted) || last.ItemsProcessed != final.ItemsProcessed {
		t.Fatalf("last sync %+v", conns[0].Sync.Last)
	}
	// Syncing changed the row's state; actions must still find the connection.
	if _, _, _, ok, _ := intRepo.FindUsable(ctx, org, []string{"github-pat"}); !ok {
		t.Fatal("a synced connection must stay usable for actions")
	}

	// Another workspace can't sync this connection.
	if _, err := engine.TriggerSync(ctx, uuid.NewString(), conn.ID.String()); err == nil {
		t.Fatal("another workspace must not resolve this connection")
	}
	// Apps without a syncing provider are refused clearly.
	other := uuid.New()
	mustExec(t, context.Background(), pool, `INSERT INTO connectors (id, org_id, name, provider_name, state, enabled, auth_backend, nango_integration, nango_connection_id)
		VALUES ($1, $2, 'Zendesk', 'zendesk', 'Connected', TRUE, 'nango', 'zendesk', 'n-zd')`, other, org)
	if _, err := svc.SyncNow(ctx, admin, other); err == nil || !strings.Contains(err.Error(), "can't be synced") {
		t.Fatalf("unsyncable app: %v", err)
	}
}

func containsConnector(due interface{}, id string) bool {
	b, _ := json.Marshal(due)
	return strings.Contains(string(b), id)
}

// drainJob runs a queued job to a final state the way the worker pool
// does — claim it, run a batch, and again while it is re-queued to run now
// (backfill continuation) — and returns it.
func drainJob(t *testing.T, queue *connInfra.PGQueue, engine *connApp.SyncEngine, id string) *connDomain.SyncJob {
	t.Helper()
	ctx := context.Background()
	for i := 0; i < 200; i++ {
		j, err := queue.GetJob(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if j.State.Terminal() {
			return j
		}
		claimed, err := queue.ClaimByID(ctx, id, "test-worker")
		if err != nil {
			t.Fatal(err)
		}
		if claimed == nil {
			t.Fatalf("job %s not claimable: %+v", id, j)
		}
		engine.Execute(ctx, claimed)
	}
	t.Fatal("sync job didn't finish")
	return nil
}
