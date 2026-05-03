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

// claudeHookScriptDir is the directory (relative to project root) where Claude Code
// hook scripts are written. Using a dedicated sub-directory keeps them discoverable
// and away from the settings.json file.
const claudeHookScriptDir = ".claude/hooks/scripts"

// buildClaudeHooks returns the hooks map for Claude Code settings.json.
// Claude Code requires matcher groups: [{"matcher": "...", "hooks": [...]}]
// Timeout values are in seconds (not milliseconds).
//
// PreToolUse/PostToolUse use HTTP hooks (bidirectional, low-latency).
// SessionStart/SessionEnd use command hooks (bash scripts) because:
//   - SessionStart is command-only in some Claude Code versions.
//   - Command hooks can write additionalContext to stdout, injecting branch info.
//   - The script handles on-demand daemon startup transparently.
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
						"timeout": 5,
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
						"timeout": 5,
					},
				},
			},
		},
		// SessionStart uses a script so it can: (1) start the daemon on-demand,
		// (2) inject additionalContext (branch info) back to Claude via stdout.
		// Timeout is generous (15 s) to cover daemon cold-start (~5–8 s typical).
		"SessionStart": []any{
			map[string]any{
				"matcher": "",
				"hooks": []any{
					map[string]any{
						"type":    "command",
						"command": "bash " + claudeHookScriptDir + "/sentinel-session-start.sh",
						"timeout": 15,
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
						"command": "bash " + claudeHookScriptDir + "/sentinel-session-end.sh",
						"timeout": 5,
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
	urlMarker := fmt.Sprintf("localhost:%d", port)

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
		rawStr := string(raw)
		// Detect existing sentinel registration via HTTP URL or script path marker.
		if strings.Contains(rawStr, urlMarker) || strings.Contains(rawStr, claudeHookScriptDir+"/sentinel") {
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
	if err := writeClaudeHookScripts(projectRoot, port); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  ✓ claude: %s (%s)\n", status, settingsPath)
	return nil
}

// claudeSessionStartScript returns the bash session-start hook for Claude Code.
//
// It performs three jobs:
//  1. Starts the sentinel daemon on-demand if it is not already running
//     (nohup sentinel serve, then polls /health up to 10 s).
//  2. Forwards the hook payload (Claude's session JSON) to the daemon so it can
//     create and record the session automatically.
//  3. Writes a JSON additionalContext to stdout so Claude receives the active
//     branch name at the top of the conversation — no manual annotation needed.
//
// The script is written to .claude/hooks/scripts/ and referenced from
// settings.json as `bash .claude/hooks/scripts/sentinel-session-start.sh`.
func claudeSessionStartScript(port int) string {
	base := fmt.Sprintf("http://localhost:%d", port)
	return fmt.Sprintf(`#!/usr/bin/env bash
# SentinelOS — Claude Code SessionStart
# Starts the sentinel daemon on-demand, registers the session, and injects
# branch context back into the conversation via additionalContext.
set -uo pipefail

PORT=%d
LOG="${HOME}/.sentinel/daemon.log"

# Start daemon on-demand if it is not already running.
if ! curl -sf "http://localhost:${PORT}/health" >/dev/null 2>&1; then
  SENTINEL_BIN=$(command -v sentinel 2>/dev/null || true)
  if [ -n "$SENTINEL_BIN" ]; then
    mkdir -p "$(dirname "$LOG")"
    nohup "$SENTINEL_BIN" serve >"$LOG" 2>&1 &
    for i in $(seq 1 20); do
      sleep 0.5
      curl -sf "http://localhost:${PORT}/health" >/dev/null 2>&1 && break
    done
  fi
fi

# Forward hook payload to daemon (daemon auto-creates the session).
PAYLOAD=$(cat)
echo "$PAYLOAD" | curl -sf -X POST "%s/hooks/session-start" \
  -H 'Content-Type: application/json' -d @- >/dev/null 2>&1 || true

# Inject current branch into Claude's conversation context via stdout.
BRANCH=$(git rev-parse --abbrev-ref HEAD 2>/dev/null || echo "")
if [ -n "$BRANCH" ]; then
  echo "{\"hookSpecificOutput\":{\"hookEventName\":\"SessionStart\",\"additionalContext\":\"Sentinel recording active | branch: ${BRANCH}\"}}"
fi
`, port, base)
}

// claudeSessionEndScript returns the bash session-end hook for Claude Code.
// It forwards the payload to the daemon; the daemon closes the session record.
func claudeSessionEndScript(port int) string {
	base := fmt.Sprintf("http://localhost:%d", port)
	return fmt.Sprintf(`#!/usr/bin/env bash
# SentinelOS — Claude Code SessionEnd
set -uo pipefail
curl -sf -X POST "%s/hooks/session-end" \
  -H 'Content-Type: application/json' -d @- >/dev/null 2>&1 || true
`, base)
}

// writeClaudeHookScripts writes the bash hook scripts that Claude Code's
// command-type hooks reference. Scripts are placed in .claude/hooks/scripts/.
func writeClaudeHookScripts(projectRoot string, port int) error {
	scriptsDir := filepath.Join(projectRoot, claudeHookScriptDir)
	if err := os.MkdirAll(scriptsDir, 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", scriptsDir, err)
	}
	scripts := []struct {
		name    string
		content string
	}{
		{"sentinel-session-start.sh", claudeSessionStartScript(port)},
		{"sentinel-session-end.sh", claudeSessionEndScript(port)},
	}
	for _, s := range scripts {
		path := filepath.Join(scriptsDir, s.name)
		if err := os.WriteFile(path, []byte(s.content), 0o755); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
	}
	return nil
}

// buildCopilotConfig returns the sentinel.json content for Copilot CLI hooks.
// Format per GitHub docs: each event maps to an array of hook objects with
// "type", "bash", "powershell", and "timeoutSec" fields.
func buildCopilotConfig() map[string]any {
	return map[string]any{
		"version": 1,
		"hooks": map[string]any{
			"preToolUse": []any{
				map[string]any{
					"type":       "command",
					"bash":       ".github/hooks/scripts/sentinel-pre-tool-use.sh",
					"powershell": ".github/hooks/scripts/sentinel-pre-tool-use.ps1",
					"timeoutSec": 5,
				},
			},
			"postToolUse": []any{
				map[string]any{
					"type":       "command",
					"bash":       ".github/hooks/scripts/sentinel-post-tool-use.sh",
					"powershell": ".github/hooks/scripts/sentinel-post-tool-use.ps1",
					"timeoutSec": 5,
				},
			},
			"sessionStart": []any{
				map[string]any{
					"type":       "command",
					"bash":       ".github/hooks/scripts/sentinel-session-start.sh",
					"powershell": ".github/hooks/scripts/sentinel-session-start.ps1",
					"timeoutSec": 30,
				},
			},
			"sessionEnd": []any{
				map[string]any{
					"type":       "command",
					"bash":       ".github/hooks/scripts/sentinel-session-end.sh",
					"powershell": ".github/hooks/scripts/sentinel-session-end.ps1",
					"timeoutSec": 5,
				},
			},
		},
	}
}

// copilotSessionStartScript returns the bash sessionStart hook script.
// It starts the sentinel daemon on-demand if not running, generates a UUID
// session ID scoped to $PPID (for concurrent-session isolation), writes it to
// a temp file so pre/postToolUse scripts can correlate calls, then forwards the
// enriched payload to the daemon.
func copilotSessionStartScript(port int) string {
	base := fmt.Sprintf("http://localhost:%d", port)
	return fmt.Sprintf(`#!/usr/bin/env bash
# SentinelOS hook — Copilot CLI sessionStart
# Auto-starts the sentinel daemon on-demand if not running.
set -uo pipefail

PORT=%d
LOG="${HOME}/.sentinel/daemon.log"
SENTINEL_SESSION_FILE="/tmp/sentinel-${PPID}.session"

# Generate a UUID session ID and persist it for this Copilot process.
SESSION_ID=$(uuidgen 2>/dev/null || cat /proc/sys/kernel/random/uuid 2>/dev/null || date +%%s)
echo "$SESSION_ID" > "$SENTINEL_SESSION_FILE"

# Start daemon on-demand if it is not already running.
if ! curl -sf "http://localhost:${PORT}/health" >/dev/null 2>&1; then
  SENTINEL_BIN=$(command -v sentinel 2>/dev/null || true)
  if [ -z "$SENTINEL_BIN" ]; then
    for _p in "${HOME}/go/bin/sentinel" "${HOME}/.local/bin/sentinel" "/usr/local/bin/sentinel"; do
      [ -x "$_p" ] && SENTINEL_BIN="$_p" && break
    done
  fi
  if [ -n "$SENTINEL_BIN" ]; then
    mkdir -p "$(dirname "$LOG")"
    nohup "$SENTINEL_BIN" serve >"$LOG" 2>&1 &
    for i in $(seq 1 20); do
      sleep 0.5
      curl -sf "http://localhost:${PORT}/health" >/dev/null 2>&1 && break
    done
  fi
fi

# Inject session ID into payload and forward to daemon.
PAYLOAD=$(cat)
if command -v jq >/dev/null 2>&1; then
  PAYLOAD=$(echo "$PAYLOAD" | jq --arg sid "$SESSION_ID" '. + {sessionId: $sid}')
else
  PAYLOAD=$(echo "$PAYLOAD" | sed "s/}$/, \"sessionId\": \"${SESSION_ID}\"}/")
fi
curl -s -X POST "%s/hooks/session-start" \
  -H "Content-Type: application/json" \
  -d "$PAYLOAD" 2>/dev/null || true
`, port, base)
}

// copilotSessionEndScript returns the bash sessionEnd hook script.
// It reads the session ID from the $PPID-scoped temp file and cleans it up.
func copilotSessionEndScript(port int) string {
	base := fmt.Sprintf("http://localhost:%d", port)
	return fmt.Sprintf(`#!/usr/bin/env bash
# SentinelOS hook — sessionEnd
set -euo pipefail
SENTINEL_SESSION_FILE="/tmp/sentinel-${PPID}.session"
SESSION_ID=""
if [ -f "$SENTINEL_SESSION_FILE" ]; then
  SESSION_ID=$(cat "$SENTINEL_SESSION_FILE")
  rm -f "$SENTINEL_SESSION_FILE"
fi
PAYLOAD=$(cat)
if [ -n "$SESSION_ID" ]; then
  if command -v jq >/dev/null 2>&1; then
    PAYLOAD=$(echo "$PAYLOAD" | jq --arg sid "$SESSION_ID" '. + {sessionId: $sid}')
  else
    PAYLOAD=$(echo "$PAYLOAD" | sed "s/}$/, \"sessionId\": \"$SESSION_ID\"}/")
  fi
fi
curl -s -X POST "%s/hooks/session-end" \
  -H "Content-Type: application/json" \
  -d "$PAYLOAD" 2>/dev/null || true
`, base)
}

// copilotToolHookScript returns the bash pre/postToolUse hook script.
// It reads the $PPID-scoped session ID and injects it, then forwards to the daemon.
// On PreToolUse it echoes the allow decision so the agent is never blocked by sentinel failures.
func copilotToolHookScript(hookName string, port int) string {
	endpoint := hookNameToEndpoint(hookName)
	base := fmt.Sprintf("http://localhost:%d", port)
	return fmt.Sprintf(`#!/usr/bin/env bash
# SentinelOS hook — %s
set -euo pipefail
SENTINEL_SESSION_FILE="/tmp/sentinel-${PPID}.session"
SESSION_ID=""
if [ -f "$SENTINEL_SESSION_FILE" ]; then
  SESSION_ID=$(cat "$SENTINEL_SESSION_FILE")
fi
PAYLOAD=$(cat)
if [ -n "$SESSION_ID" ]; then
  if command -v jq >/dev/null 2>&1; then
    PAYLOAD=$(echo "$PAYLOAD" | jq --arg sid "$SESSION_ID" '. + {sessionId: $sid}')
  else
    PAYLOAD=$(echo "$PAYLOAD" | sed "s/}$/, \"sessionId\": \"$SESSION_ID\"}/")
  fi
fi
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

	// Write shell scripts: session lifecycle scripts use the $PPID session ID mechanism;
	// tool hooks read the same temp file to correlate calls to the right session.
	type script struct {
		name    string
		content string
	}
	scripts := []script{
		{"sentinel-session-start.sh", copilotSessionStartScript(port)},
		{"sentinel-session-end.sh", copilotSessionEndScript(port)},
		{"sentinel-pre-tool-use.sh", copilotToolHookScript("pre-tool-use", port)},
		{"sentinel-post-tool-use.sh", copilotToolHookScript("post-tool-use", port)},
	}
	for _, s := range scripts {
		path := filepath.Join(scriptsDir, s.name)
		if err := os.WriteFile(path, []byte(s.content), 0o755); err != nil {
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
