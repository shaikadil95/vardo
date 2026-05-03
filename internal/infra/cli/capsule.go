package cli

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"
	"github.com/vardotech/sentinel/internal/app"
	"github.com/vardotech/sentinel/internal/domain"
)

func newCapsuleCmd(capsuleSvc *app.CapsuleService) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "capsule",
		Short: "Manage context capsules",
		Long: `Context capsules bundle a completed AI session for reactivation in a future session.
When you start a new Claude Code session, Sentinel checks for applicable capsules
on the current branch and injects the prior session context automatically.`,
	}
	cmd.AddCommand(
		newCapsuleCreateCmd(capsuleSvc),
		newCapsuleListCmd(capsuleSvc),
		newCapsuleShowCmd(capsuleSvc),
		newCapsuleFindCmd(capsuleSvc),
		newCapsuleDeleteCmd(capsuleSvc),
	)
	return cmd
}

func newCapsuleCreateCmd(svc *app.CapsuleService) *cobra.Command {
	var sessionID, transcriptPath string
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a capsule from a session",
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := svc.CreateFromSession(cmd.Context(), sessionID, transcriptPath)
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Capsule created: %s\n", c.ID)
			return nil
		},
	}
	cmd.Flags().StringVar(&sessionID, "session", "", "Session ID (required)")
	cmd.Flags().StringVar(&transcriptPath, "transcript", "", "Path to transcript JSONL file")
	_ = cmd.MarkFlagRequired("session")
	return cmd
}

func newCapsuleListCmd(svc *app.CapsuleService) *cobra.Command {
	var branch, project, agent string
	var limit int
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List stored context capsules",
		RunE: func(cmd *cobra.Command, args []string) error {
			caps, err := svc.List(cmd.Context(), domain.CapsuleFilter{
				Branch:  branch,
				Project: project,
				Agent:   agent,
				Limit:   limit,
			})
			if err != nil {
				return err
			}
			if len(caps) == 0 {
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), "No capsules found.")
				return nil
			}
			for _, c := range caps {
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%s  %s  %-8s  %s\n",
					c.ID, c.CreatedAt.Format("2006-01-02 15:04"), c.SCI.Agent, c.SCI.Branch)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&branch, "branch", "", "Filter by branch")
	cmd.Flags().StringVar(&project, "project", "", "Filter by project path")
	cmd.Flags().StringVar(&agent, "agent", "", "Filter by agent")
	cmd.Flags().IntVar(&limit, "limit", 20, "Maximum results")
	return cmd
}

func newCapsuleShowCmd(svc *app.CapsuleService) *cobra.Command {
	return &cobra.Command{
		Use:   "show <id>",
		Short: "Show details of a capsule",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := svc.Get(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			enc := json.NewEncoder(cmd.OutOrStdout())
			enc.SetIndent("", "  ")
			return enc.Encode(c)
		},
	}
}

func newCapsuleFindCmd(svc *app.CapsuleService) *cobra.Command {
	var hookOutput bool
	var branch, project string

	cmd := &cobra.Command{
		Use:   "find",
		Short: "Find applicable capsules for the current context",
		Long: `Find context capsules whose Surrounding Context Information (SCI) is similar
to the current git branch and project. Use --hook-output to emit Claude Code
SessionStart hook JSON suitable for use from a shell script.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()

			if branch == "" {
				branch = detectBranchCLI()
			}
			if project == "" {
				project = detectProjectCLI()
			}

			current := domain.SurroundingContextInfo{
				Branch:  branch,
				Project: project,
			}

			applicable, err := svc.FindApplicable(ctx, current)
			if err != nil {
				if hookOutput {
					// On error, emit fallback so the hook script always gets valid JSON.
					printFallbackHookOutput(cmd, branch)
					return nil
				}
				return err
			}

			if hookOutput {
				output := svc.BuildHookContext(applicable, branch)
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), output)
				return nil
			}

			if len(applicable) == 0 {
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), "No applicable capsules found.")
				return nil
			}
			for _, c := range applicable {
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%s  branch: %s  agent: %s\n  %s\n",
					c.ID, c.SCI.Branch, c.SCI.Agent, c.Artifact.ActionSummary)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&hookOutput, "hook-output", false,
		"Output Claude Code SessionStart hook JSON (for use from shell scripts)")
	cmd.Flags().StringVar(&branch, "branch", "", "Override branch (auto-detected from git)")
	cmd.Flags().StringVar(&project, "project", "", "Override project path (auto-detected from git)")
	return cmd
}

func newCapsuleDeleteCmd(svc *app.CapsuleService) *cobra.Command {
	return &cobra.Command{
		Use:   "delete <id>",
		Short: "Delete a capsule by ID",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := svc.Delete(cmd.Context(), args[0]); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Capsule %s deleted.\n", args[0])
			return nil
		},
	}
}

// printFallbackHookOutput emits branch-only additionalContext JSON.
// Used when capsule find fails — the hook script must always receive valid JSON.
func printFallbackHookOutput(cmd *cobra.Command, branch string) {
	ctx := "Sentinel recording active"
	if branch != "" {
		ctx = "Sentinel recording active | branch: " + branch
	}
	output := map[string]any{
		"hookSpecificOutput": map[string]any{
			"hookEventName":     "SessionStart",
			"additionalContext": ctx,
		},
	}
	data, _ := json.Marshal(output)
	_, _ = fmt.Fprintln(cmd.OutOrStdout(), string(data))
}

// detectBranchCLI runs git rev-parse in the current directory to find the branch name.
// Returns empty string on error (git unavailable, not a repo, detached HEAD).
func detectBranchCLI() string {
	out, err := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD").Output()
	if err != nil {
		return ""
	}
	b := strings.TrimSpace(string(out))
	if b == "HEAD" {
		return ""
	}
	return b
}

// detectProjectCLI returns the git repository root, or the working directory as fallback.
func detectProjectCLI() string {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
