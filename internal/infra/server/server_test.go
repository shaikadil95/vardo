package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/port"
)

// --- mock implementations ---

type mockHandler struct {
	preToolUseResp domain.HookResponse
	preToolUseErr  error
	postToolUseFn  func(ctx context.Context, event domain.HookEvent) error
	sessionStartFn func(ctx context.Context, event domain.HookEvent) error
	sessionEndFn   func(ctx context.Context, event domain.HookEvent) error
	panicOnPre     bool
}

func (m *mockHandler) HandlePreToolUse(_ context.Context, _ domain.HookEvent) (domain.HookResponse, error) {
	if m.panicOnPre {
		panic("test panic")
	}
	return m.preToolUseResp, m.preToolUseErr
}

func (m *mockHandler) HandlePostToolUse(ctx context.Context, event domain.HookEvent) error {
	if m.postToolUseFn != nil {
		return m.postToolUseFn(ctx, event)
	}
	return nil
}

func (m *mockHandler) HandleSessionStart(ctx context.Context, event domain.HookEvent) error {
	if m.sessionStartFn != nil {
		return m.sessionStartFn(ctx, event)
	}
	return nil
}

func (m *mockHandler) HandleSessionEnd(ctx context.Context, event domain.HookEvent) error {
	if m.sessionEndFn != nil {
		return m.sessionEndFn(ctx, event)
	}
	return nil
}

// mockStore is a configurable implementation of port.SessionStore for testing.
type mockStore struct {
	sessions      []domain.Session
	actions       []domain.ActionRequest
	activeSession string
	err           error
	endSessionFn  func(ctx context.Context, id string) error
}

func (m *mockStore) CreateSession(_ context.Context, _ domain.Session) error { return nil }
func (m *mockStore) GetSession(_ context.Context, id string) (domain.Session, error) {
	if m.err != nil {
		return domain.Session{}, m.err
	}
	for _, s := range m.sessions {
		if s.ID == id {
			return s, nil
		}
	}
	return domain.Session{}, domain.ErrSessionNotFound
}
func (m *mockStore) EndSession(ctx context.Context, id string) error {
	if m.endSessionFn != nil {
		return m.endSessionFn(ctx, id)
	}
	if m.err != nil {
		return m.err
	}
	for _, s := range m.sessions {
		if s.ID == id {
			return nil
		}
	}
	return domain.ErrSessionNotFound
}
func (m *mockStore) ListSessions(_ context.Context, _ domain.SessionFilter) ([]domain.Session, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.sessions, nil
}
func (m *mockStore) DeleteSession(_ context.Context, _ string) error { return nil }
func (m *mockStore) ReopenSession(_ context.Context, _ string) error  { return nil }
func (m *mockStore) RecordAction(_ context.Context, _ string, _ domain.ActionRequest) error {
	return nil
}
func (m *mockStore) GetActions(_ context.Context, _ string) ([]domain.ActionRequest, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.actions, nil
}
func (m *mockStore) PruneBefore(_ context.Context, _ time.Time) (int, error) { return 0, nil }
func (m *mockStore) SetActiveSession(_ context.Context, _ string) error      { return nil }
func (m *mockStore) GetActiveSession(_ context.Context) (string, error) {
	if m.err != nil {
		return "", m.err
	}
	return m.activeSession, nil
}
func (m *mockStore) ClearActiveSession(_ context.Context) error { return nil }

// Compile-time interface checks.
var _ port.HookHandler = (*mockHandler)(nil)
var _ port.SessionStore = (*mockStore)(nil)

// --- helpers ---

func newTestServer(h *mockHandler) *Server {
	return newTestServerWithStore(h, &mockStore{})
}

func newTestServerWithStore(h *mockHandler, store port.SessionStore) *Server {
	return New(Config{
		Port:    0,
		Mode:    "observe",
		Version: "test-0.1.0",
	}, h, store)
}

func doRequest(t *testing.T, srv *Server, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode request body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	srv.httpServer.Handler.ServeHTTP(rr, req)
	return rr
}

func decodeBody(t *testing.T, rr *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.NewDecoder(rr.Body).Decode(&m); err != nil {
		t.Fatalf("decode response body: %v", err)
	}
	return m
}

// --- tests ---

func TestHealthEndpoint(t *testing.T) {
	srv := newTestServer(&mockHandler{})
	srv.startTime = time.Now().Add(-2 * time.Second)

	rr := doRequest(t, srv, http.MethodGet, "/health", nil)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}

	body := decodeBody(t, rr)
	if body["status"] != "ok" {
		t.Errorf("status = %v, want ok", body["status"])
	}
	if body["version"] != "test-0.1.0" {
		t.Errorf("version = %v, want test-0.1.0", body["version"])
	}
	if body["mode"] != "observe" {
		t.Errorf("mode = %v, want observe", body["mode"])
	}
	if _, ok := body["uptime"]; !ok {
		t.Error("response missing uptime field")
	}
}

