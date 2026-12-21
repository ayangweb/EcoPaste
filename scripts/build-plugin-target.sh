#!/usr/bin/env bash
# Build one plugin target into <outdir>/bin/<goos>/<goarch>/<entry>.
# Usage: build-plugin-target.sh <plugin-id> <goos> <goarch> <cgo:0|1> <outdir>
set -euo pipefail
if [ "$#" -ne 5 ]; then
  echo "usage: $0 <plugin-id> <goos> <goarch> <cgo> <outdir>" >&2
  exit 2
fi
id="$1"; goos="$2"; goarch="$3"; cgo="$4"; outdir="$5"
repo="$(cd "$(dirname "$0")/.." && pwd)"
srcdir="$repo/plugins/$id"
test -f "$srcdir/plugin.json" || { echo "unknown plugin id: $id" >&2; exit 2; }
entry="$(python3 - "$srcdir/plugin.json" "$goos/$goarch" <<'PY'
import json, sys
manifest = json.load(open(sys.argv[1]))
entry = manifest.get("entry", "")
if isinstance(entry, dict):
    entry = entry.get(sys.argv[2], "")
if not entry or entry.startswith("/") or ".." in entry.split("/"):
    sys.exit(1)
print(entry)
PY
)" || { echo "plugin $id has no valid entry for $goos/$goarch" >&2; exit 1; }
mkdir -p "$outdir"
outdir="$(cd "$outdir" && pwd)"
target="$outdir/$entry"
mkdir -p "$(dirname "$target")"
if [ "$id" = "wechat-ime" ] && [ "$goos" = "darwin" ]; then
  if [ "$cgo" != "1" ]; then echo "wechat-ime requires cgo on darwin" >&2; exit 1; fi
  if command -v brew >/dev/null 2>&1; then
    openssl_prefix="$(brew --prefix openssl@4 2>/dev/null || brew --prefix openssl 2>/dev/null || true)"
    if [ -n "$openssl_prefix" ]; then
      export PKG_CONFIG_PATH="${PKG_CONFIG_PATH:-$openssl_prefix/lib/pkgconfig}"
    fi
  fi
fi
(cd "$srcdir" && CGO_ENABLED="$cgo" GOOS="$goos" GOARCH="$goarch" go build -trimpath -buildvcs=false -o "$target" .)
chmod +x "$target" 2>/dev/null || true
echo "built $id for $goos/$goarch -> $target"
