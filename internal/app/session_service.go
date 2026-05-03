package app

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/port"
)

// SessionService manages session lifecycle — start, end, active tracking.
type SessionService struct {
	store port.SessionStore
	vcs   port.VCSReader
}

// NewSessionService creates a SessionService with the given store and VCS reader.
// vcs may be nil; git detection is skipped when it is.
func NewSessionService(store port.SessionStore, vcs port.VCSReader) *SessionService {
	return &SessionService{store: store, vcs: vcs}
}

// StartSession creates a new session, records the current git HEAD as checkpoint,
// and marks it as the active session.
func (s *SessionService) StartSession(ctx context.Context, opts StartOptions) (domain.Session, error) {
	projectRoot := opts.ProjectRoot
	if projectRoot == "" && s.vcs != nil {
		root, err := s.vcs.ProjectRoot("")
		if err != nil {
			projectRoot, _ = os.Getwd()
		} else {
			projectRoot = root
		}
	}
	if projectRoot == "" {
		projectRoot, _ = os.Getwd()
	}

	var headSHA, branch string
	if s.vcs != nil {
		headSHA = s.vcs.HEAD(projectRoot)
		branch = opts.Branch
		if branch == "" {
			branch = s.vcs.Branch(projectRoot)
		}
	} else {
		branch = opts.Branch
	}

	agent := opts.Agent
	if agent == "" {
		agent = detectAgent()
	}

	session := domain.Session{
		ID:         domain.NewID(),
		Project:    projectRoot,
		StartedAt:  time.Now(),
		Agent:      agent,
		Checkpoint: headSHA,
		Branch:     branch,
	}

	if err := s.store.CreateSession(ctx, session); err != nil {
		return domain.Session{}, fmt.Errorf("creating session: %w", err)
	}

	if err := s.store.SetActiveSession(ctx, session.ID); err != nil {
		return domain.Session{}, fmt.Errorf("setting active session: %w", err)
	}

	return session, nil
}

// EndSession finalizes the active session, computing stats.
// If sessionID is empty, looks up the currently active session.
func (s *SessionService) EndSession(ctx context.Context, sessionID string) (domain.Session, error) {
	if sessionID == "" {
		activeID, err := s.store.GetActiveSession(ctx)
		if err != nil {
			return domain.Session{}, fmt.Errorf("looking up active session: %w", err)
		}
		if activeID == "" {
			return domain.Session{}, domain.ErrNoActiveSession
		}
		sessionID = activeID
	}

	if err := s.store.EndSession(ctx, sessionID); err != nil {
		return domain.Session{}, fmt.Errorf("ending session: %w", err)
	}

	_ = s.store.ClearActiveSession(ctx)

	session, err := s.store.GetSession(ctx, sessionID)
	if err != nil {
		return domain.Session{}, err
	}

	return session, nil
}

// GetActiveSessionID returns the current active session ID, or empty string.
func (s *SessionService) GetActiveSessionID(ctx context.Context) (string, error) {
	return s.store.GetActiveSession(ctx)
}

// GetSession retrieves a session by ID.
func (s *SessionService) GetSession(ctx context.Context, id string) (domain.Session, error) {
	return s.store.GetSession(ctx, id)
}

// ListSessions returns sessions matching the filter.
func (s *SessionService) ListSessions(ctx context.Context, filter domain.SessionFilter) ([]domain.Session, error) {
	return s.store.ListSessions(ctx, filter)
}

// RecordAction adds an action to the given session.
func (s *SessionService) RecordAction(ctx context.Context, sessionID string, action domain.ActionRequest) error {
	if action.ID == "" {
		action.ID = domain.NewID()
	}
	if action.SessionID == "" {
		action.SessionID = sessionID
	}
	if action.Timestamp.IsZero() {
		action.Timestamp = time.Now()
	}
	return s.store.RecordAction(ctx, sessionID, action)
}

// StartOptions configures session creation.
type StartOptions struct {
	ProjectRoot string // Override auto-detection
	Agent       string // Override agent detection
	Branch      string // Override branch detection
}

// detectAgent looks for known agent indicators.
func detectAgent() string {
	if os.Getenv("CLAUDE_CODE") != "" {
		return "claude"
	}
	if os.Getenv("GITHUB_COPILOT") != "" {
		return "copilot"
	}
	if os.Getenv("CURSOR_SESSION") != "" {
		return "cursor"
	}
	return "unknown"
}
