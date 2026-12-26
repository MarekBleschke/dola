#!/usr/bin/env bash
# Refuse to build an app's live image from a git worktree: refuse-in-worktree.sh <app>
#
# Every checkout uses the same Compose project, so a build in a worktree takes
# over the live app's image name. Docker then deletes the image the live app runs
# from, and container:update fails. Setting another project name avoids it.
set -euo pipefail
app="$1"
git_dir="$(git rev-parse --path-format=absolute --git-dir)"
common_dir="$(git rev-parse --path-format=absolute --git-common-dir)"
project="${COMPOSE_PROJECT_NAME:-$app}"
if [[ "$git_dir" != "$common_dir" && "$project" == "$app" ]]; then
  echo "This is a git worktree, and building here would replace the image of the live $app." >&2
  echo "Run this in the main checkout, or set another project name, such as COMPOSE_PROJECT_NAME=$app-check." >&2
  exit 1
fi
