package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/infra/config"
	"github.com/vardotech/sentinel/internal/infra/detector"
)

func newInitCmd(deps *Dependencies) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Initialize SentinelOS hooks for detected AI agents",
		Long: `Detect installed AI agents and configure hook files so they forward
actions to the SentinelOS daemon. Currently supports Claude Code and Copilot CLI.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return fmt.Errorf("getting working directory: %w", err)
			}

			cfg := deps.Config
			if cfg == nil {
				def := config.Default()
				cfg = &def
			}
			port := cfg.Hooks.Port

			agents := detector.Detect(cwd)
			if len(agents) == 0 {
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), "No AI agents detected. Nothing to configure.")
				return nil
			}

			_, _ = fmt.Fprintln(cmd.OutOrStdout(), "Detected agents:")
			for _, a := range agents {
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  • %s (confidence: %s, indicators: %s)\n",
					a.Name, a.Confidence, strings.Join(a.Indicators, ", "))
			}
			_, _ = fmt.Fprintln(cmd.OutOrStdout())

			for _, a := range agents {
				switch a.Name {
				case domain.AgentClaudeCode:
					if err := setupClaudeCode(cmd, cwd, port); err != nil {
						_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "  ✗ claude: %v\n", err)
					}
				case domain.AgentCopilotCLI:
					if err := setupCopilotCLI(cmd, cwd, port); err != nil {
						_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "  ✗ copilot: %v\n", err)
					}
				default:
					_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  ⏭ %s: not yet supported by sentinel init\n", a.Name)
				}
			}

			return nil
		},
	}
	return cmd
}

// buildClaudeHooks returns the hooks map for Claude Code settings.json.
// Claude Code requires matcher groups: [{"matcher": "...", "hooks": [...]}]
func buildClaudeHooks(port int) map[string]any {
	base := fmt.Sprintf("http://localhost:%d", port)
	return map[string]any{
		"PreToolUse": []any{
			map[string]any{
				"matcher": "",
				"hooks": []any{
					map[string]any{
						"type":    "http",
						"url":     base + "/hooks/pre-tool-use",
						"timeout": 5000,
					},
				},
			},
		},
		"PostToolUse": []any{
			map[string]any{
				"matcher": "",
				"hooks": []any{
					map[string]any{
						"type":    "http",
						"url":     base + "/hooks/post-tool-use",
						"timeout": 5000,
					},
				},
			},
		},
		"SessionStart": []any{
			map[string]any{
				"matcher": "",
				"hooks": []any{
					map[string]any{
						"type":    "command",
						"command": fmt.Sprintf(`curl -sf -X POST %s/hooks/session-start -H 'Content-Type: application/json' -d @- < /dev/stdin`, base),
						"timeout": 3000,
					},
				},
			},
		},
		"SessionEnd": []any{
			map[string]any{
				"matcher": "",
				"hooks": []any{
					map[string]any{
						"type":    "command",
						"command": fmt.Sprintf(`curl -sf -X POST %s/hooks/session-end -H 'Content-Type: application/json' -d @- < /dev/stdin`, base),
						"timeout": 3000,
					},
				},
			},
		},
	}
}

// mergeClaudeHooks merges sentinel hook groups into the existing hooks value,
// appending per event type only where sentinel is not already registered.
// Returns the merged hooks map and whether any changes were made.
func mergeClaudeHooks(existingHooks any, port int) (map[string]any, bool) {
	sentinel := buildClaudeHooks(port)
	target := fmt.Sprintf("localhost:%d", port)

	existing, ok := existingHooks.(map[string]any)
	if !ok {
		// No hooks key or wrong type — use sentinel's hooks as-is.
		return sentinel, true
	}

	result := make(map[string]any, len(existing))
	for k, v := range existing {
		result[k] = v
	}

	changed := false
	for eventType, groupsAny := range sentinel {
		groups := groupsAny.([]any)
		current := toAnySlice(result[eventType])
		raw, _ := json.Marshal(current)
		if strings.Contains(string(raw), target) {
			// Sentinel already registered for this event type.
			continue
		}
		result[eventType] = append(current, groups...)
		changed = true
	}

	return result, changed
}

// toAnySlice safely casts v to []any, returning nil if not a slice.
func toAnySlice(v any) []any {
	if v == nil {
		return nil
	}
	s, ok := v.([]any)
	if !ok {
		return nil
	}
	return s
}

// writeClaudeSettings merges sentinel hooks into the Claude Code settings file.
// It preserves all existing top-level keys and existing hooks within each event
// type — sentinel's matcher group is appended rather than replacing existing ones.
func writeClaudeSettings(settingsPath string, port int) (status string, err error) {
	data := make(map[string]any)
	fileExists := false

	existing, readErr := os.ReadFile(settingsPath)
	if readErr == nil {
		fileExists = true
		if err := json.Unmarshal(existing, &data); err != nil {
			return "", fmt.Errorf("parsing %s: %w", settingsPath, err)
		}
	}

	merged, changed := mergeClaudeHooks(data["hooks"], port)
	if fileExists && !changed {
		return "already configured", nil
	}
	data["hooks"] = merged

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(data); err != nil {
		return "", fmt.Errorf("marshalling settings: %w", err)
	}

	dir := filepath.Dir(settingsPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("creating directory %s: %w", dir, err)
	}

	if err := os.WriteFile(settingsPath, buf.Bytes(), 0o644); err != nil {
		return "", fmt.Errorf("writing %s: %w", settingsPath, err)
	}

	return "configured", nil
}

func setupClaudeCode(cmd *cobra.Command, projectRoot string, port int) error {
	settingsPath := filepath.Join(projectRoot, ".claude", "settings.json")
	status, err := writeClaudeSettings(settingsPath, port)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  ✓ claude: %s (%s)\n", status, settingsPath)
	return nil
}

// buildCopilotConfig returns the sentinel.json content for Copilot CLI hooks.
func buildCopilotConfig() map[string]any {
	return map[string]any{
		"version": 1,
		"hooks": map[string]any{
			"preToolUse": map[string]any{
				"command": ".github/hooks/scripts/sentinel-pre-tool-use.sh",
			},
			"postToolUse": map[string]any{
				"command": ".github/hooks/scripts/sentinel-post-tool-use.sh",
			},
			"sessionStart": map[string]any{
				"command": ".github/hooks/scripts/sentinel-session-start.sh",
			},
			"sessionEnd": map[string]any{
				"command": ".github/hooks/scripts/sentinel-session-end.sh",
			},
		},
	}
}

// copilotHookScript returns the bash script content for a Copilot CLI hook.
func copilotHookScript(hookName string, port int) string {
	endpoint := hookNameToEndpoint(hookName)
	base := fmt.Sprintf("http://localhost:%d", port)
	return fmt.Sprintf(`#!/usr/bin/env bash
