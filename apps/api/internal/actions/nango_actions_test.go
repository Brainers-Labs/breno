package actions

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"company-brain/api/internal/connector/nango"
	"company-brain/api/internal/workspace"

	"github.com/google/uuid"
)

type proxyCall struct {
	method, path, connection, integration string
	body                                  map[string]any
}

type fakeNango struct {
	calls    []proxyCall
	status   int
	response string
	config   map[string]any
}

func (f *fakeNango) Proxy(_ context.Context, method, path string, _ url.Values, body any, connID, integration string) (*nango.ProxyResponse, error) {
	raw, _ := json.Marshal(body)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	f.calls = append(f.calls, proxyCall{method, path, connID, integration, m})
	st := f.status
	if st == 0 {
		st = 200
	}
	return &nango.ProxyResponse{Status: st, Body: []byte(f.response)}, nil
}

func (f *fakeNango) GetConnection(context.Context, string, string) (*nango.Connection, error) {
	return &nango.Connection{ConnectionConfig: f.config}, nil
}

type fakeConns struct {
	provider string
	orgs     map[uuid.UUID]bool
}

func (f *fakeConns) FindUsable(_ context.Context, org uuid.UUID, providers []string) (string, string, string, bool, error) {
	if !f.orgs[org] {
		return "", "", "", false, nil
	}
	for _, p := range providers {
		if p == f.provider {
			return "conn-" + org.String()[:8], f.provider, f.provider, true, nil
		}
	}
	return "", "", "", false, nil
}

func nangoExec(f *fakeNango, provider, key string) *nangoExecutor {
	return &nangoExecutor{proxy: f, connectionID: "c1", integration: provider, provider: provider, connectorKey: key}
}

func TestNangoRequestsPerTool(t *testing.T) {
	cases := []struct {
		provider, key, action, payload, response string
		wantPath                                 string
		check                                    func(t *testing.T, body map[string]any)
	}{
		{"slack", "slack", "slack_post", `{"channel":"#team","text":"Weekly summary"}`, `{"ok":true,"ts":"1.2","channel":"C1"}`,
			"/chat.postMessage", func(t *testing.T, b map[string]any) {
				if b["channel"] != "#team" || b["text"] != "Weekly summary" {
					t.Fatalf("slack body %v", b)
				}
			}},
		{"google-mail", "gmail", "email_send", `{"to":"a@x.com","subject":"Hi","body":"Line 1"}`, `{"id":"m1","threadId":"t1"}`,
			"/gmail/v1/users/me/messages/send", func(t *testing.T, b map[string]any) {
				raw, _ := base64.RawURLEncoding.DecodeString(b["raw"].(string))
				if !strings.Contains(string(raw), "To: a@x.com\r\n") || !strings.Contains(string(raw), "Subject: Hi\r\n") || !strings.HasSuffix(string(raw), "Line 1") {
					t.Fatalf("mime %q", raw)
				}
			}},
		{"google-calendar", "calendar", "calendar_create", `{"summary":"Sync","start_time":"2026-10-01T10:00:00Z","end_time":"2026-10-01T11:00:00Z","attendees":["b@x.com"]}`, `{"id":"e1","htmlLink":"https://cal/e1"}`,
			"/calendar/v3/calendars/primary/events", func(t *testing.T, b map[string]any) {
				if b["summary"] != "Sync" || b["start"].(map[string]any)["dateTime"] != "2026-10-01T10:00:00Z" || len(b["attendees"].([]any)) != 1 {
					t.Fatalf("event %v", b)
				}
			}},
		{"github-pat", "github", "github_issue_create", `{"owner":"acme","repo":"core","title":"Bug","labels":["p1"]}`, `{"number":7,"html_url":"https://gh/7"}`,
			"/repos/acme/core/issues", func(t *testing.T, b map[string]any) {
				if b["title"] != "Bug" || b["labels"].([]any)[0] != "p1" {
					t.Fatalf("issue %v", b)
				}
			}},
		{"jira", "jira", "jira_issue_create", `{"project_key":"ENG","summary":"Ship","description":"a\nb"}`, `{"key":"ENG-1"}`,
			"/ex/jira/cloud-9/rest/api/3/issue", func(t *testing.T, b map[string]any) {
				f := b["fields"].(map[string]any)
				if f["summary"] != "Ship" || f["issuetype"].(map[string]any)["name"] != "Task" || f["description"].(map[string]any)["type"] != "doc" {
					t.Fatalf("jira %v", b)
				}
			}},
	}
	for _, c := range cases {
		f := &fakeNango{response: c.response, config: map[string]any{"cloudId": "cloud-9"}}
		e := nangoExec(f, c.provider, c.key)
		if !e.SupportsAction(c.action) {
			t.Fatalf("%s should support %s", c.key, c.action)
		}
		res, err := e.ExecuteAction(context.Background(), uuid.New(), uuid.New(), c.action, json.RawMessage(c.payload))
		if err != nil {
			t.Fatalf("%s: %v", c.action, err)
		}
		if len(f.calls) != 1 || f.calls[0].method != "POST" || f.calls[0].path != c.wantPath || f.calls[0].connection != "c1" {
			t.Fatalf("%s call %+v", c.action, f.calls)
		}
		c.check(t, f.calls[0].body)
		if !strings.Contains(string(res), `"ok":true`) {
			t.Fatalf("%s result %s", c.action, res)
		}
	}
}

