#!/usr/bin/env python3
"""Mera's previews: what it passes to the shared tool. See docs/previews.md.
The daily cleanup job runs this file by its path, so moving it breaks installed jobs."""

from pathlib import Path
import subprocess
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[4] / "packages/preview"))
from previews import App, Previews  # noqa: E402


MERA = App("mera")


def fill(port):
    subprocess.run(["go", "run", "./tools/madeup", str(port)], cwd=MERA.folder, check=True, stdout=sys.stderr)


# The live database holds real finances, so only `up --live-data` copies it.
PREVIEWS = Previews(MERA, ports=range(8701, 8706), fill=fill)

if __name__ == "__main__":
    sys.exit(PREVIEWS.main())
