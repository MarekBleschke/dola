"""Tests for gtin.py. Run: python3 -m unittest discover -s scripts

Loads gtin_fixtures.json, shared with the Go and TypeScript tests.
"""
import json
import unittest
from pathlib import Path

import gtin

FIXTURES = json.loads((Path(__file__).parent / "gtin_fixtures.json").read_text(encoding="utf-8"))["cases"]


class FixtureTests(unittest.TestCase):
    def test_fixtures(self):
        for case in FIXTURES:
            with self.subTest(case["name"], input=case["input"]):
                if case.get("error"):
                    with self.assertRaises(ValueError):
                        gtin.normalize(case["input"])
                else:
                    result = gtin.normalize(case["input"])
                    self.assertEqual(result.gtin14, case["gtin14"])
                    self.assertEqual(result.valid_checksum, case["valid_checksum"])


class CheckDigitTests(unittest.TestCase):
    def test_is_valid_check_digit(self):
        self.assertTrue(gtin.is_valid_check_digit("00012345678905"))
        self.assertFalse(gtin.is_valid_check_digit("00012345678906"))


if __name__ == "__main__":
    unittest.main()
