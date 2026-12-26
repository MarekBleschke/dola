package database_test

import (
	"path/filepath"
	"testing"
)

// stampLoans is a trigger whose every part matters: its table, its event, its
// body, the spaces in its text and where its comment ends.
const stampLoans = `
CREATE TRIGGER stamp_loans AFTER INSERT ON loans
WHEN NEW.key IS NULL
BEGIN
  -- a reader's first loan
  UPDATE loans SET key = 'no  key' WHERE id = NEW.id;
END;`

func TestAMigrationThatLosesOrChangesATriggerIsRolledBack(t *testing.T) {
	tests := []struct {
		name   string
		script string
		want   string
	}{
		{"a missing trigger", ``, "- trigger stamp_loans on loans"},
		{"a trigger lost by rebuilding its table", stampLoans + `
CREATE TABLE loans_new (
  id      INTEGER PRIMARY KEY,
  reader  TEXT NOT NULL,
  lent_at TEXT NOT NULL,
  key     TEXT
) STRICT;
INSERT INTO loans_new SELECT * FROM loans;
DROP TABLE loans;
ALTER TABLE loans_new RENAME TO loans;
CREATE UNIQUE INDEX loans_key ON loans (key);`, "- trigger stamp_loans on loans"},
		{"an extra trigger", stampLoans + `CREATE TRIGGER keep_loans BEFORE DELETE ON loans BEGIN SELECT RAISE(ABORT, 'kept'); END;`, "+ trigger keep_loans on loans"},
		{"a trigger on another table", `CREATE TRIGGER stamp_loans AFTER INSERT ON books BEGIN SELECT 1; END;`, "+ trigger stamp_loans on books"},
		{"a trigger with another body", `
CREATE TRIGGER stamp_loans AFTER INSERT ON loans
WHEN NEW.key IS NULL
BEGIN
  UPDATE loans SET key = 'no  key' WHERE reader = NEW.reader;
END;`, "+ trigger stamp_loans on loans"},
		{"a trigger with other spaces in a text", `
CREATE TRIGGER stamp_loans AFTER INSERT ON loans
WHEN NEW.key IS NULL
BEGIN
  UPDATE loans SET key = 'no key' WHERE id = NEW.id;
END;`, "+ trigger stamp_loans on loans"},
		{"a trigger whose comment swallows a statement", `
CREATE TRIGGER stamp_loans AFTER INSERT ON loans
WHEN NEW.key IS NULL
BEGIN
  SELECT 1;
  -- a reader's first loan UPDATE loans SET key = 'no  key' WHERE id = NEW.id;
END;`, "+ trigger stamp_loans on loans"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "library.db")
			outdated(t, path)
			app := library(t, schema+stampLoans, baseline, `UPDATE books SET title = 'Changed';`+addLoans+tt.script)

			_, err := app.Migrate(path)

			assertMismatch(t, err, tt.want)
			assertUnmigrated(t, path)
			assertMismatch(t, app.Replay(), tt.want)
		})
	}
}

func TestATriggersLayoutAndCommentsDoNotCount(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.db")
	outdated(t, path)
	app := library(t, schema+stampLoans, baseline, addLoans+`
CREATE TRIGGER stamp_loans AFTER INSERT ON loans WHEN NEW.key IS NULL BEGIN /* don't */ UPDATE loans
	SET key = 'no  key' WHERE id = NEW.id; END;`)

	migrate(t, app, path)
	if err := app.Replay(); err != nil {
		t.Errorf("Replay = %v, want nil", err)
	}

	db, _ := open(t, app, path)
	exec(t, db, `INSERT INTO loans (reader, lent_at) VALUES ('Ijon', '2026-12-15')`)
	assertColumn(t, db, `SELECT key FROM loans`, "no  key")
}
