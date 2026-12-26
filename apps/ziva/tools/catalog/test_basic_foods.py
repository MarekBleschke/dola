"""Tests for basic_foods.py: the list's checks, the build that adds it, and the quick update."""
import json
import sqlite3
import tempfile
import unittest
from pathlib import Path

import basic_foods
import build_db
import search_index
from test_build_db import row, write_off
from test_build_db_usda import UsdaFixture

CARROT = {"id": "marchew", "name": "Marchew", "also": ["marchewka", "marchewki"],
          "macros_from": "usda_sr_legacy:170393", "portions": {"szt": 61, "duża szt": 72}}
CURD = {"id": "twarog-chudy", "name": "Twaróg chudy", "also": ["ser biały"],
        "macros": {"kcal": 91, "protein": 18, "carbs": 3.5, "fat": 0.5},
        "source": "median of 5 products"}
MILK = {"id": "mleko-2", "name": "Mleko 2%", "per": "ml",
        "macros": {"kcal": 50, "protein": 3.2, "carbs": 4.7, "fat": 2},
        "source": "label", "portions": {"szklanka": 250}}


class Case(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.dir = Path(tmp.name)
        self.db = self.dir / "catalog.sqlite"
        self.list = self.dir / "basic_foods.json"
        self.off = self.dir / "off.csv.gz"
        macros = {"energy-kcal_100g": "38", "proteins_100g": "0.3", "carbohydrates_100g": "8.4", "fat_100g": "0"}
        write_off(self.off, [
            row(code="5900259000002", product_name="Sok marchew", countries_tags="en:poland", **macros),
            row(code="4000000000001", product_name="Marchew Saft", countries_tags="en:germany", **macros)])
        sr = UsdaFixture(self.dir / "sr")
        sr.write([{"fdc_id": "170393", "data_type": "sr_legacy_food", "name": "Carrots, raw",
                   "nutrients": {"1008": "41", "1003": "0.93", "1005": "9.58", "1004": "0.24", "1079": "2.8"}},
                  {"fdc_id": "2", "data_type": "sr_legacy_food", "name": "No macros", "nutrients": {"1008": "41"}}])
        self.generic = {"usda_sr_legacy": sr.dir}

    def write(self, *entries):
        self.list.write_text(json.dumps(entries, ensure_ascii=False), encoding="utf-8")

    def build(self, *entries):
        self.write(*entries)
        return build_db.build(self.db, off_path=self.off, generic_dirs=self.generic, basic_foods_path=self.list)

    def rows(self, sql, *args):
        con = sqlite3.connect(self.db)
        con.row_factory = sqlite3.Row
        try:
            return [dict(r) for r in con.execute(sql, args)]
        finally:
            con.close()

    def basics(self):
        return self.rows("SELECT * FROM products WHERE source = 'basic' ORDER BY id")

    def local(self, query):
        return [r["name"] for r in self.rows(
            "SELECT p.name FROM products_local_fts f JOIN products p ON p.id = f.rowid "
            "WHERE products_local_fts MATCH ? ORDER BY p.id", query)]


class BuildTest(Case):
    def test_adds_foods_in_the_lists_order_with_usda_or_fixed_macros(self):
        meta = self.build(CURD, CARROT, MILK)
        curd, carrot, milk = self.basics()
        self.assertEqual(meta["basic_rows"], 3)
        self.assertEqual((carrot["source_id"], carrot["name"], carrot["also"]),
                         ("marchew", "Marchew", "marchewka\nmarchewki"))
        self.assertEqual([carrot[c] for c in ("kcal_100g", "protein_100g", "carbs_100g", "fat_100g", "fiber_100g")],
                         [41, 0.93, 9.58, 0.24, 2.8])
        self.assertEqual(json.loads(carrot["portions"]),
                         [{"name": "szt", "amount": 61}, {"name": "duża szt", "amount": 72}])
        self.assertEqual((carrot["basis"], milk["basis"]), ("g", "ml"))
        self.assertEqual([curd[c] for c in ("kcal_100g", "protein_100g", "carbs_100g", "fat_100g")], [91, 18, 3.5, 0.5])
        self.assertEqual(json.loads(curd["portions"]), [])

    def test_local_index_holds_basic_foods_by_every_word_and_products_sold_in_poland(self):
        self.build(CARROT, CURD)
        self.assertEqual(self.local('"marchew"*'), ["Sok marchew", "Marchew"])
        self.assertEqual(self.local('"marchewki"'), ["Marchew"])
        self.assertEqual(self.local('"bialy"'), ["Twaróg chudy"])

    def test_a_bad_list_fails_the_build_naming_the_entry(self):
        for change, message in (
            ({"macros_from": "usda_sr_legacy:999"}, "usda_sr_legacy:999"),
            ({"macros_from": "usda_sr_legacy:2"}, "macros"),
            ({"macros_from": "off:5900259000002"}, "macros_from"),
            ({"portions": {"cup": 128}}, "cup"),
            ({"portions": {"szt": 0}}, "szt"),
            ({"id": "Marchew!"}, "id"),
            ({"name": ""}, "name"),
            ({"aka": []}, "aka"),
            ({"macros": CURD["macros"], "source": "x"}, "either"),
            ({"per": "ml"}, "per"),
        ):
            with self.subTest(change), self.assertRaisesRegex(basic_foods.ListError, f"(?i)marchew.*{message}"):
                self.build({**CARROT, **change})
            self.assertFalse(self.db.exists())

    def test_fixed_macros_must_be_complete_sourced_and_fit_their_calories(self):
        macros = CURD["macros"]
        for change, message in (
            ({"macros": {k: v for k, v in macros.items() if k != "fat"}}, "fat"),
            ({"source": ""}, "source"),
            ({"macros": {**macros, "kcal": 298}}, "298 kcal"),
            ({"macros": {**macros, "protein": 101}}, "protein"),
        ):
            with self.subTest(change), self.assertRaisesRegex(basic_foods.ListError, f"twarog-chudy.*{message}"):
                self.build({**CURD, **change})

    def test_calories_allow_for_fibre_and_alcohol(self):
        bran = {"kcal": 216, "protein": 15.6, "carbs": 64.5, "fat": 4.3, "fiber": 42.8}
        wine = {"kcal": 83, "protein": 0.1, "carbs": 2.6, "fat": 0, "alcohol": 10.6}
        self.build({**CURD, "id": "otreby", "macros": bran}, {**CURD, "id": "wino", "macros": wine})
        self.assertEqual(len(self.basics()), 2)

    def test_an_id_appears_once(self):
        with self.assertRaisesRegex(basic_foods.ListError, "marchew.*twice"):
            self.build(CARROT, {**CARROT, "name": "Marchew młoda"})


class UpdateTest(Case):
    def update(self, *entries):
        self.write(*entries)
        return basic_foods.update(self.db, self.list)

    def test_replaces_the_basic_foods_and_applying_twice_changes_nothing(self):
        self.build(CARROT)
        sources = self.rows("SELECT * FROM products WHERE source != 'basic'")
        self.assertEqual(self.update(CURD, {**CARROT, "also": ["karotka"]}), 2)
        once = self.rows("SELECT * FROM products")
        self.update(CURD, {**CARROT, "also": ["karotka"]})
        self.assertEqual(self.rows("SELECT * FROM products"), once)
        self.assertEqual(self.rows("SELECT * FROM products WHERE source != 'basic'"), sources)
        self.assertEqual(self.local('"karotka"'), ["Marchew"])
        self.assertEqual(self.local('"marchewki"'), [])
        self.assertEqual(self.rows("SELECT value FROM meta WHERE key = 'basic_rows'"), [{"value": "2"}])

    def test_a_bad_list_leaves_the_catalog_untouched(self):
        self.build(CARROT)
        before = self.db.read_bytes()
        with self.assertRaises(basic_foods.ListError):
            self.update({**CARROT, "macros_from": "usda_sr_legacy:999"})
        self.assertEqual(self.db.read_bytes(), before)
        self.assertEqual(list(self.dir.glob("*.tmp")), [])

    def test_a_catalog_from_before_basic_foods_needs_a_build_first(self):
        con = sqlite3.connect(self.db)
        con.executescript("CREATE TABLE products (id INTEGER PRIMARY KEY, source TEXT);"
                          "CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT); INSERT INTO meta VALUES ('schema_version', '1');")
        con.close()
        with self.assertRaisesRegex(basic_foods.ListError, "catalog:build"):
            self.update(CARROT)

    def test_reindexing_keeps_basic_foods_findable(self):
        self.build(CARROT)
        search_index.reindex(self.db)
        self.assertEqual(self.local('"marchewki"'), ["Marchew"])


class RepoListTest(unittest.TestCase):
    def test_the_lists_own_checks_pass(self):
        self.assertGreater(len(basic_foods.load(basic_foods.LIST)), 0)


class CliTest(Case):
    def test_update_reports_a_bad_list_without_a_traceback(self):
        self.build(CARROT)
        self.write({**CARROT, "name": ""})
        with self.assertRaises(SystemExit) as stop:
            basic_foods.main(["--db", str(self.db), "--list", str(self.list)])
        self.assertIn("marchew", stop.exception.code)


if __name__ == "__main__":
    unittest.main()
