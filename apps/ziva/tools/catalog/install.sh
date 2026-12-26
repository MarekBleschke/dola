#!/usr/bin/env bash
# Copy a built Catalog into ziva's data, wherever that is: install.sh [<catalog.sqlite>]
#
# It asks the ziva container for its /data, so a Docker volume and a host folder both work.
# The copy gets a temporary name and is then renamed, so ziva never reads half a file and
# notices the new one on its next search. Nothing is built, stopped or restarted, so this is
# safe from a worktree. COMPOSE_PROJECT_NAME names another ziva than the live one.
set -euo pipefail

catalog="${1:-${XDG_DATA_HOME:-$HOME/.local/share}/ziva/catalog/catalog.sqlite}"
project="${COMPOSE_PROJECT_NAME:-ziva}"

if [[ ! -f "$catalog" ]]; then
  echo "error: $catalog not found; run \`mise run catalog:build\` first" >&2
  exit 1
fi
container="$(docker ps -aq --filter "label=com.docker.compose.project=$project" \
  --filter label=com.docker.compose.service=ziva --filter label=com.docker.compose.oneoff=False | head -n 1)"
if [[ -z "$container" ]]; then
  echo "error: no ziva container in the Compose project $project; run \`mise run container:up\` first" >&2
  exit 1
fi
place="$(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/data"}}{{if eq .Type "volume"}}volume {{.Name}}{{else}}{{.Source}}{{end}}{{end}}{{end}}' "$container")"
if [[ -z "$place" ]]; then
  echo "error: the ziva container has nothing mounted at /data" >&2
  exit 1
fi

dir="$(cd "$(dirname "$catalog")" && pwd)"
docker run --rm --volumes-from "$container" -v "$dir":/src:ro alpine sh -euc '
  trap "rm -f /data/catalog.sqlite.tmp" EXIT
  cp "/src/$1" /data/catalog.sqlite.tmp
  chown "$(stat -c %u:%g /data)" /data/catalog.sqlite.tmp
  mv /data/catalog.sqlite.tmp /data/catalog.sqlite
' sh "$(basename "$catalog")"
echo "installed $catalog in $place"
