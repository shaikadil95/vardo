// Package bbolt implements the SessionStore interface using bbolt (etcd's BoltDB fork).
//
// Bucket structure:
//
//	sessions/           → Session JSON keyed by session ID
//	actions/<session_id>/ → ActionRequest JSON keyed by ULID (time-ordered)
//	config/             → Runtime state (active_session, daemon_pid)
package bbolt

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
	bolt "go.etcd.io/bbolt"
	berrors "go.etcd.io/bbolt/errors"
)

var (
	bucketSessions   = []byte("sessions")
	bucketActions    = []byte("actions")
	bucketConfig     = []byte("config")
	keyActiveSession = []byte("active_session")
)

// Store implements port.SessionStore backed by bbolt.
type Store struct {
	db *bolt.DB
}

// New opens or creates a bbolt database at the given path.
// Uses a 2-second timeout to detect lock contention from another process.
func New(path string) (*Store, error) {
	db, err := bolt.Open(path, 0600, &bolt.Options{
		Timeout: 2 * time.Second,
	})
	if err != nil {
		if err == berrors.ErrTimeout {
			return nil, fmt.Errorf("%w: %s", domain.ErrStoreLocked, path)
		}
		return nil, fmt.Errorf("open bbolt: %w", err)
	}

	// Create top-level buckets
	err = db.Update(func(tx *bolt.Tx) error {
		for _, name := range [][]byte{bucketSessions, bucketActions, bucketConfig} {
			if _, err := tx.CreateBucketIfNotExists(name); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("init buckets: %w", err)
	}

	return &Store{db: db}, nil
}

// Close closes the underlying bbolt database.
func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) CreateSession(_ context.Context, session domain.Session) error {
	data, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("marshal session: %w", err)
	}

	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketSessions)
		key := []byte(session.ID)

		if existing := b.Get(key); existing != nil {
			return fmt.Errorf("session %s already exists", session.ID)
		}

		if err := b.Put(key, data); err != nil {
			return err
		}

		// Create the actions sub-bucket for this session
		ab := tx.Bucket(bucketActions)
		_, err := ab.CreateBucketIfNotExists(key)
		return err
	})
}

func (s *Store) GetSession(_ context.Context, id string) (domain.Session, error) {
	var session domain.Session

	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketSessions)
		data := b.Get([]byte(id))
		if data == nil {
			return domain.ErrSessionNotFound
		}
		buf := make([]byte, len(data))
		copy(buf, data)
		if err := json.Unmarshal(buf, &session); err != nil {
			return err
		}
		// Compute live stats for active sessions so callers always see
		// current counts (EndSession writes final stats, but in-progress
		// sessions never reach that path).
		if session.EndedAt == nil {
			ab := tx.Bucket(bucketActions)
			if actionBucket := ab.Bucket([]byte(id)); actionBucket != nil {
				session.Stats = computeStats(actionBucket)
			}
		}
		return nil
	})

	return session, err
}

func (s *Store) EndSession(_ context.Context, id string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketSessions)
		data := b.Get([]byte(id))
		if data == nil {
			return domain.ErrSessionNotFound
		}

		var session domain.Session
		buf := make([]byte, len(data))
		copy(buf, data)
		if err := json.Unmarshal(buf, &session); err != nil {
			return fmt.Errorf("unmarshal session: %w", err)
		}

		if session.EndedAt != nil {
			return domain.ErrSessionClosed
		}

		// Compute stats from actions
		ab := tx.Bucket(bucketActions)
		actionBucket := ab.Bucket([]byte(id))
		if actionBucket != nil {
			session.Stats = computeStats(actionBucket)
		}

		now := time.Now().UTC()
		session.EndedAt = &now

		updated, err := json.Marshal(session)
		if err != nil {
			return fmt.Errorf("marshal updated session: %w", err)
		}
		return b.Put([]byte(id), updated)
	})
}

// ReopenSession clears the ended marker, allowing a previously closed session
// to accept new activity (e.g. Copilot CLI resuming without firing sessionStart).
func (s *Store) ReopenSession(_ context.Context, id string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketSessions)
		data := b.Get([]byte(id))
		if data == nil {
			return domain.ErrSessionNotFound
		}

		var session domain.Session
		buf := make([]byte, len(data))
		copy(buf, data)
		if err := json.Unmarshal(buf, &session); err != nil {
			return fmt.Errorf("unmarshal session: %w", err)
		}

		session.EndedAt = nil

		updated, err := json.Marshal(session)
		if err != nil {
			return fmt.Errorf("marshal reopened session: %w", err)
		}
		return b.Put([]byte(id), updated)
	})
}

func (s *Store) ListSessions(_ context.Context, filter domain.SessionFilter) ([]domain.Session, error) {
	var sessions []domain.Session

	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketSessions)
		c := b.Cursor()

		// Collect all matching sessions (can't rely on key order for non-ULID keys).
		for k, v := c.First(); k != nil; k, v = c.Next() {
			var session domain.Session
			buf := make([]byte, len(v))
			copy(buf, v)
			if err := json.Unmarshal(buf, &session); err != nil {
				continue // Skip corrupted entries
			}

			if !matchesFilter(session, filter) {
				continue
			}

			// Compute live stats for active sessions (same as GetSession).
			if session.EndedAt == nil {
				ab := tx.Bucket(bucketActions)
				if actionBucket := ab.Bucket([]byte(session.ID)); actionBucket != nil {
					session.Stats = computeStats(actionBucket)
				}
			}

			sessions = append(sessions, session)
		}
		return nil
	})

	// Sort by StartedAt descending (newest first) — resilient to non-ULID keys.
	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].StartedAt.After(sessions[j].StartedAt)
	})

	// Apply limit after sorting.
	if filter.Limit > 0 && len(sessions) > filter.Limit {
		sessions = sessions[:filter.Limit]
	}

	return sessions, err
}

