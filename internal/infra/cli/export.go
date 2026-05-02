package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/vardotech/sentinel/internal/app"
	"github.com/vardotech/sentinel/internal/domain"
)

func newExportCmd(sessionSvc *app.SessionService, exportSvc *app.ExportService) *cobra.Command {
	var format string
	var output string
	var clipboard bool
	var sessionFlag string

	cmd := &cobra.Command{
		Use:   "export [session-id]",
		Short: "Export session data in various formats",
		Long: `Export a session's actions as Markdown (Fix Recipe), executable Bash replay script, or JSON.

Formats:
  markdown  — Human-readable Fix Recipe (default)
  bash      — Executable replay script
  json      — Machine-readable JSON`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := context.Background()

			// Resolve session ID: --session flag > positional arg > active session.
			sessionID := sessionFlag
			if sessionID == "" && len(args) > 0 {
				sessionID = args[0]
			}
			if sessionID == "" {
				activeID, err := sessionSvc.GetActiveSessionID(ctx)
				if err != nil {
					return fmt.Errorf("looking up active session: %w", err)
				}
				if activeID == "" {
					return fmt.Errorf("no active session; provide a session ID or start a session first")
				}
				sessionID = activeID
			}

			// Export.
			data, err := exportSvc.Export(ctx, sessionID, domain.ExportFormat(format))
			if err != nil {
				return err
			}

			// Output to file if specified.
			if output != "" {
				if err := os.WriteFile(output, data, 0o644); err != nil {
					return fmt.Errorf("writing file: %w", err)
				}
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Exported to %s\n", output)
				return nil
			}

			// Clipboard if requested.
			if clipboard {
				if err := copyToClipboard(string(data)); err != nil {
					_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: clipboard copy failed: %v\n", err)
				} else {
					_, _ = fmt.Fprintln(cmd.OutOrStdout(), "📋 Copied to clipboard")
					return nil
				}
			}

			// Default: stdout.
			_, _ = fmt.Fprint(cmd.OutOrStdout(), string(data))
			return nil
		},
	}

	cmd.Flags().StringVar(&sessionFlag, "session", "", "Session ID (defaults to active session)")
	cmd.Flags().StringVarP(&format, "format", "f", "markdown", "Export format: markdown, bash, json")
	cmd.Flags().StringVarP(&output, "output", "o", "", "Write to file instead of stdout")
	cmd.Flags().BoolVar(&clipboard, "clipboard", false, "Copy to system clipboard")
	return cmd
}
