package hook

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/port"
)

// Compile-time check that Normalizer satisfies the Ingester interface.
var _ port.Ingester = (*Normalizer)(nil)

func TestIngest_ClaudeCode_Bash(t *testing.T) {
	n := New()
	ts := time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)

	raw := domain.HookPayloadInput{
		Event: domain.HookEvent{
			HookType:  domain.HookPreToolUse,
			AgentType: domain.AgentClaudeCode,
			ToolName:  "Bash",
			ToolInput: map[string]any{"command": "go test ./..."},
			SessionID: "session-001",
			Timestamp: ts,
		},
	}

	actions, err := n.Ingest(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}

	a := actions[0]
	assertEqual(t, "ActionType", string(a.ActionType), string(domain.ActionRunCommand))
	assertEqual(t, "Target", a.Target, "go test ./...")
	assertEqual(t, "Source", string(a.Source), string(domain.SourceHook))
	assertEqual(t, "Category", string(a.Category), string(domain.CategoryMutation))
	assertEqual(t, "SessionID", a.SessionID, "session-001")
	assertEqual(t, "Agent", a.Agent, domain.AgentClaudeCode)

	if a.ID == "" {
		t.Error("expected non-empty ID")
	}
	if !a.Timestamp.Equal(ts) {
		t.Errorf("timestamp = %v, want %v", a.Timestamp, ts)
	}
	if a.Result != nil {
		t.Error("expected nil Result for PreToolUse")
	}
}

