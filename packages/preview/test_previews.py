"""Unit tests of the preview commands. Nothing real is reached: every program the tool
runs (docker, tailscale, gh, git, launchctl) is answered by FakeHost, and so is the
HTTP call that asks whether a preview is ready. container_check.py uses real Docker."""

import contextlib
import importlib.util
import io
import json
import plistlib
import signal
import subprocess
import sys
import tempfile
import unittest
import urllib.error
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).parent))
import previews
from previews import PACKAGES, App, Previews


PANTRY_PORTS = range(9101, 9105)
GARAGE_PORTS = range(9201, 9205)


class FakeHost:
    """A machine with Docker, Tailscale, gh and launchd, in memory."""

    def __init__(self, folder):
        self.folder = folder
        self.containers = []
        self.databases = {}  # preview project -> what its volume holds
        self.served = set()
        self.branch = "someone/new-shelf"
        self.closed_branches = set()
        self.live_reads = 0
        self.snapshot_works = True
        self.migrated = {"db": "/data/pantry.db", "from": 2, "to": 2}
        self.migrate_error = None
        self.volume_names = {}  # preview project -> its volume, when not <project>_data
        self.undeletable = False  # whether volumes stay when they are removed
        self.refuses = set()  # database contents the app won't start on
        self.fails = None  # given a docker command's arguments, whether it exits with 1
        self.interrupts = None  # given a docker command's arguments, the signal that arrives during it
        self.launchd_calls = []
        self.clock = 0

    def add_live(self, app, database, **environment):
        self.containers.append({
            "Id": f"live-{app}", "State": {"Status": "running"},
            "Config": {
                "User": "10001", "Env": [f"{key}={value}" for key, value in environment.items()],
                "Labels": {"com.docker.compose.project": app, "com.docker.compose.service": app},
            },
        })
        self.live = database

    def add_preview(self, app, slug, port, branch="feature", worktree=None, **labels):
        """A preview with the labels the tool gave it before it was shared."""
        project = f"{app}-preview-{slug}"
        self.containers.append({
            "Id": project, "State": {"Status": "running"},
            "Config": {"User": "", "Env": [], "Labels": {
                "com.docker.compose.project": project, "com.docker.compose.service": app,
                f"{app}.preview": "true", f"{app}.preview.slug": slug, f"{app}.preview.port": str(port),
                f"{app}.preview.branch": branch, f"{app}.preview.worktree": str(worktree or self.folder),
                f"{app}.preview.version": "abc-preview",
                **{f"{app}.preview.{key}": value for key, value in labels.items()},
            }},
        })
        self.databases[project] = "older data"
        self.served.add(port)

    def preview_projects(self):
        return sorted(project for container in self.containers
                      if "-preview-" in (project := container["Config"]["Labels"]["com.docker.compose.project"]))

    # What subprocess.run would do.
    def run(self, command, check=False, stdin=None, stdout=None, env=None, **_):
        command = [str(part) for part in command]
        code, out, err = self.answer(command, stdin, env or {})
        if isinstance(out, bytes):
            stdout.write(out)
        if code and check:
            raise subprocess.CalledProcessError(code, command, out, err)
        return subprocess.CompletedProcess(command, code, out, err)

    def answer(self, command, stdin, env):
        program, *args = command
        if program.endswith("version.sh"):
            return 0, "abc123", ""
        return getattr(self, program)(args, stdin, env)

    def git(self, args, *_):
        return 0, {"rev-parse": str(self.folder), "branch": self.branch,
                   "worktree": f"worktree {self.folder}\nHEAD abc\n"}[args[0]], ""

    def gh(self, args, *_):
        branch = args[args.index("--head") + 1]
        return 0, json.dumps([{"state": "MERGED"}] if branch in self.closed_branches else []), ""

    def launchctl(self, args, *_):
        self.launchd_calls.append(args)
        return 0, "", ""

    def tailscale(self, args, *_):
        if args == ["status", "--json"]:
            return 0, json.dumps({"Self": {"DNSName": "host.example.ts.net."}}), ""
        if args == ["serve", "status", "--json"]:
            return 0, json.dumps({"TCP": {str(port): {} for port in self.served}}), ""
        port = int(next(arg for arg in args if arg.startswith("--https=")).split("=")[1])
        self.served.discard(port) if args[-1] == "off" else self.served.add(port)
        return 0, "", ""

    def docker(self, args, stdin, env):
        if self.interrupts and (number := self.interrupts(args)):
            signal.raise_signal(number)
        if self.fails and self.fails(args):
            return 1, "", "refused"
        if args[0] == "compose":
            return self.compose(args[2], args[5:] if args[3] == "-f" else args[3:], stdin, env)
        if args[0] == "ps":
            wanted = [arg.removeprefix("label=").split("=", 1) for arg in args if arg.startswith("label=")]
            return 0, "\n".join(
                container["Id"] for container in self.containers
                if all(container["Config"]["Labels"].get(key) == value for key, value in wanted)
                and ("-aq" in args or container["State"]["Status"] == "running")
            ), ""
        if args[0] == "inspect":
            return 0, json.dumps([c for c in self.containers if c["Id"] in args[1:]]), ""
        if args[:2] == ["volume", "ls"]:
            return 0, self.volumes(args), ""
        if args[:2] == ["volume", "rm"] and not self.undeletable:
            self.databases.pop(args[-1].removesuffix("_data"), None)
        if args[0] == "run":
            assert "--volumes-from" in args
            self.live_reads += 1
            return (0, self.live.encode(), "") if self.snapshot_works else (1, "", "disk I/O error")
        return 0, "", ""  # build, and the volume, network and image commands

    def volumes(self, args):
        """Compose's volumes: every preview's, and the live apps'."""
        projects = [*self.databases, *{c["Config"]["Labels"]["com.docker.compose.project"] for c in self.containers}]
        wanted = [arg.removeprefix("label=com.docker.compose.project=") for arg in args
                  if arg.startswith("label=com.docker.compose.project=")]
        names = {project: self.volume_names.get(project, f"{project}_data") for project in projects if not wanted or project in wanted}
        return "\n".join(f"{project}\t{name}" if "--format" in args else name for project, name in names.items())

    def compose(self, project, args, stdin, env):
        if args[0] == "down":
            self.containers = [c for c in self.containers
                               if c["Config"]["Labels"]["com.docker.compose.project"] != project]
            if not self.undeletable:
                self.databases.pop(project, None)
        elif args[0] == "up":
            app = project.split("-preview-")[0]
            variables = {key.removeprefix(f"{app.upper()}_PREVIEW_").lower(): value
                         for key, value in env.items() if key.startswith(f"{app.upper()}_PREVIEW_")}
            database = self.databases.get(project, "empty")
            self.compose(project, ["down"], None, {})
            self.add_preview(app, variables.pop("slug"), variables.pop("port"), **variables)
            self.served.discard(env[f"{app.upper()}_PREVIEW_PORT"])
            self.databases[project] = database
            self.environment = env
        elif args[0] == "run" and "migrate" in args:
            if self.migrate_error:
                return 1, "", self.migrate_error
            return 0, json.dumps(self.migrated), ""
        elif args[0] == "run":
            self.databases[project] = stdin.read().decode()
        return 0, "", ""

    def urlopen(self, call, timeout):
        port = int(call.full_url.split(":")[2].split("/")[0])
        for container in self.containers:
            labels = container["Config"]["Labels"]
            project = labels["com.docker.compose.project"]
            if str(port) in (labels.get("pantry.preview.port"), labels.get("garage.preview.port")) \
                    and self.databases[project] not in self.refuses:
                return io.BytesIO(b"{}")
        raise urllib.error.URLError("connection refused")

    def sleep(self, seconds):
        self.clock += seconds


