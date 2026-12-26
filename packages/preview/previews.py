"""Run a worktree's build of an app as a preview: its own container, database and
Tailscale Serve port. An app runs this from its own tools/preview/preview.py, which
says what differs in that app. See README.md."""

import argparse
import contextlib
import fcntl
import hashlib
import json
import os
from pathlib import Path
import plistlib
import re
import shutil
import signal
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "update"))
from app import App, PACKAGES  # noqa: E402, F401 - for the apps' own scripts and the tests
from snapshot import MigrateFailed, compose_migrate, online_snapshot  # noqa: E402


MADE_UP = "made-up data"


class Failure(Exception):
    """An expected problem, reported without a traceback."""


class NoLiveCopy(Exception):
    """The preview can't run on a copy of the live database. The message says why."""


class Interrupted(KeyboardInterrupt):
    """A signal asked the command to stop."""

    def __init__(self, number):
        super().__init__(number)
        self.number = number


SIGNALS = (signal.SIGINT, signal.SIGTERM, signal.SIGHUP)


def interrupt(number, _frame):
    raise Interrupted(number)


@contextlib.contextmanager
def on_signals(handler):
    """Give every signal that stops a command this handler for a while."""
    before = {number: signal.signal(number, handler) for number in SIGNALS}
    try:
        yield
    finally:
        for number, previous in before.items():
            signal.signal(number, previous)


@contextlib.contextmanager
def live_copy_step(problem):
    """Turn whatever goes wrong in one step of a live copy into NoLiveCopy, so that no
    failure of the live app's side stops a preview. An interruption still does."""
    try:
        yield
    except NoLiveCopy:
        raise
    except subprocess.CalledProcessError as error:
        command = " ".join(map(str, error.cmd[:2]))
        raise NoLiveCopy(f"{problem}: {command} exited with {error.returncode}") from error
    except Exception as error:
        said = (str(error).splitlines() or [""])[-1]
        if not isinstance(error, MigrateFailed):
            said = f"{type(error).__name__}: {said}"
        raise NoLiveCopy(f"{problem}: {said}") from error


def say(message):
    # After SIGHUP the terminal is gone, which must not stop a cleanup.
    with contextlib.suppress(OSError):
        print(message, file=sys.stderr, flush=True)


def slugify(branch, worktree):
    """A short name that is stable for a worktree and distinct between worktrees."""
    tail = re.sub(r"[^a-z0-9]+", "-", branch.rsplit("/", 1)[-1].lower()).strip("-")
    digest = hashlib.sha1(str(worktree).encode()).hexdigest()[:4]
    return f"{tail[:28].strip('-') or 'worktree'}-{digest}"


SLUG = r"[a-z0-9-]+-[0-9a-f]{4}"  # what slugify returns


def describe_migration(migrated):
    """The data line for what `<app> migrate --json` reported, naming the versions
    moved from and to."""
    if migrated["from"] == migrated["to"]:
        return f"snapshot of main, already at migration {migrated['to']}"
    return f"snapshot of main, migrated from migration {migrated['from']} to {migrated['to']}"


def url_for(host, port):
    return f"https://{host}:{port}" if host else f"http://127.0.0.1:{port}"


