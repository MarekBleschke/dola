# Mera

Mera is a Polish-language household budget PWA. In **Budżet**, open a month to set up fixed or variable entries and record PLN amounts. Tap an entry’s name to change a fixed entry’s plan for one month, or an entry’s type, balance, fixed or variable amount and default from the selected month forward. Plans and recorded amounts are stored separately. Income, expenses and contributions to the items of **Salda** each have a section, and a contribution names its item.

Tap an amount to change it. Enter or leaving the field saves it, and Escape undoes the edit. Clearing the field leaves it blank. Enter `0` to record an explicit zero, or a negative amount to record a refund or reversal. **Uzupełnij według planu** offers the month's planned amount for each entry that is still blank. You can edit the suggestions and select which ones to confirm together.

## Run locally

From `apps/mera/`, run `mise trust mise.toml && mise install` once per checkout. Start the app with `mise run run` and open <http://127.0.0.1:8581>. The binary embeds the PWA and publishes the HTTP contract at `/api/openapi.json`. SQLite data defaults to `data/mera.db`. Use `MERA_ADDR` and `MERA_DB` to choose another listener or database. `./bin/mera --version` prints the build and schema versions.

Run `mise run check` for the Go and frontend checks and `mise run test:e2e` for the browser flows, at phone size and, where it matters, at computer size too. `mise run check:all` runs both and the container test, so it needs Docker. It must pass before a pull request. After changing the API, run `mise run gen:api` to update the contract and TypeScript types.

## Schema changes and migrations

A database records its schema version. Mera never migrates at startup: it refuses a database at another version, or without one, and leaves the file unchanged. A database without a version is from before numbered migrations, and [has to be recreated](docs/containers.md#databases-from-before-numbered-migrations).

`mera migrate` brings a database up to the binary's version. It uses `--db`, then `MERA_DB`, then `data/mera.db`. With `--json` it prints one line for scripts, such as `{"db":"data/mera.db","from":0,"to":1}`. It takes no backup, so stop Mera and copy the database first:

```sh
mise run db:migrate --db data/mera.db
```

In Docker, [`mise run container:update`](docs/containers.md#update) backs up and migrates for you. To change the schema, edit `internal/platform/database/schema.sql` and add a [migration](migrations/README.md).

## Try a change on a phone

`mise run preview:up` runs a worktree's build beside the live Mera, with made-up data unless you ask for a copy of yours. See [Previews](docs/previews.md).

## Deploy

See the [container and private HTTPS guide](docs/containers.md) for Docker Compose deployment, updates, backups and tailnet access.
