import os
import unittest
from pathlib import Path
from unittest import mock

import xdg


class XdgPathsTest(unittest.TestCase):
    def resolve(self, env, home="/home/u"):
        with mock.patch.dict(os.environ, env, clear=True), \
                mock.patch.object(Path, "home", return_value=Path(home)):
            return xdg.catalog_db(), xdg.raw_dir()

    def test_env_set(self):
        db, raw = self.resolve({"XDG_DATA_HOME": "/d", "XDG_CACHE_HOME": "/c"})
        self.assertEqual(db, Path("/d/ziva/catalog/catalog.sqlite"))
        self.assertEqual(raw, Path("/c/ziva/catalog/raw"))

    def test_env_unset_uses_home_defaults(self):
        db, raw = self.resolve({})
        self.assertEqual(db, Path("/home/u/.local/share/ziva/catalog/catalog.sqlite"))
        self.assertEqual(raw, Path("/home/u/.cache/ziva/catalog/raw"))

    def test_relative_and_empty_ignored(self):
        db, raw = self.resolve({"XDG_DATA_HOME": "rel/data", "XDG_CACHE_HOME": ""})
        self.assertEqual(db, Path("/home/u/.local/share/ziva/catalog/catalog.sqlite"))
        self.assertEqual(raw, Path("/home/u/.cache/ziva/catalog/raw"))

    def test_tools_default_to_xdg_paths(self):
        import build_db
        import download
        import search_index
        self.assertEqual(download.RAW, xdg.raw_dir())
        self.assertEqual(build_db.DEFAULT_DB, xdg.catalog_db())
        self.assertEqual(build_db.RAW, xdg.raw_dir())
        self.assertEqual(search_index.DEFAULT_DB, xdg.catalog_db())


if __name__ == "__main__":
    unittest.main()
