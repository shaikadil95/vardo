package cli

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/vardotech/sentinel/internal/app"
	"github.com/vardotech/sentinel/internal/ui"
)

func newRecapCmd(recapSvc *app.RecapService) *cobra.Command {
	var sessionID string
	var format string

	cmd := &cobra.Command{
		Use:   "recap [session-id]",
		Short: "Show a structured summary of the current session",
		Long:  "Recap collects all agent actions from the current (or specified) session and presents a structured summary.",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				sessionID = args[0]
			}

			if sessionID == "" {
				return fmt.Errorf("session ID required (use 'sentinel recap <id>' or ensure an active session)")
			}

			result, err := recapSvc.Recap(cmd.Context(), sessionID)
			if err != nil {
				return err
			}

			switch format {
			case "json":
				// TODO: JSON output for piping
				fmt.Fprintf(cmd.OutOrStdout(), "JSON output not yet implemented\n")
			default:
				output := ui.RenderRecap(result)
				fmt.Fprint(cmd.OutOrStdout(), output)
			}

			// Report non-fatal errors.
			for _, ie := range result.IngestErrors {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s: %v\n", ie.Ingester, ie.Err)
			}

			return nil
		},
	}

	cmd.Flags().StringVar(&sessionID, "session", "", "Session ID (defaults to active session)")
	cmd.Flags().StringVarP(&format, "format", "f", "terminal", "Output format: terminal, json")

	return cmd
}
