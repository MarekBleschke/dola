#!/usr/bin/env python3
"""Update an app that runs with Compose: pull, build while it runs, rehearse the
migration on a snapshot of the live database, stop it, back the stopped database
up to the host, migrate it, then start the new build, or the previous one if the
migration failed. An app's container:update task runs it with --app <name>; app.py
lists what follows from the name.

It uses whatever Compose project, compose.override.yaml and .env plain
`docker compose` picks up in the app's folder, like its other container tasks."""

import argparse
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import re
import sqlite3
import subprocess
import sys
import tempfile

from app import PACKAGES, App
from snapshot import (
    MigrateFailed, compose_migrate, describe, failure_message, online_snapshot, parse_migrated,
)


DEFAULT_KEEP = 20
NO_DATABASE = 4
LEFTOVER_WAL = 3


class Failure(Exception):
    """An expected problem, reported without a traceback."""


class LeftoverWal(Exception):
    """The stopped database has -wal/-shm files beside it: the app didn't shut down cleanly."""


class NoVersion(Exception):
    """The database records no migration version, so no build can tell what it needs."""


def say(message):
    print(message, file=sys.stderr, flush=True)


def compose(app, *args, **kwargs):
    return run(app, "docker", "compose", *args, **kwargs)


def run(app, *args, env=None, **kwargs):
    """Run a command from the app's folder. Its stdout goes to our stderr unless
    captured, so that stdout carries only the result."""
    if "stdout" not in kwargs and not kwargs.get("capture_output"):
        kwargs["stdout"] = sys.stderr
    kwargs.setdefault("check", True)
    return subprocess.run([str(arg) for arg in args], cwd=app.folder, env={**os.environ, **(env or {})}, **kwargs)


def output(app, *args, **kwargs):
    return run(app, *args, capture_output=True, text=True, **kwargs).stdout.strip()


# --- Backups ----------------------------------------------------------------


def copy_script(app):
    """Runs in a one-off container with the app's image, mounts, user and database
    path."""
    return f"""
if [ -e "${{{app.db_variable}}}-wal" ] || [ -e "${{{app.db_variable}}}-shm" ]; then
  echo "${app.db_variable} has -wal/-shm files beside it, so {app.name} did not shut down cleanly" >&2
  exit {LEFTOVER_WAL}
fi
[ -f "${app.db_variable}" ] || exit {NO_DATABASE}
cat "${app.db_variable}"
"""


def dotenv_value(path, name):
    """name's value in a Compose .env file, or None. Covers KEY=value lines,
    optionally quoted or after `export`; the last one wins, as in Compose."""
    try:
        lines = path.read_text().splitlines()
    except FileNotFoundError:
        return None
    found = None
    for line in lines:
        line = line.strip()
        if line.startswith("export "):
            line = line[len("export "):].lstrip()
        key, equals, value = line.partition("=")
        if not equals or key.strip() != name:
            continue
        value = value.strip()
        if len(value) >= 2 and value[0] == value[-1] and value[0] in "\"'":
            found = value[1:-1]
        else:
            found = value.split(" #", 1)[0].strip()
    return found


def backup_keep(app, environ=os.environ, dotenv=None):
    """How many backups to keep: <APP>_BACKUP_KEEP from the shell, else from the app's
    .env, as Compose resolves its own variables."""
    name = app.keep_variable
    value = environ.get(name) or dotenv_value(dotenv or app.folder / ".env", name) or str(DEFAULT_KEEP)
    if not value.isdigit() or int(value) < 1:
        raise Failure(f"{name} must be a whole number of at least 1, not {value!r}")
    return int(value)


def backup_name(app, when, version, revision):
    """<app>-<UTC time>-v<migration version>-<revision>.db, so names sort by time."""
    revision = re.sub(r"[^A-Za-z0-9._+-]", "_", revision) or "unknown"
    return f"{app.name}-{when.astimezone(timezone.utc):%Y%m%dT%H%M%SZ}-v{version}-{revision}.db"


def stored_version(path):
    """The migration version a database file records. Raises NoVersion without one."""
    connection = sqlite3.connect(f"file:{path}?immutable=1", uri=True)
    try:
        row = connection.execute("SELECT version FROM platform_schema").fetchone()
    except sqlite3.DatabaseError as error:
        raise NoVersion(str(error)) from None
    finally:
        connection.close()
    if row is None:
        raise NoVersion("platform_schema is empty")
    return row[0]


