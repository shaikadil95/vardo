package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/infra/config"
	"github.com/vardotech/sentinel/internal/infra/server"
)

func newStartCmd(cfg *config.Config, closeStore func() error) *cobra.Command {
	var agent string
	var projectRoot string
	var branch string

	cmd := &cobra.Command{
		Use:   "start",
		Short: "Start a new session (launching the daemon if needed)",
		Long: `Start a new SentinelOS recording session.

If the daemon is not already running, sentinel start launches it in the background
automatically before creating the session. The command exits immediately after
printing session info, so you can keep using the same terminal window.

To end the session later, run: sentinel end
To stop the daemon, run:       sentinel stop`,
		RunE: func(cmd *cobra.Command, args []string) error {
			port := cfg.Hooks.Port
			pidPath := cfg.PIDPath()

			// CheckRunning: nil = not running, ErrDaemonRunning = alive, other = I/O error.
			switch checkErr := server.CheckRunning(pidPath); {
			case errors.Is(checkErr, domain.ErrDaemonRunning):
				// Daemon is already up — skip launch.
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Daemon already running on port %d\n", port)
			case checkErr != nil:
				return fmt.Errorf("checking daemon status: %w", checkErr)
			default:
				// Release our bbolt lock so the daemon process can acquire it.
				if closeStore != nil {
					if err := closeStore(); err != nil {
						_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: closing local store: %v\n", err)
					}
				}

				logPath := filepath.Join(filepath.Dir(cfg.DatabasePath()), "daemon.log")
				if err := launchDaemonBackground(logPath); err != nil {
					return fmt.Errorf("starting daemon: %w", err)
				}
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Daemon starting (logs: %s)\n", logPath)

				if err := waitForHealth(cmd.Context(), port, 5*time.Second); err != nil {
					return fmt.Errorf("daemon did not become ready: %w\nCheck logs: %s", err, logPath)
				}
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Daemon ready on port %d\n\n", port)
			}

			// Create a new session via the daemon's REST API.
			session, err := createSessionViaAPI(cmd.Context(), port, agent, projectRoot, branch)
			if err != nil {
				return fmt.Errorf("creating session: %w", err)
			}

			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Session started: %s\n", session.ID)
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  Project:    %s\n", session.Project)
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  Branch:     %s\n", session.Branch)
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  Agent:      %s\n", session.Agent)
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  Checkpoint: %s\n", truncSHA(session.Checkpoint))
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  Daemon:     http://localhost:%d\n", port)
			return nil
		},
	}

	cmd.Flags().StringVar(&agent, "agent", "", "Agent identifier (auto-detected if empty)")
	cmd.Flags().StringVar(&projectRoot, "project", "", "Project root (auto-detected if empty)")
	cmd.Flags().StringVar(&branch, "branch", "", "Git branch (auto-detected if empty)")

	return cmd
}

// launchDaemonBackground starts 'sentinel serve' as a detached background process,
// writing stdout/stderr to logPath.
func launchDaemonBackground(logPath string) error {
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("finding executable: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return fmt.Errorf("creating log directory: %w", err)
	}
	logFile, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("opening log file: %w", err)
	}

	cmd := exec.Command(executable, "serve")
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Stdin = nil
	// Create a new session so the daemon outlives the parent process.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return fmt.Errorf("starting process: %w", err)
	}
	// Release our file handle — the daemon owns the log from here.
	_ = logFile.Close()
	return nil
}

// waitForHealth polls GET /health until the daemon responds 200, the timeout
// elapses, or the context is cancelled (e.g. Ctrl+C).
func waitForHealth(ctx context.Context, port int, maxWait time.Duration) error {
	url := fmt.Sprintf("http://localhost:%d/health", port)
	client := &http.Client{Timeout: 500 * time.Millisecond}
	deadline := time.Now().Add(maxWait)

	for time.Now().Before(deadline) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err == nil && resp.StatusCode == http.StatusOK {
			_ = resp.Body.Close()
			return nil
		}
		if resp != nil {
			_ = resp.Body.Close()
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
	return fmt.Errorf("timed out after %s", maxWait)
}

// createSessionViaAPI calls POST /api/v1/sessions on the daemon.
func createSessionViaAPI(ctx context.Context, port int, agent, project, branch string) (domain.Session, error) {
	url := fmt.Sprintf("http://localhost:%d/api/v1/sessions", port)

	reqBody := map[string]string{
		"agent":   agent,
		"project": project,
		"branch":  branch,
	}
	buf, err := json.Marshal(reqBody)
	if err != nil {
		return domain.Session{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(buf))
	if err != nil {
		return domain.Session{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return domain.Session{}, fmt.Errorf("calling daemon: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	var envelope struct {
		Data  domain.Session `json:"data"`
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error,omitempty"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		return domain.Session{}, fmt.Errorf("decoding response: %w", err)
	}
	if envelope.Error != nil {
		return domain.Session{}, fmt.Errorf("api error %s: %s", envelope.Error.Code, envelope.Error.Message)
	}
	return envelope.Data, nil
}

func truncSHA(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	return sha
}
