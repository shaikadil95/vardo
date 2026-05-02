package detector

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetect_NoAgents(t *testing.T) {
	// Use a clean temp dir with no agent directories and a sanitized PATH
	// to avoid picking up real binaries on the host.
	projectRoot := t.TempDir()

	t.Setenv("CLAUDE_CODE", "")
	t.Setenv("GITHUB_COPILOT", "")
	t.Setenv("VSCODE_PID", "")
	t.Setenv("CURSOR_SESSION", "")
	// Use an empty PATH so LookPath finds nothing.
	t.Setenv("PATH", "")
	// Override HOME so ~/.copilot/ check doesn't find real host directory.
	t.Setenv("HOME", t.TempDir())

	agents := Detect(projectRoot)
	if len(agents) != 0 {
		t.Errorf("expected no agents, got %d: %+v", len(agents), agents)
	}
}

func TestDetect_ClaudeViaEnv(t *testing.T) {
	projectRoot := t.TempDir()

	t.Setenv("CLAUDE_CODE", "1")
	t.Setenv("GITHUB_COPILOT", "")
	t.Setenv("VSCODE_PID", "")
	t.Setenv("CURSOR_SESSION", "")
	t.Setenv("PATH", "")

	agents := Detect(projectRoot)

	var claude *DetectedAgent
	for i := range agents {
		if agents[i].Name == "claude" {
			claude = &agents[i]
			break
		}
	}
	if claude == nil {
		t.Fatal("expected claude to be detected")
	}
	if claude.Confidence != "high" {
		t.Errorf("expected high confidence, got %s", claude.Confidence)
	}
	if claude.ConfigPath != ".claude/settings.json" {
		t.Errorf("expected ConfigPath .claude/settings.json, got %s", claude.ConfigPath)
	}
	assertContains(t, claude.Indicators, "env:CLAUDE_CODE")
}

func TestDetect_CopilotViaDirectory(t *testing.T) {
	projectRoot := t.TempDir()

	// Create .github/ dir and provide a fake PATH with a "gh" binary.
	if err := os.MkdirAll(filepath.Join(projectRoot, ".github"), 0o755); err != nil {
		t.Fatal(err)
	}
	fakeBin := t.TempDir()
	ghPath := filepath.Join(fakeBin, "gh")
	if err := os.WriteFile(ghPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("CLAUDE_CODE", "")
	t.Setenv("GITHUB_COPILOT", "")
	t.Setenv("VSCODE_PID", "")
	t.Setenv("CURSOR_SESSION", "")
	t.Setenv("PATH", fakeBin)

	agents := Detect(projectRoot)

	var copilot *DetectedAgent
	for i := range agents {
		if agents[i].Name == "copilot" {
			copilot = &agents[i]
			break
		}
	}
	if copilot == nil {
		t.Fatal("expected copilot to be detected")
	}
	if copilot.Confidence != "medium" {
		t.Errorf("expected medium confidence, got %s", copilot.Confidence)
	}
	if copilot.ConfigPath != ".github/hooks/sentinel.json" {
		t.Errorf("expected ConfigPath .github/hooks/sentinel.json, got %s", copilot.ConfigPath)
	}
	assertContains(t, copilot.Indicators, "dir:.github/")
}

func TestDetect_MultipleAgents(t *testing.T) {
	projectRoot := t.TempDir()

	t.Setenv("CLAUDE_CODE", "1")
	t.Setenv("VSCODE_PID", "12345")
	t.Setenv("GITHUB_COPILOT", "")
	t.Setenv("CURSOR_SESSION", "")
	t.Setenv("PATH", "")

	agents := Detect(projectRoot)
	if len(agents) < 2 {
		t.Fatalf("expected at least 2 agents, got %d", len(agents))
	}

	names := map[string]bool{}
	for _, a := range agents {
		names[a.Name] = true
	}
	if !names["claude"] {
		t.Error("expected claude to be detected")
	}
	if !names["vscode"] {
		t.Error("expected vscode to be detected")
	}
}

func TestDetect_SortedByConfidence(t *testing.T) {
	projectRoot := t.TempDir()

	// Claude via env (high), Cursor via directory (medium)
	t.Setenv("CLAUDE_CODE", "1")
	t.Setenv("GITHUB_COPILOT", "")
	t.Setenv("VSCODE_PID", "")
	t.Setenv("CURSOR_SESSION", "")
	t.Setenv("PATH", "")

	if err := os.MkdirAll(filepath.Join(projectRoot, ".cursor"), 0o755); err != nil {
		t.Fatal(err)
	}

	agents := Detect(projectRoot)
	if len(agents) < 2 {
		t.Fatalf("expected at least 2 agents, got %d", len(agents))
	}
	if agents[0].Confidence != "high" {
		t.Errorf("expected first agent to have high confidence, got %s", agents[0].Confidence)
	}
	if agents[1].Confidence != "medium" {
		t.Errorf("expected second agent to have medium confidence, got %s", agents[1].Confidence)
	}
}

func TestDetect_IndicatorsRecorded(t *testing.T) {
	projectRoot := t.TempDir()

	// Claude with env AND directory → high confidence with both indicators
	t.Setenv("CLAUDE_CODE", "1")
	t.Setenv("GITHUB_COPILOT", "")
	t.Setenv("VSCODE_PID", "")
	t.Setenv("CURSOR_SESSION", "")
	t.Setenv("PATH", "")

	if err := os.MkdirAll(filepath.Join(projectRoot, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}

	agents := Detect(projectRoot)
	var claude *DetectedAgent
	for i := range agents {
		if agents[i].Name == "claude" {
			claude = &agents[i]
			break
		}
	}
	if claude == nil {
		t.Fatal("expected claude to be detected")
	}
	assertContains(t, claude.Indicators, "env:CLAUDE_CODE")
	assertContains(t, claude.Indicators, "dir:.claude/")
	if len(claude.Indicators) < 2 {
		t.Errorf("expected at least 2 indicators, got %d", len(claude.Indicators))
	}
}

func TestDetect_ConfigPaths(t *testing.T) {
	projectRoot := t.TempDir()
	t.Setenv("PATH", "")

	tests := []struct {
		envKey     string
		envVal     string
		agentName  string
		configPath string
	}{
		{"CLAUDE_CODE", "1", "claude", ".claude/settings.json"},
		{"GITHUB_COPILOT", "1", "copilot", ".github/hooks/sentinel.json"},
		{"VSCODE_PID", "1", "vscode", ".vscode/settings.json"},
		{"CURSOR_SESSION", "abc", "cursor", ".cursor/settings.json"},
	}

	for _, tc := range tests {
		t.Run(tc.agentName, func(t *testing.T) {
			t.Setenv("CLAUDE_CODE", "")
			t.Setenv("GITHUB_COPILOT", "")
			t.Setenv("VSCODE_PID", "")
			t.Setenv("CURSOR_SESSION", "")
			t.Setenv(tc.envKey, tc.envVal)

			agents := Detect(projectRoot)
			var found *DetectedAgent
			for i := range agents {
				if agents[i].Name == tc.agentName {
					found = &agents[i]
					break
				}
			}
			if found == nil {
				t.Fatalf("expected %s to be detected", tc.agentName)
			}
			if found.ConfigPath != tc.configPath {
				t.Errorf("expected ConfigPath %s, got %s", tc.configPath, found.ConfigPath)
			}
		})
	}
}

func assertContains(t *testing.T, slice []string, item string) {
	t.Helper()
	for _, s := range slice {
		if s == item {
			return
		}
	}
	t.Errorf("expected %v to contain %q", slice, item)
}
