package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/vardotech/sentinel/internal/infra/config"
)

// --- writeClaudeSettings ---

func TestWriteClaudeSettings_FreshFile(t *testing.T) {
	dir := t.TempDir()
	settingsPath := filepath.Join(dir, ".claude", "settings.json")

	status, err := writeClaudeSettings(settingsPath, 7437)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != "configured" {
		t.Fatalf("expected 'configured', got %q", status)
	}

	data, _ := os.ReadFile(settingsPath)
	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	hooksMap := requireHooksMap(t, parsed)
	for _, key := range []string{"PreToolUse", "PostToolUse", "SessionStart", "SessionEnd"} {
		if _, ok := hooksMap[key]; !ok {
			t.Errorf("missing hook event type %q", key)
		}
	}
	raw, _ := json.Marshal(hooksMap)
	if !contains(string(raw), "localhost:7437") {
		t.Error("hooks do not reference localhost:7437")
	}
}

func TestWriteClaudeSettings_PreservesTopLevelKeys(t *testing.T) {
	dir := t.TempDir()
	claudeDir := filepath.Join(dir, ".claude")
	_ = os.MkdirAll(claudeDir, 0o755)

	initial := map[string]any{
		"customKey": "customValue",
		"permissions": map[string]any{
			"allow": []any{"Read", "Write"},
		},
	}
	settingsPath := filepath.Join(claudeDir, "settings.json")
	writeJSON(t, settingsPath, initial)

	if _, err := writeClaudeSettings(settingsPath, 7437); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var parsed map[string]any
	readJSON(t, settingsPath, &parsed)

	if v, ok := parsed["customKey"]; !ok || v != "customValue" {
		t.Error("customKey was not preserved")
	}
	if _, ok := parsed["permissions"]; !ok {
		t.Error("permissions key was not preserved")
	}
	if _, ok := parsed["hooks"]; !ok {
		t.Error("hooks key was not added")
	}
}

func TestWriteClaudeSettings_PreservesExistingHookGroups(t *testing.T) {
	dir := t.TempDir()
	claudeDir := filepath.Join(dir, ".claude")
	_ = os.MkdirAll(claudeDir, 0o755)

	// Developer has their own PreToolUse hook.
	devHook := map[string]any{
		"matcher": "Bash",
		"hooks": []any{
			map[string]any{"type": "command", "command": "security-check.sh"},
		},
	}
	initial := map[string]any{
		"hooks": map[string]any{
			"PreToolUse": []any{devHook},
		},
	}
	settingsPath := filepath.Join(claudeDir, "settings.json")
	writeJSON(t, settingsPath, initial)

	status, err := writeClaudeSettings(settingsPath, 7437)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != "configured" {
		t.Fatalf("expected 'configured', got %q", status)
	}

	var parsed map[string]any
	readJSON(t, settingsPath, &parsed)
	hooksMap := requireHooksMap(t, parsed)

	preToolUse := toAnySlice(hooksMap["PreToolUse"])
	if len(preToolUse) < 2 {
		t.Fatalf("PreToolUse should have at least 2 groups (dev + sentinel), got %d", len(preToolUse))
	}

	// Developer's hook must be first (preserved, not replaced).
	firstGroup, ok := preToolUse[0].(map[string]any)
	if !ok {
		t.Fatal("first PreToolUse group is not a map")
	}
	if firstGroup["matcher"] != "Bash" {
		t.Errorf("developer hook not preserved as first entry; got matcher=%v", firstGroup["matcher"])
	}

	// Sentinel's hook must be appended after.
	raw, _ := json.Marshal(preToolUse[1:])
	if !contains(string(raw), "localhost:7437") {
		t.Error("sentinel hook not appended to PreToolUse")
	}

	// Other event types should also have sentinel hooks.
	for _, key := range []string{"PostToolUse", "SessionStart", "SessionEnd"} {
		groups := toAnySlice(hooksMap[key])
		groupRaw, _ := json.Marshal(groups)
		if !contains(string(groupRaw), "localhost:7437") {
			t.Errorf("sentinel hook missing from %s", key)
		}
	}
}

