# packages/database

Owns the lifecycle of an app's SQLite file: creates it from `schema.sql`, checks its version, opens it, migrates it and replays the migrations in a test. The app keeps its schema, its migrations, its commands and the text it prints. See [ADR 0003](../../docs/adr/0003-numbered-migrations-in-every-app.md) for why it works this way.

## Use it in an app

Add the module to the app's `go.mod`:

```
require github.com/MarekBleschke/dola/packages/database v0.0.0-00010101000000-000000000000

replace github.com/MarekBleschke/dola/packages/database => ../../packages/database
```

Then describe the app's database once, in a package of the app's own:

```go
var pantry = database.App{
	Name:       "pantry",
	Schema:     schema,                                        // the embedded schema.sql
	Migrations: database.MustParseMigrations(migrations.Scripts), // the embedded *.sql files
	Advice:     database.Advice{ /* what to do about each refused file */ },
}
```

| Method | Use |
| --- | --- |
| `Open(path)` | Open the database, creating it when the file is missing. Never migrates. |
| `Check(path)` | Refuse what `Open` would refuse, without creating or opening anything. |
| `Migrate(path)` | Run the pending migrations, for the app's `migrate` command. |
| `Replay()` | Fail a test when the migrations don't reproduce the schema. |
| `Version()` | This build's schema version: the number of its last migration. |

A refusal leaves the file unchanged and is one of `ErrNotAppDatabase`, `ErrDifferentVersion` or `ErrNewerVersion`.

Every connection has foreign keys on, WAL and a 5-second busy timeout. These aren't configurable. An app that wants fewer connections calls `SetMaxOpenConns` on what `Open` returns.

### One transaction across stores

`WithTx` puts a transaction in a context, and `TxFrom` takes it out. A store that uses the transaction its context carries can take part in work that spans stores or modules, which is then stored whole or not at all. Whoever began the transaction commits it or rolls it back.

### The version table

`schema.sql` and `0000-baseline.sql` must both create the version table, and leave it empty:

```sql
CREATE TABLE platform_schema (
  id      INTEGER PRIMARY KEY CHECK (id = 1),
  version INTEGER NOT NULL
) STRICT;
```

Rows a fresh database starts with are `INSERT`s in `schema.sql`.

## Change an app's schema

Migrations are named `NNNN-<slug>.sql`, with a lowercase slug. Numbers start at `0000`, the baseline, and have no gaps. The baseline never runs on a real database. It lets the replay test rebuild the schema from nothing.

1. Edit the app's `schema.sql`.
2. Add the next number after `main`'s last, such as `0001-grocery-notes.sql`. It brings a database at the previous version to the same result. If two branches add the same number, the one that merges second renumbers on rebase.
3. Run `mise run check` in the app. Its replay test applies the baseline and every migration to an empty database, and prints any difference from `schema.sql`.
4. Try it on a copy of a real database: `mise run db:migrate --db /path/to/copy.db`.

Never edit or renumber a migration once it's on `main`: a database may already be past it.

## Rules for a script

- Don't use `BEGIN`, `COMMIT` or `ROLLBACK`. Every pending script runs in one transaction, and they're refused.
- Foreign keys are off while it runs, so that rebuilding a table doesn't run its cascades. That goes for your own deletes too: remove the child rows yourself. Any row left pointing at nothing rolls everything back.
- Dropping a table drops its indexes and triggers. After rebuilding one, create them again, once the new table has its final name.
- Leave `platform_schema` alone. The new version is stamped for you.
- A script runs on the result of the ones before it. Rely on what they made, not on what `schema.sql` looks like now.

## What the comparison can't see

The check after migrating and the replay test compare:

- tables, and whether they're strict or without rowid
- columns: order, type, nullability, default and primary key
- indexes, including a partial index's condition and each column's collation
- foreign keys
- triggers: name, table and definition

In a definition, each run of whitespace and comments counts as one space. Line breaks and indentation can differ, but a space that only one side has is a difference: `(1,2)` isn't `(1, 2)`.

The comparison can't see:

- `CHECK` constraints
- the collation of a column that no index covers
- what a view selects, beyond its columns
- rows, such as the ones a fresh database starts with

Copy those from `schema.sql` exactly, character for character.
