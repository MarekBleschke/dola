---
status: accepted, supersedes Ziva's ADR 0009
---

# Every app uses numbered migrations that run only when asked

Every app holds real data, so a schema change must carry it forward and an update must do that unattended. Ziva decided how in [its ADR 0009](../../apps/ziva/docs/adr/0009-numbered-migrations-run-only-when-asked.md). This makes it the rule for every app, with the code shared through [`packages/database`](../../packages/database/README.md) and [`packages/update`](../../packages/update/README.md).

- A database stores the number of the last migration applied to it. Migrations are numbered SQL scripts embedded in the binary.
- `<app> migrate` runs the pending ones in one transaction. It commits only when the result matches `schema.sql` and no foreign key is broken.
- An app never migrates at startup. It refuses a database at another version, or without one, and leaves the file unchanged.
- `mise run container:update` rehearses the migration on a snapshot while the app runs, backs up the stopped database to the host, migrates it and starts the new build. If migrating fails, the previous build starts again.

## Considered Options

- **Migrate at startup**, as Mera did by inspecting its tables: one step fewer, but a bad change would run while nobody is watching, with no backup and no old build to fall back to.
- **Let each app choose**: the update tool then couldn't rely on a version or on `migrate`, and would need a variant per app.
- **Keep a schema hash beside the version**, as Ziva did for databases from before its first migration: no such database is left in use, so that support is removed.

The other options are in Ziva's ADR 0009.

## Consequences

- `schema.sql` stays the readable target, and a replay test in each app fails when it changes without a migration.
- Every app follows one naming pattern for its service, variables, binary and backups folder, because the update tool derives them from the app's name.
- There are no down migrations. Rolling back means checking out the older revision and restoring the backup named for it.
- Backups are plain copies, as unencrypted as the live database, readable only by their owner.
