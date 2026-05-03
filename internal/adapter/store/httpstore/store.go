// Package httpstore implements port.SessionStore by delegating to the
// SentinelOS REST API. Used as a fallback when the bbolt store is locked
// by the daemon process.
package httpstore

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
)

// Store implements port.SessionStore via the daemon's REST API.
type Store struct {
	baseURL string
	client  *http.Client
}

// New creates an HTTP-backed store pointing at the given daemon URL.
func New(baseURL string) *Store {
	return &Store{
		baseURL: baseURL,
		client:  &http.Client{Timeout: 5 * time.Second},
	}
}

// apiResponse wraps the JSON envelope returned by the REST API.
type apiResponse struct {
	Data  json.RawMessage `json:"data"`
	Error *apiError       `json:"error"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (s *Store) get(ctx context.Context, path string) (json.RawMessage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.baseURL+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("daemon unreachable: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	var envelope apiResponse
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		return nil, fmt.Errorf("decoding response: %w", err)
	}
	if envelope.Error != nil {
		if envelope.Error.Code == "NOT_FOUND" {
			return nil, domain.ErrSessionNotFound
		}
		return nil, fmt.Errorf("api error: %s", envelope.Error.Message)
	}
	return envelope.Data, nil
}

func (s *Store) post(ctx context.Context, path string) (json.RawMessage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("daemon unreachable: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	var envelope apiResponse
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		return nil, fmt.Errorf("decoding response: %w", err)
	}
	if envelope.Error != nil {
		switch envelope.Error.Code {
		case "NOT_FOUND":
			return nil, domain.ErrSessionNotFound
		case "ALREADY_ENDED":
			return nil, domain.ErrSessionClosed
		}
		return nil, fmt.Errorf("api error: %s", envelope.Error.Message)
	}
	return envelope.Data, nil
}

func (s *Store) ListSessions(ctx context.Context, filter domain.SessionFilter) ([]domain.Session, error) {
	path := "/api/v1/sessions?"
	if filter.Agent != "" {
		path += "agent=" + filter.Agent + "&"
	}
	if filter.Project != "" {
		path += "project=" + filter.Project + "&"
	}
	if filter.Branch != "" {
		path += "branch=" + filter.Branch + "&"
	}
	if filter.Limit > 0 {
		path += fmt.Sprintf("limit=%d&", filter.Limit)
	}

	data, err := s.get(ctx, path)
	if err != nil {
		return nil, err
	}

	var sessions []domain.Session
	if err := json.Unmarshal(data, &sessions); err != nil {
		return nil, fmt.Errorf("parsing sessions: %w", err)
	}
	return sessions, nil
}

func (s *Store) GetSession(ctx context.Context, id string) (domain.Session, error) {
	data, err := s.get(ctx, "/api/v1/sessions/"+id)
	if err != nil {
		return domain.Session{}, err
	}

	var session domain.Session
	if err := json.Unmarshal(data, &session); err != nil {
		return domain.Session{}, fmt.Errorf("parsing session: %w", err)
	}
	return session, nil
}

func (s *Store) GetActions(ctx context.Context, sessionID string) ([]domain.ActionRequest, error) {
	data, err := s.get(ctx, "/api/v1/sessions/"+sessionID+"/actions")
	if err != nil {
		return nil, err
	}

	var actions []domain.ActionRequest
	if err := json.Unmarshal(data, &actions); err != nil {
		return nil, fmt.Errorf("parsing actions: %w", err)
	}
	return actions, nil
}

func (s *Store) GetActiveSession(ctx context.Context) (string, error) {
	data, err := s.get(ctx, "/api/v1/sessions/active")
	if err != nil {
		if err == domain.ErrSessionNotFound {
			return "", nil
		}
		return "", err
	}

	var session domain.Session
	if err := json.Unmarshal(data, &session); err != nil {
		return "", fmt.Errorf("parsing active session: %w", err)
	}
	return session.ID, nil
}

func (s *Store) EndSession(ctx context.Context, id string) error {
	_, err := s.post(ctx, "/api/v1/sessions/"+id+"/end")
	return err
}

func (s *Store) ReopenSession(_ context.Context, _ string) error {
	return fmt.Errorf("cannot reopen sessions via REST API (daemon manages writes)")
}

func (s *Store) CreateSession(_ context.Context, _ domain.Session) error {
	return fmt.Errorf("cannot create sessions via REST API (daemon manages writes)")
}

func (s *Store) RecordAction(_ context.Context, _ string, _ domain.ActionRequest) error {
	return fmt.Errorf("cannot record actions via REST API (daemon manages writes)")
}

func (s *Store) DeleteSession(_ context.Context, _ string) error {
	return fmt.Errorf("cannot delete sessions via REST API (daemon manages writes)")
}

func (s *Store) PruneBefore(_ context.Context, _ time.Time) (int, error) {
	return 0, fmt.Errorf("cannot prune via REST API (daemon manages writes)")
}

func (s *Store) SetActiveSession(_ context.Context, _ string) error {
	return fmt.Errorf("cannot set active session via REST API (daemon manages writes)")
}

func (s *Store) ClearActiveSession(_ context.Context) error {
	return fmt.Errorf("cannot clear active session via REST API (daemon manages writes)")
}

// GetCapsule delegates to GET /api/v1/capsules/{id}.
func (s *Store) GetCapsule(ctx context.Context, id string) (domain.Capsule, error) {
	data, err := s.get(ctx, "/api/v1/capsules/"+id)
	if err != nil {
		if err == domain.ErrSessionNotFound {
			return domain.Capsule{}, domain.ErrCapsuleNotFound
		}
		return domain.Capsule{}, err
	}
	var c domain.Capsule
	if err := json.Unmarshal(data, &c); err != nil {
		return domain.Capsule{}, fmt.Errorf("parsing capsule: %w", err)
	}
	return c, nil
}

// FindCapsules delegates to GET /api/v1/capsules with query params.
func (s *Store) FindCapsules(ctx context.Context, filter domain.CapsuleFilter) ([]domain.Capsule, error) {
	path := "/api/v1/capsules?"
	if filter.Branch != "" {
		path += "branch=" + filter.Branch + "&"
	}
	if filter.Project != "" {
		path += "project=" + filter.Project + "&"
	}
	if filter.Agent != "" {
		path += "agent=" + filter.Agent + "&"
	}
	if filter.Limit > 0 {
		path += fmt.Sprintf("limit=%d&", filter.Limit)
	}
	data, err := s.get(ctx, path)
	if err != nil {
		return nil, err
	}
	var capsules []domain.Capsule
	if err := json.Unmarshal(data, &capsules); err != nil {
		return nil, fmt.Errorf("parsing capsules: %w", err)
	}
	return capsules, nil
}

func (s *Store) SaveCapsule(_ context.Context, _ domain.Capsule) error {
	return fmt.Errorf("cannot save capsules via REST API (daemon manages writes)")
}

func (s *Store) DeleteCapsule(_ context.Context, _ string) error {
	return fmt.Errorf("cannot delete capsules via REST API (daemon manages writes)")
}

func (s *Store) PruneCapsulesBefore(_ context.Context, _ time.Time) (int, error) {
	return 0, fmt.Errorf("cannot prune capsules via REST API (daemon manages writes)")
}

// Close is a no-op for the HTTP store.
func (s *Store) Close() error {
	return nil
}
