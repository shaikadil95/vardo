package port

import (
	"context"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
)

// ReadableSessionStore is the read-only subset of session storage.
// Both bbolt.Store and httpstore.Store implement this interface, so callers
// that only need reads (RecapService, ExportService, CLI reads) should
// accept ReadableSessionStore to work correctly in both direct and daemon modes.
type ReadableSessionStore interface {
	// GetSession retrieves a session by ID. Returns domain.ErrSessionNotFound if not found.
	GetSession(ctx context.Context, id string) (domain.Session, error)

	// ListSessions returns sessions matching the filter, ordered by start time descending.
	ListSessions(ctx context.Context, filter domain.SessionFilter) ([]domain.Session, error)

	// GetActions retrieves all actions for a session, ordered by ULID (time).
	GetActions(ctx context.Context, sessionID string) ([]domain.ActionRequest, error)

	// GetActiveSession returns the currently active session ID, or empty string if none.
	GetActiveSession(ctx context.Context) (string, error)
}

// SessionStore extends ReadableSessionStore with write operations.
// Only bbolt.Store implements this; httpstore is intentionally read-only.
type SessionStore interface {
	ReadableSessionStore

	// CreateSession persists a new session. Returns error if ID already exists.
	CreateSession(ctx context.Context, session domain.Session) error

	// EndSession marks a session as ended and updates its stats.
	// Returns domain.ErrSessionNotFound if not found, domain.ErrSessionClosed if already ended.
	EndSession(ctx context.Context, id string) error

	// ReopenSession clears the ended marker on a session and marks it active again.
	// Used when tool activity arrives for a session that was previously closed
	// (e.g. Copilot CLI resumes a conversation without firing sessionStart again).
	// Returns domain.ErrSessionNotFound if the session does not exist.
	ReopenSession(ctx context.Context, id string) error

	// DeleteSession removes a session and all its associated actions.
	DeleteSession(ctx context.Context, id string) error

	// RecordAction appends an action to a session's action log.
	// The action's ID (ULID) determines ordering within the session.
	RecordAction(ctx context.Context, sessionID string, action domain.ActionRequest) error

	// PruneBefore deletes all sessions (and their actions) that ended before the given time.
	// Returns the number of sessions deleted.
	PruneBefore(ctx context.Context, before time.Time) (int, error)

	// SetActiveSession stores the currently active session ID.
	SetActiveSession(ctx context.Context, sessionID string) error

	// ClearActiveSession removes the active session marker.
	ClearActiveSession(ctx context.Context) error
}
