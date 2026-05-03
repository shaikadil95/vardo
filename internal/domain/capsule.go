package domain

import "time"

// Capsule is a self-contained bundle of a completed AI working session.
// It combines an artifact (session recap) with Surrounding Context Information (SCI)
// that describes when and where the session occurred.
//
// Based on: Spence & Clarke 2006, "Preserving Context with Context Capsules" (AAAI).
type Capsule struct {
	ID        string                 `json:"id"`
	SessionID string                 `json:"session_id"`
	CreatedAt time.Time              `json:"created_at"`
	Artifact  CapsuleArtifact        `json:"artifact"`
	SCI       SurroundingContextInfo `json:"sci"`
}

// SurroundingContextInfo captures the contextual signals that identify when a
// capsule should be activated in a new session. Similarity between the current
// context and a capsule's SCI determines whether the artifact is injected.
type SurroundingContextInfo struct {
	Branch     string    `json:"branch"`
	Project    string    `json:"project"`
	Files      []string  `json:"files"` // mutation-target files only (write/edit/delete/move)
	Agent      string    `json:"agent"`
	Checkpoint string    `json:"checkpoint"` // git SHA at session start
	StartedAt  time.Time `json:"started_at"`
	EndedAt    time.Time `json:"ended_at"`
}

// CapsuleArtifact holds the recoverable content of a session.
// TranscriptPath is stored for future use (Phase 2 will read it).
// ActionSummary is the Phase 1 plain-text context injected into new sessions.
type CapsuleArtifact struct {
	TranscriptPath string `json:"transcript_path,omitempty"`
	ActionSummary  string `json:"action_summary,omitempty"`
}

// CapsuleFilter specifies criteria for listing capsules.
type CapsuleFilter struct {
	Branch  string
	Project string
	Agent   string
	Limit   int
}
