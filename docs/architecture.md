# Architecture

How every app is built, from its Go packages to its updates. Read it before you change a backend, the structure of a frontend or the tooling, and before you start a new app. [The common UI guide](ui-guide.md) covers how screens look and behave. [ADR 0004](adr/0004-one-architecture-for-every-app.md) says why the apps share one architecture.

An app is one Go binary that embeds its React UI, serves its HTTP API and keeps its data in one SQLite database. It has no login of its own, so only this machine and the owner's private network may reach it.

Where a rule doesn't fit an app yet, a line under it says so. A rule without one holds in every app. What only one app does is in that app's docs, such as [Ziva's architecture](../apps/ziva/docs/architecture.md) and [Mera's screens guide](../apps/mera/docs/screens.md).

## Backend

### Modules and layers

An app's code is grouped by module first, then by layer. This holds from its first version, even with one module. A module is one area of the app with its own language, such as Ziva's meal prep and intake.

| Layer | Holds | Where |
| --- | --- | --- |
| Domain | Types, validation and calculations, with no I/O | `internal/<module>/domain` |
| Use cases | Load data, call the domain and return results. They define the storage ports they need | `internal/<module>/app` |
| Adapters | `store` implements the storage ports. `api` translates HTTP | `internal/<module>/store`, `internal/<module>/api` |
| Command | Reads the settings, opens the database, wires every module together and runs the server | `internal/command` |

Code without a module, such as settings, goes in `internal/platform`.

