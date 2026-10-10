package nango

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

const pkcs1 = "-----BEGIN RSA PRIVATE KEY-----\nMIIB\n-----END RSA PRIVATE KEY-----\n"

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func files(m map[string]string) func(string) ([]byte, error) {
	return func(p string) ([]byte, error) {
		if v, ok := m[p]; ok {
			return []byte(v), nil
		}
		return nil, os.ErrNotExist
	}
}

func byKey(items []PlanItem) map[string]PlanItem {
	out := map[string]PlanItem{}
	for _, it := range items {
		out[it.Integration.Key] = it
	}
	return out
}

func TestPlan(t *testing.T) {
	items := byKey(Plan(env(map[string]string{
		"GOOGLE_CLIENT_ID": "g-id", "GOOGLE_CLIENT_SECRET": " g-secret \n",
		"SLACK_CLIENT_ID":      "s-id", // secret missing
		"GITHUB_APP_CLIENT_ID": "gh-id", "GITHUB_APP_CLIENT_SECRET": "gh-sec", "GITHUB_APP_ID": "42",
		"GITHUB_APP_LINK": "https://github.com/apps/breno", "GITHUB_APP_PRIVATE_KEY_FILE": "/k.pem",
	}), files(map[string]string{"/k.pem": pkcs1})))

	for _, k := range []string{"google-mail", "google-calendar", "google-drive"} {
		it := items[k]
		if it.Status != PlanReady || it.Spec.Credentials.ClientSecret != "g-secret" || it.Spec.Credentials.Type != "OAUTH2" {
			t.Fatalf("%s: %+v", k, it)
		}
	}
	if items["google-mail"].Spec.Credentials.Scopes == items["google-calendar"].Spec.Credentials.Scopes {
		t.Fatal("Google apps share a client but not scopes")
	}
	if it := items["slack"]; it.Status != PlanIncomplete || len(it.Missing) != 1 || it.Missing[0] != "SLACK_CLIENT_SECRET" {
		t.Fatalf("half-set slack: %+v", it)
	}
	gh := items["github"]
	if gh.Status != PlanReady || gh.Spec.Provider != "github-app-oauth" || gh.Spec.Credentials.Type != "CUSTOM" ||
		gh.Spec.Credentials.AppID != "42" || !strings.HasSuffix(gh.Spec.Credentials.PrivateKey, "-----END RSA PRIVATE KEY-----") {
		t.Fatalf("github app: %+v", gh.Spec)
	}
	if it := items["github-pat"]; it.Status != PlanNoApp || it.Spec.Credentials != nil {
		t.Fatalf("token integration needs no app: %+v", it)
	}
	if strings.Contains(items["google-mail"].Spec.Credentials.Scopes, "gmail.readonly") {
		t.Fatal("reading mail must be opt-in")
	}
	withRead := byKey(Plan(env(map[string]string{"GOOGLE_CLIENT_ID": "g", "GOOGLE_CLIENT_SECRET": "s", "GOOGLE_MAIL_READ": "true"}), files(nil)))
	if sc := withRead["google-mail"].Spec.Credentials.Scopes; sc != "https://www.googleapis.com/auth/gmail.send,https://www.googleapis.com/auth/gmail.readonly" {
		t.Fatalf("opted-in scopes %q", sc)
	}
	if strings.Contains(withRead["google-calendar"].Spec.Credentials.Scopes, "gmail") {
		t.Fatal("the opt-in applies to Gmail only")
	}
	if it := items["jira"]; it.Status != PlanNotSet || it.Spec != nil {
		t.Fatalf("unset jira must be skipped: %+v", it)
	}
}

func TestPlanRejectsWrongKeyFormat(t *testing.T) {
	e := env(map[string]string{"GITHUB_APP_CLIENT_ID": "a", "GITHUB_APP_CLIENT_SECRET": "b", "GITHUB_APP_ID": "1",
		"GITHUB_APP_LINK": "l", "GITHUB_APP_PRIVATE_KEY_FILE": "/k.pem"})
	gh := byKey(Plan(e, files(map[string]string{"/k.pem": "-----BEGIN PRIVATE KEY-----\nx\n-----END PRIVATE KEY-----"})))["github"]
	if gh.Status != PlanIncomplete || gh.Err == nil || !strings.Contains(gh.Err.Error(), "BEGIN RSA PRIVATE KEY") || gh.Spec != nil {
		t.Fatalf("a PKCS#8 key must be rejected: %+v", gh)
	}
	gh = byKey(Plan(e, files(nil)))["github"]
	if gh.Status != PlanIncomplete || !errors.Is(gh.Err, os.ErrNotExist) {
		t.Fatalf("missing key file: %+v", gh)
	}
}

// Every variable the catalog reads is documented in the Nango env template.
func TestEnvTemplateListsEveryVariable(t *testing.T) {
	tmpl, err := os.ReadFile("../../../../../infra/docker/nango/.env.example")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range EnvNames() {
		if !strings.Contains(string(tmpl), "\n"+n+"=") {
			t.Errorf("infra/docker/nango/.env.example is missing %s", n)
		}
	}
}

func TestUpsertIntegration(t *testing.T) {
	existing := map[string]bool{"slack": true}
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch {
		case r.Method == http.MethodPatch && existing[strings.TrimPrefix(r.URL.Path, "/integrations/")]:
			w.Write([]byte(`{"data":{}}`))
		case r.Method == http.MethodPatch:
			w.WriteHeader(404)
			w.Write([]byte(`{"error":{"code":"not_found"}}`))
		case r.Method == http.MethodPost && body["unique_key"] == "jira" && body["provider"] == "jira":
			w.WriteHeader(201)
			w.Write([]byte(`{"data":{}}`))
		default:
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()
	c := New(srv.URL, "sk")
	creds := &IntegrationCredentials{Type: "OAUTH2", ClientID: "a", ClientSecret: "b"}
	if created, err := c.UpsertIntegration(context.Background(), IntegrationSpec{UniqueKey: "slack", Provider: "slack", Credentials: creds}); err != nil || created {
		t.Fatalf("existing: %v %v", created, err)
	}
	if created, err := c.UpsertIntegration(context.Background(), IntegrationSpec{UniqueKey: "jira", Provider: "jira", Credentials: creds}); err != nil || !created {
		t.Fatalf("new: %v %v", created, err)
	}
	if strings.Join(calls, ",") != "PATCH /integrations/slack,PATCH /integrations/jira,POST /integrations" {
		t.Fatalf("calls %v", calls)
	}
}
