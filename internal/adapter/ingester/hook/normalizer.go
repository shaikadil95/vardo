package hook

import (
	"context"
	"strings"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
)

// Normalizer converts agent hook payloads (Claude Code, Copilot CLI)
// into normalized ActionRequests. It implements port.Ingester.
type Normalizer struct{}

// New creates a new hook Normalizer.
func New() *Normalizer { return &Normalizer{} }

// Ingest processes a HookPayloadInput and returns a single ActionRequest.
// Returns nil, nil for non-hook input types (graceful skip).
func (n *Normalizer) Ingest(ctx context.Context, raw domain.RawInput) ([]domain.ActionRequest, error) {
	var event domain.HookEvent

	switch input := raw.(type) {
	case domain.HookPayloadInput:
		event = input.Event
	case *domain.HookPayloadInput:
		event = input.Event
	default:
		return nil, nil
	}

	action := n.normalize(event)
	return []domain.ActionRequest{action}, nil
}

// normalize converts a HookEvent into an ActionRequest.
func (n *Normalizer) normalize(event domain.HookEvent) domain.ActionRequest {
	actionType := mapToolName(event.ToolName)
	target := extractTarget(event.ToolName, event.ToolInput)

	ts := event.Timestamp
	if ts.IsZero() {
		ts = time.Now()
	}

	action := domain.ActionRequest{
		ID:         domain.NewID(),
		SessionID:  event.SessionID,
		Timestamp:  ts,
		ActionType: actionType,
		Category:   domain.CategoryForType(actionType),
		Target:     target,
		Parameters: event.ToolInput,
		Agent:      event.AgentType,
		Source:     domain.SourceHook,
	}

	// PostToolUse events carry a result.
	if event.HookType == domain.HookPostToolUse && event.ToolOutput != nil {
		action.Result = buildResult(event)
	}

	return action
}

// toolMapping holds the ActionType and target keys for a known tool name.
type toolMapping struct {
	actionType domain.ActionType
	targetKeys []string // keys to try in tool_input, in order
}

// canonicalTools maps lowercased tool names to their ActionType and target-extraction keys.
var canonicalTools = map[string]toolMapping{
	// Claude Code tools (PascalCase, lowered here)
	"bash":     {domain.ActionRunCommand, []string{"command"}},
	"write":    {domain.ActionWriteFile, []string{"file_path", "filePath"}},
	"edit":     {domain.ActionEditFile, []string{"file_path", "filePath"}},
	"read":     {domain.ActionReadFile, []string{"file_path", "filePath"}},
	"glob":     {domain.ActionListDir, []string{"pattern"}},
	"grep":     {domain.ActionReadFile, []string{"pattern"}},
	"webfetch": {domain.ActionFetchURL, []string{"url"}},
	"agent":    {domain.ActionRunCommand, []string{"prompt"}},

	// Copilot CLI tools (lowercase variants)
	"powershell":    {domain.ActionRunCommand, []string{"command"}},
	"create":        {domain.ActionWriteFile, []string{"filePath", "file_path", "path"}},
	"view":          {domain.ActionReadFile, []string{"filePath", "file_path", "path"}},
	"web_fetch":     {domain.ActionFetchURL, []string{"url"}},
	"task":          {domain.ActionRunCommand, []string{"prompt"}},
	"ask_user":      {domain.ActionReadFile, nil}, // fixed target "user_prompt"
	"report_intent": {domain.ActionRunCommand, []string{"message", "description", "intent", "content"}},
}

// mapToolName resolves the ActionType for a given tool name.
// Handles MCP tools (mcp__<server>__<tool>) by extracting the tool part.
func mapToolName(toolName string) domain.ActionType {
	name := normalizeToolName(toolName)

	if m, ok := canonicalTools[name]; ok {
		return m.actionType
	}

	// Default unknown tools to run_command.
	return domain.ActionRunCommand
}

// extractTarget pulls the relevant target string from tool_input.
func extractTarget(toolName string, input map[string]any) string {
	name := normalizeToolName(toolName)

	// ask_user has a fixed target.
	if name == "ask_user" {
		return "user_prompt"
	}

	if m, ok := canonicalTools[name]; ok && len(m.targetKeys) > 0 {
		if t := getString(input, m.targetKeys...); t != "" {
			return truncate(t, 512)
		}
	}

	// Fallback: try common keys across both Claude Code and Copilot CLI.
	if t := getString(input, "command", "file_path", "filePath", "path", "url", "pattern", "prompt", "description", "intent", "message", "content", "input"); t != "" {
		return truncate(t, 512)
	}

	return toolName
}

// normalizeToolName lowercases the name and strips MCP prefixes.
func normalizeToolName(name string) string {
	lower := strings.ToLower(name)

	// MCP tools: mcp__<server>__<tool> → extract <tool>
	if strings.HasPrefix(lower, "mcp__") {
		parts := strings.SplitN(lower, "__", 3)
		if len(parts) == 3 {
			return parts[2]
		}
	}

	return lower
}

// buildResult converts PostToolUse event data into a Result.
// Handles both Claude Code (output/stdout/error/stderr keys) and
// Copilot CLI (resultType/textResultForLlm keys) output shapes.
func buildResult(event domain.HookEvent) *domain.Result {
	r := &domain.Result{
		DurationMs: event.DurationMs,
		Metadata:   event.ToolOutput,
	}

	// Copilot CLI: resultType is "success", "failure", or "denied".
	if rt := getString(event.ToolOutput, "resultType"); rt != "" {
		switch rt {
		case "success":
			r.Status = "success"
		case "denied":
			r.Status = "denied"
		default:
			r.Status = "error"
		}
		if out := getString(event.ToolOutput, "textResultForLlm"); out != "" {
			r.Output = truncate(out, 2048)
		}
		return r
	}

	// Claude Code: error keys take priority over output keys.
	if errMsg := getString(event.ToolOutput, "error", "stderr"); errMsg != "" {
		r.Status = "error"
		r.Error = truncate(errMsg, 1024)
	} else {
		r.Status = "success"
	}

	if out := getString(event.ToolOutput, "output", "stdout", "result"); out != "" {
		r.Output = truncate(out, 2048)
	}

	return r
}

// getString returns the first string value found for the given keys in the map.
func getString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok {
				return s
			}
		}
	}
	return ""
}

// truncate shortens a string to maxLen bytes, appending "…" if truncated.
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	const ellipsis = "..."
	return s[:maxLen-len(ellipsis)] + ellipsis
}
