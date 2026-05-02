package port

import (
	"context"

	"github.com/vardotech/sentinel/internal/domain"
)

// Ingester converts raw input data into normalized ActionRequests.
// Each implementation handles one specific input source.
//
// Implementations:
//   - gitdiff: parses `git diff` text output
//   - lockfile: parses npm/yarn lockfile diffs
//   - shellhist: parses zsh/bash history
//   - hook: normalizes agent hook payloads
type Ingester interface {
	// Ingest processes raw input and returns zero or more ActionRequests.
	// Implementations should be tolerant of malformed input — return partial
	// results rather than failing entirely.
	Ingest(ctx context.Context, raw domain.RawInput) ([]domain.ActionRequest, error)
}
