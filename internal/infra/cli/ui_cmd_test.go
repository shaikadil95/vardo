package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vardotech/sentinel/internal/infra/config"
	"github.com/vardotech/sentinel/internal/infra/server"
)

// pidPathForTest controls the sentinel PID path by setting XDG_CONFIG_HOME to
// a temp dir. Returns the expected PID path and cleans up on test completion.
func pidPathForTest(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)
	sentinelDir := filepath.Join(tmp, "sentinel")
	if err := os.MkdirAll(sentinelDir, 0o755); err != nil {
		t.Fatalf("creating sentinel config dir: %v", err)
	}
	return filepath.Join(sentinelDir, "sentinel.pid")
}

// --- newUICmd command structure ---

func TestUICmd_Use(t *testing.T) {
	cfg := config.Default()
	deps := &Dependencies{Config: &cfg}
	cmd := newUICmd(deps)

	if cmd.Use != "ui" {
		t.Errorf("Use = %q, want %q", cmd.Use, "ui")
	}
}

func TestUICmd_ShortDescription(t *testing.T) {
	cfg := config.Default()
	deps := &Dependencies{Config: &cfg}
	cmd := newUICmd(deps)

	if cmd.Short == "" {
		t.Error("Short description is empty")
	}
}

func TestUICmd_NoOpenFlagRegistered(t *testing.T) {
	cfg := config.Default()
	deps := &Dependencies{Config: &cfg}
	cmd := newUICmd(deps)

	flag := cmd.Flags().Lookup("no-open")
	if flag == nil {
		t.Fatal("--no-open flag not registered")
	}
	if flag.DefValue != "false" {
		t.Errorf("--no-open default = %q, want %q", flag.DefValue, "false")
	}
}

// --- daemon already running ---

func TestUICmd_DaemonAlreadyRunning_PrintsDashboardURL(t *testing.T) {
	pidPath := pidPathForTest(t)
	// Write the current test process PID — CheckRunning returns ErrDaemonRunning.
	if err := server.WritePID(pidPath); err != nil {
		t.Fatalf("writing PID: %v", err)
	}

	cfg := config.Default()
	deps := &Dependencies{Config: &cfg}
	cmd := newUICmd(deps)

	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"--no-open"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := out.String()
	want := "http://localhost:7437"
	if !strings.Contains(output, want) {
		t.Errorf("output %q does not contain %q", output, want)
	}
}

func TestUICmd_DaemonAlreadyRunning_CustomPort(t *testing.T) {
	pidPath := pidPathForTest(t)
	if err := server.WritePID(pidPath); err != nil {
		t.Fatalf("writing PID: %v", err)
	}

	cfg := config.Default()
	cfg.Hooks.Port = 9876
	deps := &Dependencies{Config: &cfg}
	cmd := newUICmd(deps)

	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"--no-open"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(out.String(), "localhost:9876") {
		t.Errorf("output does not contain custom port: %q", out.String())
	}
}

func TestUICmd_DaemonAlreadyRunning_NilConfig_FallsBackToDefault(t *testing.T) {
	pidPath := pidPathForTest(t)
	if err := server.WritePID(pidPath); err != nil {
		t.Fatalf("writing PID: %v", err)
	}

	// Nil config — command must fall back to config.Default() internally.
	deps := &Dependencies{Config: nil}
	cmd := newUICmd(deps)

	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"--no-open"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("unexpected error with nil config: %v", err)
	}
	if !strings.Contains(out.String(), "localhost:7437") {
		t.Errorf("output does not contain default port: %q", out.String())
	}
}

// --- PID file error handling ---

func TestUICmd_CorruptPIDFile_ReturnsError(t *testing.T) {
	pidPath := pidPathForTest(t)
	if err := os.WriteFile(pidPath, []byte("not-a-pid"), 0o644); err != nil {
		t.Fatalf("writing corrupt PID: %v", err)
	}

	cfg := config.Default()
	deps := &Dependencies{Config: &cfg}
	cmd := newUICmd(deps)

	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"--no-open"})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error from corrupt PID file, got nil")
	}
}


