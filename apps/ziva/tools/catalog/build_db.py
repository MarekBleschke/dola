"""Build $XDG_DATA_HOME/ziva/catalog/catalog.sqlite from the downloaded dumps (spec section 4).

    python3 tools/catalog/build_db.py [--only off|usda] [--limit N] [--with-generic]

Each source has an importer `import_<source>(con, ..., limit) -> dict` that inserts
rows into `products` and returns extra counters for `meta`. Per-source summary
counts (rows, with barcode, valid checksum, complete) are computed from the
table afterwards, so every importer gets them for free.
"""
import argparse
import csv
import gzip
import sqlite3
import sys
import time
from datetime import datetime, timezone
from pathlib import Path
from typing import NamedTuple, Optional

import basic_foods
import download
import gtin
import products_sql
import search_index
import xdg

# Outside the repo, never in ziva's database or backups (see xdg.py)
DEFAULT_DB = xdg.catalog_db()
RAW = xdg.raw_dir()
DEFAULT_OFF = RAW / "off" / "en.openfoodfacts.org.products.csv.gz"
DEFAULT_USDA = RAW / "usda_branded"
MANIFEST = RAW / "manifest.json"

SCHEMA_VERSION = basic_foods.SCHEMA_VERSION
BATCH = 50_000

# scans is Open Food Facts' count of people who scanned the product. also (other names, one a
# line), basis (g or ml) and portions (JSON) are only set on basic foods.
SCHEMA = """
CREATE TABLE products (
  id             INTEGER PRIMARY KEY,
  source         TEXT    NOT NULL,
  source_id      TEXT    NOT NULL,
  gtin14         TEXT,
  raw_code       TEXT,
  valid_checksum INTEGER NOT NULL DEFAULT 0,
  name           TEXT,
  brand          TEXT,
  countries      TEXT,
  kcal_100g      REAL,
  protein_100g   REAL,
  carbs_100g     REAL,
  fat_100g       REAL,
  fiber_100g     REAL,
  sugars_100g    REAL,
  salt_100g      REAL,
  serving_size   TEXT,
  image_url      TEXT,
  updated_at     TEXT,
  scans          INTEGER NOT NULL DEFAULT 0,
  also           TEXT,
  basis          TEXT,
  portions       TEXT,
  UNIQUE (source, source_id)
);
CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT);
"""
INDEXES = "CREATE INDEX idx_products_gtin ON products(gtin14);"


class Product(NamedTuple):
    """One `products` row as the importers yield it (column order = INSERT order)."""
    source: str
    source_id: str
    gtin14: Optional[str] = None
    raw_code: Optional[str] = None
    valid_checksum: int = 0
    name: Optional[str] = None
    brand: Optional[str] = None
    countries: Optional[str] = None
    kcal_100g: Optional[float] = None
    protein_100g: Optional[float] = None
    carbs_100g: Optional[float] = None
    fat_100g: Optional[float] = None
    fiber_100g: Optional[float] = None
    sugars_100g: Optional[float] = None
    salt_100g: Optional[float] = None
    serving_size: Optional[str] = None
    image_url: Optional[str] = None
    updated_at: Optional[str] = None
    scans: int = 0


COLUMNS = Product._fields
INSERT = (f"INSERT OR REPLACE INTO products ({', '.join(COLUMNS)}) "
          f"VALUES ({', '.join('?' * len(COLUMNS))})")

MAX_KCAL = 900.0
MAX_GRAMS = 100.0


class RangeCheckedParser:
    """Lenient number parsing with range checks; counts values nulled for being out of range."""

    def __init__(self):
        self.out_of_range = 0

    def number(self, text, upper):
        try:
            value = float(text)
        except (TypeError, ValueError):
            return None
        if value != value:  # NaN
            return None
        if value < 0 or value > upper:
            self.out_of_range += 1
            return None
        return value


def code_fields(raw_code):
    """(gtin14, valid_checksum) for a raw code; (None, 0) when it can't be normalized."""
    try:
        g = gtin.normalize(raw_code)
    except ValueError:
        return None, 0
    return g.gtin14, int(g.valid_checksum)


def insert_batches(con, rows):
    """Insert rows in transactions of BATCH; returns how many rows were inserted (or replaced)."""
    batch = []
    total = 0
    for r in rows:
        batch.append(r)
        if len(batch) >= BATCH:
            con.executemany(INSERT, batch)
            con.commit()
            total += len(batch)
            batch.clear()
    if batch:
        con.executemany(INSERT, batch)
        con.commit()
        total += len(batch)
    return total


