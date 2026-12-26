# packages/update

The tools behind every app's `mise run container:update`. They're plain Python with nothing to install. See [ADR 0003](../../docs/adr/0003-numbered-migrations-in-every-app.md) for why an update works this way.

```sh
python3 ../../packages/update/update.py --app <name> [--skip-pull] [--context <dir>]
```

| File | What it is |
| --- | --- |
| `update.py` | The update: pull, build, rehearse on a snapshot, stop, back up, migrate, start |
| `app.py` | `App(name)`: every name that follows from the app's |
| `snapshot.py` | Copies a running app's database and runs its `migrate`. [`packages/preview`](../preview/README.md) uses it too, and an app's own tools can import it |
| `container_test.py` | `check_update(app, records, group, schema)`: drives the update with Docker, in a disposable project |
| `side_by_side.py` | Runs an app's container tests at the same time and fails if any of them does |
| `refuse-in-worktree.sh` | Stops an app's `container:build` and `container:up` in a git worktree, where they would replace the live app's image |
| `isolated.py` | Points an app's `compose.yaml` at a disposable project, for container tests |

## What an app provides

There is no config file. For an app named `pantry`:

- `apps/pantry/compose.yaml` has a service `pantry` that keeps its database in the named volume `data`, mounted at `/data`.
- Its build has the argument `VERSION`, filled from `PANTRY_VERSION`, and the extra context `packages: ../../packages`.
- The image has `/bin/sh` and `/usr/local/bin/pantry`, the binary as entrypoint, and sets `PANTRY_DB`, normally `/data/pantry.db`.
- `pantry --version` prints `pantry <revision>` first.
- `pantry migrate --json` takes `--db` or `PANTRY_DB`, and prints one line: `{"db": "/data/pantry.db", "from": 2, "to": 5}`. It exits with a status other than 0 on failure, with the reason on stderr.
- Stopping the container exits with status 0 and leaves no `-wal` file. Its `stop_grace_period` is longer than the app lets requests finish.
- `tools/version.sh` prints the revision to stamp into the build, or `PANTRY_VERSION` when that is set.

Backups go to `$XDG_DATA_HOME/pantry/backups/` (default `~/.local/share/pantry/backups/`). The newest 20 are kept, or `PANTRY_BACKUP_KEEP`, from the shell or the app's `.env`.

## The container test

An app's `test:containers` task runs a short script of its own, which tells the shared test how to add and read a record. It runs the script twice, beside the app's other container tests, through `side_by_side.py`: once with the data in a `volume` and once in a host `folder`. Each run has a Compose project of its own. [Ziva's](../../apps/ziva/tools/containers/update_test.py) is an example. `check_update` takes the `App`, an object with the methods `Records` describes in `container_test.py`, the group (`volume` or `folder`), and the path of the app's `schema.sql`.

The unit tests need no Docker: run `mise run check` from `packages/`.
