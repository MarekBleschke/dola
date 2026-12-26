"""Run the shared container test of container:update on ziva."""

from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[4] / "packages/update"))
from app import App  # noqa: E402
from container_test import check_update  # noqa: E402
from records import Recipes  # noqa: E402


check_update(App("ziva"), Recipes(), schema="internal/platform/database/schema.sql")
