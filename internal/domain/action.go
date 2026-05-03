package domain

import "time"

// ActionType classifies what kind of operation an agent performed.
type ActionType string

const (
	ActionWriteFile  ActionType = "write_file"
	ActionEditFile   ActionType = "edit_file"
	ActionDeleteFile ActionType = "delete_file"
	ActionMoveFile   ActionType = "move_file"
	ActionReadFile   ActionType = "read_file"
	ActionListDir    ActionType = "list_directory"
	ActionInstallPkg ActionType = "install_package"
	ActionRemovePkg  ActionType = "remove_package"
	ActionRunCommand ActionType = "run_command"
	ActionRunScript  ActionType = "run_script"
	ActionFetchURL   ActionType = "fetch_url"
	ActionUserPrompt ActionType = "user_prompt"
)

// Category distinguishes state-changing actions from read-only ones.
type Category string

const (
	CategoryMutation    Category = "mutation"
	CategoryObservation Category = "observation"
)

// RiskClass indicates the severity level of an action.
type RiskClass string

const (
	RiskLow      RiskClass = "low"
	RiskMedium   RiskClass = "medium"
	RiskHigh     RiskClass = "high"
	RiskCritical RiskClass = "critical"
)

// Decision represents the policy evaluation outcome for an action.
type Decision string

const (
	DecisionAllow Decision = "allow"
	DecisionDeny  Decision = "deny"
	DecisionWarn  Decision = "warn"
)

// Source indicates how an action was captured.
type Source string

const (
	SourceHook       Source = "hook"
	SourceMCP        Source = "mcp"
	SourceGitDiff    Source = "git_diff"
	SourceShellHist  Source = "shell_history"
	SourceVSCodeHook Source = "vscode_hook"
)

// Result captures the outcome after an action executes.
type Result struct {
	Status     string         `json:"status"`      // "success", "error", "timeout"
	Output     string         `json:"output"`      // Truncated stdout/result
	Error      string         `json:"error"`       // Error message if failed
	DurationMs int64          `json:"duration_ms"` // Execution time in ms
	Metadata   map[string]any `json:"metadata"`    // Action-specific metadata
}

// ActionRequest is the universal record for every agent action.
// All inputs (git diffs, MCP calls, hook events, shell history)
// are normalized into this single struct.
type ActionRequest struct {
	// Identity
	ID        string    `json:"id"`         // Unique action ID (ULID)
	SessionID string    `json:"session_id"` // Session this action belongs to
	Timestamp time.Time `json:"timestamp"`  // When the action occurred

	// Classification
	ActionType ActionType `json:"action_type"` // write_file, install_package, etc.
	Category   Category   `json:"category"`    // Mutation or Observation
	RiskClass  RiskClass  `json:"risk_class"`  // low, medium, high, critical

	// Target
	Target     string         `json:"target"`     // File path, package name, command
	Parameters map[string]any `json:"parameters"` // Action-specific parameters

	// Context
	Agent  string `json:"agent"`  // Agent identifier (copilot, claude, cursor, etc.)
	Source Source `json:"source"` // How this was captured

	// Result (filled after execution)
	Decision   Decision `json:"decision"`    // allow, deny, warn
	Result     *Result  `json:"result"`      // Execution outcome (nil if pre-execution)
	DenyReason string   `json:"deny_reason"` // If denied, why

	// Policy (Phase 1+)
	PolicyRef string `json:"policy_ref"` // Which policy evaluated this
}

// IsMutation returns true if this action modifies state.
func (a *ActionRequest) IsMutation() bool {
	return a.Category == CategoryMutation
}

// CategoryForType returns the default category for a given action type.
func CategoryForType(t ActionType) Category {
	switch t {
	case ActionReadFile, ActionListDir, ActionUserPrompt:
		return CategoryObservation
	default:
		return CategoryMutation
	}
}
