import sqlite3
import tempfile
import unittest
from pathlib import Path
from unittest import mock

import build_db
import search_index


class BuildSearchIndexTest(unittest.TestCase):
    def setUp(self):
        self.con = sqlite3.connect(":memory:")
        self.con.executescript(build_db.SCHEMA)
        rows = [
            ("off", "1", "Ser żółty", "Łaciate", 350, 25, 0, 27),
            ("off", "2", "Mleko bez makro", None, None, 3, 4, 3),  # incomplete: not indexed
            ("off", "3", None, "No name", 100, 1, 1, 1),  # unnamed: not indexed
            ("usda_foundation", "4", "Hummus, commercial", None, 229, 7.35, 14.9, 17.1),
        ]
        self.con.executemany(
            """INSERT INTO products (source, source_id, name, brand, kcal_100g, protein_100g,
               carbs_100g, fat_100g) VALUES (?, ?, ?, ?, ?, ?, ?, ?)""", rows)

    def ids(self, query):
        return [r[0] for r in self.con.execute(
            "SELECT p.source_id FROM products_fts f JOIN products p ON p.id = f.rowid "
            "WHERE products_fts MATCH ? ORDER BY p.source_id", (query,))]

    def test_indexes_named_complete_rows_and_records_the_count(self):
        self.assertEqual(search_index.build_search_index(self.con), 2)
        meta = dict(self.con.execute("SELECT key, value FROM meta"))
        self.assertEqual(meta["search_rows"], "2")
        self.assertEqual(self.ids('"mleko"*'), [])
        self.assertEqual(self.ids('"hummus"'), ["4"])

    def test_folds_diacritics_including_l_stroke(self):
        search_index.build_search_index(self.con)
        self.assertEqual(self.ids('"zolty"'), ["1"])
        self.assertEqual(self.ids('"laciate"'), ["1"])

    def test_rebuild_replaces_the_index(self):
        search_index.build_search_index(self.con)
        self.assertEqual(search_index.build_search_index(self.con), 2)


class ReindexTest(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.TemporaryDirectory()
        self.addCleanup(self.dir.cleanup)
        self.db = Path(self.dir.name) / "catalog.sqlite"
        con = sqlite3.connect(self.db)
        con.executescript(build_db.SCHEMA)
        con.execute("""INSERT INTO products (source, source_id, name, kcal_100g, protein_100g,
                       carbs_100g, fat_100g) VALUES ('off', '1', 'Ser żółty', 350, 25, 0, 27)""")
        con.commit()
        con.close()

    def test_adds_the_index_and_leaves_no_tmp_file(self):
        self.assertEqual(search_index.reindex(self.db), 1)
        con = sqlite3.connect(self.db)
        self.assertEqual(con.execute("SELECT count(*) FROM products_fts").fetchone()[0], 1)
        con.close()
        self.assertEqual([p.name for p in Path(self.dir.name).iterdir()], ["catalog.sqlite"])

    def test_failed_reindex_keeps_the_existing_catalog(self):
        before = self.db.read_bytes()
        with mock.patch.object(search_index, "build_search_index", side_effect=RuntimeError("boom")):
            with self.assertRaises(RuntimeError):
                search_index.reindex(self.db)
        self.assertEqual(self.db.read_bytes(), before)
        self.assertEqual([p.name for p in Path(self.dir.name).iterdir()], ["catalog.sqlite"])


if __name__ == "__main__":
    unittest.main()
