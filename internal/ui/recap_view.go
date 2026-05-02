package ui

import (
	"fmt"
	"strings"

	"github.com/vardotech/sentinel/internal/app"
	"github.com/vardotech/sentinel/internal/domain"
)

// RenderRecap produces formatted terminal output for a recap result.
func RenderRecap(result *app.RecapResult) string {
	var b strings.Builder

	// Header
	b.WriteString(StyleHeader.Render("━━━ SentinelOS Recap ━━━"))
	b.WriteString("\n\n")

	// Session info
	b.WriteString(StyleSubheader.Render("Session"))
	b.WriteString("\n")
	b.WriteString(fmt.Sprintf("  ID:       %s\n", StyleMuted.Render(result.Session.ID)))
	b.WriteString(fmt.Sprintf("  Agent:    %s\n", result.Session.Agent))
	b.WriteString(fmt.Sprintf("  Duration: %s\n", result.Duration.Truncate(1000000000).String())) // truncate to seconds
	b.WriteString(fmt.Sprintf("  Actions:  %d (%d mutations, %d observations)\n",
		result.Summary.TotalActions, result.Summary.Mutations, result.Summary.Observations))
	b.WriteString("\n")

	// Packages
	if len(result.Summary.PackagesAdded) > 0 {
		b.WriteString(StyleSection.Render("📦 Packages"))
		b.WriteString("\n")
		for _, pkg := range result.Summary.PackagesAdded {
			version := ""
			if pkg.Version != "" {
				version = "@" + pkg.Version
			}
			b.WriteString(fmt.Sprintf("  %s %s%s\n",
				StyleSuccess.Render("+"),
				pkg.Name, StyleMuted.Render(version)))
		}
		b.WriteString("\n")
	}

	// Ghost Installs
	if len(result.Summary.GhostInstalls) > 0 {
		b.WriteString(StyleSection.Render("👻 Ghost Installs"))
		b.WriteString("\n")
		for _, pkg := range result.Summary.GhostInstalls {
			b.WriteString(fmt.Sprintf("  %s %s (installed but not in project files)\n",
				StyleWarning.Render("⚠"),
				pkg.Name))
		}
		b.WriteString("\n")
	}

	// Files
	hasFiles := len(result.Summary.FilesCreated) > 0 || len(result.Summary.FilesModified) > 0 || len(result.Summary.FilesDeleted) > 0
	if hasFiles {
		b.WriteString(StyleSection.Render("📝 Files"))
		b.WriteString("\n")

		for _, f := range result.Summary.FilesCreated {
			b.WriteString(fmt.Sprintf("  %s %s\n",
				StyleFileAdd.Render("+ new"),
				f.Path))
		}
		for _, f := range result.Summary.FilesModified {
			delta := ""
			if f.LinesAdd > 0 || f.LinesDel > 0 {
				delta = fmt.Sprintf(" (%s, %s)",
					StyleFileAdd.Render(fmt.Sprintf("+%d", f.LinesAdd)),
					StyleFileDel.Render(fmt.Sprintf("-%d", f.LinesDel)))
			}
			b.WriteString(fmt.Sprintf("  %s %s%s\n",
				StyleWarning.Render("~ mod"),
				f.Path, delta))
		}
		for _, f := range result.Summary.FilesDeleted {
			b.WriteString(fmt.Sprintf("  %s %s\n",
				StyleFileDel.Render("- del"),
				f.Path))
		}
		b.WriteString("\n")
	}

	// Commands
	if len(result.Summary.CommandsRun) > 0 {
		b.WriteString(StyleSection.Render("⚡ Commands"))
		b.WriteString("\n")
		for _, cmd := range result.Summary.CommandsRun {
			typeLabel := "cmd"
			if cmd.Type == domain.ActionRunScript {
				typeLabel = "script"
			}
			b.WriteString(fmt.Sprintf("  %s %s\n",
				StyleMuted.Render("["+typeLabel+"]"),
				StyleCommand.Render(cmd.Command)))
		}
		b.WriteString("\n")
	}

	// Footer
	b.WriteString(StyleMuted.Render("─────────────────────────────────"))
	b.WriteString("\n")
	b.WriteString(StyleMuted.Render("Export: sentinel export --session " + result.Session.ID))
	b.WriteString("\n")

	return b.String()
}

// RenderRiskBadge formats a risk class with appropriate styling.
func RenderRiskBadge(risk domain.RiskClass) string {
	switch risk {
	case domain.RiskLow:
		return StyleRiskLow.Render("LOW")
	case domain.RiskMedium:
		return StyleRiskMedium.Render("MED")
	case domain.RiskHigh:
		return StyleRiskHigh.Render("HIGH")
	case domain.RiskCritical:
		return StyleRiskCritical.Render("CRIT")
	default:
		return StyleMuted.Render("???")
	}
}
