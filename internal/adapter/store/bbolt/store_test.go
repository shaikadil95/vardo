package bbolt_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/vardotech/sentinel/internal/adapter/store/bbolt"
	"github.com/vardotech/sentinel/internal/domain"
)

func newTestStore(t *testing.T) *bbolt.Store {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")
	store, err := bbolt.New(path)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func mustCreateSession(t *testing.T, store *bbolt.Store, ctx context.Context, session domain.Session) {
	t.Helper()
	if err := store.CreateSession(ctx, session); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
}

func mustRecordAction(t *testing.T, store *bbolt.Store, ctx context.Context, sessionID string, action domain.ActionRequest) {
	t.Helper()
	if err := store.RecordAction(ctx, sessionID, action); err != nil {
		t.Fatalf("RecordAction: %v", err)
	}
}

func TestCreateAndGetSession(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	session := domain.Session{
		ID:         domain.NewID(),
		StartedAt:  time.Now().UTC().Truncate(time.Millisecond),
		Agent:      "claude-code",
		Checkpoint: "abc123",
		Project:    "/tmp/test-project",
	}

	if err := store.CreateSession(ctx, session); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	got, err := store.GetSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetSession: %v", err)
	}

	if got.ID != session.ID {
		t.Errorf("ID: got %s, want %s", got.ID, session.ID)
	}
	if got.Agent != session.Agent {
		t.Errorf("Agent: got %s, want %s", got.Agent, session.Agent)
	}
	if got.Checkpoint != session.Checkpoint {
		t.Errorf("Checkpoint: got %s, want %s", got.Checkpoint, session.Checkpoint)
	}
	if !got.StartedAt.Equal(session.StartedAt) {
		t.Errorf("StartedAt: got %v, want %v", got.StartedAt, session.StartedAt)
	}
}

func TestGetSession_NotFound(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	_, err := store.GetSession(ctx, "nonexistent")
	if err != domain.ErrSessionNotFound {
		t.Errorf("expected ErrSessionNotFound, got %v", err)
	}
}

func TestEndSession(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	session := domain.Session{
		ID:        domain.NewID(),
		StartedAt: time.Now().UTC(),
		Agent:     "claude-code",
	}
	mustCreateSession(t, store, ctx, session)

	// Record some actions first
	action := domain.ActionRequest{
		ID:         domain.NewID(),
		SessionID:  session.ID,
		Timestamp:  time.Now().UTC(),
		ActionType: domain.ActionWriteFile,
		Category:   domain.CategoryMutation,
		Target:     "/src/app.ts",
		Source:     domain.SourceHook,
		Decision:   domain.DecisionAllow,
	}
	mustRecordAction(t, store, ctx, session.ID, action)

	if err := store.EndSession(ctx, session.ID); err != nil {
		t.Fatalf("EndSession: %v", err)
	}

	got, _ := store.GetSession(ctx, session.ID)
	if got.EndedAt == nil {
		t.Fatal("EndedAt should be set after EndSession")
	}
	if got.Stats.TotalActions != 1 {
		t.Errorf("Stats.TotalActions: got %d, want 1", got.Stats.TotalActions)
	}
	if got.Stats.Mutations != 1 {
		t.Errorf("Stats.Mutations: got %d, want 1", got.Stats.Mutations)
	}
}

func TestEndSession_AlreadyClosed(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	session := domain.Session{ID: domain.NewID(), StartedAt: time.Now().UTC()}
	mustCreateSession(t, store, ctx, session)
	if err := store.EndSession(ctx, session.ID); err != nil {
		t.Fatalf("EndSession: %v", err)
	}

	err := store.EndSession(ctx, session.ID)
	if err != domain.ErrSessionClosed {
		t.Errorf("expected ErrSessionClosed, got %v", err)
	}
}