def require_files(directory, names):
    """Raise FileNotFoundError naming every file of `names` missing from directory."""
    missing = [f for f in names if not (Path(directory) / f).exists()]
    if missing:
        raise FileNotFoundError(f"{directory} lacks {', '.join(missing)}")


# --- OFF -------------------------------------------------------------------

OFF_REQUIRED = (
    "code", "product_name", "brands", "countries_tags", "energy-kcal_100g", "energy_100g",
    "proteins_100g", "carbohydrates_100g", "fat_100g", "fiber_100g", "sugars_100g",
    "salt_100g", "serving_size", "image_small_url", "last_modified_datetime",
)
OFF_OPTIONAL = ("product_name_pl", "generic_name", "unique_scans_n")
OFF_NAME_FIELDS = ("product_name", "product_name_pl", "generic_name")  # first non-empty wins
KJ_PER_KCAL = 4.184


def off_values(get, parser):
    """Name and per-100 g values of one OFF product, parsed the same way for the dump and the
    live API (pl_checks). get(field) -> stripped text, '' when absent. kcal falls back to kJ."""
    kcal_text = get("energy-kcal_100g")
    if kcal_text:
        kcal = parser.number(kcal_text, MAX_KCAL)
    else:
        kj = parser.number(get("energy_100g"), MAX_KCAL * KJ_PER_KCAL)
        kcal = kj / KJ_PER_KCAL if kj is not None else None
    return {
        "name": next((n for n in map(get, OFF_NAME_FIELDS) if n), None),
        "kcal": kcal,
        "protein": parser.number(get("proteins_100g"), MAX_GRAMS),
        "carbs": parser.number(get("carbohydrates_100g"), MAX_GRAMS),
        "fat": parser.number(get("fat_100g"), MAX_GRAMS),
        "fiber": parser.number(get("fiber_100g"), MAX_GRAMS),
        "sugars": parser.number(get("sugars_100g"), MAX_GRAMS),
        "salt": parser.number(get("salt_100g"), MAX_GRAMS),
    }


def scan_count(text):
    """unique_scans_n as a whole number; 0 when it is missing or unreadable."""
    return int(text) if text.isdecimal() else 0


def off_column_index(header):
    """Map column name -> index; raise ValueError naming any missing required column."""
    index = {name: i for i, name in enumerate(header)}
    missing = [c for c in OFF_REQUIRED if c not in index]
    if missing:
        raise ValueError(f"OFF dump is missing required columns: {', '.join(missing)}")
    return index


def import_off(con, path, limit=None):
    """Stream the OFF TSV.gz into `products`. Returns OFF-specific meta counters.

    A code that can't be normalized (not 8-14 digits) is kept with gtin14 NULL and counted
    (off_rejected_codes). A code seen again replaces the earlier row (off_duplicate_codes).
    """
    csv.field_size_limit(sys.maxsize)
    parser = RangeCheckedParser()
    skipped_no_code = 0
    rejected_codes = 0

    def rows():
        nonlocal skipped_no_code, rejected_codes
        with gzip.open(path, "rt", encoding="utf-8", newline="") as f:
            reader = csv.reader(f, delimiter="\t", quoting=csv.QUOTE_NONE)
            col = off_column_index(next(reader))
            width = len(col)
            for n, rec in enumerate(reader):
                if limit is not None and n >= limit:
                    break
                if len(rec) < width:
                    rec = rec + [""] * (width - len(rec))

                def get(name):
                    i = col.get(name)
                    return rec[i].strip() if i is not None else ""

                code = get("code")
                if not code:
                    skipped_no_code += 1
                    continue
                gtin14, valid = code_fields(code)
                if gtin14 is None:
                    rejected_codes += 1
                v = off_values(get, parser)
                yield Product(
                    "off", code, gtin14, code, valid, v["name"], get("brands") or None,
                    get("countries_tags") or None,
                    v["kcal"], v["protein"], v["carbs"], v["fat"], v["fiber"], v["sugars"], v["salt"],
                    get("serving_size") or None, get("image_small_url") or None,
                    get("last_modified_datetime") or None, scan_count(get("unique_scans_n")),
                )

    inserted = insert_batches(con, rows())
    stored = con.execute("SELECT count(*) FROM products WHERE source = 'off'").fetchone()[0]
    return {"off_out_of_range": parser.out_of_range, "off_skipped_no_code": skipped_no_code,
            "off_rejected_codes": rejected_codes, "off_duplicate_codes": inserted - stored}


