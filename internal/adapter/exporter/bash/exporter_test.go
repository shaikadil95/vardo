package bash

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/port"
)

// Compile-time interface check.
var _ port.Exporter = (*Exporter)(nil)

func testSession() domain.Session {
	end := time.Date(2026, 5, 2, 12, 12, 34, 0, time.UTC)
	return domain.Session{
		ID:         "01J5K3M7N2P4Q6R8S0T1V2W3X4",
		StartedAt:  time.Date(2026, 5, 2, 12, 0, 0, 0, time.UTC),
		EndedAt:    &end,
		Agent:      "claude",
		Checkpoint: "a1b2c3d4",
		Project:    "/Users/you/project",
	}
}

func TestExport_EmptySession(t *testing.T) {
	exp := New()
	out, err := exp.Export(context.Background(), testSession(), nil, domain.FormatBash)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	script := string(out)
	if !strings.Contains(script, "#!/usr/bin/env bash") {
		t.Error("missing shebang")
	}
	if !strings.Contains(script, "set -euo pipefail") {
		t.Error("missing set -euo pipefail")
	}
	if !strings.Contains(script, "Session: 01J5K3M7N2P4Q6R8S0T1V2W3X4") {
		t.Error("missing session ID in header")
	}
	if !strings.Contains(script, "Agent: claude") {
		t.Error("missing agent in header")
	}
	if !strings.Contains(script, "0 mutation actions") {
		t.Error("should show 0 mutation actions")
	}
	if !strings.Contains(script, "Replay complete.") {
		t.Error("missing footer")
	}
}

func TestExport_PackageInstalls(t *testing.T) {
	actions := []domain.ActionRequest{
		{
			ActionType: domain.ActionInstallPkg,
			Category:   domain.CategoryMutation,
			Target:     "express",
			Parameters: map[string]any{"version": "4.18.2"},
		},
		{
			ActionType: domain.ActionInstallPkg,
			Category:   domain.CategoryMutation,
			Target:     "helmet",
			Parameters: map[string]any{"version": "7.1.0"},
		},
	}

	exp := New()
	out, err := exp.Export(context.Background(), testSession(), actions, domain.FormatBash)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	script := string(out)
	if !strings.Contains(script, "npm install express@4.18.2") {
		t.Error("missing express install command")
	}
	if !strings.Contains(script, "npm install helmet@7.1.0") {
		t.Error("missing helmet install command")
	}
	if !strings.Contains(script, "Package Installs") {
		t.Error("missing package installs section header")
	}
}

func TestExport_PackageInstalls_PipManager(t *testing.T) {
	actions := []domain.ActionRequest{
		{
			ActionType: domain.ActionInstallPkg,
			Category:   domain.CategoryMutation,
			Target:     "requests",
			Parameters: map[string]any{"manager": "pip", "version": "2.31.0"},
		},
	}

	exp := New()
	out, err := exp.Export(context.Background(), testSession(), actions, domain.FormatBash)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	script := string(out)
	if !strings.Contains(script, "pip install requests==2.31.0") {
		t.Errorf("missing pip install command, got:\n%s", script)
	}
}

func TestExport_FileWrites(t *testing.T) {
	actions := []domain.ActionRequest{
		{
			ActionType: domain.ActionWriteFile,
			Category:   domain.CategoryMutation,
			Target:     "src/server.ts",
			Parameters: map[string]any{
				"content": "import express from 'express';\n\nconst app = express();\n",
			},
		},
	}

	exp := New()
	out, err := exp.Export(context.Background(), testSession(), actions, domain.FormatBash)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	script := string(out)
	if !strings.Contains(script, "cat > src/server.ts << 'SENTINEL_EOF'") {
		t.Error("missing heredoc for file write")
	}
	if !strings.Contains(script, "import express from 'express';") {
		t.Error("missing file content in heredoc")
	}
	if !strings.Contains(script, "SENTINEL_EOF") {
		t.Error("missing heredoc terminator")
	}
}

func TestExport_FileEdits(t *testing.T) {
	actions := []domain.ActionRequest{
		{
			ActionType: domain.ActionEditFile,
			Category:   domain.CategoryMutation,
			Target:     "src/app.ts",
			Parameters: map[string]any{},
		},
	}

	exp := New()
	out, err := exp.Export(context.Background(), testSession(), actions, domain.FormatBash)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	script := string(out)
	if !strings.Contains(script, "Editing src/app.ts") {
		t.Error("missing edit echo")
	}
	if !strings.Contains(script, "manual review") {
		t.Error("missing manual review note for edits")
	}
}

func TestExport_FileDeletes(t *testing.T) {
	actions := []domain.ActionRequest{
		{
			ActionType: domain.ActionDeleteFile,
			Category:   domain.CategoryMutation,
			Target:     "old-file.js",
			Parameters: map[string]any{},
		},
	}

	exp := New()
	out, err := exp.Export(context.Background(), testSession(), actions, domain.FormatBash)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	script := string(out)
	if !strings.Contains(script, "rm -f old-file.js") {
		t.Error("missing rm command for file delete")
	}
}

func TestExport_Commands(t *testing.T) {
	actions := []domain.ActionRequest{
		{
			ActionType: domain.ActionRunCommand,
			Category:   domain.CategoryMutation,
			Target:     "npm test",
			Parameters: map[string]any{},
		},
		{
			ActionType: domain.ActionRunScript,
			Category:   domain.CategoryMutation,
			Target:     "deploy.sh",
			Parameters: map[string]any{"command": "./scripts/deploy.sh --prod"},
		},
	}

	exp := New()
	out, err := exp.Export(context.Background(), testSession(), actions, domain.FormatBash)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	script := string(out)
	if !strings.Contains(script, "npm test") {
		t.Error("missing npm test command")
	}
	if !strings.Contains(script, "./scripts/deploy.sh --prod") {
		t.Error("missing deploy command (should prefer Parameters[command])")
	}
}

func TestExport_ObservationsFiltered(t *testing.T) {
	actions := []domain.ActionRequest{
		{
			ActionType: domain.ActionReadFile,
			Category:   domain.CategoryObservation,
			Target:     "README.md",
			Parameters: map[string]any{},
		},
		{
			ActionType: domain.ActionListDir,
			Category:   domain.CategoryObservation,
			Target:     "src/",
			Parameters: map[string]any{},
		},
		{
			ActionType: domain.ActionWriteFile,
			Category:   domain.CategoryMutation,
			Target:     "output.txt",
			Parameters: map[string]any{"content": "hello"},
		},
	}

	exp := New()
	out, err := exp.Export(context.Background(), testSession(), actions, domain.FormatBash)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	script := string(out)
	if strings.Contains(script, "README.md") {
		t.Error("observation action (ReadFile) should not be in script")
	}
	if strings.Contains(script, "src/") {
		t.Error("observation action (ListDir) should not be in script")
	}
	if !strings.Contains(script, "output.txt") {
		t.Error("mutation action (WriteFile) should be in script")
	}
	if !strings.Contains(script, "1 mutation actions") {
		t.Error("should show 1 mutation action")
	}
}

func TestExport_WrongFormat(t *testing.T) {
	exp := New()
	_, err := exp.Export(context.Background(), testSession(), nil, domain.FormatJSON)
	if err == nil {
		t.Fatal("expected error for non-bash format")
	}
	if !strings.Contains(err.Error(), "invalid input") {
		t.Errorf("expected ErrInvalidInput, got: %v", err)
	}
}
