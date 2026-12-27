#!/usr/bin/env bash
# Generate GitHub release notes or appcast notes from the bilingual changelogs.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tag=""
mode="github"
assets_dir=""
output=""
allow_unreleased=false

usage() {
  cat <<'EOF'
Usage: scripts/release-notes.sh --tag v<version> [options]

Options:
  --mode github|appcast   github: bilingual changelogs plus download tables;
                          appcast: bilingual changelogs only (default: github)
  --assets-dir <dir>      build/releases directory that holds the actual installers
  --output <file>         output file (default: build/<mode>-notes.md)
  --allow-unreleased      allow generating a preview while the changelog says Unreleased
EOF
}

fail() {
  echo "release-notes: $*" >&2
  exit 1
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --tag)
      tag="${2:-}"
      shift 2
      ;;
    --mode)
      mode="${2:-}"
      shift 2
      ;;
    --assets-dir)
      assets_dir="${2:-}"
      shift 2
      ;;
    --output)
      output="${2:-}"
      shift 2
      ;;
    --allow-unreleased)
      allow_unreleased=true
      shift
      ;;
    -h | --help)
      usage
      exit 0
      ;;
    *)
      fail "unknown argument: $1"
      ;;
  esac
done

[[ -n "$tag" ]] || {
  usage >&2
  exit 1
}

version="${tag#v}"
[[ "$version" =~ ^[0-9] ]] || fail "tag must start with v followed by a version: $tag"
tag="v${version}"

case "$mode" in
  github | appcast) ;;
  *) fail "unknown mode: $mode" ;;
esac

cd "$root"

repo="${GITHUB_REPOSITORY:-}"
if [[ -z "$repo" ]]; then
  repo="$(awk '/^release:/{release=1; next} release && /^[[:space:]]+github:/{print $2; exit}' cmd/ecopaste/nsgo.yaml)"
fi
[[ -n "$repo" ]] || fail "cannot resolve the GitHub repository from cmd/ecopaste/nsgo.yaml"

slug="$(awk '/^name:/{print $2; exit}' cmd/ecopaste/nsgo.yaml | tr '[:upper:]' '[:lower:]')"
[[ -n "$slug" ]] || fail "cannot resolve the application slug from cmd/ecopaste/nsgo.yaml"

changelog_version="$version"
if ! grep -qE "^##[[:space:]]+\\[?${version}\\]?" CHANGELOG.md &&
  grep -qE "^##[[:space:]]+\\[?Unreleased\\]?" CHANGELOG.md; then
  [[ "$allow_unreleased" == true ]] || fail \
    "${version} is still under the Unreleased heading; rename it to the release version and date in both changelogs before publishing"
  changelog_version="Unreleased"
fi

extract_section() {
  local file="$1"

  awk -v version="$changelog_version" '
  function is_target_heading(line) {
    return line ~ "^##[[:space:]]+\\[?" version "\\]?"
  }

  /^##[[:space:]]+/ {
    if (capture) {
      exit
    }

    if (is_target_heading($0)) {
      capture = 1
      next
    }
  }

  capture {
    print
  }
  ' "$file" | sed '/./,$!d'
}

[[ -f CHANGELOG.md ]] || fail "CHANGELOG.md is missing"
[[ -f CHANGELOG.zh-CN.md ]] || fail "CHANGELOG.zh-CN.md is missing"

en_notes="$(mktemp)"
zh_notes="$(mktemp)"
trap 'rm -f "$en_notes" "$zh_notes"' EXIT

extract_section CHANGELOG.md >"$en_notes"
extract_section CHANGELOG.zh-CN.md >"$zh_notes"

[[ -s "$en_notes" ]] || fail "CHANGELOG.md does not contain a release section for ${changelog_version}"
[[ -s "$zh_notes" ]] || fail "CHANGELOG.zh-CN.md does not contain a release section for ${changelog_version}"

en_heading="$(grep -m1 -E "^##[[:space:]]+\\[?${changelog_version}\\]?" CHANGELOG.md || true)"
zh_heading="$(grep -m1 -E "^##[[:space:]]+\\[?${changelog_version}\\]?" CHANGELOG.zh-CN.md || true)"
if [[ "$en_heading" == *"[Unreleased]"* || "$zh_heading" == *"[Unreleased]"* ]]; then
  [[ "$allow_unreleased" == true ]] || fail \
    "${changelog_version} is still marked as unreleased; set the release date in both changelogs before publishing"
fi

go run ./scripts/changelog --version "$changelog_version" >/dev/null

