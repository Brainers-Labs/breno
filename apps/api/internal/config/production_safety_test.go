package config

import (
	"errors"
	"strings"
	"testing"
)

// Production fail-fast: RLS enforced, credentials encrypted at rest, no dev
// DB password, and a DB role that cannot bypass RLS.

func TestLoadConfig_ProdRequiresRLSEnforce(t *testing.T) {
	setBaseProdEnv(t)
	t.Setenv("DB_SSLMODE", "require")
	t.Setenv("DB_RLS_ENFORCE", "false")
	_, err := LoadConfig()
	if err == nil || !strings.Contains(err.Error(), "DB_RLS_ENFORCE") {
		t.Fatalf("expected production to refuse DB_RLS_ENFORCE=false, got %v", err)
	}
}

func TestLoadConfig_ProdRequiresCredentialKey(t *testing.T) {
	setBaseProdEnv(t)
	t.Setenv("DB_SSLMODE", "require")
	t.Setenv("CREDENTIAL_ENCRYPTION_KEY", "")
	_, err := LoadConfig()
	if err == nil || !strings.Contains(err.Error(), "CREDENTIAL_ENCRYPTION_KEY") {
		t.Fatalf("expected production to refuse a missing CREDENTIAL_ENCRYPTION_KEY, got %v", err)
	}
}

func TestLoadConfig_ProdRejectsDevRolePassword(t *testing.T) {
	setBaseProdEnv(t)
	t.Setenv("DB_SSLMODE", "require")
	t.Setenv("DB_PASSWORD", DevAppRolePassword)
	_, err := LoadConfig()
	if err == nil || !strings.Contains(err.Error(), "DB_PASSWORD") {
		t.Fatalf("expected production to refuse the dev role password, got %v", err)
	}
}

func TestLoadConfig_ProdSafeHasNoWarnings(t *testing.T) {
	setBaseProdEnv(t)
	t.Setenv("DB_SSLMODE", "require")
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("expected safe production config to load, got %v", err)
	}
	if len(cfg.SecurityWarnings) != 0 {
		t.Fatalf("expected no warnings, got %v", cfg.SecurityWarnings)
	}
}

func TestLoadConfig_DevToleratesButWarns(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("DB_SSLMODE", "disable")
	t.Setenv("DB_RLS_ENFORCE", "false")
	t.Setenv("CREDENTIAL_ENCRYPTION_KEY", "")
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("development must keep booting, got %v", err)
	}
	joined := strings.Join(cfg.SecurityWarnings, "\n")
	if !strings.Contains(joined, "DB_RLS_ENFORCE") || !strings.Contains(joined, "CREDENTIAL_ENCRYPTION_KEY") {
		t.Fatalf("expected warnings for RLS and the credential key, got %v", cfg.SecurityWarnings)
	}
}

