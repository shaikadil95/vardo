package port

import (
	"context"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
)

// CapsuleStore manages persistent storage of context capsules.
type CapsuleStore interface {
	SaveCapsule(ctx context.Context, c domain.Capsule) error
	GetCapsule(ctx context.Context, id string) (domain.Capsule, error)
	FindCapsules(ctx context.Context, filter domain.CapsuleFilter) ([]domain.Capsule, error)
	DeleteCapsule(ctx context.Context, id string) error
	PruneCapsulesBefore(ctx context.Context, before time.Time) (int, error)
}

// SimilarityEvaluator computes a [0.0, 1.0] similarity score between a current
// SurroundingContextInfo and a candidate capsule's SCI. Callers compare the
// returned score against a threshold to decide whether to activate the capsule.
type SimilarityEvaluator interface {
	Score(current, candidate domain.SurroundingContextInfo) float64
}