func TestRecordAndGetActions(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	sessionID := domain.NewID()
	session := domain.Session{ID: sessionID, StartedAt: time.Now().UTC()}
	mustCreateSession(t, store, ctx, session)

	// Record actions with sequential ULIDs
	actions := []domain.ActionRequest{
		{ID: domain.NewID(), SessionID: sessionID, ActionType: domain.ActionInstallPkg, Target: "zod@3.22.4"},
		{ID: domain.NewID(), SessionID: sessionID, ActionType: domain.ActionWriteFile, Target: "/src/app.ts"},
		{ID: domain.NewID(), SessionID: sessionID, ActionType: domain.ActionRunCommand, Target: "npm test"},
	}

	for _, a := range actions {
		if err := store.RecordAction(ctx, sessionID, a); err != nil {
			t.Fatalf("RecordAction: %v", err)
		}
	}

	got, err := store.GetActions(ctx, sessionID)
	if err != nil {
		t.Fatalf("GetActions: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 actions, got %d", len(got))
	}

	// Verify ULID ordering (should be time-sorted)
	for i := 1; i < len(got); i++ {
		if got[i].ID < got[i-1].ID {
			t.Errorf("actions not in ULID order: %s < %s", got[i].ID, got[i-1].ID)
		}
	}
}

func TestListSessions_WithFilter(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	sessions := []domain.Session{
		{ID: domain.NewID(), StartedAt: time.Now().UTC(), Agent: "claude-code", Project: "/project-a"},
		{ID: domain.NewID(), StartedAt: time.Now().UTC(), Agent: "cursor", Project: "/project-b"},
		{ID: domain.NewID(), StartedAt: time.Now().UTC(), Agent: "claude-code", Project: "/project-a"},
	}
	for _, s := range sessions {
		mustCreateSession(t, store, ctx, s)
	}

	// Filter by agent
	got, err := store.ListSessions(ctx, domain.SessionFilter{Agent: "claude-code"})
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(got) != 2 {
		t.Errorf("expected 2 claude-code sessions, got %d", len(got))
	}

	// Filter with limit
	got, err = store.ListSessions(ctx, domain.SessionFilter{Limit: 1})
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(got) != 1 {
		t.Errorf("expected 1 session with limit, got %d", len(got))
	}
}

func TestDeleteSession(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	session := domain.Session{ID: domain.NewID(), StartedAt: time.Now().UTC()}
	mustCreateSession(t, store, ctx, session)
	mustRecordAction(t, store, ctx, session.ID, domain.ActionRequest{
		ID: domain.NewID(), SessionID: session.ID, ActionType: domain.ActionWriteFile,
	})

	if err := store.DeleteSession(ctx, session.ID); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}

	_, err := store.GetSession(ctx, session.ID)
	if err != domain.ErrSessionNotFound {
		t.Errorf("expected ErrSessionNotFound after delete, got %v", err)
	}

	actions, _ := store.GetActions(ctx, session.ID)
	if len(actions) != 0 {
		t.Errorf("expected 0 actions after delete, got %d", len(actions))
	}
}

func TestPruneBefore(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	old := time.Now().Add(-100 * 24 * time.Hour).UTC()
	recent := time.Now().UTC()

	// Create old ended session
	oldSession := domain.Session{ID: domain.NewID(), StartedAt: old, EndedAt: &old}
	mustCreateSession(t, store, ctx, oldSession)

	// Create recent active session
	recentSession := domain.Session{ID: domain.NewID(), StartedAt: recent}
	mustCreateSession(t, store, ctx, recentSession)

	// Prune sessions ended before 90 days ago
	cutoff := time.Now().Add(-90 * 24 * time.Hour)
	pruned, err := store.PruneBefore(ctx, cutoff)
	if err != nil {
		t.Fatalf("PruneBefore: %v", err)
	}
	if pruned != 1 {
		t.Errorf("expected 1 pruned, got %d", pruned)
	}

	// Old session should be gone
	_, err = store.GetSession(ctx, oldSession.ID)
	if err != domain.ErrSessionNotFound {
		t.Errorf("old session should be pruned")
	}

	// Recent session should remain
	_, err = store.GetSession(ctx, recentSession.ID)
	if err != nil {
		t.Errorf("recent session should remain: %v", err)
	}
}

