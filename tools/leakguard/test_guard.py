import json
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

GUARD = Path(__file__).with_name("guard.py")

# Split, so that this file passes the guard it tests.
HOME = "/ho" "me/someone"
TAILNET_HOST = "box.tail1234.ts" ".net"
ADDRESS = "192.168" ".1.20"


def git(folder, *args):
    return subprocess.run(["git", "-C", str(folder), *args], check=True, capture_output=True, text=True).stdout


def commit(folder, name, text, message="add"):
    Path(folder, name).write_text(text)
    git(folder, "add", name)
    git(folder, "commit", "-q", "-m", message)


class Hook(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        """Make one repository with a pushed commit. Every test starts on a copy of it."""
        temporary = tempfile.TemporaryDirectory()
        cls.addClassCleanup(temporary.cleanup)
        cls.template = Path(temporary.name)
        repo = cls.template / "repo"
        subprocess.run(["git", "init", "-q", "--bare", str(cls.template / "remote.git")], check=True)
        subprocess.run(["git", "init", "-q", "-b", "main", str(repo)], check=True)
        git(repo, "config", "user.email", "test@example.com")
        git(repo, "config", "user.name", "test")
        git(repo, "remote", "add", "origin", "../remote.git")
        commit(repo, "readme", "hello\n")
        git(repo, "push", "-q", "origin", "main")

    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        shutil.copytree(self.template, temporary.name, dirs_exist_ok=True)
        self.folder = Path(temporary.name, "repo")
        self.terms = Path(temporary.name, "terms.txt")
        self.terms.write_text("# mine\nAcmeBank\n")

    def git(self, *args):
        return git(self.folder, *args)

    def commit(self, name, text, message="add"):
        commit(self.folder, name, text, message)

    def run_hook(self, command):
        event = {"tool_input": {"command": command}, "cwd": str(self.folder)}
        return subprocess.run([sys.executable, str(GUARD), "hook"], input=json.dumps(event), text=True,
                              capture_output=True, env={**os.environ, "LEAKGUARD_TERMS": str(self.terms)})

    def assert_blocked(self, command):
        result = self.run_hook(command)
        self.assertEqual(result.returncode, 2, f"{command}\n{result.stderr}")
        return result.stderr

    def assert_allowed(self, command):
        result = self.run_hook(command)
        self.assertEqual(result.returncode, 0, f"{command}\n{result.stderr}")

    def test_issue_text_with_private_data(self):
        for text in (f"see {HOME}/notes", f"open {TAILNET_HOST}", f"at {ADDRESS}", "paid from acmebank"):
            with self.subTest(text):
                self.assert_blocked(f'gh issue create --title t --body "{text}"')

    def test_private_word_is_not_quoted_back(self):
        self.assertNotIn("acmebank", self.assert_blocked('gh pr comment 1 --body "acmebank"').lower())

    def test_body_file(self):
        Path(self.folder, "body.md").write_text("AcmeBank\n")
        self.assert_blocked("gh issue create --title t --body-file body.md")

    def test_made_up_data_and_working_paths_pass(self):
        self.assert_allowed(f'cd {HOME}/repo && gh issue create --body "open <machine>.<tailnet>.ts.net"')
        self.assert_allowed(f"git -C {HOME}/repo log && gh pr view 1")

    def test_other_commands_are_not_checked(self):
        self.assert_allowed(f"cat {HOME}/notes")
        self.assert_allowed(f'grep "git commit" {HOME}/notes')

    def test_commit_of_private_change(self):
        Path(self.folder, "readme").write_text("AcmeBank\n")
        self.assert_blocked('git commit -am "update"')

    def test_commit_of_new_file_added_by_the_same_command(self):
        Path(self.folder, "new").write_text("AcmeBank\n")
        self.assert_blocked('git add new && git commit -m "new"')

    def test_removing_private_data_passes(self):
        self.commit("old", "AcmeBank\n")
        self.git("push", "-q", "origin", "main")
        Path(self.folder, "old").write_text("a bank\n")
        self.assert_allowed('git commit -am "remove a name"')

    def test_push_of_private_commit_message(self):
        self.commit("other", "fine\n", "fix for AcmeBank")
        self.assert_blocked("git push origin main")

    def test_push_of_a_commit_outside_every_branch(self):
        orphan = self.git("commit-tree", "HEAD^{tree}", "-m", "for AcmeBank").strip()
        self.assert_blocked(f"git push origin {orphan}:other")

    def test_push_of_clean_commits(self):
        self.commit("other", "fine\n")
        self.assert_allowed("git push origin main")

    def test_a_failing_guard_blocks(self):
        self.folder = self.folder.parent
        self.assert_blocked("git push")


class Scan(unittest.TestCase):
    def test_tracked_files_of_this_repository(self):
        root = GUARD.parents[2]
        result = subprocess.run([sys.executable, str(GUARD), "scan"], cwd=root, capture_output=True, text=True)
        self.assertEqual(result.returncode, 0, result.stdout)


if __name__ == "__main__":
    unittest.main()
