package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

var (
	// Set via ldflags at build time
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

var rootCmd = &cobra.Command{
	Use:   "sentinel",
	Short: "SentinelOS — AI agent action recorder and safety checker",
	Long: `SentinelOS makes AI agent work visible, safe, and reproducible.
It captures every AI agent action through hooks, MCP tools, and git analysis,
then presents structured session summaries and exports.`,
	SilenceUsage:  true,
	SilenceErrors: true,
}

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print sentinel version information",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Printf("sentinel %s (commit: %s, built: %s)\n", version, commit, date)
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
	rootCmd.Version = version
	rootCmd.SetVersionTemplate("sentinel {{.Version}}\n")
}

// Execute runs the root command.
func Execute() error {
	return rootCmd.Execute()
}