func TestNangoFailuresAreReportedNotHidden(t *testing.T) {
	f := &fakeNango{response: `{"ok":false,"error":"channel_not_found"}`}
	if _, err := nangoExec(f, "slack", "slack").ExecuteAction(context.Background(), uuid.Nil, uuid.Nil, "slack_post", json.RawMessage(`{"text":"x"}`)); err == nil || !strings.Contains(err.Error(), "channel_not_found") {
		t.Fatalf("slack ok:false must fail: %v", err)
	}
	f = &fakeNango{status: 404, response: `{"message":"Not Found"}`}
	if _, err := nangoExec(f, "github-pat", "github").ExecuteAction(context.Background(), uuid.Nil, uuid.Nil, "github_issue_create", json.RawMessage(`{"owner":"a","repo":"b","title":"t"}`)); err == nil || !strings.Contains(err.Error(), "404: Not Found") {
		t.Fatalf("provider error must surface: %v", err)
	}
	f = &fakeNango{config: map[string]any{}}
	if _, err := nangoExec(f, "jira", "jira").ExecuteAction(context.Background(), uuid.Nil, uuid.Nil, "jira_issue_create", json.RawMessage(`{"project_key":"E","summary":"s"}`)); err == nil || len(f.calls) != 0 {
		t.Fatal("jira without a site must not call the API")
	}
	if _, err := nangoExec(&fakeNango{}, "github-pat", "github").ExecuteAction(context.Background(), uuid.Nil, uuid.Nil, "github_issue_create", json.RawMessage(`{"title":"t"}`)); err == nil {
		t.Fatal("github needs owner and repo")
	}
}

func TestEmailHeadersCannotBeInjected(t *testing.T) {
	raw, _ := base64.RawURLEncoding.DecodeString(rfc822("a@x.com\r\nBcc: evil@x.com", nil, "Hi\nBcc: evil@x.com", "body"))
	if strings.Contains(string(raw), "\r\nBcc:") || strings.Contains(string(raw), "\nBcc:") {
		t.Fatalf("header injection: %q", raw)
	}
}

// End to end through governance: a person's Slack post, confirmed, runs
// through the workspace's Nango connection — and a workspace without one
// falls back to "not connected".
func TestGovernedActionRunsThroughNango(t *testing.T) {
	ws, other, actor := mustUUID(), mustUUID(), mustUUID()
	members := map[string]bool{actor.String() + ":" + ws.String(): true, actor.String() + ":" + other.String(): true}
	svc, repo, audit := setupService(members, nil, false, nil, nil)
	f := &fakeNango{response: `{"ok":true,"ts":"9","channel":"C1"}`}
	svc.SetNango(&fakeConns{provider: "slack", orgs: map[uuid.UUID]bool{ws: true}}, f)
	svc.RegisterConnector("slack", "slack", "Slack", nil) // native path exists but has no connections

	a, err := svc.RequestAction(context.Background(), workspace.Workspace{ID: ws}, actor, nil, "slack", "slack_post", json.RawMessage(`{"channel":"#team","text":"hi"}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ConfirmAction(context.Background(), a.ID, actor); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.ExecuteAction(context.Background(), a.ID, actor, nil); err != nil {
		t.Fatal(err)
	}
	got, _ := repo.Get(context.Background(), a.ID)
	if got.Status != StatusExecuted || len(f.calls) != 1 || !strings.HasPrefix(f.calls[0].connection, "conn-"+ws.String()[:8]) {
		t.Fatalf("status %s calls %+v", got.Status, f.calls)
	}
	if audit.last("action.executed", "success") == nil {
		t.Fatal("execution must be audited")
	}

	b, _ := svc.RequestAction(context.Background(), workspace.Workspace{ID: other}, actor, nil, "slack", "slack_post", json.RawMessage(`{"text":"hi"}`))
	_, _ = svc.ConfirmAction(context.Background(), b.ID, actor)
	if _, _, err := svc.ExecuteAction(context.Background(), b.ID, actor, nil); !isNotConnected(err) {
		t.Fatalf("another workspace must not use this workspace's connection: %v", err)
	}
}
