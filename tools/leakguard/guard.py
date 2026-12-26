"""Stop private data from reaching the public repository.

`guard.py scan` checks every tracked file. `guard.py hook` is a Claude Code
PreToolUse hook: it checks what a git commit, git push or gh command is about to
publish, and blocks the command on a finding.

The patterns below only know the shape of private data. Words that are private
themselves (names, banks, places, hostnames) go one per line in a file outside
the repository: $LEAKGUARD_TERMS, or ~/.config/dola/private-terms.txt.
"""

import json
import os
import re
import shlex
import subprocess
import sys
from pathlib import Path

RULES = {
    "access token": r"\b(gh[opsu]_[A-Za-z0-9]{30,}|github_pat_\w{40,}|sk-ant-[\w-]{20,}|AKIA[0-9A-Z]{16}|tskey-[\w-]{20,})",
    "private key": r"-----BEGIN [A-Z ]*PRIVATE KEY-----",
    # /home/u is the made-up home of the XDG tests.
    "home folder path": r"(?<![\w.])/(home|Users)/(?!u\b)[A-Za-z][\w.-]*",
    # tailnet.ts.net and example.ts.net are the made-up tailnets.
    "tailnet hostname": r"\b[a-z0-9-]+\.(?!tailnet\.|example\.)[a-z0-9-]+\.ts\.net\b",
    "private network address": r"\b(192\.168|100\.(6[4-9]|[7-9]\d|1[01]\d|12[0-7]))\.\d{1,3}\.\d{1,3}\b",
}

# Only where a command starts, so that a text that mentions one is left alone.
PUBLISHES = re.compile(r"(?:^|[;&|(\n])\s*(?:\w+=\S*\s+)*"
                       r"(?:git\b[^\n;&|]*?\s(commit|push|tag)\b|gh\s+(issue|pr|release|gist|api|repo)\b)")


def private_terms():
    path = Path(os.environ.get("LEAKGUARD_TERMS") or Path.home() / ".config/dola/private-terms.txt")
    if not path.exists():
        return []
    lines = (line.strip() for line in path.read_text().splitlines())
    return [line for line in lines if line and not line.startswith("#")]


def findings(text, where, terms):
    """One message per finding. Never quotes a private word back."""
    found = []
    for number, line in enumerate(text.splitlines(), 1):
        for name, pattern in RULES.items():
            if match := re.search(pattern, line):
                found.append(f"{where}:{number}: {name}: {match[0][:60]}")
        for index, term in enumerate(terms, 1):
            if re.search(rf"(?<!\w){re.escape(term)}(?!\w)", line, re.IGNORECASE):
                found.append(f"{where}:{number}: private word number {index} of your list")
    return found


def git(folder, *args):
    return subprocess.run(["git", "-C", folder, *args], capture_output=True, text=True, errors="replace", check=True).stdout


def added(patch):
    """A patch without the lines it removes."""
    return "\n".join(line for line in patch.splitlines() if not line.startswith("-"))


def outgoing(command, folder):
    """The (where, text) pairs that a command would publish."""
    # Where a command runs, and which file it reads, is not published.
    spoken = re.sub(r"(\bcd|\s-C|--body-file|--notes-file|--file)[ =]+\S+", r"\1", command)
    yield "command", spoken
    try:
        words = shlex.split(command)
    except ValueError:
        words = command.split()
    for flag, value in zip(words, words[1:]):
        if flag in ("--body-file", "--notes-file", "--file", "-F"):
            path = Path(folder, value.split("=@")[-1].removeprefix("@")).expanduser()
            if path.is_file():
                yield path.name, path.read_text(errors="replace")
    if "-C" in words[:-1] and "git" in words:
        folder = os.path.join(folder, words[words.index("-C") + 1])
    verbs = {match[1] for match in PUBLISHES.finditer(command)}
    if "commit" in verbs:
        # `git add x && git commit` has not staged x yet, so look at every change.
        yield "changes", added(git(folder, "diff", "HEAD", "--unified=0"))
        for name in git(folder, "ls-files", "--others", "--exclude-standard").splitlines():
            path = Path(folder, name)
            if path.is_file() and re.search(r"\bgit\b[^\n;&|]*?\sadd\b", command):
                yield name, path.read_text(errors="replace")
    if "push" in verbs:
        # A push can name a commit that no branch or tag holds.
        named = [source for word in words if (source := word.split(":")[0].lstrip("+")) and source[0] != "-"
                 and not subprocess.run(["git", "-C", folder, "rev-parse", "-q", "--verify", source + "^{commit}"],
                                        capture_output=True).returncode]
        yield "commits", added(git(folder, "log", "HEAD", *named, "--branches", "--tags", "--not", "--remotes",
                                   "--patch", "--unified=0", "--format=%B"))


def hook(event):
    command = event.get("tool_input", {}).get("command", "")
    if not PUBLISHES.search(command):
        return 0
    terms = private_terms()
    found = []
    for where, text in outgoing(command, event.get("cwd") or "."):
        found += findings(text, where, terms)
    if not found:
        return 0
    print("Blocked: this command would publish private data to a public repository.", *found[:20],
          "Replace it with made-up data. See 'This repository is public' in AGENTS.md.", sep="\n", file=sys.stderr)
    return 2


def scan(folder="."):
    terms = private_terms()
    found = []
    for name in git(folder, "ls-files", "-z").split("\0"):
        path = Path(folder, name)
        if not name or not path.is_file():
            continue
        content = path.read_bytes()
        if b"\0" not in content:
            found += findings(content.decode(errors="replace"), name, terms)
    print(*found, f"{len(found)} findings", sep="\n")
    return 1 if found else 0


def main(argv):
    if argv == ["scan"]:
        return scan()
    if argv == ["hook"]:
        # A guard that fails must block, or a broken guard would pass everything.
        try:
            return hook(json.load(sys.stdin))
        except Exception as error:
            print(f"Blocked: the leak guard failed: {error}", file=sys.stderr)
            return 2
    print("usage: guard.py scan|hook", file=sys.stderr)
    return 64


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
