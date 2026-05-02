package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/port"
)

// SessionService manages session lifecycle — start, end, active tracking.
type SessionService struct {
	store port.SessionStore
}

// NewSessionService creates a SessionService with the given store.
func NewSessionService(store port.SessionStore) *SessionService {
	return &SessionService{store: store}
}

// StartSession creates a new session, records the current git HEAD as checkpoint,
// and marks it as the active session.
func (s *SessionService) StartSession(ctx context.Context, opts StartOptions) (domain.Session, error) {
	// Detect project root and git HEAD.
	projectRoot := opts.ProjectRoot
	if projectRoot == "" {
		var err error
		projectRoot, err = detectProjectRoot()
		if err != nil {
			projectRoot, _ = os.Getwd()
		}
	}

	headSHA := getGitHEAD(projectRoot)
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
	}

	if err := s.store.CreateSession(ctx, session); err != nil {
		return domain.Session{}, fmt.Errorf("creating session: %w", err)
	}

	return session, nil
}

// EndSession finalizes the active session, computing stats.
func (s *SessionService) EndSession(ctx context.Context, sessionID string) (domain.Session, error) {
	if sessionID == "" {
		return domain.Session{}, domain.ErrNoActiveSession
	}

	if err := s.store.EndSession(ctx, sessionID); err != nil {
		return domain.Session{}, fmt.Errorf("ending session: %w", err)
	}

	session, err := s.store.GetSession(ctx, sessionID)
	if err != nil {
		return domain.Session{}, err
	}

	return session, nil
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
}

// detectProjectRoot finds the git repository root.
func detectProjectRoot() (string, error) {
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// getGitHEAD returns the current HEAD SHA.
func getGitHEAD(dir string) string {
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// detectAgent looks for known agent indicators.
func detectAgent() string {
	// Check environment variables that agents set.
	if os.Getenv("CLAUDE_CODE") != "" || os.Getenv("ANTHROPIC_API_KEY") != "" {
		return "claude"
	}
	if os.Getenv("GITHUB_COPILOT") != "" {
		return "copilot"
	}
	if os.Getenv("CURSOR_SESSION") != "" {
		return "cursor"
	}

	// Check for agent config directories.
	home, _ := os.UserHomeDir()
	if home != "" {
		if _, err := os.Stat(filepath.Join(home, ".claude")); err == nil {
			return "claude"
		}
	}

	return "unknown"
}