def back_up(app, revision):
    """Copy the stopped database to the backups folder. Returns the backup's path,
    or None when there is no database yet."""
    folder = app.backups
    folder.mkdir(mode=0o700, parents=True, exist_ok=True)
    # mkstemp creates the file 0600: no more readable than the database.
    handle, partial = tempfile.mkstemp(prefix=f".{app.name}-backup-", dir=folder)
    partial = Path(partial)
    try:
        with os.fdopen(handle, "wb") as file:
            result = compose(app, "run", "--rm", "--no-deps", "-T", "--entrypoint", "/bin/sh", app.name,
                             "-euc", copy_script(app), stdout=file, check=False)
        if result.returncode == NO_DATABASE:
            return None
        if result.returncode == LEFTOVER_WAL:
            raise LeftoverWal()
        if result.returncode != 0:
            raise Failure(f"copying the database failed (exit {result.returncode}); {app.name} was not restarted")
        with open(partial, "rb") as file:
            if file.read(16) != b"SQLite format 3\x00":
                raise Failure(f"the copied database is not an SQLite file; {app.name} was not restarted")
        target = folder / backup_name(app, datetime.now(timezone.utc), stored_version(partial), revision)
        os.link(partial, target)  # never replaces an existing backup
        return target
    finally:
        partial.unlink(missing_ok=True)


def prune(app, keep):
    """Delete the oldest backups beyond keep. Anything named <app>-<UTC time>-….db
    counts as one, whatever follows the time; nothing else in the folder is pruned."""
    written = re.compile(rf"{app.name}-\d{{8}}T\d{{6}}Z-.+\.db")
    backups = sorted(path for path in app.backups.iterdir() if path.is_file() and written.fullmatch(path.name))
    for old in backups[:-keep]:
        old.unlink()
        say(f"Removed old backup {old.name}")


# --- Images -----------------------------------------------------------------


def running_container(app):
    ids = compose(app, "ps", "-q", app.name, capture_output=True, text=True).stdout.split()
    return ids[0] if ids else None


def image_of(app, container):
    return output(app, "docker", "inspect", "-f", "{{.Image}}", container)


def image_id(app, reference):
    result = run(app, "docker", "image", "inspect", "-f", "{{.Id}}", reference,
                 capture_output=True, text=True, check=False)
    return result.stdout.strip() if result.returncode == 0 else None


def revision_of(app, image):
    """The version stamped into an image's binary, such as a git revision."""
    result = run(app, "docker", "run", "--rm", "--network", "none", "--entrypoint", app.binary,
                 image, "--version", capture_output=True, text=True, check=False)
    match = re.match(rf"{app.name} (\S+)", result.stdout)
    return match.group(1) if match else "unknown"


def running_revision(app):
    container = running_container(app)
    return revision_of(app, image_of(app, container)) if container else "nothing"


def build(app, image, version, context):
    """Build the new image under the Compose image tag. Returns its ID."""
    say(f"Building {version} while the old {app.name} keeps running")
    if context:
        run(app, "docker", "build", "--build-arg", f"VERSION={version}",
            "--build-context", f"packages={PACKAGES}", "--tag", image, context)
    else:
        compose(app, "build", app.name, env={app.version_variable: version})
    return image_id(app, image)


class Images:
    """The Compose image tag, the build it named before the update (kept as
    <project>:previous) and the new build."""

    def __init__(self, app, project, image, container):
        self.app = app
        self.image = image
        old = image_of(app, container) if container else image_id(app, image)
        self.revision = revision_of(app, old) if old else "unknown"
        self.previous = f"{project}:previous" if old else None
        self.new = None
        if old:
            run(app, "docker", "tag", old, self.previous)
            say(f"Tagged the current image ({self.revision}) as {self.previous}")

    def put_back(self):
        """Point the image tag at the previous build again, so it names what runs,
        and remove the new build if nothing else names it now."""
        run(self.app, "docker", "tag", self.previous, self.image)
        if self.new and self.new != image_id(self.app, self.previous):
            removed = run(self.app, "docker", "image", "rm", self.new, capture_output=True, check=False)
            if removed.returncode == 0:
                say(f"Removed the new build {self.new}")

    def start_previous(self, why, backup=None):
        """Start the previous build again, then fail with why."""
        if not self.previous:
            raise Failure(f"{why}, and there is no previous image to start, so {self.app.name} is not running"
                          + (f". Backup: {backup}" if backup else ""))
        self.put_back()
        compose(self.app, "up", "-d", "--no-build")
        print(f"Running {running_revision(self.app)}")
        raise Failure(f"{why}. The previous build ({self.revision}) is running again, so the checkout is "
                      "ahead of the running build" + (f". Backup: {backup}" if backup else ""))


# --- Steps ------------------------------------------------------------------


