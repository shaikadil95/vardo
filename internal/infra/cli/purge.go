package cli

import (
	"bufio"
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

func newPurgeCmd(cfg *config.Config, store port.ReadableSessionStore) *cobra.Command {
	return &cobra.Command{
		Use:   "purge",
		Short: "Permanently delete all sessions and actions",
		Long:  "Wipe the entire sentinel database. This cannot be undone.",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()

			sessions, err := store.ListSessions(ctx, domain.SessionFilter{Limit: 10000})
			if err != nil {
				return fmt.Errorf("listing sessions: %w", err)
			}

			openCount := 0
			for _, s := range sessions {
				if s.EndedAt == nil {
					openCount++
				}
			}

			daemonRunning := errors.Is(server.CheckRunning(cfg.PIDPath()), domain.ErrDaemonRunning)

			out := cmd.OutOrStdout()
			_, _ = fmt.Fprintln(out, "This will permanently delete all sentinel data:")
			if len(sessions) == 0 {
				_, _ = fmt.Fprintln(out, "  No sessions found (database will still be removed)")
			} else {
				_, _ = fmt.Fprintf(out, "  %d session(s)  (%d open, %d ended)\n",
					len(sessions), openCount, len(sessions)-openCount)
			}
			_, _ = fmt.Fprintln(out, "  All recorded actions")
			if daemonRunning {
				_, _ = fmt.Fprintln(out, "  Daemon will be stopped first")
			}
			_, _ = fmt.Fprint(out, "\nThis cannot be undone. Type 'yes' to confirm: ")

			reader := bufio.NewReader(cmd.InOrStdin())
			line, _ := reader.ReadString('\n')
			if strings.TrimSpace(line) != "yes" {
				_, _ = fmt.Fprintln(out, "Aborted.")
				return nil
			}

			if daemonRunning {
				pid, err := server.ReadPID(cfg.PIDPath())
				if err == nil && pid != 0 {
					proc, _ := os.FindProcess(pid)
					_ = proc.Signal(syscall.SIGTERM)
					_, _ = fmt.Fprintln(out, "Stopping daemon...")
					deadline := time.Now().Add(5 * time.Second)
					for time.Now().Before(deadline) {
						time.Sleep(200 * time.Millisecond)
						p, _ := server.ReadPID(cfg.PIDPath())
						if p == 0 {
							break
						}
					}
				}
			}

			if err := os.Remove(cfg.DatabasePath()); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("deleting database: %w", err)
			}

			_, _ = fmt.Fprintln(out, "Purged. All data has been deleted.")
			return nil
		},
	}
}
