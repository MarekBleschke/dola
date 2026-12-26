"""Basic foods: the hand-kept list of everyday foods with Polish names (ADR 0012).

    python3 tools/catalog/basic_foods.py [--db $XDG_DATA_HOME/ziva/catalog/catalog.sqlite]

build_db.py adds the list to every build that has the USDA generic foods. Run this script to
apply a changed list to an existing Catalog without importing the sources again.
docs/basic-foods.md explains the list's fields and how to change it.
"""
import argparse
import json
import re
import sqlite3
import sys
import time
from pathlib import Path

import search_index
import xdg

LIST = Path(__file__).with_name("basic_foods.json")
DEFAULT_DB = xdg.catalog_db()
SOURCE = "basic"
# The products columns basic foods and their ranking need; older Catalogs lack them.
SCHEMA_VERSION = 2

PORTIONS = ("szt", "mała szt", "duża szt", "kromka", "plaster", "łyżeczka", "łyżka", "szklanka", "kostka")
FIELDS = {"id", "name", "also", "per", "macros_from", "macros", "source", "portions"}
CORE = ("kcal", "protein", "carbs", "fat")
OPTIONAL = ("fiber", "alcohol")
USDA_SOURCES = ("usda_sr_legacy", "usda_foundation")


class ListError(ValueError):
    """The list, or the Catalog it is applied to, can't be used; the message says why."""


def is_amount(value):
    return isinstance(value, (int, float)) and not isinstance(value, bool)


def check_calories(macros):
    """Raise ListError when kcal don't roughly follow from the other macros.

    Sources count fibre in the carbs or leave it out, so it may add 0 to 4 kcal per gram, or 2
    on top when left out. Alcohol is 7 kcal per gram.
    """
    fiber = macros.get("fiber") or 0
    expected = (4 * macros["protein"] + 4 * macros["carbs"] + 9 * macros["fat"]
                + 7 * (macros.get("alcohol") or 0))
    slack = max(15, 0.15 * expected)
    if not expected - 4 * fiber - slack <= macros["kcal"] <= expected + 2 * fiber + slack:
        raise ListError(f"{macros['kcal']:g} kcal don't fit its protein, carbs and fat (about {expected:.0f} kcal)")


def check(entry):
    """Raise ListError for the first thing wrong with one entry."""
    unknown = set(entry) - FIELDS
    if unknown:
        raise ListError(f"unknown field {', '.join(sorted(unknown))}")
    if not re.fullmatch(r"[a-z0-9]+(-[a-z0-9]+)*", str(entry.get("id", ""))):
        raise ListError("id must be lowercase letters and digits joined by hyphens")
    if not isinstance(entry.get("name"), str) or not entry["name"].strip():
        raise ListError("name is missing")
    also = entry.get("also", [])
    if not isinstance(also, list) or not all(isinstance(a, str) and a.strip() and "\n" not in a for a in also):
        raise ListError("also must be a list of words")
    for name, amount in entry.get("portions", {}).items():
        if name not in PORTIONS:
            raise ListError(f"unknown portion {name!r}; use one of {', '.join(PORTIONS)}")
        if not is_amount(amount) or amount <= 0:
            raise ListError(f"portion {name!r} needs an amount above 0")
    if ("macros" in entry) == ("macros_from" in entry):
        raise ListError("give either macros or macros_from")
    if entry.get("per", "g") not in ("g", "ml"):
        raise ListError("per must be g or ml")
    if "macros_from" in entry:
        if str(entry["macros_from"]).partition(":")[0] not in USDA_SOURCES:
            raise ListError(f"macros_from must name a food of {' or '.join(USDA_SOURCES)}")
        if entry.get("per") == "ml":
            raise ListError("per ml needs macros of its own: USDA's are per 100 g")
        return
    macros = entry["macros"]
    if set(macros) - set(CORE + OPTIONAL):
        raise ListError(f"macros can only have {', '.join(CORE + OPTIONAL)}")
    for field in CORE:
        if field not in macros:
            raise ListError(f"macros lack {field}")
    for field, value in macros.items():
        if not is_amount(value) or not 0 <= value <= (900 if field == "kcal" else 100):
            raise ListError(f"{field} {value!r} is out of range")
    if not str(entry.get("source", "")).strip():
        raise ListError("source must say where its macros come from")
    check_calories(macros)


