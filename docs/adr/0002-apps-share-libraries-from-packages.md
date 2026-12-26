---
status: accepted
---

# Apps share unversioned libraries from `packages/`

Mera needs the same numbered migrations and the same update with a backup that Ziva has. That code guards real data, and fixing it in two copies invites them to drift. Apps may now import shared libraries from `packages/`. They still never import each other.

- Packages have no versions. An app always uses the package as it stands in the same commit.
- An app's `go.mod` points at a Go package with a `replace` directive. There is no `go.work`, so each app still builds alone.
- An app's `package.json` points at the UI library with a `file:` path, which npm links. There is no root `package.json` or npm workspace, so each app still installs and builds alone. React is the library's peer dependency. Each app resolves it from its own `node_modules`, so only one copy loads even when the library's development packages are installed.
- Shared Python tools are plain scripts that an app runs or imports by path. They have no install step.
- A change to a package keeps every app's checks green in the same pull request. See [ADR 0001](0001-full-tests-run-locally-github-lints.md) for what runs where.
- A package names no app outside examples and tests. An app passes in what differs, or it follows from the app's name.

## Considered Options

- **Keep copying**: right for small helpers, and still the default for them. The migration and update code is hundreds of lines where a mistake loses data.
- **Versioned packages**: an app could wait to upgrade, but one person would maintain releases and several live versions.
- **A `go.work` file**: no `replace` lines, but every app's build then depends on the whole workspace.
- **An npm workspace**: one install and one lockfile, but every app's install and image build then depend on the other apps' `package.json` files.
- **The repository root as the Docker build context**: simpler Dockerfiles, but a build could then see the other apps and their private files.

## Consequences

- Image builds take `packages/` as a second, named build context, which needs Docker Compose 2.17 or newer.
- A change in `packages/` triggers every app's workflow, and needs `check:all` in every app before the pull request.
- Sharing stays the exception: code moves to `packages/` when a second app needs it and two copies would be risky. The UI library is the planned exception: both apps are meant to look and behave as one family, so a widget starts there, before a second app uses it.
