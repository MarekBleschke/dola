import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
import snapshot
from app import App


APP = App("pantry")


class ParseMigrated(unittest.TestCase):
    def test_reads_the_json_line(self):
        out = '{"db":"/data/pantry.db","from":2,"to":5}\n'
        self.assertEqual(snapshot.parse_migrated(APP, out),
                         {"db": "/data/pantry.db", "from": 2, "to": 5})

    def test_something_else_is_a_failure(self):
        with self.assertRaises(snapshot.MigrateFailed):
            snapshot.parse_migrated(APP, "migrated /data/pantry.db from version 2 to version 5\n")


class Describe(unittest.TestCase):
    def test_moved(self):
        migrated = {"from": 2, "to": 5}
        self.assertEqual(snapshot.describe(migrated), "moved from version 2 to version 5")

    def test_already_current(self):
        migrated = {"from": 4, "to": 4}
        self.assertEqual(snapshot.describe(migrated), "already at version 4, so there's nothing to migrate")


class FailureMessage(unittest.TestCase):
    def test_leaves_out_compose_progress(self):
        stderr = " Container p-pantry-run-1 Creating\n Network p_default Created\npantry: migrating: boom\n"
        self.assertEqual(snapshot.failure_message(APP, stderr, 1), "pantry: migrating: boom")

    def test_names_the_exit_status_when_nothing_was_said(self):
        self.assertEqual(snapshot.failure_message(APP, " Volume p_data Created\n", 3),
                         "pantry migrate exited with status 3")


if __name__ == "__main__":
    unittest.main()
