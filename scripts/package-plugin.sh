#!/usr/bin/env bash
# Validate a staged local plugin directory and produce plugin-<id>-<version>.zip + .sha256.
# Usage: package-plugin.sh <plugin-id> <version> <stage-dir> <dist-dir> [goos/goarch]
set -euo pipefail
repo="$(cd "$(dirname "$0")/.." && pwd)"
cd "$repo"
exec go run ./scripts/pluginbuild package "$@"