download_table() {
  local language="$1"
  local title
  local header_os
  local header_download

  if [[ "$language" == "zh" ]]; then
    title="根据你的操作系统下载："
    header_os="操作系统"
    header_download="下载"
  else
    title="Download based on your OS:"
    header_os="OS"
    header_download="Download"
  fi

  [[ -n "$assets_dir" ]] || fail "--assets-dir is required for --mode github"
  [[ -d "$assets_dir" ]] || fail "assets directory does not exist: $assets_dir"

  local mac_badges=""
  local windows_badges=""
  local linux_badges=""
  local asset base rest arch arch_label badge

  for asset in "$assets_dir"/*.dmg; do
    [[ -f "$asset" ]] || continue
    base="$(basename "$asset")"
    [[ "$base" == "${slug}-${version}-"* ]] || continue

    rest="${base#${slug}-${version}-}"
    rest="${rest%.dmg}"
    [[ "$rest" == *-* ]] || continue
    arch="${rest#*-}"

    case "$arch" in
      arm64) arch_label="Apple Silicon" ;;
      amd64 | x64) arch_label="Intel" ;;
      *) arch_label="$arch" ;;
    esac

    badge="https://img.shields.io/badge/DMG-${arch_label// /%20}-000000?logo=apple&logoColor=white"
    mac_badges="${mac_badges}${mac_badges:+<br>}[![DMG ${arch_label}](${badge})](https://github.com/${repo}/releases/download/${tag}/${base})"
  done

  # Simple Icons no longer ships the Windows logo, so embed the same white SVG used in the README.
  local windows_logo="data:image/svg%2Bxml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCAyNCAyNCI%2BPHBhdGggZmlsbD0iI2ZmZiIgZD0iTTAgMy40NDlMOS43NSAyLjF2OS40NTFIMG0xMC45NDktOS42MDJMMjQgMHYxMS40SDEwLjk0OU0wIDEyLjZoOS43NXY5LjQ1MUwwIDIwLjY5OU0xMC45NDkgMTIuNkgyNFYyNGwtMTIuOS0xLjgwMSIvPjwvc3ZnPg=="

  # Keep the common x64 build before the ARM64 build in the table.
  local windows_arch
  for windows_arch in x64 amd64 arm64; do
    base="${slug}-${version}-windows-${windows_arch}-setup.exe"
    asset="$assets_dir/$base"
    [[ -f "$asset" ]] || continue
    case "$windows_arch" in
      x64 | amd64) arch_label="x64" ;;
      arm64) arch_label="ARM64" ;;
    esac
    badge="https://img.shields.io/badge/Setup-${arch_label}-0078D6?logo=${windows_logo}"
    windows_badges="${windows_badges}${windows_badges:+<br>}[![Windows ${arch_label} Setup](${badge})](https://github.com/${repo}/releases/download/${tag}/${base})"
  done

  local linux_arch
  for linux_arch in x64 arm64; do
    case "$linux_arch" in
      x64) arch_label="x64" ;;
      arm64) arch_label="ARM64" ;;
    esac
    for entry in \
      "AppImage:${slug}-${version}-linux-${linux_arch}.AppImage:AppImage-${arch_label}-E95420?logo=appimage&logoColor=white" \
      "DEB:${slug}-${version}-linux-${linux_arch}.deb:DEB-${arch_label}-A81D33?logo=debian&logoColor=white" \
      "Arch:${slug}-${version}-linux-${linux_arch}.pkg.tar.gz:Arch-${arch_label}-1793D1?logo=archlinux&logoColor=white"; do
      IFS=: read -r kind base badge <<<"$entry"
      [[ -f "$assets_dir/$base" ]] || continue
      linux_badges="${linux_badges}${linux_badges:+<br>}[![Linux ${arch_label} ${kind}](https://img.shields.io/badge/${badge})](https://github.com/${repo}/releases/download/${tag}/${base})"
    done
  done

  [[ -n "$mac_badges" || -n "$windows_badges" || -n "$linux_badges" ]] || fail \
    "no ${slug}-${version}-* installer found in $assets_dir"

  printf '%s\n\n' "$title"
  printf '| %s | %s |\n' "$header_os" "$header_download"
  printf '| --- | --- |\n'

  if [[ -n "$mac_badges" ]]; then
    local homebrew_badge="[![Homebrew](https://img.shields.io/badge/Homebrew-Install-FBB040?logo=homebrew&logoColor=white)](https://github.com/ayangweb/Homebrew-EcoPaste)"
    printf '| macOS 13+ | %s<br>%s |\n' "$mac_badges" "$homebrew_badge"
  fi
  if [[ -n "$windows_badges" ]]; then
    local scoop_logo="data:image/svg%2Bxml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCAyNCAyNCI%2BPHBhdGggZmlsbD0iI2ZmZiIgZD0iTTUgMTNoMTRjMCAzLjgtMi40IDYuMS03IDYuMVM1IDE2LjggNSAxM1ptNC4zIDYuNmg1LjR2MS40SDkuM1oiLz48Y2lyY2xlIGN4PSI4LjUiIGN5PSIxMC40IiByPSIyLjgiIGZpbGw9IiNmZmYiLz48Y2lyY2xlIGN4PSIxMiIgY3k9IjgiIHI9IjMiIGZpbGw9IiNmZmYiLz48Y2lyY2xlIGN4PSIxNS41IiBjeT0iMTAuNCIgcj0iMi44IiBmaWxsPSIjZmZmIi8%2BPHBhdGggZmlsbD0iI2ZmZiIgZD0iTTYuMiAyLjEgNy45IDIuOCA1LjggNy42IDQuMSA2LjlabTkuNy4zIDEuOC0uNCAxLjggNS0xLjguNVoiLz48L3N2Zz4="
    local scoop_badge="[![Scoop](https://img.shields.io/badge/Scoop-Install-26B0D7?logo=${scoop_logo})](https://github.com/ayangweb/Scoop-EcoPaste)"
    printf '| Windows 10+ | %s<br>%s |\n' "$windows_badges" "$scoop_badge"
  fi
  if [[ -n "$linux_badges" ]]; then
    printf '| Linux<br>Ubuntu 24.04+<br>GTK 4.14+ | %s |\n' "$linux_badges"
  fi
}

if [[ -z "$output" ]]; then
  output="$root/build/${mode}-notes.md"
fi
mkdir -p "$(dirname "$output")"

{
  cat "$en_notes"

  if [[ "$mode" == "github" ]]; then
    printf '\n\n'
    download_table en
  fi

  if [[ "$mode" == "appcast" ]]; then
    printf '\n\n---\n\n'
  else
    printf '\n\n<hr>\n\n'
  fi

  cat "$zh_notes"

  if [[ "$mode" == "github" ]]; then
    printf '\n\n'
    download_table zh
  fi
} >"$output"

echo "Wrote ${output} for ${tag} (${mode})"