func TestWriteClaudeSettings_PartiallyConfigured(t *testing.T) {
	dir := t.TempDir()
	claudeDir := filepath.Join(dir, ".claude")
	_ = os.MkdirAll(claudeDir, 0o755)

	// Sentinel already in PreToolUse only.
	initial := map[string]any{
		"hooks": map[string]any{
			"PreToolUse": []any{
				map[string]any{
					"matcher": "",
					"hooks": []any{
						map[string]any{"type": "http", "url": "http://localhost:7437/hooks/pre-tool-use"},
					},
				},
			},
		},
	}
	settingsPath := filepath.Join(claudeDir, "settings.json")
	writeJSON(t, settingsPath, initial)

	status, err := writeClaudeSettings(settingsPath, 7437)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Something changed (PostToolUse, SessionStart, SessionEnd added).
	if status != "configured" {
		t.Fatalf("expected 'configured' for partial setup, got %q", status)
	}

	var parsed map[string]any
	readJSON(t, settingsPath, &parsed)
	hooksMap := requireHooksMap(t, parsed)

	// PreToolUse must NOT have a duplicate sentinel entry.
	preGroups := toAnySlice(hooksMap["PreToolUse"])
	raw, _ := json.Marshal(preGroups)
	count := countOccurrences(string(raw), "localhost:7437")
	if count != 1 {
		t.Errorf("PreToolUse has %d sentinel entries, want exactly 1", count)
	}

	// Missing event types must now have sentinel.
	for _, key := range []string{"PostToolUse", "SessionStart", "SessionEnd"} {
		groups := toAnySlice(hooksMap[key])
		groupRaw, _ := json.Marshal(groups)
		if !contains(string(groupRaw), "localhost:7437") {
			t.Errorf("sentinel hook missing from %s after partial update", key)
		}
	}
}

func TestWriteClaudeSettings_AlreadyConfigured(t *testing.T) {
	dir := t.TempDir()
	settingsPath := filepath.Join(dir, ".claude", "settings.json")

	if _, err := writeClaudeSettings(settingsPath, 7437); err != nil {
		t.Fatalf("first run: %v", err)
	}

	status, err := writeClaudeSettings(settingsPath, 7437)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if status != "already configured" {
		t.Fatalf("expected 'already configured', got %q", status)
	}
}

func TestWriteClaudeSettings_AlreadyConfigured_NoDuplicates(t *testing.T) {
	dir := t.TempDir()
	settingsPath := filepath.Join(dir, ".claude", "settings.json")

	if _, err := writeClaudeSettings(settingsPath, 7437); err != nil {
		t.Fatal(err)
	}
	if _, err := writeClaudeSettings(settingsPath, 7437); err != nil {
		t.Fatal(err)
	}

	var parsed map[string]any
	readJSON(t, settingsPath, &parsed)
	hooksMap := requireHooksMap(t, parsed)

	for _, key := range []string{"PreToolUse", "PostToolUse", "SessionStart", "SessionEnd"} {
		groups := toAnySlice(hooksMap[key])
		raw, _ := json.Marshal(groups)
		if count := countOccurrences(string(raw), "localhost:7437"); count != 1 {
			t.Errorf("%s has %d sentinel entries after two runs, want 1", key, count)
		}
	}
}

func TestWriteClaudeSettings_MalformedHooksKey(t *testing.T) {
	dir := t.TempDir()
	claudeDir := filepath.Join(dir, ".claude")
	_ = os.MkdirAll(claudeDir, 0o755)

	// hooks is a string, not a map.
	initial := map[string]any{"hooks": "not-a-map"}
	settingsPath := filepath.Join(claudeDir, "settings.json")
	writeJSON(t, settingsPath, initial)

	status, err := writeClaudeSettings(settingsPath, 7437)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != "configured" {
		t.Fatalf("expected 'configured', got %q", status)
	}

	var parsed map[string]any
	readJSON(t, settingsPath, &parsed)
	requireHooksMap(t, parsed)
}

