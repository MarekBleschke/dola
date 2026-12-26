package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
)

// GroceryLists persists entries and copied shares without source references.
type GroceryLists struct{ db *sql.DB }

func NewGroceryLists(db *sql.DB) *GroceryLists { return &GroceryLists{db} }
func (s *GroceryLists) CreateGroceryList(ctx context.Context, l app.SavedGroceryList) (app.SavedGroceryList, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return l, err
	}
	defer func() { _ = tx.Rollback() }()
	err = tx.QueryRowContext(ctx, `INSERT INTO mealprep_grocery_lists(name,created_at,version,key) VALUES(?,?,?,NULLIF(?,'')) ON CONFLICT(key) DO NOTHING RETURNING id`, l.Name, l.CreatedAt.Format(time.RFC3339Nano), l.Version.Format(time.RFC3339Nano), l.Key).Scan(&l.ID)
	if errors.Is(err, sql.ErrNoRows) {
		// Another list was created under this list key: that one is the list.
		var id int64
		if err = tx.QueryRowContext(ctx, `SELECT id FROM mealprep_grocery_lists WHERE key=?`, l.Key).Scan(&id); err != nil {
			return l, err
		}
		existing, err := readGroceryList(ctx, tx, id)
		if err != nil {
			return l, err
		}
		return existing, tx.Commit()
	}
	if err != nil {
		return l, err
	}
	for i := range l.Entries {
		e := &l.Entries[i]
		err = tx.QueryRowContext(ctx, `INSERT INTO mealprep_grocery_entries(list_id,name,amount,unit,position,checked,checked_at,add_key) VALUES(?,?,?,NULLIF(?,''),?,?,?,NULLIF(?,'')) RETURNING id`, l.ID, e.Name, e.Amount, e.Unit, e.Position, e.Checked, checkedAt(e), e.AddKey).Scan(&e.ID)
		if err != nil {
			return l, err
		}
		for j, share := range e.Shares {
			_, err = tx.ExecContext(ctx, `INSERT INTO mealprep_grocery_shares(entry_id,position,recipe_name,plan_name,amount) VALUES(?,?,?,?,?)`, e.ID, j, share.RecipeName, share.PlanName, share.Amount)
			if err != nil {
				return l, err
			}
		}
	}
	return l, tx.Commit()
}

