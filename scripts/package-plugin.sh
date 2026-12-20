#!/usr/bin/env bash
# Validate a staged plugin directory and produce plugin-<id>-<version>.zip + .sha256.
# Usage: package-plugin.sh <plugin-id> <version> <stage-dir> <dist-dir>
set -euo pipefail
if [ "$#" -ne 4 ]; then
  echo "usage: $0 <plugin-id> <version> <stage-dir> <dist-dir>" >&2
  exit 2
fi
id="$1"; version="$2"; stage="$3"; dist="$4"
repo="$(cd "$(dirname "$0")/.." && pwd)"
cp "$repo/plugins/$id/plugin.json" "$stage/plugin.json"
python3 - "$id" "$version" "$stage" <<'PY'
import json, os, sys
id_, version, stage = sys.argv[1:4]
manifest = json.load(open(os.path.join(stage, "plugin.json")))
if manifest.get("id") != id_:
    sys.exit(f"manifest id {manifest.get('id')!r} does not match {id_!r}")
if manifest.get("version") != version:
    sys.exit(f"manifest version {manifest.get('version')!r} does not match tag version {version!r}")
entries = manifest.get("entry")
if isinstance(entries, str):
    entries = {"default": entries}
if not isinstance(entries, dict) or not entries:
    sys.exit("manifest entry must declare at least one platform")
for platform, rel in entries.items():
    if not rel or rel.startswith("/") or ".." in rel.split("/"):
        sys.exit(f"unsafe entry {rel!r} for {platform}")
    path = os.path.join(stage, rel)
    if not os.path.isfile(path) or os.path.getsize(path) == 0:
        sys.exit(f"missing built entry for {platform}: {rel}")
print(f"validated {len(entries)} platform entries")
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
