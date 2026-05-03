package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/vardotech/sentinel/internal/adapter/ingester/hook"
	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/port"
)

// --- hook-specific mocks (scoped to this test file) ---

type hookMockStore struct {
	sessions      map[string]domain.Session
	actions       map[string][]domain.ActionRequest
	activeSession string
	createErr     error
	recordErr     error
	endErr        error
	reopened      []string
}

func newHookMockStore() *hookMockStore {
	return &hookMockStore{
		sessions: make(map[string]domain.Session),
		actions:  make(map[string][]domain.ActionRequest),
	}
}

func (m *hookMockStore) CreateSession(_ context.Context, s domain.Session) error {
	if m.createErr != nil {
		return m.createErr
	}
	m.sessions[s.ID] = s
	return nil
}

func (m *hookMockStore) GetSession(_ context.Context, id string) (domain.Session, error) {
	s, ok := m.sessions[id]
	if !ok {
		return domain.Session{}, domain.ErrSessionNotFound
	}
	return s, nil
}

func (m *hookMockStore) EndSession(_ context.Context, id string) error {
	if m.endErr != nil {
		return m.endErr
	}
	s, ok := m.sessions[id]
	if !ok {
		return domain.ErrSessionNotFound
	}
	now := time.Now()
	s.EndedAt = &now
	m.sessions[id] = s
	return nil
}

func (m *hookMockStore) ReopenSession(_ context.Context, id string) error {
	s, ok := m.sessions[id]
	if !ok {
		return domain.ErrSessionNotFound
	}
	s.EndedAt = nil
	m.sessions[id] = s
	m.reopened = append(m.reopened, id)
	return nil
}

func (m *hookMockStore) ListSessions(context.Context, domain.SessionFilter) ([]domain.Session, error) {
	return nil, nil
}

func (m *hookMockStore) DeleteSession(context.Context, string) error { return nil }

func (m *hookMockStore) RecordAction(_ context.Context, sessionID string, action domain.ActionRequest) error {
	if m.recordErr != nil {
		return m.recordErr
	}
	m.actions[sessionID] = append(m.actions[sessionID], action)
	return nil
}

func (m *hookMockStore) GetActions(_ context.Context, sessionID string) ([]domain.ActionRequest, error) {
	return m.actions[sessionID], nil
}

func (m *hookMockStore) PruneBefore(context.Context, time.Time) (int, error) { return 0, nil }

func (m *hookMockStore) SetActiveSession(_ context.Context, sessionID string) error {
	m.activeSession = sessionID
	return nil
}

func (m *hookMockStore) GetActiveSession(_ context.Context) (string, error) {
	return m.activeSession, nil
}

func (m *hookMockStore) ClearActiveSession(_ context.Context) error {
	m.activeSession = ""
	return nil
}

type hookMockNormalizer struct {
	called bool
}

func (m *hookMockNormalizer) Normalize(_ context.Context, _ *domain.ActionRequest) error {
	m.called = true
	return nil
}

type hookMockPolicy struct {
	decision domain.PolicyDecision
	err      error
}

func (m *hookMockPolicy) Evaluate(_ context.Context, _ domain.ActionRequest) (domain.PolicyDecision, error) {
	return m.decision, m.err
}

// --- helpers ---

func newTestHookService(store port.SessionStore, norm port.Normalizer, pol port.PolicyEvaluator) *HookService {
	return NewHookService(store, norm, pol, hook.New(), nil)
}

func bashEvent() domain.HookEvent {
	return domain.HookEvent{
		HookType:  domain.HookPreToolUse,
		AgentType: domain.AgentClaudeCode,
		ToolName:  "Bash",
		ToolInput: map[string]any{"command": "echo hello"},
		SessionID: "sess-1",
		Timestamp: time.Now(),
		CWD:       "/project",
	}
}

// --- compile-time interface check ---

var _ port.HookHandler = (*HookService)(nil)

// --- PreToolUse tests ---

func TestPreToolUse_Allow(t *testing.T) {
	store := newHookMockStore()
	norm := &hookMockNormalizer{}
	pol := &hookMockPolicy{decision: domain.PolicyDecision{Decision: domain.DecisionAllow}}
	svc := newTestHookService(store, norm, pol)

	resp, err := svc.HandlePreToolUse(context.Background(), bashEvent())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Decision != domain.DecisionAllow {
		t.Errorf("expected allow, got %s", resp.Decision)
	}
	if !norm.called {
		t.Error("normalizer should have been called")
	}
}

