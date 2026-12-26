"""Drive container:update (update.py) for one app against an isolated Compose
project and a temporary backups folder. The app's real project, its volume and its
real backups folder are never touched.

An app runs it from a script of its own that says how to add and read a record:

    check_update(App("ziva"), Recipes(), sys.argv[1], schema="internal/platform/database/schema.sql")

Records is what that second argument provides. The scenarios are in two groups, each with a
project of its own, so that an app can run them side by side: see side_by_side.py."""

import json
import os
from pathlib import Path
import re
import shutil
import sqlite3
import subprocess
import sys
import tempfile
import time
from typing import Protocol
import urllib.error
import urllib.request

from app import PACKAGES
from isolated import bind_data, compose_config, isolate, volume_data


UPDATE = PACKAGES / "update/update.py"
NOTES_TABLE = "\nCREATE TABLE update_test_notes (id INTEGER PRIMARY KEY, note TEXT NOT NULL) STRICT;\n"
MIGRATION = NOTES_TABLE + "INSERT INTO update_test_notes (note) VALUES ('migrated');\n"
# Fails wherever it runs.
FAILS_EVERYWHERE = MIGRATION + "INSERT INTO update_test_notes (note) VALUES (NULL);\n"
# Passes the rehearsal, on a snapshot outside /data, and fails on the real database.
FAILS_ON_DATA = MIGRATION + (
    "INSERT INTO update_test_notes (note) SELECT NULL FROM pragma_database_list "
    "WHERE name = 'main' AND file LIKE '/data/%';\n"
)


class Records(Protocol):
    """Some named record of the app's, to see that its data survives. A fresh database
    holds none that names or stored would return.

    request(path, payload=None, method=None) calls the running app's HTTP API with
    JSON and returns the decoded response. It raises for any error status."""

    def add(self, request, name):
        """Store a record called name."""

    def names(self, request) -> set[str]:
        """The names of every record, through the API. Also how the test finds out
        that the app is ready, so it must work on a fresh database."""

    def stored(self, db) -> set[str]:
        """The names of every record, read from db, an sqlite3 connection."""


GROUPS = ("volume", "folder")


