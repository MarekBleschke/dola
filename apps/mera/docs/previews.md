# Previews of a worktree

A preview runs one worktree's build beside the live Mera, on the same host, so that a change can be tried on a phone before it merges. It has its own container, database and HTTPS port on the host's Tailscale name. The live Mera, its database and its installed phone app are left alone.

You need what the [container guide](containers.md) needs, plus mise and a running Tailscale with Serve. `gh` is optional, for cleanup by pull request state.

## Commands

Run them from `apps/mera/` in the worktree you want to preview. They touch Mera's previews only: Ziva's have commands of their own.

| Task | Action |
| --- | --- |
| `mise run preview:up` | Build this worktree, start it on made-up data and print its URL |
| `mise run preview:up --live-data` | The same, on a copy of the live database |
| `mise run preview:up --keep-data` | Rebuild without replacing the preview's data |
| `mise run preview:down` | Remove this worktree's preview, its database and its port |
| `mise run preview:down <slug>` | Remove another preview by the name `preview:list` shows. `--all` removes every Mera preview |
| `mise run preview:list` | Show every Mera preview with its URL, branch, version and data |
| `mise run preview:gc` | Remove previews whose worktree is gone or whose pull request is closed or merged |
| `mise run preview:schedule` | Run `preview:gc` every day at 04:00. Run it once, from the main checkout, on macOS |

`preview:up` ends with the address and the data it runs on:

```text
Preview ready: https://<machine>.<tailnet>.ts.net:8701
  version  a47c208-preview
  data     made-up data
  remove   mise run preview:down month-picker-1c2f
```

Running it again rebuilds the preview at the same address, from the worktree's files as they are. At most five Mera previews run at once, on ports 8701 to 8705.

Open the address in a browser tab on the phone, and don't add it to the home screen: the icon would outlive the preview. If a rebuilt preview looks unchanged, close the tab and open it again, because the PWA shows its cached copy first.

## Which data it has

The `data` line always says which one it is, and `preview:list` repeats it:

| `data` line | What the preview holds |
| --- | --- |
| `made-up data` | Invented data only. Nothing was read from the live Mera |
| `snapshot of main, …` | A copy of your live database, with the migrations it went through |
| `made-up data (<reason>)` | Invented data, because the live copy failed for that reason |
| `kept from the previous run: …` | What `--keep-data` left in place |

**Made-up data** is the default, and the only data for tests and agents' screenshots. It fills all four screens: long names, large amounts, missing values, a skarbonka shortfall, skarbonki with a target that is on its way, overdue or reached, balances with transactions, an item without a balance and a weekly budget entry. Its dates follow from the current month. The month before is finished, and the current one is half filled in.

**`--live-data`** is for the owner. SQLite's online backup copies the live database, opened read-only, while Mera keeps running, and the worktree's `mera migrate` brings the copy up to date. Nothing done in the preview reaches the live database. The copy holds real finances until the preview is removed, so an agent starts it and passes on the URL and the `data` line, and never opens it, takes screenshots of it, or reads its database or API. The live app is the Compose project `mera`. Set `MERA_PREVIEW_MAIN_PROJECT` if yours has another name.

## Made-up data without Docker

For screenshots, load the same data into a Mera you start yourself, on a new database and a port of its own:

```sh
(
  set -e
  mise run build
  folder="$(mktemp -d)"
  MERA_ADDR=127.0.0.1:18781 MERA_DB="$folder/mera.db" ./bin/mera 2> "$folder/log" &
  server=$!
  for _ in $(seq 50); do
    grep -q "mera is running" "$folder/log" && break
    sleep 0.1
  done
  grep -q "mera is running" "$folder/log" || { cat "$folder/log"; kill "$server" 2>/dev/null || true; exit 1; }
  mise run data:made-up 18781
  echo "Ready on http://127.0.0.1:18781. Stop it with: kill $server"
)
```

Open the address only after `Ready`. Without it, whatever answers on that port is not this Mera and may hold real finances: use another port instead.

`data:made-up` refuses port 8581, which is the live Mera's, and any Mera that already holds data.

The data is in [`tools/madeup/load.go`](../tools/madeup/load.go). A test loads it in every month of a year and checks what each screen shows. Invent everything you add: no name or amount may come from the live app or `export-data/`.

## Cleanup

`preview:down` deletes the container, the database volume, the image and the Serve port. `preview:gc` does that for finished worktrees, and releases Serve ports from 8701 to 8705 that no Mera preview uses. Every `preview:up` runs it first.

If you stop `preview:up` while it replaces the data, it deletes the unfinished preview and its database. If it was killed before it could, `preview:gc` and `preview:down --all` delete the database it left.

The daily job logs to `~/Library/Logs/mera-preview-gc.log`. Remove it with `launchctl bootout gui/$(id -u)/com.mera.preview-gc`, then delete `~/Library/LaunchAgents/com.mera.preview-gc.plist`. Run `preview:schedule` again after changing the pinned Python version, because the job keeps the interpreter's path.

Previews are as private as the live Mera: tailnet devices only, no authentication.
