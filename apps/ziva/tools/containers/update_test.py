"""Run a group of the shared container test of container:update on ziva: volume or folder."""

from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[4] / "packages/update"))
from app import App  # noqa: E402
from container_test import check_update  # noqa: E402
from records import Recipes  # noqa: E402


check_update(App("ziva"), Recipes(), sys.argv[1], schema="internal/platform/database/schema.sql")
