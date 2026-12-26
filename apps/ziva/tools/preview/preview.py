#!/usr/bin/env python3
"""Ziva's previews: what it passes to the shared tool. See docs/previews.md.
The daily cleanup job runs this file by its path, so moving it breaks installed jobs."""

import json
from pathlib import Path
import sys
import urllib.request

sys.path.insert(0, str(Path(__file__).resolve().parents[4] / "packages/preview"))
from previews import App, Previews  # noqa: E402


SEED_FILE = Path(__file__).with_name("seed.json")


def request(port, path, payload=None, method=None):
    data = None if payload is None else json.dumps(payload).encode()
    call = urllib.request.Request(
        f"http://127.0.0.1:{port}/api{path}", data=data, method=method,
        headers={"Content-Type": "application/json"},
    )
    with urllib.request.urlopen(call, timeout=10) as response:
        return json.loads(response.read() or "null")


def fill(port):
    seed = json.loads(SEED_FILE.read_text())
    recipes = {recipe["name"]: request(port, "/recipes", recipe)["id"] for recipe in seed["recipes"]}
    meal_types = [meal_type["id"] for meal_type in request(port, "/meal-types")]
    plan = request(port, "/plans", {"name": seed["plan"]["name"]})
    plan["days"] = [
        {
            "label": day["label"],
            "meals": [
                {"mealTypeId": meal_types[index % len(meal_types)], "recipeId": recipes[name], "servings": servings}
                for index, (name, servings) in enumerate(day["meals"])
            ],
        }
        for day in seed["plan"]["days"]
    ]
    request(port, f"/plans/{plan['id']}", plan, method="PUT")
    request(port, "/current-plan", {"planId": plan["id"]}, method="PUT")
    request(port, "/grocery-lists", {"name": seed["groceryList"], "planId": plan["id"]})


PREVIEWS = Previews(
    App("ziva"), ports=range(8601, 8606), fill=fill,
    live_by_default=True, live_settings={"ZIVA_LOCALE": "C"},
)

if __name__ == "__main__":
    sys.exit(PREVIEWS.main())
