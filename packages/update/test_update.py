import os
import sqlite3
import sys
import tempfile
import unittest
from datetime import datetime, timezone
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).parent))
import update
from app import App


APP = App("pantry")


class Names(unittest.TestCase):
    def test_everything_follows_from_the_name(self):
        self.assertEqual(APP.folder.parts[-2:], ("apps", "pantry"))
        self.assertEqual((APP.binary, APP.db_variable, APP.version_variable, APP.keep_variable),
                         ("/usr/local/bin/pantry", "PANTRY_DB", "PANTRY_VERSION", "PANTRY_BACKUP_KEEP"))

    def test_backups_go_to_the_data_home_unless_it_is_relative(self):
        with mock.patch.dict(os.environ, {"XDG_DATA_HOME": "/data"}):
            self.assertEqual(APP.backups, Path("/data/pantry/backups"))
        with mock.patch.dict(os.environ, {"XDG_DATA_HOME": "data"}):
            self.assertEqual(APP.backups, Path.home() / ".local/share/pantry/backups")

    def test_another_kind_of_name_is_refused(self):
        for name in ("", "Pantry", "../pantry", "pan try"):
            with self.subTest(name), self.assertRaises(ValueError):
                App(name)


class BackupKeep(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.dotenv = Path(directory.name) / ".env"

    def keep(self, environ):
        return update.backup_keep(APP, environ, self.dotenv)

    def test_defaults_to_20(self):
        self.assertEqual(self.keep({}), 20)

    def test_reads_the_dotenv_file(self):
        self.dotenv.write_text('# local settings\nPANTRY_LOCALE=de_DE\nexport PANTRY_BACKUP_KEEP="5"\n')
        self.assertEqual(self.keep({}), 5)

    def test_the_shell_wins_over_the_dotenv_file(self):
        self.dotenv.write_text("PANTRY_BACKUP_KEEP=5\n")
        self.assertEqual(self.keep({"PANTRY_BACKUP_KEEP": "7"}), 7)

    def test_refuses_a_number_below_one(self):
        self.dotenv.write_text("PANTRY_BACKUP_KEEP=0\n")
        with self.assertRaises(update.Failure):
            self.keep({})


class BackupName(unittest.TestCase):
    when = datetime(2026, 12, 6, 17, 46, 59, tzinfo=timezone.utc)

    def database(self, *statements):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        path = Path(directory.name) / "pantry.db"
        with sqlite3.connect(path) as db:
            for statement in statements:
                db.execute(statement)
        return path

    def test_names_the_migration_version(self):
        path = self.database("CREATE TABLE platform_schema (id INTEGER PRIMARY KEY, version INTEGER NOT NULL)",
                             "INSERT INTO platform_schema VALUES (1, 3)")
        self.assertEqual(update.backup_name(APP, self.when, update.stored_version(path), "a47c208"),
                         "pantry-20261206T174659Z-v3-a47c208.db")

    def test_a_database_without_a_version_is_refused(self):
        for statements in (
            ["CREATE TABLE platform_schema (id INTEGER PRIMARY KEY, hash TEXT NOT NULL)",
             "INSERT INTO platform_schema VALUES (1, 'cc13')"],
            ["CREATE TABLE platform_schema (id INTEGER PRIMARY KEY, version INTEGER NOT NULL)"],
            ["CREATE TABLE contacts (name TEXT)"],
        ):
            with self.subTest(statements), self.assertRaises(update.NoVersion):
                update.stored_version(self.database(*statements))


class Prune(unittest.TestCase):
    def test_old_vhash_backups_count_and_other_files_stay(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        folder = Path(directory.name) / "pantry/backups"
        folder.mkdir(parents=True)
        names = ["pantry-20261101T000000Z-vhash-a47c208.db", "pantry-20261102T000000Z-vhash-a47c208.db",
                 "pantry-20261206T174659Z-v3-a47c208.db", "pantry-manual.db"]
        for name in names:
            (folder / name).write_bytes(b"")
        with mock.patch.dict(os.environ, {"XDG_DATA_HOME": directory.name}):
            update.prune(APP, 2)
        self.assertEqual(sorted(path.name for path in folder.iterdir()), names[1:])


if __name__ == "__main__":
    unittest.main()