// GroceryListIDByKey is the id of the list created under a list key.
func (s *GroceryLists) GroceryListIDByKey(ctx context.Context, key string) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT id FROM mealprep_grocery_lists WHERE key=?`, key).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, app.ErrGroceryListNotFound
	}
	return id, err
}
func (s *GroceryLists) GetGroceryList(ctx context.Context, id int64) (app.SavedGroceryList, error) {
	// A read transaction keeps the metadata, entries and shares at one version.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return app.SavedGroceryList{}, err
	}
	defer func() { _ = tx.Rollback() }()
	l, err := readGroceryList(ctx, tx, id)
	if err != nil {
		return l, err
	}
	return l, tx.Commit()
}
func readGroceryList(ctx context.Context, tx *sql.Tx, id int64) (app.SavedGroceryList, error) {
	l := app.SavedGroceryList{ID: id, Entries: []app.GroceryEntry{}}
	var created, version string
	err := tx.QueryRowContext(ctx, `SELECT name,created_at,version,COALESCE(key,'') FROM mealprep_grocery_lists WHERE id=?`, id).Scan(&l.Name, &created, &version, &l.Key)
	if errors.Is(err, sql.ErrNoRows) {
		return l, app.ErrGroceryListNotFound
	}
	if err != nil {
		return l, err
	}
	if l.CreatedAt, err = time.Parse(time.RFC3339Nano, created); err != nil {
		return l, err
	}
	if l.Version, err = time.Parse(time.RFC3339Nano, version); err != nil {
		return l, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,name,amount,COALESCE(unit,''),position,checked,checked_at,COALESCE(add_key,'') FROM mealprep_grocery_entries WHERE list_id=? ORDER BY id`, id)
	if err != nil {
		return l, err
	}
	for rows.Next() {
		e := app.GroceryEntry{Shares: []app.GroceryShare{}}
		var checked sql.NullString
		if err = rows.Scan(&e.ID, &e.Name, &e.Amount, &e.Unit, &e.Position, &e.Checked, &checked, &e.AddKey); err != nil {
			_ = rows.Close()
			return l, err
		}
		if checked.Valid {
			at, err := time.Parse(time.RFC3339Nano, checked.String)
			if err != nil {
				_ = rows.Close()
				return l, err
			}
			e.CheckedAt = &at
		}
		l.Entries = append(l.Entries, e)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return l, err
	}
	keys, err := tx.QueryContext(ctx, `SELECT key FROM mealprep_grocery_applied_keys WHERE list_id=? ORDER BY key`, id)
	if err != nil {
		return l, err
	}
	for keys.Next() {
		var key string
		if err = keys.Scan(&key); err != nil {
			_ = keys.Close()
			return l, err
		}
		l.AppliedKeys = append(l.AppliedKeys, key)
	}
	err = keys.Err()
	_ = keys.Close()
	if err != nil {
		return l, err
	}
	for i := range l.Entries {
		e := &l.Entries[i]
		shares, err := tx.QueryContext(ctx, `SELECT recipe_name,plan_name,amount FROM mealprep_grocery_shares WHERE entry_id=? ORDER BY position`, e.ID)
		if err != nil {
			return l, err
		}
		for shares.Next() {
			var share app.GroceryShare
			if err = shares.Scan(&share.RecipeName, &share.PlanName, &share.Amount); err != nil {
				_ = shares.Close()
				return l, err
			}
			e.Shares = append(e.Shares, share)
		}
		err = shares.Err()
		_ = shares.Close()
		if err != nil {
			return l, err
		}
	}
	return l, nil
}
func (s *GroceryLists) ListGroceryLists(ctx context.Context) ([]app.SavedGroceryList, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, `SELECT id FROM mealprep_grocery_lists ORDER BY id`)
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			_ = rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return nil, err
	}
	out := make([]app.SavedGroceryList, 0, len(ids))
	for _, id := range ids {
		l, err := readGroceryList(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, tx.Commit()
}

// UpdateGroceryList serializes read, validation and persistence in one transaction.
// Explicit IDs are retained (including undo); zero IDs allocate new entries.
func (s *GroceryLists) UpdateGroceryList(ctx context.Context, id int64, change func(*app.SavedGroceryList) error) (app.SavedGroceryList, error) {
	return s.update(ctx, id, "", change, nil)
}

// UpdateGroceryListOnce records key as applied to the list in the same
// transaction as the change. When the key already is, repeat runs in place of
// change, and a nil repeat leaves the list as it is.
func (s *GroceryLists) UpdateGroceryListOnce(ctx context.Context, id int64, key string, change, repeat func(*app.SavedGroceryList) error) (app.SavedGroceryList, error) {
	return s.update(ctx, id, key, change, repeat)
}

// update runs change, or repeat when key is non-empty and already applied to
// the list.
func (s *GroceryLists) update(ctx context.Context, id int64, key string, change, repeat func(*app.SavedGroceryList) error) (app.SavedGroceryList, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return app.SavedGroceryList{}, err
	}
	defer func() { _ = tx.Rollback() }()
	// Take the write lock before reading to avoid a deferred transaction upgrade race.
	if _, err = tx.ExecContext(ctx, `UPDATE mealprep_grocery_lists SET version=version WHERE id=?`, id); err != nil {
		return app.SavedGroceryList{}, err
	}
	original, err := readGroceryList(ctx, tx, id)
	if err != nil {
		return original, err
	}
	if key != "" {
		// The list exists and is locked, so the key can't be applied meanwhile.
		res, err := tx.ExecContext(ctx, `INSERT INTO mealprep_grocery_applied_keys(list_id,key) VALUES(?,?) ON CONFLICT DO NOTHING`, id, key)
		if err != nil {
			return original, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return original, err
		}
		if n == 0 {
			if repeat == nil {
				return original, tx.Commit()
			}
			// The key is already among the list's applied keys.
			change, key = repeat, ""
		}
	}
	l := original
	if key != "" {
		l.AppliedKeys = append(slices.Clone(original.AppliedKeys), key)
		slices.Sort(l.AppliedKeys)
	}
	l.Entries = make([]app.GroceryEntry, len(original.Entries))
	for i, e := range original.Entries {
		l.Entries[i] = e
		l.Entries[i].Shares = append([]app.GroceryShare(nil), e.Shares...)
		if e.Amount != nil {
			amount := *e.Amount
			l.Entries[i].Amount = &amount
		}
	}
	if err = change(&l); err != nil {
		return original, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE mealprep_grocery_lists SET name=?,version=? WHERE id=?`, l.Name, l.Version.Format(time.RFC3339Nano), id); err != nil {
		return original, err
	}
	// Upsert existing entries rather than deleting them: their IDs remain reserved.
	keep := map[int64]bool{}
	for i := range l.Entries {
		e := &l.Entries[i]
		if e.ID == 0 {
			err = tx.QueryRowContext(ctx, `INSERT INTO mealprep_grocery_entries(list_id,name,amount,unit,position,checked,checked_at,add_key) VALUES(?,?,?,NULLIF(?,''),?,?,?,NULLIF(?,'')) RETURNING id`, id, e.Name, e.Amount, e.Unit, e.Position, e.Checked, checkedAt(e), e.AddKey).Scan(&e.ID)
		} else {
			err = tx.QueryRowContext(ctx, `INSERT INTO mealprep_grocery_entries(id,list_id,name,amount,unit,position,checked,checked_at,add_key) VALUES(?,?,?,?,NULLIF(?,''),?,?,?,NULLIF(?,'')) ON CONFLICT(id) DO UPDATE SET name=excluded.name,amount=excluded.amount,unit=excluded.unit,position=excluded.position,checked=excluded.checked,checked_at=excluded.checked_at,add_key=excluded.add_key WHERE list_id=excluded.list_id RETURNING id`, e.ID, id, e.Name, e.Amount, e.Unit, e.Position, e.Checked, checkedAt(e), e.AddKey).Scan(&e.ID)
		}
		if err != nil {
			return original, err
		}
		keep[e.ID] = true
		if _, err = tx.ExecContext(ctx, `DELETE FROM mealprep_grocery_shares WHERE entry_id=?`, e.ID); err != nil {
			return original, err
		}
		for j, share := range e.Shares {
			if _, err = tx.ExecContext(ctx, `INSERT INTO mealprep_grocery_shares(entry_id,position,recipe_name,plan_name,amount) VALUES(?,?,?,?,?)`, e.ID, j, share.RecipeName, share.PlanName, share.Amount); err != nil {
				return original, err
			}
		}
	}
	for _, e := range original.Entries {
		if !keep[e.ID] {
			if _, err = tx.ExecContext(ctx, `DELETE FROM mealprep_grocery_entries WHERE id=? AND list_id=?`, e.ID, id); err != nil {
				return original, err
			}
		}
	}
	return l, tx.Commit()
}

// checkedAt is the stored check time of an entry: none unless it is checked.
func checkedAt(e *app.GroceryEntry) *string {
	if !e.Checked || e.CheckedAt == nil {
		return nil
	}
	at := e.CheckedAt.UTC().Format(time.RFC3339Nano)
	return &at
}
func (s *GroceryLists) DeleteGroceryList(ctx context.Context, id int64) error {
	var found int64
	err := s.db.QueryRowContext(ctx, `DELETE FROM mealprep_grocery_lists WHERE id=? RETURNING id`, id).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return app.ErrGroceryListNotFound
	}
	return err
}
