#!/usr/bin/env bash
# Print changelog attribution suffixes resolved from Git and GitHub metadata.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

usage() {
  cat <<'EOF'
Usage: scripts/changelog-attribution.sh <commit>...

Print the changelog attribution suffix for each commit from Git and GitHub
metadata. Requires an authenticated gh CLI.
EOF
}

if [[ $# -eq 0 ]]; then
  usage >&2
  exit 1
fi
if [[ "$1" == "-h" || "$1" == "--help" ]]; then
  usage
  exit 0
fi

repo="${GITHUB_REPOSITORY:-}"
if [[ -z "$repo" ]]; then
  repo="$(awk '/^release:/{release=1; next} release && /^[[:space:]]+github:/{print $2; exit}' cmd/ecopaste/nsgo.yaml)"
fi
[[ -n "$repo" ]] || {
  echo "changelog-attribution: cannot resolve the GitHub repository from cmd/ecopaste/nsgo.yaml" >&2
  exit 1
}
command -v gh >/dev/null 2>&1 || {
  echo "changelog-attribution: gh CLI is required" >&2
  exit 1
}

for ref in "$@"; do
  full="$(git rev-parse --verify "${ref}^{commit}")"
  short="$(git rev-parse --short=7 "$full")"
  author="$(gh api "repos/$repo/commits/$full" --jq '.author.login // empty')"
  pr="$(gh api "repos/$repo/commits/$full/pulls" --jq '.[0].number // empty')"

  suffix=""
  if [[ -n "$author" ]]; then
    suffix+=" - by @${author}"
  fi
  if [[ -n "$pr" ]]; then
    suffix+=" in https://github.com/${repo}/pull/${pr}"
  fi
  suffix+=" ([${short}](https://github.com/${repo}/commit/${full}))"
  printf '%s\n' "$suffix"
done