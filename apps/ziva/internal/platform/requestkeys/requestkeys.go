// Package requestkeys lets a client repeat a change whose answer was lost,
// without making it twice. The client names the change with a request key, and
// the key is stored in the same transaction as the change. See ADR 0014, and
// "Request keys" in docs/architecture.md for how to add a keyed operation.
//
// Every module's use cases may import it, so it knows no module and does no I/O.
package requestkeys

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// KeptFor is how long a key is remembered. A repeat after that is a new change.
const KeptFor = 30 * 24 * time.Hour

var (
	// ErrReused says the key already names another change: another operation, or
	// the same one with other content. Nothing was changed.
	ErrReused = errors.New("request key was used for a different change")
	// ErrResultDeleted says the change was made under this key, but what it made
	// has been deleted since. Nothing was changed.
	ErrResultDeleted = errors.New("what this request key made has been deleted")
)

// Key names one change. The client makes it up. The zero value is no key: the
// change is then made every time it is asked for.
type Key string

// Saved is what is remembered of a change made under a key.
type Saved struct {
	Operation   string
	Fingerprint string
	// Made identifies what the change made, as Change.Make returned it.
	Made []int64
}

// Store is the storage port for keys.
type Store interface {
	// InTransaction runs work in a transaction that every module's stores join
	// through its context. Two transactions never run side by side, so that of
	// two requests with one key the second finds what the first saved. Work
	// inside a transaction already joins it.
	InTransaction(ctx context.Context, work func(ctx context.Context) error) error
	// DeleteBefore forgets the keys saved before the time.
	DeleteBefore(ctx context.Context, before time.Time) error
	// Find returns what was saved under key, or false.
	Find(ctx context.Context, key Key) (Saved, bool, error)
	// Save remembers a change under a key that isn't saved yet.
	Save(ctx context.Context, key Key, saved Saved, at time.Time) error
}

// Keys remembers the changes made under request keys. All modules share one.
type Keys struct {
	store Store
	now   func() time.Time
}

// New returns the request keys kept in store.
func New(store Store, now func() time.Time) *Keys {
	return &Keys{store: store, now: now}
}

// Change is one request for a change that a key can name.
type Change[T any] struct {
	// Operation is the operation's ID in the OpenAPI document.
	Operation string
	// Content is everything the client asked for, IDs in the path included. It
	// is compared as JSON, so what it holds must be in exported fields.
	Content any
	// Make makes the change and returns its result, with the IDs that Read needs
	// to find it again: of the record made, or of each one when there are
	// several. The tables behind them must never reuse an ID (AUTOINCREMENT).
	Make func(ctx context.Context) (T, []int64, error)
	// Read returns the same result as it is now, or ErrResultDeleted.
	Read func(ctx context.Context, made []int64) (T, error)
}

// Do makes the change, or, when it was already made under key, returns its
// result as it is now. The key is saved in the change's transaction, so a
// change that fails leaves no key behind. Without a key, it only calls Make.
//
// It returns the errors of Make and Read as they are, ErrReused, or
// ErrResultDeleted.
func Do[T any](ctx context.Context, keys *Keys, key Key, change Change[T]) (T, error) {
	var result, none T
	if key == "" {
		result, _, err := change.Make(ctx)
		return result, err
	}
	content, err := json.Marshal(change.Content)
	if err != nil {
		return none, fmt.Errorf("encoding the content of a keyed request: %w", err)
	}
	sum := sha256.Sum256(content)
	fingerprint := hex.EncodeToString(sum[:])

	err = keys.store.InTransaction(ctx, func(ctx context.Context) error {
		now := keys.now()
		if err := keys.store.DeleteBefore(ctx, now.Add(-KeptFor)); err != nil {
			return err
		}
		saved, found, err := keys.store.Find(ctx, key)
		if err != nil {
			return err
		}
		if found {
			if saved.Operation != change.Operation || saved.Fingerprint != fingerprint {
				return ErrReused
			}
			result, err = change.Read(ctx, saved.Made)
			return err
		}
		var made []int64
		if result, made, err = change.Make(ctx); err != nil {
			return err
		}
		return keys.store.Save(ctx, key, Saved{Operation: change.Operation, Fingerprint: fingerprint, Made: made}, now)
	})
	if err != nil {
		return none, err
	}
	return result, nil
}

// Create is a change that makes one record.
type Create[T any] struct {
	// Operation and Content are those of Change.
	Operation string
	Content   any
	// Make makes the record, and ID tells the ID it got.
	Make func(ctx context.Context) (T, error)
	ID   func(T) int64
	// Read returns the record as it is now, or NotFound once it is deleted.
	Read     func(ctx context.Context, id int64) (T, error)
	NotFound error
}

// DoCreate is Do for a change that makes one record.
func DoCreate[T any](ctx context.Context, keys *Keys, key Key, create Create[T]) (T, error) {
	return Do(ctx, keys, key, Change[T]{
		Operation: create.Operation,
		Content:   create.Content,
		Make: func(ctx context.Context) (T, []int64, error) {
			record, err := create.Make(ctx)
			return record, []int64{create.ID(record)}, err
		},
		Read: func(ctx context.Context, made []int64) (T, error) {
			record, err := create.Read(ctx, made[0])
			if errors.Is(err, create.NotFound) {
				err = ErrResultDeleted
			}
			return record, err
		},
	})
}
