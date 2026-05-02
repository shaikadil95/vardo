package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/infra/config"
	"github.com/vardotech/sentinel/internal/infra/server"
)

func newRestartCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:   "restart",
		Short: "Restart the SentinelOS daemon",
		Long:  "Stop the running daemon (if any) and start a fresh one in the background.",
		RunE: func(cmd *cobra.Command, args []string) error {
			pidPath := cfg.PIDPath()

			// CheckRunning probes liveness with Signal(0) and auto-cleans stale PID
			// files (left behind by SIGKILL or crashes), so we only enter the stop
			// path when a live process is confirmed.
			switch checkErr := server.CheckRunning(pidPath); {
			case errors.Is(checkErr, domain.ErrDaemonRunning):
				pid, _ := server.ReadPID(pidPath)
				proc, err := os.FindProcess(pid)
				if err != nil {
					return fmt.Errorf("finding daemon process (pid %d): %w", pid, err)
				}
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Stopping daemon (pid %d)...\n", pid)
				_ = proc.Signal(syscall.SIGTERM)

				// Wait up to 5 s for graceful shutdown.
				stopped := false
				deadline := time.Now().Add(5 * time.Second)
				for time.Now().Before(deadline) {
					time.Sleep(200 * time.Millisecond)
					p, _ := server.ReadPID(pidPath)
					if p == 0 {
						stopped = true
						break
					}
				}
				if stopped {
					_, _ = fmt.Fprintln(cmd.OutOrStdout(), "Previous daemon stopped.")
				} else {
					// Timed out — bail rather than launching a second daemon that
					// would compete with the stuck one for the bbolt write lock.
					return fmt.Errorf("previous daemon (pid %d) did not exit within 5s; aborting restart", pid)
				}
			case checkErr != nil:
				return fmt.Errorf("checking daemon status: %w", checkErr)
			default:
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), "No daemon running, starting fresh.")
			}

			// Launch fresh daemon.
			logPath := filepath.Join(filepath.Dir(cfg.DatabasePath()), "daemon.log")
			if err := launchDaemonBackground(logPath); err != nil {
				return fmt.Errorf("starting daemon: %w", err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Daemon starting (logs: %s)\n", logPath)

			if err := waitForHealth(cmd.Context(), cfg.Hooks.Port, 5*time.Second); err != nil {
				return fmt.Errorf("daemon did not become ready: %w", err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Daemon ready on port %d\n", cfg.Hooks.Port)
			return nil
		},
	}
}