# --- USDA Branded ---------------------------------------------------------

SOURCES = download.load_sources()
# The files each USDA set must have, as extracted by download.py (sources.json "extract").
USDA_FILES = tuple(SOURCES["usda_branded"]["extract"])
# products column -> nutrient_ids in preference order (first non-empty wins).
USDA_NUTRIENTS = {
    "kcal": (1008, 2047, 2048),
    "protein": (1003,),
    "carbs": (1005,),
    "fat": (1004,),
    "fiber": (1079,),
    "sugars": (2000,),
    "sodium_mg": (1093,),
}
# Foundation / SR Legacy (generic foods): Foundation often lacks 1008/1004/1005/2000 and
# reports Atwater energy (2047/2048), fat as NLEA (1085), carbs by summation (1050) and
# total sugars as 1063.
USDA_GENERIC_NUTRIENTS = dict(
    USDA_NUTRIENTS, carbs=(1005, 1050), fat=(1004, 1085), sugars=(2000, 1063))
SODIUM_TO_SALT = 2.5 / 1000  # mg sodium -> g salt


def _csv_columns(path, columns):
    """Yield one tuple per row with the named columns, resolved from the header."""
    with open(path, encoding="utf-8", newline="") as f:
        reader = csv.reader(f)
        header = next(reader)
        index = {name: i for i, name in enumerate(header)}
        missing = [c for c in columns if c not in index]
        if missing:
            raise ValueError(f"{path} is missing required columns: {', '.join(missing)}")
        idx = [index[c] for c in columns]
        width = max(idx) + 1
        for rec in reader:
            if len(rec) < width:
                rec = rec + [""] * (width - len(rec))
            yield tuple(rec[i].strip() for i in idx)


def _serving(size, unit):
    try:
        size = f"{float(size):g}"
    except ValueError:
        pass
    return " ".join(p for p in (size, unit) if p) or None


def import_usda(con, directory, limit=None):
    """Join USDA Branded food + branded_food + food_nutrient into `products`.

    branded_food.csv decides which foods are imported (at most `limit`); food.csv adds the
    description; food_nutrient.csv (~26 M rows) is streamed once, keeping only the
    wanted nutrients of those foods in a dict[fdc_id] -> {nutrient_id: amount}.
    """
    csv.field_size_limit(sys.maxsize)
    directory = Path(directory)
    require_files(directory, USDA_FILES)
    parser = RangeCheckedParser()

    branded = {}
    for n, (fdc_id, *rest) in enumerate(_csv_columns(
            directory / "branded_food.csv",
            ("fdc_id", "gtin_upc", "brand_name", "brand_owner", "serving_size",
             "serving_size_unit", "modified_date"))):
        if limit is not None and n >= limit:
            break
        branded[fdc_id] = rest

    names = {}
    for fdc_id, data_type, description in _csv_columns(
            directory / "food.csv", ("fdc_id", "data_type", "description")):
        if fdc_id in branded and data_type == "branded_food":
            names[fdc_id] = description

    nutrients = _usda_nutrients(directory / "food_nutrient.csv", names, USDA_NUTRIENTS)

    def product(fdc_id, name):
        gtin_upc, brand_name, brand_owner, size, unit, modified = branded[fdc_id]
        gtin14, valid = code_fields(gtin_upc) if gtin_upc else (None, 0)
        macros = _usda_macros(parser, nutrients.pop(fdc_id, {}), USDA_NUTRIENTS)
        return Product("usda", fdc_id, gtin14, gtin_upc or None, valid,
                       name or None, brand_name or brand_owner or None, None,
                       *macros, _serving(size, unit), None, modified or None)

    dropped = 0

    def rows():
        """Rows without a barcode stream straight through; per gtin14 only the best is kept."""
        nonlocal dropped
        best = {}
        for fdc_id, name in names.items():
            row = product(fdc_id, name)
            if row.gtin14 is None:
                yield row
                continue
            current = best.get(row.gtin14)
            if current is not None:
                dropped += 1
                if _usda_rank(current) >= _usda_rank(row):
                    continue
            best[row.gtin14] = row
        yield from best.values()

    insert_batches(con, rows())
    return {"usda_out_of_range": parser.out_of_range, "usda_duplicates_dropped": dropped}


