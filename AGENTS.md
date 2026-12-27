# Personal apps monorepo

Independent personal PWAs, each with a Go backend that embeds its web UI.

## Layout

```
apps/<app>/          one app: Go module, web/ PWA, tools, docs, Dockerfile, compose, mise.toml
  ziva/              meal prep (module github.com/MarekBleschke/dola/apps/ziva)
  mera/              personal finance (module github.com/MarekBleschke/dola/apps/mera)
packages/            libraries the apps share, with their own mise.toml and checks
  backend/           Go: an app's HTTP server, startup and shutdown, migrate command and layer test
  database/          Go: an app's SQLite file, its schema version and numbered migrations
  update/            Python: container:update, its database snapshots and its container test
  preview/           Python: previews of a worktree, and their container test
  ui/                React: the widgets, colours and icons of every app, and their catalogue
docs/agents/         how agent skills use this repo (issues, labels, domain docs)
docs/architecture.md how every app is built: backend, frontend structure and tooling
docs/ui-guide.md     how every app's screens look and behave, and which shared widget to use
docs/adr/            cross-app decisions (app ones: apps/<app>/docs/adr/)
GLOSSARY-MAP.md      points at each app's glossaries (one per app, or per module)
.github/workflows/   one workflow per app, path-filtered to apps/<app>/ and packages/, one for packages/ and one for leaks
tools/leakguard/     keeps private data out of commits, pushes and gh commands
```

## This repository is public

Anyone can read the code, commits, branches, issues and pull requests, and an edited or deleted text can stay readable. The apps hold their owner's real finances and meals.

Never put any of these in a file, commit message, branch name, issue, pull request, comment or image:

- Real amounts, balances, account, bank or payee names, or anything else read from a live app, its database, a backup, a `--live-data` preview or `export-data/`.
- Facts about the owner or their household: people, places, work, health, routines.
- Details of the owner's machines and setup: home folder paths, hostnames, tailnet names, addresses.
- Secrets: tokens, passwords, keys, `.env` contents.

Use made-up data for tests, examples, screenshots and bug reports. Reproduce a bug seen with real data using made-up data before writing it down. When unsure, leave it out and ask.

[`tools/leakguard/guard.py`](tools/leakguard/guard.py) blocks a commit, push or `gh` command that shows such data, as a Claude Code hook and again in CI. It only knows patterns and the words listed in `~/.config/dola/private-terms.txt`, and it can't read images: passing it doesn't mean the text is safe. Never work around a block.

Rules:

