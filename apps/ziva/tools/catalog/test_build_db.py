"""Tests for build_db.py OFF import. Builds a small TSV.gz fixture, never the real dump."""
import gzip
import sqlite3
import tempfile
import unittest
from pathlib import Path

import build_db

# Columns deliberately out of the real dump's order: the importer must resolve by name.
HEADER = [
    "product_name", "code", "brands", "countries_tags", "energy_100g", "energy-kcal_100g",
    "proteins_100g", "carbohydrates_100g", "fat_100g", "fiber_100g", "sugars_100g",
    "salt_100g", "serving_size", "image_small_url", "last_modified_datetime",
    "product_name_pl", "generic_name", "unique_scans_n", "unused_col",
]


def row(**kw):
    return [kw.get(c, "") for c in HEADER]


def write_off(path, rows, header=HEADER):
    with gzip.open(path, "wt", encoding="utf-8", newline="") as f:
        f.write("\t".join(header) + "\n")
        for r in rows:
            f.write("\t".join(r) + "\n")


class OffImportTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.dir = Path(self.tmp.name)
        self.off = self.dir / "off.csv.gz"
        self.db = self.dir / "products.sqlite"

    def build(self, rows, limit=None, header=HEADER):
        write_off(self.off, rows, header)
        build_db.build(self.db, off_path=self.off, limit=limit)
        con = sqlite3.connect(self.db)
        con.row_factory = sqlite3.Row
        self.addCleanup(con.close)
        return con

    def meta(self, con):
        return {k: v for k, v in con.execute("SELECT key, value FROM meta")}

    def test_imports_a_complete_row(self):
        con = self.build([row(
            code="5900259000002", product_name="Sok jabłkowy", brands="Tymbark",
            countries_tags="en:poland", **{"energy-kcal_100g": "52"}, proteins_100g="0.5",
            carbohydrates_100g="12.1", fat_100g="0.1", sugars_100g="11", salt_100g="0.01",
            serving_size="250 ml", image_small_url="https://img/x.jpg",
            last_modified_datetime="2025-03-01T10:00:00Z",
        )])
        p = con.execute("SELECT * FROM products").fetchone()
        self.assertEqual(p["source"], "off")
        self.assertEqual(p["source_id"], "5900259000002")
        self.assertEqual(p["raw_code"], "5900259000002")
        self.assertEqual(p["gtin14"], "05900259000002")
        self.assertEqual(p["valid_checksum"], 1)
        self.assertEqual(p["name"], "Sok jabłkowy")
        self.assertEqual(p["brand"], "Tymbark")
        self.assertEqual(p["countries"], "en:poland")
        self.assertEqual(
            [p["kcal_100g"], p["protein_100g"], p["carbs_100g"], p["fat_100g"], p["sugars_100g"], p["salt_100g"]],
            [52.0, 0.5, 12.1, 0.1, 11.0, 0.01])
        self.assertIsNone(p["fiber_100g"])
        self.assertEqual(p["serving_size"], "250 ml")
        self.assertEqual(p["image_url"], "https://img/x.jpg")
        self.assertEqual(p["updated_at"], "2025-03-01T10:00:00Z")

    def test_imports_the_scan_count_as_zero_when_unknown(self):
        con = self.build([row(code="00000001", unique_scans_n="12"), row(code="00000002"),
                          row(code="00000003", unique_scans_n="x")])
        self.assertEqual([r[0] for r in con.execute("SELECT scans FROM products ORDER BY id")], [12, 0, 0])

    def test_kcal_falls_back_to_kj(self):
        con = self.build([row(code="12345670", energy_100g="418.4")])
        self.assertAlmostEqual(con.execute("SELECT kcal_100g FROM products").fetchone()[0], 100.0)

    def test_name_falls_back_to_polish_then_generic(self):
        con = self.build([
            row(code="00000001", product_name_pl="Masło", generic_name="Butter"),
            row(code="00000002", generic_name="Butter"),
        ])
        names = [r[0] for r in con.execute("SELECT name FROM products ORDER BY source_id")]
        self.assertEqual(names, ["Masło", "Butter"])

    def test_missing_and_invalid_macros_stay_null_not_zero(self):
        con = self.build([row(code="12345670", proteins_100g="", fat_100g="abc", carbohydrates_100g="0")])
        p = con.execute("SELECT * FROM products").fetchone()
        self.assertIsNone(p["kcal_100g"])
        self.assertIsNone(p["protein_100g"])
        self.assertIsNone(p["fat_100g"])
        self.assertEqual(p["carbs_100g"], 0.0)

    def test_out_of_range_values_are_nulled_and_counted(self):
        con = self.build([row(code="12345670", **{"energy-kcal_100g": "950"}, proteins_100g="-1",
                              fat_100g="101", sugars_100g="100")])
        p = con.execute("SELECT * FROM products").fetchone()
        self.assertIsNone(p["kcal_100g"])
        self.assertIsNone(p["protein_100g"])
        self.assertIsNone(p["fat_100g"])
        self.assertEqual(p["sugars_100g"], 100.0)
        self.assertEqual(self.meta(con)["off_out_of_range"], "3")

    def test_rows_without_code_are_skipped_and_counted(self):
        con = self.build([row(code="", product_name="x"), row(code="12345670")])
        self.assertEqual(con.execute("SELECT count(*) FROM products").fetchone()[0], 1)
        self.assertEqual(self.meta(con)["off_skipped_no_code"], "1")

    def test_unnormalizable_code_is_kept_without_gtin(self):
        con = self.build([row(code="123")])
        p = con.execute("SELECT * FROM products").fetchone()
        self.assertEqual(p["raw_code"], "123")
        self.assertIsNone(p["gtin14"])
        self.assertEqual(p["valid_checksum"], 0)

    def test_unnormalizable_codes_are_counted(self):
        con = self.build([row(code="123"), row(code="123456789012345"), row(code="12345670")])
        self.assertEqual(self.meta(con)["off_rejected_codes"], "2")

    def test_bad_checksum_is_imported_flagged(self):
        con = self.build([row(code="5900259000003")])
        self.assertEqual(con.execute("SELECT valid_checksum FROM products").fetchone()[0], 0)

    def test_limit_caps_rows_read(self):
        con = self.build([row(code=f"0000000{i}") for i in range(5)], limit=3)
        self.assertEqual(con.execute("SELECT count(*) FROM products").fetchone()[0], 3)

    def test_meta_counts(self):
        con = self.build([
            row(code="5900259000002", **{"energy-kcal_100g": "52"}, proteins_100g="1",
                carbohydrates_100g="2", fat_100g="3"),
            row(code="5900259000003"),
            row(code="abc"),
        ])
        m = self.meta(con)
        self.assertEqual(m["off_rows"], "3")
        self.assertEqual(m["off_with_barcode"], "2")
        self.assertEqual(m["off_valid_checksum"], "1")
        self.assertEqual(m["off_complete"], "1")
        self.assertEqual(m["schema_version"], "2")
        self.assertIn("build_time", m)

    def test_duplicate_codes_keep_one_row(self):
        con = self.build([row(code="12345670", product_name="a"), row(code="12345670", product_name="b"),
                          row(code="12345670", product_name="c"), row(code="00000001")])
        self.assertEqual(con.execute("SELECT count(*) FROM products").fetchone()[0], 2)
        self.assertEqual(self.meta(con)["off_duplicate_codes"], "2")

    def test_missing_required_column_fails_loudly(self):
        header = [c for c in HEADER if c != "proteins_100g"]
        with self.assertRaisesRegex(ValueError, "proteins_100g"):
            self.build([[""] * len(header)], header=header)



