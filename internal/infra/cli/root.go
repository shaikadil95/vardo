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

	// Add session commands if session service is available.
	if deps != nil && deps.SessionService != nil {
		rootCmd.AddCommand(newStartCmd(deps.SessionService))
		rootCmd.AddCommand(newEndCmd(deps.SessionService))
	}

	// Add recap command if both services are available.
	if deps != nil && deps.SessionService != nil && deps.RecapService != nil {
		rootCmd.AddCommand(newRecapCmd(deps.SessionService, deps.RecapService))
	}

	// Add history command.
	if deps != nil && deps.SessionService != nil {
		rootCmd.AddCommand(newHistoryCmd(deps.SessionService))
	}

	// Add commit command.
	if deps != nil && deps.SessionService != nil && deps.Store != nil && deps.CommitGen != nil {
		rootCmd.AddCommand(newCommitCmd(deps.SessionService, deps.Store, deps.CommitGen))
	}

	// Add export command.
	if deps != nil && deps.SessionService != nil && deps.ExportService != nil {
		rootCmd.AddCommand(newExportCmd(deps.SessionService, deps.ExportService))
	}

	// Add serve command if config and server factory are available.
	if deps != nil && deps.Config != nil && deps.ServerFactory != nil {
		rootCmd.AddCommand(newServeCmd(deps.Config, deps.ServerFactory))
	}

	// Add init command (only needs config).
	if deps != nil {
		rootCmd.AddCommand(newInitCmd(deps))
	}

	return rootCmd
}

// Dependencies holds all services needed by CLI commands.
type Dependencies struct {
	SessionService *app.SessionService
	RecapService   *app.RecapService
	ExportService  *app.ExportService
	CommitGen      port.CommitMessageGenerator
	Store          port.SessionStore
	Config         *config.Config
	ServerFactory  func() *server.Server
}

// ExecuteWith runs the CLI with provided dependencies.
func ExecuteWith(deps *Dependencies) error {
	cmd := NewRootCmd(deps)
	return cmd.Execute()
}
