package cli

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/vardotech/sentinel/internal/app"
	"github.com/vardotech/sentinel/internal/ui"
)

func newRecapCmd(sessionSvc *app.SessionService, recapSvc *app.RecapService) *cobra.Command {
	var sessionID string

	cmd := &cobra.Command{
		Use:   "recap [session-id]",
		Short: "Show a structured summary of the current session",
		Long:  "Recap collects all agent actions from the current (or specified) session and presents a structured summary.",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				sessionID = args[0]
			}

			// If no session ID given, look up the active session.
			if sessionID == "" {
				activeID, err := sessionSvc.GetActiveSessionID(cmd.Context())
				if err != nil {
					return fmt.Errorf("looking up active session: %w", err)
				}
				if activeID == "" {
					return fmt.Errorf("no active session — use 'sentinel start' first or specify a session ID")
				}
				sessionID = activeID
			}

			result, err := recapSvc.Recap(cmd.Context(), sessionID)
			if err != nil {
				return err
			}

			output := ui.RenderRecap(result)
			_, _ = fmt.Fprint(cmd.OutOrStdout(), output)

			// Report non-fatal errors.
			for _, ie := range result.IngestErrors {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s: %v\n", ie.Ingester, ie.Err)
			}

			return nil
		},
	}

	cmd.Flags().StringVar(&sessionID, "session", "", "Session ID (defaults to active session)")

	return cmd
}
