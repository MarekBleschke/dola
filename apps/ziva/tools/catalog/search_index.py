"""Name search indexes: FTS5 tables over the products' names and brands (ingredient search).

    python3 tools/catalog/search_index.py [--db $XDG_DATA_HOME/ziva/catalog/catalog.sqlite]

build_db.py calls build_search_index() on every build; run this script to add the index to
an existing DB without rebuilding it. Only rows with a name and all four core macros are
indexed: an ingredient without macros is no use to the calculator. The Catalog adapter's query must
match this tokenizer and the l-fold.

products_fts covers every product. products_local_fts covers only what search shows first, basic
foods (also by their other words) and products sold in Poland: few enough to rank every match.
"""
import argparse
import shutil
import sqlite3
import time
from pathlib import Path

import products_sql
import xdg

DEFAULT_DB = xdg.catalog_db()

# Contentless table: stores only the index, rowid = products.id (the server joins back).
# remove_diacritics 2 folds ż/ó/ą…, but not ł (no combining accent), so ł/Ł are folded to l
# here and in the server's query (ftsQuery): "zolty" finds "żółty".
SEARCH_SCHEMA = """
DROP TABLE IF EXISTS products_fts;
CREATE VIRTUAL TABLE products_fts USING fts5(
  name, brand, content='', tokenize='unicode61 remove_diacritics 2');
"""
LOCAL_SCHEMA = """
DROP TABLE IF EXISTS products_local_fts;
CREATE VIRTUAL TABLE products_local_fts USING fts5(
  name, also, brand, content='', tokenize='unicode61 remove_diacritics 2');
"""
INDEXED = f"name IS NOT NULL AND name != '' AND {products_sql.complete()}"


def fold(column):
    """SQL expression: column with ł/Ł replaced by l, NULL as ''."""
    return f"replace(replace(coalesce({column}, ''), 'ł', 'l'), 'Ł', 'l')"


def build_local_index(con):
    """(Re)build products_local_fts in con."""
    con.executescript(LOCAL_SCHEMA)
    con.execute(f"""INSERT INTO products_local_fts (rowid, name, also, brand)
                    SELECT id, {fold('name')}, {fold('also')}, {fold('brand')} FROM products
                    WHERE {INDEXED} AND (source = 'basic' OR {products_sql.sold_in_pl()})""")
    con.execute("INSERT INTO products_local_fts (products_local_fts) VALUES ('optimize')")
    con.commit()


def build_search_index(con):
    """(Re)build both indexes in con; returns the number of products in products_fts.

    Basic foods are only in the local index, so applying a changed list leaves this one alone.
    """
    con.executescript(SEARCH_SCHEMA)
    con.execute(f"""INSERT INTO products_fts (rowid, name, brand)
                    SELECT id, {fold('name')}, {fold('brand')} FROM products
                    WHERE {INDEXED} AND source != 'basic'""")
    con.execute("INSERT INTO products_fts (products_fts) VALUES ('optimize')")
    n = con.execute("SELECT count(*) FROM products_fts_docsize").fetchone()[0]
    con.execute("INSERT OR REPLACE INTO meta (key, value) VALUES ('search_rows', ?)", (str(n),))
    con.commit()
    build_local_index(con)
    return n


def rewrite(db_path, change):
    """Run change(con) on a copy of db_path and rename it over db_path on success; returns its result.

    A failure leaves the existing Catalog untouched.
    """
    db_path = Path(db_path)
    tmp = db_path.with_name(db_path.name + ".tmp")
    tmp.unlink(missing_ok=True)
    ok = False
    try:
        shutil.copyfile(db_path, tmp)
        con = sqlite3.connect(tmp)
        try:
            result = change(con)
        finally:
            con.close()
        ok = True
    finally:
        if not ok:
            tmp.unlink(missing_ok=True)
    tmp.replace(db_path)
    return result


def reindex(db_path):
    """Rebuild the indexes of the Catalog at db_path."""
    def change(con):
        n = build_search_index(con)
        con.execute("VACUUM")
        return n

    return rewrite(db_path, change)


def main(argv=None):
    p = argparse.ArgumentParser(description="Add the ingredient name search index to a products DB.")
    p.add_argument("--db", type=Path, default=DEFAULT_DB, help=f"products DB (default {DEFAULT_DB})")
    args = p.parse_args(argv)
    if not args.db.exists():
        p.error(f"{args.db} not found; run `mise run catalog:build` or `mise run catalog:build:dev` first")
    start = time.monotonic()
    n = reindex(args.db)
    print(f"indexed {n} products in {args.db} in {time.monotonic() - start:.1f}s")


if __name__ == "__main__":
    main()