def load(path):
    """The list's entries in order, each checked on its own; raises ListError."""
    entries = json.loads(Path(path).read_text(encoding="utf-8"))
    seen = set()
    for n, entry in enumerate(entries, 1):
        label = entry.get("id") or f"entry {n}"
        try:
            check(entry)
        except ListError as e:
            raise ListError(f"basic food {label}: {e}") from None
        if label in seen:
            raise ListError(f"basic food {label}: its id is used twice")
        seen.add(label)
    return entries


def usda_macros(con, key):
    """A complete USDA generic food's macros, by its source:id."""
    source, _, source_id = key.partition(":")
    row = con.execute("""SELECT kcal_100g, protein_100g, carbs_100g, fat_100g, fiber_100g FROM products
                         WHERE source = ? AND source_id = ?""", (source, source_id)).fetchone()
    if row is None:
        raise ListError(f"USDA has no food {key}")
    macros = dict(zip(CORE + ("fiber",), row))
    if any(macros[field] is None for field in CORE):
        raise ListError(f"{key} lacks some of the four macros")
    check_calories(macros)
    return macros


def apply(con, entries):
    """Replace con's basic foods with entries, in their order; returns how many there are.

    The caller indexes them, with search_index.build_search_index or build_local_index.
    """
    con.execute("DELETE FROM products WHERE source = ?", (SOURCE,))
    for entry in entries:
        try:
            macros = entry.get("macros") or usda_macros(con, entry["macros_from"])
        except ListError as e:
            raise ListError(f"basic food {entry['id']}: {e}") from None
        portions = [{"name": name, "amount": amount} for name, amount in entry.get("portions", {}).items()]
        con.execute("""INSERT INTO products (source, source_id, name, also, basis, portions,
                         kcal_100g, protein_100g, carbs_100g, fat_100g, fiber_100g)
                       VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)""",
                    (SOURCE, entry["id"], entry["name"], "\n".join(entry.get("also", [])), entry.get("per", "g"),
                     json.dumps(portions, ensure_ascii=False), *(macros[f] for f in CORE), macros.get("fiber")))
    con.execute("INSERT OR REPLACE INTO meta (key, value) VALUES ('basic_rows', ?)", (str(len(entries)),))
    con.commit()
    return len(entries)


def update(db_path, list_path):
    """Apply the list to the Catalog at db_path; on failure the Catalog is left untouched."""
    entries = load(list_path)

    def change(con):
        version = con.execute("SELECT value FROM meta WHERE key = 'schema_version'").fetchone()
        if version is None or int(version[0]) < SCHEMA_VERSION:
            raise ListError("this Catalog is from before basic foods; run `mise run catalog:build` once")
        n = apply(con, entries)
        search_index.build_local_index(con)
        return n

    return search_index.rewrite(db_path, change)


def main(argv=None):
    p = argparse.ArgumentParser(description="Apply the basic foods list to an existing Catalog.")
    p.add_argument("--db", type=Path, default=DEFAULT_DB, help=f"products DB (default {DEFAULT_DB})")
    p.add_argument("--list", type=Path, default=LIST, help="the basic foods list")
    args = p.parse_args(argv)
    if not args.db.exists():
        p.error(f"{args.db} not found; run `mise run catalog:build` first")
    start = time.monotonic()
    try:
        n = update(args.db, args.list)
    except ListError as e:
        sys.exit(f"error: {e}")
    print(f"{n} basic foods in {args.db} in {time.monotonic() - start:.1f}s")


if __name__ == "__main__":
    main()
