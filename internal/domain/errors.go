package domain

import "errors"

// Sentinel domain errors. Use errors.Is() for comparison.
var (
	ErrSessionNotFound = errors.New("session not found")
	ErrSessionActive   = errors.New("session is still active")
	ErrSessionClosed   = errors.New("session is already closed")
	ErrNoActiveSession = errors.New("no active session")
	ErrActionInvalid   = errors.New("action request is invalid")
	ErrInvalidInput    = errors.New("invalid input")
	ErrStoreLocked     = errors.New("store is locked by another process")
	ErrStoreCorrupted  = errors.New("store data is corrupted")
)
