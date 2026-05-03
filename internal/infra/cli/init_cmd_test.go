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
		if !sentinelHookPresent(string(groupRaw)) {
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
		if !sentinelHookPresent(string(groupRaw)) {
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
		if !sentinelHookPresent(string(raw)) {
			t.Errorf("%s missing sentinel hook after two runs", key)
		}
		// URL-based hooks (PreToolUse/PostToolUse) must not be duplicated.
		if key == "PreToolUse" || key == "PostToolUse" {
			if count := countOccurrences(string(raw), "localhost:7437"); count != 1 {
				t.Errorf("%s has %d sentinel URL entries after two runs, want 1", key, count)
			}
		}
		// Script-based hooks (SessionStart/SessionEnd) must not be duplicated.
		if key == "SessionStart" || key == "SessionEnd" {
			if count := countOccurrences(string(raw), "sentinel-session"); count != 1 {
				t.Errorf("%s has %d sentinel script entries after two runs, want 1", key, count)
			}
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
		if key == "PreToolUse" || key == "PostToolUse" {
			if count := countOccurrences(string(raw), "localhost:7437"); count != 1 {
				t.Errorf("%s has %d sentinel URL entries after two merges, want 1", key, count)
			}
		} else {
			if count := countOccurrences(string(raw), "sentinel-session"); count != 1 {
				t.Errorf("%s has %d sentinel script entries after two merges, want 1", key, count)
			}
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
		raw, ok := hooks[key]
		if !ok {
			t.Errorf("missing hook %q in sentinel.json", key)
			continue
		}
		// Each event must be an array of hook objects.
		arr, ok := raw.([]any)
		if !ok {
			t.Errorf("hook %q is not an array, got %T", key, raw)
			continue
		}
		if len(arr) == 0 {
			t.Errorf("hook %q array is empty", key)
			continue
		}
		obj, ok := arr[0].(map[string]any)
		if !ok {
			t.Errorf("hook %q[0] is not an object", key)
			continue
		}
		if obj["type"] != "command" {
			t.Errorf("hook %q[0].type = %v, want 'command'", key, obj["type"])
		}
		if _, ok := obj["bash"]; !ok {
			t.Errorf("hook %q[0] missing 'bash' field", key)
		}
		if _, ok := obj["timeoutSec"]; !ok {
			t.Errorf("hook %q[0] missing 'timeoutSec' field", key)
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

func TestWriteCopilotHooks_SessionScriptsUsePPID(t *testing.T) {
	dir := t.TempDir()
	if _, err := writeCopilotHooks(dir, 7437); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	scriptsDir := filepath.Join(dir, ".github", "hooks", "scripts")

	startContent, _ := os.ReadFile(filepath.Join(scriptsDir, "sentinel-session-start.sh"))
	startStr := string(startContent)
	if !contains(startStr, "PPID") {
		t.Error("session-start script does not use $PPID for session isolation")
	}
	if !contains(startStr, "SESSION_ID") {
		t.Error("session-start script does not generate a SESSION_ID")
	}
	if !contains(startStr, "nohup") {
		t.Error("session-start script does not auto-start sentinel daemon on-demand")
	}
	if !contains(startStr, "/health") {
		t.Error("session-start script does not health-check the daemon before starting")
	}

	endContent, _ := os.ReadFile(filepath.Join(scriptsDir, "sentinel-session-end.sh"))
	if !contains(string(endContent), "PPID") {
		t.Error("session-end script does not read $PPID session file")
	}
	if !contains(string(endContent), "rm -f") {
		t.Error("session-end script does not clean up session temp file")
	}

	// Tool hooks must also read the session file.
	for _, name := range []string{"sentinel-pre-tool-use.sh", "sentinel-post-tool-use.sh"} {
		content, _ := os.ReadFile(filepath.Join(scriptsDir, name))
		if !contains(string(content), "PPID") {
			t.Errorf("%s does not reference $PPID session file", name)
		}
		if !contains(string(content), "SESSION_ID") {
			t.Errorf("%s does not inject SESSION_ID into payload", name)
		}
	}
}

func TestWriteCopilotHooks_SessionStartTimeout(t *testing.T) {
	dir := t.TempDir()
	if _, err := writeCopilotHooks(dir, 7437); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var parsed map[string]any
	readJSON(t, filepath.Join(dir, ".github", "hooks", "sentinel.json"), &parsed)
	hooks := parsed["hooks"].(map[string]any)

	arr := hooks["sessionStart"].([]any)
	obj := arr[0].(map[string]any)
	// sessionStart must have a generous timeout to cover daemon cold-start.
	ts, ok := obj["timeoutSec"].(float64)
	if !ok {
		t.Fatal("sessionStart timeoutSec missing or wrong type")
	}
	if ts < 20 {
		t.Errorf("sessionStart timeoutSec = %v, want >= 20 to cover daemon startup", ts)
	}
}

func TestWriteClaudeHookScripts(t *testing.T) {
	dir := t.TempDir()
	if err := writeClaudeHookScripts(dir, 7437); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	scriptsDir := filepath.Join(dir, claudeHookScriptDir)

	for _, name := range []string{"sentinel-session-start.sh", "sentinel-session-end.sh"} {
		path := filepath.Join(scriptsDir, name)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("script %s not found: %v", name, err)
		}
		if info.Mode()&0o111 == 0 {
			t.Errorf("script %s is not executable", name)
		}
		content := string(must(os.ReadFile(path)))
		if !contains(content, "#!/usr/bin/env bash") {
			t.Errorf("script %s missing shebang", name)
		}
		if !contains(content, "localhost:7437") {
			t.Errorf("script %s missing daemon URL", name)
		}
	}

	// Session-start must handle daemon on-demand startup and inject additionalContext.
	startContent := string(must(os.ReadFile(filepath.Join(scriptsDir, "sentinel-session-start.sh"))))
	if !contains(startContent, "nohup") {
		t.Error("session-start script does not auto-start daemon")
	}
	if !contains(startContent, "/health") {
		t.Error("session-start script does not poll daemon health")
	}
	if !contains(startContent, "additionalContext") {
		t.Error("session-start script does not emit additionalContext for Claude")
	}
	if !contains(startContent, "git rev-parse") {
		t.Error("session-start script does not detect git branch for additionalContext")
	}
}

func TestWriteClaudeHookScripts_Idempotent(t *testing.T) {
	dir := t.TempDir()
	if err := writeClaudeHookScripts(dir, 7437); err != nil {
		t.Fatal(err)
	}
	// Second call must not fail (overwrites are fine).
	if err := writeClaudeHookScripts(dir, 7437); err != nil {
		t.Fatalf("second call failed: %v", err)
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

// sentinelHookPresent returns true if the serialised hook group JSON contains a
// sentinel registration — either via HTTP URL (PreToolUse/PostToolUse) or via a
// reference to the sentinel script path (SessionStart/SessionEnd).
func sentinelHookPresent(raw string) bool {
	return containsStr(raw, "localhost:") || containsStr(raw, claudeHookScriptDir+"/sentinel")
}

// must panics if err is non-nil; for use in tests where errors are unexpected.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
