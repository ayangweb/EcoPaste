#!/usr/bin/env python3
"""Measure both architecture packages from one NSGo macOS build output."""

from __future__ import annotations

import argparse
import json
import os
import plistlib
import stat
from pathlib import Path

ARCHITECTURES = ("arm64", "x64")
METRICS = ("executable", "bundle", "sparkle", "resources", "dmg")
SCHEMA_VERSION = 1
MIB = 1024 * 1024


def single_match(root: Path, pattern: str, description: str) -> Path:
    matches = sorted(root.glob(pattern))
    if len(matches) != 1:
        raise ValueError(
            f"expected one {description} matching {root / pattern}, found {len(matches)}"
        )
    return matches[0]


def regular_files(root: Path) -> list[tuple[Path, int]]:
    def fail(error: OSError) -> None:
        raise error

    files = []
    for directory, _, names in os.walk(root, followlinks=False, onerror=fail):
        for name in names:
            path = Path(directory) / name
            metadata = path.lstat()
            if stat.S_ISREG(metadata.st_mode):
                files.append((path, metadata.st_size))
    return files


def measure_package(root: Path, architecture: str) -> dict:
    app = single_match(root, f"*-macos_{architecture}/*.app", f"{architecture} app")
    dmg = single_match(
        root, f"releases/*-macos-{architecture}.dmg", f"{architecture} DMG"
    )
    contents = app / "Contents"
    resources = contents / "Resources"
    # NSGo v0.7.0 removes Sparkle; keep the metric at 0 so reports and
    # baselines from Sparkle-based releases remain comparable.
    sparkle = contents / "Frameworks" / "Sparkle.framework"
    for directory in (app, resources):
        if not directory.is_dir() or directory.is_symlink():
            raise ValueError(f"missing regular bundle directory: {directory}")
    if sparkle.is_symlink() or (sparkle.exists() and not sparkle.is_dir()):
        raise ValueError(f"invalid Sparkle framework directory: {sparkle}")
    with (contents / "Info.plist").open("rb") as source:
        executable_name = plistlib.load(source).get("CFBundleExecutable")
    if (
        not isinstance(executable_name, str)
        or not executable_name
        or Path(executable_name).name != executable_name
    ):
        raise ValueError(f"invalid CFBundleExecutable in {contents / 'Info.plist'}")
    executable = contents / "MacOS" / executable_name
    for path in (executable, dmg):
        if not stat.S_ISREG(path.lstat().st_mode):
            raise ValueError(f"expected a regular package file: {path}")

    files = regular_files(app)
    return {
        "app": str(app.relative_to(root)),
        "dmg": str(dmg.relative_to(root)),
        "executable_bytes": executable.stat().st_size,
        "bundle_bytes": sum(size for _, size in files),
        "sparkle_bytes": (
            sum(size for path, size in files if path.is_relative_to(sparkle))
            if sparkle.is_dir()
            else 0
        ),
        "resources_bytes": sum(size for path, size in files if path.is_relative_to(resources)),
        "dmg_bytes": dmg.stat().st_size,
        "regular_file_count": len(files),
        "largest_files": [
            {"path": str(path.relative_to(app)), "bytes": size}
            for path, size in sorted(files, key=lambda item: (-item[1], str(item[0])))[:10]
        ],
    }


def read_baseline(path: Path) -> dict:
    baseline = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(baseline, dict) or baseline.get("schema_version") != SCHEMA_VERSION:
        raise ValueError(f"unsupported package measurement format in {path}")
    packages = baseline.get("packages")
    if not isinstance(packages, dict):
        raise ValueError(f"missing baseline packages in {path}")
    for architecture in ARCHITECTURES:
        package = packages.get(architecture)
        if not isinstance(package, dict):
            raise ValueError(f"missing baseline {architecture} package in {path}")
        for metric in METRICS:
            key = f"{metric}_bytes"
            value = package.get(key)
            if type(value) is not int or value < 0:
                raise ValueError(f"invalid baseline {architecture}.{key} in {path}")
    return baseline


def print_table(report: dict, baseline: dict | None) -> None:
    rows = [["Architecture", *(f"{'DMG' if metric == 'dmg' else metric.title()} MiB" for metric in METRICS)]]
    for architecture in ARCHITECTURES:
        package = report["packages"][architecture]
        row = [architecture]
        for metric in METRICS:
            key = f"{metric}_bytes"
            value = package[key]
            cell = f"{value / MIB:.3f}"
            if baseline:
                before = baseline["packages"][architecture][key]
                delta = value - before
                percent = f", {delta / before:+.1%}" if before else ""
                cell += f" ({delta / MIB:+.3f}{percent})"
            row.append(cell)
        rows.append(row)
    widths = [max(len(row[index]) for row in rows) for index in range(len(rows[0]))]
    for row in rows:
        print("  ".join(cell.ljust(width) for cell, width in zip(row, widths)).rstrip())
    print("Logical regular-file bytes; symlink duplicates excluded. 1 MiB = 1,048,576 bytes.")
    if baseline:
        print("Parentheses: change in MiB and percent versus baseline.")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root", type=Path, help="NSGo output directory containing both macOS apps and releases/")
    parser.add_argument("--output", type=Path, help="write exact byte measurements to JSON")
    parser.add_argument("--baseline", type=Path, help="compare with an earlier measurement JSON")
    args = parser.parse_args()
    try:
        root = args.root.resolve()
        if not root.is_dir():
            raise ValueError(f"missing NSGo build output directory: {root}")
        baseline = read_baseline(args.baseline) if args.baseline else None
        report = {
            "schema_version": SCHEMA_VERSION,
            "root": str(root),
            "measurement": "logical regular-file bytes; symlinks excluded",
            "packages": {
                architecture: measure_package(root, architecture)
                for architecture in ARCHITECTURES
            },
        }
        if baseline:
            report["baseline"] = str(args.baseline.resolve())
            report["delta_bytes"] = {
                architecture: {
                    f"{metric}_bytes": report["packages"][architecture][f"{metric}_bytes"]
                    - baseline["packages"][architecture][f"{metric}_bytes"]
                    for metric in METRICS
                }
                for architecture in ARCHITECTURES
            }
        if args.output:
            args.output.parent.mkdir(parents=True, exist_ok=True)
            args.output.write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
        print_table(report, baseline)
    except (OSError, ValueError, plistlib.InvalidFileException) as error:
        parser.exit(1, f"error: {error}\n")


if __name__ == "__main__":
    main()
