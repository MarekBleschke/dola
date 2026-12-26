# One SQLite database holds all of ziva's data

All of ziva's data lives in a single embedded SQLite database, opened through the pure-Go `modernc.org/sqlite` driver so the build needs no cgo. That database is the single source of truth: ziva's UI is the only way to change the data, and each module, present or future, puts its own tables there. We chose this because a meal points at a live recipe, so saves need transactions and integrity checks that span entities, and questions that cross modules are easiest to answer in SQL. Nothing has to edit the data from outside ziva, which removes the usual reason to keep it in plain files.

## Considered Options

- **Plain files on disk**: worthwhile only when data gets edited by hand or synced both ways, and ziva needs neither. Writes can't be atomic across files, and there's no SQL to query with.
- **Plain files plus a rebuildable index**: pays for hand-editing that ziva doesn't need with a file watcher and index code to maintain.
- **The live database in a synced folder**: a sync agent can copy the file partway through a transaction or part it from its `-wal` file, and SQLite's documentation warns that either can corrupt it. The database belongs outside synced folders, and ziva warns at startup when it finds itself in one.

## Consequences

- The data can't be read or changed by hand, and ziva offers no readable dump of it.
- To back up, stop ziva and copy the database file. A clean shutdown folds the WAL back in, so that copy is complete. Automatic backups aren't built yet.
- Schema changes and how they reach an existing database: see the cross-app [ADR 0003](../../../../docs/adr/0003-numbered-migrations-in-every-app.md), which replaces what this ADR said about alpha schema hashes and migrations.
