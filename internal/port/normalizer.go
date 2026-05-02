package port

import (
	"context"

	"github.com/vardotech/sentinel/internal/domain"
)

// Normalizer enriches an ActionRequest with classification data.
// It fills in Category, RiskClass, and agent detection based on
// the action's type, target, and parameters.
type Normalizer interface {
	// Normalize enriches the given ActionRequest in-place.
	// It sets Category and RiskClass if not already set.
	Normalize(ctx context.Context, req *domain.ActionRequest) error
}
