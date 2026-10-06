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
	cases := []struct {
		name      string
		env       string
		rls       bool
		key, pass string
		wantErr   bool
		wantWarns int
	}{
		{"prod all good", "production", true, "k", "p", false, 0},
		{"prod case-insensitive", "Production", false, "k", "p", true, 0},
		{"prod no rls", "production", false, "k", "p", true, 0},
		{"prod no key", "production", true, "  ", "p", true, 0},
		{"prod dev password", "production", true, "k", DevAppRolePassword, true, 0},
		{"staging warns", "staging", false, "", DevAppRolePassword, false, 3},
		{"dev all good", "development", true, "k", "p", false, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			warns, err := checkProductionSafety(c.env, c.rls, c.key, "brainers_app", c.pass)
			if (err != nil) != c.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, c.wantErr)
			}
			if len(warns) != c.wantWarns {
				t.Fatalf("warnings = %v, want %d", warns, c.wantWarns)
			}
		})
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
