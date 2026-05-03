package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/vardotech/sentinel/internal/domain"
)

// handleListCapsules returns capsules matching optional query filters.
func (s *Server) handleListCapsules(w http.ResponseWriter, r *http.Request) {
	if s.capsuleStore == nil {
		writeError(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "capsule store not configured")
		return
	}
	filter := domain.CapsuleFilter{
		Branch:  r.URL.Query().Get("branch"),
		Project: r.URL.Query().Get("project"),
		Agent:   r.URL.Query().Get("agent"),
	}
	if l := r.URL.Query().Get("limit"); l != "" {
		limit, _ := strconv.Atoi(l)
		filter.Limit = limit
	}
	if filter.Limit == 0 {
		filter.Limit = 20
	}
	capsules, err := s.capsuleStore.FindCapsules(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "STORE_ERROR", err.Error())
		return
	}
	writeSuccess(w, capsules)
}

// handleDeleteCapsule permanently removes a capsule by ID.
func (s *Server) handleDeleteCapsule(w http.ResponseWriter, r *http.Request) {
	if s.capsuleStore == nil {
		writeError(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "capsule store not configured")
		return
	}
	id := r.PathValue("id")
	if err := s.capsuleStore.DeleteCapsule(r.Context(), id); err != nil {
		if errors.Is(err, domain.ErrCapsuleNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "capsule not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "STORE_ERROR", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleGetCapsule returns a single capsule by ID.
func (s *Server) handleGetCapsule(w http.ResponseWriter, r *http.Request) {
	if s.capsuleStore == nil {
		writeError(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "capsule store not configured")
		return
	}
	id := r.PathValue("id")
	c, err := s.capsuleStore.GetCapsule(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrCapsuleNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "capsule not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "STORE_ERROR", err.Error())
		return
	}
	writeSuccess(w, c)
}

// handleCreateSession creates a new session via the daemon.
// Requires the server to be configured with WithSessionCreator.
func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	if s.sessionCreator == nil {
		writeError(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "session creation not configured")
		return
	}

	var req struct {
		Agent   string `json:"agent"`
		Project string `json:"project"`
		Branch  string `json:"branch"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid request body")
		return
	}

	session, err := s.sessionCreator(r.Context(), SessionCreateOptions{
		Agent:   req.Agent,
		Project: req.Project,
		Branch:  req.Branch,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "CREATE_ERROR", err.Error())
		return
	}
	writeSuccess(w, session)
}

// handleListSessions returns sessions matching optional query filters.
func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	filter := domain.SessionFilter{
		Agent:   r.URL.Query().Get("agent"),
		Project: r.URL.Query().Get("project"),
		Branch:  r.URL.Query().Get("branch"),
	}
	if l := r.URL.Query().Get("limit"); l != "" {
		limit, _ := strconv.Atoi(l)
		filter.Limit = limit
	}
	if filter.Limit == 0 {
		filter.Limit = 20
	}

	sessions, err := s.store.ListSessions(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "STORE_ERROR", err.Error())
		return
	}
	writeSuccess(w, sessions)
}

// handleGetActiveSession returns the currently active session.
func (s *Server) handleGetActiveSession(w http.ResponseWriter, r *http.Request) {
	activeID, err := s.store.GetActiveSession(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "STORE_ERROR", err.Error())
		return
	}
	if activeID == "" {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "no active session")
		return
	}

	session, err := s.store.GetSession(r.Context(), activeID)
	if err != nil {
		if errors.Is(err, domain.ErrSessionNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "active session not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "STORE_ERROR", err.Error())
		return
	}
	writeSuccess(w, session)
}

// handleGetSession returns a single session by ID.
func (s *Server) handleGetSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	session, err := s.store.GetSession(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrSessionNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "session not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "STORE_ERROR", err.Error())
		return
	}
	writeSuccess(w, session)
}

// handleGetActions returns all actions for a session.
func (s *Server) handleGetActions(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	actions, err := s.store.GetActions(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrSessionNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "session not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "STORE_ERROR", err.Error())
		return
	}
	writeSuccess(w, actions)
}

// handleEndSession marks a session as ended and returns the updated session.
func (s *Server) handleEndSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	if err := s.store.EndSession(r.Context(), id); err != nil {
		if errors.Is(err, domain.ErrSessionNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "session not found")
			return
		}
		if errors.Is(err, domain.ErrSessionClosed) {
			writeError(w, http.StatusConflict, "ALREADY_ENDED", "session is already closed")
			return
		}
		writeError(w, http.StatusInternalServerError, "STORE_ERROR", err.Error())
		return
	}

	session, err := s.store.GetSession(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "STORE_ERROR", err.Error())
		return
	}
	writeSuccess(w, session)
}
