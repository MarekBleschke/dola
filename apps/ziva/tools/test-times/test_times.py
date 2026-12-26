#!/usr/bin/env python3
"""Time each test suite and name its slowest tests, so that a slow suite can be
traced to the tests and files that make it slow.

    python3 tools/test-times/test_times.py [go] [web] [e2e] [--top N]

With no suite named it runs all three. e2e needs a fresh bin/ziva (mise run build).
Reports are kept in .test-times/ for a closer look.
"""

import argparse
import collections
import json
import os
from pathlib import Path
import subprocess
import sys
import time


ROOT = Path(__file__).resolve().parents[2]
WEB = ROOT / "web"
OUT = ROOT / ".test-times"
SUITES = ("go", "web", "e2e")


def run(command, cwd, env=None, stdout=None):
    started = time.monotonic()
    result = subprocess.run(command, cwd=cwd, env={**os.environ, **(env or {})}, stdout=stdout, stderr=subprocess.STDOUT if stdout else None)
    return time.monotonic() - started, result.returncode


def go(top):
    report = OUT / "go.json"
    with report.open("w") as out:
        wall, code = run(["go", "test", "-json", "-count=1", "./..."], ROOT, stdout=out)
    packages, tests = {}, []
    for line in report.open():
        try:
            event = json.loads(line)
        except json.JSONDecodeError:
            continue
        if event.get("Action") not in ("pass", "fail") or "Elapsed" not in event:
            continue
        package = event["Package"].split("/ziva/")[-1]
        if "Test" not in event:
            packages[package] = event["Elapsed"]
        elif "/" not in event["Test"]:
            tests.append((event["Elapsed"], f"{package} {event['Test']}"))
    return wall, code, len(tests), sum(t for t, _ in tests), packages, tests


def web(top):
    report = OUT / "vitest.json"
    wall, code = run(["npx", "vitest", "run", "--reporter=dot", "--reporter=json", f"--outputFile.json={report}"], WEB)
    data = json.loads(report.read_text())
    files, tests = {}, []
    for file in data["testResults"]:
        name = file["name"].split("/web/")[-1]
        files[name] = (file["endTime"] - file["startTime"]) / 1000
        for test in file["assertionResults"]:
            tests.append(((test.get("duration") or 0) / 1000, f"{name} {test['fullName']}"))
    return wall, code, len(tests), sum(t for t, _ in tests), files, tests


def e2e(top):
    report = OUT / "e2e.json"
    wall, code = run(["npx", "playwright", "test", "--reporter=dot,json"], WEB, env={"PLAYWRIGHT_JSON_OUTPUT_NAME": str(report)})
    data = json.loads(report.read_text())
    files, tests = collections.Counter(), []

    def walk(suite, file=None):
        file = suite.get("file", file)
        for spec in suite.get("specs", []):
            for test in spec["tests"]:
                for result in test["results"]:
                    seconds = result["duration"] / 1000
                    files[file] += seconds
                    tests.append((seconds, f"{file}:{spec['line']} {spec['title']}"))
        for child in suite.get("suites", []):
            walk(child, file)

    for suite in data["suites"]:
        walk(suite)
    return wall, code, len(tests), sum(t for t, _ in tests), files, tests


def print_report(name, wall, code, count, total, groups, tests, top):
    status = "ok" if code == 0 else f"FAILED ({code})"
    print(f"\n== {name}: {wall:.1f}s wall, {count} tests, {total:.1f}s summed test time, {status}")
    print(f"   slowest {'packages' if name == 'go' else 'files'} (summed time):")
    for group, seconds in sorted(groups.items(), key=lambda item: -item[1])[:top]:
        print(f"   {seconds:7.2f}s  {group}")
    print("   slowest tests:")
    for seconds, test in sorted(tests, reverse=True)[:top]:
        print(f"   {seconds:7.2f}s  {test[:140]}")


def main():
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    parser.add_argument("suites", nargs="*", choices=SUITES, help="suites to time (default: all)")
    parser.add_argument("--top", type=int, default=10, help="how many slow files and tests to show (default: 10)")
    args = parser.parse_args()
    OUT.mkdir(exist_ok=True)
    runners = {"go": go, "web": web, "e2e": e2e}
    totals, failed = [], False
    for name in args.suites or SUITES:
        print(f"Running {name}…", file=sys.stderr)
        wall, code, *rest = runners[name](args.top)
        print_report(name, wall, code, *rest, args.top)
        totals.append((name, wall))
        failed |= code != 0
    print("\n== wall time: " + ", ".join(f"{name} {wall:.1f}s" for name, wall in totals) + f", total {sum(w for _, w in totals):.1f}s")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
