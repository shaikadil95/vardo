package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/vardotech/sentinel/internal/app"
	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/ui"
)

func newHistoryCmd(svc *app.SessionService) *cobra.Command {
	var limit int
	var agent string
	var branch string

	cmd := &cobra.Command{
		Use:   "history",
		Short: "List recent sessions",
		Long:  "Show a table of recent recording sessions with their status and stats.",
		RunE: func(cmd *cobra.Command, args []string) error {
			filter := domain.SessionFilter{
				Limit:  limit,
				Agent:  agent,
				Branch: branch,
			}

			sessions, err := svc.ListSessions(cmd.Context(), filter)
			if err != nil {
				return err
			}

			if len(sessions) == 0 {
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), "No sessions found.")
				return nil
			}

			output := renderHistoryTable(sessions)
			_, _ = fmt.Fprint(cmd.OutOrStdout(), output)
			return nil
		},
	}

	cmd.Flags().IntVar(&limit, "limit", 10, "Maximum number of sessions to show")
	cmd.Flags().StringVar(&agent, "agent", "", "Filter by agent name")
	cmd.Flags().StringVar(&branch, "branch", "", "Filter by git branch name")
	return cmd
}

func renderHistoryTable(sessions []domain.Session) string {
	var b strings.Builder

	b.WriteString(ui.StyleHeader.Render("━━━ Session History ━━━"))
	b.WriteString("\n\n")

	// Column headers
	header := fmt.Sprintf("  %-36s %-8s %-10s %-8s %s",
		"ID", "Agent", "Duration", "Actions", "Status")
	b.WriteString(ui.StyleSubheader.Render(header))
	b.WriteString("\n")

	separator := fmt.Sprintf("  %-36s %-8s %-10s %-8s %s",
		"────────────────────────────────────", "────────", "──────────", "────────", "──────────")
	b.WriteString(ui.StyleMuted.Render(separator))
	b.WriteString("\n")

	for _, s := range sessions {
		id := truncateID(s.ID, 36)
		agent := truncateField(s.Agent, 8)
		dur := formatDuration(s.Duration())
		actions := fmt.Sprintf("%d", s.Stats.TotalActions)
		status := formatStatus(&s)

		line := fmt.Sprintf("  %-26s %-8s %-10s %-8s %s",
			id, agent, dur, actions, status)
		b.WriteString(line)
		b.WriteString("\n")
	}

	b.WriteString("\n")
	return b.String()
}

func formatDuration(d time.Duration) string {
	d = d.Truncate(time.Second)

	if d < time.Minute {
		return "<1m"
	}

	hours := int(d.Hours())
	minutes := int(d.Minutes()) % 60
	seconds := int(d.Seconds()) % 60

	if hours > 0 {
		if minutes > 0 {
			return fmt.Sprintf("%dh%dm", hours, minutes)
		}
		return fmt.Sprintf("%dh", hours)
	}
	return fmt.Sprintf("%dm%02ds", minutes, seconds)
}

func formatStatus(s *domain.Session) string {
	if s.IsActive() {
		return ui.StyleSuccess.Render("🟢 Active")
	}
	return ui.StyleMuted.Render("⏹ Ended")
}

func truncateID(id string, max int) string {
	if len(id) <= max {
		return id
	}
	return id[:max-1] + "…"
}

func truncateField(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-1] + "…"
}
