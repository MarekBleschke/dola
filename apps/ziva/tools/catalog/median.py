"""Median macros of matching products sold in Poland, for basic foods USDA lacks.

    python3 tools/catalog/median.py 'twarog chudy' [--not 'kanapk|serek'] [--db ...]

The patterns are regular expressions over the name in lower case without diacritics. It prints
the products it used, the 15 most scanned, for you to check and narrow. Then come the list's
macros and source fields, with each macro's median taken on its own.
See docs/basic-foods.md.
"""
import argparse
import json
import re
import sqlite3
import statistics
import unicodedata
from pathlib import Path

import xdg


def fold(text):
    text = text.lower().replace("ł", "l")
    return "".join(c for c in unicodedata.normalize("NFD", text) if not unicodedata.combining(c))


def matching(con, pattern, without, limit=15):
    """The most scanned complete products sold in Poland whose name matches, each name and brand once.

    Besides basic foods, products_local_fts holds exactly the complete ones sold in Poland.
    """
    con.row_factory = sqlite3.Row
    found, seen = [], set()
    for p in con.execute("""SELECT source_id, name, brand, serving_size, kcal_100g, protein_100g, carbs_100g, fat_100g
                             FROM products WHERE id IN (SELECT rowid FROM products_local_fts)
                             AND source = 'off' ORDER BY scans DESC, id"""):
        name = fold(p["name"])
        key = (name, fold(p["brand"] or ""))
        if key in seen or not re.search(pattern, name) or (without and re.search(without, name)):
            continue
        seen.add(key)
        found.append(p)
    return found[:limit]


def macros(products):
    def middle(column):
        return round(statistics.median(p[column] for p in products), 1)

    return {"kcal": round(middle("kcal_100g")), "protein": middle("protein_100g"),
            "carbs": middle("carbs_100g"), "fat": middle("fat_100g")}


def source(products):
    """What the list's source field says about macros taken from products."""
    return (f"Median of {len(products)} Open Food Facts products sold in Poland: "
            + ", ".join(p["source_id"] for p in products))


def main(argv=None):
    p = argparse.ArgumentParser(description="Median macros of matching products sold in Poland.")
    p.add_argument("pattern", help="regular expression the folded name must match")
    p.add_argument("--not", dest="without", help="regular expression the folded name must not match")
    p.add_argument("--db", type=Path, default=xdg.catalog_db(), help="the Catalog")
    args = p.parse_args(argv)
    con = sqlite3.connect(f"{args.db.resolve().as_uri()}?mode=ro&immutable=1", uri=True)
    products = matching(con, args.pattern, args.without)
    for x in products:
        print(f"{x['source_id']:>14}  {x['kcal_100g']:5.0f} P{x['protein_100g']:5.1f} C{x['carbs_100g']:5.1f} "
              f"F{x['fat_100g']:5.1f}  {x['name']} ({x['brand'] or '-'}) {x['serving_size'] or ''}")
    if products:
        print(f'"macros": {json.dumps(macros(products))},\n"source": "{source(products)}"')


if __name__ == "__main__":
    main()