func TestCheckProductionSafety_Rules(t *testing.T) {
	// neo4j is the graph password every case supplies unless it is testing
	// that rule itself: production refuses an empty one, so a fixture that
	// left it out would be refused for a reason the case is not about.
	const neo4j = "a-real-graph-password"
	safe := func(env string) safetyInputs {
		return safetyInputs{Env: env, RLSEnforce: true, CredentialKey: "k", DBUser: "brainers_app", DBPassword: "p", Neo4jPassword: neo4j}
	}
	cases := []struct {
		name      string
		in        func() safetyInputs
		wantErr   bool
		wantWarns int
	}{
		{"prod all good", func() safetyInputs { return safe("production") }, false, 0},
		{"prod case-insensitive", func() safetyInputs { in := safe("Production"); in.RLSEnforce = false; return in }, true, 0},
		{"prod no rls", func() safetyInputs { in := safe("production"); in.RLSEnforce = false; return in }, true, 0},
		{"prod no key", func() safetyInputs { in := safe("production"); in.CredentialKey = "  "; return in }, true, 0},
		{"prod dev password", func() safetyInputs { in := safe("production"); in.DBPassword = DevAppRolePassword; return in }, true, 0},
		{"prod placeholder key", func() safetyInputs { in := safe("production"); in.CredentialKey = "REPLACE_ME"; return in }, true, 0},
		{"prod placeholder in the rotation list",
			func() safetyInputs {
				in := safe("production")
				in.CredentialKey = ""
				in.CredentialKeys = "2:REPLACE_ME,1:original"
				return in
			}, true, 0},
		{"prod malformed rotation list",
			func() safetyInputs {
				in := safe("production")
				in.CredentialKey = ""
				in.CredentialKeys = "2:new,old"
				return in
			}, true, 0},
		{"prod rotation list with no entries",
			func() safetyInputs {
				in := safe("production")
				in.CredentialKey = ""
				in.CredentialKeys = ","
				return in
			}, true, 0},
		{"prod neo4j default", func() safetyInputs { in := safe("production"); in.Neo4jPassword = ""; return in }, true, 0},
		{"prod neo4j compose default", func() safetyInputs { in := safe("production"); in.Neo4jPassword = DevNeo4jPassword; return in }, true, 0},
		{"prod neo4j placeholder", func() safetyInputs { in := safe("production"); in.Neo4jPassword = "REPLACE_ME"; return in }, true, 0},
		{"prod placeholder jwt",
			func() safetyInputs {
				in := safe("production")
				in.JWTSecret = "REPLACE_ME_generate_with_openssl_rand_base64_48"
				return in
			}, true, 0},
		// Empty is the JWT provider's to refuse, not this function's: it is
		// the one that knows what the signing key has to be.
		{"prod empty jwt is left to the jwt provider",
			func() safetyInputs { in := safe("production"); in.JWTSecret = ""; return in }, false, 0},
		// A rotation list the operator has not finished migrating is still a
		// valid configuration: the old key is held precisely so the values it
		// sealed stay readable.
		{"prod mid-rotation", func() safetyInputs {
			in := safe("production")
			in.CredentialKey = ""
			in.CredentialKeys = "2:the-new-key,1:the-original-key"
			return in
		}, false, 0},
		// A single key containing a colon is a key, not a malformed list: only
		// the list variable has a syntax to get wrong.
		{"prod single key containing a colon", func() safetyInputs { in := safe("production"); in.CredentialKey = "aa:bb:cc"; return in }, false, 0},
		{"staging warns", func() safetyInputs {
			return safetyInputs{Env: "staging", DBUser: "brainers_app", DBPassword: DevAppRolePassword}
		}, false, 4},
		{"dev all good", func() safetyInputs { return safe("development") }, false, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			warns, err := checkProductionSafety(c.in())
			if (err != nil) != c.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, c.wantErr)
			}
			if len(warns) != c.wantWarns {
				t.Fatalf("warnings = %v, want %d", warns, c.wantWarns)
			}
		})
	}
}

// The staging case above only counts warnings; this pins down which ones, so
// the count cannot stay right while the reasons change.
func TestCheckProductionSafety_NamesEveryProblem(t *testing.T) {
	warns, err := checkProductionSafety(safetyInputs{Env: "staging", DBUser: "brainers_app", DBPassword: DevAppRolePassword})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(warns, "\n")
	for _, want := range []string{"DB_RLS_ENFORCE", "CREDENTIAL_ENCRYPTION_KEY", "DB_PASSWORD", "NEO4J_PASSWORD"} {
		if !strings.Contains(joined, want) {
			t.Errorf("no warning names %s:\n%s", want, joined)
		}
	}
}

func TestCheckDBRole(t *testing.T) {
	if _, err := CheckDBRole("production", "postgres", true, false); !errors.Is(err, ErrUnsafeDBRole) {
		t.Fatalf("production superuser must be refused, got %v", err)
	}
	if _, err := CheckDBRole("production", "svc", false, true); !errors.Is(err, ErrUnsafeDBRole) {
		t.Fatalf("production BYPASSRLS must be refused, got %v", err)
	}
	if w, err := CheckDBRole("production", "brainers_app", false, false); err != nil || w != "" {
		t.Fatalf("production brainers_app must pass, got %q %v", w, err)
	}
	w, err := CheckDBRole("development", "postgres", true, false)
	if err != nil || !strings.Contains(w, "superuser") {
		t.Fatalf("development superuser must warn, not fail: %q %v", w, err)
	}
}
