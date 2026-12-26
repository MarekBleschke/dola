"""The test Catalog that ziva's adapter and browser tests load must match what a build makes."""
import sqlite3
import unittest
from pathlib import Path

import build_db
import search_index

FIXTURE = Path(__file__).resolve().parents[2] / "internal" / "mealprep" / "catalog" / "testdata" / "catalog.sql"


def shape(con):
    tables = [r[0] for r in con.execute(
        "SELECT name FROM sqlite_schema WHERE type = 'table' AND name IN ('products', 'meta', 'products_fts', 'products_local_fts') ORDER BY name")]
    columns = {t: [r[1:4] for r in con.execute(f"PRAGMA table_info({t})")] for t in tables}
    fts = con.execute("SELECT sql FROM sqlite_schema WHERE name IN ('products_fts', 'products_local_fts') ORDER BY name").fetchall()
    return tables, columns, fts


class FixtureTest(unittest.TestCase):
    def test_fixture_has_the_tables_and_index_a_build_makes(self):
        built = sqlite3.connect(":memory:")
        built.executescript(build_db.SCHEMA)
        search_index.build_search_index(built)
        fixture = sqlite3.connect(":memory:")
        fixture.executescript(FIXTURE.read_text(encoding="utf-8"))
        self.assertEqual(shape(fixture), shape(built))


if __name__ == "__main__":
    unittest.main()
