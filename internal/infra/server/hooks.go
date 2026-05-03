package server

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
)

// handlePreToolUse processes PreToolUse hook events from AI agents.
// It detects the agent type, delegates to the HookHandler, and returns
// the response in the agent-specific wire format.
// Always returns HTTP 200 — non-2xx is treated as an error by agents.
func (s *Server) handlePreToolUse(w http.ResponseWriter, r *http.Request) {
	event, agentType, err := s.decodeHookEvent(r)
	if err != nil {
		log.Printf("[HOOK] pre-tool-use: decode error: %v", err)
		writeJSON(w, http.StatusOK, map[string]string{
			"status": "error",
			"error":  err.Error(),
		})
		return
	}

	event.HookType = domain.HookPreToolUse
	event.AgentType = agentType

	resp, err := s.handler.HandlePreToolUse(r.Context(), event)
	if err != nil {
		log.Printf("[HOOK] pre-tool-use: handler error: %v", err)
		// Return a permissive allow on error so the agent isn't blocked.
		resp = domain.HookResponse{Decision: domain.DecisionAllow, Reason: "handler error: " + err.Error()}
	}

	// Broadcast decision to SSE subscribers.
	s.broadcastEvent("hook.decision", map[string]any{
		"hook":     "pre_tool_use",
		"tool":     event.ToolName,
		"decision": resp.Decision,
	})

	s.writeAgentResponse(w, agentType, resp, event.HookType)
}

// handlePostToolUse records completed tool calls. Always returns 200.
func (s *Server) handlePostToolUse(w http.ResponseWriter, r *http.Request) {
	event, agentType, err := s.decodeHookEvent(r)
	if err != nil {
		log.Printf("[HOOK] post-tool-use: decode error: %v", err)
		writeJSON(w, http.StatusOK, map[string]string{
			"status": "error",
			"error":  err.Error(),
		})
		return
	}

	event.HookType = domain.HookPostToolUse
	event.AgentType = agentType

	if err := s.handler.HandlePostToolUse(r.Context(), event); err != nil {
		log.Printf("[HOOK] post-tool-use: handler error: %v", err)
	}

	// Broadcast recorded action to SSE subscribers.
	s.broadcastEvent("action.recorded", map[string]any{
		"session_id": event.SessionID,
		"tool":       event.ToolName,
		"agent":      agentType,
	})

	writeJSON(w, http.StatusOK, map[string]string{"status": "recorded"})
}

// handleSessionStart records a new agent session. Always returns 200.
func (s *Server) handleSessionStart(w http.ResponseWriter, r *http.Request) {
	event, agentType, err := s.decodeHookEvent(r)
	if err != nil {
		log.Printf("[HOOK] session-start: decode error: %v", err)
		writeJSON(w, http.StatusOK, map[string]string{
			"status": "error",
			"error":  err.Error(),
		})
		return
	}

	event.HookType = domain.HookSessionStart
	event.AgentType = agentType

	if err := s.handler.HandleSessionStart(r.Context(), event); err != nil {
		log.Printf("[HOOK] session-start: handler error: %v", err)
	}

	s.broadcastEvent("session.started", map[string]any{
		"session_id": event.SessionID,
		"agent":      agentType,
	})

	writeJSON(w, http.StatusOK, map[string]string{"status": "recorded"})
}

// handleSessionEnd finalizes an agent session. Always returns 200.
func (s *Server) handleSessionEnd(w http.ResponseWriter, r *http.Request) {
	event, agentType, err := s.decodeHookEvent(r)
	if err != nil {
		log.Printf("[HOOK] session-end: decode error: %v", err)
		writeJSON(w, http.StatusOK, map[string]string{
			"status": "error",
			"error":  err.Error(),
		})
		return
	}

	event.HookType = domain.HookSessionEnd
	event.AgentType = agentType

	if err := s.handler.HandleSessionEnd(r.Context(), event); err != nil {
		log.Printf("[HOOK] session-end: handler error: %v", err)
	}

	s.broadcastEvent("session.ended", map[string]any{
		"session_id": event.SessionID,
		"agent":      agentType,
	})

	writeJSON(w, http.StatusOK, map[string]string{"status": "recorded"})
}

// broadcastEvent sends a typed event to all SSE subscribers (non-blocking).
func (s *Server) broadcastEvent(eventType string, payload map[string]any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	s.EventBroker.Broadcast(SSEEvent{
		Type: eventType,
		Data: data,
	})
}

