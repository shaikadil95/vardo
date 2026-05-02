package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
	"github.com/vardotech/sentinel/internal/infra/config"
	"github.com/vardotech/sentinel/internal/infra/server"
)

func newServeCmd(cfg *config.Config, serverFactory func() *server.Server) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Start the SentinelOS daemon",
		Long: `Start the HTTP daemon that receives hook events from AI agents and serves the REST API.

The daemon holds an exclusive lock on the bbolt database. While the daemon is running,
other sentinel CLI commands (history, recap, export) cannot access the database directly.
Use the REST API (localhost:7437/api/v1/*) to query sessions while the daemon is active.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			pidPath := cfg.PIDPath()
			if err := server.CheckRunning(pidPath); err != nil {
				return fmt.Errorf("daemon check: %w", err)
			}

			if err := server.WritePID(pidPath); err != nil {
				return fmt.Errorf("writing PID: %w", err)
			}
			defer func() { _ = server.RemovePID(pidPath) }()

			srv := serverFactory()

			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "SentinelOS daemon starting on port %d (mode: %s)\n", cfg.Hooks.Port, cfg.Hooks.Mode)

			if err := srv.Start(ctx); err != nil {
				return fmt.Errorf("server: %w", err)
			}

			_, _ = fmt.Fprintln(cmd.OutOrStdout(), "Daemon stopped")
			return nil
		},
	}
	return cmd
}
