"""Default Catalog build locations, following the XDG Base Directory spec.

The built Catalog is data (XDG_DATA_HOME); the downloaded dumps are re-fetchable cache
(XDG_CACHE_HOME). Relative or empty XDG_* values are ignored, as the spec requires.
Nothing is ever written inside the repo checkout.
"""
import os
from pathlib import Path


def _base(var, fallback):
    value = os.environ.get(var, "")
    if value and os.path.isabs(value):
        return Path(value)
    return Path.home() / fallback


def catalog_db():
    return _base("XDG_DATA_HOME", ".local/share") / "ziva" / "catalog" / "catalog.sqlite"


def raw_dir():
    return _base("XDG_CACHE_HOME", ".cache") / "ziva" / "catalog" / "raw"
