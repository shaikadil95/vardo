package bbolt

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
	bolt "go.etcd.io/bbolt"
)

// SaveCapsule stores a capsule in the capsules bucket. Overwrites if ID exists.
func (s *Store) SaveCapsule(_ context.Context, c domain.Capsule) error {
	data, err := json.Marshal(c)
	if err != nil {
		return fmt.Errorf("marshal capsule: %w", err)
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketCapsules)
		return b.Put([]byte(c.ID), data)
	})
}

// GetCapsule retrieves a capsule by ID. Returns domain.ErrCapsuleNotFound if missing.
func (s *Store) GetCapsule(_ context.Context, id string) (domain.Capsule, error) {
	var c domain.Capsule
	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketCapsules)
		data := b.Get([]byte(id))
		if data == nil {
			return domain.ErrCapsuleNotFound
		}
		buf := make([]byte, len(data))
		copy(buf, data)
		return json.Unmarshal(buf, &c)
	})
	return c, err
}

// FindCapsules returns capsules matching the filter, newest first.
func (s *Store) FindCapsules(_ context.Context, filter domain.CapsuleFilter) ([]domain.Capsule, error) {
	var capsules []domain.Capsule
	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketCapsules)
		cur := b.Cursor()
		for k, v := cur.First(); k != nil; k, v = cur.Next() {
			var c domain.Capsule
			buf := make([]byte, len(v))
			copy(buf, v)
			if err := json.Unmarshal(buf, &c); err != nil {
				continue // skip corrupted entries
			}
			if !matchesCapsuleFilter(c, filter) {
				continue
			}
			capsules = append(capsules, c)
		}
		return nil
	})

	sort.Slice(capsules, func(i, j int) bool {
		return capsules[i].CreatedAt.After(capsules[j].CreatedAt)
	})
	if filter.Limit > 0 && len(capsules) > filter.Limit {
		capsules = capsules[:filter.Limit]
	}
	return capsules, err
}

// DeleteCapsule removes a capsule by ID.
func (s *Store) DeleteCapsule(_ context.Context, id string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketCapsules)
		if b.Get([]byte(id)) == nil {
			return domain.ErrCapsuleNotFound
		}
		return b.Delete([]byte(id))
	})
}

// PruneCapsulesBefore deletes all capsules created before the given time.
func (s *Store) PruneCapsulesBefore(_ context.Context, before time.Time) (int, error) {
	var pruned int
	err := s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketCapsules)
		cur := b.Cursor()
		var toDelete [][]byte
		for k, v := cur.First(); k != nil; k, v = cur.Next() {
			var c domain.Capsule
			if err := json.Unmarshal(v, &c); err != nil {
				continue
			}
			if c.CreatedAt.Before(before) {
				toDelete = append(toDelete, append([]byte{}, k...))
			}
		}
		for _, key := range toDelete {
			if err := b.Delete(key); err != nil {
				return err
			}
			pruned++
		}
		return nil
	})
	return pruned, err
}

func matchesCapsuleFilter(c domain.Capsule, f domain.CapsuleFilter) bool {
	if f.Branch != "" && c.SCI.Branch != f.Branch {
		return false
	}
	if f.Project != "" && c.SCI.Project != f.Project {
		return false
	}
	if f.Agent != "" && c.SCI.Agent != f.Agent {
		return false
	}
	return true
}