func TestActiveSession(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	// Initially no active session
	id, err := store.GetActiveSession(ctx)
	if err != nil {
		t.Fatalf("GetActiveSession: %v", err)
	}
	if id != "" {
		t.Errorf("expected empty active session, got %s", id)
	}

	// Set active session
	if err := store.SetActiveSession(ctx, "ses_abc123"); err != nil {
		t.Fatalf("SetActiveSession: %v", err)
	}
	id, _ = store.GetActiveSession(ctx)
	if id != "ses_abc123" {
		t.Errorf("expected ses_abc123, got %s", id)
	}

	// Clear active session
	if err := store.ClearActiveSession(ctx); err != nil {
		t.Fatalf("ClearActiveSession: %v", err)
	}
	id, _ = store.GetActiveSession(ctx)
	if id != "" {
		t.Errorf("expected empty after clear, got %s", id)
	}
}

func TestStoreLocked(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "locked.db")

	// Open first instance
	store1, err := bbolt.New(path)
	if err != nil {
		t.Fatalf("first open: %v", err)
	}
	defer func() { _ = store1.Close() }()

	// Second open should fail with ErrStoreLocked
	_, err = bbolt.New(path)
	if err == nil {
		t.Fatal("expected error on second open, got nil")
	}
	// Our bbolt.New wraps the timeout into domain.ErrStoreLocked.
	if !errors.Is(err, domain.ErrStoreLocked) {
		t.Errorf("expected ErrStoreLocked, got: %v", err)
	}
}

func TestListSessions_FilterByBranch(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	sessions := []domain.Session{
		{ID: domain.NewID(), StartedAt: time.Now().UTC(), Agent: "claude", Branch: "feature/auth"},
		{ID: domain.NewID(), StartedAt: time.Now().UTC(), Agent: "claude", Branch: "feature/auth"},
		{ID: domain.NewID(), StartedAt: time.Now().UTC(), Agent: "claude", Branch: "main"},
	}
	for _, s := range sessions {
		mustCreateSession(t, store, ctx, s)
	}

	got, err := store.ListSessions(ctx, domain.SessionFilter{Branch: "feature/auth"})
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(got) != 2 {
		t.Errorf("expected 2 sessions on feature/auth, got %d", len(got))
	}
	for _, s := range got {
		if s.Branch != "feature/auth" {
			t.Errorf("unexpected branch %q in results", s.Branch)
		}
	}
}

func TestSession_BranchRoundTrips(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	id := domain.NewID()
	original := domain.Session{
		ID:        id,
		StartedAt: time.Now().UTC(),
		Agent:     "claude",
		Branch:    "feature/my-feature",
		Project:   "/my/project",
	}
	mustCreateSession(t, store, ctx, original)

	got, err := store.GetSession(ctx, id)
	if err != nil {
		t.Fatalf("GetSession: %v", err)
	}
	if got.Branch != "feature/my-feature" {
		t.Errorf("Branch = %q, want %q", got.Branch, "feature/my-feature")
	}
}

// BenchmarkRecordAction measures bbolt write latency.
// Note: bbolt fsync per transaction yields ~3-5ms on macOS (expected).
// The PRD's <1ms budget is met architecturally: hook responses are sent
// BEFORE the write completes (async persistence). The daemon's hook handler
// returns {"decision":"allow"} immediately and queues the write.
func BenchmarkRecordAction(b *testing.B) {
	dir := b.TempDir()
	path := filepath.Join(dir, "bench.db")
	store, err := bbolt.New(path)
	if err != nil {
		b.Fatalf("create store: %v", err)
	}
	defer func() { _ = store.Close() }()

	ctx := context.Background()
	sessionID := domain.NewID()
	if err := store.CreateSession(ctx, domain.Session{ID: sessionID, StartedAt: time.Now().UTC()}); err != nil {
		b.Fatalf("CreateSession: %v", err)
	}

	action := domain.ActionRequest{
		SessionID:  sessionID,
		Timestamp:  time.Now().UTC(),
		ActionType: domain.ActionWriteFile,
		Category:   domain.CategoryMutation,
		RiskClass:  domain.RiskMedium,
		Target:     "/src/components/Form.tsx",
		Agent:      "claude-code",
		Source:     domain.SourceHook,
		Decision:   domain.DecisionAllow,
		Parameters: map[string]any{"content_length": 1024},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		action.ID = domain.NewID()
		if err := store.RecordAction(ctx, sessionID, action); err != nil {
			b.Fatalf("RecordAction: %v", err)
		}
	}
}
