package saves_test

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/saves"
)

const saveID = "1b67c5b6-6b95-4120-ad2e-580fd1aee4e1"

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	db, _, err := database.Open(filepath.Join(t.TempDir(), "mera.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// deadline ends a query that waits for the one connection, instead of hanging the test.
func deadline(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestAReceiptIsStoredTogetherWithItsChangeOrNotAtAll(t *testing.T) {
	ctx, db := deadline(t), openDB(t)
	receipts := saves.NewReceipts(db)
	finish := func(end error) error {
		return receipts.Once(ctx, saveID, "finish", "2026-01", func(ctx context.Context) error {
			if _, err := database.Connection(ctx, db).ExecContext(ctx, `INSERT INTO ledger_finished_months VALUES ('2026-01')`); err != nil {
				return err
			}
			// Asking for the receipt joins the transaction, or this would never return.
			if applied, err := receipts.Applied(ctx, saveID); err != nil || !applied {
				t.Errorf("inside the save, Applied = %v, %v", applied, err)
			}
			return end
		})
	}
	stored := func() (months int, applied bool) {
		t.Helper()
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM ledger_finished_months`).Scan(&months); err != nil {
			t.Fatal(err)
		}
		applied, err := receipts.Applied(ctx, saveID)
		if err != nil {
			t.Fatal(err)
		}
		return months, applied
	}

	refused := errors.New("refused")
	if err := finish(refused); !errors.Is(err, refused) {
		t.Fatalf("Once = %v, want the error of its work", err)
	}
	if months, applied := stored(); months != 0 || applied {
		t.Errorf("a refused save stored %d months, applied %v", months, applied)
	}
	if err := finish(nil); err != nil {
		t.Fatal(err)
	}
	if months, applied := stored(); months != 1 || !applied {
		t.Errorf("the save stored %d months, applied %v", months, applied)
	}
}

func TestAStoredSaveIsNotRepeatedAndItsIDTakesNoOtherChange(t *testing.T) {
	ctx, receipts := deadline(t), saves.NewReceipts(openDB(t))
	runs := 0
	save := func(id, operation, input string) error {
		return receipts.Once(ctx, id, operation, input, func(context.Context) error { runs++; return nil })
	}
	for range 2 {
		if err := save(saveID, "finish", "2026-01"); err != nil {
			t.Fatal(err)
		}
	}
	if runs != 1 {
		t.Errorf("the change ran %d times, want once", runs)
	}
	for name, err := range map[string]error{
		"another input":     save(saveID, "finish", "2026-02"),
		"another operation": save(saveID, "reopen", "2026-01"),
	} {
		var problem huma.StatusError
		if !errors.As(err, &problem) || problem.GetStatus() != http.StatusConflict {
			t.Errorf("%s: %v, want a conflict", name, err)
		}
	}
	if runs != 1 {
		t.Error("a refused save ran its change")
	}
	for range 2 {
		if err := save("", "finish", "2026-01"); err != nil {
			t.Fatal(err)
		}
	}
	if runs != 3 {
		t.Errorf("without an ID the change ran %d times, want each time", runs-1)
	}
}
