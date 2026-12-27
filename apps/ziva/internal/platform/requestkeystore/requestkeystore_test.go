package requestkeystore_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/database"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeys"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeystore"
	shared "github.com/MarekBleschke/dola/packages/database"
)

// These tests use a change that makes several records, as copying into intake
// does. Recipe books stand in for them, being the simplest table.

var errRefused = errors.New("refused")

func open(t *testing.T) *sql.DB {
	t.Helper()
	db, _, err := database.Open(filepath.Join(t.TempDir(), "ziva.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// addBooks makes one book per name and returns the names. It fails after making
// them when a name is "refused".
func addBooks(names ...string) requestkeys.Change[[]string] {
	return requestkeys.Change[[]string]{
		Operation: "add-books",
		Content:   names,
		Make: func(ctx context.Context) ([]string, []int64, error) {
			tx, joined := shared.TxFrom(ctx)
			if !joined {
				return nil, nil, errors.New("the change runs outside the key's transaction")
			}
			var made []int64
			for _, name := range names {
				var id int64
				if err := tx.QueryRowContext(ctx, `INSERT INTO mealprep_recipe_books (name) VALUES (?) RETURNING id`, name).Scan(&id); err != nil {
					return nil, nil, err
				}
				made = append(made, id)
			}
			if slices.Contains(names, "refused") {
				return nil, nil, errRefused
			}
			return names, made, nil
		},
		Read: func(ctx context.Context, made []int64) ([]string, error) {
			tx, _ := shared.TxFrom(ctx)
			var now []string
			for _, id := range made {
				var name string
				if err := tx.QueryRowContext(ctx, `SELECT name FROM mealprep_recipe_books WHERE id = ?`, id).Scan(&name); err != nil {
					return nil, err
				}
				now = append(now, name)
			}
			return now, nil
		},
	}
}

func rows(t *testing.T, db *sql.DB, table string) (count int) {
	t.Helper()
	if err := db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestARepeatFindsEveryRecordTheChangeMade(t *testing.T) {
	db := open(t)
	keys := requestkeys.New(requestkeystore.New(db), time.Now)
	for range 2 {
		got, err := requestkeys.Do(t.Context(), keys, "a", addBooks("Soups", "Stews"))
		if err != nil || !slices.Equal(got, []string{"Soups", "Stews"}) {
			t.Errorf("Do() = %q, %v; want Soups and Stews", got, err)
		}
	}
}

func TestAFailedChangeLeavesNeitherItsRecordsNorItsKey(t *testing.T) {
	db := open(t)
	keys := requestkeys.New(requestkeystore.New(db), time.Now)

	if _, err := requestkeys.Do(t.Context(), keys, "a", addBooks("Soups", "refused")); !errors.Is(err, errRefused) {
		t.Fatalf("err = %v, want the change's own", err)
	}

	if books, kept := rows(t, db, "mealprep_recipe_books"), rows(t, db, "platform_request_keys"); books != 0 || kept != 0 {
		t.Errorf("%d books and %d keys are left, want none", books, kept)
	}
}

func TestTheNextKeyedChangeDeletesExpiredKeys(t *testing.T) {
	db := open(t)
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	keys := requestkeys.New(requestkeystore.New(db), func() time.Time { return now })
	for key, name := range map[requestkeys.Key]string{"a": "Soups", "b": "Stews"} {
		if _, err := requestkeys.Do(t.Context(), keys, key, addBooks(name)); err != nil {
			t.Fatal(err)
		}
	}
	now = now.Add(requestkeys.KeptFor + time.Second)

	if _, err := requestkeys.Do(t.Context(), keys, "c", addBooks("Salads")); err != nil {
		t.Fatal(err)
	}

	if kept := rows(t, db, "platform_request_keys"); kept != 1 {
		t.Errorf("%d keys are kept, want only the new one", kept)
	}
}

func TestRequestsWithOneKeyAtTheSameTimeMakeOneChange(t *testing.T) {
	db := open(t)
	keys := requestkeys.New(requestkeystore.New(db), time.Now)
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			if _, err := requestkeys.Do(t.Context(), keys, "a", addBooks("Soups")); err != nil {
				t.Errorf("Do(): %v", err)
			}
		})
	}
	wait.Wait()
	if books := rows(t, db, "mealprep_recipe_books"); books != 1 {
		t.Errorf("%d books, want 1", books)
	}
}
