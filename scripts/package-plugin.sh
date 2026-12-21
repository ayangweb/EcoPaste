#!/usr/bin/env bash
# Validate a staged local plugin directory and produce plugin-<id>-<version>.zip + .sha256.
# Usage: package-plugin.sh <plugin-id> <version> <stage-dir> <dist-dir> [goos/goarch]
set -euo pipefail
if [ "$#" -lt 4 ] || [ "$#" -gt 5 ]; then
  echo "usage: $0 <plugin-id> <version> <stage-dir> <dist-dir> [goos/goarch]" >&2
  exit 2
fi
id="$1"; version="$2"; stage="$3"; dist="$4"
platform="${5:-$(go env GOOS)/$(go env GOARCH)}"
repo="$(cd "$(dirname "$0")/.." && pwd)"
cp "$repo/plugins/$id/plugin.json" "$stage/plugin.json"
python3 - "$id" "$version" "$stage" "$platform" <<'PY'
import json, os, sys
id_, version, stage, platform = sys.argv[1:5]
manifest = json.load(open(os.path.join(stage, "plugin.json")))
if manifest.get("id") != id_:
    sys.exit(f"manifest id {manifest.get('id')!r} does not match {id_!r}")
if manifest.get("version") != version:
    sys.exit(f"manifest version {manifest.get('version')!r} does not match package version {version!r}")
entries = manifest.get("entry")
if isinstance(entries, str):
    rel = entries
elif isinstance(entries, dict):
    rel = entries.get(platform) or entries.get(platform.split("/", 1)[0]) or entries.get("default")
    if not rel:
        sys.exit(f"manifest declares no entry for {platform}")
else:
    sys.exit("manifest entry must be a path or a platform map")
if not rel or rel.startswith("/") or ".." in rel.split("/"):
    sys.exit(f"unsafe entry {rel!r}")
path = os.path.join(stage, rel)
if not os.path.isfile(path) or os.path.getsize(path) == 0:
    sys.exit(f"missing built entry for {platform}: {rel}")
print(f"validated local package entry for {platform}: {rel}")
PY
mkdir -p "$dist"
stage="$(cd "$stage" && pwd)"
dist="$(cd "$dist" && pwd)"
archive="plugin-$id-$version.zip"
rm -f "$dist/$archive" "$dist/$archive.sha256"
(cd "$stage" && zip -q -r -X "$dist/$archive" . -x '.*' -x '*/.*')
if command -v sha256sum >/dev/null 2>&1; then
  (cd "$dist" && sha256sum "$archive" > "$archive.sha256")
else
  (cd "$dist" && shasum -a 256 "$archive" > "$archive.sha256")
fi
echo "packaged $dist/$archive"
