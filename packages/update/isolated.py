"""Point an app's resolved compose.yaml at a disposable Compose project, for the
container tests. Nothing here reaches the app's real project or its volume."""

import json
import os
import subprocess


def compose_config(app):
    """The app's compose.yaml alone, as `docker compose config --format json` resolves
    it, with none of a developer's .env, override or <APP>_ variables."""
    environment = {key: value for key, value in os.environ.items()
                   if not key.startswith((f"{app.name.upper()}_", "COMPOSE_"))}
    result = subprocess.run(
        ["docker", "compose", "--env-file", os.devnull, "-f", "compose.yaml", "config", "--format", "json"],
        cwd=app.folder, env=environment, check=True, capture_output=True, text=True,
    )
    return json.loads(result.stdout)


def isolate(app, config, project):
    """Rewrite compose_config's result in place so the app's service runs the prebuilt
    image <project>-<app> on a random localhost port, with its own volume and network.
    Returns the service."""
    service = config["services"][app.name]
    service.pop("build", None)
    service["image"] = f"{project}-{app.name}"
    service["ports"] = [f"127.0.0.1::{port['target']}" for port in service["ports"]]
    config["volumes"]["data"]["name"] = f"{project}_data"
    # Without its resolved name the network is the test project's own, not <app>_default.
    config["networks"]["default"].pop("name", None)
    config.pop("name", None)
    return service


def bind_data(app, service, directory, filename):
    """Mount a host directory at /data, as compose.override.yaml does, running as
    this user with the database at /data/<filename>."""
    service["user"] = f"{os.getuid()}:{os.getgid()}"
    service["environment"][app.db_variable] = f"/data/{filename}"
    service["volumes"] = [{
        "type": "bind", "source": str(directory), "target": "/data", "bind": {"create_host_path": False},
    }]


def volume_data(app, service):
    """Mount the named data volume at /data again, as compose.yaml does."""
    service.pop("user", None)
    service["environment"][app.db_variable] = app.default_db
    service["volumes"] = [{"type": "volume", "source": "data", "target": "/data"}]
