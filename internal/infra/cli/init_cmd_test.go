package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/vardotech/sentinel/internal/infra/config"
)

func TestInitCmd_ClaudeCodeSetup(t *testing.T) {
	dir := t.TempDir()
	port := 7437

	settingsPath := filepath.Join(dir, ".claude", "settings.json")
	status, err := writeClaudeSettings(settingsPath, port)
	if err != nil {
		t.Fatalf("writeClaudeSettings failed: %v", err)
	}
	if status != "configured" {
		t.Fatalf("expected status 'configured', got %q", status)
	}

	// Verify file exists and is valid JSON.
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("reading settings: %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	// Verify hooks key exists.
	hooks, ok := parsed["hooks"]
	if !ok {
		t.Fatal("missing 'hooks' key")
	}
	hooksMap, ok := hooks.(map[string]any)
	if !ok {
		t.Fatal("hooks is not a map")
	}

	// Verify all four hook types exist.
	for _, key := range []string{"PreToolUse", "PostToolUse", "SessionStart", "SessionEnd"} {
		if _, ok := hooksMap[key]; !ok {
			t.Errorf("missing hook type %q", key)
		}
	}

	// Verify the URL contains the correct port.
	raw, _ := json.Marshal(hooks)
	if got := string(raw); !contains(got, "localhost:7437") {
		t.Errorf("hooks JSON does not contain localhost:7437: %s", got)
	}
}

func TestInitCmd_ClaudeCodeMerge(t *testing.T) {
	dir := t.TempDir()
	port := 7437

	claudeDir := filepath.Join(dir, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Write existing settings with a custom key.
	existing := map[string]any{
		"customKey": "customValue",
		"permissions": map[string]any{
			"allow": []any{"Read", "Write"},
		},
	}
	data, _ := json.MarshalIndent(existing, "", "  ")
	settingsPath := filepath.Join(claudeDir, "settings.json")
	if err := os.WriteFile(settingsPath, data, 0o644); err != nil {
		t.Fatal(err)
	}

	status, err := writeClaudeSettings(settingsPath, port)
	if err != nil {
		t.Fatalf("writeClaudeSettings failed: %v", err)
	}
	if status != "configured" {
		t.Fatalf("expected status 'configured', got %q", status)
	}

	// Re-read and verify merge.
	merged, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(merged, &parsed); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	// Custom key preserved.
	if v, ok := parsed["customKey"]; !ok || v != "customValue" {
		t.Error("customKey was not preserved during merge")
	}

	// Permissions preserved.
	if _, ok := parsed["permissions"]; !ok {
		t.Error("permissions key was not preserved during merge")
	}

	// Hooks added.
	if _, ok := parsed["hooks"]; !ok {
		t.Error("hooks key was not added")
	}
}

func TestInitCmd_CopilotCLISetup(t *testing.T) {
	dir := t.TempDir()
	port := 7437

	status, err := writeCopilotHooks(dir, port)
	if err != nil {
		t.Fatalf("writeCopilotHooks failed: %v", err)
	}
	if status != "configured" {
		t.Fatalf("expected status 'configured', got %q", status)
	}

	// Verify sentinel.json.
	configPath := filepath.Join(dir, ".github", "hooks", "sentinel.json")
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("reading sentinel.json: %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	if v, ok := parsed["version"]; !ok || v != float64(1) {
		t.Errorf("expected version 1, got %v", v)
	}

	hooks, ok := parsed["hooks"].(map[string]any)
	if !ok {
		t.Fatal("hooks key missing or wrong type")
	}
	for _, key := range []string{"preToolUse", "postToolUse", "sessionStart", "sessionEnd"} {
		if _, ok := hooks[key]; !ok {
			t.Errorf("missing hook %q in sentinel.json", key)
		}
	}

	// Verify scripts exist and are executable.
	scripts := []string{
		"sentinel-pre-tool-use.sh",
		"sentinel-post-tool-use.sh",
		"sentinel-session-start.sh",
		"sentinel-session-end.sh",
	}
	scriptsDir := filepath.Join(dir, ".github", "hooks", "scripts")
	for _, s := range scripts {
		path := filepath.Join(scriptsDir, s)
		info, err := os.Stat(path)
		if err != nil {
			t.Errorf("script %s not found: %v", s, err)
			continue
		}
		if info.Mode()&0o111 == 0 {
			t.Errorf("script %s is not executable", s)
		}

		content, _ := os.ReadFile(path)
		if !contains(string(content), "#!/usr/bin/env bash") {
			t.Errorf("script %s missing shebang", s)
		}
		if !contains(string(content), "localhost:7437") {
			t.Errorf("script %s missing localhost:7437", s)
		}
	}
}

func TestInitCmd_AlreadyConfigured(t *testing.T) {
	t.Run("claude", func(t *testing.T) {
		dir := t.TempDir()
		port := 7437

		// First setup.
		settingsPath := filepath.Join(dir, ".claude", "settings.json")
		status, err := writeClaudeSettings(settingsPath, port)
		if err != nil {
			t.Fatal(err)
		}
		if status != "configured" {
			t.Fatalf("first run: expected 'configured', got %q", status)
		}

		// Second run should detect already configured.
		status, err = writeClaudeSettings(settingsPath, port)
		if err != nil {
			t.Fatal(err)
		}
		if status != "already configured" {
			t.Fatalf("second run: expected 'already configured', got %q", status)
		}
	})

	t.Run("copilot", func(t *testing.T) {
		dir := t.TempDir()
		port := 7437

		// First setup.
		status, err := writeCopilotHooks(dir, port)
		if err != nil {
			t.Fatal(err)
		}
		if status != "configured" {
			t.Fatalf("first run: expected 'configured', got %q", status)
		}

		// Second run should detect already configured.
		status, err = writeCopilotHooks(dir, port)
		if err != nil {
			t.Fatal(err)
		}
		if status != "already configured" {
			t.Fatalf("second run: expected 'already configured', got %q", status)
		}
	})
}

func TestInitCmd_CustomPort(t *testing.T) {
	dir := t.TempDir()
	port := 9999

	settingsPath := filepath.Join(dir, ".claude", "settings.json")
	_, err := writeClaudeSettings(settingsPath, port)
	if err != nil {
		t.Fatal(err)
	}

	data, _ := os.ReadFile(settingsPath)
	if !contains(string(data), "localhost:9999") {
		t.Error("custom port 9999 not found in output")
	}
}

func TestInitCmd_CobraCommand(t *testing.T) {
	cfg := config.Default()
	deps := &Dependencies{Config: &cfg}
	cmd := newInitCmd(deps)

	if cmd.Use != "init" {
		t.Errorf("expected Use='init', got %q", cmd.Use)
	}
	if cmd.Short == "" {
		t.Error("Short description is empty")
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && containsStr(s, substr)
}

func containsStr(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