class Previews:
    """One app's previews. Its containers, images, labels, ports and cleanup job all
    carry the app's name or come from its own port range, so no command touches
    another app's."""

    def __init__(self, app, *, ports, fill, live_by_default=False, live_settings=None, limit=5):
        """ports is the app's own range of preview ports: no other app's may overlap it.
        fill(port) loads the made-up data into the empty app on that localhost port.
        live_by_default copies the live database on every `up`. Without it, only
        `up --live-data` does, and nothing else reads the live app.
        live_settings maps environment variables a live copy takes from the live app to
        the values used otherwise."""
        self.app = app
        self.ports = ports
        self.fill = fill
        self.live_by_default = live_by_default
        self.live_settings = live_settings or {}
        self.limit = limit
        # The git worktree holding this app. It names the preview and decides when gc may
        # remove it, so a preview keeps its identity whichever app directory builds it.
        self.worktree = Path(subprocess.run(
            ["git", "rev-parse", "--show-toplevel"], cwd=app.folder, capture_output=True, text=True,
        ).stdout.strip() or app.folder).resolve()
        self.script = app.folder / "tools/preview/preview.py"
        self.compose_file = app.folder / "compose.preview.yaml"
        self.prefix = f"{app.name}-preview-"
        self.label = f"{app.name}.preview"
        self.variable = f"{app.name.upper()}_PREVIEW"
        self.live_project = os.environ.get(f"{self.variable}_MAIN_PROJECT", app.name)
        self.tailscale = shutil.which("tailscale")
        self.gh = shutil.which("gh")

    # --- Programs -----------------------------------------------------------

    def run(self, *args, check=True, quiet=False, **kwargs):
        """Run a command from the app's folder. Its stdout goes to our stderr unless
        captured, so that stdout carries only the result."""
        if quiet:
            kwargs.update(stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        elif "stdout" not in kwargs and not kwargs.get("capture_output"):
            kwargs["stdout"] = sys.stderr
        return subprocess.run([str(arg) for arg in args], check=check, cwd=self.app.folder, **kwargs)

    def output(self, *args, check=True, **kwargs):
        return self.run(*args, check=check, capture_output=True, text=True, **kwargs).stdout.strip()

    # --- Identity -----------------------------------------------------------

    def current_branch(self):
        return self.output("git", "branch", "--show-current", check=False) or self.worktree.name

    def build_version(self):
        env = {key: value for key, value in os.environ.items() if key != self.app.version_variable}
        described = self.run(
            self.app.folder / "tools/version.sh", env=env, capture_output=True, text=True,
        ).stdout.strip()
        return f"{described}-preview"

    # --- Docker -------------------------------------------------------------

    def previews(self):
        """Every preview of this app on this host, keyed by Compose project name."""
        ids = self.output("docker", "ps", "-aq", "--filter", f"label={self.label}=true").split()
        found = {}
        if not ids:
            return found
        for container in json.loads(self.output("docker", "inspect", *ids)):
            labels = container["Config"]["Labels"]
            project = labels.get("com.docker.compose.project", "")
            # A one-off container fills or migrates a database: the preview isn't there yet.
            if not project.startswith(self.prefix) or labels.get("com.docker.compose.oneoff") == "True":
                continue
            found[project] = {
                "project": project,
                "slug": labels.get(f"{self.label}.slug", project[len(self.prefix):]),
                "port": int(labels.get(f"{self.label}.port", 0)),
                "branch": labels.get(f"{self.label}.branch", ""),
                "worktree": labels.get(f"{self.label}.worktree", ""),
                "version": labels.get(f"{self.label}.version", ""),
                # Empty for a preview from before the tool recorded it.
                "data": labels.get(f"{self.label}.data", ""),
                "state": container["State"]["Status"],
            }
        return found

    def lost_volumes(self):
        """The projects of this app's previews that have a database volume and no preview,
        such as after `up` was killed. Some may belong to an `up` that is under way."""
        listed = self.output("docker", "volume", "ls", "--filter", "label=com.docker.compose.volume=data",
                             "--format", '{{.Label "com.docker.compose.project"}}\t{{.Name}}')
        volumes = [line.split("\t") for line in listed.splitlines()]
        ours = re.compile(re.escape(self.prefix) + SLUG)
        found = self.previews()
        return [project for project, volume in volumes
                if ours.fullmatch(project) and volume == f"{project}_data"
                and project != self.live_project and project not in found]

    @contextlib.contextmanager
    def claim(self, project, wait):
        """Hold a preview for this process, so that no other process takes its volume for a
        lost one while `up` has yet to create the container. Yields False when another
        process holds it and wait is false. The hold ends with the process, however it ends."""
        path = Path.home() / ".cache/app-previews" / f"{project}.lock"
        path.parent.mkdir(parents=True, exist_ok=True)
        while True:
            with open(path, "w") as file:
                try:
                    fcntl.flock(file, fcntl.LOCK_EX | fcntl.LOCK_NB)
                except BlockingIOError:
                    if not wait:
                        yield False
                        return
                    say(f"Waiting for another command on {project}")
                    fcntl.flock(file, fcntl.LOCK_EX)
                # The previous holder deletes the file, and then this lock holds nothing.
                try:
                    current = os.path.samestat(path.stat(), os.fstat(file.fileno()))
                except FileNotFoundError:
                    current = False
                if not current:
                    continue
                try:
                    yield True
                finally:
                    path.unlink(missing_ok=True)
                return

    def compose_command(self, project):
        return ["docker", "compose", "-p", project, "-f", self.compose_file]

    def compose(self, project, *args, env=None, **kwargs):
        return self.run(*self.compose_command(project), *args, env={**os.environ, **(env or {})}, **kwargs)

    def delete(self, project):
        """Delete a preview's container, database volume and network, as far as Docker
        lets it. The commands get a session of their own, out of reach of a Ctrl-C."""
        # No compose file here: the worktree it came from may already be gone.
        self.run("docker", "compose", "-p", project, "down", "--volumes", "--remove-orphans",
                 "--timeout", "30", check=False, quiet=True, start_new_session=True)
        scope = f"label=com.docker.compose.project={project}"
        for kind, listing in (
            ("container", ["ps", "-aq"]), ("volume", ["volume", "ls", "-q"]), ("network", ["network", "ls", "-q"]),
        ):
            for item in self.output("docker", *listing, "--filter", scope, start_new_session=True).split():
                self.run("docker", kind, "rm", "--force", item, check=False, quiet=True, start_new_session=True)

    def holds_data(self, project):
        """Whether the preview still has a database volume, or a container that could make one."""
        scope = f"label=com.docker.compose.project={project}"
        return any(self.output("docker", *listing, "--filter", scope, start_new_session=True)
                   for listing in (["ps", "-aq"], ["volume", "ls", "-q"]))

    def wipe(self, project):
        """Delete the preview's container and database, before it gets new data."""
        self.delete(project)
        if self.holds_data(project):
            raise Failure("the preview's previous data could not be deleted")

    def discard(self, project):
        """Delete a preview that did not get all its data: a later --keep-data must not
        call it complete, and it may be a copy of the live database."""
        with on_signals(signal.SIG_IGN):
            say("Removing the unfinished preview and its data")
            for _ in range(5):
                try:
                    self.delete(project)
                    # A command that was killed half-way can still be creating things.
                    time.sleep(1)
                    if not self.holds_data(project):
                        return
                except subprocess.CalledProcessError:
                    time.sleep(1)
        say(f"Could not remove the preview: its data may still be in the volume {project}_data. "
            f"Once Docker works, run: mise run preview:down {project.removeprefix(self.prefix)}")

    def remove(self, preview):
        """Delete one preview's Serve port, container, database volume and image."""
        if preview["port"]:
            self.serve_off(preview["port"])
        self.delete(preview["project"])
        self.run("docker", "image", "rm", f"{self.app.name}-preview:{preview['slug']}", check=False, quiet=True)
        say(f"Removed preview {preview['slug']}")

    # --- Tailscale ----------------------------------------------------------

    def tailscale_host(self):
        if not self.tailscale:
            return None
        result = self.run("tailscale", "status", "--json", check=False, capture_output=True, text=True)
        if result.returncode != 0:
            return None
        return json.loads(result.stdout).get("Self", {}).get("DNSName", "").rstrip(".") or None

    def served_ports(self):
        if not self.tailscale:
            return set()
        result = self.run("tailscale", "serve", "status", "--json", check=False, capture_output=True, text=True)
        try:
            return {int(port) for port in json.loads(result.stdout or "{}").get("TCP", {})}
        except ValueError:
            return set()

    def serve_on(self, port):
        self.run("tailscale", "serve", "--bg", f"--https={port}", f"http://127.0.0.1:{port}", quiet=True)

    def serve_off(self, port):
        if self.tailscale:
            self.run("tailscale", "serve", f"--https={port}", "off", check=False, quiet=True)

    # --- Garbage collection -------------------------------------------------

    def pull_request_closed(self, branch):
        """True only when the branch has pull requests and none of them is open."""
        if not branch or not self.gh:
            return False
        result = self.run(
            "gh", "pr", "list", "--head", branch, "--state", "all", "--json", "state",
            check=False, capture_output=True, text=True,
        )
        if result.returncode != 0:
            return False
        states = [pull["state"] for pull in json.loads(result.stdout or "[]")]
        return bool(states) and "OPEN" not in states

    def collect(self, keep=None):
        """Remove previews whose worktree is gone or whose pull request is closed or
        merged, and volumes left without a preview, then release Serve ports in this app's range that nothing uses."""
        remaining = {}
        for project, preview in self.previews().items():
            if project == keep:
                remaining[project] = preview
            elif not Path(preview["worktree"]).is_dir():
                say(f"{preview['slug']}: worktree {preview['worktree']} is gone")
                self.remove(preview)
            elif self.pull_request_closed(preview["branch"]):
                say(f"{preview['slug']}: pull request for {preview['branch']} is closed")
                self.remove(preview)
            else:
                remaining[project] = preview
        for project in self.lost_volumes():
            with self.claim(project, wait=False) as claimed:
                # Looked at again now that no `up` can be under way. A running container
                # belongs to an `up` from before the tool claimed previews.
                if claimed and project in self.lost_volumes() and not self.output(
                    "docker", "ps", "-q", "--filter", f"label=com.docker.compose.project={project}",
                ):
                    slug = project.removeprefix(self.prefix)
                    say(f"{slug}: its volume has no container")
                    self.remove({"project": project, "slug": slug, "port": 0})
        used = {preview["port"] for preview in remaining.values()}
        for port in self.served_ports():
            if port in self.ports and port not in used:
                self.serve_off(port)
                say(f"Released unused Serve port {port}")
        return remaining

    # --- Data ---------------------------------------------------------------

    def start(self, project, env):
        """Start the preview on the data in its volume. Returns whether it answers."""
        self.compose(project, "up", "-d", env=env)
        deadline = time.monotonic() + 45
        while time.monotonic() < deadline:
            call = urllib.request.Request(f"http://127.0.0.1:{env[f'{self.variable}_PORT']}/api/openapi.json")
            try:
                with urllib.request.urlopen(call, timeout=10):
                    return True
            except OSError:
                time.sleep(0.5)
        return False

    def live_container(self):
        ids = self.output(
            "docker", "ps", "-q",
            "--filter", f"label=com.docker.compose.project={self.live_project}",
            "--filter", f"label=com.docker.compose.service={self.app.name}",
        ).split()
        return json.loads(self.output("docker", "inspect", ids[0]))[0] if ids else None

    def start_on_live_copy(self, project, env):
        """Start on a snapshot of the running live database, brought up to this worktree's
        schema by its own `migrate`. Returns the data line, or raises NoLiveCopy. The live
        app keeps running, and its database is opened read-only (see snapshot.py)."""
        with live_copy_step("live app not found"):
            live = self.live_container()
        if live is None:
            raise NoLiveCopy(f"no running '{self.live_project}' container to snapshot")
        with live_copy_step("snapshot failed"), \
                tempfile.TemporaryDirectory(prefix=f"{self.app.name}-preview-") as temporary:
            snapshot = Path(temporary) / "snapshot.db"
            online_snapshot(self.app, live, snapshot)
            self.wipe(project)
            with open(snapshot, "rb") as file:
                self.compose(
                    project, "run", "--rm", "--no-deps", "-T", "--entrypoint", "/bin/sh", self.app.name,
                    "-euc", f'umask 077; cat > "${self.app.db_variable}"', env=env, stdin=file,
                )
        with live_copy_step("snapshot not migrated"):
            data = describe_migration(compose_migrate(
                self.app, self.compose_command(project), cwd=self.app.folder, env={**os.environ, **env},
            ))
        with live_copy_step(f"{self.app.name} did not start on the snapshot"):
            environment = dict(item.split("=", 1) for item in live["Config"]["Env"])
            settings = {name: environment.get(name, value) for name, value in self.live_settings.items()}
            started = self.start(project, {**env, **settings, f"{self.variable}_DATA": data})
        if not started:
            raise NoLiveCopy(f"{self.app.name} did not start on the snapshot")
        return data

    def start_on_fresh_data(self, project, env, live):
        """Replace the preview's data, from the live app when live is true and it works,
        and otherwise with made-up data. Returns the data line. Cut short or failing, it
        leaves no preview."""
        data = MADE_UP
        try:
            if live:
                try:
                    return self.start_on_live_copy(project, env)
                except NoLiveCopy as reason:
                    say(f"Starting on made-up data instead of a live copy: {reason}")
                    data = f"{MADE_UP} ({reason})"
            self.start_on_made_up_data(project, {**env, f"{self.variable}_DATA": data})
        except BaseException:
            self.discard(project)
            raise
        return data

    def start_on_kept_data(self, project, env, data):
        """Start on what the volume holds, which the previous run described as data."""
        if not self.start(project, {**env, f"{self.variable}_DATA": data}):
            raise Failure(
                "the preview did not start on its existing data (the schema may have changed). "
                "Run again without --keep-data."
            )
        return f"kept from the previous run: {data}" if data else "kept from the previous run"

    def start_on_made_up_data(self, project, env):
        """Start on an empty database and load the app's made-up data into it."""
        self.wipe(project)
        if not self.start(project, env):
            self.compose(project, "logs", "--tail", "30", env=env, check=False)
            raise Failure("the preview did not start; its last log lines are above")
        self.fill(int(env[f"{self.variable}_PORT"]))

    # --- Commands -----------------------------------------------------------

    def free_port(self, taken):
        for port in self.ports:
            if port in taken:
                continue
            with socket.socket() as probe:
                try:
                    probe.bind(("127.0.0.1", port))
                except OSError:
                    continue
            return port
        raise Failure(f"no free port between {self.ports.start} and {self.ports.stop - 1}")

    def up(self, arguments):
        branch = self.current_branch()
        slug = slugify(branch, self.worktree)
        project = self.prefix + slug
        with self.claim(project, wait=True):
            self.start_preview(arguments, branch, slug, project)

    def start_preview(self, arguments, branch, slug, project):
        existing = self.collect(keep=project)
        mine = existing.pop(project, None)
        if len(existing) >= self.limit:
            names = ", ".join(sorted(preview["slug"] for preview in existing.values()))
            raise Failure(
                f"{self.limit} previews are already running ({names}). "
                "Remove one first: mise run preview:down <slug>"
            )
        taken = {preview["port"] for preview in existing.values()} | self.served_ports()
        port = mine["port"] if mine and mine["port"] in self.ports else self.free_port(taken)

        version = self.build_version()
        env = {
            f"{self.variable}_SLUG": slug,
            f"{self.variable}_PORT": str(port),
            f"{self.variable}_BRANCH": branch,
            f"{self.variable}_WORKTREE": str(self.worktree),
            self.app.version_variable: version,
            **self.live_settings,
        }
        say(f"Building {version} from {self.app.folder}")
        self.compose(project, "build", env=env)
        if arguments.keep_data and mine:
            data = self.start_on_kept_data(project, env, mine["data"])
        else:
            data = self.start_on_fresh_data(project, env, arguments.live_data)

        host = self.tailscale_host()
        if host:
            self.serve_on(port)
        else:
            say("Tailscale is not available, so the preview is reachable from this machine only")
        print(f"Preview ready: {url_for(host, port)}")
        print(f"  version  {version}")
        print(f"  data     {data}")
        print(f"  remove   mise run preview:down {slug}")

    def down(self, arguments):
        found = self.previews()
        if arguments.all:
            targets = list(found.values())
        elif arguments.slug:
            targets = [p for p in found.values() if arguments.slug in (p["slug"], p["project"])]
            if not targets:
                raise Failure(f"no preview named {arguments.slug}. Run mise run preview:list")
        else:
            slug = slugify(self.current_branch(), self.worktree)
            # A preview whose container is already gone can still hold a volume and image.
            project = self.prefix + slug
            targets = [found.get(project) or {"project": project, "slug": slug, "port": 0}]
        for preview in targets:
            self.remove(preview)
        self.collect()

    def gc(self, arguments):
        remaining = self.collect()
        say(f"{len(remaining)} preview(s) remain")

    def listing(self, arguments):
        found = sorted(self.previews().values(), key=lambda preview: preview["port"])
        if arguments.json:
            host = self.tailscale_host()
            print(json.dumps([{**preview, "url": url_for(host, preview["port"])} for preview in found], indent=2))
            return
        if not found:
            say("No previews are running")
            return
        host = self.tailscale_host()
        for preview in found:
            print("\t".join((preview["slug"], preview["state"], url_for(host, preview["port"]),
                             preview["branch"], preview["version"], preview["data"])))

    def schedule(self, arguments):
        """Install a daily launchd job that runs gc from the main checkout."""
        if sys.platform != "darwin":
            raise Failure(
                "automatic scheduling is implemented for macOS only. On Linux add a cron entry:\n"
                f"  0 4 * * * {sys.executable} {self.script} gc"
            )
        main = self.output("git", "worktree", "list", "--porcelain").splitlines()[0].removeprefix("worktree ")
        if Path(main).resolve() != self.worktree:
            raise Failure(f"run this from the main checkout ({main}): a worktree can be deleted under the job")
        label = f"com.{self.app.name}.preview-gc"
        target = Path.home() / "Library/LaunchAgents" / f"{label}.plist"
        logs = Path.home() / f"Library/Logs/{self.app.name}-preview-gc.log"
        target.parent.mkdir(parents=True, exist_ok=True)
        with open(target, "wb") as file:
            plistlib.dump({
                "Label": label,
                "ProgramArguments": [sys.executable, str(self.script), "gc"],
                "WorkingDirectory": str(self.app.folder),
                "EnvironmentVariables": {"PATH": os.environ["PATH"], "HOME": str(Path.home())},
                "StartCalendarInterval": {"Hour": 4, "Minute": 0},
                "StandardOutPath": str(logs),
                "StandardErrorPath": str(logs),
            }, file)
        domain = f"gui/{os.getuid()}"
        self.run("launchctl", "bootout", f"{domain}/{label}", check=False, quiet=True)
        self.run("launchctl", "bootstrap", domain, target)
        print(f"Installed {target}: previews are collected daily at 04:00, logging to {logs}")

    # --- Command line -------------------------------------------------------

    def parser(self):
        parser = argparse.ArgumentParser(
            prog="preview", description=f"Run this worktree's build of {self.app.name} as a preview.",
        )
        commands = parser.add_subparsers(dest="command", required=True)

        command = commands.add_parser("up", help="build, fill and expose this worktree's preview")
        source = command.add_mutually_exclusive_group()
        source.add_argument("--keep-data", action="store_true",
                            help="rebuild without replacing the preview's database")
        if not self.live_by_default:
            source.add_argument("--live-data", action="store_true",
                                help="start on a copy of the live database instead of made-up data")
        command.set_defaults(action=self.up, live_data=self.live_by_default)

        command = commands.add_parser("down", help="remove this worktree's preview, or the named one")
        command.add_argument("slug", nargs="?", help="a preview from the list command")
        command.add_argument("--all", action="store_true", help=f"remove every {self.app.name} preview")
        command.set_defaults(action=self.down)

        command = commands.add_parser("gc", help="remove previews whose worktree or pull request is gone")
        command.set_defaults(action=self.gc)

        command = commands.add_parser("list", help="show every preview and its URL")
        command.add_argument("--json", action="store_true", help="print JSON")
        command.set_defaults(action=self.listing)

        command = commands.add_parser("schedule", help="install a daily gc job (macOS launchd)")
        command.set_defaults(action=self.schedule)
        return parser

    def main(self, argv=None):
        arguments = self.parser().parse_args(argv)
        try:
            if arguments.action != self.schedule and not shutil.which("docker"):
                raise Failure("docker not found: previews run in Docker")
            with on_signals(interrupt):
                arguments.action(arguments)
        except Interrupted as interrupted:
            say("preview: interrupted")
            return 128 + interrupted.number
        except Failure as failure:
            say(f"preview: {failure}")
            return 1
        except subprocess.CalledProcessError as error:
            say(f"preview: {' '.join(map(str, error.cmd[:4]))}… exited with {error.returncode}")
            if error.stderr:
                say(error.stderr if isinstance(error.stderr, str) else error.stderr.decode(errors="replace"))
            return 1
        return 0
