package bash

import (
	"bytes"
	"context"
	"fmt"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
)

// Exporter generates executable bash replay scripts from session data.
type Exporter struct{}

// New creates a new bash Exporter.
func New() *Exporter { return &Exporter{} }

// Export generates a bash replay script for the given session.
// Only mutation actions are included; observations are skipped.
func (e *Exporter) Export(_ context.Context, session domain.Session, actions []domain.ActionRequest, format domain.ExportFormat) ([]byte, error) {
	if format != domain.FormatBash {
		return nil, fmt.Errorf("%w: unsupported format %q, expected %q", domain.ErrInvalidInput, format, domain.FormatBash)
	}

	mutations := filterMutations(actions)

	var buf bytes.Buffer
	writeHeader(&buf, session, len(mutations))
	writePackageInstalls(&buf, mutations)
	writeFileOperations(&buf, mutations)
	writeCommands(&buf, mutations)
	writeFooter(&buf)

	return buf.Bytes(), nil
}

func writeHeader(buf *bytes.Buffer, session domain.Session, mutationCount int) {
	shortID := session.ID
	if len(shortID) > 12 {
		shortID = shortID[:12] + "..."
	}

	fmt.Fprintln(buf, "#!/usr/bin/env bash")
	fmt.Fprintln(buf, "# SentinelOS Bash Replay Script")
	fmt.Fprintf(buf, "# Session: %s\n", session.ID)
	fmt.Fprintf(buf, "# Agent: %s\n", session.Agent)
	fmt.Fprintf(buf, "# Project: %s\n", session.Project)
	fmt.Fprintf(buf, "# Generated: %s\n", time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintln(buf, "#")
	fmt.Fprintln(buf, "# WARNING: This script replays AI agent actions. Review before running.")
	fmt.Fprintln(buf)
	fmt.Fprintln(buf, "set -euo pipefail")
	fmt.Fprintln(buf)
	fmt.Fprintf(buf, "echo \"🛡️ SentinelOS Replay — Session %s\"\n", shortID)
	fmt.Fprintf(buf, "echo \"This will replay %d mutation actions. Press Ctrl+C to abort.\"\n", mutationCount)
	fmt.Fprintln(buf, "echo \"\"")
}

func writePackageInstalls(buf *bytes.Buffer, actions []domain.ActionRequest) {
	var installs, removals []domain.ActionRequest
	for i := range actions {
		switch actions[i].ActionType {
		case domain.ActionInstallPkg:
			installs = append(installs, actions[i])
		case domain.ActionRemovePkg:
			removals = append(removals, actions[i])
		}
	}

	if len(installs) == 0 && len(removals) == 0 {
		return
	}

	fmt.Fprintln(buf)
	fmt.Fprintln(buf, "# --- Package Installs ---")
	fmt.Fprintln(buf, `echo "📦 Installing packages..."`)

	for _, a := range installs {
		cmd := packageInstallCmd(a)
		fmt.Fprintln(buf, cmd)
	}
	for _, a := range removals {
		cmd := packageRemoveCmd(a)
		fmt.Fprintln(buf, cmd)
	}
}

func writeFileOperations(buf *bytes.Buffer, actions []domain.ActionRequest) {
	var fileActions []domain.ActionRequest
	for i := range actions {
		switch actions[i].ActionType {
		case domain.ActionWriteFile, domain.ActionEditFile, domain.ActionDeleteFile, domain.ActionMoveFile:
			fileActions = append(fileActions, actions[i])
		}
	}

	if len(fileActions) == 0 {
		return
	}

	fmt.Fprintln(buf)
	fmt.Fprintln(buf, "# --- File Operations ---")

	for _, a := range fileActions {
		switch a.ActionType {
		case domain.ActionWriteFile:
			fmt.Fprintf(buf, "echo \"📝 Creating %s...\"\n", a.Target)
			if content, ok := a.Parameters["content"].(string); ok && content != "" {
				fmt.Fprintf(buf, "cat > %s << 'SENTINEL_EOF'\n", a.Target)
				fmt.Fprintln(buf, content)
				fmt.Fprintln(buf, "SENTINEL_EOF")
			} else {
				fmt.Fprintf(buf, "# Note: No content available for %s\n", a.Target)
			}
		case domain.ActionEditFile:
			fmt.Fprintf(buf, "echo \"📝 Editing %s...\"\n", a.Target)
			fmt.Fprintln(buf, "# Note: File edits require manual review — original diff not available in replay")
		case domain.ActionDeleteFile:
			fmt.Fprintf(buf, "echo \"🗑️ Deleting %s...\"\n", a.Target)
			fmt.Fprintf(buf, "rm -f %s\n", a.Target)
		case domain.ActionMoveFile:
			dest, _ := a.Parameters["destination"].(string)
			fmt.Fprintf(buf, "echo \"📦 Moving %s → %s...\"\n", a.Target, dest)
			if dest != "" {
				fmt.Fprintf(buf, "mv %s %s\n", a.Target, dest)
			} else {
				fmt.Fprintf(buf, "# Note: Move destination unknown for %s\n", a.Target)
			}
		}
	}
}

func writeCommands(buf *bytes.Buffer, actions []domain.ActionRequest) {
	var cmds []domain.ActionRequest
	for i := range actions {
		switch actions[i].ActionType {
		case domain.ActionRunCommand, domain.ActionRunScript:
			cmds = append(cmds, actions[i])
		}
	}

	if len(cmds) == 0 {
		return
	}

	fmt.Fprintln(buf)
	fmt.Fprintln(buf, "# --- Commands ---")
	fmt.Fprintln(buf, `echo "⚡ Running commands..."`)

	for _, a := range cmds {
		cmd := a.Target
		if c, ok := a.Parameters["command"].(string); ok && c != "" {
			cmd = c
		}
		fmt.Fprintln(buf, cmd)
	}
}

func writeFooter(buf *bytes.Buffer) {
	fmt.Fprintln(buf)
	fmt.Fprintln(buf, "echo \"\"")
	fmt.Fprintln(buf, "echo \"✅ Replay complete.\"")
}

func filterMutations(actions []domain.ActionRequest) []domain.ActionRequest {
	var out []domain.ActionRequest
	for i := range actions {
		if actions[i].Category == domain.CategoryMutation {
			out = append(out, actions[i])
		}
	}
	return out
}

func packageInstallCmd(a domain.ActionRequest) string {
	manager, _ := a.Parameters["manager"].(string)
	version, _ := a.Parameters["version"].(string)

	target := a.Target
	if version != "" {
		target += "@" + version
	}

	switch manager {
	case "pip", "pip3":
		if version != "" {
			return fmt.Sprintf("%s install %s==%s", manager, a.Target, version)
		}
		return fmt.Sprintf("%s install %s", manager, a.Target)
	case "go":
		return fmt.Sprintf("go get %s", target)
	case "gem":
		if version != "" {
			return fmt.Sprintf("gem install %s -v %s", a.Target, version)
		}
		return fmt.Sprintf("gem install %s", a.Target)
	case "yarn":
		return fmt.Sprintf("yarn add %s", target)
	default:
		// Default to npm
		return fmt.Sprintf("npm install %s", target)
	}
}

func packageRemoveCmd(a domain.ActionRequest) string {
	manager, _ := a.Parameters["manager"].(string)

	switch manager {
	case "pip", "pip3":
		return fmt.Sprintf("%s uninstall -y %s", manager, a.Target)
	case "go":
		return fmt.Sprintf("go get %s@none", a.Target)
	case "gem":
		return fmt.Sprintf("gem uninstall %s", a.Target)
	case "yarn":
		return fmt.Sprintf("yarn remove %s", a.Target)
	default:
		return fmt.Sprintf("npm uninstall %s", a.Target)
	}
}
