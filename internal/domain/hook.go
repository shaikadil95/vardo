package domain

import "time"

// Hook event name constants.
const (
	HookPreToolUse   = "PreToolUse"
	HookPostToolUse  = "PostToolUse"
	HookSessionStart = "SessionStart"
	HookSessionEnd   = "SessionEnd"
)

// Agent type constants identify the source AI agent.
const (
	AgentClaudeCode = "claude"
	AgentCopilotCLI = "copilot"
	AgentVSCode     = "vscode"
	AgentCursor     = "cursor"
	AgentUnknown    = "unknown"
)

// HookEvent is the agent-agnostic internal representation of an incoming
// hook payload. Adapters for Claude Code (snake_case) and Copilot CLI
// (camelCase) normalize their wire formats into this canonical struct.
type HookEvent struct {
	// Event classification
	HookType  string `json:"hook_type"`  // PreToolUse, PostToolUse, SessionStart, SessionEnd
	AgentType string `json:"agent_type"` // claude, copilot, vscode, cursor, unknown

	// Tool information
	ToolName   string         `json:"tool_name"`   // Bash, Edit, Write, mcp__sentinel__*, etc.
	ToolInput  map[string]any `json:"tool_input"`  // Tool-specific arguments
	ToolOutput map[string]any `json:"tool_output"` // Only in PostToolUse

	// Session context
	SessionID string    `json:"session_id"`
	AgentID   string    `json:"agent_id"`
	Timestamp time.Time `json:"timestamp"`

	// Claude Code specific fields (populated when AgentType == AgentClaudeCode)
	ToolUseID      string `json:"tool_use_id,omitempty"`
	CWD            string `json:"cwd,omitempty"`
	PermissionMode string `json:"permission_mode,omitempty"`
	TranscriptPath string `json:"transcript_path,omitempty"`
	DurationMs     int64  `json:"duration_ms,omitempty"`
}

// HookResponse is the canonical internal response from policy evaluation.
// Adapters convert this to the agent-specific wire format using
// ToClaudeCode() or ToCopilotCLI().
type HookResponse struct {
	Decision     Decision       `json:"decision"`               // "allow" or "deny"
	Reason       string         `json:"reason,omitempty"`       // Why denied
	Suggestion   string         `json:"suggestion,omitempty"`   // What to do instead
	UpdatedInput map[string]any `json:"updatedInput,omitempty"` // Rewrite tool args (optional)
}

// ToClaudeCode converts the canonical response to the Claude Code hook
// protocol format. eventName should be the originating HookEvent.HookType.
func (r HookResponse) ToClaudeCode(eventName string) ClaudeCodeResponse {
	cont := r.Decision == DecisionAllow
	resp := ClaudeCodeResponse{
		Continue: &cont,
	}

	if !cont {
		resp.StopReason = r.Reason
	}

	output := HookSpecificOutput{
		HookEventName: eventName,
	}

	switch r.Decision {
	case DecisionAllow:
		output.PermissionDecision = "allow"
	case DecisionDeny:
		output.PermissionDecision = "deny"
	default:
		output.PermissionDecision = string(r.Decision)
	}

	if r.Reason != "" {
		output.PermissionDecisionReason = r.Reason
	}
	if r.UpdatedInput != nil {
		output.UpdatedInput = r.UpdatedInput
	}
	if r.Suggestion != "" {
		output.AdditionalContext = r.Suggestion
	}

	resp.HookSpecificOutput = &output
	return resp
}

// ToCopilotCLI converts the canonical response to the Copilot CLI
// hook protocol format.
func (r HookResponse) ToCopilotCLI() CopilotCLIResponse {
	resp := CopilotCLIResponse{}

	switch r.Decision {
	case DecisionAllow:
		resp.PermissionDecision = "allow"
	case DecisionDeny:
		resp.PermissionDecision = "deny"
	default:
		resp.PermissionDecision = string(r.Decision)
	}

	if r.Reason != "" {
		resp.PermissionDecisionReason = r.Reason
	}
	if r.UpdatedInput != nil {
		resp.ModifiedArgs = r.UpdatedInput
	}

	return resp
}

// ClaudeCodeResponse matches the exact JSON format Claude Code expects
// from hook endpoints.
type ClaudeCodeResponse struct {
	HookSpecificOutput *HookSpecificOutput `json:"hookSpecificOutput,omitempty"`
	Continue           *bool               `json:"continue,omitempty"`
	StopReason         string              `json:"stopReason,omitempty"`
}

// HookSpecificOutput carries the permission decision and optional
// modifications inside a ClaudeCodeResponse.
type HookSpecificOutput struct {
	HookEventName            string         `json:"hookEventName"`
	PermissionDecision       string         `json:"permissionDecision,omitempty"`
	PermissionDecisionReason string         `json:"permissionDecisionReason,omitempty"`
	UpdatedInput             map[string]any `json:"updatedInput,omitempty"`
	AdditionalContext        string         `json:"additionalContext,omitempty"`
}

// CopilotCLIResponse matches the JSON format the Copilot CLI expects
// from hook endpoints.
type CopilotCLIResponse struct {
	PermissionDecision       string         `json:"permissionDecision,omitempty"`
	PermissionDecisionReason string         `json:"permissionDecisionReason,omitempty"`
	ModifiedArgs             map[string]any `json:"modifiedArgs,omitempty"`
}

// PolicyDecision is the internal result from policy evaluation.
type PolicyDecision struct {
	Decision   Decision
	Reason     string
	Suggestion string
	PolicyRef  string // Which policy/rule triggered this decision
}
