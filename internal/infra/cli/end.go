package cli

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"
	"github.com/vardotech/sentinel/internal/app"
)

func newEndCmd(sessionSvc *app.SessionService) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "end [session-id]",
		Short: "End the current recording session",
		Long:  "End a SentinelOS session and compute final stats. If no session ID is given, ends the active session.",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var sessionID string
			if len(args) > 0 {
				sessionID = args[0]
			}
			// EndSession handles empty ID by looking up active session.

			session, err := sessionSvc.EndSession(cmd.Context(), sessionID)
			if err != nil {
				return err
			}

			duration := "unknown"
			if session.EndedAt != nil {
				duration = session.EndedAt.Sub(session.StartedAt).Truncate(time.Second).String()
			}

			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Session ended: %s\n", session.ID)
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  Duration:   %s\n", duration)
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  Actions:    %d\n", session.Stats.TotalActions)
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  Mutations:  %d\n", session.Stats.Mutations)
			return nil
		},
	}

	return cmd
}
