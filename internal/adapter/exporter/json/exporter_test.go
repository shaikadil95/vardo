package json

import (
	"context"
	"encoding/json"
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
		Stats: domain.SessionStats{
			TotalActions:  5,
			Mutations:     3,
			Observations:  2,
			FilesCreated:  1,
			CommandsRun:   1,
			PackagesAdded: 1,
		},
	}
}

func TestExport_EmptySession(t *testing.T) {
	exp := New()
	out, err := exp.Export(context.Background(), testSession(), nil, domain.FormatJSON)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var payload map[string]json.RawMessage
	if err := json.Unmarshal(out, &payload); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}

	// Check top-level keys exist.
	for _, key := range []string{"session", "actions", "metadata"} {
		if _, ok := payload[key]; !ok {
			t.Errorf("missing top-level key %q", key)
		}
	}

	// Actions should be empty array, not null.
	var actions []json.RawMessage
	if err := json.Unmarshal(payload["actions"], &actions); err != nil {
		t.Fatalf("actions is not a valid array: %v", err)
	}
	if len(actions) != 0 {
		t.Errorf("expected 0 actions, got %d", len(actions))
	}

	// Session fields.
	var sess map[string]json.RawMessage
	if err := json.Unmarshal(payload["session"], &sess); err != nil {
		t.Fatalf("session is not a valid object: %v", err)
	}
	for _, key := range []string{"id", "started_at", "agent", "project", "stats"} {
		if _, ok := sess[key]; !ok {
			t.Errorf("missing session key %q", key)
		}
	}
}

func TestExport_WithActions(t *testing.T) {
	actions := []domain.ActionRequest{
		{
			ID:         "act-001",
			SessionID:  "01J5K3M7N2P4Q6R8S0T1V2W3X4",
			Timestamp:  time.Date(2026, 5, 2, 12, 1, 0, 0, time.UTC),
			ActionType: domain.ActionWriteFile,
			Category:   domain.CategoryMutation,
			RiskClass:  domain.RiskLow,
			Target:     "src/main.go",
			Parameters: map[string]any{"content": "package main"},
			Agent:      "claude",
			Source:     domain.SourceHook,
			Decision:   domain.DecisionAllow,
			Result: &domain.Result{
				Status:     "success",
				DurationMs: 12,
			},
		},
		{
			ID:         "act-002",
			SessionID:  "01J5K3M7N2P4Q6R8S0T1V2W3X4",
			Timestamp:  time.Date(2026, 5, 2, 12, 2, 0, 0, time.UTC),
			ActionType: domain.ActionRunCommand,
			Category:   domain.CategoryMutation,
			RiskClass:  domain.RiskMedium,
			Target:     "go test ./...",
			Parameters: map[string]any{"command": "go test ./..."},
			Agent:      "claude",
			Source:     domain.SourceMCP,
			Decision:   domain.DecisionAllow,
		},
	}

	exp := New()
	out, err := exp.Export(context.Background(), testSession(), actions, domain.FormatJSON)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Round-trip: unmarshal the full payload.
	var payload struct {
		Session struct {
			ID    string `json:"id"`
			Agent string `json:"agent"`
		} `json:"session"`
		Actions []struct {
			ID         string `json:"id"`
			ActionType string `json:"action_type"`
			Target     string `json:"target"`
		} `json:"actions"`
		Metadata struct {
			SentinelVersion string `json:"sentinel_version"`
			Format          string `json:"format"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(out, &payload); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}

	if payload.Session.ID != "01J5K3M7N2P4Q6R8S0T1V2W3X4" {
		t.Errorf("session ID = %q, want %q", payload.Session.ID, "01J5K3M7N2P4Q6R8S0T1V2W3X4")
	}
	if payload.Session.Agent != "claude" {
		t.Errorf("agent = %q, want %q", payload.Session.Agent, "claude")
	}
	if len(payload.Actions) != 2 {
		t.Fatalf("expected 2 actions, got %d", len(payload.Actions))
	}
	if payload.Actions[0].ID != "act-001" {
		t.Errorf("action[0].ID = %q, want %q", payload.Actions[0].ID, "act-001")
	}
	if payload.Actions[0].ActionType != "write_file" {
		t.Errorf("action[0].ActionType = %q, want %q", payload.Actions[0].ActionType, "write_file")
	}
	if payload.Actions[1].Target != "go test ./..." {
		t.Errorf("action[1].Target = %q, want %q", payload.Actions[1].Target, "go test ./...")
	}
	if payload.Metadata.SentinelVersion != "dev" {
		t.Errorf("sentinel_version = %q, want %q", payload.Metadata.SentinelVersion, "dev")
	}
	if payload.Metadata.Format != "json" {
		t.Errorf("format = %q, want %q", payload.Metadata.Format, "json")
	}
}

func TestExport_JSONIsValid(t *testing.T) {
	actions := []domain.ActionRequest{
		{
			ID:         "act-003",
			ActionType: domain.ActionInstallPkg,
			Category:   domain.CategoryMutation,
			Target:     "lodash",
			Parameters: map[string]any{"version": "4.17.21"},
		},
	}

	exp := New()
	out, err := exp.Export(context.Background(), testSession(), actions, domain.FormatJSON)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !json.Valid(out) {
		t.Error("output is not valid JSON")
	}
}

func TestExport_WrongFormat(t *testing.T) {
	exp := New()
	_, err := exp.Export(context.Background(), testSession(), nil, domain.FormatBash)
	if err == nil {
		t.Fatal("expected error for non-json format")
	}
	if !strings.Contains(err.Error(), "invalid input") {
		t.Errorf("expected ErrInvalidInput, got: %v", err)
	}
}