def _usda_nutrients(path, fdc_ids, table):
    """Stream food_nutrient.csv once: {fdc_id: {nutrient_id: amount}} for the given foods."""
    wanted = {nid for ids in table.values() for nid in ids}
    nutrients = {}
    for fdc_id, nutrient_id, amount in _csv_columns(path, ("fdc_id", "nutrient_id", "amount")):
        if fdc_id not in fdc_ids:
            continue
        try:
            nid = int(nutrient_id)
        except ValueError:
            continue
        if nid in wanted:
            nutrients.setdefault(fdc_id, {})[nid] = amount
    return nutrients


def _usda_macros(parser, values, table):
    """(kcal, protein, carbs, fat, fiber, sugars, salt) per 100 g; first non-empty id wins."""
    def pick(field, upper):
        for nid in table[field]:
            if values.get(nid, ""):
                return parser.number(values[nid], upper)
        return None

    sodium = pick("sodium_mg", MAX_GRAMS / SODIUM_TO_SALT)
    return (pick("kcal", MAX_KCAL), pick("protein", MAX_GRAMS), pick("carbs", MAX_GRAMS),
            pick("fat", MAX_GRAMS), pick("fiber", MAX_GRAMS), pick("sugars", MAX_GRAMS),
            sodium * SODIUM_TO_SALT if sodium is not None else None)


def _usda_rank(row):
    """Dedupe order for USDA rows sharing a gtin14: complete, then newest, then highest fdc_id."""
    try:
        fdc_id = int(row.source_id)
    except ValueError:
        fdc_id = -1
    return (products_sql.is_complete(row._asdict()), row.updated_at or "", fdc_id)


# --- USDA generic (Foundation, SR Legacy) ----------------------------------

# products.source -> the food.csv data_type imported from that set. The zips also carry
# sample/acquisition sub-records (Foundation) that are not foods in their own right.
USDA_GENERIC_TYPES = {"usda_foundation": "foundation_food", "usda_sr_legacy": "sr_legacy_food"}
USDA_GENERIC_FILES = {source: tuple(SOURCES[source]["extract"]) for source in USDA_GENERIC_TYPES}


def import_usda_generic(con, source, directory, limit=None):
    """Import a generic USDA set with gtin14 NULL: never reachable by barcode lookup."""
    csv.field_size_limit(sys.maxsize)
    directory = Path(directory)
    require_files(directory, USDA_GENERIC_FILES[source])
    parser = RangeCheckedParser()
    data_type = USDA_GENERIC_TYPES[source]

    foods = {}
    for fdc_id, kind, description, published in _csv_columns(
            directory / "food.csv", ("fdc_id", "data_type", "description", "publication_date")):
        if kind == data_type:
            if limit is not None and len(foods) >= limit:
                break
            foods[fdc_id] = (description, published)

    nutrients = _usda_nutrients(directory / "food_nutrient.csv", foods, USDA_GENERIC_NUTRIENTS)

    def rows():
        for fdc_id, (name, published) in foods.items():
            macros = _usda_macros(parser, nutrients.get(fdc_id, {}), USDA_GENERIC_NUTRIENTS)
            yield Product(source, fdc_id, None, None, 0, name or None, None, None,
                          *macros, None, None, published or None)

    insert_batches(con, rows())
    return {f"{source}_out_of_range": parser.out_of_range}


# --- build -----------------------------------------------------------------

def source_counts(con, source):
    total, with_barcode, valid, complete = con.execute(
        f"""SELECT count(*), count(gtin14), coalesce(sum(valid_checksum), 0),
                   coalesce(sum({products_sql.complete()}), 0)
            FROM products WHERE source = ?""", (source,)).fetchone()
    return {f"{source}_rows": total, f"{source}_with_barcode": with_barcode,
            f"{source}_valid_checksum": valid, f"{source}_complete": complete}


