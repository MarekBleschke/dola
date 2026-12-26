"""Tests for build_db.py USDA Branded import. Writes small CSV fixtures, never the real dump."""
import csv
import sqlite3
import tempfile
import unittest
from pathlib import Path

import build_db

FOOD = ["fdc_id", "data_type", "description", "food_category_id", "publication_date"]
BRANDED = ["fdc_id", "brand_owner", "brand_name", "subbrand_name", "gtin_upc", "ingredients",
           "serving_size", "serving_size_unit", "branded_food_category", "modified_date"]
NUTRIENT = ["id", "fdc_id", "nutrient_id", "amount", "data_points"]


def write_csv(path, header, rows):
    with open(path, "w", encoding="utf-8", newline="") as f:
        w = csv.writer(f, quoting=csv.QUOTE_ALL)
        w.writerow(header)
        for r in rows:
            w.writerow([r.get(c, "") for c in header])


class UsdaFixture:
    """Builds the three USDA CSVs from per-food dicts: {fdc_id, gtin, name, nutrients: {id: amount}, ...}."""

    def __init__(self, directory):
        self.dir = Path(directory)
        self.dir.mkdir(parents=True, exist_ok=True)

    def write(self, foods, extra_nutrients=()):
        write_csv(self.dir / "food.csv", FOOD, [
            {"fdc_id": f["fdc_id"], "data_type": f.get("data_type", "branded_food"),
             "description": f.get("name", "")} for f in foods])
        write_csv(self.dir / "branded_food.csv", BRANDED, [
            {"fdc_id": f["fdc_id"], "gtin_upc": f.get("gtin", ""), "brand_owner": f.get("owner", ""),
             "brand_name": f.get("brand", ""), "serving_size": f.get("serving", ""),
             "serving_size_unit": f.get("unit", ""), "modified_date": f.get("modified", "")}
            for f in foods if f.get("data_type", "branded_food") == "branded_food"])
        nutrients = [{"fdc_id": f["fdc_id"], "nutrient_id": nid, "amount": amt}
                     for f in foods for nid, amt in f.get("nutrients", {}).items()]
        nutrients += list(extra_nutrients)
        write_csv(self.dir / "food_nutrient.csv", NUTRIENT,
                  [dict(n, id=str(i)) for i, n in enumerate(nutrients)])


class UsdaImportTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.dir = Path(self.tmp.name)
        self.usda = UsdaFixture(self.dir / "usda")
        self.db = self.dir / "products.sqlite"

    def build(self, foods, limit=None, extra_nutrients=()):
        self.usda.write(foods, extra_nutrients)
        build_db.build(self.db, usda_dir=self.usda.dir, limit=limit)
        con = sqlite3.connect(self.db)
        con.row_factory = sqlite3.Row
        self.addCleanup(con.close)
        return con

    def meta(self, con):
        return {k: v for k, v in con.execute("SELECT key, value FROM meta")}

    def test_imports_a_complete_branded_food(self):
        con = self.build([{
            "fdc_id": "1105904", "gtin": "012345678905", "name": "PEANUT BUTTER",
            "brand": "Jif", "owner": "The J.M. Smucker Company", "serving": "32.0", "unit": "g",
            "modified": "2024-05-02",
            "nutrients": {"1008": "588", "1003": "21.9", "1005": "21.9", "1004": "50",
                          "1079": "6.2", "2000": "9.4", "1093": "438"},
        }])
        p = con.execute("SELECT * FROM products").fetchone()
        self.assertEqual(p["source"], "usda")
        self.assertEqual(p["source_id"], "1105904")
        self.assertEqual(p["raw_code"], "012345678905")
        self.assertEqual(p["gtin14"], "00012345678905")
        self.assertEqual(p["valid_checksum"], 1)
        self.assertEqual(p["name"], "PEANUT BUTTER")
        self.assertEqual(p["brand"], "Jif")
        self.assertIsNone(p["countries"])
        self.assertEqual(
            [p["kcal_100g"], p["protein_100g"], p["carbs_100g"], p["fat_100g"],
             p["fiber_100g"], p["sugars_100g"]],
            [588.0, 21.9, 21.9, 50.0, 6.2, 9.4])
        self.assertAlmostEqual(p["salt_100g"], 1.095)  # 438 mg sodium * 2.5 / 1000
        self.assertEqual(p["serving_size"], "32 g")
        self.assertIsNone(p["image_url"])
        self.assertEqual(p["updated_at"], "2024-05-02")

    def test_kcal_falls_back_from_1008_to_2047_to_2048(self):
        con = self.build([
            {"fdc_id": "1", "nutrients": {"1008": "100", "2047": "200", "2048": "300"}},
            {"fdc_id": "2", "nutrients": {"2047": "200", "2048": "300"}},
            {"fdc_id": "3", "nutrients": {"2048": "300"}},
            {"fdc_id": "4", "nutrients": {"1008": "", "2048": "300"}},
        ])
        kcal = [r[0] for r in con.execute("SELECT kcal_100g FROM products ORDER BY source_id")]
        self.assertEqual(kcal, [100.0, 200.0, 300.0, 300.0])

    def test_missing_nutrients_stay_null_not_zero(self):
        con = self.build([{"fdc_id": "1", "nutrients": {"1003": "0", "1004": "abc"}}])
        p = con.execute("SELECT * FROM products").fetchone()
        self.assertEqual(p["protein_100g"], 0.0)
        for col in ("kcal_100g", "carbs_100g", "fat_100g", "fiber_100g", "sugars_100g", "salt_100g"):
            self.assertIsNone(p[col], col)

    def test_brand_falls_back_to_owner_and_empty_gtin_is_null(self):
        con = self.build([{"fdc_id": "1", "owner": "ACME Inc."}])
        p = con.execute("SELECT * FROM products").fetchone()
        self.assertEqual(p["brand"], "ACME Inc.")
        self.assertIsNone(p["gtin14"])
        self.assertIsNone(p["raw_code"])

    def test_ignores_nutrients_of_other_foods_and_other_nutrients(self):
        con = self.build(
            [{"fdc_id": "1", "nutrients": {"1003": "5"}},
             {"fdc_id": "9", "data_type": "sub_sample_food", "nutrients": {"1003": "7"}}],
            extra_nutrients=[{"fdc_id": "1", "nutrient_id": "1257", "amount": "3"},
                             {"fdc_id": "404", "nutrient_id": "1003", "amount": "8"}])
        rows = con.execute("SELECT source_id, protein_100g FROM products").fetchall()
        self.assertEqual([tuple(r) for r in rows], [("1", 5.0)])

    def test_out_of_range_values_are_nulled_and_counted(self):
        con = self.build([{"fdc_id": "1", "nutrients": {
            "1008": "950", "1003": "-1", "1004": "100", "1093": "50000"}}])
        p = con.execute("SELECT * FROM products").fetchone()
        self.assertIsNone(p["kcal_100g"])
        self.assertIsNone(p["protein_100g"])
        self.assertEqual(p["fat_100g"], 100.0)
        self.assertIsNone(p["salt_100g"])  # 50 g sodium -> 125 g salt per 100 g
        self.assertEqual(self.meta(con)["usda_out_of_range"], "3")

    def test_meta_counts(self):
        full = {"1008": "1", "1003": "1", "1005": "1", "1004": "1"}
        con = self.build([
            {"fdc_id": "1", "gtin": "012345678905", "nutrients": full},
            {"fdc_id": "2", "gtin": "012345678906", "nutrients": {"1008": "1"}},
            {"fdc_id": "3"},
        ])
        m = self.meta(con)
        self.assertEqual(m["usda_rows"], "3")
        self.assertEqual(m["usda_with_barcode"], "2")
        self.assertEqual(m["usda_valid_checksum"], "1")
        self.assertEqual(m["usda_complete"], "1")
        self.assertNotIn("off_rows", m)

    def test_limit_caps_branded_foods(self):
        con = self.build([{"fdc_id": str(i), "nutrients": {"1003": "1"}} for i in range(5)], limit=2)
        self.assertEqual(con.execute("SELECT count(*) FROM products").fetchone()[0], 2)

    def test_keeps_one_row_per_gtin_complete_then_newest_then_highest_fdc_id(self):
        full = {"1008": "1", "1003": "1", "1005": "1", "1004": "1"}
        con = self.build([
            # gtin A: the complete row wins over a newer incomplete one
            {"fdc_id": "10", "gtin": "012345678905", "modified": "2020-01-01", "nutrients": full},
            {"fdc_id": "11", "gtin": "012345678905", "modified": "2025-01-01", "nutrients": {"1008": "1"}},
            # gtin B (same GTIN written as EAN-13): newest complete row wins
            {"fdc_id": "20", "gtin": "4006381333931", "modified": "2024-06-01", "nutrients": full},
            {"fdc_id": "21", "gtin": "04006381333931", "modified": "2023-01-01", "nutrients": full},
            # gtin C: same completeness and date -> highest fdc_id (numerically) wins
            {"fdc_id": "9", "gtin": "5900012000232", "modified": "2024-01-01", "nutrients": full},
            {"fdc_id": "100", "gtin": "5900012000232", "modified": "2024-01-01", "nutrients": full},
            # no barcode: never deduplicated
            {"fdc_id": "30"}, {"fdc_id": "31"},
        ])
        kept = sorted(int(r[0]) for r in con.execute("SELECT source_id FROM products"))
        self.assertEqual(kept, [10, 20, 30, 31, 100])
        m = self.meta(con)
        self.assertEqual(m["usda_duplicates_dropped"], "3")
        self.assertEqual(m["usda_rows"], "5")

    def test_missing_required_column_fails_loudly(self):
        self.usda.write([{"fdc_id": "1"}])
        path = self.usda.dir / "food_nutrient.csv"
        path.write_text('"id","fdc_id","amount"\n"1","1","2"\n', encoding="utf-8")
        with self.assertRaisesRegex(ValueError, "nutrient_id"):
            build_db.build(self.db, usda_dir=self.usda.dir)