func TestPreToolUse_Deny(t *testing.T) {
	store := newHookMockStore()
	pol := &hookMockPolicy{
		decision: domain.PolicyDecision{
			Decision:   domain.DecisionDeny,
			Reason:     "dangerous command",
			Suggestion: "use a safer alternative",
		},
	}
	svc := newTestHookService(store, nil, pol)

	resp, err := svc.HandlePreToolUse(context.Background(), bashEvent())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Decision != domain.DecisionDeny {
		t.Errorf("expected deny, got %s", resp.Decision)
	}
	if resp.Reason != "dangerous command" {
		t.Errorf("expected reason %q, got %q", "dangerous command", resp.Reason)
	}
	if resp.Suggestion != "use a safer alternative" {
		t.Errorf("expected suggestion %q, got %q", "use a safer alternative", resp.Suggestion)
	}
}

func TestPreToolUse_GracefulDegradation_BadEvent(t *testing.T) {
	store := newHookMockStore()
	svc := newTestHookService(store, nil, nil)

	// Empty event with no tool name still goes through ingester and produces an action,
	// but with nil policy it should allow.
	resp, err := svc.HandlePreToolUse(context.Background(), domain.HookEvent{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Decision != domain.DecisionAllow {
		t.Errorf("expected allow on empty event, got %s", resp.Decision)
	}
}

func TestPreToolUse_GracefulDegradation_PolicyError(t *testing.T) {
	store := newHookMockStore()
	pol := &hookMockPolicy{err: errors.New("policy engine down")}
	svc := newTestHookService(store, nil, pol)

	resp, err := svc.HandlePreToolUse(context.Background(), bashEvent())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Decision != domain.DecisionAllow {
		t.Errorf("expected allow on policy error, got %s", resp.Decision)
	}
}

func TestPreToolUse_NilNormalizerAndPolicy(t *testing.T) {
	store := newHookMockStore()
	svc := newTestHookService(store, nil, nil)

	resp, err := svc.HandlePreToolUse(context.Background(), bashEvent())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Decision != domain.DecisionAllow {
		t.Errorf("expected allow with nil normalizer/policy, got %s", resp.Decision)
	}
}

// --- PostToolUse tests ---

func TestPostToolUse_RecordsAction(t *testing.T) {
	store := newHookMockStore()
	store.sessions["sess-1"] = domain.Session{ID: "sess-1"}
	norm := &hookMockNormalizer{}
	svc := newTestHookService(store, norm, nil)

	event := bashEvent()
	event.HookType = domain.HookPostToolUse
	event.ToolOutput = map[string]any{"stdout": "hello"}

	err := svc.HandlePostToolUse(context.Background(), event)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !norm.called {
		t.Error("normalizer should have been called")
	}

	actions := store.actions["sess-1"]
	if len(actions) != 1 {
		t.Fatalf("expected 1 recorded action, got %d", len(actions))
	}
	if actions[0].SessionID != "sess-1" {
		t.Errorf("expected session_id %q, got %q", "sess-1", actions[0].SessionID)
	}
}

func TestPostToolUse_UsesActiveSession(t *testing.T) {
	store := newHookMockStore()
	store.activeSession = "active-sess"
	svc := newTestHookService(store, nil, nil)

	event := bashEvent()
	event.HookType = domain.HookPostToolUse
	event.SessionID = "" // no session ID in event

	err := svc.HandlePostToolUse(context.Background(), event)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	actions := store.actions["active-sess"]
	if len(actions) != 1 {
		t.Fatalf("expected 1 recorded action, got %d", len(actions))
	}
	if actions[0].SessionID != "active-sess" {
		t.Errorf("expected session_id %q, got %q", "active-sess", actions[0].SessionID)
	}
}

func TestPostToolUse_NoSession(t *testing.T) {
	store := newHookMockStore()
	svc := newTestHookService(store, nil, nil)

	event := bashEvent()
	event.HookType = domain.HookPostToolUse
	event.SessionID = ""

	err := svc.HandlePostToolUse(context.Background(), event)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// No actions should be recorded anywhere
	total := 0
	for _, a := range store.actions {
		total += len(a)
	}
	if total != 0 {
		t.Errorf("expected no actions recorded, got %d", total)
	}
}

// --- SessionStart tests ---

func TestSessionStart_CreatesSession(t *testing.T) {
	store := newHookMockStore()
	svc := newTestHookService(store, nil, nil)

	event := domain.HookEvent{
		HookType:  domain.HookSessionStart,
		AgentType: domain.AgentClaudeCode,
		CWD:       "/project",
	}

	err := svc.HandleSessionStart(context.Background(), event)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(store.sessions) != 1 {
		t.Fatalf("expected 1 session, got %d", len(store.sessions))
	}

	// Should have set active session
	if store.activeSession == "" {
		t.Error("expected active session to be set")
	}

	// Verify session properties
	sess := store.sessions[store.activeSession]
	if sess.Agent != domain.AgentClaudeCode {
		t.Errorf("expected agent %q, got %q", domain.AgentClaudeCode, sess.Agent)
	}
	if sess.Project != "/project" {
		t.Errorf("expected project %q, got %q", "/project", sess.Project)
	}
}

func TestSessionStart_WithExplicitID(t *testing.T) {
	store := newHookMockStore()
	svc := newTestHookService(store, nil, nil)

	event := domain.HookEvent{
		HookType:  domain.HookSessionStart,
		AgentType: domain.AgentCopilotCLI,
		SessionID: "my-session-id",
		CWD:       "/work",
	}

	err := svc.HandleSessionStart(context.Background(), event)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if _, ok := store.sessions["my-session-id"]; !ok {
		t.Error("expected session with explicit ID to be created")
	}
	if store.activeSession != "my-session-id" {
		t.Errorf("expected active session %q, got %q", "my-session-id", store.activeSession)
	}
}

func TestSessionStart_CreateError(t *testing.T) {
	store := newHookMockStore()
	store.createErr = errors.New("db full")
	svc := newTestHookService(store, nil, nil)

	event := domain.HookEvent{HookType: domain.HookSessionStart}
	err := svc.HandleSessionStart(context.Background(), event)
	if err == nil {
		t.Fatal("expected error")
	}
	if got := err.Error(); got != "creating session: db full" {
		t.Errorf("got %q", got)
	}
}

// --- SessionEnd tests ---

func TestSessionEnd_EndsSession(t *testing.T) {
	store := newHookMockStore()
	store.sessions["sess-1"] = domain.Session{ID: "sess-1"}
	store.activeSession = "sess-1"
	svc := newTestHookService(store, nil, nil)

	event := domain.HookEvent{
		HookType:  domain.HookSessionEnd,
		SessionID: "sess-1",
	}

	err := svc.HandleSessionEnd(context.Background(), event)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	sess := store.sessions["sess-1"]
	if sess.EndedAt == nil {
		t.Error("expected session to be ended")
	}
	if store.activeSession != "" {
		t.Errorf("expected active session to be cleared, got %q", store.activeSession)
	}
}

func TestSessionEnd_UsesActiveSession(t *testing.T) {
	store := newHookMockStore()
	store.sessions["active-sess"] = domain.Session{ID: "active-sess"}
	store.activeSession = "active-sess"
	svc := newTestHookService(store, nil, nil)

	event := domain.HookEvent{
		HookType: domain.HookSessionEnd,
		// No SessionID — should fall back to active
	}

	err := svc.HandleSessionEnd(context.Background(), event)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	sess := store.sessions["active-sess"]
	if sess.EndedAt == nil {
		t.Error("expected session to be ended")
	}
	if store.activeSession != "" {
		t.Error("expected active session to be cleared")
	}
}

func TestSessionEnd_NoSession(t *testing.T) {
	store := newHookMockStore()
	svc := newTestHookService(store, nil, nil)

	event := domain.HookEvent{
		HookType: domain.HookSessionEnd,
		// No SessionID and no active session
	}

	err := svc.HandleSessionEnd(context.Background(), event)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// TestPostToolUse_ReopensEndedSession verifies that if a Copilot CLI session was ended
// but the user resumes work without firing sessionStart again, the PostToolUse handler
// automatically reopens the session so it shows as active in sentinel history.
func TestPostToolUse_ReopensEndedSession(t *testing.T) {
	store := newHookMockStore()
	svc := newTestHookService(store, nil, nil)

	// Set up an already-ended session.
	now := time.Now()
	store.sessions["cop-ended"] = domain.Session{
		ID:      "cop-ended",
		EndedAt: &now,
	}

	// Simulate a tool hook arriving for the ended session (resume without sessionStart).
	event := domain.HookEvent{
		HookType:  domain.HookPostToolUse,
		AgentType: domain.AgentCopilotCLI,
		ToolName:  "bash",
		ToolInput: map[string]any{"command": "go test ./..."},
		SessionID: "cop-ended",
		Timestamp: time.Now(),
	}

	if err := svc.HandlePostToolUse(context.Background(), event); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Session must be reopened (EndedAt cleared).
	sess := store.sessions["cop-ended"]
	if sess.EndedAt != nil {
		t.Error("expected session to be reopened (EndedAt cleared), but it is still ended")
	}

	// Must be marked as active again.
	if store.activeSession != "cop-ended" {
		t.Errorf("activeSession = %q, want %q", store.activeSession, "cop-ended")
	}

	// Action must be recorded.
	if len(store.actions["cop-ended"]) == 0 {
		t.Error("expected action to be recorded for reopened session")
	}

	// ReopenSession must have been called exactly once.
	if len(store.reopened) != 1 || store.reopened[0] != "cop-ended" {
		t.Errorf("ReopenSession calls = %v, want [cop-ended]", store.reopened)
	}
}

// TestPostToolUse_ActiveSessionNotReopened verifies that an active (not ended) session
// is not touched by the reopen logic.
func TestPostToolUse_ActiveSessionNotReopened(t *testing.T) {
	store := newHookMockStore()
	svc := newTestHookService(store, nil, nil)

	store.sessions["cop-active"] = domain.Session{ID: "cop-active"}

	event := domain.HookEvent{
		HookType:  domain.HookPostToolUse,
		AgentType: domain.AgentCopilotCLI,
		ToolName:  "bash",
		ToolInput: map[string]any{"command": "ls"},
		SessionID: "cop-active",
		Timestamp: time.Now(),
	}

	if err := svc.HandlePostToolUse(context.Background(), event); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(store.reopened) != 0 {
		t.Errorf("ReopenSession should not have been called for an active session, got %v", store.reopened)
	}
}

// TestSessionStart_ReopensEndedSession verifies that HandleSessionStart reopens an
// already-ended session when the same session ID arrives (claude --resume or Copilot CLI
// resume with the same PPID-scoped ID).
func TestSessionStart_ReopensEndedSession(t *testing.T) {
	store := newHookMockStore()
	svc := newTestHookService(store, nil, nil)

	now := time.Now()
	store.sessions["resume-id"] = domain.Session{ID: "resume-id", EndedAt: &now}

	event := domain.HookEvent{
		HookType:  domain.HookSessionStart,
		AgentType: domain.AgentClaudeCode,
		SessionID: "resume-id",
		Timestamp: time.Now(),
	}

	if err := svc.HandleSessionStart(context.Background(), event); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	sess := store.sessions["resume-id"]
	if sess.EndedAt != nil {
		t.Error("expected EndedAt to be cleared after resume, but it is still set")
	}
	if store.activeSession != "resume-id" {
		t.Errorf("activeSession = %q, want %q", store.activeSession, "resume-id")
	}
	if len(store.reopened) != 1 || store.reopened[0] != "resume-id" {
		t.Errorf("ReopenSession calls = %v, want [resume-id]", store.reopened)
	}
}

// TestSessionStart_ActiveSessionResumed verifies that if an active (not ended) session
// receives a sessionStart again, it is just marked active without calling ReopenSession.
func TestSessionStart_ActiveSessionResumed(t *testing.T) {
	store := newHookMockStore()
	svc := newTestHookService(store, nil, nil)

	store.sessions["active-id"] = domain.Session{ID: "active-id"}

	event := domain.HookEvent{
		HookType:  domain.HookSessionStart,
		AgentType: domain.AgentClaudeCode,
		SessionID: "active-id",
		Timestamp: time.Now(),
	}

	if err := svc.HandleSessionStart(context.Background(), event); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if store.activeSession != "active-id" {
		t.Errorf("activeSession = %q, want %q", store.activeSession, "active-id")
	}
	if len(store.reopened) != 0 {
		t.Errorf("ReopenSession should not be called for an active session, got %v", store.reopened)
	}
}