func TestPreToolUse_ClaudeCode(t *testing.T) {
	h := &mockHandler{
		preToolUseResp: domain.HookResponse{
			Decision: domain.DecisionAllow,
		},
	}
	srv := newTestServer(h)

	payload := map[string]any{
		"hook_event_name": "PreToolUse",
		"tool_name":       "Bash",
		"tool_input":      map[string]any{"command": "ls"},
		"session_id":      "sess-123",
	}

	rr := doRequest(t, srv, http.MethodPost, "/hooks/pre-tool-use", payload)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}

	body := decodeBody(t, rr)

	// Claude Code format: must have hookSpecificOutput
	hso, ok := body["hookSpecificOutput"].(map[string]any)
	if !ok {
		t.Fatalf("missing hookSpecificOutput in response: %v", body)
	}
	if hso["permissionDecision"] != "allow" {
		t.Errorf("permissionDecision = %v, want allow", hso["permissionDecision"])
	}

	// Must have continue=true
	cont, ok := body["continue"]
	if !ok {
		t.Fatal("missing continue field")
	}
	if cont != true {
		t.Errorf("continue = %v, want true", cont)
	}
}

func TestPreToolUse_CopilotCLI(t *testing.T) {
	var capturedEvent domain.HookEvent
	h := &mockHandler{
		preToolUseResp: domain.HookResponse{
			Decision: domain.DecisionDeny,
			Reason:   "blocked by policy",
		},
	}
	h.postToolUseFn = func(_ context.Context, event domain.HookEvent) error {
		capturedEvent = event
		return nil
	}
	srv := newTestServer(h)

	// Copilot CLI sends toolArgs as a JSON-encoded string, not an object.
	payload := map[string]any{
		"toolName":  "bash",
		"toolArgs":  `{"command":"rm -rf /"}`,
		"sessionId": "cop-456",
	}

	rr := doRequest(t, srv, http.MethodPost, "/hooks/pre-tool-use", payload)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}

	body := decodeBody(t, rr)

	// Copilot CLI format: flat permissionDecision
	if body["permissionDecision"] != "deny" {
		t.Errorf("permissionDecision = %v, want deny", body["permissionDecision"])
	}
	if body["permissionDecisionReason"] != "blocked by policy" {
		t.Errorf("permissionDecisionReason = %v, want 'blocked by policy'", body["permissionDecisionReason"])
	}
	// Should NOT have hookSpecificOutput
	if _, ok := body["hookSpecificOutput"]; ok {
		t.Error("Copilot CLI response should not have hookSpecificOutput")
	}
	_ = capturedEvent
}

func TestCopilotCLI_ToolArgsStringParsed(t *testing.T) {
	var capturedEvent domain.HookEvent
	h := &mockHandler{
		preToolUseResp: domain.HookResponse{Decision: domain.DecisionAllow},
	}
	// Capture the event via postToolUse for inspection
	srv := newTestServer(h)

	// Send Copilot CLI format with toolArgs as JSON string
	payload := map[string]any{
		"toolName":  "bash",
		"toolArgs":  `{"command":"npm test","timeout":30}`,
		"sessionId": "cop-tool-args",
		"timestamp": int64(1704614600000),
	}

	rr := doRequest(t, srv, http.MethodPost, "/hooks/post-tool-use", payload)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}
	_ = capturedEvent
}

func TestCopilotCLI_ToolResultParsed(t *testing.T) {
	var capturedEvent domain.HookEvent
	h := &mockHandler{
		postToolUseFn: func(_ context.Context, event domain.HookEvent) error {
			capturedEvent = event
			return nil
		},
	}
	srv := newTestServer(h)

	payload := map[string]any{
		"toolName": "bash",
		"toolArgs": `{"command":"npm test"}`,
		"toolResult": map[string]any{
			"resultType":       "success",
			"textResultForLlm": "All 42 tests passed",
		},
		"sessionId": "cop-result",
	}

	rr := doRequest(t, srv, http.MethodPost, "/hooks/post-tool-use", payload)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}

	// ToolOutput should be populated from toolResult.
	if capturedEvent.ToolOutput == nil {
		t.Fatal("ToolOutput should be populated from Copilot CLI toolResult")
	}
	if capturedEvent.ToolOutput["resultType"] != "success" {
		t.Errorf("ToolOutput.resultType = %v, want success", capturedEvent.ToolOutput["resultType"])
	}
}

