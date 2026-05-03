package cli

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/vardotech/sentinel/internal/app"
	"github.com/vardotech/sentinel/internal/infra/config"
	"github.com/vardotech/sentinel/internal/infra/server"
	"github.com/vardotech/sentinel/internal/port"
)

var (
	// Set via ldflags at build time
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

// NewRootCmd builds the root cobra command tree with injected dependencies.
func NewRootCmd(deps *Dependencies) *cobra.Command {
	rootCmd := &cobra.Command{
		Use:   "sentinel",
		Short: "SentinelOS — AI agent action recorder and safety checker",
		Long: `SentinelOS makes AI agent work visible, safe, and reproducible.
It captures every AI agent action through hooks, MCP tools, and git analysis,
then presents structured session summaries and exports.`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	versionCmd := &cobra.Command{
		Use:   "version",
		Short: "Print sentinel version information",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("sentinel %s (commit: %s, built: %s)\n", version, commit, date)
		},
	}

	rootCmd.AddCommand(versionCmd)
	rootCmd.Version = version
	rootCmd.SetVersionTemplate("sentinel {{.Version}}\n")

	// start — launches daemon if needed, then creates a session via REST API.
	if deps != nil && deps.Config != nil {
		rootCmd.AddCommand(newStartCmd(deps.Config, deps.CloseStore))
	}

	// end — ends the active (or specified) session.
	if deps != nil && deps.SessionService != nil {
		rootCmd.AddCommand(newEndCmd(deps.SessionService))
	}

	// recap — summarise a session.
	if deps != nil && deps.SessionService != nil && deps.RecapService != nil {
		rootCmd.AddCommand(newRecapCmd(deps.SessionService, deps.RecapService))
	}

	// history — list past sessions.
	if deps != nil && deps.SessionService != nil {
		rootCmd.AddCommand(newHistoryCmd(deps.SessionService))
	}

	// commit — generate a conventional-commit message from a session.
	if deps != nil && deps.SessionService != nil && deps.Store != nil && deps.CommitGen != nil {
		rootCmd.AddCommand(newCommitCmd(deps.SessionService, deps.Store, deps.CommitGen))
	}

	// export — write session data to a file.
	if deps != nil && deps.SessionService != nil && deps.ExportService != nil {
		rootCmd.AddCommand(newExportCmd(deps.SessionService, deps.ExportService))
	}

	// serve — run the HTTP daemon in the foreground.
	if deps != nil && deps.Config != nil && deps.ServerFactory != nil {
		rootCmd.AddCommand(newServeCmd(deps.Config, deps.ServerFactory))
	}

	// stop — end open sessions then send SIGTERM to the running daemon.
	if deps != nil && deps.Config != nil && deps.Store != nil {
		rootCmd.AddCommand(newStopCmd(deps.Config, deps.Store))
	}

	// purge — permanently delete all sessions and actions.
	if deps != nil && deps.Config != nil && deps.Store != nil {
		rootCmd.AddCommand(newPurgeCmd(deps.Config, deps.Store))
	}

	// restart — stop daemon then launch fresh one in background.
	if deps != nil && deps.Config != nil {
		rootCmd.AddCommand(newRestartCmd(deps.Config))
	}

	// init — one-time configuration wizard.
	if deps != nil {
		rootCmd.AddCommand(newInitCmd(deps))
	}

	// ui — open web dashboard in browser.
	if deps != nil && deps.Config != nil {
		rootCmd.AddCommand(newUICmd(deps))
	}

	return rootCmd
}

// Dependencies holds all services needed by CLI commands.
type Dependencies struct {
	SessionService *app.SessionService
	RecapService   *app.RecapService
	ExportService  *app.ExportService
	CommitGen      port.CommitMessageGenerator
	// Store is the readable store — available in all modes (direct bbolt or
	// httpstore daemon fallback). CLI commands that only read should use this.
	Store port.ReadableSessionStore
	// WriteStore is non-nil only when bbolt is directly accessible (daemon not
	// running). Commands that perform writes (stop) use this.
	WriteStore    port.SessionStore
	Config        *config.Config
	ServerFactory func() *server.Server
	// CloseStore releases the underlying store (e.g. bbolt) so the daemon
	// process can acquire the write lock. Called by 'sentinel start' before
	// launching the daemon. It is safe to call multiple times.
	CloseStore func() error
}

// ExecuteWith runs the CLI with provided dependencies.
func ExecuteWith(deps *Dependencies) error {
	cmd := NewRootCmd(deps)
	return cmd.Execute()
}
