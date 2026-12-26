"""Shared definitions over the `products` table, used by build_db, pl_coverage and pl_checks.

Each takes a table alias ("" for none) so the same predicate works in joins.
The Go Catalog adapter keeps its own copy of "complete".
"""

# "complete" = all four core macros known (spec 5.1).
CORE_MACRO_COLUMNS = ("kcal_100g", "protein_100g", "carbs_100g", "fat_100g")


def _col(alias, column):
    return f"{alias}.{column}" if alias else column


def complete(alias=""):
    """SQL predicate: the row has all four core macros."""
    return " AND ".join(f"{_col(alias, c)} IS NOT NULL" for c in CORE_MACRO_COLUMNS)


def is_complete(values):
    """Python twin of complete(): values maps column name -> value."""
    return all(values[c] is not None for c in CORE_MACRO_COLUMNS)


def prefix_pl(alias=""):
    """SQL predicate for population A: gtin14 starts with 0590 (a range, so idx_products_gtin applies)."""
    g = _col(alias, "gtin14")
    return f"{g} >= '0590' AND {g} < '0591'"


def sold_in_pl(alias=""):
    """SQL predicate for population B: OFF countries_tags contain en:poland."""
    return f"instr(',' || {_col(alias, 'countries')} || ',', ',en:poland,') > 0"