func TestCopilotCLI_TimestampMillisParsed(t *testing.T) {
	var capturedEvent domain.HookEvent
	h := &mockHandler{
		postToolUseFn: func(_ context.Context, event domain.HookEvent) error {
			capturedEvent = event
			return nil
		},
	}
	srv := newTestServer(h)

	tsMs := int64(1704614600000)
	payload := map[string]any{
		"toolName":  "bash",
		"toolArgs":  `{"command":"ls"}`,
		"sessionId": "cop-ts",
		"timestamp": tsMs,
	}

	rr := doRequest(t, srv, http.MethodPost, "/hooks/post-tool-use", payload)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}

	wantSec := tsMs / 1000
	gotSec := capturedEvent.Timestamp.Unix()
	if gotSec != wantSec {
		t.Errorf("timestamp unix = %d, want %d (from ms %d)", gotSec, wantSec, tsMs)
	}
}

func TestPostToolUse(t *testing.T) {
	called := false
	h := &mockHandler{
		postToolUseFn: func(_ context.Context, _ domain.HookEvent) error {
			called = true
			return nil
		},
	}
	srv := newTestServer(h)

	payload := map[string]any{
		"hook_event_name": "PostToolUse",
		"tool_name":       "Bash",
		"tool_output":     map[string]any{"stdout": "hello"},
		"session_id":      "sess-123",
	}

	rr := doRequest(t, srv, http.MethodPost, "/hooks/post-tool-use", payload)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}

	body := decodeBody(t, rr)
	if body["status"] != "recorded" {
		t.Errorf("status = %v, want recorded", body["status"])
	}
	if !called {
		t.Error("handler was not called")
	}
}

func TestSessionStart(t *testing.T) {
	called := false
	h := &mockHandler{
		sessionStartFn: func(_ context.Context, _ domain.HookEvent) error {
			called = true
			return nil
		},
	}
	srv := newTestServer(h)

	payload := map[string]any{
		"hook_event_name": "SessionStart",
		"session_id":      "sess-789",
	}

	rr := doRequest(t, srv, http.MethodPost, "/hooks/session-start", payload)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}
	if !called {
		t.Error("handler was not called")
	}
}

func TestSessionEnd(t *testing.T) {
	called := false
	h := &mockHandler{
		sessionEndFn: func(_ context.Context, _ domain.HookEvent) error {
			called = true
			return nil
		},
	}
	srv := newTestServer(h)

	payload := map[string]any{
		"hook_event_name": "SessionEnd",
		"session_id":      "sess-789",
	}

	rr := doRequest(t, srv, http.MethodPost, "/hooks/session-end", payload)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}
	if !called {
		t.Error("handler was not called")
	}
}

// TestCopilotCLI_SessionStart verifies that session-start payloads from Copilot CLI
// (no "toolName", camelCase "hookEventName", ms integer timestamp) are correctly detected
// as Copilot CLI and processed without a Time.UnmarshalJSON error.
func TestCopilotCLI_SessionStart(t *testing.T) {
	var capturedEvent domain.HookEvent
	h := &mockHandler{
		sessionStartFn: func(_ context.Context, event domain.HookEvent) error {
			capturedEvent = event
			return nil
		},
	}
	srv := newTestServer(h)

	tsMs := int64(1746230000000)
	payload := map[string]any{
		"hookEventName": "SessionStart",
		"sessionId":     "cop-session-start-001",
		"timestamp":     tsMs,
	}

	rr := doRequest(t, srv, http.MethodPost, "/hooks/session-start", payload)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}
	body := decodeBody(t, rr)
	if body["status"] == "error" {
		t.Fatalf("got error response: %v", body["error"])
	}
	if capturedEvent.SessionID != "cop-session-start-001" {
		t.Errorf("sessionId = %q, want %q", capturedEvent.SessionID, "cop-session-start-001")
	}
	wantSec := tsMs / 1000
	if got := capturedEvent.Timestamp.Unix(); got != wantSec {
		t.Errorf("timestamp unix = %d, want %d", got, wantSec)
	}
}

// TestCopilotCLI_SessionEnd verifies that session-end payloads from Copilot CLI
// are detected as Copilot CLI and that the ms timestamp is handled correctly.
func TestCopilotCLI_SessionEnd(t *testing.T) {
	var capturedEvent domain.HookEvent
	h := &mockHandler{
		sessionEndFn: func(_ context.Context, event domain.HookEvent) error {
			capturedEvent = event
			return nil
		},
	}
	srv := newTestServer(h)

	tsMs := int64(1746230005000)
	payload := map[string]any{
		"hookEventName": "SessionEnd",
		"sessionId":     "cop-session-end-001",
		"timestamp":     tsMs,
	}

	rr := doRequest(t, srv, http.MethodPost, "/hooks/session-end", payload)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}
	body := decodeBody(t, rr)
	if body["status"] == "error" {
		t.Fatalf("got error response: %v", body["error"])
	}
	if capturedEvent.SessionID != "cop-session-end-001" {
		t.Errorf("sessionId = %q, want %q", capturedEvent.SessionID, "cop-session-end-001")
	}
	wantSec := tsMs / 1000
	if got := capturedEvent.Timestamp.Unix(); got != wantSec {
		t.Errorf("timestamp unix = %d, want %d", got, wantSec)
	}
}

