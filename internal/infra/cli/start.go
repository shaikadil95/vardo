package cli

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/vardotech/sentinel/internal/app"
)

func newStartCmd(sessionSvc *app.SessionService) *cobra.Command {
	var agent string
	var projectRoot string

	cmd := &cobra.Command{
		Use:   "start",
		Short: "Start a new recording session",
		Long:  "Start a new SentinelOS session. Records the current git HEAD as a checkpoint and begins tracking agent actions.",
		RunE: func(cmd *cobra.Command, args []string) error {
			session, err := sessionSvc.StartSession(cmd.Context(), app.StartOptions{
				ProjectRoot: projectRoot,
				Agent:       agent,
			})
			if err != nil {
				return err
			}

			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Session started: %s\n", session.ID)
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  Project:    %s\n", session.Project)
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  Agent:      %s\n", session.Agent)
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  Checkpoint: %s\n", truncSHA(session.Checkpoint))
			return nil
		},
	}

	cmd.Flags().StringVar(&agent, "agent", "", "Agent identifier (auto-detected if empty)")
	cmd.Flags().StringVar(&projectRoot, "project", "", "Project root (auto-detected if empty)")

	return cmd
}

func truncSHA(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	return sha
}
