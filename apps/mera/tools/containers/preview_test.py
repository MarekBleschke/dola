"""Run the shared container test of the previews on Mera."""

from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "preview"))
from preview import PREVIEWS  # noqa: E402
from container_check import check_previews  # noqa: E402
from records import Bills  # noqa: E402


check_previews(PREVIEWS, Bills())