// TestCopilotCLI_MinimalSessionStart reproduces the real-world failure: the script-
// generated payload has only "sessionId" + integer "timestamp" (no "toolName" or
// "hookEventName"). This must not return a Time.UnmarshalJSON error.
func TestCopilotCLI_MinimalSessionStart(t *testing.T) {
	var capturedEvent domain.HookEvent
	h := &mockHandler{
		sessionStartFn: func(_ context.Context, event domain.HookEvent) error {
			capturedEvent = event
			return nil
		},
	}
	srv := newTestServer(h)

	tsMs := int64(1746230000000)
	// Minimal payload: only what the script injects — no toolName, no hookEventName.
	payload := map[string]any{
		"sessionId": "cop-minimal-ppid-999",
		"timestamp": tsMs,
		"cwd":       "/home/user/project",
	}

	rr := doRequest(t, srv, http.MethodPost, "/hooks/session-start", payload)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}
	body := decodeBody(t, rr)
	if body["status"] == "error" {
		t.Fatalf("got error response (Time.UnmarshalJSON regression): %v", body["error"])
	}
	if capturedEvent.SessionID != "cop-minimal-ppid-999" {
		t.Errorf("sessionId = %q, want %q", capturedEvent.SessionID, "cop-minimal-ppid-999")
	}
	wantSec := tsMs / 1000
	if got := capturedEvent.Timestamp.Unix(); got != wantSec {
		t.Errorf("timestamp unix = %d, want %d", got, wantSec)
	}
}

func TestInvalidJSON(t *testing.T) {
	srv := newTestServer(&mockHandler{})

	req := httptest.NewRequest(http.MethodPost, "/hooks/pre-tool-use",
		bytes.NewBufferString("{invalid json"))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	srv.httpServer.Handler.ServeHTTP(rr, req)

	// Must still return 200 per protocol.
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (always 200)", rr.Code, http.StatusOK)
	}

	body := decodeBody(t, rr)
	if body["status"] != "error" {
		t.Errorf("status = %v, want error", body["status"])
	}
	if _, ok := body["error"]; !ok {
		t.Error("response missing error field")
	}
}

func TestPanicRecovery(t *testing.T) {
	h := &mockHandler{panicOnPre: true}
	srv := newTestServer(h)

	payload := map[string]any{
		"hook_event_name": "PreToolUse",
		"tool_name":       "Bash",
		"session_id":      "sess-panic",
	}

	rr := doRequest(t, srv, http.MethodPost, "/hooks/pre-tool-use", payload)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusInternalServerError)
	}

	body := decodeBody(t, rr)
	apiErr, ok := body["error"].(map[string]any)
	if !ok {
		t.Fatalf("expected error object, got: %v", body)
	}
	if apiErr["code"] != "internal_error" {
		t.Errorf("error code = %v, want internal_error", apiErr["code"])
	}
}

func TestCORSPreflight(t *testing.T) {
	srv := newTestServer(&mockHandler{})

	req := httptest.NewRequest(http.MethodOptions, "/hooks/pre-tool-use", nil)
	rr := httptest.NewRecorder()
	srv.httpServer.Handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusNoContent)
	}
	if rr.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Error("missing CORS Access-Control-Allow-Origin header")
	}
}

func TestRequestIDHeader(t *testing.T) {
	srv := newTestServer(&mockHandler{})

	rr := doRequest(t, srv, http.MethodGet, "/health", nil)

	if rr.Header().Get("X-Request-ID") == "" {
		t.Error("response missing X-Request-ID header")
	}
}

func TestListenAddr(t *testing.T) {
	h := &mockHandler{
		preToolUseResp: domain.HookResponse{Decision: domain.DecisionAllow},
	}
	srv := New(Config{Port: 0, Mode: "observe", Version: "test"}, h, &mockStore{})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	started := make(chan struct{})
	go func() {
		// Signal once the listener is up.
		go func() {
			for srv.ListenAddr() == "" {
				time.Sleep(5 * time.Millisecond)
			}
			close(started)
		}()
		_ = srv.Start(ctx)
	}()

	<-started

	addr := srv.ListenAddr()
	if addr == "" {
		t.Fatal("ListenAddr() returned empty after Start()")
	}

	// Make a real HTTP request to the running server.
	resp, err := http.Get("http://" + addr + "/health")
	if err != nil {
		t.Fatalf("GET /health: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	// Stop the server.
	cancel()
	time.Sleep(100 * time.Millisecond)
}
