package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigLoadAndSave(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "brainers-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	cfgFile := filepath.Join(tempDir, "config.yaml")

	manager, err := NewManager(cfgFile)
	if err != nil {
		t.Fatalf("failed to create manager: %v", err)
	}

	fc, err := manager.Load()
	if err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	if fc.Version != 1 {
		t.Errorf("expected version 1, got %d", fc.Version)
	}

	if fc.DefaultProfile != "local" {
		t.Errorf("expected default profile 'local', got %s", fc.DefaultProfile)
	}

	// Modify config
	err = manager.Set("default_profile", "production")
	if err != nil {
		t.Fatalf("failed to set default_profile: %v", err)
	}

	err = manager.Save()
	if err != nil {
		t.Fatalf("failed to save config: %v", err)
	}

	// Reload config
	manager2, err := NewManager(cfgFile)
	if err != nil {
		t.Fatalf("failed to recreate manager: %v", err)
	}

	fc2, err := manager2.Load()
	if err != nil {
		t.Fatalf("failed to reload config: %v", err)
	}

	if fc2.DefaultProfile != "production" {
		t.Errorf("expected reloaded default profile 'production', got %s", fc2.DefaultProfile)
	}
}