# SentinelOS hook forwarder — %s
set -euo pipefail
PAYLOAD=$(cat)
curl -s -X POST "%s/hooks/%s" \
  -H "Content-Type: application/json" \
  -d "$PAYLOAD" 2>/dev/null || echo '{"permissionDecision":"allow"}'
`, hookName, base, endpoint)
}

func hookNameToEndpoint(name string) string {
	switch name {
	case "pre-tool-use":
		return "pre-tool-use"
	case "post-tool-use":
		return "post-tool-use"
	case "session-start":
		return "session-start"
	case "session-end":
		return "session-end"
	default:
		return name
	}
}

// copilotAlreadyConfigured checks if the sentinel.json already points to sentinel.
func copilotAlreadyConfigured(configPath string, port int) bool {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return false
	}
	target := fmt.Sprintf("localhost:%d", port)
	return strings.Contains(string(data), target) || strings.Contains(string(data), "sentinel")
}

// writeCopilotHooks creates the sentinel.json and companion shell scripts for Copilot CLI.
func writeCopilotHooks(projectRoot string, port int) (status string, err error) {
	configPath := filepath.Join(projectRoot, ".github", "hooks", "sentinel.json")

	if copilotAlreadyConfigured(configPath, port) {
		return "already configured", nil
	}

	hooksDir := filepath.Join(projectRoot, ".github", "hooks")
	scriptsDir := filepath.Join(hooksDir, "scripts")
	if err := os.MkdirAll(scriptsDir, 0o755); err != nil {
		return "", fmt.Errorf("creating directory %s: %w", scriptsDir, err)
	}

	// Write sentinel.json
	cfg := buildCopilotConfig()
	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshalling config: %w", err)
	}
	if err := os.WriteFile(configPath, append(out, '\n'), 0o644); err != nil {
		return "", fmt.Errorf("writing %s: %w", configPath, err)
	}

	// Write shell scripts
	scripts := []struct {
		name     string
		hookName string
	}{
		{"sentinel-pre-tool-use.sh", "pre-tool-use"},
		{"sentinel-post-tool-use.sh", "post-tool-use"},
		{"sentinel-session-start.sh", "session-start"},
		{"sentinel-session-end.sh", "session-end"},
	}
	for _, s := range scripts {
		path := filepath.Join(scriptsDir, s.name)
		content := copilotHookScript(s.hookName, port)
		if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
			return "", fmt.Errorf("writing %s: %w", path, err)
		}
	}

	return "configured", nil
}

func setupCopilotCLI(cmd *cobra.Command, projectRoot string, port int) error {
	status, err := writeCopilotHooks(projectRoot, port)
	if err != nil {
		return err
	}
	configPath := filepath.Join(projectRoot, ".github", "hooks", "sentinel.json")
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  ✓ copilot: %s (%s)\n", status, configPath)
	return nil
}
