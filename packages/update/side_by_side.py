"""Run an app's container tests at the same time, as each has Compose projects of its own
and mostly waits for Docker. Every argument is one command:

    python3 side_by_side.py "python3 first_test.py" "python3 second_test.py group"

Prints a command's output once it ends, and fails if any command does."""

from concurrent.futures import ThreadPoolExecutor, as_completed
import shlex
import subprocess
import sys
import time


def run(command):
    """Run one command to its end. Returns its exit status, output and seconds."""
    started = time.monotonic()
    result = subprocess.run(shlex.split(command), stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                            text=True, errors="replace", check=False)
    return result.returncode, result.stdout, time.monotonic() - started


def main(commands):
    """Run every command, whether or not another fails. Returns the exit status."""
    results = {}
    with ThreadPoolExecutor(max_workers=max(1, len(commands))) as pool:
        running = {pool.submit(run, command): command for command in commands}
        for done in as_completed(running):
            command = running[done]
            status, output, seconds = done.result()
            results[command] = status
            print(f"=== {command}\n{output}\n=== {command}: exit {status} after {seconds:.0f}s", flush=True)
    for command in commands:
        print(f"{'PASS' if results[command] == 0 else 'FAIL'}  {command}")
    return 0 if commands and not any(results.values()) else 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
