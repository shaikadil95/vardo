package domain_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
)

func TestNewID_IsUnique(t *testing.T) {
	seen := make(map[string]bool)
	for i := 0; i < 1000; i++ {
		id := domain.NewID()
		if seen[id] {
			t.Fatalf("duplicate ID generated: %s", id)
		}
		seen[id] = true
		// ULID is 26 chars, Crockford base32
		if len(id) != 26 {
			t.Fatalf("expected 26 char ULID, got %d: %s", len(id), id)
		}
	}
}

func TestNewID_IsTimeSorted(t *testing.T) {
	id1 := domain.NewID()
	time.Sleep(2 * time.Millisecond)
	id2 := domain.NewID()
	if id1 >= id2 {
		t.Fatalf("expected id1 < id2 (time sorted), got %s >= %s", id1, id2)
	}
}

func TestNewIDFromTime(t *testing.T) {
	ts := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	id := domain.NewIDFromTime(ts)
	if len(id) != 26 {
		t.Fatalf("expected 26 char ULID, got %d: %s", len(id), id)
	}
}

func TestCategoryForType(t *testing.T) {
	tests := []struct {
		actionType domain.ActionType
		want       domain.Category
	}{
		{domain.ActionReadFile, domain.CategoryObservation},
		{domain.ActionListDir, domain.CategoryObservation},
		{domain.ActionWriteFile, domain.CategoryMutation},
		{domain.ActionEditFile, domain.CategoryMutation},
		{domain.ActionDeleteFile, domain.CategoryMutation},
		{domain.ActionInstallPkg, domain.CategoryMutation},
		{domain.ActionRunCommand, domain.CategoryMutation},
	}
	for _, tt := range tests {
		got := domain.CategoryForType(tt.actionType)
		if got != tt.want {
			t.Errorf("CategoryForType(%q) = %q, want %q", tt.actionType, got, tt.want)
		}
	}
}

func TestActionRequest_JSONRoundTrip(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	original := domain.ActionRequest{
		ID:         domain.NewID(),
		SessionID:  domain.NewID(),
		Timestamp:  now,
		ActionType: domain.ActionInstallPkg,
		Category:   domain.CategoryMutation,
		RiskClass:  domain.RiskMedium,
		Target:     "zod@3.22.4",
		Parameters: map[string]any{"version": "3.22.4", "dev": false},
		Agent:      "claude-code",
		Source:     domain.SourceHook,
		Decision:   domain.DecisionAllow,
	}

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded domain.ActionRequest
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if decoded.ID != original.ID {
		t.Errorf("ID: got %s, want %s", decoded.ID, original.ID)
	}
	if decoded.ActionType != original.ActionType {
		t.Errorf("ActionType: got %s, want %s", decoded.ActionType, original.ActionType)
	}
	if decoded.Target != original.Target {
		t.Errorf("Target: got %s, want %s", decoded.Target, original.Target)
	}
	if !decoded.Timestamp.Equal(original.Timestamp) {
		t.Errorf("Timestamp: got %v, want %v", decoded.Timestamp, original.Timestamp)
	}
}

func TestSession_IsActive(t *testing.T) {
	s := domain.Session{StartedAt: time.Now()}
	if !s.IsActive() {
		t.Error("new session should be active")
	}
	now := time.Now()
	s.EndedAt = &now
	if s.IsActive() {
		t.Error("ended session should not be active")
	}
}

func TestSession_Duration(t *testing.T) {
	start := time.Now().Add(-5 * time.Minute)
	s := domain.Session{StartedAt: start}
	d := s.Duration()
	if d < 5*time.Minute || d > 6*time.Minute {
		t.Errorf("expected ~5m duration for active session, got %v", d)
	}

	end := start.Add(3 * time.Minute)
	s.EndedAt = &end
	d = s.Duration()
	if d != 3*time.Minute {
		t.Errorf("expected 3m duration for ended session, got %v", d)
	}
}

func TestCommitMessage_Full(t *testing.T) {
	cm := domain.CommitMessage{
		Subject: "feat(forms): add zod validation",
		Body:    "- Added zod@3.22.4\n- Created useFormValidation hook",
		Footer:  "[sentinel:ses_abc123]",
	}
	expected := "feat(forms): add zod validation\n\n- Added zod@3.22.4\n- Created useFormValidation hook\n\n[sentinel:ses_abc123]"
	if cm.Full() != expected {
		t.Errorf("Full() =\n%s\nwant:\n%s", cm.Full(), expected)
	}
}

func TestCommitMessage_Full_SubjectOnly(t *testing.T) {
	cm := domain.CommitMessage{Subject: "fix: typo"}
	if cm.Full() != "fix: typo" {
		t.Errorf("Full() = %q, want %q", cm.Full(), "fix: typo")
	}
}

func TestHookResponse_JSON(t *testing.T) {
	// Test the exact format Claude Code expects
	allow := domain.HookResponse{Decision: domain.DecisionAllow}
	data, _ := json.Marshal(allow)
	if string(data) != `{"decision":"allow"}` {
		t.Errorf("allow response: got %s, want %s", data, `{"decision":"allow"}`)
	}

	deny := domain.HookResponse{
		Decision:   domain.DecisionDeny,
		Reason:     "package not found",
		Suggestion: "use colors instead",
	}
	data, _ = json.Marshal(deny)
	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("Unmarshal deny response: %v", err)
	}
	if parsed["decision"] != "deny" {
		t.Errorf("deny response missing decision field")
	}
	if parsed["reason"] != "package not found" {
		t.Errorf("deny response missing reason field")
	}
	if parsed["suggestion"] != "use colors instead" {
		t.Errorf("deny response missing suggestion field")
	}
	if _, has := parsed["updatedInput"]; has {
		t.Errorf("deny response should not have updatedInput when empty")
	}
}

