package port

import (
	"context"

	"github.com/vardotech/sentinel/internal/domain"
)

// HookHandler processes incoming hook events from AI agents.
type HookHandler interface {
	// HandlePreToolUse processes a PreToolUse hook and returns an allow/deny decision.
	// Must respond within 5ms P99 — the agent is blocked waiting.
	HandlePreToolUse(ctx context.Context, event domain.HookEvent) (domain.HookResponse, error)

	// HandlePostToolUse records the result of a completed tool call.
	HandlePostToolUse(ctx context.Context, event domain.HookEvent) error

	// HandleSessionStart creates a new session from an agent lifecycle event.
	HandleSessionStart(ctx context.Context, event domain.HookEvent) error

	// HandleSessionEnd finalizes a session.
	HandleSessionEnd(ctx context.Context, event domain.HookEvent) error
}
