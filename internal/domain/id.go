package domain

import (
	"crypto/rand"
	"io"
	"sync"
	"time"

	"github.com/oklog/ulid/v2"
)

var (
	entropyMu sync.Mutex
	entropy   io.Reader
)

func init() {
	entropy = ulid.Monotonic(rand.Reader, 0)
}

// NewID generates a new time-sortable ULID string.
// Thread-safe via mutex-protected monotonic entropy.
func NewID() string {
	entropyMu.Lock()
	defer entropyMu.Unlock()
	id, err := ulid.New(ulid.Timestamp(time.Now()), entropy)
	if err != nil {
		// Fallback: if entropy is exhausted, reset it
		entropy = ulid.Monotonic(rand.Reader, 0)
		id, _ = ulid.New(ulid.Timestamp(time.Now()), entropy)
	}
	return id.String()
}

// NewIDFromTime generates a ULID for a specific timestamp.
// Useful for testing and for creating IDs from historical data.
func NewIDFromTime(t time.Time) string {
	entropyMu.Lock()
	defer entropyMu.Unlock()
	id, err := ulid.New(ulid.Timestamp(t), entropy)
	if err != nil {
		entropy = ulid.Monotonic(rand.Reader, 0)
		id, _ = ulid.New(ulid.Timestamp(t), entropy)
	}
	return id.String()
}