- **Dependencies point inward:** domain ← use cases ← adapters ← command. The domain and the use cases import no third-party code, and `store` and `api` don't import each other.
- **Modules don't import each other.** When one needs another, it defines a port of its own, and the command layer or its own store answers it.
- **`internal/platform` imports no module.**
- **A test in each app enforces these rules**, as [Ziva's](../apps/ziva/internal/architecture_test.go) does with [the shared check](../packages/backend/README.md#the-layer-test).

### HTTP API

- **A handler holds no SQL and no business rules.** It decodes the request, calls a use case and maps the result.
- **The API is built with huma**, under `/api`, with camelCase JSON. Everything else is the embedded UI.
- **The server describes its API** at `/api/openapi.json`. The document and the TypeScript types made from it are committed. `mise run gen:api` regenerates them, and `mise run check` fails when they differ from the server.
- **Every route checks the request**, because there is no login. The server answers only to loopback names, Tailscale names and the hosts in `<APP>_ALLOWED_HOSTS`, and refuses cross-origin writes.

### Database

An app keeps its data in one SQLite file, shared by its modules and described by one `schema.sql`. [`packages/database`](../packages/database/README.md) creates, checks, opens and migrates it. The schema changes only through [numbered migrations](../packages/database/README.md#change-an-apps-schema), which [never run at startup](adr/0003-numbered-migrations-in-every-app.md).

### Settings

- **What the operator sets** comes from environment variables named `<APP>_*`, with working defaults and no config file. An app can offer flags too.
- **What the user sets in the app** is stored in the database. It belongs to the module that defines it, or to `platform` when modules share it. How one device shows a screen, such as a chosen view, can stay on that device.

### Adding a module

1. Add `internal/<module>/{domain,app,store,api}`, and wire it in `internal/command`.
2. Add its tables to the app's `schema.sql`, with the [next migration](../packages/database/README.md#change-an-apps-schema). Start each name with the module, such as `mealprep_recipes`. Tables that belong to no module start with `platform_`. Modules share the file, so a store's SQL can join another module's tables.
3. Give its operations their own OpenAPI tag. Keep paths flat under `/api`, without the module's name, and choose resource names that don't collide: `/api/training-plans` beside `/api/plans`. Then run `mise run gen:api`.
4. Give it a place in the app's menu.
5. Give it a glossary, as [the domain docs guide](agents/domain.md#file-structure) describes, and list it in [`GLOSSARY-MAP.md`](../GLOSSARY-MAP.md). When it borrows another module's term, its glossary says whose it is.

Mera: its modules are `plans` (FWN and Opłaty) and `ledger` (Budżet, Salda and finishing a month). Each has its glossary.

Ziva adds [rules of its own](../apps/ziva/docs/architecture.md#adding-a-module).

## Shared backend code

Apps share the backend code around their modules. [ADR 0002](adr/0002-apps-share-libraries-from-packages.md) says when code may move to `packages/`.

| Shared code | Where |
| --- | --- |
| HTTP server: host and cross-origin checks, API errors, serving the UI, the version and the liveness check | [`packages/backend/httpserver`](../packages/backend/README.md#the-server) |
| Startup, time limits and graceful shutdown | [`packages/backend/cli`](../packages/backend/README.md#serving) |
| The `migrate` command | [`packages/backend/cli`](../packages/backend/README.md#the-migrate-command) |
| The test of the layer rules | [`packages/backend/layers`](../packages/backend/README.md#the-layer-test) |
| The database file, its version and migrations | [`packages/database`](../packages/database/README.md) |
| Carrying a transaction in a context, so that several stores can write in one | [`packages/database`](../packages/database/README.md#one-transaction-across-stores) |

Settings, name sorting, diagnostics and domain code stay in each app.

## Frontend

### Structure

- **React Query reads from the server** and holds what it returned.
- **React Router handles navigation.**
- **Every screen has a URL**, so that a reload or a link opens the same one.
- **The API client is typed** from the generated OpenAPI types, through `openapi-fetch`. Don't write by hand a type that the document has.
- **Folders follow features.** `web/src/<feature>/` holds a feature's screens, logic and unit tests together. Files for the whole app sit in `web/src/`.
- **Screens are built from the shared widgets.** See [the common UI guide](ui-guide.md).

### Saving

**No save is lost silently.** The user sees when a change is waiting, when it failed and when the server refused it. [The UI guide](ui-guide.md#editing) says how a screen shows it.

Each app decides whether it needs more than that:

- **Request keys**, when repeating a create would make a second record. Ziva's server [recognises a repeat by its key](../apps/ziva/docs/architecture.md#request-keys).
- **Offline copies**, when the app has to work without a connection. Ziva keeps grocery lists on the device, and [sends their changes later](../apps/ziva/docs/architecture.md#browser).
- **Save recovery**, when repeating or losing a save would do harm. Mera's [save queue](../apps/mera/docs/screens.md#meras-own-parts) finds out whether a save with a lost answer went through before it offers to send it again.

## Tooling

- **Tasks:** every app's `mise.toml` pins its tools and uses the same names for the tasks every app has. The main ones are in [AGENTS.md](../AGENTS.md#per-app-commands). An app can add its own, and `mise tasks` lists them all.
- **An app's own scripts** live in its `tools/`. They are Go programs, shell scripts or Python with only the standard library, so nothing has to be installed. A Python script that uses a shared tool puts that tool's folder on `sys.path` first. Unit tests sit beside the script, and `mise run check` runs them.
- **Tests and CI:** every test runs locally before a pull request, where GitHub only lints, checks types and, for Ziva, compares its CLI with the API. `main` runs everything. See [ADR 0001](adr/0001-full-tests-run-locally-github-lints.md). Each app has its own workflow, which a change in `packages/` triggers too.
- **Docker and Compose:** an app runs as one Compose service, as an unprivileged user, with its port published on loopback only. [The update tool's README](../packages/update/README.md#what-an-app-provides) lists what its image and `compose.yaml` need. Tailscale Serve on the host makes the app reachable from a phone.
- **Updates:** `mise run container:update` builds, backs up, migrates and restarts. See [`packages/update`](../packages/update/README.md).
- **Previews:** `mise run preview:up` runs a worktree beside the live app, with its own database. See [`packages/preview`](../packages/preview/README.md).

To start an app, follow [the checklist in AGENTS.md](../AGENTS.md#adding-an-app).
