package cli

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/vardotech/sentinel/internal/app"
	"github.com/vardotech/sentinel/internal/ui"
)

func newRecapCmd(sessionSvc *app.SessionService, recapSvc *app.RecapService) *cobra.Command {
	var sessionID string
	var branch string

	cmd := &cobra.Command{
		Use:   "recap [session-id]",
		Short: "Show a structured summary of the current session (or entire branch)",
		Long: `Recap collects all agent actions from the current (or specified) session and presents a structured summary.

Use --branch to aggregate all sessions on a git branch into one unified recap.
This is useful at PR time to see everything that changed across a multi-session feature branch.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()

			if len(args) > 0 {
				sessionID = args[0]
			}

			// --branch takes precedence: aggregate all sessions on the branch.
			if branch != "" {
				result, err := recapSvc.RecapBranch(ctx, branch)
				if err != nil {
					return err
				}
				output := ui.RenderRecap(result)
				_, _ = fmt.Fprint(cmd.OutOrStdout(), output)
				for _, ie := range result.IngestErrors {
					_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s: %v\n", ie.Ingester, ie.Err)
				}
				return nil
			}

			// Single-session recap: resolve session ID.
			if sessionID == "" {
				activeID, err := sessionSvc.GetActiveSessionID(ctx)
				if err != nil {
					return fmt.Errorf("looking up active session: %w", err)
				}
				if activeID == "" {
					return fmt.Errorf("no active session — use 'sentinel start' first or specify a session ID")
				}
				sessionID = activeID
			}

			result, err := recapSvc.Recap(ctx, sessionID)
			if err != nil {
				return err
			}

			output := ui.RenderRecap(result)
			_, _ = fmt.Fprint(cmd.OutOrStdout(), output)

			for _, ie := range result.IngestErrors {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s: %v\n", ie.Ingester, ie.Err)
			}

			return nil
		},
	}

	cmd.Flags().StringVar(&sessionID, "session", "", "Session ID (defaults to active session)")
	cmd.Flags().StringVar(&branch, "branch", "", "Aggregate all sessions on this branch")

	return cmd
}
