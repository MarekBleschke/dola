# Previews of a worktree

A preview runs one worktree's build beside the main ziva, on the same host, so a
change can be tried from a phone before it merges. Each preview has its own
container, its own test database and its own HTTPS port on the host's Tailscale
name. The main ziva, its database and its installed phone app are left alone.

You need what the [Docker Compose guide](containers.md) needs, plus mise, a
running Tailscale with Serve set up as in the [README](../README.md#expose-with-tailscale-serve),
and optionally `gh` for cleanup by pull request state.

## Commands

Run them from `apps/ziva/` in the worktree you want to preview. They touch Ziva's
previews only: [Mera's](../../mera/docs/previews.md) have commands of their own. The tool
is shared, in [`packages/preview`](../../../packages/preview/README.md).

| Task | Action |
| --- | --- |
| `mise run preview:up` | Build this worktree, give it a fresh copy of main's database, expose it and print its URL |
| `mise run preview:up --keep-data` | Rebuild without replacing the preview's database |
| `mise run preview:down` | Remove this worktree's preview, its database and its port |
| `mise run preview:down <slug>` | Remove another preview by the name `preview:list` shows; `--all` removes every Ziva preview |
| `mise run preview:list` | Show every preview with its URL, branch, version and data |
| `mise run preview:gc` | Remove previews whose worktree is gone or whose pull request is closed or merged |

`preview:up` prints the address on its last lines:

```text
Preview ready: https://<machine>.<tailnet>.ts.net:8601
  version  a47c208-preview
  data     snapshot of main, already at migration 1
  remove   mise run preview:down pwa-update-flow-version-1c2f
```

Running it again rebuilds the same preview at the same address. The build uses
the worktree's files as they are, including uncommitted changes. The version
ends in `-preview` and shows in the app's version label, so the phone can
confirm which build it runs. At most five Ziva previews run at once, on ports 8601–8605. The sixth
`preview:up` names the running ones and stops.

Open the address in a browser tab on the phone. A preview has its own port and
so its own origin: its service worker, offline cache and settings are separate
from the installed ziva. Skip **Add to Home Screen** for previews, because the
icon outlives the preview.

## Test database

Each `preview:up` replaces the preview's database, in this order of preference:

1. **A snapshot of main.** A helper container copies the running main database
   with SQLite's online backup. It opens the database read-only and main keeps
   running. The copy lives in the preview's own Docker volume; nothing a preview
   does reaches the main database. When the worktree has migrations main's
   database lacks, the worktree image's `ziva migrate` brings the copy up to date,
   however many numbered migrations are pending, so a schema change previews on
   your real data.
2. **Made-up data.** When main isn't running, or any step of the copy fails (such as
   a snapshot too old or too new for the worktree, or a failed migration), the preview
   starts empty and `tools/preview/seed.json` is loaded through the API: four
   recipes, a current plan and a grocery list.

The `data` line of the output says which one happened and why: it names the
migration numbers the snapshot moved from and to, or the reason for the fallback. After
`--keep-data` it names the data that was kept. The snapshot
comes from the Compose project named `ziva`; set `ZIVA_PREVIEW_MAIN_PROJECT` if
yours has another name.

## Cleanup

`preview:down` deletes the container, the database volume, the image and the
Serve port. `preview:gc` does the same for every preview whose worktree
directory no longer exists or whose branch has pull requests and none of them
open, and releases Serve ports in Ziva's range (8601–8605) that no Ziva preview
uses. Every `preview:up` runs it first.

If you stop `preview:up` while it replaces the data, it deletes the unfinished
preview and its database. If it was killed before it could, `preview:gc` and
`preview:down --all` delete the database it left.

To collect previews daily without anyone asking, run this once from the main
checkout on macOS after this tooling is merged there:

```sh
mise run preview:schedule
```

It installs a launchd job that runs `gc` at 04:00 with the Python mise
installed for this checkout, and logs to
`~/Library/Logs/ziva-preview-gc.log`. Remove it with
`launchctl bootout gui/$(id -u)/com.ziva.preview-gc` and delete
`~/Library/LaunchAgents/com.ziva.preview-gc.plist`. Run it again after changing
the pinned Python version, since the job keeps the interpreter's path.

## Limits

- Previews are as private as the main ziva: tailnet devices only, no authentication.
- A snapshot preview holds a copy of your real data until it is removed.
- The host must be on with Docker running. A preview restarts with Docker.
- A snapshot that is newer than the worktree (main has migrations the worktree lacks) falls back to made-up data.
