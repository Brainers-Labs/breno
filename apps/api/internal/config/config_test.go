package config

import (
	"strings"
	"testing"
)

// H1.4: production must refuse cleartext database connections.

func setBaseProdEnv(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("GLM_API_KEY", "test-key")
	t.Setenv("NEO4J_URI", "neo4j+s://graph:7687")
	t.Setenv("DB_RLS_ENFORCE", "true")
	t.Setenv("CREDENTIAL_ENCRYPTION_KEY", "test-credential-key")
	t.Setenv("DB_USER", "brainers_app")
	t.Setenv("DB_PASSWORD", "a-real-password")
	// Production refuses the graph password this repository publishes as its
	// default; a fixture that wants to be "safe production" has to say so.
	t.Setenv("NEO4J_PASSWORD", "a-real-graph-password")
}

func TestLoadConfig_ProdRejectsSSLDisable(t *testing.T) {
	setBaseProdEnv(t)
	t.Setenv("DB_SSLMODE", "disable")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("expected production to reject DB_SSLMODE=disable")
	}
}

func TestLoadConfig_ProdRejectsPlaintextNeo4j(t *testing.T) {
	setBaseProdEnv(t)
	t.Setenv("DB_SSLMODE", "require")
	t.Setenv("NEO4J_URI", "bolt://graph:7687")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("expected production to reject cleartext bolt:// Neo4j URI")
	}
}

func TestLoadConfig_ProdAcceptsTLS(t *testing.T) {
	setBaseProdEnv(t)
	t.Setenv("DB_SSLMODE", "require")
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("expected TLS production config to load, got: %v", err)
	}
	if cfg.DB.SSLMode != "require" {
		t.Errorf("expected sslmode require, got %q", cfg.DB.SSLMode)
	}
}

// The example secret in this repository ships `REPLACE_ME`. A deployment that
// applied it without editing used to boot happily with that as the key
// protecting every provider key and connector credential in the database.
func TestLoadConfig_ProdRejectsPlaceholderCredentialKey(t *testing.T) {
	setBaseProdEnv(t)
	t.Setenv("DB_SSLMODE", "require")
	t.Setenv("CREDENTIAL_ENCRYPTION_KEY", "REPLACE_ME")
	_, err := LoadConfig()
	if err == nil || !strings.Contains(err.Error(), "placeholder") {
		t.Fatalf("expected production to refuse the example placeholder key, got %v", err)
	}
}

func TestLoadConfig_ProdRejectsDefaultGraphPassword(t *testing.T) {
	setBaseProdEnv(t)
	t.Setenv("DB_SSLMODE", "require")
	t.Setenv("NEO4J_PASSWORD", DevNeo4jPassword)
	_, err := LoadConfig()
	if err == nil || !strings.Contains(err.Error(), "NEO4J_PASSWORD") {
		t.Fatalf("expected production to refuse the published Neo4j default, got %v", err)
	}
}

// A rotation in progress is a valid production configuration — the old key is
// held precisely so the values sealed with it stay readable while cmd/reseal
// walks them forward.
func TestLoadConfig_ProdAcceptsRotationKeyList(t *testing.T) {
	setBaseProdEnv(t)
	t.Setenv("DB_SSLMODE", "require")
	t.Setenv("CREDENTIAL_ENCRYPTION_KEY", "")
	t.Setenv("CREDENTIAL_ENCRYPTION_KEYS", "2:the-new-key,1:the-original-key")
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("a rotation in progress is a valid production configuration: %v", err)
	}
	if len(cfg.SecurityWarnings) != 0 {
		t.Fatalf("expected no warnings, got %v", cfg.SecurityWarnings)
	}
}

func TestLoadConfig_DevAllowsPlaintext(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("DB_SSLMODE", "disable")
	if _, err := LoadConfig(); err != nil {
		t.Fatalf("development should allow plaintext, got: %v", err)
	}
}
