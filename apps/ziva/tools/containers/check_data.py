#!/usr/bin/env python3
"""Refuse to start ziva on other data than it has: check_data.py

container:up and container:update run this first. It compares the /data that Compose
would mount now (compose.yaml, .env and any compose.override.yaml) with the one the
existing ziva container has, so a lost or mistyped ZIVA_DATA can't quietly start ziva
on an empty or old database. It changes nothing."""

import json
import os
from pathlib import Path
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[2]


def output(*args):
    result = subprocess.run(args, cwd=ROOT, stdout=subprocess.PIPE, text=True)
    if result.returncode != 0:
        sys.exit(result.returncode)  # the command has already said why
    return result.stdout


def configured():
    """Where Compose would keep /data: ("bind", folder) or ("volume", name)."""
    config = json.loads(output("docker", "compose", "config", "--format", "json"))
    mount = next(mount for mount in config["services"]["ziva"]["volumes"] if mount["target"] == "/data")
    if mount["type"] == "volume":
        return "volume", config["volumes"][mount["source"]]["name"]
    return "bind", os.path.realpath(mount["source"])


def existing():
    """Where the ziva container, running or stopped, keeps /data; None without one."""
    containers = output("docker", "compose", "ps", "-aq", "ziva").split()
    if not containers:
        return None
    mounts = json.loads(output("docker", "inspect", containers[0]))[0]["Mounts"]
    mount = next((mount for mount in mounts if mount["Destination"] == "/data"), None)
    if mount is None:
        return None
    if mount["Type"] == "volume":
        return "volume", mount["Name"]
    return "bind", os.path.realpath(mount["Source"])


def describe(place):
    kind, where = place
    return f"the folder {where}" if kind == "bind" else f"the Docker volume {where}"


def main():
    new, old = configured(), existing()
    if new[0] == "bind" and not os.path.isdir(new[1]):
        sys.exit(f"error: ziva's data folder {new[1]} doesn't exist; correct ZIVA_DATA in .env")
    if old and old != new:
        fix = f"set ZIVA_DATA={old[1]} in .env" if old[0] == "bind" else "remove ZIVA_DATA from .env"
        sys.exit(f"error: ziva keeps its data in {describe(old)}, but would now start on {describe(new)}.\n"
                 f"To keep its data, {fix}. To move it on purpose, run `mise run container:down` first.")


if __name__ == "__main__":
    main()
