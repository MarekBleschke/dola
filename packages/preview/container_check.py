"""Drive one app's previews with real Docker, next to a disposable "live" app. The app's
real project and its real previews are never touched, and neither is Tailscale.

An app runs it from a script of its own, with the same records update/container_test.py
takes:

    check_previews(PREVIEWS, Recipes())"""

import contextlib
import io
import json
import os
from pathlib import Path
import signal
import subprocess
import tempfile
import threading
import time
import urllib.request

import previews  # noqa: F401 - puts packages/update on the path
from isolated import compose_config, isolate
from snapshot import IMAGE as SQLITE_IMAGE, build_helper


def check_previews(tool, records):
    """Run every scenario, raising AssertionError at the first that goes wrong."""
    app = tool.app
    live_project = f"{app.name}-live-test-{os.getpid()}"
    live_volume = f"{live_project}_data"
    live_args = () if tool.live_by_default else ("--live-data",)

    with tempfile.TemporaryDirectory(prefix=f"{app.name}-preview-test-") as temporary:
        # Its own project names, worktree and ports. The real commands skip these previews,
        # because their project names lack the real prefix, and these skip the real ones.
        tool.prefix = f"{app.name}-test-{os.getpid()}-preview-"
        tool.worktree = Path(temporary).resolve()
        tool.ports = range(28701, 28721)
        tool.live_project = live_project
        tool.tailscale = tool.gh = None

        config = compose_config(app)
        service = isolate(app, config, live_project)
        compose_file = tool.worktree / "live.json"
        live = ["docker", "compose", "-p", live_project, "-f", str(compose_file)]
        container_port = service["ports"][0].rsplit(":", 1)[1]

        def output(*args):
            return subprocess.run(args, check=True, cwd=app.folder, capture_output=True, text=True).stdout.strip()

        def command(*args):
            out = io.StringIO()
            with contextlib.redirect_stdout(out):
                status = tool.main(args)
            print(out.getvalue())
            assert status == 0, f"preview {' '.join(args)} exited with {status}"
            return out.getvalue()

        def up(*args):
            [line] = [line for line in command("up", *args).splitlines() if line.startswith("  data ")]
            return line.removeprefix("  data ").strip()

        def requester(address):
            def request(path, payload=None, method=None):
                data = None if payload is None else json.dumps(payload).encode()
                call = urllib.request.Request(f"http://{address}{path}", data=data, method=method,
                                              headers={"Content-Type": "application/json"})
                with urllib.request.urlopen(call, timeout=10) as response:
                    return json.loads(response.read() or "null")
            return request

        def preview():
            [found] = tool.previews().values()
            return found

        def in_preview():
            return records.names(requester(f"127.0.0.1:{preview()['port']}"))

        def live_request(*args):
            return requester(output(*live, "port", app.name, container_port))(*args)

        def sqlite(script):
            """Run a shell script beside the live app, with sqlite3 and its volume."""
            return output("docker", "run", "--rm", "--volume", f"{live_volume}:/data", SQLITE_IMAGE, "sh", "-euc", script)

        def leftovers():
            """Everything Docker still has of the preview."""
            return [output("docker", *listing, "--filter", f"label=com.docker.compose.project={tool.prefix}{slug}")
                    for listing in (("ps", "-aq"), ("volume", "ls", "-q"), ("network", "ls", "-q"))]

        def interrupt_once_a_volume_exists():
            for _ in range(1200):
                if leftovers()[1]:
                    os.kill(os.getpid(), signal.SIGTERM)
                    return
                time.sleep(0.05)

        def live_state():
            """The live database's files and container, to see that a copy changes neither."""
            files = sqlite(f"sha256sum {app.default_db} {app.default_db}-wal")
            container = output(*live, "ps", "-q", app.name)
            return files, container, output("docker", "inspect", "-f", "{{.State.StartedAt}}", container)

        try:
            # Nothing to copy: made-up data, with a reason only when a copy was wanted.
            missing = f"made-up data (no running '{live_project}' container to snapshot)"
            assert up(*live_args) == missing
            made_up = in_preview()
            assert made_up, "the made-up data is there"
            assert preview()["data"] == missing

            # A live app appears, running the same build.
            build_helper()
            slug = preview()["slug"]
            service["image"] = f"{app.name}-preview:{slug}"
            compose_file.write_text(json.dumps(config))
            subprocess.run([*live, "up", "-d", "--no-build", "--wait"], check=True, cwd=app.folder)
            for _ in range(60):
                try:
                    records.names(live_request)
                    break
                except OSError:
                    time.sleep(0.5)
            records.add(live_request, "Only in the live app")
            before = live_state()

            if not tool.live_by_default:
                assert up() == "made-up data"
                assert in_preview() == made_up, "nothing came from the live app"

            # A copy, taken while the live app runs.
            copied = up(*live_args)
            assert copied.startswith("snapshot of main, already at migration "), copied
            assert in_preview() == {"Only in the live app"}
            assert live_state() == before, "the live database and container are unchanged"

            # What a preview does stays in the preview, also after a rebuild that keeps its data.
            records.add(requester(f"127.0.0.1:{preview()['port']}"), "Only in the preview")
            assert up("--keep-data") == f"kept from the previous run: {copied}"
            assert in_preview() == {"Only in the live app", "Only in the preview"}
            assert records.names(live_request) == {"Only in the live app"}
            assert live_state() == before

            # A live database this build can't migrate.
            sqlite(f"sqlite3 {app.default_db} 'UPDATE platform_schema SET version = 9999'")
            newer = up(*live_args)
            assert newer.startswith("made-up data (snapshot not migrated: "), newer
            assert in_preview() == made_up

            command("down")
            assert tool.previews() == {}
            assert leftovers() == ["", "", ""]

            # Stopped while the live copy has a volume and no container yet.
            stopper = threading.Thread(target=interrupt_once_a_volume_exists)
            stopper.start()
            status = tool.main(["up", *live_args])
            stopper.join()
            assert status == 128 + signal.SIGTERM, status
            assert leftovers() == ["", "", ""]

            # A volume that lost its container, and one that gc must leave alone.
            up()
            output("docker", "rm", "--force", *leftovers()[0].split())
            assert leftovers()[1] and tool.previews() == {}
            command("gc")
            assert leftovers() == ["", "", ""]
            assert records.names(live_request) == {"Only in the live app"}
            print("PASS: made-up data, a live copy, kept data, both fallbacks, down, an interrupted up, gc")
        finally:
            for found in tool.previews().values():
                tool.remove(found)
            for project in tool.lost_volumes():
                tool.delete(project)
            if compose_file.exists():
                subprocess.run([*live, "down", "--volumes", "--remove-orphans"], check=True, cwd=app.folder)
                # The live app held it, so the preview's removal may have left it.
                subprocess.run(["docker", "image", "rm", service["image"]], cwd=app.folder,
                               check=False, capture_output=True)
