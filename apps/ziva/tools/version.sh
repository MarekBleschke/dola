#!/usr/bin/env bash
# Print the version stamped into the Go binary and the frontend bundle.
# An existing, non-empty ZIVA_VERSION wins; otherwise ask git, then fall back to dev.
set -euo pipefail
cd "$(dirname "$0")/.."
printf '%s\n' "${ZIVA_VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"