- Before backend, frontend-structure or tooling work, read [the architecture document](docs/architecture.md). Every app follows it, and it names where one doesn't yet.
- An app's own code, tooling and docs live in `apps/<app>/`. Every app has its own `go.mod`, `package.json`, `mise.toml` and `.gitignore`.
- Apps never import each other. They may import shared, unversioned libraries from `packages/`, through a `replace` directive in Go and a `file:` path in npm. There is no `go.work` and no root `package.json`. Still duplicate small helpers rather than share them. See [ADR 0002](docs/adr/0002-apps-share-libraries-from-packages.md).
- Every app uses numbered migrations that run only when asked. See [ADR 0003](docs/adr/0003-numbered-migrations-in-every-app.md) and, to change a schema, [the steps and rules](packages/database/README.md#change-an-apps-schema).
- UI work follows [the common UI guide](docs/ui-guide.md): build screens from the shared widgets, and don't style controls in an app. It names the screens that haven't moved to them yet.
- Shared widgets live in [`packages/ui`](packages/ui/README.md). Every new widget goes in its catalogue, which `mise run catalogue` shows (`mise run catalogue:phone` on a phone), from `packages/`.
- Run every command from the app's directory, or from `packages/` for the packages. Paths in an app's docs and scripts are relative to it.

## Per-app commands

From `apps/<app>/` (run `mise trust mise.toml && mise install` once per checkout):

| Task | Command |
| --- | --- |
| Run locally | `mise run run` (builds, then serves) |
| All checks (Go vet/tests, tsc, ESLint, Vitest, OpenAPI drift; in ziva also `ziva-cli`) | `mise run check` |
| Browser tests | `mise run test:e2e` |
| Everything, required before a PR | `mise run check:all` |
| Build binary | `mise run build` |
| Deploy (Docker Compose) | `mise run container:up`, later `mise run container:update` |

Each app's `mise tasks` lists the rest; its README and `docs/containers.md` describe deployment.

### Live apps on this machine

The real apps run here from the main checkout, as Compose projects `ziva` and `mera`. Every worktree shares those names, so building in one replaces the live app's image and breaks its next `container:update`.

- In a worktree, never run `container:update`, `container:down` or plain `docker compose build`, `up` or `down` for an app's own project.
- To check a container build there, use a disposable project: `COMPOSE_PROJECT_NAME=ziva-check mise run container:build`, then remove it with `docker image rm ziva-check-ziva`. Without another name, `container:build` and `container:up` refuse to run in a worktree.
- To run the app, use `preview:up`. Each app's preview commands touch only its own previews. `test:containers` is safe: it uses its own projects.

### Before a pull request

GitHub only lints and type-checks a PR (and compares `ziva-cli` with Ziva's API), so the full tests must pass locally first. See [ADR 0001](docs/adr/0001-full-tests-run-locally-github-lints.md).

1. Merge the latest `main` into the branch.
2. Run `mise run check:all` in every app the PR changes, and in Ziva for a change in `tools/cli/`. Skip it when only docs change. It needs Docker running. A change in `packages/` needs `mise run check` there and `check:all` in every app, whichever apps the PR touches.
3. Open the PR only once it passes. Run it again before pushing later code changes.

If a test fails at random, rerun it. If it then passes and has nothing to do with the change, open an issue for the flaky test and carry on. If it is related, fix it first.

Full tests run on GitHub after the merge to `main`. A red run there is a real problem until shown otherwise.

### ziva

- Serves on `127.0.0.1:8580`; Compose project `ziva`, data in the `ziva_data` volume, or in the host folder `ZIVA_DATA` names in `.env`.
- There is one UI, designed for a phone first. Adapt it to large screens with styles only: no device or screen-size detection, and nothing that only works by touch. See [ADR 0011](apps/ziva/docs/adr/0011-one-ui-phone-first-styled-up-to-large-screens.md).
- A Ziva feature includes its `ziva-cli` command and the update of the [`ziva` skill](apps/ziva/.agents/skills/ziva/SKILL.md), in the same PR. The checks fail when the API has an operation or input that the CLI neither supports nor leaves out with a reason. See [ADR 0013](apps/ziva/docs/adr/0013-cli-commands-designed-by-hand-kept-in-step-by-a-check.md) and [how to add a command](tools/cli/README.md#add-a-command).
- Basic foods: when the user asks to add or change a basic food, follow [the basic foods guide](apps/ziva/docs/basic-foods.md).
- Previews: when the user asks to preview a worktree or try it on their phone, run `mise run preview:up` in `apps/ziva/` and reply with the printed URL and `data` line, in chat only. When closing a PR or removing a worktree, run `mise run preview:down` there first. See `apps/ziva/docs/previews.md`.

### mera

- Serves on `127.0.0.1:8581`. Compose project `mera` stores data in the `mera_data` volume. See [Mera’s container guide](apps/mera/docs/containers.md) for deployment, updates, backups and tailnet access.
- `export-data/` holds private finance exports and is gitignored. Never commit, copy out or publish it.
- Previews: when the owner asks for a Mera preview, run `mise run preview:up --live-data` in `apps/mera/` and reply with the printed URL and `data` line, in chat only. When closing a PR or removing a worktree, run `mise run preview:down` there first. See [Mera's preview guide](apps/mera/docs/previews.md).
- Preview data: tests and your own screenshots use made-up data only, from `mise run preview:up` or [without Docker](apps/mera/docs/previews.md#made-up-data-without-docker). A `--live-data` preview is for the owner: pass on its URL, but never open it, take screenshots of it, or read its database or API.
- Mera's own UI parts, what belongs to a month, names and order, and the way its browser tests are written: [Mera's screens guide](apps/mera/docs/screens.md).

## Adding an app

Work through these steps in order. [The architecture document](docs/architecture.md) explains the structure, and Ziva is the example to copy from.

1. **Choose the names.** The app's name is lowercase letters and digits. Everything in [the table below](#names-that-follow-from-the-apps-name) follows from it. Pick a port of its own, and [a range of preview ports](packages/preview/README.md#what-an-app-provides) that no other app uses.
2. **Create `apps/<app>/`** with its own Go module, `package.json`, `.gitignore` and `mise.toml`. The `mise.toml` offers the [task names above](#per-app-commands) and `check:quick` (lint and types).
3. **Set up the database** with its schema and baseline migration, following [the database package's README](packages/database/README.md#use-it-in-an-app).
4. **Build the backend in modules**, from the first one: [layers](docs/architecture.md#modules-and-layers), [HTTP API](docs/architecture.md#http-api) and the test that enforces the layers. The server, startup, `migrate` command and layer test come from [`packages/backend`](packages/backend/README.md#use-it-in-an-app).
5. **Build the PWA** with React Query, React Router and a folder per feature, as in [the frontend rules](docs/architecture.md#frontend).
6. **Build its UI from `packages/ui`.** Follow [the steps in its README](packages/ui/README.md#use-it-in-an-app), give the app its own main colour, and switch the lint rule on from the start. Screens follow [the common UI guide](docs/ui-guide.md).
7. **Add the container and its updates:** the `Dockerfile`, `compose.yaml`, commands and container test that [the update tool's README](packages/update/README.md#what-an-app-provides) lists.
8. **Add previews:** the files, tasks and container test that [the preview tool's README](packages/preview/README.md#what-an-app-provides) lists.
9. **Add `.github/workflows/<app>.yml`**, modelled on `ziva.yml`: `check:quick` on PRs and every test on `main`, triggered by `packages/` too.
10. **Write its docs:** a README, a glossary listed in `GLOSSARY-MAP.md`, and guides to its containers and previews. Add the app to the root `README.md`, and to the layout, live apps and per-app sections of this file. Create its `app:<app>` label on GitHub.
11. **Open the pull request** once everything under [Before a pull request](#before-a-pull-request) is done.
12. **Deploy it after the merge**, from the main checkout: run `mise run container:up`, then put Tailscale Serve in front of it. Later updates use `mise run container:update`.

### Names that follow from the app's name

The shared update and preview tools work these names out from the app's name, so use this pattern:

| What | Name |
| --- | --- |
| Compose project and service | `<app>` |
| Data | volume `data`, mounted at `/data` |
| Binary in the image | `/usr/local/bin/<app>` |
| Database path | `<APP>_DB`, set in the image to `/data/<app>.db` |
| Revision stamped into a build | `<APP>_VERSION` |
| Number of update backups to keep | `<APP>_BACKUP_KEEP` |
| Update backups, on the host | `$XDG_DATA_HOME/<app>/backups/` |

## Agent CLI

The standalone `ziva-cli` Go module in [`tools/cli/`](tools/cli/) uses Ziva's HTTP API at `/api`, described at `/api/openapi.json`. Keep the CLI independent of app code and databases. The [Ziva agent CLI setup guide](apps/ziva/docs/agent-cli.md) covers building and configuring the CLI and installing the skills. [The CLI's README](tools/cli/README.md) covers adding a command and the check that keeps the CLI in step with the API. Its tests run in Ziva's `mise run check`.

## Agent skills

### Issue tracker

Issues for every app live in this repo's GitHub Issues (via the `gh` CLI), labelled `app:<app>`. See `docs/agents/issue-tracker.md`.

### Triage labels

Default vocabulary: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Multi-context: `GLOSSARY-MAP.md` points to each context's `GLOSSARY.md`: one per app under `apps/<app>/`, or one per module under `apps/<app>/internal/<module>/` once an app has several (ziva: meal prep and intake; mera: plans and ledger). See `docs/agents/domain.md`.