func TestIngest_ClaudeCode_WriteFile(t *testing.T) {
	n := New()

	raw := domain.HookPayloadInput{
		Event: domain.HookEvent{
			HookType:  domain.HookPreToolUse,
			AgentType: domain.AgentClaudeCode,
			ToolName:  "Write",
			ToolInput: map[string]any{"file_path": "/src/main.go", "content": "package main"},
			SessionID: "session-002",
			Timestamp: time.Now(),
		},
	}

	actions, err := n.Ingest(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	a := actions[0]
	assertEqual(t, "ActionType", string(a.ActionType), string(domain.ActionWriteFile))
	assertEqual(t, "Target", a.Target, "/src/main.go")
	assertEqual(t, "Category", string(a.Category), string(domain.CategoryMutation))
}

func TestIngest_ClaudeCode_EditFile(t *testing.T) {
	n := New()

	raw := domain.HookPayloadInput{
		Event: domain.HookEvent{
			HookType:  domain.HookPreToolUse,
			AgentType: domain.AgentClaudeCode,
			ToolName:  "Edit",
			ToolInput: map[string]any{"file_path": "/src/utils.go"},
			SessionID: "session-003",
			Timestamp: time.Now(),
		},
	}

	actions, err := n.Ingest(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	a := actions[0]
	assertEqual(t, "ActionType", string(a.ActionType), string(domain.ActionEditFile))
	assertEqual(t, "Target", a.Target, "/src/utils.go")
}

func TestIngest_ClaudeCode_PostToolUse_WithResult(t *testing.T) {
	n := New()

	raw := domain.HookPayloadInput{
		Event: domain.HookEvent{
			HookType:  domain.HookPostToolUse,
			AgentType: domain.AgentClaudeCode,
			ToolName:  "Bash",
			ToolInput: map[string]any{"command": "ls -la"},
			ToolOutput: map[string]any{
				"output": "total 42\ndrwxr-xr-x  5 user staff 160 Jan 15 10:30 .",
				"stdout": "some stdout",
			},
			SessionID:  "session-004",
			Timestamp:  time.Now(),
			DurationMs: 150,
		},
	}

	actions, err := n.Ingest(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	a := actions[0]
	assertEqual(t, "ActionType", string(a.ActionType), string(domain.ActionRunCommand))

	if a.Result == nil {
		t.Fatal("expected non-nil Result for PostToolUse")
	}
	assertEqual(t, "Result.Status", a.Result.Status, "success")
	if a.Result.DurationMs != 150 {
		t.Errorf("DurationMs = %d, want 150", a.Result.DurationMs)
	}
	if a.Result.Output == "" {
		t.Error("expected non-empty Result.Output")
	}
}

func TestIngest_ClaudeCode_PostToolUse_WithError(t *testing.T) {
	n := New()

	raw := domain.HookPayloadInput{
		Event: domain.HookEvent{
			HookType:   domain.HookPostToolUse,
			AgentType:  domain.AgentClaudeCode,
			ToolName:   "Bash",
			ToolInput:  map[string]any{"command": "false"},
			ToolOutput: map[string]any{"error": "exit code 1"},
			SessionID:  "session-005",
			Timestamp:  time.Now(),
		},
	}

	actions, err := n.Ingest(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	a := actions[0]
	if a.Result == nil {
		t.Fatal("expected non-nil Result")
	}
	assertEqual(t, "Result.Status", a.Result.Status, "error")
	assertEqual(t, "Result.Error", a.Result.Error, "exit code 1")
}

func TestIngest_CopilotCLI_Bash(t *testing.T) {
	n := New()

	raw := domain.HookPayloadInput{
		Event: domain.HookEvent{
			HookType:  domain.HookPreToolUse,
			AgentType: domain.AgentCopilotCLI,
			ToolName:  "bash",
			ToolInput: map[string]any{"command": "npm install"},
			SessionID: "copilot-session-001",
			Timestamp: time.Now(),
		},
	}

	actions, err := n.Ingest(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	a := actions[0]
	assertEqual(t, "ActionType", string(a.ActionType), string(domain.ActionRunCommand))
	assertEqual(t, "Target", a.Target, "npm install")
	assertEqual(t, "Agent", a.Agent, domain.AgentCopilotCLI)
}

func TestIngest_CopilotCLI_Create(t *testing.T) {
	n := New()

	raw := domain.HookPayloadInput{
		Event: domain.HookEvent{
			HookType:  domain.HookPreToolUse,
			AgentType: domain.AgentCopilotCLI,
			ToolName:  "create",
			ToolInput: map[string]any{"filePath": "/src/new_file.ts"},
			SessionID: "copilot-session-002",
			Timestamp: time.Now(),
		},
	}

	actions, err := n.Ingest(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	a := actions[0]
	assertEqual(t, "ActionType", string(a.ActionType), string(domain.ActionWriteFile))
	assertEqual(t, "Target", a.Target, "/src/new_file.ts")
}

func TestIngest_CopilotCLI_Edit(t *testing.T) {
	n := New()

	raw := domain.HookPayloadInput{
		Event: domain.HookEvent{
			HookType:  domain.HookPreToolUse,
			AgentType: domain.AgentCopilotCLI,
			ToolName:  "edit",
			ToolInput: map[string]any{"file_path": "/src/app.ts"},
			SessionID: "copilot-session-003",
			Timestamp: time.Now(),
		},
	}

	actions, err := n.Ingest(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	a := actions[0]
	assertEqual(t, "ActionType", string(a.ActionType), string(domain.ActionEditFile))
	assertEqual(t, "Target", a.Target, "/src/app.ts")
}

func TestIngest_CopilotCLI_View(t *testing.T) {
	n := New()

	raw := domain.HookPayloadInput{
		Event: domain.HookEvent{
			HookType:  domain.HookPreToolUse,
			AgentType: domain.AgentCopilotCLI,
			ToolName:  "view",
			ToolInput: map[string]any{"filePath": "/src/config.ts"},
			SessionID: "copilot-session-004",
			Timestamp: time.Now(),
		},
	}

	actions, err := n.Ingest(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	a := actions[0]
	assertEqual(t, "ActionType", string(a.ActionType), string(domain.ActionReadFile))
	assertEqual(t, "Target", a.Target, "/src/config.ts")
	assertEqual(t, "Category", string(a.Category), string(domain.CategoryObservation))
}

func TestIngest_MCPTool(t *testing.T) {
	n := New()

	raw := domain.HookPayloadInput{
		Event: domain.HookEvent{
			HookType:  domain.HookPreToolUse,
			AgentType: domain.AgentClaudeCode,
			ToolName:  "mcp__sentinel__bash",
			ToolInput: map[string]any{"command": "echo hello"},
			SessionID: "session-mcp",
			Timestamp: time.Now(),
		},
	}

	actions, err := n.Ingest(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	a := actions[0]
	assertEqual(t, "ActionType", string(a.ActionType), string(domain.ActionRunCommand))
	assertEqual(t, "Target", a.Target, "echo hello")
}

func TestIngest_MCPTool_UnknownTool(t *testing.T) {
	n := New()

	raw := domain.HookPayloadInput{
		Event: domain.HookEvent{
			HookType:  domain.HookPreToolUse,
			AgentType: domain.AgentClaudeCode,
			ToolName:  "mcp__server__custom_tool",
			ToolInput: map[string]any{"arg": "value"},
			SessionID: "session-mcp-2",
			Timestamp: time.Now(),
		},
	}

	actions, err := n.Ingest(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	a := actions[0]
	// Unknown MCP tool falls back to run_command.
	assertEqual(t, "ActionType", string(a.ActionType), string(domain.ActionRunCommand))
}

func TestIngest_UnknownTool_Fallback(t *testing.T) {
	n := New()

	raw := domain.HookPayloadInput{
		Event: domain.HookEvent{
			HookType:  domain.HookPreToolUse,
			AgentType: domain.AgentClaudeCode,
			ToolName:  "SomeNewTool",
			ToolInput: map[string]any{"command": "do stuff"},
			SessionID: "session-unknown",
			Timestamp: time.Now(),
		},
	}

	actions, err := n.Ingest(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	a := actions[0]
	assertEqual(t, "ActionType", string(a.ActionType), string(domain.ActionRunCommand))
	assertEqual(t, "Target", a.Target, "do stuff")
}

func TestIngest_WrongInputType(t *testing.T) {
	n := New()

	actions, err := n.Ingest(context.Background(), domain.GitDiffInput{DiffText: "diff"})
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if actions != nil {
		t.Fatalf("expected nil actions for wrong input type, got %d", len(actions))
	}
}

func TestIngest_ZeroTimestamp_UsesNow(t *testing.T) {
	n := New()
	before := time.Now()

	raw := domain.HookPayloadInput{
		Event: domain.HookEvent{
			HookType:  domain.HookPreToolUse,
			AgentType: domain.AgentClaudeCode,
			ToolName:  "Bash",
			ToolInput: map[string]any{"command": "date"},
			SessionID: "session-ts",
			// Timestamp intentionally zero
		},
	}

	actions, err := n.Ingest(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	after := time.Now()
	ts := actions[0].Timestamp

	if ts.Before(before) || ts.After(after) {
		t.Errorf("timestamp %v not between %v and %v", ts, before, after)
	}
}

func TestIngest_ClaudeCode_WebFetch(t *testing.T) {
	n := New()

	raw := domain.HookPayloadInput{
		Event: domain.HookEvent{
			HookType:  domain.HookPreToolUse,
			AgentType: domain.AgentClaudeCode,
			ToolName:  "WebFetch",
			ToolInput: map[string]any{"url": "https://example.com/api"},
			SessionID: "session-web",
			Timestamp: time.Now(),
		},
	}

	actions, err := n.Ingest(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	a := actions[0]
	assertEqual(t, "ActionType", string(a.ActionType), string(domain.ActionFetchURL))
	assertEqual(t, "Target", a.Target, "https://example.com/api")
}

func TestIngest_ClaudeCode_Glob(t *testing.T) {
	n := New()

	raw := domain.HookPayloadInput{
		Event: domain.HookEvent{
			HookType:  domain.HookPreToolUse,
			AgentType: domain.AgentClaudeCode,
			ToolName:  "Glob",
			ToolInput: map[string]any{"pattern": "**/*.go"},
			SessionID: "session-glob",
			Timestamp: time.Now(),
		},
	}

	actions, err := n.Ingest(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	a := actions[0]
	assertEqual(t, "ActionType", string(a.ActionType), string(domain.ActionListDir))
	assertEqual(t, "Target", a.Target, "**/*.go")
	assertEqual(t, "Category", string(a.Category), string(domain.CategoryObservation))
}

func TestIngest_CopilotCLI_AskUser(t *testing.T) {
	n := New()

	raw := domain.HookPayloadInput{
		Event: domain.HookEvent{
			HookType:  domain.HookPreToolUse,
			AgentType: domain.AgentCopilotCLI,
			ToolName:  "ask_user",
			ToolInput: map[string]any{"question": "What do you want?"},
			SessionID: "copilot-ask",
			Timestamp: time.Now(),
		},
	}

	actions, err := n.Ingest(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	a := actions[0]
	assertEqual(t, "ActionType", string(a.ActionType), string(domain.ActionReadFile))
	assertEqual(t, "Target", a.Target, "user_prompt")
}

func TestIngest_ParametersPreserved(t *testing.T) {
	n := New()

	input := map[string]any{
		"command": "echo hello",
		"timeout": float64(30),
		"env":     map[string]any{"FOO": "bar"},
	}

	raw := domain.HookPayloadInput{
		Event: domain.HookEvent{
			HookType:  domain.HookPreToolUse,
			AgentType: domain.AgentClaudeCode,
			ToolName:  "Bash",
			ToolInput: input,
			SessionID: "session-params",
			Timestamp: time.Now(),
		},
	}

	actions, err := n.Ingest(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	a := actions[0]
	if a.Parameters == nil {
		t.Fatal("expected non-nil Parameters")
	}
	if a.Parameters["command"] != "echo hello" {
		t.Errorf("command = %v, want 'echo hello'", a.Parameters["command"])
	}
	if a.Parameters["timeout"] != float64(30) {
		t.Errorf("timeout = %v, want 30", a.Parameters["timeout"])
	}
}

func TestNormalizeToolName(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"Bash", "bash"},
		{"Write", "write"},
		{"mcp__sentinel__bash", "bash"},
		{"mcp__github__search_code", "search_code"},
		{"MCP__Server__Tool", "tool"},
		{"web_fetch", "web_fetch"},
		{"ask_user", "ask_user"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := normalizeToolName(tt.input)
			if got != tt.want {
				t.Errorf("normalizeToolName(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestGetString(t *testing.T) {
	m := map[string]any{
		"name":    "test",
		"count":   42,
		"enabled": true,
	}

	if got := getString(m, "name"); got != "test" {
		t.Errorf("got %q, want 'test'", got)
	}
	if got := getString(m, "missing", "name"); got != "test" {
		t.Errorf("fallback got %q, want 'test'", got)
	}
	if got := getString(m, "count"); got != "" {
		t.Errorf("non-string got %q, want empty", got)
	}
	if got := getString(m, "nope"); got != "" {
		t.Errorf("missing got %q, want empty", got)
	}
	if got := getString(nil, "key"); got != "" {
		t.Errorf("nil map got %q, want empty", got)
	}
}

func TestTruncate(t *testing.T) {
	short := "hello"
	if got := truncate(short, 10); got != short {
		t.Errorf("truncate short = %q, want %q", got, short)
	}

	long := strings.Repeat("a", 600)
	got := truncate(long, 512)
	if len(got) != 512 {
		t.Errorf("truncated len = %d, want 512", len(got))
	}
	if !strings.HasSuffix(got, "...") {
		t.Error("truncated string should end with ellipsis")
	}
}

func assertEqual(t *testing.T, field, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %q, want %q", field, got, want)
	}
}
