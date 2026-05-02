package domain

import "time"

// HookEvent represents an incoming hook payload from an AI agent.
type HookEvent struct {
	HookType   string         `json:"hook_type"`   // PreToolUse, PostToolUse, SessionStart, etc.
	ToolName   string         `json:"tool_name"`   // Bash, Edit, Write, mcp__sentinel__*, etc.
	ToolInput  map[string]any `json:"tool_input"`  // Tool-specific arguments
	ToolOutput map[string]any `json:"tool_output"` // Only in PostToolUse
	SessionID  string         `json:"session_id"`
	AgentID    string         `json:"agent_id"`
	Timestamp  time.Time      `json:"timestamp"`
}

// HookResponse is the response sent back to the agent's hook system.
// The JSON format must exactly match what Claude Code expects.
type HookResponse struct {
	Decision     Decision       `json:"decision"`               // "allow" or "deny"
	Reason       string         `json:"reason,omitempty"`       // Why denied
	Suggestion   string         `json:"suggestion,omitempty"`   // What to do instead
	UpdatedInput map[string]any `json:"updatedInput,omitempty"` // Rewrite tool args (optional)
}

// PolicyDecision is the internal result from policy evaluation.
type PolicyDecision struct {
	Decision   Decision
	Reason     string
	Suggestion string
	PolicyRef  string // Which policy/rule triggered this decision
}
