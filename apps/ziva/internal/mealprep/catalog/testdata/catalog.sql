-- A tiny Catalog, shaped like the one tools/catalog/build_db.py builds (the
-- products and meta tables, and search_index.py's products_fts). Go adapter
-- tests and the browser tests both load it.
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
CREATE INDEX idx_products_gtin ON products(gtin14);

INSERT INTO products (id, source, source_id, gtin14, raw_code, valid_checksum, name, brand, countries,
                      kcal_100g, protein_100g, carbs_100g, fat_100g, serving_size, updated_at) VALUES
  -- Sold elsewhere: ranks after the Polish cheese despite matching as well.
  (1, 'off', '4000000000001', '04000000000001', '4000000000001', 0, 'Żółty ser Gouda', 'Milbona', 'en:germany',
   356, 25, 0.1, 28, NULL, '2026-01-01'),
  (2, 'off', '5901234123457', '05901234123457', '5901234123457', 1, 'Ser żółty Gouda', 'Mlekovita', 'en:poland,en:germany',
   350, 26, 1, 27, '1 plaster (20 g)', '2026-01-01'),
  (3, 'off', '5900000000004', '05900000000004', '5900000000004', 1, 'Płatki owsiane górskie', 'Melvit', 'en:poland',
   372, 13.5, 58.7, 7, '40 g', '2026-01-01'),
  (4, 'off', '5900000000011', '05900000000011', '5900000000011', 1, 'Mleko łaciate 3,2%', 'Łaciate', 'en:poland',
   60, 3.2, 4.7, 3.2, '250 ml', '2026-01-01'),
  -- Incomplete: lacks fat, so it is found by barcode but never by name.
  (5, 'off', '5900000000028', '05900000000028', '5900000000028', 1, 'Ser żółty plastry', 'Bez marki', 'en:poland',
   340, 25, NULL, NULL, NULL, '2026-01-01'),
  -- A UPC-E barcode, stored as its GTIN-14.
  (6, 'usda', '123456', '00042100005264', '04252614', 1, 'Oat bran', 'Generic Mills', NULL,
   246, 17.3, 66.2, 7, '30 g', '2026-01-01'),
  -- A generic food: no barcode.
  (7, 'usda_sr_legacy', '173904', NULL, NULL, 0, 'Oats, raw', NULL, NULL,
   379, 13.2, 67.7, 6.5, NULL, '2026-01-01');

-- Basic foods, and a juice that competes with one.
INSERT INTO products (id, source, source_id, name, brand, countries, also, basis, portions,
                      kcal_100g, protein_100g, carbs_100g, fat_100g, scans) VALUES
  (8, 'off', '5900000000035', 'Sok marchew', 'Vital', 'en:poland', NULL, NULL, NULL, 32, 0.6, 6.4, 0, 90),
  (9, 'basic', 'jajko', 'Jajko', NULL, NULL, 'jajka' || char(10) || 'jaja', 'g',
   '[{"name":"szt","amount":50},{"name":"duża szt","amount":56}]', 143, 12.56, 0.72, 9.51, 0),
  (10, 'basic', 'marchew', 'Marchew', NULL, NULL, 'marchewka', 'g', '[{"name":"szt","amount":61}]',
   41, 0.93, 9.58, 0.24, 0),
  (11, 'basic', 'kefir', 'Kefir', NULL, NULL, '', 'ml', '[{"name":"szklanka","amount":250}]', 50, 3.4, 4.7, 2, 0);

INSERT INTO meta (key, value) VALUES ('schema_version', '2');

CREATE VIRTUAL TABLE products_fts USING fts5(
  name, brand, content='', tokenize='unicode61 remove_diacritics 2');
INSERT INTO products_fts (rowid, name, brand)
  SELECT id,
         replace(replace(coalesce(name, ''), 'ł', 'l'), 'Ł', 'l'),
         replace(replace(coalesce(brand, ''), 'ł', 'l'), 'Ł', 'l')
  FROM products
  WHERE name IS NOT NULL AND name != '' AND source != 'basic'
    AND kcal_100g IS NOT NULL AND protein_100g IS NOT NULL AND carbs_100g IS NOT NULL AND fat_100g IS NOT NULL;

CREATE VIRTUAL TABLE products_local_fts USING fts5(
  name, also, brand, content='', tokenize='unicode61 remove_diacritics 2');
INSERT INTO products_local_fts (rowid, name, also, brand)
  SELECT id,
         replace(replace(coalesce(name, ''), 'ł', 'l'), 'Ł', 'l'),
         replace(replace(coalesce(also, ''), 'ł', 'l'), 'Ł', 'l'),
         replace(replace(coalesce(brand, ''), 'ł', 'l'), 'Ł', 'l')
  FROM products
  WHERE name IS NOT NULL AND name != ''
    AND kcal_100g IS NOT NULL AND protein_100g IS NOT NULL AND carbs_100g IS NOT NULL AND fat_100g IS NOT NULL
    AND (source = 'basic' OR instr(',' || countries || ',', ',en:poland,') > 0);