def build(db_path, off_path=None, usda_dir=None, generic_dirs=None, limit=None,
          manifest_path=None, basic_foods_path=None):
    """Build a fresh products DB at db_path from the given sources; returns the meta dict.

    generic_dirs maps a generic source ("usda_foundation", "usda_sr_legacy") to its
    extracted CSV directory. basic_foods_path is the list of basic foods to add, which takes
    macros from those generic sources. The DB is written to <db_path>.tmp and renamed over
    db_path only when the whole build succeeded.
    """
    basics = basic_foods.load(basic_foods_path) if basic_foods_path is not None else []
    db_path = Path(db_path)
    db_path.parent.mkdir(parents=True, exist_ok=True)
    tmp = db_path.with_name(db_path.name + ".tmp")
    tmp.unlink(missing_ok=True)
    con = sqlite3.connect(tmp)
    ok = False
    try:
        con.execute("PRAGMA journal_mode=OFF")
        con.execute("PRAGMA synchronous=OFF")
        con.executescript(SCHEMA)
        meta = {}
        if off_path is not None:
            meta.update(import_off(con, off_path, limit))
            meta.update(source_counts(con, "off"))
        if usda_dir is not None:
            meta.update(import_usda(con, usda_dir, limit))
            meta.update(source_counts(con, "usda"))
        for source, directory in (generic_dirs or {}).items():
            meta.update(import_usda_generic(con, source, directory, limit))
            meta.update(source_counts(con, source))
        meta["basic_rows"] = basic_foods.apply(con, basics)
        con.executescript(INDEXES)
        meta["schema_version"] = SCHEMA_VERSION
        meta["build_time"] = datetime.now(timezone.utc).isoformat(timespec="seconds")
        if limit is not None:
            meta["limit"] = limit
        if manifest_path is not None and Path(manifest_path).exists():
            meta["source_manifest"] = Path(manifest_path).read_text(encoding="utf-8")
        con.executemany("INSERT OR REPLACE INTO meta (key, value) VALUES (?, ?)",
                        [(k, str(v)) for k, v in meta.items()])
        con.commit()
        search_index.build_search_index(con)
        con.execute("ANALYZE")
        con.execute("VACUUM")
        ok = True
    finally:
        con.close()
        if not ok:
            tmp.unlink(missing_ok=True)
    tmp.replace(db_path)  # atomic on the same filesystem
    return meta


def main(argv=None):
    p = argparse.ArgumentParser(description="Build $XDG_DATA_HOME/ziva/catalog/catalog.sqlite from the downloaded dumps.")
    p.add_argument("--only", choices=["off", "usda"], help="import only one source")
    p.add_argument("--limit", type=int, help="read at most N rows per source (dev builds)")
    p.add_argument("--db", type=Path, default=DEFAULT_DB, help=f"output DB (default {DEFAULT_DB})")
    p.add_argument("--off", type=Path, default=DEFAULT_OFF, help="OFF TSV.gz path")
    p.add_argument("--usda", type=Path, default=DEFAULT_USDA,
                   help="directory with the extracted USDA Branded CSVs")
    p.add_argument("--with-generic", action="store_true",
                   help="also import USDA Foundation + SR Legacy (no barcodes; never "
                        "returned by barcode lookup)")
    p.add_argument("--generic-root", type=Path, default=RAW,
                   help="directory holding usda_foundation/ and usda_sr_legacy/ "
                        f"(default {RAW})")
    p.add_argument("--basic-foods", type=Path, default=basic_foods.LIST,
                   help="the basic foods list, added with --with-generic")
    args = p.parse_args(argv)

    off_path = args.off if args.only in (None, "off") else None
    usda_dir = args.usda if args.only in (None, "usda") else None
    generic_dirs = None
    if args.with_generic and args.only in (None, "usda"):
        generic_dirs = {key: args.generic_root / key for key in USDA_GENERIC_TYPES}

    if off_path is not None and not off_path.exists():
        p.error(f"{off_path} not found; run `mise run catalog:download` first (or use --only usda)")
    try:
        if usda_dir is not None:
            require_files(usda_dir, USDA_FILES)
    except FileNotFoundError as e:
        p.error(f"{e}; run `mise run catalog:download` first (or use --only off)")
    try:
        for source, directory in (generic_dirs or {}).items():
            require_files(directory, USDA_GENERIC_FILES[source])
    except FileNotFoundError as e:
        p.error(f"{e}; run `mise run catalog:download -- --with-generic` first")

    start = time.monotonic()
    try:
        meta = build(args.db, off_path=off_path, usda_dir=usda_dir, generic_dirs=generic_dirs,
                     limit=args.limit, manifest_path=MANIFEST,
                     basic_foods_path=args.basic_foods if generic_dirs else None)
    except basic_foods.ListError as e:
        sys.exit(f"error: {e}")
    print(f"built {args.db} in {time.monotonic() - start:.1f}s")
    for k, v in meta.items():
        if k != "source_manifest":
            print(f"  {k}: {v}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