func (s *Store) DeleteSession(_ context.Context, id string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketSessions)
		if b.Get([]byte(id)) == nil {
			return domain.ErrSessionNotFound
		}
		if err := b.Delete([]byte(id)); err != nil {
			return err
		}

		// Delete actions sub-bucket
		ab := tx.Bucket(bucketActions)
		if ab.Bucket([]byte(id)) != nil {
			return ab.DeleteBucket([]byte(id))
		}
		return nil
	})
}

func (s *Store) RecordAction(_ context.Context, sessionID string, action domain.ActionRequest) error {
	data, err := json.Marshal(action)
	if err != nil {
		return fmt.Errorf("marshal action: %w", err)
	}

	return s.db.Update(func(tx *bolt.Tx) error {
		ab := tx.Bucket(bucketActions)
		actionBucket := ab.Bucket([]byte(sessionID))
		if actionBucket == nil {
			// Session actions bucket doesn't exist — create it
			var err error
			actionBucket, err = ab.CreateBucket([]byte(sessionID))
			if err != nil {
				return fmt.Errorf("create action bucket for session %s: %w", sessionID, err)
			}
		}
		return actionBucket.Put([]byte(action.ID), data)
	})
}

func (s *Store) GetActions(_ context.Context, sessionID string) ([]domain.ActionRequest, error) {
	var actions []domain.ActionRequest

	err := s.db.View(func(tx *bolt.Tx) error {
		ab := tx.Bucket(bucketActions)
		actionBucket := ab.Bucket([]byte(sessionID))
		if actionBucket == nil {
			return nil // No actions recorded yet
		}

		c := actionBucket.Cursor()
		for k, v := c.First(); k != nil; k, v = c.Next() {
			var action domain.ActionRequest
			buf := make([]byte, len(v))
			copy(buf, v)
			if err := json.Unmarshal(buf, &action); err != nil {
				continue // Skip corrupted entries
			}
			actions = append(actions, action)
		}
		return nil
	})

	return actions, err
}

func (s *Store) PruneBefore(_ context.Context, before time.Time) (int, error) {
	var pruned int

	err := s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketSessions)
		ab := tx.Bucket(bucketActions)
		c := b.Cursor()

		var toDelete [][]byte
		for k, v := c.First(); k != nil; k, v = c.Next() {
			var session domain.Session
			if err := json.Unmarshal(v, &session); err != nil {
				continue
			}
			// Only prune ended sessions
			if session.EndedAt != nil && session.EndedAt.Before(before) {
				toDelete = append(toDelete, append([]byte{}, k...))
			}
		}

		for _, key := range toDelete {
			if err := b.Delete(key); err != nil {
				return err
			}
			if ab.Bucket(key) != nil {
				if err := ab.DeleteBucket(key); err != nil {
					return err
				}
			}
			pruned++
		}
		return nil
	})

	return pruned, err
}

// SetActiveSession stores the currently active session ID.
func (s *Store) SetActiveSession(_ context.Context, sessionID string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketConfig)
		return b.Put(keyActiveSession, []byte(sessionID))
	})
}

// GetActiveSession returns the currently active session ID, or empty string if none.
func (s *Store) GetActiveSession(_ context.Context) (string, error) {
	var id string
	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketConfig)
		v := b.Get(keyActiveSession)
		if v != nil {
			id = string(v)
		}
		return nil
	})
	return id, err
}

// ClearActiveSession removes the active session marker.
func (s *Store) ClearActiveSession(_ context.Context) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketConfig)
		return b.Delete(keyActiveSession)
	})
}

// computeStats iterates over a session's actions bucket and computes aggregate stats.
func computeStats(actionBucket *bolt.Bucket) domain.SessionStats {
	var stats domain.SessionStats
	c := actionBucket.Cursor()
	for k, v := c.First(); k != nil; k, v = c.Next() {
		var action domain.ActionRequest
		if err := json.Unmarshal(v, &action); err != nil {
			continue
		}
		stats.TotalActions++
		if action.Category == domain.CategoryMutation {
			stats.Mutations++
		} else {
			stats.Observations++
		}
		switch action.ActionType {
		case domain.ActionInstallPkg:
			stats.PackagesAdded++
		case domain.ActionWriteFile:
			stats.FilesCreated++
		case domain.ActionEditFile:
			stats.FilesModified++
		case domain.ActionDeleteFile:
			stats.FilesDeleted++
		case domain.ActionRunCommand, domain.ActionRunScript:
			stats.CommandsRun++
		}
		if action.Decision == domain.DecisionDeny {
			stats.Denials++
		}
		if action.Decision == domain.DecisionWarn {
			stats.Warnings++
		}
		if action.Source == domain.SourceHook {
			stats.HooksCaptured++
		}
	}
	return stats
}

// matchesFilter checks if a session matches the given filter criteria.
func matchesFilter(session domain.Session, filter domain.SessionFilter) bool {
	if filter.Agent != "" && session.Agent != filter.Agent {
		return false
	}
	if filter.Project != "" && session.Project != filter.Project {
		return false
	}
	if filter.Branch != "" && session.Branch != filter.Branch {
		return false
	}
	if filter.Since != nil && session.StartedAt.Before(*filter.Since) {
		return false
	}
	if filter.Before != nil && session.StartedAt.After(*filter.Before) {
		return false
	}
	return true
}
