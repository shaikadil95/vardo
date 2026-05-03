package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/infra/config"
	"github.com/vardotech/sentinel/internal/infra/server"
	"github.com/vardotech/sentinel/internal/port"
)

func newStopCmd(cfg *config.Config, store port.ReadableSessionStore) *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "Stop the SentinelOS daemon",
		Long:  "End any open sessions, then send SIGTERM to the running daemon.",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			pidPath := cfg.PIDPath()

			if err := server.CheckRunning(pidPath); !errors.Is(err, domain.ErrDaemonRunning) {
				if err != nil {
					return fmt.Errorf("checking daemon status: %w", err)
				}
				return fmt.Errorf("daemon is not running")
			}

			pid, err := server.ReadPID(pidPath)
			if err != nil || pid == 0 {
				return fmt.Errorf("reading PID: %w", err)
			}

			all, err := store.ListSessions(ctx, domain.SessionFilter{Limit: 10000})
			if err != nil {
				return fmt.Errorf("listing sessions: %w", err)
			}
			var open []domain.Session
			for _, s := range all {
				if s.EndedAt == nil {
					open = append(open, s)
				}
			}

			out := cmd.OutOrStdout()
			_, _ = fmt.Fprintf(out, "Daemon running (pid %d).\n", pid)
			if len(open) == 0 {
				_, _ = fmt.Fprintln(out, "No open sessions.")
			} else {
				_, _ = fmt.Fprintf(out, "\n%d open session(s) will be ended:\n", len(open))
				for _, s := range open {
					branch := s.Branch
					if branch == "" {
						branch = "(no branch)"
					}
					age := time.Since(s.StartedAt).Truncate(time.Second)
					_, _ = fmt.Fprintf(out, "  %s  branch: %-24s  started %s ago\n",
						s.ID, branch, age)
				}
			}
			_, _ = fmt.Fprint(out, "\nStop daemon? [y/N]: ")

			reader := bufio.NewReader(cmd.InOrStdin())
			line, _ := reader.ReadString('\n')
			if strings.ToLower(strings.TrimSpace(line)) != "y" {
				_, _ = fmt.Fprintln(out, "Aborted.")
				return nil
			}

			// End open sessions if the store supports writes (direct bbolt access)
			// or via REST delegation (httpstore also exposes EndSession).
			type sessionEnder interface {
				EndSession(ctx context.Context, id string) error
			}
			if ender, ok := store.(sessionEnder); ok {
				for _, s := range open {
					if err := ender.EndSession(ctx, s.ID); err != nil {
						_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: ending session %s: %v\n", s.ID, err)
					}
				}
				if len(open) > 0 {
					_, _ = fmt.Fprintf(out, "Ended %d session(s).\n", len(open))
				}
			}

			proc, err := os.FindProcess(pid)
			if err != nil {
				return fmt.Errorf("finding daemon process (pid %d): %w", pid, err)
			}
			if err := proc.Signal(syscall.SIGTERM); err != nil {
				return fmt.Errorf("sending SIGTERM to daemon (pid %d): %w", pid, err)
			}
			_, _ = fmt.Fprintf(out, "Stopping daemon (pid %d)...\n", pid)

			deadline := time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) {
				time.Sleep(200 * time.Millisecond)
				p, _ := server.ReadPID(pidPath)
				if p == 0 {
					_, _ = fmt.Fprintln(out, "Daemon stopped.")
					return nil
				}
			}
			_, _ = fmt.Fprintln(out, "Daemon stopped (PID file may linger if shutdown is still in progress).")
			return nil
		},
	}
}
