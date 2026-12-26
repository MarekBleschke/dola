---
status: superseded by the cross-app [ADR 0003](../../../../docs/adr/0003-numbered-migrations-in-every-app.md); supersedes the migration consequences of ADR 0001
---

# Numbered migrations, run only when asked

ziva holds real data now, so a schema change must carry that data forward and an update must do it unattended. The database stores the number of the last migration applied, not a hash of `schema.sql`. Migrations are numbered SQL scripts in `migrations/`, embedded in the binary and applied in order by `ziva migrate`: all pending scripts in one transaction, checked against `schema.sql` before committing, rolled back whole otherwise. ziva never migrates at startup: it refuses a database whose version isn't its own, older or newer, and `mise run container:update` is what runs `ziva migrate`, after rehearsing it on a snapshot and backing up the stopped database to the host. History before this decision is squashed into `migrations/0000-baseline.sql`, the schema as it stood when it was made.

## Considered Options

- **Keep the schema hash, with `from`/`to` hash headers on each script**: keeps the version out of anyone's hands, but every script needs two hashes copied in by hand, and a chain has to be searched for instead of read off the numbers.
- **Keep the hash and try scripts newest first** (what previews did): can't chain two scripts, because a script's result is only checked against the current schema.
- **Migrate at startup**: one step fewer, but a bad script would run while nobody is watching, with no backup taken first and no old build to fall back to.
- **Migrate on the host with `tools/migrate`**: the database lives in a Docker volume, so it would have to be copied out and back, and the server would need Go.

## Consequences

- `schema.sql` stays the readable target. A test in `mise run check` applies the baseline and every migration and compares the result with a fresh database from `schema.sql`, so a schema change without a migration fails CI instead of failing an update.
- The version must be bumped by hand, by adding the next script; that test is what catches forgetting it.
- There are no down migrations. Rolling back means checking out the older revision and restoring the backup named for it.
- A branch that changes the schema adds the next number after `main`'s last; two such branches conflict on the number and one renumbers on rebase.
