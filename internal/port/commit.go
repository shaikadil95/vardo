package port

import (
	"context"

	"github.com/vardotech/sentinel/internal/domain"
)

// CommitMessageGenerator creates structured commit messages from session data.
type CommitMessageGenerator interface {
	// Generate produces a Conventional Commits formatted message from session data.
	Generate(ctx context.Context, session domain.Session, actions []domain.ActionRequest) (domain.CommitMessage, error)
}
