package config

import "testing"

// H1.4: production must refuse cleartext database connections.

func setBaseProdEnv(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("GLM_API_KEY", "test-key")
	t.Setenv("NEO4J_URI", "neo4j+s://graph:7687")
	t.Setenv("DB_RLS_ENFORCE", "true")
	t.Setenv("CREDENTIAL_ENCRYPTION_KEY", "test-credential-key")
	t.Setenv("DB_USER", "brainers_app")
	t.Setenv("DB_PASSWORD", "a-real-password")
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

func TestLoadConfig_DevAllowsPlaintext(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("DB_SSLMODE", "disable")
	if _, err := LoadConfig(); err != nil {
		t.Fatalf("development should allow plaintext, got: %v", err)
	}
}
