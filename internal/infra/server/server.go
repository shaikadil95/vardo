package server

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/port"
)

// Server is the SentinelOS HTTP daemon that receives hook events from
// AI agents and serves the REST API.
type Server struct {
	httpServer     *http.Server
	mu             sync.RWMutex
	listener       net.Listener
	handler        port.HookHandler
	store          port.SessionStore
	capsuleStore   port.CapsuleStore // optional; nil disables capsule endpoints
	sessionCreator func(ctx context.Context, opts SessionCreateOptions) (domain.Session, error)
	startTime      time.Time
	version        string
	mode           string
	EventBroker    *EventBroker
}

// Config holds the settings needed to create a Server.
type Config struct {
	Port    int
	Mode    string // "observe" or "enforce"
	Version string
}

// New creates a Server but does not start listening.
func New(cfg Config, handler port.HookHandler, store port.SessionStore) *Server {
	s := &Server{
		handler:     handler,
		store:       store,
		version:     cfg.Version,
		mode:        cfg.Mode,
		EventBroker: NewEventBroker(),
	}

	mux := http.NewServeMux()

	// Health
	mux.HandleFunc("GET /health", s.handleHealth)

	// Hook endpoints
	mux.HandleFunc("POST /hooks/pre-tool-use", s.handlePreToolUse)
	mux.HandleFunc("POST /hooks/post-tool-use", s.handlePostToolUse)
	mux.HandleFunc("POST /hooks/session-start", s.handleSessionStart)
	mux.HandleFunc("POST /hooks/session-end", s.handleSessionEnd)

	// REST API (specific routes before parameterized ones)
	mux.HandleFunc("POST /api/v1/sessions", s.handleCreateSession)
	mux.HandleFunc("GET /api/v1/sessions/active", s.handleGetActiveSession)
	mux.HandleFunc("GET /api/v1/sessions/{id}", s.handleGetSession)
	mux.HandleFunc("GET /api/v1/sessions/{id}/actions", s.handleGetActions)
	mux.HandleFunc("GET /api/v1/sessions", s.handleListSessions)
	mux.HandleFunc("POST /api/v1/sessions/{id}/end", s.handleEndSession)

	// Capsule API
	mux.HandleFunc("GET /api/v1/capsules", s.handleListCapsules)
	mux.HandleFunc("GET /api/v1/capsules/{id}", s.handleGetCapsule)
	mux.HandleFunc("DELETE /api/v1/capsules/{id}", s.handleDeleteCapsule)

	// SSE event stream
	mux.HandleFunc("GET /api/v1/events", s.EventBroker.handleSSE)

	// Web UI — catch-all after all specific routes
	s.mountUI(mux)

	wrapped := chain(mux,
		requestID,
		recovery,
		logging,
		cors,
	)

	s.httpServer = &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           wrapped,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	return s
}

// Start begins listening and blocks until the server stops.
// It uses net.Listen so the actual port is known immediately (useful
// for tests that pass port 0).
func (s *Server) Start(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.httpServer.Addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", s.httpServer.Addr, err)
	}
	s.mu.Lock()
	s.listener = ln
	s.startTime = time.Now()
	s.mu.Unlock()

	// Trigger graceful shutdown when the context is cancelled.
	go func() {
		<-ctx.Done()
		_ = s.Stop(context.Background())
	}()

	if err := s.httpServer.Serve(ln); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

// Stop gracefully shuts down the server with a 5-second timeout.
func (s *Server) Stop(ctx context.Context) error {
	shutdownCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return s.httpServer.Shutdown(shutdownCtx)
}

// ListenAddr returns the actual address the server is listening on.
// Returns an empty string if the server has not started.
func (s *Server) ListenAddr() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.listener == nil {
		return ""
	}
	return s.listener.Addr().String()
}

// SessionCreateOptions carries the fields from POST /api/v1/sessions.
type SessionCreateOptions struct {
	Agent   string
	Project string
	Branch  string
}

// WithSessionCreator attaches a callback the server uses for POST /api/v1/sessions.
// This is optional; the endpoint returns 501 when no creator is configured.
func (s *Server) WithSessionCreator(f func(ctx context.Context, opts SessionCreateOptions) (domain.Session, error)) *Server {
	s.sessionCreator = f
	return s
}

// WithCapsuleStore attaches a CapsuleStore so the server can serve capsule API endpoints.
// This is optional; capsule endpoints return 501 when no store is configured.
func (s *Server) WithCapsuleStore(cs port.CapsuleStore) *Server {
	s.capsuleStore = cs
	return s
}

// handleHealth returns server status information.
func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	s.mu.RLock()
	uptime := time.Since(s.startTime).Round(time.Second).String()
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"version": s.version,
		"mode":    s.mode,
		"uptime":  uptime,
	})
}