def rehearse(app, container, images):
    """Run the new image's `<app> migrate` on an online snapshot of the running
    database. Nothing it does reaches the live database. On failure, the old build
    keeps running and the new build is removed."""
    say(f"Rehearsing the migration on a snapshot of the live database while {app.name} runs")
    details = json.loads(output(app, "docker", "inspect", container))[0]
    script = f"cat > /tmp/{app.name}.db && exec {app.binary} migrate --json --db /tmp/{app.name}.db"
    with tempfile.TemporaryDirectory(prefix=f"{app.name}-rehearsal-") as temporary:
        snapshot = Path(temporary) / "snapshot.db"
        try:
            online_snapshot(app, details, snapshot)
        except subprocess.CalledProcessError as error:
            images.put_back()
            raise Failure(f"taking a snapshot of the live database failed (exit {error.returncode}), "
                          f"so the update stopped with {app.name} still running") from None
        with open(snapshot, "rb") as file:
            result = run(app, "docker", "run", "--rm", "-i", "--network", "none", "--entrypoint", "/bin/sh",
                         images.image, "-euc", script,
                         stdin=file, capture_output=True, text=True, check=False)
    try:
        if result.returncode != 0:
            raise MigrateFailed(failure_message(app, result.stderr, result.returncode))
        migrated = parse_migrated(app, result.stdout)
    except MigrateFailed as failure:
        images.put_back()
        raise Failure(f"the new build's `{app.name} migrate` failed on a snapshot of the live database, so the update "
                      f"stopped with {app.name} still running and its database unchanged:\n{failure}") from None
    print(f"Rehearsal on a snapshot: {describe(migrated)}")


def stop(app, container, images):
    """Stop the app and check it exited cleanly, as the backup procedure asks."""
    say(f"Stopping {app.name}")
    compose(app, "stop")
    status = output(app, "docker", "inspect", "-f", "{{.State.ExitCode}}", container)
    compose(app, "down")
    if status != "0":
        images.start_previous(f"{app.name} exited with status {status} when stopped, not 0, so it may not have "
                              "closed the database cleanly; no backup was taken and nothing was migrated")


def migrate(app, images, backup):
    """Run the new image's `<app> migrate` on the stopped database, with the app's
    mounts. If it fails, the database is unchanged and the previous build starts."""
    try:
        migrated = compose_migrate(app, ["docker", "compose"], cwd=app.folder)
    except MigrateFailed as failure:
        say(f"The migration failed, so the database is unchanged:\n{failure}")
        images.start_previous("the migration failed", backup)
    print(f"Database {describe(migrated)}")


def update(app, arguments):
    keep = backup_keep(app)
    config = json.loads(compose(app, "config", "--format", "json", capture_output=True, text=True).stdout)
    project = config["name"]
    container = running_container(app)
    image = config["services"][app.name].get("image") or f"{project}-{app.name}"
    images = Images(app, project, image, container)

    if not arguments.skip_pull:
        run(app, "git", "pull", "--ff-only")
    version = output(app, app.folder / "tools/version.sh")
    images.new = build(app, images.image, version, arguments.context)

    if container:
        rehearse(app, container, images)
        stop(app, container, images)
    try:
        backup = back_up(app, images.revision)
    except LeftoverWal:
        images.start_previous(f"the database has -wal/-shm files beside it, so {app.name} did not shut down cleanly; "
                              "no backup was taken and nothing was migrated. Update again once it stops cleanly")
    except NoVersion as problem:
        images.start_previous(f"the database records no migration version ({problem}), so it can't be migrated; "
                              "no backup was taken and the database is unchanged")
    if backup:
        prune(app, keep)
        print(f"Backup saved: {backup}")
        migrate(app, images, backup)
    else:
        print("No database to back up yet")

    compose(app, "up", "-d", "--no-build", env={app.version_variable: version})
    print(f"Running {running_revision(app)}")


def main():
    parser = argparse.ArgumentParser(
        prog="container:update",
        description="Pull, rebuild, rehearse the migration on a snapshot, back up the stopped database "
                    "to the host, migrate it, then restart the app (or the previous build if migrating failed).",
    )
    parser.add_argument("--app", required=True, help="the app to update, by the name of its folder in apps/")
    parser.add_argument("--skip-pull", action="store_true", help="build the checkout as it is, without git pull")
    parser.add_argument("--context", type=Path, help="build this directory instead of the Compose build context")
    arguments = parser.parse_args()
    try:
        app = App(arguments.app)
    except ValueError as error:
        parser.error(str(error))
    if not (app.folder / "compose.yaml").is_file():
        parser.error(f"there is no app {app.name}: {app.folder} has no compose.yaml")
    try:
        update(app, arguments)
    except Failure as failure:
        say(f"update: {failure}")
        return 1
    except subprocess.CalledProcessError as error:
        say(f"update: {' '.join(map(str, error.cmd[:4]))}… exited with {error.returncode}")
        if error.stderr:
            say(error.stderr if isinstance(error.stderr, str) else error.stderr.decode(errors="replace"))
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
