package domain

import "time"

// Session represents a single AI agent working session.
type Session struct {
	ID         string       `json:"id"`
	StartedAt  time.Time    `json:"started_at"`
	EndedAt    *time.Time   `json:"ended_at"`
	Agent      string       `json:"agent"`
	Checkpoint string       `json:"checkpoint"` // Git SHA at session start
	Project    string       `json:"project"`    // Project root path
	Branch     string       `json:"branch"`     // Git branch at session start
	Stats      SessionStats `json:"stats"`
}

// IsActive returns true if the session has not been ended.
func (s *Session) IsActive() bool {
	return s.EndedAt == nil
}

// Duration returns the session duration. If still active, uses current time.
func (s *Session) Duration() time.Duration {
	end := time.Now()
	if s.EndedAt != nil {
		end = *s.EndedAt
	}
	return end.Sub(s.StartedAt)
}

// SessionStats aggregates counts for a session's actions.
type SessionStats struct {
	TotalActions  int `json:"total_actions"`
	Mutations     int `json:"mutations"`
	Observations  int `json:"observations"`
	PackagesAdded int `json:"packages_added"`
	GhostInstalls int `json:"ghost_installs"`
	FilesModified int `json:"files_modified"`
	FilesCreated  int `json:"files_created"`
	FilesDeleted  int `json:"files_deleted"`
	CommandsRun   int `json:"commands_run"`
	Denials       int `json:"denials"`
	Warnings      int `json:"warnings"`
	HooksCaptured int `json:"hooks_captured"`
}

// SessionFilter specifies criteria for listing sessions.
type SessionFilter struct {
	Agent   string     // Filter by agent name
	Project string     // Filter by project path
	Branch  string     // Filter by git branch name
	Since   *time.Time // Only sessions started after this time
	Before  *time.Time // Only sessions started before this time
	Limit   int        // Maximum results (0 = no limit)
}