class UsdaGenericImportTests(unittest.TestCase):
    """Foundation / SR Legacy: same CSV layout minus branded_food.csv, no barcodes."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.dir = Path(self.tmp.name)
        self.db = self.dir / "products.sqlite"

    def fixture(self, key, foods):
        f = UsdaFixture(self.dir / key)
        f.write(foods)
        (f.dir / "branded_food.csv").unlink()
        return f.dir

    def test_imports_generic_foods_with_null_gtin_next_to_branded(self):
        full = {"1008": "1", "1003": "1", "1005": "1", "1004": "1"}
        foundation = self.fixture("usda_foundation", [
            {"fdc_id": "2346384", "data_type": "foundation_food", "name": "Hummus, commercial",
             "nutrients": {"2047": "229", "1003": "7.35", "1050": "14.9", "1085": "17.1",
                           "1063": "0.34"}},
            {"fdc_id": "319874", "data_type": "sample_food", "name": "HUMMUS, SABRA CLASSIC",
             "nutrients": full},
        ])
        sr = self.fixture("usda_sr_legacy", [
            {"fdc_id": "167512", "data_type": "sr_legacy_food", "name": "Biscuits", "nutrients": full},
        ])
        branded = UsdaFixture(self.dir / "usda_branded")
        branded.write([{"fdc_id": "1", "gtin": "012345678905", "nutrients": full},
                       {"fdc_id": "2", "gtin": "012345678905", "nutrients": full}])
        build_db.build(self.db, usda_dir=branded.dir,
                       generic_dirs={"usda_foundation": foundation, "usda_sr_legacy": sr})
        con = sqlite3.connect(self.db)
        con.row_factory = sqlite3.Row
        self.addCleanup(con.close)
        rows = {r["source_id"]: r for r in con.execute("SELECT * FROM products")}
        self.assertEqual(sorted(rows), ["167512", "2", "2346384"])
        h = rows["2346384"]
        self.assertEqual(h["source"], "usda_foundation")
        self.assertIsNone(h["gtin14"])
        self.assertIsNone(h["raw_code"])
        self.assertEqual(h["name"], "Hummus, commercial")
        # Foundation fallbacks: kcal 2047, carbs 1050, fat 1085, sugars 1063
        self.assertEqual([h["kcal_100g"], h["protein_100g"], h["carbs_100g"], h["fat_100g"],
                          h["sugars_100g"]], [229.0, 7.35, 14.9, 17.1, 0.34])
        self.assertEqual(rows["167512"]["source"], "usda_sr_legacy")
        m = {k: v for k, v in con.execute("SELECT key, value FROM meta")}
        self.assertEqual(m["usda_foundation_rows"], "1")
        self.assertEqual(m["usda_foundation_with_barcode"], "0")
        self.assertEqual(m["usda_sr_legacy_rows"], "1")
        self.assertEqual(m["usda_sr_legacy_complete"], "1")
        self.assertEqual(m["usda_rows"], "1")
        self.assertEqual(m["usda_duplicates_dropped"], "1")

    def test_missing_required_column_fails_loudly(self):
        d = self.fixture("usda_foundation", [{"fdc_id": "1", "data_type": "foundation_food"}])
        (d / "food.csv").write_text('"fdc_id","description"\n"1","x"\n', encoding="utf-8")
        with self.assertRaisesRegex(ValueError, "data_type"):
            build_db.build(self.db, generic_dirs={"usda_foundation": d})


class BuildCliTests(unittest.TestCase):
    """`build_db.py --only off|usda` against fixture dumps."""

    def setUp(self):
        import contextlib, io
        import test_build_db
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        d = Path(self.tmp.name)
        self.db = d / "products.sqlite"
        self.off = d / "off.csv.gz"
        test_build_db.write_off(self.off, [test_build_db.row(code="5900259000002")])
        self.usda = d / "usda"
        UsdaFixture(self.usda).write([{"fdc_id": "1", "gtin": "012345678905"}])
        self.quiet = contextlib.redirect_stdout(io.StringIO())

    def sources(self, *args):
        basics = Path(self.tmp.name) / "basic_foods.json"
        basics.write_text("[]")
        with self.quiet:
            rc = build_db.main(["--db", str(self.db), "--basic-foods", str(basics), "--off", str(self.off),
                                "--usda", str(self.usda), *args])
        self.assertEqual(rc, 0)
        con = sqlite3.connect(self.db)
        self.addCleanup(con.close)
        return sorted(r[0] for r in con.execute("SELECT DISTINCT source FROM products"))

    def test_builds_both_sources_by_default(self):
        self.assertEqual(self.sources(), ["off", "usda"])

    def test_only_usda(self):
        self.assertEqual(self.sources("--only", "usda"), ["usda"])

    def test_with_generic_imports_foundation_and_sr_legacy_from_raw_dir(self):
        raw = Path(self.tmp.name) / "raw"
        for key, kind in (("usda_foundation", "foundation_food"), ("usda_sr_legacy", "sr_legacy_food")):
            f = UsdaFixture(raw / key)
            f.write([{"fdc_id": key, "data_type": kind}])
        self.assertEqual(self.sources("--with-generic", "--generic-root", str(raw)),
                         ["off", "usda", "usda_foundation", "usda_sr_legacy"])

    def test_with_generic_and_only_usda(self):
        raw = Path(self.tmp.name) / "raw"
        for key, kind in (("usda_foundation", "foundation_food"), ("usda_sr_legacy", "sr_legacy_food")):
            UsdaFixture(raw / key).write([{"fdc_id": key, "data_type": kind}])
        self.assertEqual(self.sources("--only", "usda", "--with-generic", "--generic-root", str(raw)),
                         ["usda", "usda_foundation", "usda_sr_legacy"])

    def test_only_off_does_not_need_usda_files(self):
        self.usda = self.usda / "missing"
        self.assertEqual(self.sources("--only", "off"), ["off"])


if __name__ == "__main__":
    unittest.main()