class PreviewTest(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.folder = Path(directory.name).resolve()
        self.host = FakeHost(self.folder)
        self.filled = []
        for patch in (
            mock.patch("subprocess.run", lambda *args, **options: self.host.run(*args, **options)),
            mock.patch("urllib.request.urlopen", lambda *args, **options: self.host.urlopen(*args, **options)),
            mock.patch.object(previews.shutil, "which", lambda tool: f"/bin/{tool}"),
            mock.patch.object(previews.time, "sleep", lambda seconds: self.host.sleep(seconds)),
            mock.patch.object(previews.time, "monotonic", lambda: self.host.clock),
            mock.patch.dict(previews.os.environ, {"HOME": str(self.folder)}),
        ):
            patch.start()
            self.addCleanup(patch.stop)

    def app(self, name="pantry", ports=PANTRY_PORTS, **options):
        app = App(name)
        app.folder = self.folder
        return Previews(app, ports=ports, fill=self.fill, **options)

    def fill(self, port):
        self.filled.append(port)

    def run_command(self, tool, *argv):
        """Runs a command. Returns what it printed on stdout."""
        status, out, err = self.try_command(tool, *argv)
        self.assertEqual(status, 0, err)
        return out

    def try_command(self, tool, *argv):
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            status = tool.main(argv)
        return status, out.getvalue(), err.getvalue()

    def data_line(self, out):
        [line] = [line for line in out.splitlines() if line.startswith("  data ")]
        return line.removeprefix("  data ").strip()


class Up(PreviewTest):
    def test_an_app_with_private_data_starts_on_made_up_data_and_never_reads_the_live_database(self):
        self.host.add_live("pantry", "private")
        out = self.run_command(self.app(), "up")
        self.assertEqual(self.data_line(out), "made-up data")
        self.assertEqual(self.host.live_reads, 0)
        self.assertEqual(self.filled, [9101])
        self.assertIn("Preview ready: https://host.example.ts.net:9101", out)

    def test_live_data_is_copied_when_asked_for(self):
        self.host.add_live("pantry", "private")
        out = self.run_command(self.app(), "up", "--live-data")
        self.assertEqual(self.data_line(out), "snapshot of main, already at migration 2")
        [project] = self.host.preview_projects()
        self.assertEqual(self.host.databases[project], "private")
        self.assertEqual(self.filled, [])

    def test_the_data_line_names_the_migrations_a_copy_went_through(self):
        self.host.add_live("pantry", "private")
        self.host.migrated = {"db": "/data/pantry.db", "from": 2, "to": 5}
        out = self.run_command(self.app(), "up", "--live-data")
        self.assertEqual(self.data_line(out), "snapshot of main, migrated from migration 2 to 5")

    def test_an_app_can_copy_its_live_data_by_default(self):
        self.host.add_live("pantry", "recipes", PANTRY_LOCALE="de_DE")
        tool = self.app(live_by_default=True, live_settings={"PANTRY_LOCALE": "C"})
        out = self.run_command(tool, "up")
        self.assertEqual(self.data_line(out), "snapshot of main, already at migration 2")
        self.assertEqual(self.host.environment["PANTRY_LOCALE"], "de_DE")

    def test_a_copy_that_fails_falls_back_to_made_up_data_and_says_why(self):
        def no_live():
            self.host.containers.clear()

        def broken_snapshot():
            self.host.snapshot_works = False

        def failed_migration():
            self.host.migrate_error = " Container pantry-run-1 Created\npantry: the database is newer than this build\n"

        def refused():
            self.host.refuses = {"private"}

        for spoil, reason in (
            (no_live, "no running 'pantry' container to snapshot"),
            (broken_snapshot, "snapshot failed: docker run exited with 1"),
            (failed_migration, "snapshot not migrated: pantry: the database is newer than this build"),
            (refused, "pantry did not start on the snapshot"),
        ):
            with self.subTest(reason):
                self.host = FakeHost(self.folder)
                self.filled.clear()
                self.host.add_live("pantry", "private")
                spoil()
                out = self.run_command(self.app(), "up", "--live-data")
                self.assertEqual(self.data_line(out), f"made-up data ({reason})")
                self.assertEqual(self.filled, [9101])
                [project] = self.host.preview_projects()
                self.assertEqual(self.host.databases[project], "empty", "nothing of the live copy is left")

    def test_any_docker_command_that_fails_for_the_live_copy_also_falls_back(self):
        def stopped_meanwhile(args):
            return args == ["inspect", "live-pantry"]

        def listing(args):
            return args[0] == "ps" and "label=com.docker.compose.project=pantry" in args

        def starting(args):
            return "up" in args and "private" in self.host.databases.values()

        for fails, reason in (
            (stopped_meanwhile, "live app not found: docker inspect exited with 1"),
            (listing, "live app not found: docker ps exited with 1"),
            (starting, "pantry did not start on the snapshot: docker compose exited with 1"),
        ):
            with self.subTest(reason):
                self.host = FakeHost(self.folder)
                self.filled.clear()
                self.host.add_live("pantry", "private")
                self.host.fails = fails
                out = self.run_command(self.app(), "up", "--live-data")
                self.assertEqual(self.data_line(out), f"made-up data ({reason})")
                self.assertEqual(self.filled, [9101])
                self.assertEqual(list(self.host.databases.values()), ["empty"])

    def test_an_unexpected_error_in_the_live_copy_also_falls_back(self):
        self.host.add_live("pantry", "private")
        self.host.migrated = {"unexpected": True}
        out = self.run_command(self.app(), "up", "--live-data")
        self.assertEqual(self.data_line(out), "made-up data (snapshot not migrated: KeyError: 'from')")
        self.assertEqual(list(self.host.databases.values()), ["empty"])

    def test_nothing_of_the_live_copy_is_left_when_made_up_data_fails_too(self):
        self.host.add_live("pantry", "private")
        self.host.fails = lambda args: "up" in args
        status, out, err = self.try_command(self.app(), "up", "--live-data")
        self.assertEqual((status, out), (1, ""))
        self.assertIn("exited with 1", err)
        self.assertEqual(self.host.databases, {})

    def test_a_copy_that_cannot_be_cleared_is_never_called_made_up(self):
        self.host.add_live("pantry", "private")
        self.host.migrate_error = "too new"
        self.host.undeletable = True
        status, out, err = self.try_command(self.app(), "up", "--live-data")
        self.assertEqual((status, out, self.filled), (1, "", []))
        [project] = self.host.databases
        self.assertIn(f"its data may still be in the volume {project}_data", err)

    def test_kept_data_stays_and_the_data_line_still_says_which_it_is(self):
        self.host.add_live("pantry", "private")
        tool = self.app()
        first = self.run_command(tool, "up", "--live-data")
        reads = self.host.live_reads
        for _ in range(2):
            out = self.run_command(tool, "up", "--keep-data")
            self.assertEqual(self.data_line(out),
                             "kept from the previous run: snapshot of main, already at migration 2")
        self.assertEqual(out.splitlines()[0], first.splitlines()[0], "the address stays")
        [project] = self.host.preview_projects()
        self.assertEqual(self.host.databases[project], "private")
        self.assertEqual((self.host.live_reads, self.filled), (reads, []))

    def test_a_preview_from_before_the_tool_was_shared_can_keep_its_data(self):
        tool = self.app()
        slug = previews.slugify(self.host.branch, self.folder)
        self.host.add_preview("pantry", slug, 9103)
        out = self.run_command(tool, "up", "--keep-data")
        self.assertEqual(self.data_line(out), "kept from the previous run")
        self.assertIn(":9103", out)
        self.assertEqual(self.host.databases[f"pantry-preview-{slug}"], "older data")

    def test_keeping_data_starts_afresh_when_there_is_none(self):
        self.assertEqual(self.data_line(self.run_command(self.app(), "up", "--keep-data")), "made-up data")

    def test_kept_data_and_live_data_contradict_each_other(self):
        with self.assertRaises(SystemExit):
            self.try_command(self.app(), "up", "--keep-data", "--live-data")

    def test_made_up_data_that_fails_to_load_leaves_no_preview(self):
        def broken(port):
            raise subprocess.CalledProcessError(1, ["load"])

        self.fill = broken
        status, out, _ = self.try_command(self.app(), "up")
        self.assertEqual((status, out), (1, ""))
        self.assertEqual(self.host.preview_projects(), [])

    def test_the_limit_names_the_previews_that_run(self):
        self.host.add_preview("pantry", "one", 9101)
        self.host.add_preview("garage", "other", 9201)
        tool = self.app(limit=1)
        status, _, err = self.try_command(tool, "up")
        self.assertEqual(status, 1)
        self.assertIn("1 previews are already running (one)", err)


class Interrupted(PreviewTest):
    def setUp(self):
        super().setUp()
        self.host.add_live("pantry", "private")
        # The real default, which kills the process, would end the test run instead of failing.
        for number in (signal.SIGTERM, signal.SIGHUP):
            self.addCleanup(signal.signal, number, signal.signal(number, lambda *_: None))

    def test_a_live_copy_without_a_container_yet_is_deleted(self):
        for number, code in ((signal.SIGINT, 130), (signal.SIGTERM, 143), (signal.SIGHUP, 129)):
            with self.subTest(number):
                self.host.interrupts = lambda args: "migrate" in args and number
                status, out, err = self.try_command(self.app(), "up", "--live-data")
                self.assertEqual((status, out), (code, ""))
                self.assertIn("preview: interrupted", err)
                self.assertEqual(self.host.databases, {})
                self.assertEqual(self.filled, [], "it does not go on with made-up data")

    def test_a_second_signal_does_not_stop_the_deletion(self):
        self.host.interrupts = lambda args: ("migrate" in args or "down" in args) and "private" in \
            self.host.databases.values() and signal.SIGINT
        status, _, _ = self.try_command(self.app(), "up", "--live-data")
        self.assertEqual((status, self.host.databases), (130, {}))

    def test_an_interrupted_build_leaves_the_running_preview_alone(self):
        tool = self.app()
        self.run_command(tool, "up", "--live-data")
        before = dict(self.host.databases)
        self.host.interrupts = lambda args: "build" in args and signal.SIGTERM
        status, _, _ = self.try_command(tool, "up", "--live-data")
        self.assertEqual((status, self.host.databases), (143, before))
        self.assertEqual(len(self.host.preview_projects()), 1)

    def test_signals_work_as_before_once_a_command_is_done(self):
        before = [signal.getsignal(number) for number in (signal.SIGINT, signal.SIGTERM, signal.SIGHUP)]
        self.run_command(self.app(), "up", "--live-data")
        self.assertEqual(before, [signal.getsignal(n) for n in (signal.SIGINT, signal.SIGTERM, signal.SIGHUP)])


class OtherAppsPreviews(PreviewTest):
    """Two apps run previews on one machine. No command of one touches the other's."""

    def setUp(self):
        super().setUp()
        self.pantry = self.app()
        self.garage = self.app("garage", GARAGE_PORTS)
        self.run_command(self.pantry, "up")
        self.run_command(self.garage, "up")

    def test_both_run_at_once_on_their_own_ports(self):
        slug = previews.slugify(self.host.branch, self.folder)
        self.assertEqual(self.host.preview_projects(), [f"garage-preview-{slug}", f"pantry-preview-{slug}"])
        self.assertEqual(self.host.served, {9101, 9201})

    def test_down_all_leaves_the_other_apps_alone(self):
        self.run_command(self.pantry, "down", "--all")
        self.assertEqual([name.split("-")[0] for name in self.host.preview_projects()], ["garage"])
        self.assertEqual(self.host.served, {9201})

    def test_down_without_a_name_removes_this_worktrees_preview_of_this_app(self):
        self.run_command(self.garage, "down")
        self.assertEqual([name.split("-")[0] for name in self.host.preview_projects()], ["pantry"])
        self.assertEqual(self.host.served, {9101})

    def test_gc_judges_only_its_own_apps_previews_and_ports(self):
        self.host.closed_branches = {"someone/new-shelf"}
        self.host.served |= {443, 9104, 9204}
        self.run_command(self.pantry, "gc")
        self.assertEqual([name.split("-")[0] for name in self.host.preview_projects()], ["garage"])
        self.assertEqual(self.host.served, {443, 9201, 9204})

    def test_a_preview_cannot_be_removed_through_the_other_app(self):
        self.host.add_preview("garage", "only-garage", 9202)
        status, _, err = self.try_command(self.pantry, "down", "only-garage")
        self.assertEqual(status, 1)
        self.assertIn("no preview named only-garage", err)

    def test_list_shows_one_apps_previews(self):
        [preview] = json.loads(self.run_command(self.garage, "list", "--json"))
        self.assertEqual((preview["port"], preview["url"]), (9201, "https://host.example.ts.net:9201"))


class Cleanup(PreviewTest):
    def test_gc_removes_previews_whose_worktree_is_gone_or_whose_pull_request_is_closed(self):
        self.host.add_preview("pantry", "gone", 9101, worktree="/nowhere/at/all")
        self.host.add_preview("pantry", "merged", 9102, branch="done")
        self.host.add_preview("pantry", "open", 9103)
        self.host.closed_branches = {"done"}
        self.host.served.add(9104)
        self.run_command(self.app(), "gc")
        self.assertEqual(self.host.preview_projects(), ["pantry-preview-open"])
        self.assertEqual(self.host.served, {9103})


    def test_gc_and_down_all_delete_volumes_whose_preview_has_no_container(self):
        for command in (("gc",), ("down", "--all")):
            with self.subTest(command):
                self.host.databases = {"pantry-preview-lost-12ab": "private"}
                _, _, err = self.try_command(self.app(), *command)
                self.assertEqual(self.host.databases, {})
                self.assertIn("lost-12ab: its volume has no container", err)

    def test_gc_and_down_all_leave_every_other_volume(self):
        others = {name: "precious" for name in (
            "pantry", "garage", "garage-preview-lost-12ab", "pantry-preview-live-12ab", "pantry-test-7-preview-x-12ab",
            "pantry-preview-notes", "my-pantry-preview-x-12ab", "pantry-previews-x-12ab",
        )}
        self.host.databases = dict(others)
        self.host.volume_names = {"pantry-preview-y-12ab": "elsewhere"}  # a volume the tool would not create
        self.host.databases["pantry-preview-y-12ab"] = "precious"
        expected = dict(self.host.databases)
        with mock.patch.dict(previews.os.environ, {"PANTRY_PREVIEW_MAIN_PROJECT": "pantry-preview-live-12ab"}):
            tool = self.app()
        for command in (("gc",), ("down", "--all")):
            self.run_command(tool, *command)
            self.assertEqual(self.host.databases, expected)

    def test_gc_deletes_what_a_killed_migration_left_but_not_a_running_one(self):
        for status, left in (("running", ["private"]), ("exited", [])):
            with self.subTest(status):
                self.host.add_preview("pantry", "half-12ab", 9102)
                self.host.containers[-1]["State"]["Status"] = status
                self.host.containers[-1]["Config"]["Labels"]["com.docker.compose.oneoff"] = "True"
                self.host.databases = {"pantry-preview-half-12ab": "private"}
                self.run_command(self.app(), "gc")
                self.assertEqual(list(self.host.databases.values()), left)
                self.host.containers.clear()

    def test_a_preview_that_is_just_starting_keeps_its_volume(self):
        self.host.add_live("pantry", "private")
        seen = []

        def meanwhile(args):
            if "migrate" in args and not seen:
                seen.append(dict(self.host.databases))
                other = self.app()
                self.try_command(other, "gc")
                self.try_command(other, "down", "--all")
                seen.append(dict(self.host.databases))

        self.host.interrupts = meanwhile
        out = self.run_command(self.app(), "up", "--live-data")
        self.assertEqual(self.data_line(out), "snapshot of main, already at migration 2")
        self.assertEqual(list(seen[0].values()), ["private"])
        self.assertEqual(seen[0], seen[1])


class List(PreviewTest):
    def test_says_which_data_each_preview_has(self):
        self.host.add_live("pantry", "private")
        self.host.add_preview("pantry", "old", 9104)
        self.run_command(self.app(), "up", "--live-data")
        live, old = self.run_command(self.app(), "list").splitlines()
        self.assertTrue(live.endswith("\tsnapshot of main, already at migration 2"), live)
        self.assertTrue(old.startswith("old\trunning\thttps://host.example.ts.net:9104\tfeature\tabc-preview"), old)


@mock.patch.object(sys, "platform", "darwin")
class Schedule(PreviewTest):
    def test_each_app_gets_a_job_that_runs_its_own_script(self):
        for name, ports in (("pantry", PANTRY_PORTS), ("garage", GARAGE_PORTS)):
            self.run_command(self.app(name, ports), "schedule")
        agents = self.folder / "Library/LaunchAgents"
        self.assertEqual(sorted(path.name for path in agents.iterdir()),
                         ["com.garage.preview-gc.plist", "com.pantry.preview-gc.plist"])
        job = plistlib.loads((agents / "com.pantry.preview-gc.plist").read_bytes())
        self.assertEqual(job["ProgramArguments"],
                         [sys.executable, str(self.folder / "tools/preview/preview.py"), "gc"])
        self.assertEqual(job["StartCalendarInterval"], {"Hour": 4, "Minute": 0})
        self.assertIn(["bootstrap", mock.ANY, str(agents / "com.pantry.preview-gc.plist")], self.host.launchd_calls)

    def test_only_the_main_checkout_gets_a_job(self):
        tool = self.app()
        tool.worktree = self.folder / "another"
        status, _, err = self.try_command(tool, "schedule")
        self.assertEqual(status, 1)
        self.assertIn("run this from the main checkout", err)
        self.assertEqual(self.host.launchd_calls, [])


class RealApps(unittest.TestCase):
    """What every app in this repository passes to the tool."""

    def test_no_two_apps_share_a_port(self):
        taken = {}
        for script in sorted((PACKAGES.parent / "apps").glob("*/tools/preview/preview.py")):
            app = script.parents[2].name
            with self.subTest(app):
                spec = importlib.util.spec_from_file_location(f"{app}_preview", script)
                module = importlib.util.module_from_spec(spec)
                spec.loader.exec_module(module)
                self.assertEqual(module.PREVIEWS.app.name, app)
                self.assertEqual(module.PREVIEWS.script, script, "where the cleanup job looks for it")
                clashes = {port: taken[port] for port in module.PREVIEWS.ports if port in taken}
                self.assertEqual(clashes, {})
                taken.update(dict.fromkeys(module.PREVIEWS.ports, app))
        self.assertTrue(taken)


if __name__ == "__main__":
    unittest.main()
