package noop

import (
	"context"

	"github.com/vardotech/sentinel/internal/domain"
)

// Evaluator is a no-op PolicyEvaluator that always allows actions.
// Used in Phase 3 (observe-only mode). Replace with rule-based or OPA/Rego engine later.
type Evaluator struct{}

// New creates a new no-op Evaluator.
func New() *Evaluator { return &Evaluator{} }

// Evaluate always returns an allow decision.
func (e *Evaluator) Evaluate(_ context.Context, _ domain.ActionRequest) (domain.PolicyDecision, error) {
	return domain.PolicyDecision{
		Decision:  domain.DecisionAllow,
		PolicyRef: "noop/always-allow",
	}, nil
}
