package app

import (
	"context"
	"testing"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
)

// branchMockStore supports multi-session ListSessions and per-session GetActions.
type branchMockStore struct {
	sessions []domain.Session
	actions  map[string][]domain.ActionRequest
}

func (m *branchMockStore) ListSessions(_ context.Context, f domain.SessionFilter) ([]domain.Session, error) {
	var out []domain.Session
	for _, s := range m.sessions {
		if f.Branch != "" && s.Branch != f.Branch {
			continue
		}
		out = append(out, s)
	}
	return out, nil
}

func (m *branchMockStore) GetActions(_ context.Context, sessionID string) ([]domain.ActionRequest, error) {
	return m.actions[sessionID], nil
}

func (m *branchMockStore) GetSession(_ context.Context, id string) (domain.Session, error) {
	for _, s := range m.sessions {
		if s.ID == id {
			return s, nil
		}
	}
	return domain.Session{}, domain.ErrSessionNotFound
}

func (m *branchMockStore) CreateSession(context.Context, domain.Session) error { return nil }
func (m *branchMockStore) EndSession(context.Context, string) error            { return nil }
func (m *branchMockStore) ReopenSession(context.Context, string) error         { return nil }
func (m *branchMockStore) DeleteSession(context.Context, string) error         { return nil }
func (m *branchMockStore) RecordAction(context.Context, string, domain.ActionRequest) error {
	return nil
}
func (m *branchMockStore) PruneBefore(context.Context, time.Time) (int, error) { return 0, nil }
func (m *branchMockStore) SetActiveSession(context.Context, string) error      { return nil }
func (m *branchMockStore) GetActiveSession(context.Context) (string, error)    { return "", nil }
func (m *branchMockStore) ClearActiveSession(context.Context) error            { return nil }

func TestRecapBranch_AggregatesAcrossSessions(t *testing.T) {
	now := time.Now()
	s1 := domain.Session{ID: "s1", Branch: "feature/auth", StartedAt: now.Add(-2 * time.Hour), Checkpoint: "abc"}
	s2 := domain.Session{ID: "s2", Branch: "feature/auth", StartedAt: now.Add(-1 * time.Hour), Checkpoint: "def"}

	act1 := domain.ActionRequest{
		ID: "a1", SessionID: "s1", ActionType: domain.ActionWriteFile,
		Target: "auth.go", Timestamp: now.Add(-90 * time.Minute),
		Source: domain.SourceHook,
	}
	act2 := domain.ActionRequest{
		ID: "a2", SessionID: "s2", ActionType: domain.ActionEditFile,
		Target: "handler.go", Timestamp: now.Add(-30 * time.Minute),
		Source: domain.SourceHook,
	}

	store := &branchMockStore{
		sessions: []domain.Session{s1, s2},
		actions:  map[string][]domain.ActionRequest{"s1": {act1}, "s2": {act2}},
	}

	svc := NewRecapService(store, nil, nil, NewNoiseFilter(FilterVerbose, nil), nil)
	result, err := svc.RecapBranch(context.Background(), "feature/auth")
	if err != nil {
		t.Fatalf("RecapBranch: %v", err)
	}

	if result.Branch != "feature/auth" {
		t.Errorf("Branch = %q, want feature/auth", result.Branch)
	}
	if result.SessionCount != 2 {
		t.Errorf("SessionCount = %d, want 2", result.SessionCount)
	}
	// Both hook-captured actions must appear.
	if len(result.Actions) < 2 {
		t.Errorf("expected at least 2 actions, got %d", len(result.Actions))
	}
}

func TestRecapBranch_NoSessions(t *testing.T) {
	store := &branchMockStore{}
	svc := NewRecapService(store, nil, nil, NewNoiseFilter(FilterVerbose, nil), nil)

	_, err := svc.RecapBranch(context.Background(), "feature/missing")
	if err == nil {
		t.Fatal("expected error for branch with no sessions, got nil")
	}
}

func TestRecapBranch_DurationSpansAllSessions(t *testing.T) {
	now := time.Now()
	ended := now.Add(-30 * time.Minute)
	s1 := domain.Session{
		ID: "s1", Branch: "feature/x",
		StartedAt: now.Add(-3 * time.Hour),
	}
	s2 := domain.Session{
		ID: "s2", Branch: "feature/x",
		StartedAt: now.Add(-1 * time.Hour),
		EndedAt:   &ended,
	}

	store := &branchMockStore{
		sessions: []domain.Session{s1, s2},
		actions:  map[string][]domain.ActionRequest{},
	}

	svc := NewRecapService(store, nil, nil, nil, nil)
	result, err := svc.RecapBranch(context.Background(), "feature/x")
	if err != nil {
		t.Fatalf("RecapBranch: %v", err)
	}

	// Duration should span from s1.StartedAt to s2.EndedAt — roughly ~2.5 hours.
	if result.Duration < 2*time.Hour {
		t.Errorf("duration %s too short — should span all sessions", result.Duration)
	}
}

func TestRecapBranch_RepresentativeSessionIsLatest(t *testing.T) {
	now := time.Now()
	s1 := domain.Session{ID: "s1", Branch: "feature/y", StartedAt: now.Add(-2 * time.Hour)}
	s2 := domain.Session{ID: "s2", Branch: "feature/y", StartedAt: now.Add(-1 * time.Hour)}

	store := &branchMockStore{
		sessions: []domain.Session{s1, s2},
		actions:  map[string][]domain.ActionRequest{},
	}

	svc := NewRecapService(store, nil, nil, nil, nil)
	result, err := svc.RecapBranch(context.Background(), "feature/y")
	if err != nil {
		t.Fatalf("RecapBranch: %v", err)
	}
	// The most recent session is used as the representative.
	if result.Session.ID != "s2" {
		t.Errorf("representative session = %q, want s2 (latest)", result.Session.ID)
	}
}
