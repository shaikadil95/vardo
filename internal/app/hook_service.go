package app

import (
	"context"
	"fmt"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/port"

	hookIngester "github.com/vardotech/sentinel/internal/adapter/ingester/hook"
)

// HookService implements port.HookHandler, orchestrating the full hook
// processing pipeline: normalize → classify → evaluate → record.
type HookService struct {
	store      port.SessionStore
	normalizer port.Normalizer
	policy     port.PolicyEvaluator
	ingester   *hookIngester.Normalizer
	capsuleSvc *CapsuleService // optional; nil disables capsule creation on session end
}

// NewHookService creates a HookService with the given dependencies.
// Pass nil for capsuleSvc to disable automatic capsule creation.
func NewHookService(
	store port.SessionStore,
	normalizer port.Normalizer,
	policy port.PolicyEvaluator,
	ingester *hookIngester.Normalizer,
	capsuleSvc *CapsuleService,
) *HookService {
	return &HookService{
		store:      store,
		normalizer: normalizer,
		policy:     policy,
		ingester:   ingester,
		capsuleSvc: capsuleSvc,
	}
}

// HandlePreToolUse processes a PreToolUse hook and returns an allow/deny decision.
// On any internal error, it returns allow (graceful degradation) so the agent is never
// blocked by SentinelOS failures.
func (h *HookService) HandlePreToolUse(ctx context.Context, event domain.HookEvent) (domain.HookResponse, error) {
	// 1. Convert event to ActionRequest via hook ingester
	actions, err := h.ingester.Ingest(ctx, domain.HookPayloadInput{Event: event})
	if err != nil || len(actions) == 0 {
		return domain.HookResponse{Decision: domain.DecisionAllow}, nil
	}
	action := actions[0]

	// 2. Classify risk
	if h.normalizer != nil {
		_ = h.normalizer.Normalize(ctx, &action)
	}

	// 3. Evaluate policy
	if h.policy != nil {
		decision, err := h.policy.Evaluate(ctx, action)
		if err != nil {
			return domain.HookResponse{Decision: domain.DecisionAllow}, nil
		}
		if decision.Decision == domain.DecisionDeny {
			return domain.HookResponse{
				Decision:   domain.DecisionDeny,
				Reason:     decision.Reason,
				Suggestion: decision.Suggestion,
			}, nil
		}
	}

	// 4. Allow (recording happens async in PostToolUse)
	return domain.HookResponse{Decision: domain.DecisionAllow}, nil
}

// HandlePostToolUse records the result of a completed tool call.
func (h *HookService) HandlePostToolUse(ctx context.Context, event domain.HookEvent) error {
	// 1. Convert to ActionRequest
	actions, err := h.ingester.Ingest(ctx, domain.HookPayloadInput{Event: event})
	if err != nil || len(actions) == 0 {
		return nil
	}
	action := actions[0]

	// 2. Normalize
	if h.normalizer != nil {
		_ = h.normalizer.Normalize(ctx, &action)
	}

	// 3. Resolve session ID
	sessionID := event.SessionID
	if sessionID == "" {
		activeID, err := h.store.GetActiveSession(ctx)
		if err != nil || activeID == "" {
			return nil
		}
		sessionID = activeID
	}
	action.SessionID = sessionID

	// 4. If the session was previously ended (e.g. Copilot CLI resumed without
	// firing sessionStart again), reopen it so it shows as active in history.
	if sess, err := h.store.GetSession(ctx, sessionID); err == nil && sess.EndedAt != nil {
		if reopenErr := h.store.ReopenSession(ctx, sessionID); reopenErr == nil {
			_ = h.store.SetActiveSession(ctx, sessionID)
		}
	}

	// 5. Record to store
	return h.store.RecordAction(ctx, sessionID, action)
}

// HandleSessionStart creates a new session and marks it active.
// If the session ID already exists (e.g. claude --resume or Copilot CLI resume
// with same PPID-scoped ID), the existing session is reopened instead.
func (h *HookService) HandleSessionStart(ctx context.Context, event domain.HookEvent) error {
	session := domain.Session{
		ID:         domain.NewID(),
		StartedAt:  time.Now(),
		Agent:      event.AgentType,
		Project:    event.CWD,
		Branch:     detectBranch(event.CWD),
		Checkpoint: getGitHEAD(event.CWD),
	}
	if event.SessionID != "" {
		session.ID = event.SessionID
	}

	// Session already exists — reopen if ended, then mark active.
	if existing, err := h.store.GetSession(ctx, session.ID); err == nil {
		if existing.EndedAt != nil {
			if err := h.store.ReopenSession(ctx, session.ID); err != nil {
				return fmt.Errorf("reopening session: %w", err)
			}
		}
		return h.store.SetActiveSession(ctx, session.ID)
	}

	if err := h.store.CreateSession(ctx, session); err != nil {
		return fmt.Errorf("creating session: %w", err)
	}
	return h.store.SetActiveSession(ctx, session.ID)
}

// HandleSessionEnd ends a session and clears the active marker.
func (h *HookService) HandleSessionEnd(ctx context.Context, event domain.HookEvent) error {
	sessionID := event.SessionID
	if sessionID == "" {
		activeID, err := h.store.GetActiveSession(ctx)
		if err != nil || activeID == "" {
			return nil
		}
		sessionID = activeID
	}

	if err := h.store.EndSession(ctx, sessionID); err != nil {
		return fmt.Errorf("ending session: %w", err)
	}
	_ = h.store.ClearActiveSession(ctx)

	// Async capsule creation — non-blocking, fail-silent.
	// context.Background() is used because the request context will be cancelled
	// after this handler returns.
	if h.capsuleSvc != nil {
		capturedID := sessionID
		capturedTranscript := event.TranscriptPath
		go func() {
			_, _ = h.capsuleSvc.CreateFromSession(context.Background(), capturedID, capturedTranscript)
		}()
	}

	return nil
}