// decodeHookEvent reads the JSON body and auto-detects the agent type.
// Detection heuristic:
//   - "hook_event_name" present → Claude Code
//   - "toolName" (camelCase) present → Copilot CLI
//   - otherwise → unknown
func (s *Server) decodeHookEvent(r *http.Request) (domain.HookEvent, string, error) {
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		return domain.HookEvent{}, domain.AgentUnknown, err
	}

	agentType := detectAgent(raw)

	// Copilot CLI sends timestamp as Unix milliseconds (integer), but
	// time.Time.UnmarshalJSON only accepts RFC 3339 strings. Temporarily remove
	// it before the struct unmarshal; applyCopilotFields re-adds it correctly.
	var savedTimestamp json.RawMessage
	if agentType == domain.AgentCopilotCLI {
		savedTimestamp = raw["timestamp"]
		delete(raw, "timestamp")
	}

	// Re-marshal and decode into the canonical struct.
	fullBody, err := json.Marshal(raw)
	if err != nil {
		return domain.HookEvent{}, agentType, err
	}

	var event domain.HookEvent
	if err := json.Unmarshal(fullBody, &event); err != nil {
		return domain.HookEvent{}, agentType, err
	}

	// Handle Copilot CLI camelCase fields by checking raw keys.
	if agentType == domain.AgentCopilotCLI {
		if savedTimestamp != nil {
			raw["timestamp"] = savedTimestamp
		}
		applyCopilotFields(raw, &event)
	}

	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now()
	}

	return event, agentType, nil
}

// detectAgent inspects raw JSON keys to determine the source agent.
//
// Heuristics:
//   - "hook_event_name" (snake_case) → Claude Code
//   - "toolName" (camelCase) → Copilot CLI tool event
//   - "hookEventName" (camelCase) → Copilot CLI session lifecycle event
//     (session-start/end payloads don't carry toolName)
func detectAgent(raw map[string]json.RawMessage) string {
	if _, ok := raw["hook_event_name"]; ok {
		return domain.AgentClaudeCode
	}
	if _, ok := raw["toolName"]; ok {
		return domain.AgentCopilotCLI
	}
	if _, ok := raw["hookEventName"]; ok {
		return domain.AgentCopilotCLI
	}
	return domain.AgentUnknown
}

// applyCopilotFields maps camelCase Copilot CLI fields to the canonical HookEvent.
//
// Key differences from Claude Code wire format:
//   - toolArgs is a JSON-encoded string, not an object
//   - toolResult is an object with resultType/textResultForLlm keys
//   - timestamp is Unix milliseconds (int64), not an ISO-8601 string
//   - session_id is provided via the generated $PPID-scoped script mechanism
func applyCopilotFields(raw map[string]json.RawMessage, event *domain.HookEvent) {
	if v, ok := raw["toolName"]; ok {
		var s string
		if json.Unmarshal(v, &s) == nil {
			event.ToolName = s
		}
	}

	// toolArgs is a JSON-encoded string in Copilot CLI payloads, not an object.
	if v, ok := raw["toolArgs"]; ok {
		var argsStr string
		if json.Unmarshal(v, &argsStr) == nil {
			var m map[string]any
			if json.Unmarshal([]byte(argsStr), &m) == nil {
				event.ToolInput = m
			}
		}
	}

	// toolResult carries execution outcome in PostToolUse events.
	if v, ok := raw["toolResult"]; ok {
		var result map[string]any
		if json.Unmarshal(v, &result) == nil {
			event.ToolOutput = result
		}
	}

	// timestamp is Unix milliseconds as an integer.
	if v, ok := raw["timestamp"]; ok {
		var ms int64
		if json.Unmarshal(v, &ms) == nil && ms > 0 {
			event.Timestamp = time.UnixMilli(ms)
		}
	}

	if v, ok := raw["sessionId"]; ok {
		var s string
		if json.Unmarshal(v, &s) == nil {
			event.SessionID = s
		}
	}
	if v, ok := raw["agentId"]; ok {
		var s string
		if json.Unmarshal(v, &s) == nil {
			event.AgentID = s
		}
	}
}

// writeAgentResponse converts the canonical HookResponse to the
// agent-specific wire format and writes it as JSON.
func (s *Server) writeAgentResponse(w http.ResponseWriter, agentType string, resp domain.HookResponse, hookType string) {
	switch agentType {
	case domain.AgentClaudeCode:
		writeJSON(w, http.StatusOK, resp.ToClaudeCode(hookType))
	case domain.AgentCopilotCLI:
		writeJSON(w, http.StatusOK, resp.ToCopilotCLI())
	default:
		// Generic format for unknown agents.
		writeJSON(w, http.StatusOK, resp.ToClaudeCode(hookType))
	}
}
