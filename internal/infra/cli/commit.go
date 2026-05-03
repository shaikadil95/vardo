package cli

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"
	"github.com/vardotech/sentinel/internal/app"
	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/port"
)

func newCommitCmd(sessionSvc *app.SessionService, store port.ReadableSessionStore, gen port.CommitMessageGenerator) *cobra.Command {
	var apply bool
	var clipboard bool
	var sessionFlag string
	var branch string

	cmd := &cobra.Command{
		Use:   "commit [session-id]",
		Short: "Generate a commit message from session actions",
		Long: `Generate a Conventional Commits formatted commit message from the actions recorded in a session.

Use --branch to aggregate all sessions on a git branch and generate a PR-ready message
covering everything that changed across the full branch.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()

			var session domain.Session
			var actions []domain.ActionRequest

			if branch != "" {
				// Branch mode: aggregate all sessions on the branch.
				sessions, err := sessionSvc.ListSessions(ctx, domain.SessionFilter{Branch: branch})
				if err != nil {
					return fmt.Errorf("listing sessions for branch %q: %w", branch, err)
				}
				if len(sessions) == 0 {
					return fmt.Errorf("no sessions found for branch %q", branch)
				}
				// Use the most recent session as representative.
				session = sessions[0]
				for _, s := range sessions {
					acts, err := store.GetActions(ctx, s.ID)
					if err != nil {
						_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: getting actions for session %s: %v\n", s.ID, err)
						continue
					}
					actions = append(actions, acts...)
				}
			} else {
				// Single-session mode.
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

				var err error
				session, err = sessionSvc.GetSession(ctx, sessionID)
				if err != nil {
					return fmt.Errorf("getting session: %w", err)
				}
				actions, err = store.GetActions(ctx, sessionID)
				if err != nil {
					return fmt.Errorf("getting actions: %w", err)
				}
			}

			// Generate commit message.
			msg, err := gen.Generate(ctx, session, actions)
			if err != nil {
				return fmt.Errorf("generating commit: %w", err)
			}

			// Display the message.
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), "━━━ Generated Commit Message ━━━")
			_, _ = fmt.Fprintln(cmd.OutOrStdout())
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), msg.Full())
			_, _ = fmt.Fprintln(cmd.OutOrStdout())

			// --clipboard: copy to clipboard.
			if clipboard {
				if err := copyToClipboard(msg.Full()); err != nil {
					_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: clipboard copy failed: %v\n", err)
				} else {
					_, _ = fmt.Fprintln(cmd.OutOrStdout(), "📋 Copied to clipboard")
				}
			}

			// --apply: stage all + commit.
			if apply {
				if err := applyCommit(session.Project, msg.Full()); err != nil {
					return fmt.Errorf("applying commit: %w", err)
				}
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), "✅ Changes committed")
			}

			return nil
		},
	}

	cmd.Flags().StringVar(&sessionFlag, "session", "", "Session ID (defaults to active session)")
	cmd.Flags().StringVar(&branch, "branch", "", "Aggregate all sessions on this branch for a PR-ready message")
	cmd.Flags().BoolVar(&apply, "apply", false, "Stage all changes and commit with the generated message")
	cmd.Flags().BoolVar(&clipboard, "clipboard", false, "Copy the commit message to clipboard")

	return cmd
}

func copyToClipboard(text string) error {
	for _, c := range []struct {
		name string
		args []string
	}{
		{"pbcopy", nil},
		{"xclip", []string{"-selection", "clipboard"}},
		{"xsel", []string{"--clipboard", "--input"}},
	} {
		path, err := exec.LookPath(c.name)
		if err != nil {
			continue
		}
		p := exec.Command(path, c.args...)
		p.Stdin = strings.NewReader(text)
		return p.Run()
	}
	return fmt.Errorf("no clipboard command found (install pbcopy, xclip, or xsel)")
}

func applyCommit(projectRoot, message string) error {
	add := exec.Command("git", "add", "-A")
	add.Dir = projectRoot
	if out, err := add.CombinedOutput(); err != nil {
		return fmt.Errorf("git add: %s", out)
	}

	commit := exec.Command("git", "commit", "-m", message)
	commit.Dir = projectRoot
	commit.Stderr = os.Stderr
	if out, err := commit.CombinedOutput(); err != nil {
		return fmt.Errorf("git commit: %s", out)
	}

	return nil
}
