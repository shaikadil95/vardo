package cli

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/vardotech/sentinel/internal/app"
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

	// Add recap command if recap service is available.
	if deps != nil && deps.RecapService != nil {
		rootCmd.AddCommand(newRecapCmd(deps.RecapService))
	}

	return rootCmd
}

// Dependencies holds all services needed by CLI commands.
type Dependencies struct {
	SessionService *app.SessionService
	RecapService   *app.RecapService
}

// Execute runs the CLI with full dependency injection.
// This is the main entry point called from cmd/sentinel/main.go.
func Execute() error {
	// For now, build with nil deps (commands that need services check for nil).
	// Full wiring happens in main.go once the store is opened.
	cmd := NewRootCmd(nil)
	return cmd.Execute()
}

// ExecuteWith runs the CLI with provided dependencies.
func ExecuteWith(deps *Dependencies) error {
	cmd := NewRootCmd(deps)
	return cmd.Execute()
}

