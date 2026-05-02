package cli

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/infra/config"
	"github.com/vardotech/sentinel/internal/infra/server"
)

func newStopCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "Stop the SentinelOS daemon",
		Long:  "Send SIGTERM to the running daemon and wait for it to shut down gracefully.",
		RunE: func(cmd *cobra.Command, args []string) error {
			pidPath := cfg.PIDPath()

			// CheckRunning verifies liveness and auto-cleans stale PID files.
			if err := server.CheckRunning(pidPath); !errors.Is(err, domain.ErrDaemonRunning) {
				if err != nil {
					return fmt.Errorf("checking daemon status: %w", err)
				}
				return fmt.Errorf("daemon is not running")
			}

			// Re-read PID — we know the process is alive at this point.
			pid, err := server.ReadPID(pidPath)
			if err != nil || pid == 0 {
				return fmt.Errorf("reading PID after liveness check: %w", err)
			}

			proc, err := os.FindProcess(pid)
			if err != nil {
				return fmt.Errorf("finding daemon process (pid %d): %w", pid, err)
			}

			if err := proc.Signal(syscall.SIGTERM); err != nil {
				return fmt.Errorf("sending SIGTERM to daemon (pid %d): %w", pid, err)
			}

			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Stopping daemon (pid %d)...\n", pid)

			// Wait up to 5 s for the PID file to disappear.
			deadline := time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) {
				time.Sleep(200 * time.Millisecond)
				p, _ := server.ReadPID(pidPath)
				if p == 0 {
					_, _ = fmt.Fprintln(cmd.OutOrStdout(), "Daemon stopped.")
					return nil
				}
			}

			_, _ = fmt.Fprintln(cmd.OutOrStdout(), "Daemon stopped (PID file may linger if shutdown is still in progress).")
			return nil
		},
	}
}