def check_update(app, records, group, schema):
    """Run a group's scenarios, raising AssertionError at the first that goes wrong: with the
    data in the "volume" of compose.yaml, or in a "folder" of the host, as
    compose.override.yaml can set it. schema is the path of the app's schema.sql, relative
    to the app's folder."""
    if group not in GROUPS:
        raise ValueError(f"no group {group!r}: choose one of {', '.join(GROUPS)}")
    project = f"{app.name}-update-test-{group}-{os.getpid()}"
    image = f"{project}-{app.name}"
    previous = f"{project}:previous"
    backup_names = re.compile(rf"^{app.name}-\d{{8}}T\d{{6}}Z-.+\.db$")
    # The version the app's own migrations reach, and the one the test's extra migration adds.
    current = max(int(path.name[:4]) for path in (app.folder / "migrations").glob("[0-9][0-9][0-9][0-9]-*.sql"))
    next_version = current + 1
    config = compose_config(app)
    service = isolate(app, config, project)
    port = service["ports"][0].rsplit(":", 1)[1]

    def run(*args, **kwargs):
        return subprocess.run([str(arg) for arg in args], check=True, cwd=app.folder, **kwargs)

    def output(*args):
        return run(*args, capture_output=True, text=True).stdout.strip()

    with tempfile.TemporaryDirectory(prefix=f"{app.name}-update-test-") as temporary:
        directory = Path(temporary)
        compose_file = directory / "compose.json"
        data_home = directory / "data-home"
        backups = data_home / app.name / "backups"
        compose = ["docker", "compose", "-p", project, "-f", str(compose_file)]
        environment = {
            **os.environ,
            "COMPOSE_PROJECT_NAME": project,
            "COMPOSE_FILE": str(compose_file),
            "XDG_DATA_HOME": str(data_home),
        }

        def write_config():
            compose_file.write_text(json.dumps(config))

        def update(version, keep=20, check=True, context=app.folder):
            result = subprocess.run(
                [sys.executable, str(UPDATE), "--app", app.name, "--skip-pull", "--context", str(context)],
                cwd=app.folder, capture_output=True, text=True,
                env={**environment, app.version_variable: version, app.keep_variable: str(keep)},
            )
            print(result.stdout, result.stderr, sep="\n")
            if check:
                assert result.returncode == 0, f"update failed with {result.returncode}"
            return result

        def request(path, payload=None, method=None):
            address = output(*compose, "port", app.name, port)
            data = None if payload is None else json.dumps(payload).encode()
            call = urllib.request.Request(
                f"http://{address}{path}", data=data, method=method, headers={"Content-Type": "application/json"},
            )
            with urllib.request.urlopen(call, timeout=5) as response:
                return json.loads(response.read() or "null")

        def names():
            return records.names(request)

        def ready():
            """Wait until the app answers. Returns the version of the build that does."""
            for _ in range(300):
                try:
                    names()
                except (urllib.error.URLError, TimeoutError, OSError, subprocess.CalledProcessError):
                    time.sleep(0.1)
                    continue
                return output(*compose, "exec", "-T", app.name, app.binary, "--version").split()[1]
            run(*compose, "logs")
            raise AssertionError("container did not become ready")

        def backup_files():
            return sorted(path.name for path in backups.glob("*")) if backups.exists() else []

        def new_context(name, script):
            """A copy of the app whose build adds one migration: the given script, with
            the table it creates added to schema.sql. Files Git ignores stay out: they
            can be private, and no build needs them."""
            context = directory / name
            listed = output("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
            for file in filter(None, listed.split("\0")):
                if (app.folder / file).is_file():
                    (context / file).parent.mkdir(parents=True, exist_ok=True)
                    shutil.copy2(app.folder / file, context / file)
            (context / "migrations" / f"{next_version:04d}-update-test.sql").write_text(script)
            with open(context / schema, "a") as file:
                file.write(NOTES_TABLE)
            return context

        def container_id():
            return output(*compose, "ps", "-q", app.name)

        def image_id(reference):
            found = subprocess.run(["docker", "image", "inspect", "-f", "{{.Id}}", reference],
                                   capture_output=True, text=True)
            return found.stdout.strip() if found.returncode == 0 else None

        def new_build_left(result):
            """Whether the build the update says it removed still exists."""
            removed = re.search(r"Removed the new build (\S+)", result.stderr)
            assert removed, "the update names the new build it removed"
            return image_id(removed.group(1)) is not None

        def records_in(path):
            with sqlite3.connect(f"file:{path}?mode=ro", uri=True) as db:
                assert db.execute("PRAGMA integrity_check").fetchone() == ("ok",)
                return records.stored(db)

        def copy_data(path):
            """Copy the stopped app's database out of its volume."""
            with open(path, "wb") as file:
                run(*compose, "run", "--rm", "--no-deps", "-T", "--entrypoint", "/bin/sh", app.name,
                    "-euc", f'cat "${app.db_variable}"', stdout=file)

        def check_volume():
            # An update with the app running tags the old image, backs up and starts the new build.
            result = update("update-test-2")
            assert ready() == "update-test-2"
            assert names() == {"Before update"}
            assert output("docker", "image", "inspect", "-f", "{{.Id}}", previous) == old_image
            [name] = backup_files()
            assert backup_names.match(name) and name.endswith(f"-v{current}-update-test-1.db"), name
            saved = backups / name
            assert f"Backup saved: {saved}" in result.stdout
            assert "Running update-test-2" in result.stdout
            assert f"already at version {current}" in result.stdout, "the rehearsal finds nothing to migrate"
            assert f"Database already at version {current}" in result.stdout
            assert saved.stat().st_mode & 0o077 == 0, oct(saved.stat().st_mode)
            assert records_in(saved) == {"Before update"}
            assert not list(backups.glob(".*")), "no partial file is left behind"

            # Retention keeps the newest backups by name and leaves other files alone.
            stale_newer = f"{app.name}-20210101T000000Z-old.db"
            for stale in (f"{app.name}-20200101T000000Z-old.db", stale_newer):
                (backups / stale).write_bytes(b"stale")
            (backups / "notes.txt").write_text("mine")
            (backups / f"{app.name}-manual.db").write_bytes(b"mine")
            update("update-test-2", keep=2)
            ready()
            kept = [file for file in backup_files() if backup_names.match(file)]
            assert len(kept) == 2 and name in kept and stale_newer not in kept, kept
            assert {"notes.txt", f"{app.name}-manual.db"} <= set(backup_files())

            # With the app down, the update still backs up the database and starts.
            records.add(request, "While down")
            run(*compose, "down")
            before = set(backup_files())
            result = update("update-test-2", keep=20)
            assert ready() == "update-test-2"
            [new] = set(backup_files()) - before
            assert records_in(backups / new) == {"Before update", "While down"}

            # Leftover WAL/SHM files stop the update with no backup, and the previous build starts again.
            run(*compose, "down")
            run(*compose, "run", "--rm", "--no-deps", "-T", "--entrypoint", "/bin/sh", app.name,
                "-euc", f': > "${{{app.db_variable}}}-wal"')
            before = backup_files()
            result = update("update-test-2", check=False)
            assert result.returncode != 0
            assert "-wal" in result.stderr
            assert backup_files() == before
            assert "ahead" in result.stderr, "it warns that the checkout is ahead"
            assert ready() == "update-test-2"
            assert names() == {"Before update", "While down"}

            # A pending migration is rehearsed, and applied after the backup.
            migrates = new_context("migrates", MIGRATION)
            before = set(backup_files())
            result = update("update-test-4", context=migrates)
            assert ready() == "update-test-4"
            assert names() == {"Before update", "While down"}
            [new] = set(backup_files()) - before
            assert new.endswith(f"-v{current}-update-test-2.db"), new
            assert f"Rehearsal on a snapshot: moved from version {current} to version {next_version}" in result.stdout
            assert f"Database moved from version {current} to version {next_version}" in result.stdout
            run(*compose, "down")
            migrated = directory / "migrated.db"
            copy_data(migrated)
            with sqlite3.connect(f"file:{migrated}?mode=ro", uri=True) as db:
                assert db.execute("SELECT version FROM platform_schema").fetchone() == (next_version,)
                assert db.execute("SELECT note FROM update_test_notes").fetchall() == [("migrated",)]

            # A stop that doesn't exit cleanly takes no backup and starts the previous build again.
            service["stop_signal"] = "SIGKILL"
            write_config()
            run(*compose, "up", "-d", "--no-build")
            ready()
            before = backup_files()
            result = update("update-test-5", check=False, context=migrates)
            assert result.returncode == 1
            assert "exited with status 137" in result.stderr, result.stderr
            assert backup_files() == before
            assert ready() == "update-test-4"
            assert names() == {"Before update", "While down"}
            assert not new_build_left(result), "the new build is removed"
            service.pop("stop_signal")
            write_config()

        def check_folder():
            # A host bind mount of /data, as compose.override.yaml sets it.
            run(*compose, "down")
            host_data = directory / "existing"
            host_data.mkdir(mode=0o700)
            host_db = host_data / "renamed.db"
            copy_data(host_db)
            host_db.chmod(0o600)
            bind_data(app, service, host_data, "renamed.db")
            write_config()
            run(*compose, "up", "-d", "--no-build")
            ready()
            records.add(request, "Bind-mounted")
            before = set(backup_files())
            update("update-test-2")
            assert ready() == "update-test-2"
            [new] = set(backup_files()) - before
            assert records_in(backups / new) == {"Before update", "Bind-mounted"}
            assert host_db.stat().st_mode & 0o777 == 0o600

            # A migration that fails its rehearsal stops the update with the old build untouched.
            fails_everywhere = new_context("fails-everywhere", FAILS_EVERYWHERE)
            fails_on_data = new_context("fails-on-data", FAILS_ON_DATA)
            old_container = container_id()
            before = backup_files()
            result = update("update-test-3", check=False, context=fails_everywhere)
            assert result.returncode == 1
            assert "rehears" in result.stderr.lower(), result.stderr
            assert container_id() == old_container
            assert ready() == "update-test-2"
            assert names() == {"Before update", "Bind-mounted"}
            assert backup_files() == before
            assert not new_build_left(result), "the new build is removed"
            assert image_id(image) == image_id(previous), "the image tag names what runs"

            # A real migration that fails leaves the database unchanged and starts the previous image.
            result = update("update-test-3", check=False, context=fails_on_data)
            assert result.returncode == 1
            assert ready() == "update-test-2", "the previous image starts only on an unmigrated database"
            assert names() == {"Before update", "Bind-mounted"}
            [new] = set(backup_files()) - set(before)
            assert new.endswith(f"-v{current}-update-test-2.db"), new
            assert str(backups / new) in result.stdout + result.stderr
            assert "ahead" in result.stdout + result.stderr, "it warns that the checkout is ahead"
            assert "Running update-test-2" in result.stdout
            assert not new_build_left(result), "the new build is removed"

            # A pending migration is applied after the backup, and the new build runs.
            before = set(backup_files())
            result = update("update-test-3", context=new_context("migrates", MIGRATION))
            assert ready() == "update-test-3"
            assert names() == {"Before update", "Bind-mounted"}
            [new] = set(backup_files()) - before
            assert new.endswith(f"-v{current}-update-test-2.db"), new
            assert records_in(backups / new) == {"Before update", "Bind-mounted"}
            assert f"Backup saved: {backups / new}" in result.stdout
            assert f"Database moved from version {current} to version {next_version}" in result.stdout
            assert "Running update-test-3" in result.stdout
            run(*compose, "stop")
            with sqlite3.connect(f"file:{host_db}?mode=ro", uri=True) as db:
                assert db.execute("SELECT version FROM platform_schema").fetchone() == (next_version,)
                assert db.execute("SELECT note FROM update_test_notes").fetchall() == [("migrated",)]

        write_config()
        try:
            # First install: nothing running and no database yet.
            result = update("update-test-1")
            assert ready() == "update-test-1"
            assert backup_files() == [], backup_files()
            assert "Rehearsing" not in result.stderr, "nothing was running to snapshot"
            assert "No database to back up" in result.stdout
            assert "Running update-test-1" in result.stdout
            records.add(request, "Before update")
            old_image = output("docker", "inspect", "-f", "{{.Image}}", container_id())

            if group == "volume":
                check_volume()
                print("PASS: update from nothing, update with backup, retention, update while down, WAL fallback, "
                      "migration on the named volume, unclean stop")
            else:
                check_folder()
                print("PASS: update from nothing, bind mount, failed rehearsal, failed migration, migration")
        finally:
            volume_data(app, service)
            service.pop("stop_signal", None)
            write_config()
            run(*compose, "down", "--volumes", "--remove-orphans")
            subprocess.run(["docker", "image", "rm", image, previous], cwd=app.folder, check=False)