func TestWriteClaudeSettings_CustomPort(t *testing.T) {
	dir := t.TempDir()
	settingsPath := filepath.Join(dir, ".claude", "settings.json")

	if _, err := writeClaudeSettings(settingsPath, 9999); err != nil {
		t.Fatal(err)
	}

	data, _ := os.ReadFile(settingsPath)
	if !contains(string(data), "localhost:9999") {
		t.Error("custom port 9999 not found in output")
	}
}

// --- mergeClaudeHooks ---

func TestMergeClaudeHooks_NilInput(t *testing.T) {
	merged, changed := mergeClaudeHooks(nil, 7437)
	if !changed {
		t.Error("expected changed=true for nil input")
	}
	for _, key := range []string{"PreToolUse", "PostToolUse", "SessionStart", "SessionEnd"} {
		if _, ok := merged[key]; !ok {
			t.Errorf("missing %s in merged result", key)
		}
	}
}

func TestMergeClaudeHooks_EmptyMap(t *testing.T) {
	merged, changed := mergeClaudeHooks(map[string]any{}, 7437)
	if !changed {
		t.Error("expected changed=true for empty map")
	}
	if len(merged) != 4 {
		t.Errorf("expected 4 event types, got %d", len(merged))
	}
}

func TestMergeClaudeHooks_PreservesUnknownEventTypes(t *testing.T) {
	existing := map[string]any{
		"CustomEvent": []any{
			map[string]any{"matcher": "foo", "hooks": []any{}},
		},
	}
	merged, _ := mergeClaudeHooks(existing, 7437)
	if _, ok := merged["CustomEvent"]; !ok {
		t.Error("unknown event type CustomEvent was not preserved")
	}
}

func TestMergeClaudeHooks_NoDuplicateOnRerun(t *testing.T) {
	// Simulate running init twice.
	first, _ := mergeClaudeHooks(nil, 7437)
	second, changed := mergeClaudeHooks(first, 7437)

	if changed {
		t.Error("expected changed=false when all event types already have sentinel")
	}

	for _, key := range []string{"PreToolUse", "PostToolUse", "SessionStart", "SessionEnd"} {
		groups := toAnySlice(second[key])
		raw, _ := json.Marshal(groups)
		if count := countOccurrences(string(raw), "localhost:7437"); count != 1 {
			t.Errorf("%s has %d sentinel entries after two merges, want 1", key, count)
		}
	}
}

// --- writeCopilotHooks ---

func TestWriteCopilotHooks_FreshSetup(t *testing.T) {
	dir := t.TempDir()

	status, err := writeCopilotHooks(dir, 7437)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != "configured" {
		t.Fatalf("expected 'configured', got %q", status)
	}

	configPath := filepath.Join(dir, ".github", "hooks", "sentinel.json")
	var parsed map[string]any
	readJSON(t, configPath, &parsed)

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

func TestWriteCopilotHooks_AlreadyConfigured(t *testing.T) {
	dir := t.TempDir()

	if _, err := writeCopilotHooks(dir, 7437); err != nil {
		t.Fatal(err)
	}
	status, err := writeCopilotHooks(dir, 7437)
	if err != nil {
		t.Fatal(err)
	}
	if status != "already configured" {
		t.Fatalf("expected 'already configured', got %q", status)
	}
}

// --- newInitCmd ---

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

// --- helpers ---

func requireHooksMap(t *testing.T, parsed map[string]any) map[string]any {
	t.Helper()
	h, ok := parsed["hooks"]
	if !ok {
		t.Fatal("missing 'hooks' key in settings")
	}
	m, ok := h.(map[string]any)
	if !ok {
		t.Fatalf("'hooks' is not a map, got %T", h)
	}
	return m
}

func writeJSON(t *testing.T, path string, v any) {
	t.Helper()
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatalf("marshalling JSON: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}
}

func countOccurrences(s, substr string) int {
	count := 0
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			count++
			i += len(substr) - 1
		}
	}
	return count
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
