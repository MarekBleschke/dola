"""What an app's name decides: its folder and the names its container, variables
and backups go by. Every app follows this pattern, so nothing here is configured.
See "Adding an app" in AGENTS.md."""

import os
from pathlib import Path
import re


PACKAGES = Path(__file__).resolve().parents[1]


class App:
    def __init__(self, name):
        if not re.fullmatch(r"[a-z][a-z0-9]*", name):
            raise ValueError(f"an app's name is lowercase letters and digits, not {name!r}")
        prefix = name.upper()
        self.name = name  # also the Compose service and, unless overridden, the project
        self.folder = PACKAGES.parent / "apps" / name
        self.binary = f"/usr/local/bin/{name}"  # in the image
        self.db_variable = f"{prefix}_DB"  # the database's path in the container
        self.default_db = f"/data/{name}.db"
        self.version_variable = f"{prefix}_VERSION"  # the revision stamped into a build
        self.keep_variable = f"{prefix}_BACKUP_KEEP"

    @property
    def backups(self):
        """Where an update keeps its backups, on the host."""
        data = os.environ.get("XDG_DATA_HOME", "")
        base = Path(data) if data.startswith("/") else Path.home() / ".local/share"
        return base / self.name / "backups"
