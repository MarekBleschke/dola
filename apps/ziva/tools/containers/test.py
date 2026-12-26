"""Exercise the real image and documented backup/restore with isolated storage."""

import json
import os
from pathlib import Path
import re
import shlex
import shutil
import sqlite3
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request

sys.path.insert(0, str(Path(__file__).resolve().parents[4] / "packages/update"))
from app import App  # noqa: E402
from isolated import bind_data, compose_config, isolate, volume_data  # noqa: E402


ZIVA = App("ziva")
ROOT = ZIVA.folder
VOLUME_USER = "10001:10001"
PROJECT = f"ziva-container-test-{os.getpid()}"
BASE = ["docker", "compose", "-p", PROJECT, "-f", str(ROOT / "compose.yaml")]


def run(*args, **kwargs):
    return subprocess.run(args, check=True, cwd=ROOT, **kwargs)


def output(*args):
    return run(*args, capture_output=True, text=True).stdout.strip()


config = compose_config(ZIVA)
service = config["services"]["ziva"]
assert service["ports"][0]["host_ip"] == "127.0.0.1"
assert service["restart"] == "always"
assert service["stop_grace_period"] == "30s"

run(*BASE, "build")
isolate(ZIVA, config, PROJECT)


def check_data(folder=""):
    """Run check_data.py on compose.yaml with ZIVA_DATA=folder. Returns its error, or ""."""
    environment = {**os.environ, "COMPOSE_PROJECT_NAME": PROJECT, "COMPOSE_FILE": "compose.yaml",
                   "ZIVA_DATA": str(folder)}
    return subprocess.run([sys.executable, "tools/containers/check_data.py"], cwd=ROOT, env=environment,
                          capture_output=True, text=True).stderr


def install_catalog(file):
    """Run catalog:install's script on the test project. Returns what it reports."""
    return subprocess.run(["tools/catalog/install.sh", str(file)], cwd=ROOT, capture_output=True, text=True,
                          env={**os.environ, "COMPOSE_PROJECT_NAME": PROJECT})


blocks = re.findall(r"```sh\n(.*?)\n```", (ROOT / "docs/containers.md").read_text(), re.S)
backup_script = next(block for block in blocks if 'partial="$(mktemp' in block)
restore_script = next(block for block in blocks if "backup=/absolute/path/to/ziva-backup.db" in block)

with tempfile.TemporaryDirectory(prefix="ziva-container-test-") as temporary:
    directory = Path(temporary)
    compose_file = directory / "compose.json"
    compose = ["docker", "compose", "-p", PROJECT, "-f", str(compose_file)]

    def write_config():
        compose_file.write_text(json.dumps(config))

    def dc(*args):
        return run(*compose, *args)

    def request(path, payload=None):
        port = output(*compose, "port", "ziva", "8580").rsplit(":", 1)[1]
        data = None if payload is None else json.dumps(payload).encode()
        req = urllib.request.Request(
            f"http://127.0.0.1:{port}{path}", data=data,
            headers={"Content-Type": "application/json"},
        )
        with urllib.request.urlopen(req, timeout=5) as response:
            return response.read()

    def start():
        dc("up", "-d", "--no-build")
        for _ in range(60):
            try:
                request("/api/recipes")
                return
            except (urllib.error.URLError, TimeoutError, OSError):
                time.sleep(0.5)
        dc("logs")
        raise AssertionError("container did not become ready")

    def names():
        return [recipe["name"] for recipe in json.loads(request("/api/recipes"))]

    def backup():
        dc("down")
        script = backup_script.replace("docker compose", shlex.join(compose))
        subprocess.run(["sh", "-c", script], cwd=directory, check=True)
        return max(directory.glob("ziva-backup-*.db"), key=lambda path: path.stat().st_mtime_ns)

    def restore(source):
        script = restore_script.replace("docker compose", shlex.join(compose))
        script = script.replace("backup=/absolute/path/to/ziva-backup.db", f"backup={shlex.quote(str(source))}")
        subprocess.run(["sh", "-c", script], cwd=directory, check=True)

    def installed_catalog():
        return output(*compose, "exec", "-T", "ziva", "sh", "-c", "stat -c %u:%g /data/catalog.sqlite; cat /data/catalog.sqlite")

    write_config()
    catalog = directory / "built.sqlite"
    catalog.write_text("a Catalog")
    try:
        result = install_catalog(catalog)
        assert result.returncode != 0 and "no ziva container" in result.stderr, result
        assert check_data() == ""
        start()
        result = install_catalog(catalog)
        assert f"volume {PROJECT}_data" in result.stdout, result
        assert installed_catalog() == f"{VOLUME_USER}\na Catalog"
        assert check_data() == ""
        assert "would now start on the folder" in check_data(directory)
        assert "doesn't exist" in check_data(directory / "nonexistent")
        assert b"<html" in request("/")
        assert b"precache" in request("/sw.js") or b"workbox" in request("/sw.js")
        request("/api/recipes", {"name": "Container persistence", "servings": 2})
        dc("stop")
        container = output(*compose, "ps", "-aq", "ziva")
        assert output("docker", "inspect", "-f", "{{.State.ExitCode}}", container) == "0"
        saved = backup()
        with sqlite3.connect(saved) as db:
            assert db.execute("PRAGMA integrity_check").fetchone() == ("ok",)
        # Rebuild/recreate must not replace data with a fresh database.
        run(*BASE, "build")
        start()
        assert names() == ["Container persistence"]
        request("/api/recipes", {"name": "After backup"})
        dc("down")
        restore(saved)
        start()
        assert names() == ["Container persistence"]
        dc("down")

        # Reuse a host-owned 0600 database, with a custom filename.
        host_data = directory / "existing"
        host_data.mkdir(mode=0o700)
        host_db = host_data / "meals.db"
        shutil.copyfile(saved, host_db)
        host_db.chmod(0o600)
        original_owner = (host_db.stat().st_uid, host_db.stat().st_gid)
        bind_data(ZIVA, service, host_data, "meals.db")
        write_config()
        start()
        assert names() == ["Container persistence"]
        request("/api/recipes", {"name": "Bind-mounted data"})
        result = install_catalog(catalog)
        assert str(host_data) in result.stdout, result
        assert (host_data / "catalog.sqlite").read_text() == "a Catalog"
        assert (host_data / "catalog.sqlite").stat().st_uid == os.getuid()
        assert check_data(host_data) == ""
        assert f"set ZIVA_DATA={host_data.resolve()}" in check_data()
        saved_bind = backup()
        assert (host_db.stat().st_uid, host_db.stat().st_gid) == original_owner
        assert host_db.stat().st_mode & 0o777 == 0o600
        restore(saved_bind)
        start()
        assert set(names()) == {"Container persistence", "Bind-mounted data"}
        dc("down")

        service["volumes"][0]["source"] = str(directory / "nonexistent")
        write_config()
        result = subprocess.run([*compose, "up", "-d", "--no-build"], cwd=ROOT)
        assert result.returncode != 0, "missing bind directory should fail"
        assert not (directory / "nonexistent").exists()
        print("PASS: UI/API, shutdown, rebuild persistence, backup/restore, existing DB, missing path, Catalog install, data check")
    finally:
        # Only this test project's disposable resources are removed.
        volume_data(ZIVA, service)
        write_config()
        dc("down", "--volumes", "--remove-orphans")
        run("docker", "image", "rm", f"{PROJECT}-ziva")
