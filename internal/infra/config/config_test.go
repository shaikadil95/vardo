package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDefault(t *testing.T) {
	cfg := Default()
	if cfg.General.SessionTimeout != 30*time.Minute {
		t.Errorf("expected 30m timeout, got %v", cfg.General.SessionTimeout)
	}
	if cfg.Hooks.Port != 7437 {
		t.Errorf("expected port 7437, got %d", cfg.Hooks.Port)
	}
	if cfg.Recap.NoiseFilter != "moderate" {
		t.Errorf("expected moderate, got %s", cfg.Recap.NoiseFilter)
	}
	if cfg.General.RetentionDays != 90 {
		t.Errorf("expected 90 days, got %d", cfg.General.RetentionDays)
	}
}

func TestLoadFrom_NonExistent(t *testing.T) {
	cfg, err := LoadFrom("/nonexistent/path.toml")
	if err != nil {
		t.Fatal(err)
	}
	// Should return defaults
	if cfg.Hooks.Port != 7437 {
		t.Errorf("expected default port, got %d", cfg.Hooks.Port)
	}
}

func TestLoadFrom_ValidConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")

	content := `
[general]
session_timeout = "1h"
retention_days = 30

[hooks]
port = 9000
mode = "enforce"

[recap]
noise_filter = "aggressive"
shell_history = false
exclude_patterns = ["*.log", "tmp/**"]

[commit]
format = "conventional"
include_session_id = false
max_subject_len = 50
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.General.SessionTimeout != time.Hour {
		t.Errorf("got %v, want 1h", cfg.General.SessionTimeout)
	}
	if cfg.General.RetentionDays != 30 {
		t.Errorf("got %d, want 30", cfg.General.RetentionDays)
	}
	if cfg.Hooks.Port != 9000 {
		t.Errorf("got %d, want 9000", cfg.Hooks.Port)
	}
	if cfg.Hooks.Mode != "enforce" {
		t.Errorf("got %s, want enforce", cfg.Hooks.Mode)
	}
	if cfg.Recap.NoiseFilter != "aggressive" {
		t.Errorf("got %s, want aggressive", cfg.Recap.NoiseFilter)
	}
	if cfg.Recap.ShellHistory != false {
		t.Error("shell_history should be false")
	}
	if len(cfg.Recap.ExcludePatterns) != 2 {
		t.Errorf("got %d patterns, want 2", len(cfg.Recap.ExcludePatterns))
	}
	if cfg.Commit.IncludeSessionID != false {
		t.Error("include_session_id should be false")
	}
	if cfg.Commit.MaxSubjectLen != 50 {
		t.Errorf("got %d, want 50", cfg.Commit.MaxSubjectLen)
	}
}

func TestLoadFrom_PartialConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")

	// Only set port, rest should be defaults
	content := `
[hooks]
port = 8080
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Hooks.Port != 8080 {
		t.Errorf("got %d, want 8080", cfg.Hooks.Port)
	}
	// Defaults preserved
	if cfg.General.SessionTimeout != 30*time.Minute {
		t.Errorf("default timeout should be 30m, got %v", cfg.General.SessionTimeout)
	}
	if cfg.Recap.ShellHistory != true {
		t.Error("default shell_history should be true")
	}
}

func TestDatabasePath(t *testing.T) {
	cfg := Default()
	dbPath := cfg.DatabasePath()
	if !filepath.IsAbs(dbPath) {
		t.Errorf("expected absolute path, got %s", dbPath)
	}
	if filepath.Base(dbPath) != "sessions.db" {
		t.Errorf("expected sessions.db, got %s", filepath.Base(dbPath))
	}
}
