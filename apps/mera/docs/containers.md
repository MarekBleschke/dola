# Deploy Mera

Run `mise run container:up` from `apps/mera/`. Compose publishes Mera on loopback at port `8581` under the project `mera` and stores its database in the `mera_data` volume. Use [`mise run container:update`](#update) to pull changes and rebuild the service.

You need Docker Compose 2.17 or newer, because the build takes the repository's `packages/` folder as a second, named context. Check yours with `docker compose version`.

A database from before numbered migrations can't be converted: [recreate it](#databases-from-before-numbered-migrations).

## Private HTTPS on a phone and computer

Join the deployment machine, phone and computer to the same tailnet. Mera relies on the tailnet for access, so grant the owner’s devices access to the deployment machine on TCP port `8581`. Enable HTTPS certificates in the tailnet if Serve prompts for them. [Tailscale Serve setup](https://tailscale.com/docs/features/tailscale-serve)

On the deployment machine, confirm that Serve port `8581` is available, then forward it to Mera. Ziva uses Serve port `8580`.

```sh
tailscale serve status
tailscale serve --bg --https=8581 http://127.0.0.1:8581
tailscale serve status
```

Open the printed HTTPS URL on the computer and phone, including the port. Use the browser’s home screen or install menu to install the PWA. Mera accepts loopback and Tailscale hostnames. Set `MERA_ALLOWED_HOSTS` to a space-separated list of additional trusted hostnames if needed. Keep the port published on loopback and use Serve for tailnet access. [Tailscale Serve command reference](https://tailscale.com/docs/reference/tailscale-cli/serve)

On the phone, open **Budżet** and **Salda**, and use a test month to check a figure and record a PLN amount. To check recovery, briefly disconnect while entering a test amount and keep the screen open. Mera shows **Zapis niepotwierdzony** when it cannot confirm the save. After reconnecting, Mera checks the save. Use **Sprawdź zapis** if the connection returned without a browser reconnect event. **Ponów zapis** is available after Mera checks that the original save has not committed. Check that the saved figure persists after reloading. As a separate access check, disable Tailscale on the phone and verify that it cannot load financial figures.

Financial figures always load from Mera. The app shell can open offline, and typed edits live only in the open screen. Reloading or closing it may discard an edit that has not reached Mera.

To disable the example Serve listener, run `tailscale serve --https=8581 off` on the deployment machine.

## Update

Run `mise run container:update` from `apps/mera/`. It uses the same Compose project, override and `.env` as `container:up`, and:

1. tags the image Mera runs now as `mera:previous`;
2. runs `git pull --ff-only` and builds the new image while Mera keeps running, stamped with the Git revision;
3. rehearses: runs the new build's `mera migrate` on a snapshot of the live database;
4. stops Mera, and checks that it exited cleanly;
5. copies the stopped database to the [backups folder](#backups-taken-by-updates);
6. runs the new build's `mera migrate` on the database, which applies every pending migration in one transaction;
7. starts the new build.

It prints the backup's path, the schema versions the database moved between and the revision now running. If Mera wasn't running, it skips the rehearsal. If there is no database yet, it only builds and starts.

| What goes wrong | What the update does |
| --- | --- |
| The build or the rehearsal fails | Stops there. Mera keeps running the old build, and its database is untouched. |
| Mera doesn't stop cleanly | Takes no backup, migrates nothing and starts the previous build again. Update again once Mera stops cleanly. |
| Copying the database to the backups folder fails, for example because the disk is full or the folder isn't writable | Stops there. Nothing was migrated, so the database is unchanged, but Mera stays stopped. [Start it again](#after-a-failed-backup-copy). |
| The migration fails | The database is unchanged. The previous build starts again, and the output names the backup. |

After a failure the checkout is ahead of the running build. Don't run `container:up` until the problem is fixed: it builds the checkout, which may refuse the older database.

Mera gives requests 15 seconds to finish when it stops, and Compose waits 30 seconds before killing it.

Mera never migrates at startup. It refuses a database at another schema version, and leaves the file unchanged. `docker compose logs mera` then says what to do. To see a build's revision and schema version, run `docker compose exec mera mera --version`.

### After a failed backup copy

Fix the cause, start the previous build again, then repeat the update:

```sh
docker tag mera:previous mera-mera   # the new build has taken this name
docker compose up -d --no-build
mise run container:update
```

Don't skip the first two commands. The update would take the new build for the one that was running, name the backup after it and lose `mera:previous`.

### Backups taken by updates

Every update that finds a database copies it to `$XDG_DATA_HOME/mera/backups/` on the host, or `~/.local/share/mera/backups/` when `XDG_DATA_HOME` is unset. A backup is named `mera-<UTC time>-v<schema version>-<revision>.db`, after the build that was running.

**Backups hold your real finances and aren't encrypted**, just like the live database. Only your user can read them. Keep them out of synced or shared folders, and use disk encryption on the host.

The newest 20 are kept. Set `MERA_BACKUP_KEEP` in your shell or `.env` to keep another number. Other files in the folder are left alone.

Updates are the only automatic backups. To take one at any other time, shut Mera down and copy its database:

```sh
docker compose down
(
  set -eu
  umask 077
  backup="$PWD/mera-backup-$(date +%Y%m%d-%H%M%S).db"
  test ! -e "$backup"
  partial="$(mktemp "$PWD/.mera-backup.XXXXXX")"
  trap 'rm -f "$partial"' EXIT
  docker compose run --rm --no-deps -T --entrypoint /bin/sh mera -eu -c '
    test -f "$MERA_DB"
    test ! -e "${MERA_DB}-wal"
    test ! -e "${MERA_DB}-shm"
    cat "$MERA_DB"
  ' > "$partial"
  test -s "$partial"
  mv "$partial" "$backup"
  printf 'Backup saved: %s\n' "$backup"
)
docker compose up -d
```

If the copy fails, Mera didn't stop cleanly. Start it, shut it down again and repeat. This backup lands in the current folder, so move it out of the checkout.

### Restore a backup

**Restoring replaces the current database.** Back it up first if you may need it.

1. Check out the revision in the backup's name and run `mise run container:build`. It builds without starting Mera. Skip this if the backup has the schema version of the build you have.
2. Run `docker compose down`.
3. Set `backup` to the file and restore it:

```sh
(
  set -eu
  backup=/absolute/path/to/mera-backup.db
  test -s "$backup"
  docker compose run --rm --no-deps -T --entrypoint /bin/sh mera -eu -c '
    test ! -e "${MERA_DB}-wal"
    test ! -e "${MERA_DB}-shm"
    umask 077
    temporary="$(mktemp "${MERA_DB}.restore.XXXXXX")"
    trap '\''rm -f "$temporary"'\'' EXIT
    cat > "$temporary"
    test "$(head -c 15 "$temporary")" = "SQLite format 3"
    mv "$temporary" "$MERA_DB"
  ' < "$backup"
)
```

4. Once that succeeds, run `docker compose up -d` and check `docker compose logs mera`.

There are no down migrations, so this is also how to roll back an update. To move forward again, check out `main` and run `mise run container:update`.

### Databases from before numbered migrations

Mera used to change its schema at startup and stored no version. Mera now refuses such a database, previews included. There is no conversion, so delete it and start with a new one.

Don't use `container:update` for this step: the old build doesn't know `--version`, which the update asks it for, and starts a server instead of answering. Once, from `apps/mera/`:

```sh
git pull --ff-only
docker compose down --volumes   # deletes Mera's database
mise run container:up
```

## Verify changes to the container setup

`mise run test:containers` runs the shared tests of [`container:update`](../../../packages/update/README.md#the-container-test) and of the [previews](previews.md) on Mera. It needs Docker. It uses its own Compose projects, ports, volumes and backups folder, and removes them afterwards.
