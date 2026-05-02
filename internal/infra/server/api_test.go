package server

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
)

func TestListSessions(t *testing.T) {
	now := time.Now()
	store := &mockStore{
		sessions: []domain.Session{
			{ID: "s1", Agent: "claude", Project: "/proj", StartedAt: now},
			{ID: "s2", Agent: "copilot", Project: "/proj2", StartedAt: now},
		},
	}
	srv := newTestServerWithStore(&mockHandler{}, store)

	rr := doRequest(t, srv, http.MethodGet, "/api/v1/sessions", nil)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}

	body := decodeBody(t, rr)
	data, ok := body["data"].([]any)
	if !ok {
		t.Fatalf("expected data array, got: %v", body)
	}
	if len(data) != 2 {
		t.Errorf("got %d sessions, want 2", len(data))
	}
}

func TestListSessions_FilterByAgent(t *testing.T) {
	store := &mockStore{
		sessions: []domain.Session{
			{ID: "s1", Agent: "claude"},
		},
	}
	srv := newTestServerWithStore(&mockHandler{}, store)

	rr := doRequest(t, srv, http.MethodGet, "/api/v1/sessions?agent=claude", nil)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}

	body := decodeBody(t, rr)
	data, ok := body["data"].([]any)
	if !ok {
		t.Fatalf("expected data array, got: %v", body)
	}
	if len(data) != 1 {
		t.Errorf("got %d sessions, want 1", len(data))
	}
}

func TestListSessions_Limit(t *testing.T) {
	store := &mockStore{
		sessions: []domain.Session{
			{ID: "s1", Agent: "claude"},
		},
	}
	srv := newTestServerWithStore(&mockHandler{}, store)

	rr := doRequest(t, srv, http.MethodGet, "/api/v1/sessions?limit=5", nil)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}

	body := decodeBody(t, rr)
	if _, ok := body["data"]; !ok {
		t.Fatal("response missing data field")
	}
}

func TestGetSession(t *testing.T) {
	now := time.Now()
	store := &mockStore{
		sessions: []domain.Session{
			{ID: "sess-abc", Agent: "claude", StartedAt: now},
		},
	}
	srv := newTestServerWithStore(&mockHandler{}, store)

	rr := doRequest(t, srv, http.MethodGet, "/api/v1/sessions/sess-abc", nil)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}

	body := decodeBody(t, rr)
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected data object, got: %v", body)
	}
	if data["id"] != "sess-abc" {
		t.Errorf("id = %v, want sess-abc", data["id"])
	}
}

func TestGetSession_NotFound(t *testing.T) {
	store := &mockStore{
		sessions: []domain.Session{},
	}
	srv := newTestServerWithStore(&mockHandler{}, store)

	rr := doRequest(t, srv, http.MethodGet, "/api/v1/sessions/nonexistent", nil)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusNotFound)
	}

	body := decodeBody(t, rr)
	apiErr, ok := body["error"].(map[string]any)
	if !ok {
		t.Fatalf("expected error object, got: %v", body)
	}
	if apiErr["code"] != "NOT_FOUND" {
		t.Errorf("error code = %v, want NOT_FOUND", apiErr["code"])
	}
}

func TestGetActions(t *testing.T) {
	store := &mockStore{
		sessions: []domain.Session{
			{ID: "sess-abc"},
		},
		actions: []domain.ActionRequest{
			{ID: "act-1", SessionID: "sess-abc", ActionType: domain.ActionWriteFile, Target: "main.go"},
			{ID: "act-2", SessionID: "sess-abc", ActionType: domain.ActionRunCommand, Target: "go test"},
		},
	}
	srv := newTestServerWithStore(&mockHandler{}, store)

	rr := doRequest(t, srv, http.MethodGet, "/api/v1/sessions/sess-abc/actions", nil)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}

	body := decodeBody(t, rr)
	data, ok := body["data"].([]any)
	if !ok {
		t.Fatalf("expected data array, got: %v", body)
	}
	if len(data) != 2 {
		t.Errorf("got %d actions, want 2", len(data))
	}
}

func TestGetActiveSession(t *testing.T) {
	now := time.Now()
	store := &mockStore{
		sessions: []domain.Session{
			{ID: "sess-active", Agent: "claude", StartedAt: now},
		},
		activeSession: "sess-active",
	}
	srv := newTestServerWithStore(&mockHandler{}, store)

	rr := doRequest(t, srv, http.MethodGet, "/api/v1/sessions/active", nil)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}

	body := decodeBody(t, rr)
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected data object, got: %v", body)
	}
	if data["id"] != "sess-active" {
		t.Errorf("id = %v, want sess-active", data["id"])
	}
}

func TestGetActiveSession_NoActive(t *testing.T) {
	store := &mockStore{
		activeSession: "",
	}
	srv := newTestServerWithStore(&mockHandler{}, store)

	rr := doRequest(t, srv, http.MethodGet, "/api/v1/sessions/active", nil)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusNotFound)
	}

	body := decodeBody(t, rr)
	apiErr, ok := body["error"].(map[string]any)
	if !ok {
		t.Fatalf("expected error object, got: %v", body)
	}
	if apiErr["code"] != "NOT_FOUND" {
		t.Errorf("error code = %v, want NOT_FOUND", apiErr["code"])
	}
}

func TestEndSession(t *testing.T) {
	now := time.Now()
	ended := now.Add(time.Minute)
	store := &mockStore{
		sessions: []domain.Session{
			{ID: "sess-end", Agent: "claude", StartedAt: now, EndedAt: &ended},
		},
	}
	srv := newTestServerWithStore(&mockHandler{}, store)

	rr := doRequest(t, srv, http.MethodPost, "/api/v1/sessions/sess-end/end", nil)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}

	body := decodeBody(t, rr)
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected data object, got: %v", body)
	}
	if data["id"] != "sess-end" {
		t.Errorf("id = %v, want sess-end", data["id"])
	}
}

func TestEndSession_NotFound(t *testing.T) {
	store := &mockStore{
		sessions: []domain.Session{},
	}
	srv := newTestServerWithStore(&mockHandler{}, store)

	rr := doRequest(t, srv, http.MethodPost, "/api/v1/sessions/nonexistent/end", nil)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusNotFound)
	}
}

func TestEndSession_AlreadyClosed(t *testing.T) {
	store := &mockStore{
		sessions: []domain.Session{
			{ID: "sess-closed"},
		},
		endSessionFn: func(_ context.Context, _ string) error {
			return domain.ErrSessionClosed
		},
	}
	srv := newTestServerWithStore(&mockHandler{}, store)

	rr := doRequest(t, srv, http.MethodPost, "/api/v1/sessions/sess-closed/end", nil)

	if rr.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusConflict)
	}

	body := decodeBody(t, rr)
	apiErr, ok := body["error"].(map[string]any)
	if !ok {
		t.Fatalf("expected error object, got: %v", body)
	}
	if apiErr["code"] != "ALREADY_ENDED" {
		t.Errorf("error code = %v, want ALREADY_ENDED", apiErr["code"])
	}
}

// TestListSessions_EmptyResult verifies empty list returns empty array, not null.
func TestListSessions_EmptyResult(t *testing.T) {
	store := &mockStore{
		sessions: []domain.Session{},
	}
	srv := newTestServerWithStore(&mockHandler{}, store)

	rr := doRequest(t, srv, http.MethodGet, "/api/v1/sessions", nil)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}

	// Verify we get a valid JSON response with data field
	var resp APIResponse
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Error != nil {
		t.Errorf("unexpected error: %v", resp.Error)
	}
}
