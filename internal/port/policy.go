package port

import (
	"context"

	"github.com/vardotech/sentinel/internal/domain"
)

// PolicyEvaluator decides whether an action should be allowed, denied, or warned.
// Phase 0 uses a no-op evaluator (always allow). Phase 1+ uses rule-based or OPA/Rego.
type PolicyEvaluator interface {
	// Evaluate runs the active policy against an ActionRequest.
	Evaluate(ctx context.Context, req domain.ActionRequest) (domain.PolicyDecision, error)
}
