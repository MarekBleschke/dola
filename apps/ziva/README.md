# ziva

**Private network only.** ziva has no authentication. Run it only on a private network you trust, such as your Tailscale tailnet. Never expose it publicly or port-forward it.

ziva is a single-user, self-hosted meal-prep app. Author recipes and plans, cook from prep guides and manage saved grocery lists on any device. One Go binary embeds the web UI and stores your data in SQLite.

## Requirements

For background operation, follow the [Docker Compose guide](docs/containers.md).
It covers macOS and Linux, existing database paths, updates, and backups without
requiring Go or Node.js on the host. The instructions below build and run directly.

- A macOS or Linux, Git, curl, and internet access for the build.
- [mise](https://mise.jdx.dev/getting-started.html) to install the pinned Go, Node.js, Python and API tooling.

- [Tailscale](https://tailscale.com/download) installed and connected on the computer and the device that opens ziva, signed into the same tailnet.
- In the Tailscale admin console's **DNS** page, enable **MagicDNS**, then under **HTTPS Certificates** select **Enable HTTPS**.

## Build

```sh
git clone https://github.com/MarekBleschke/dola.git
cd dola/apps/ziva
```

```sh
mise trust mise.toml
mise install
mise run build
```

The build installs frontend dependencies, builds the UI and embeds it in `bin/ziva`. No separate web server, Node.js runtime or Go installation is needed to run the resulting binary. `go install` is not supported because the built UI isn't committed.

## Run

```sh
mise run run
```

Open <http://127.0.0.1:8580>. ziva runs in the foreground and logs to stderr; keep this terminal open. Stop it with Ctrl-C and wait for it to exit cleanly.

On both macOS and Linux, the database defaults to `$XDG_DATA_HOME/ziva/ziva.db` when `XDG_DATA_HOME` is an absolute path, otherwise `~/.local/share/ziva/ziva.db`. First start creates the parent directory and database, with Breakfast, Lunch, Dinner and Snack as the initial meal types. Recipes and plans start empty. Create recipes and then a plan. There is one UI for every screen size; the root address `/` opens today's Intake, and the shared menu links to Intake, Plans, Recipes, Groceries and Foods.

## Expose with Tailscale Serve

With ziva still running, check that Serve port `8580` is available, then forward it to Ziva:

```sh
tailscale serve status
tailscale serve --bg --https=8580 http://127.0.0.1:8580
```

Open the HTTPS URL printed by Serve, such as `https://<machine>.<tailnet>.ts.net:8580`. Serve forwards to ziva's loopback listener and manages HTTPS; only devices allowed by your tailnet's access policy can reach it. `--bg` keeps Serve configured across restarts, but ziva itself must still be running. See the [Serve reference](https://tailscale.com/docs/reference/tailscale-cli/serve).

To stop serving this HTTPS endpoint:

```sh
tailscale serve --https=8580 off
```

## Grocery lists

Create a grocery list empty, from a plan or from a recipe's page, then add more plans, single recipes (for the servings you want) or things by hand with quick add, such as `500ml milk, dish soap`. Each list has its own name and creation date. Plans and recipes supply copied values: changing or deleting a plan or recipe leaves saved lists alone. Lists stay until you delete them; there is no automatic cleanup.

Items with the same name (ignoring case) and unit appear as one row, merged on the server. Every item can have its name, amount and unit changed or be removed, including items from plans. Recipe and plan names show where an item came from, and changing its amount scales its recipe shares. Adding a plan again adds its amounts again, and unchecks an item when more is needed.

Each list offers A–Z, By recipe and Custom order. By recipe shows each recipe's share alongside the item's total; hand-added items have their own group. In Custom order, drag the handles to arrange items. Custom order and grocery checks are saved per list on the server, so every device sees the same shop. The view mode is a per-device preference.

To keep a list outside ziva or hand it to someone, open its actions (**List actions** on its page) and choose **Share list** or **Copy list**. Both write the list as plain text: its name, the items still to buy in the view mode you are looking at (By recipe adds a heading per recipe), then an **In the cart** section with the checked items, the item checked last on top. Share opens the system share sheet, so you can save the text to Notes, send it in Messages or AirDrop it; it is only offered where the browser can share. Copy puts the same text on the clipboard. Both happen on the device you are holding, work offline and never contact the server; on a device the text includes checks and quick adds that are still waiting. They are disabled with a reason when the list has no items. ziva sends nothing anywhere itself and needs no mail account or other setup for this. See the [decision](docs/adr/0005-lists-leave-ziva-as-text-on-the-device.md).

## Offline use

Connect the device to Tailscale and open the HTTPS URL once while online. Then choose **Add to Home Screen** (on iPhone, in Safari's Share menu), launch ziva from that icon while still online, and let it finish loading. On iPhone, adding it to the Home Screen is required to retain its offline cache reliably.

After a redeploy, the installed app updates itself when you next open it with a connection: it reloads once the new version is ready, never while you are typing or have an unsaved edit. The version is shown at the bottom of the page; when the server runs another one, it names that version and says the app will update automatically.

The shared menu opens Intake, Plans, Recipes, Groceries and Foods, in that order. Plans lists the most recently edited plan first and opens each plan with Guide, Days and Macros tabs, the Guide also setting the cook order by dragging its recipes. Days shows the macros of each day and each meal, and Macros lists every day with the average. Create, rename, duplicate and delete plans, edit and copy meals or days, and manage shared meal types from the app. Recipes opens a searchable library with tag filters and recipe authoring sheets for basics, ingredients and description. Groceries opens the list picker. The app shell and grocery-list picker load every saved grocery list, including lists you have never opened, for offline reading and checking.

Once the app is in use (at once when opened from the Home Screen, otherwise on your first tap), it asks the browser to keep ziva's stored data rather than clear it when space runs low. Groceries says whether lists are kept on this device, may be cleared, or the browser can't be asked; on iPhone, adding ziva to the Home Screen is still needed. Each grocery list's page shows when it was last saved on this device ("Saved on this device …"), from the last time it was loaded from the server, so you know how fresh the offline copy is.

Offline checks show immediately and wait on the device until it reconnects, then are sent automatically. Quick add works offline too: the item shows at once in its own group at the top of the grocery list, marked as waiting, with the text as typed, and survives closing and reloading the app. Online it is sent at once; offline it waits. Once saved, it is read and combined with other grocery items by the server, exactly as if it had been added online, and sending it again after a lost reply never adds it twice. While it waits, an item can be checked, so it arrives already checked, or removed, so it never reaches the server; it cannot be edited or reordered until it is saved. If the server refuses an item (it cannot read an amount, say), the item is not sent again: it stays in the group with the server's reason until you remove it, and the items after it are still sent. Pasting several lines still opens **Paste a list**, which needs the server. Waiting adds count in the grocery list's "to buy" count; the grocery list picker shows the server's numbers.

Each grocery list sends its waiting adds first, oldest first, then its waiting checks. While the server is reachable, the open grocery list refreshes every two seconds. While it is unreachable, the device asks less and less often (after 2, 4 and 8 seconds, then every 15 seconds) and gives up on any request that gets no answer within 10 seconds, so a stalled connection never holds up later changes. A check or add made while the server is unreachable waits for the next attempt. The device asks again at once when you return to the app, when the device reports a connection, or when you tap **Retry**, and the offline strip goes away and editing returns by themselves as soon as the server answers. Checks are applied to the list as it is on the server, even when it changed elsewhere meanwhile: this device's check wins for the same item, other changes are kept, and checks for items removed elsewhere are dropped. Waiting checks and waiting adds for a list deleted elsewhere are discarded. Nothing asks you to choose. The offline strip shows when lists were last loaded and how many changes (checks and adds) are waiting. A saved grocery list always shows its sync state, offline or not: how many changes are waiting and how many items the server refused, or that everything is saved.

Editing recipes and plans, renaming lists, pasting a list, editing, removing or reordering grocery items, creating or deleting lists and adding a plan require a connection and show a reason while disabled. Quick add, checking, view mode, moving checked items to the cart, and sharing or copying a list still work offline.

## Configuration

Flags override environment variables, which override defaults. There's no config file. Empty environment variables count as unset.

| Flag | Environment variable | Default / behavior |
| --- | --- | --- |
| `--addr` | `ZIVA_ADDR` | `127.0.0.1:8580` |
| `--db` | `ZIVA_DB` | `$XDG_DATA_HOME/ziva/ziva.db`, or `~/.local/share/ziva/ziva.db` as described above |
| `--catalog` | `ZIVA_CATALOG` | `catalog.sqlite` in the database's directory. A missing file means no Catalog: food search then covers only your own foods. `mise run run` passes the Catalog that `mise run catalog:build` made, when there is one. |
| `--allowed-host` (repeatable) | `ZIVA_ALLOWED_HOSTS` (comma-separated) | No extra hosts. Flags replace the environment's list. |
| `--locale` | `ZIVA_LOCALE` | First nonempty value of `LC_ALL`, `LC_COLLATE`, then `LANG` |

`--locale` sets the language names sort by, such as `pl` or `pl_PL.UTF-8`. An unknown value stops startup. An unset locale, `C` or `POSIX` gives language-neutral order. Set `ZIVA_LOCALE` explicitly for services started without a locale.

```sh
./bin/ziva --locale pl --allowed-host pantry.lan --allowed-host kitchen.lan
```

ziva accepts `localhost`, `127.0.0.1`, `[::1]` and any `*.ts.net` host on any port, plus your allowed hosts. Other Host headers receive 403; cross-site writes are blocked too. A custom private-network hostname needs `--allowed-host`. This only permits its Host header; it doesn't change the listener or provide HTTPS. Keep the default loopback listener behind Serve. A non-loopback `--addr` logs a warning because ziva has no authentication.

Keep the live database outside synced folders. ziva warns, but continues running, for recognized iCloud, CloudStorage, Dropbox, Google Drive and OneDrive paths. A sync agent can corrupt a live SQLite database; sync stopped-database backups instead.

`./bin/ziva --help` lists flags. `./bin/ziva --version` prints the build version and the schema version, then exits. `./bin/ziva migrate` brings the database up to date: see [Schema changes and migrations](#schema-changes-and-migrations).

## Catalog

The Catalog is a read-only SQLite file of products from Open Food Facts (ODbL) and USDA FoodData Central (CC0), searched by name and barcode when you add Foods. It is built on the host, never lives in ziva's database and is not part of backups ([ADR 0007](docs/adr/0007-foods-copied-from-a-read-only-catalog.md)).

```sh
mise run catalog:download      # about 4.5 GB of dumps and extracted files into ~/.cache/ziva/catalog/raw; resumes, skips complete files
mise run catalog:build         # ~/.local/share/ziva/catalog/catalog.sqlite with USDA generic foods
mise run catalog:build:dev     # small development build (first 1,000,000 rows per source)
mise run catalog:index         # rebuild only the name search index of an existing Catalog
mise run catalog:basic         # put a changed basic foods list in an existing Catalog (seconds)
mise run catalog:check         # check that everyday searches find their basic food first
mise run catalog:install       # copy the Catalog into the live app's data, no restart
```

The full Catalog is about 1.5 GB. A build takes a few minutes (about 200 s on a recent laptop) and about 3 GB of RAM; the development build takes about a minute and makes about 360 MB. Build output goes to a temporary file that replaces `catalog.sqlite` only when the build succeeds, so a failed build leaves the existing Catalog alone. Nothing is written inside the repo: the built Catalog goes to `$XDG_DATA_HOME/ziva/catalog/catalog.sqlite` (default `~/.local/share/ziva/catalog/`) and the downloaded dumps with their manifest to `$XDG_CACHE_HOME/ziva/catalog/raw/` (default `~/.cache/ziva/catalog/raw/`); relative or empty `XDG_*` values are ignored, and `--db` and the raw-directory flags override them. To use the Catalog in a container, see [Put the Catalog in ziva's data](docs/containers.md#put-the-catalog-in-zivas-data).

The name index ignores diacritics (`zolty` finds `żółty`), matches every word as a prefix and puts basic foods first, then products sold in Poland, the more scanned first among equally good matches. Basic foods come from a list in this repo, which agents maintain: see [Change the basic foods list](docs/basic-foods.md). Barcodes are stored as GTIN-14. The tool's tests run in `mise run check` without network access.

## Backup

Stop ziva with Ctrl-C (or SIGTERM) and wait for it to exit, then copy the database file from the configured path to your backup location. Clean shutdown folds the WAL into that file, so the copy is complete. Don't copy or sync a live database. In Docker, `mise run container:update` backs up the stopped database to `~/.local/share/ziva/backups/` on every update; see [Backups taken by updates](docs/containers.md#backups-taken-by-updates). See the [storage decision](docs/adr/0001-sqlite-single-source-of-truth.md).

## Schema changes and migrations

The database records its schema version: the number of the last migration applied to it. ziva carries its migrations inside the binary, in [`migrations/`](migrations/README.md), and its own version is the highest number there. A fresh database is created from `schema.sql` and stamped with that version.

ziva never migrates at startup. If the database's version isn't the binary's, older or newer, ziva refuses to start, names both versions and leaves the file unchanged. A file that isn't a ziva database is refused too.

`ziva migrate` brings a database up to date. It takes the database path from `--db` or `ZIVA_DB`, like the server, and runs every pending migration in order, in one transaction. It commits only when the result matches `schema.sql` (tables, columns, indexes, foreign keys and triggers) and no foreign key is broken; otherwise it rolls everything back and prints the difference. It reports an up-to-date database without changing it, and refuses a database newer than the binary, a missing file and a file that isn't ziva's. It exits 0 when migrated or already current, 1 on a refusal or failure and 2 on wrong arguments. With `--json` it prints one line for scripts instead of a sentence, `{"db":…,"from":2,"to":5}`; the preview and update tools read it.

`ziva migrate` takes no backup. Stop ziva and back up the database first. For a local database, from the repository:

```sh
mise run db:migrate --db /absolute/path/to/ziva.db
```

That builds this checkout and runs its `ziva migrate`. In Docker, `mise run container:update` does it for you: it rehearses the migration on a snapshot while ziva runs, backs up the stopped database, migrates it, and starts the previous build again if the migration fails; see [Update code or frontend](docs/containers.md#update-code-or-frontend). To migrate by hand in a container, run `docker compose run --rm ziva migrate` with ziva stopped.

A database without a version is refused like any file that isn't ziva's. That includes one from before numbered migrations: see [Old `vhash` backups](docs/containers.md#old-vhash-backups).

To change the schema, edit `schema.sql` and add the next numbered script to `migrations/` that carries an existing database to the same result. `mise run check` applies the baseline and every migration to an empty database and compares the result with `schema.sql`, so a schema change without its migration fails there. Read [the shared package's README](../../packages/database/README.md#change-an-apps-schema) for the rules a script follows.

To try a worktree's build from your phone beside the main ziva, with a copy of your data, see [Previews](docs/previews.md).

For development, `mise run check` runs Go tests and vet for the server and `ziva-cli`, TypeScript checks, ESLint, Vitest, the Python tools' unit tests and checks that the API's generated files and `ziva-cli` are in step with the API; `mise run test:e2e` runs Playwright against a real binary with a throwaway database, at phone size, plus a `wide` project at computer size (specs named `*.wide.spec.ts`). To see the requests of a browser test that fails, run it again with a trace: `npm --prefix web run e2e -- <spec file> --trace retain-on-failure`, with `--repeat-each 20` if it fails at random. Then open the trace from `web/test-results/` with `npm --prefix web exec -- playwright show-trace <trace.zip>`. `mise run check:all` runs both and the container tests, and must pass before a pull request. See [Architecture](docs/architecture.md) for the layers and [Adding a module](docs/architecture.md#adding-a-module) for the module seam.
