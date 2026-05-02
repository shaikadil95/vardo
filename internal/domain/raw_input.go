package domain

// RawInput is the interface for unprocessed input data that an Ingester
// can consume and convert into ActionRequests.
//
// Each concrete type carries the specific data its Ingester needs.
// This is a sealed interface — implementations live in this package only.
type RawInput interface {
	rawInputKind() string
}

// GitDiffInput carries raw git diff text for the git diff ingester.
type GitDiffInput struct {
	// DiffText is the raw output of `git diff --unified=5`
	DiffText string
	// StatText is the raw output of `git diff --stat`
	StatText string
	// FromRef is the starting ref (e.g., checkpoint SHA)
	FromRef string
	// ToRef is the ending ref (empty string means working tree)
	ToRef string
}

func (g GitDiffInput) rawInputKind() string { return "git_diff" }

// LockfileInput carries lockfile content for the lockfile ingester.
type LockfileInput struct {
	// Format identifies the lockfile type: "npm", "yarn"
	Format string
	// BeforeContent is the lockfile content at session start (may be empty)
	BeforeContent []byte
	// AfterContent is the current lockfile content
	AfterContent []byte
	// FilePath is the path to the lockfile
	FilePath string
}

func (l LockfileInput) rawInputKind() string { return "lockfile" }

// ShellHistoryInput carries shell history data for the shell history ingester.
type ShellHistoryInput struct {
	// Content is the raw history file content
	Content []byte
	// Shell identifies the shell type: "zsh", "bash"
	Shell string
	// SessionStart is the start time for filtering
	SessionStart int64
	// SessionEnd is the end time for filtering (0 means now)
	SessionEnd int64
}

func (s ShellHistoryInput) rawInputKind() string { return "shell_history" }

// HookPayloadInput carries a hook event for the hook ingester.
type HookPayloadInput struct {
	Event HookEvent
}

func (h HookPayloadInput) rawInputKind() string { return "hook" }
