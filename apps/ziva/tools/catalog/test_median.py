"""Tests for median.py."""
import sqlite3
import unittest

import build_db
import median
import search_index


class MedianTest(unittest.TestCase):
    def setUp(self):
        self.con = sqlite3.connect(":memory:")
        self.con.executescript(build_db.SCHEMA)
        rows = [
            ("1", "Sernik", "A", "en:poland", 250, 8, 30, 11),
            ("2", "SERNIK klasyczny", "B", "en:poland", 300, 7, 31, 16),
            ("3", "Sernik", "C", "en:poland", 551, 44, 17, 32),
            ("4", "Sernik", "A", "en:poland", 250, 8, 30, 11),  # the same product twice
            ("5", "Skyr sernik", "D", "en:poland", 60, 9, 5, 0),
            ("6", "Sernik", "E", "en:germany", 1, 1, 1, 1),
            ("7", "Sernik", "F", "en:poland", 250, None, 30, 11),
        ]
        self.con.executemany("""INSERT INTO products (source, source_id, name, brand, countries, kcal_100g,
                                protein_100g, carbs_100g, fat_100g) VALUES ('off', ?, ?, ?, ?, ?, ?, ?, ?)""", rows)
        search_index.build_local_index(self.con)

    def test_takes_each_macros_middle_value_over_matching_products_sold_in_poland(self):
        products = median.matching(self.con, "^sernik", None)
        self.assertEqual([p["source_id"] for p in products], ["1", "2", "3"])
        self.assertEqual(median.macros(products), {"kcal": 300, "protein": 8, "carbs": 30, "fat": 16})

    def test_keeps_the_most_scanned_products_and_names_them(self):
        self.con.execute("UPDATE products SET scans = source_id")
        products = median.matching(self.con, "^sernik", None, limit=2)
        self.assertEqual([p["source_id"] for p in products], ["4", "3"])
        self.assertEqual(median.source(products), "Median of 2 Open Food Facts products sold in Poland: 4, 3")

    def test_matches_without_diacritics_and_can_leave_some_out(self):
        self.con.execute("UPDATE products SET name = 'Żółty ser' WHERE source_id = '1'")
        self.assertEqual([p["source_id"] for p in median.matching(self.con, "zolty", None)], ["1"])
        self.assertEqual([p["source_id"] for p in median.matching(self.con, "sernik", "klasyczny|skyr")], ["3", "4"])


if __name__ == "__main__":
    unittest.main()
