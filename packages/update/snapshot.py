"""Copy a running app's database without stopping it, and run its `migrate`
command on a database with Compose. container:update uses this, and so can an
app's own tools."""

import json
import re
import subprocess


# The helper image that takes snapshots; built on first use, then cached.
IMAGE = "app-snapshot-helper"
DOCKERFILE = """\
FROM debian:bookworm-slim
RUN apt-get update \\
    && apt-get install -y --no-install-recommends sqlite3 \\
    && rm -rf /var/lib/apt/lists/*
"""
SCRIPT = 'sqlite3 -bail "file:$1?mode=ro" ".backup /tmp/snapshot.db" && cat /tmp/snapshot.db'
# Compose's own progress lines on stderr, such as " Container … Created".
COMPOSE_PROGRESS = re.compile(r"\s*(Container|Network|Volume) ")


class MigrateFailed(Exception):
    """An app's `migrate` command failed; the message is what it said."""


def build_helper():
    """Build the helper image, or find it in Docker's cache."""
    subprocess.run(["docker", "build", "--quiet", "--tag", IMAGE, "-"],
                   input=DOCKERFILE.encode(), stdout=subprocess.DEVNULL, check=True)


def online_snapshot(app, container, destination):
    """Copy the database of a running container of app, given as `docker inspect`
    output, to destination with SQLite's online backup. The helper runs beside the
    container, on the same kernel and mounts, so it locks the database the way the app
    does. It opens it read-only and writes only to its own /tmp. Raises
    CalledProcessError when a step fails."""
    build_helper()
    environment = dict(item.split("=", 1) for item in container["Config"]["Env"])
    command = ["docker", "run", "--rm", "--network", "none", "--volumes-from", container["Id"]]
    if container["Config"]["User"]:
        command += ["--user", container["Config"]["User"]]
    command += [IMAGE, "sh", "-euc", SCRIPT, "sh", environment.get(app.db_variable, app.default_db)]
    with open(destination, "wb") as file:
        subprocess.run(command, stdout=file, check=True)


def compose_migrate(app, compose, **kwargs):
    """Run `<app> migrate --json` in a one-off container of the app's service, with
    its image, mounts and database path. compose is the `docker compose …` command to
    use; kwargs go to subprocess.run. Returns the parsed line (see
    parse_migrated), or raises MigrateFailed."""
    result = subprocess.run([*map(str, compose), "run", "--rm", "--no-deps", "-T", app.name, "migrate", "--json"],
                            capture_output=True, text=True, check=False, **kwargs)
    if result.returncode != 0:
        raise MigrateFailed(failure_message(app, result.stderr, result.returncode))
    return parse_migrated(app, result.stdout)


def parse_migrated(app, stdout):
    """What `<app> migrate --json` printed: {"db", "from", "to"}."""
    try:
        return json.loads(stdout.strip().splitlines()[-1])
    except (IndexError, ValueError):
        raise MigrateFailed(f"{app.name} migrate printed no JSON line: {stdout.strip()!r}") from None


def describe(migrated):
    """A phrase for what happened to the database, after parse_migrated."""
    if migrated["from"] == migrated["to"]:
        return f"already at version {migrated['to']}, so there's nothing to migrate"
    return f"moved from version {migrated['from']} to version {migrated['to']}"


def failure_message(app, stderr, returncode):
    """What a failed `<app> migrate` said on stderr, without Compose's progress."""
    said = [line for line in stderr.splitlines() if line.strip() and not COMPOSE_PROGRESS.match(line)]
    return "\n".join(said).strip() or f"{app.name} migrate exited with status {returncode}"
