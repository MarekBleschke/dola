# Run ziva with Docker Compose

Use Docker Compose on macOS or Linux to keep ziva running without an open
terminal. You need Git, Docker Engine 28 or newer with Compose 2.17 or newer, and internet access for
builds. Go, Node.js and mise are not needed for normal container builds.
Images are built locally for the Docker host's architecture; ziva does not
publish registry images yet.
The Compose minimum is for the build, which takes the repository's `packages/`
folder as a second, named context; check yours with `docker compose version`.
The Engine minimum avoids an older [localhost port publishing issue](https://docs.docker.com/engine/network/port-publishing/)
that allowed access from other machines on the same local network.

## Install and start

**Already have a ziva database?** Complete [Use your existing database path](#use-your-existing-database-path)
before the first `up` command. The default named volume starts with an empty
database; it does not discover or import your host database automatically.

```sh
git clone https://github.com/MarekBleschke/dola.git
cd dola/apps/ziva
docker compose up -d --build
docker compose ps -a
docker compose logs --tail 100 ziva
```

Open <http://127.0.0.1:8580>. The build compiles the frontend, embeds it in the Go
binary, and runs the binary as an unprivileged user. No open terminal is needed.
First start creates an empty database in the `ziva_data` Docker volume. Container
restarts, removal and rebuilds retain this volume. Keep the Compose project name
(`ziva`) unchanged: a different name selects a different volume.

For access from a device, install Tailscale on the **host**, then follow the
[Tailscale Serve setup](../README.md#expose-with-tailscale-serve). The container
listens on all its interfaces, but Compose publishes it **only on host localhost**.
Keep that port mapping: ziva has no authentication and must never be public.
The non-loopback-listener warning inside the container is expected.

On Linux, enable Docker Engine at boot. On macOS, enable Docker Desktop's
**Start Docker Desktop when you sign in** setting; macOS startup requires login.
See Docker's [Linux startup instructions](https://docs.docker.com/engine/install/linux-postinstall/)
and [Desktop settings](https://docs.docker.com/desktop/settings-and-maintenance/settings/).
The `always` policy restarts ziva after a crash or Docker daemon restart. A manual
stop lasts until an explicit start or **any** Docker daemon restart, including reboot.

## Start, stop and inspect

Run these commands from the checkout containing `compose.yaml` and any override.

```sh
docker compose stop                  # Stop; retain the container and data
docker compose start                 # Start the existing container
docker compose restart               # Restart the existing container
docker compose logs --tail 100 ziva   # Recent logs
docker compose logs -f ziva           # Follow logs; Ctrl-C only exits the viewer
docker compose ps -a                 # Include stopped containers
```

Logs use Docker's rotating `local` driver. Stop allows 30 seconds before a forced
kill, exceeding ziva's 15-second request-drain limit. For backups and updates,
use `docker compose down` instead of `stop`: removing the container prevents Docker
from restarting it during the operation. **Never add `--volumes` or `-v` to `down`
unless you intend to delete the database.** Avoid pruning the data volume too.

If mise is installed, these shortcuts are available:

| Task | Action |
| --- | --- |
| `mise run container:build` | Build without starting |
| `mise run container:up` | Build and start in the background |
| `mise run container:down` | Shut down and preserve data |
| `mise run container:update` | `git pull`, rebuild, rehearse the migration, back up the database to the host, migrate, then restart with the new image |
| `mise run container:logs` | Follow the last 100 log lines and new output |
| `mise run container:status` | Show running and stopped containers |
| `mise run test:containers` | Run isolated container integration checks |

The container checks remain separate from `mise run check` because they require Docker. `mise run check:all` runs both, plus the browser tests.

## Configuration

Set `ZIVA_LOCALE` and `ZIVA_ALLOWED_HOSTS` in your shell or a local `.env` file:

```dotenv
ZIVA_LOCALE=pl
ZIVA_ALLOWED_HOSTS=pantry.lan
```

The locale defaults to `C` (language-neutral sorting); the host's locale is not
automatically inherited. Tailscale `*.ts.net` hosts are already accepted.
Reapply environment changes with `docker compose up -d`. `.env` files and local
data are excluded from the image build context. Keep local configuration out of Git.

## Use your existing database path

Stop the foreground ziva process cleanly first and back up its database.
Only one ziva process may use that database at a time.

Put its **absolute parent directory** and your numeric user and group IDs in `.env` in
`apps/ziva/` of the checkout. Git ignores that file, so your paths stay on your machine:

```sh
cat >> .env <<EOF
ZIVA_DATA=$HOME/.local/share/ziva
ZIVA_UID=$(id -u)
ZIVA_GID=$(id -g)
EOF
mise run container:up
```

`compose.yaml` then mounts that folder at `/data` instead of the named volume. The
database must be named `ziva.db`: a missing file causes ziva to create an empty one.

`container:up` and `container:update` stop before changing anything when the folder
doesn't exist, or when ziva's container keeps its data somewhere else than it would now.
So a lost or mistyped `ZIVA_DATA` can't start ziva on an empty or old database. Plain
`docker compose up` has no such check, and neither has a start after `container:down`,
when there is no container to compare with.

A `compose.override.yaml` that mounts the folder keeps working. To drop it, add
`ZIVA_DATA` to `.env` and then delete the override.

On both macOS and Linux the foreground default is
`$XDG_DATA_HOME/ziva/ziva.db` when `XDG_DATA_HOME` is absolute, otherwise
`~/.local/share/ziva/ziva.db`. A host `ZIVA_DB` or `--db` may have selected another
path. The host path stays unchanged; only the container sees it under `/data`.
Mount the whole directory, including SQLite WAL/SHM companions, rather than just
the database file.

Use an ordinary non-root host user that owns the database and can write its
directory. No `chown` or broadening of database permissions is needed. Docker
Desktop must have access to the host directory. Keep it outside iCloud, Dropbox,
OneDrive and other synced folders: container paths can hide such locations from
ziva's warning checks. Removing `ZIVA_DATA` switches back to the named volume;
it does not transfer data between storage options.

## Put the Catalog in ziva's data

The Catalog (product data for Foods) is a read-only file of about 1.5 GB. It is
reference data, not ziva data: it is not in the database, not covered by the
backup commands below, and can always be rebuilt. Build it on the host (needs mise,
about 3 GB of free RAM and about 6 GB of disk for dumps plus the result):

```sh
mise run catalog:download
mise run catalog:build
```

Then copy it next to the database as `catalog.sqlite` (the default Catalog path inside
the data directory). ziva can keep running:

```sh
mise run catalog:install
```

It asks ziva's container where its data is, so it works with the named volume and with a
host folder, and prints where the file went. It copies to a temporary name and renames,
so there must be room for both files for a moment. It builds no image and restarts no
container, so it is safe from a worktree.

To rebuild, rerun the two `mise` commands (the download is skipped for files that are
complete; `mise run catalog:download -- --force` fetches them again) and
`mise run catalog:install`. Foods already copied from the Catalog are never changed by a
rebuild. ziva notices the new file on the next search, with
no restart. Without the file, food search covers only your own foods.

## Back up

These commands work for **both storage options**, including a custom filename.
Keep `.env` and any override in place for every Compose command.
The helper uses the same image, mount and database path as ziva, with no server
or published ports. Choose a destination outside the live database directory.

First shut down and inspect the output for a clean exit. If shutdown required a
forced kill or reported a database-close error, do not copy: start the same
version and repeat a clean shutdown first.

```sh
docker compose down
```

Then copy to a temporary file and publish the backup only after a successful read:

```sh
(
  set -eu
  umask 077
  backup="$PWD/ziva-backup-$(date +%Y%m%d-%H%M%S).db"
  test ! -e "$backup"
  partial="$(mktemp "$PWD/.ziva-backup.XXXXXX")"
  trap 'rm -f "$partial"' EXIT
  docker compose run --rm --no-deps -T --entrypoint /bin/sh ziva -eu -c '
    test -f "$ZIVA_DB"
    test ! -e "${ZIVA_DB}-wal"
    test ! -e "${ZIVA_DB}-shm"
    cat "$ZIVA_DB"
  ' > "$partial"
  test -s "$partial"
  mv "$partial" "$backup"
  printf 'Backup saved: %s\n' "$backup"
)
```

If the command fails, leave ziva down and resolve the error; do not continue an
update or restore. The WAL/SHM checks deliberately refuse a copy that might
require recovery. Store a successful backup safely, then resume when ready:

```sh
docker compose up -d
```

## Restore

Use a backup compatible with the checked-out schema. **Restoring replaces the
current database.** Back up the current database first using the procedure above,
and leave ziva down. Set `backup` to the actual file you want to restore:

```sh
(
  set -eu
  backup=/absolute/path/to/ziva-backup.db
  test -s "$backup"
  docker compose run --rm --no-deps -T --entrypoint /bin/sh ziva -eu -c '
    test ! -e "${ZIVA_DB}-wal"
    test ! -e "${ZIVA_DB}-shm"
    umask 077
    temporary="$(mktemp "${ZIVA_DB}.restore.XXXXXX")"
    trap '\''rm -f "$temporary"'\'' EXIT
    cat > "$temporary"
    test "$(head -c 15 "$temporary")" = "SQLite format 3"
    mv "$temporary" "$ZIVA_DB"
  ' < "$backup"
)
```

Only after this succeeds, run `docker compose up -d` and inspect the logs. ziva
refuses incompatible schemas rather than migrating them automatically. If startup
fails, run `docker compose down` while resolving it; retain your pre-restore backup.

## Update code or frontend

Both are rebuilt by the same command; no separate frontend deployment is needed.
Pending schema migrations are applied by the same command too.

1. Run `mise run container:update`. It uses the same Compose project, override
   and `.env` as the other tasks, and:
   1. tags the image ziva runs now as `ziva:previous`;
   2. runs `git pull --ff-only` and builds the new image while ziva keeps
      running, stamped with `tools/version.sh` as `container:up` does;
   3. rehearses: takes a read-only online snapshot of the live database, the
      way [previews](previews.md) do, and runs the new image's `ziva migrate`
      on it while ziva keeps running;
   4. stops ziva with `docker compose stop`, checks that it exited with status 0,
      then runs `docker compose down`;
   5. copies the stopped database to the [backups folder](#backups-taken-by-updates),
      with the checks of the backup procedure above;
   6. runs `docker compose run --rm ziva migrate` with the new image and ziva's
      mounts, which applies every pending migration in one transaction (see
      [Schema changes and migrations](../README.md#schema-changes-and-migrations));
   7. starts the new build.

   Its output names the backup, the migration versions the database moved from
   and to, and the revision now running. It reads them from
   `ziva migrate --json`, a single JSON line meant for scripts. With no pending migrations, the
   rehearsal and the migration report nothing to do and the update carries on.
   If ziva wasn't running (first install, or after `down`), it skips the
   rehearsal, still builds, backs up and migrates the database if there is one,
   and starts. If a build or the rehearsal fails, the update stops there and ziva
   keeps running the old build on an untouched database; after a failed
   rehearsal it removes the new build's image, which nothing names any more. If
   ziva didn't shut down cleanly (it exited with a status other than 0 when
   stopped, for example because it was killed, or it left `-wal`/`-shm` files
   beside the database), the update takes no backup, migrates nothing, starts
   `ziva:previous` again and stops. Opening the database recovers it as after a
   crash; repeat the update once ziva stops cleanly.

   If the real migration fails, the database is unchanged, because the
   migration runs in one transaction. The update starts `ziva:previous` again and
   says that the checkout is ahead of the running build, naming the backup. It
   removes the new build's image too. Fix
   or report the migration; until then the checkout and the running build
   differ, and `container:up` would build the checkout and fail to start on the
   older database.

   If copying the database to the backups folder fails, for example because the
   disk is full or the folder isn't writable, the update stops there and ziva
   stays stopped. Nothing was migrated, so the database is unchanged. Fix the
   cause, start the previous build again, then repeat the update:

   ```sh
   docker tag ziva:previous ziva-ziva   # the new build has taken this name
   docker compose up -d --no-build
   mise run container:update
   ```

   Don't skip the first two commands: the update would take the new build for the
   one that was running, name the backup after it and lose `ziva:previous`.
2. Check it runs:

   ```sh
   docker compose ps -a
   docker compose logs --tail 100 ziva
   ```

3. Open the app and check your recipes and plans. An installed app picks
   up the new frontend by itself: it looks for one whenever it comes to the
   foreground, and reloads once the new version is ready, waiting while you are
   typing, holding a row, or have an edit that is not saved yet. The version
   shows at the bottom of every page. When the
   server runs another version, the label names it and adds "Will update
   automatically." (or "Reload to get it." where no service worker is watching,
   such as the Vite dev server). An offline device keeps its cached version until
   it reconnects.

The image version (stamped into both the binary and the web bundle) defaults to
`dev` for plain `docker compose` unless `ZIVA_VERSION` is provided; the
`mise run container:build` and `container:up` tasks default it to
`git describe --tags --always --dirty` instead. A Git hash identifies committed
builds, so commit local edits first if you need that identity.
If a build fails, the data volume remains available: fix the build or return to the
previous revision.

To roll back an update that succeeded, for example because the new build damages
data: check out the revision named in the backup, **build it without starting**
using `mise run container:build`, restore that backup with the
[restore procedure](#restore) (it shuts ziva down first), then start with
`docker compose up -d`. There are no down migrations: the backup is the way back.

### Backups taken by updates

Every `container:update` that finds a database copies it, stopped, to
`$XDG_DATA_HOME/ziva/backups/` (`~/.local/share/ziva/backups/` when
`XDG_DATA_HOME` is unset or relative), on the host and outside the Docker volume,
so removing the volume doesn't take them with it. Each is named
`ziva-<UTC time>-v<version>-<revision>.db`, such as
`ziva-20261206T174659Z-v3-a47c208.db`, where the version is the database's
migration version and the revision is the build that was running: check that revision out to pair it
with the backup. The backup is taken before the migration, so it matches that
revision. A backup appears only once the whole copy succeeded,
and is readable by your user only.

The update keeps the newest 20 backups and deletes older ones. Set
`ZIVA_BACKUP_KEEP` in your shell or `.env` to keep another number (the shell wins). Only files
named like the update's backups are counted or deleted; anything else in the
folder is left alone. Updates are the only automatic backups: use the
[backup procedure](#back-up) for one at any other time.

### First update after the update tool moved to `packages/`

The update tool now lives in `../../packages/update/`. A checkout from before that has
the old tool already loaded when it pulls this change, and the old tool can't
read what the new `ziva migrate --json` prints. So pull first, this one time:

```sh
git pull --ff-only
mise run container:update
```

### Old `vhash` backups

Backups named `ziva-<UTC time>-vhash-<revision>.db` are from before numbered
migrations and hold a schema hash instead of a version. They still count as
backups of the update and are pruned like the others, but ziva now refuses them.
Only a revision from before that support was removed can open one; `8b9962d` is
the last on `main`. To use one:

1. Check out `8b9962d` and run `mise run container:build`.
2. Restore the backup with the [restore procedure](#restore), leaving ziva down.
3. Run `docker compose run --rm ziva migrate`, which gives it a version.
4. Check out `main` again and run `mise run container:update`.

### First update after the move to `apps/ziva/`

ziva now lives in `apps/ziva/` of a repository that holds several apps. The
Compose project is still named `ziva`, so the `ziva_data` volume and its
database carry over. Once, on a checkout from before the move:

1. From the checkout root, run `docker compose down` while the old
   `compose.yaml` is still there, then `git pull --ff-only`.
2. Move any local `compose.override.yaml` and `.env` from the checkout root into
   `apps/ziva/`. Compose reads them only from the directory it runs in.
3. Run every later command, including `mise trust mise.toml` and
   `mise run container:up`, from `apps/ziva/`.
4. On macOS with scheduled preview cleanup, rerun `mise run preview:schedule`
   from `apps/ziva/` in the main checkout: the old job points at the removed
   `tools/preview/preview.py`.

## Verify changes to the container setup

Run `python3 tools/containers/test.py` with Docker running. It builds the image
and checks the UI/API, shutdown, rebuild persistence, and the documented backup
and restore commands, `catalog:install` and the data check for both storage options.
`python3 tools/containers/update_test.py`
runs the [shared test](../../../packages/update/README.md#the-container-test) of `container:update` (with `--skip-pull`, and `--context` to build this checkout):
a first install, an update that backs up, retention, an update while ziva is down,
leftover WAL files and a bind-mounted `/data`, with backups in a temporary folder.
It then builds "new" images from copies of the checkout that add a migration, and
covers a failed rehearsal, a failed real migration and a successful one on the
bind mount, then a successful one on the named volume and a stop that kills ziva.
`python3 tools/containers/preview_test.py` runs the shared test of the
[previews](previews.md), beside a disposable app instead of your own.
All three share their Compose isolation in `../../packages/update/isolated.py`.
`mise run test:containers` runs all three at the same time. Each uses its own Compose
project, random localhost port and temporary host data, then removes its own
test containers, images and volume. CI runs this on Ubuntu too.
