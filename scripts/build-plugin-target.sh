#!/usr/bin/env bash
# Build one plugin target into <outdir>/<entry>.
# Usage: build-plugin-target.sh <plugin-id> <goos> <goarch> <cgo:0|1> <outdir>
set -euo pipefail
repo="$(cd "$(dirname "$0")/.." && pwd)"
cd "$repo"
exec go run ./scripts/pluginbuild build-target "$@"