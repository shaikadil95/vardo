package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/infra/config"
	"github.com/vardotech/sentinel/internal/infra/server"
)

// --- waitForHealth ---

func TestWaitForHealth_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	// Extract port from test server URL.
	var port int
	if _, err := parsePort(srv.URL, &port); err != nil {
		t.Fatalf("parsing test server port: %v", err)
	}

	ctx := context.Background()
	if err := waitForHealth(ctx, port, 2*time.Second); err != nil {
		t.Fatalf("expected nil, got: %v", err)
	}
}

func TestWaitForHealth_Timeout(t *testing.T) {
	// Nothing is listening on this port.
	ctx := context.Background()
	err := waitForHealth(ctx, 19999, 400*time.Millisecond)
	if err == nil {
		t.Fatal("expected timeout error, got nil")
	}
}

func TestWaitForHealth_ContextCancel(t *testing.T) {
	// Slow server — never responds quickly enough for the poll loop.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(5 * time.Second)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	var port int
	if _, err := parsePort(srv.URL, &port); err != nil {
		t.Fatalf("parsing test server port: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	// Cancel immediately.
	cancel()

	start := time.Now()
	err := waitForHealth(ctx, port, 5*time.Second)
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected error after cancellation, got nil")
	}
	// Should return almost immediately, not wait the full 5 s.
	if elapsed > 1*time.Second {
		t.Errorf("took %s after cancel — context cancellation not propagated", elapsed)
	}
}

func TestWaitForHealth_Non200Response(t *testing.T) {
	// Server is reachable but returns 503 — should not be treated as healthy.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	var port int
	if _, err := parsePort(srv.URL, &port); err != nil {
		t.Fatalf("parsing test server port: %v", err)
	}

	ctx := context.Background()
	err := waitForHealth(ctx, port, 400*time.Millisecond)
	if err == nil {
		t.Fatal("expected timeout error for 503 server, got nil")
	}
}

// --- createSessionViaAPI ---

func TestCreateSessionViaAPI_Success(t *testing.T) {
	want := domain.Session{
		ID:         "sess-test",
		Agent:      "claude",
		Project:    "/tmp/proj",
		Checkpoint: "abc123",
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/sessions" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": want})
	}))
	defer srv.Close()

	var port int
	if _, err := parsePort(srv.URL, &port); err != nil {
		t.Fatalf("parsing test server port: %v", err)
	}

	got, err := createSessionViaAPI(context.Background(), port, "claude", "/tmp/proj", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ID != want.ID {
		t.Errorf("id = %q, want %q", got.ID, want.ID)
	}
	if got.Agent != want.Agent {
		t.Errorf("agent = %q, want %q", got.Agent, want.Agent)
	}
}

func TestCreateSessionViaAPI_APIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]string{"code": "CREATE_ERROR", "message": "store locked"},
		})
	}))
	defer srv.Close()

	var port int
	if _, err := parsePort(srv.URL, &port); err != nil {
		t.Fatalf("parsing test server port: %v", err)
	}

	_, err := createSessionViaAPI(context.Background(), port, "", "", "")
	if err == nil {
		t.Fatal("expected error from API error envelope, got nil")
	}
}

func TestCreateSessionViaAPI_ServerDown(t *testing.T) {
	_, err := createSessionViaAPI(context.Background(), 19998, "", "", "")
	if err == nil {
		t.Fatal("expected connection error, got nil")
	}
}

// --- stop command PID handling ---

func TestStopCmd_DaemonNotRunning_NoPIDFile(t *testing.T) {
	cfg := config.Default()
	cfg.DataDir = t.TempDir()

	// Override PID path to a location with no file.
	pidDir := t.TempDir()
	cfg.General = config.GeneralConfig{} // ensure no leftover state

	// Use a config where PIDPath points to a non-existent file.
	// We test by calling CheckRunning directly on the temp path.
	pidPath := filepath.Join(pidDir, "sentinel.pid")

	// No PID file — CheckRunning must return nil (not running).
	if err := server.CheckRunning(pidPath); err != nil {
		t.Fatalf("expected nil (not running), got: %v", err)
	}
}

func TestStopCmd_StalePIDFile(t *testing.T) {
	pidDir := t.TempDir()
	pidPath := filepath.Join(pidDir, "sentinel.pid")

	// Write a PID that is guaranteed to be dead (PID 1 is init on Linux/macOS,
	// and while it's alive we can't SIGTERM it as a non-root user, so instead
	// use a very high PID unlikely to exist).
	deadPID := 9999999
	if err := os.WriteFile(pidPath, []byte(strconv.Itoa(deadPID)), 0o644); err != nil {
		t.Fatalf("writing stale PID file: %v", err)
	}

	// CheckRunning should detect the stale PID, remove the file, and return nil.
	if err := server.CheckRunning(pidPath); err != nil {
		t.Fatalf("CheckRunning on stale PID: expected nil, got: %v", err)
	}

	// PID file must have been cleaned up.
	if _, err := os.Stat(pidPath); !os.IsNotExist(err) {
		t.Error("stale PID file was not removed by CheckRunning")
	}
}

func TestStopCmd_CorruptedPIDFile(t *testing.T) {
	pidDir := t.TempDir()
	pidPath := filepath.Join(pidDir, "sentinel.pid")

	if err := os.WriteFile(pidPath, []byte("not-a-number"), 0o644); err != nil {
		t.Fatalf("writing corrupt PID file: %v", err)
	}

	// CheckRunning must return an error (not silently claim "not running").
	err := server.CheckRunning(pidPath)
	if err == nil {
		t.Fatal("expected error for corrupt PID file, got nil")
	}
}

// --- start command error-routing ---

func TestStartCmd_CheckRunningError_CorruptPID(t *testing.T) {
	// Build a minimal config pointing to a corrupted PID file.
	pidDir := t.TempDir()
	pidPath := filepath.Join(pidDir, "sentinel.pid")
	if err := os.WriteFile(pidPath, []byte("not-a-number"), 0o644); err != nil {
		t.Fatalf("writing corrupt PID: %v", err)
	}

	cfg := config.Default()
	cfg.DataDir = t.TempDir()

	// Build the command and inject the corrupted PID path via a custom cfg.
	// We intercept at the CheckRunning level — just verify it returns an error,
	// not "already running".
	err := server.CheckRunning(pidPath)
	if err == nil {
		t.Fatal("expected error from corrupt PID, got nil")
	}
	// Ensure it is NOT ErrDaemonRunning (would mean the code misclassifies it).
	if err == domain.ErrDaemonRunning {
		t.Fatal("corrupt PID file must not be treated as ErrDaemonRunning")
	}
}

// parsePort extracts the numeric port from an httptest server URL like http://127.0.0.1:PORT.
func parsePort(rawURL string, out *int) (string, error) {
	// URL is always "http://127.0.0.1:PORT"
	for i := len(rawURL) - 1; i >= 0; i-- {
		if rawURL[i] == ':' {
			p, err := strconv.Atoi(rawURL[i+1:])
			if err != nil {
				return "", err
			}
			*out = p
			return rawURL[i+1:], nil
		}
	}
	return "", nil
}
