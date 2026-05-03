package cli

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/spf13/cobra"
	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/infra/config"
	"github.com/vardotech/sentinel/internal/infra/server"
)

func newUICmd(deps *Dependencies) *cobra.Command {
	var noOpen bool

	cmd := &cobra.Command{
		Use:   "ui",
		Short: "Open the SentinelOS web dashboard",
		Long: `Open the SentinelOS web interface in your default browser.
Starts the daemon automatically if it is not already running.

The dashboard is served by the daemon at http://localhost:<port> and
requires no additional network access — all assets are embedded in the binary.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := deps.Config
			if cfg == nil {
				def := config.Default()
				cfg = &def
			}
			port := cfg.Hooks.Port
			url := fmt.Sprintf("http://localhost:%d", port)

			switch checkErr := server.CheckRunning(cfg.PIDPath()); {
			case errors.Is(checkErr, domain.ErrDaemonRunning):
				// already running — nothing to do
			case checkErr != nil:
				return fmt.Errorf("checking daemon: %w", checkErr)
			default:
				if deps.CloseStore != nil {
					if err := deps.CloseStore(); err != nil {
						_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: closing local store: %v\n", err)
					}
				}
				logPath := filepath.Join(filepath.Dir(cfg.DatabasePath()), "daemon.log")
				if err := launchDaemonBackground(logPath); err != nil {
					return fmt.Errorf("starting daemon: %w", err)
				}
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Starting daemon (logs: %s)\n", logPath)
				if err := waitForHealth(cmd.Context(), port, 8*time.Second); err != nil {
					return fmt.Errorf("daemon did not become ready: %w", err)
				}
			}

			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Dashboard: %s\n", url)

			if !noOpen {
				if err := openBrowser(url); err != nil {
					_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Could not open browser automatically: %v\n", err)
					_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Open manually: %s\n", url)
				}
			}

			return nil
		},
	}

	cmd.Flags().BoolVar(&noOpen, "no-open", false, "Print URL without opening the browser")
	return cmd
}

func openBrowser(url string) error {
	var args []string
	switch runtime.GOOS {
	case "darwin":
		args = []string{"open", url}
	case "linux":
		args = []string{"xdg-open", url}
	case "windows":
		args = []string{"rundll32", "url.dll,FileProtocolHandler", url}
	default:
		return fmt.Errorf("unsupported OS %q — open %s manually", runtime.GOOS, url)
	}
	return exec.Command(args[0], args[1:]...).Start()
}