class AtomicBuildTests(unittest.TestCase):
    """build() writes <db>.tmp and only replaces the existing DB once the build succeeded."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        d = Path(self.tmp.name)
        self.off = d / "off.csv.gz"
        self.db = d / "products.sqlite"
        write_off(self.off, [row(code="12345670")])
        build_db.build(self.db, off_path=self.off)

    def count(self):
        con = sqlite3.connect(self.db)
        try:
            return con.execute("SELECT count(*) FROM products").fetchone()[0]
        finally:
            con.close()

    def test_failed_build_leaves_previous_db_and_no_tmp(self):
        write_off(self.off, [[""]], header=["code"])  # missing required columns
        with self.assertRaises(ValueError):
            build_db.build(self.db, off_path=self.off)
        self.assertEqual(self.count(), 1)
        self.assertEqual(sorted(p.name for p in self.db.parent.glob("products.sqlite*")),
                         ["products.sqlite"])

    def test_successful_build_replaces_db_and_is_analyzed(self):
        write_off(self.off, [row(code="12345670"), row(code="00000017")])
        build_db.build(self.db, off_path=self.off)
        self.assertEqual(self.count(), 2)
        self.assertFalse(self.db.with_name("products.sqlite.tmp").exists())
        con = sqlite3.connect(self.db)
        self.addCleanup(con.close)
        self.assertTrue(con.execute("SELECT count(*) FROM sqlite_stat1").fetchone()[0])


if __name__ == "__main__":
    unittest.main()
