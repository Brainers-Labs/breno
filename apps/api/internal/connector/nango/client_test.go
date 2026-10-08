package nango

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

// fake mirrors the Nango endpoints the client uses.
func fake(t *testing.T) (*Client, *[]*http.Request) {
	t.Helper()
	var seen []*http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-test" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		r2 := r.Clone(context.Background())
		r2.Body = io.NopCloser(bytesReader(body))
		seen = append(seen, r2)
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/integrations":
			w.Write([]byte(`{"data":[{"unique_key":"slack","provider":"slack","display_name":"Slack","logo":"x"}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/connect/sessions":
			w.Write([]byte(`{"data":{"token":"tok","connect_link":"http://connect/?session_token=tok","expires_at":"2026-09-25T17:00:00Z"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/connect/sessions/reconnect":
			w.Write([]byte(`{"data":{"token":"rtok","connect_link":"http://connect/?session_token=rtok","expires_at":"2026-09-25T17:00:00Z"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/connections":
			// A filter bug upstream must not leak another workspace's rows.
			w.Write([]byte(`{"connections":[
				{"connection_id":"c1","provider_config_key":"slack","provider":"slack","end_user":{"id":"u1","organization":{"id":"ws-1"}}},
				{"connection_id":"c2","provider_config_key":"slack","provider":"slack","end_user":{"id":"u9","organization":{"id":"ws-OTHER"}}}]}`))
		case r.URL.Path == "/proxy/chat.postMessage":
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{"ok":true,"ts":"1"}`))
		case r.URL.Path == "/connection/missing":
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"error":{"code":"unknown_connection"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL+"/", "sk-test"), &seen
}

type byteReader struct {
	b []byte
	i int
}

func (r *byteReader) Read(p []byte) (int, error) {
	if r.i >= len(r.b) {
		return 0, io.EOF
	}
	n := copy(p, r.b[r.i:])
	r.i += n
	return n, nil
}

func bytesReader(b []byte) io.Reader { return &byteReader{b: b} }

func TestNotConfigured(t *testing.T) {
	var c *Client = New("", "")
	if _, err := c.ListIntegrations(context.Background()); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("err = %v", err)
	}
}

func TestConnectSessionCarriesWorkspace(t *testing.T) {
	c, seen := fake(t)
	c.WithPublicURL("https://nango.example.com/")
	s, err := c.CreateConnectSession(context.Background(), EndUser{ID: "u1", Email: "maya@example.com", OrgID: "ws-1", OrgName: "Maya"}, []string{"slack"})
	// The Connect UI must be pointed at this server, not Nango Cloud.
	if err != nil || s.Token != "tok" || s.ConnectLink != "http://connect/?apiURL=https%3A%2F%2Fnango.example.com&session_token=tok" {
		t.Fatalf("session %+v %v", s, err)
	}
	var body map[string]any
	_ = json.NewDecoder((*seen)[0].Body).Decode(&body)
	org := body["organization"].(map[string]any)
	tags := body["tags"].(map[string]any)
	if org["id"] != "ws-1" || tags["workspace_id"] != "ws-1" || body["allowed_integrations"].([]any)[0] != "slack" {
		t.Fatalf("body %+v", body)
	}
}

func TestListConnectionsNeverLeaksOtherWorkspaces(t *testing.T) {
	c, seen := fake(t)
	conns, err := c.ListConnections(context.Background(), "ws-1")
	if err != nil || len(conns) != 1 || conns[0].ID != "c1" {
		t.Fatalf("conns %+v %v", conns, err)
	}
	if (*seen)[0].URL.Query().Get("endUserOrganizationId") != "ws-1" {
		t.Fatal("must filter by workspace")
	}
}

func TestProxyForwardsConnectionHeaders(t *testing.T) {
	c, seen := fake(t)
	res, err := c.Proxy(context.Background(), http.MethodPost, "chat.postMessage", nil, map[string]string{"channel": "#team"}, "c1", "slack")
	if err != nil || res.Status != 200 || string(res.Body) != `{"ok":true,"ts":"1"}` {
		t.Fatalf("proxy %+v %v", res, err)
	}
	r := (*seen)[0]
	if r.Header.Get("Connection-Id") != "c1" || r.Header.Get("Provider-Config-Key") != "slack" || r.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("headers %v", r.Header)
	}
}

func TestAPIErrorsAreTyped(t *testing.T) {
	c, _ := fake(t)
	_, err := c.GetConnection(context.Background(), "missing", "slack")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 404 || apiErr.Code != "unknown_connection" {
		t.Fatalf("err = %#v", err)
	}
}

func TestBearerToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/connection/oauth":
			w.Write([]byte(`{"credentials":{"type":"OAUTH2","access_token":"at-1","refresh_token":"rt"}}`))
		case "/connection/key":
			w.Write([]byte(`{"credentials":{"type":"API_KEY","apiKey":"k-1"}}`))
		default:
			w.Write([]byte(`{"credentials":{"type":"BASIC","username":"u"}}`))
		}
	}))
	defer srv.Close()
	c := New(srv.URL, "sk")
	if tok, err := c.BearerToken(context.Background(), "oauth", "linear"); err != nil || tok != "at-1" {
		t.Fatalf("oauth: %q %v", tok, err)
	}
	if tok, err := c.BearerToken(context.Background(), "key", "x"); err != nil || tok != "k-1" {
		t.Fatalf("api key: %q %v", tok, err)
	}
	if _, err := c.BearerToken(context.Background(), "basic", "x"); !errors.Is(err, ErrNoBearer) {
		t.Fatalf("basic: %v", err)
	}
}

// Reconnecting re-authorizes the SAME Nango connection: the session names
// the existing connection id and integration, and the Connect UI is pointed
// at this server.
func TestCreateReconnectSession(t *testing.T) {
	c, seen := fake(t)
	s, err := c.CreateReconnectSession(context.Background(), "c1", "slack")
	if err != nil || s.Token != "rtok" {
		t.Fatalf("session %+v %v", s, err)
	}
	if got := s.ConnectLink; got == "" || !contains(got, "apiURL=") {
		t.Fatalf("connect link not pointed at the server: %s", got)
	}
	last := (*seen)[len(*seen)-1]
	var body map[string]any
	_ = json.NewDecoder(last.Body).Decode(&body)
	if last.URL.Path != "/connect/sessions/reconnect" || body["connection_id"] != "c1" || body["integration_id"] != "slack" {
		t.Fatalf("request %s %v", last.URL.Path, body)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// ListConnections pages through every connection (limit/page) and stops on
// a short page — or when a server that ignores paging repeats itself.
func TestListConnectionsPaginates(t *testing.T) {
	for _, ignoresPaging := range []bool{false, true} {
		pages := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			pages++
			page, _ := strconv.Atoi(r.URL.Query().Get("page"))
			if ignoresPaging {
				page = 0
			}
			limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			total := 250
			var out []map[string]any
			for i := page * limit; i < total && i < (page+1)*limit; i++ {
				out = append(out, map[string]any{"connection_id": fmt.Sprintf("c%d", i), "provider_config_key": "slack",
					"end_user": map[string]any{"id": "u", "organization": map[string]any{"id": "ws-1"}}})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"connections": out})
		}))
		c := New(srv.URL, "sk-test")
		conns, err := c.ListConnections(context.Background(), "ws-1")
		srv.Close()
		want := 250
		if ignoresPaging {
			want = 100
		}
		if err != nil || len(conns) != want || pages > 3 {
			t.Fatalf("ignoresPaging=%v: %d connections over %d pages, %v", ignoresPaging, len(conns), pages, err)
		}
	}
}
