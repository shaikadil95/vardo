package port

import (
	"context"
	"errors"

	"github.com/vardotech/sentinel/internal/domain"
)

// ErrInputNotSupported is returned by an Ingester when the RawInput type is
// not one it handles. Callers use errors.Is to distinguish this expected
// skip from a genuine processing failure.
var ErrInputNotSupported = errors.New("input type not supported")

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
	// Return ErrInputNotSupported (wrapped) when the input type is not handled.
	Ingest(ctx context.Context, raw domain.RawInput) ([]domain.ActionRequest, error)
}
