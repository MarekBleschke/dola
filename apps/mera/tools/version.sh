#!/usr/bin/env bash
# Print the version stamped into the Go binary.
# An existing, non-empty MERA_VERSION wins; otherwise ask git, then fall back to dev.
set -euo pipefail
cd "$(dirname "$0")/.."
printf '%s\n' "${MERA_VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"