func TestHookResponse_ToClaudeCode_Allow(t *testing.T) {
	resp := domain.HookResponse{Decision: domain.DecisionAllow}
	cc := resp.ToClaudeCode(domain.HookPreToolUse)

	data, err := json.Marshal(cc)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	cont, ok := parsed["continue"].(bool)
	if !ok || !cont {
		t.Errorf("expected continue=true, got %v", parsed["continue"])
	}
	if _, has := parsed["stopReason"]; has {
		t.Error("allow response should not have stopReason")
	}

	hso, ok := parsed["hookSpecificOutput"].(map[string]any)
	if !ok {
		t.Fatal("missing hookSpecificOutput")
	}
	if hso["hookEventName"] != domain.HookPreToolUse {
		t.Errorf("hookEventName = %v, want %s", hso["hookEventName"], domain.HookPreToolUse)
	}
	if hso["permissionDecision"] != "allow" {
		t.Errorf("permissionDecision = %v, want allow", hso["permissionDecision"])
	}
}

func TestHookResponse_ToClaudeCode_Deny(t *testing.T) {
	resp := domain.HookResponse{
		Decision:   domain.DecisionDeny,
		Reason:     "blocked by policy",
		Suggestion: "use a safer command",
	}
	cc := resp.ToClaudeCode(domain.HookPostToolUse)

	data, err := json.Marshal(cc)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	cont, ok := parsed["continue"].(bool)
	if !ok || cont {
		t.Errorf("expected continue=false, got %v", parsed["continue"])
	}
	if parsed["stopReason"] != "blocked by policy" {
		t.Errorf("stopReason = %v, want 'blocked by policy'", parsed["stopReason"])
	}

	hso := parsed["hookSpecificOutput"].(map[string]any)
	if hso["permissionDecision"] != "deny" {
		t.Errorf("permissionDecision = %v, want deny", hso["permissionDecision"])
	}
	if hso["permissionDecisionReason"] != "blocked by policy" {
		t.Errorf("permissionDecisionReason = %v, want 'blocked by policy'", hso["permissionDecisionReason"])
	}
	if hso["additionalContext"] != "use a safer command" {
		t.Errorf("additionalContext = %v, want 'use a safer command'", hso["additionalContext"])
	}
}

func TestHookResponse_ToClaudeCode_WithUpdatedInput(t *testing.T) {
	updated := map[string]any{"command": "ls -la", "safe": true}
	resp := domain.HookResponse{
		Decision:     domain.DecisionAllow,
		UpdatedInput: updated,
	}
	cc := resp.ToClaudeCode(domain.HookPreToolUse)

	hso := cc.HookSpecificOutput
	if hso == nil {
		t.Fatal("missing hookSpecificOutput")
	}
	if hso.UpdatedInput["command"] != "ls -la" {
		t.Errorf("updatedInput.command = %v, want 'ls -la'", hso.UpdatedInput["command"])
	}
	if hso.UpdatedInput["safe"] != true {
		t.Errorf("updatedInput.safe = %v, want true", hso.UpdatedInput["safe"])
	}
}

func TestHookResponse_ToCopilotCLI_Allow(t *testing.T) {
	resp := domain.HookResponse{Decision: domain.DecisionAllow}
	cli := resp.ToCopilotCLI()

	data, err := json.Marshal(cli)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if parsed["permissionDecision"] != "allow" {
		t.Errorf("permissionDecision = %v, want allow", parsed["permissionDecision"])
	}
	if _, has := parsed["permissionDecisionReason"]; has {
		t.Error("allow response should not have permissionDecisionReason")
	}
	if _, has := parsed["modifiedArgs"]; has {
		t.Error("allow response should not have modifiedArgs when empty")
	}
}

func TestHookResponse_ToCopilotCLI_Deny(t *testing.T) {
	resp := domain.HookResponse{
		Decision: domain.DecisionDeny,
		Reason:   "package not allowed",
	}
	cli := resp.ToCopilotCLI()

	data, err := json.Marshal(cli)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if parsed["permissionDecision"] != "deny" {
		t.Errorf("permissionDecision = %v, want deny", parsed["permissionDecision"])
	}
	if parsed["permissionDecisionReason"] != "package not allowed" {
		t.Errorf("permissionDecisionReason = %v, want 'package not allowed'", parsed["permissionDecisionReason"])
	}
}

func TestHookResponse_ToCopilotCLI_WithModifiedArgs(t *testing.T) {
	updated := map[string]any{"path": "/safe/dir", "recursive": false}
	resp := domain.HookResponse{
		Decision:     domain.DecisionAllow,
		UpdatedInput: updated,
	}
	cli := resp.ToCopilotCLI()

	if cli.ModifiedArgs["path"] != "/safe/dir" {
		t.Errorf("modifiedArgs.path = %v, want '/safe/dir'", cli.ModifiedArgs["path"])
	}
	if cli.ModifiedArgs["recursive"] != false {
		t.Errorf("modifiedArgs.recursive = %v, want false", cli.ModifiedArgs["recursive"])
	}
}

func TestRawInput_Kinds(t *testing.T) {
	// Verify all RawInput implementations satisfy the interface
	var inputs []domain.RawInput
	inputs = append(inputs, domain.GitDiffInput{DiffText: "diff"})
	inputs = append(inputs, domain.LockfileInput{Format: "npm"})
	inputs = append(inputs, domain.ShellHistoryInput{Shell: "zsh"})
	inputs = append(inputs, domain.HookPayloadInput{})

	if len(inputs) != 4 {
		t.Errorf("expected 4 RawInput types, got %d", len(inputs))
	}
}
