package domain

// CommitMessage holds a generated commit message in Conventional Commits format.
type CommitMessage struct {
	Subject string // One-line subject (max 72 chars): "<type>(<scope>): <summary>"
	Body    string // Multi-line body with bullet points
	Footer  string // Sentinel session reference: "[sentinel:<session_id>]"
}

// Full returns the complete commit message formatted for git.
func (c CommitMessage) Full() string {
	msg := c.Subject
	if c.Body != "" {
		msg += "\n\n" + c.Body
	}
	if c.Footer != "" {
		msg += "\n\n" + c.Footer
	}
	return msg
}

// ExportFormat specifies the output format for session exports.
type ExportFormat string

const (
	FormatMarkdown ExportFormat = "markdown"
	FormatBash     ExportFormat = "bash"
	FormatJSON     ExportFormat = "json"
	FormatGitHubPR ExportFormat = "github-pr"
)
