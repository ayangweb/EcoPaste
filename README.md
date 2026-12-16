<div align="center">
  <img src="https://socialify.git.ci/ayangweb/EcoPaste/image?font=Inter&forks=1&issues=1&language=1&logo=https%3A%2F%2Fgithub.com%2Fayangweb%2FEcoPaste%2Fblob%2Fmaster%2Fcmd%2Fecopaste%2Fassets%2FIcon.png%3Fraw%3Dtrue&name=1&owner=1&pulls=1&stargazers=1&theme=Auto" alt="EcoPaste" />
</div>

<div align="center">

**A local-first clipboard manager for macOS, built natively with Go, NSGo and AppKit.**

English | [简体中文](./README.zh-CN.md)

<br />

<a href="https://github.com/ayangweb/EcoPaste/releases"><img alt="Latest release" src="https://img.shields.io/github/v/release/ayangweb/EcoPaste?style=flat-square&color=2F6FEB&label=Version" /></a>
<img alt="macOS 13+" src="https://img.shields.io/badge/macOS-13%2B-000000?style=flat-square&logo=apple&logoColor=white" />
<img alt="License Apache 2.0" src="https://img.shields.io/badge/License-Apache%202.0-D22128?style=flat-square" />

</div>

## About

EcoPaste lives in the menu bar and remembers what you copy — text, images, files and folders. Press `⌥C`, search, preview with Space, and paste back with Return. Everything stays on your Mac in a local SQLite database: no account, no sync and no telemetry.

## Features

- **Capture** — plain and rich text, images, files and folders from any app; duplicate copies collapse into one entry, and capture can be paused from the menu bar.
- **Find** — full-text search for Chinese words and short queries, built-in categories, custom groups, favorites, pins and notes.
- **Reuse** — Return pastes into the frontmost app, `⌘1`–`⌘0` paste from the top ten, and entries can be copied, dragged out, revealed in Finder or saved to disk.
- **Preview** — Space opens a native preview popover for rich text, images and files while arrow keys keep navigating.
- **Privacy** — private keys, tokens and passwords can be skipped or masked; per-app rules control capture, and macOS password managers are blocked by default.
- **Cleanup** — old entries are removed by age, count or storage limit, always protecting favorites and pinned entries.
- **Settings** — theme, language, copy and paste sound effects, custom data folder, launch at login, global shortcuts and automatic Sparkle updates.
- **Backup** — `.ecopastebak` backups as plain ZIP or password-protected, restored by merge or overwrite.

## Requirements

- macOS 13 Ventura or later.
- Apple Silicon or Intel Mac.
- Accessibility permission to paste into other apps.
- Full Disk Access only if you want to preview image files that live on disk.

## Install

1. Download the DMG for your architecture from [Releases](https://github.com/ayangweb/EcoPaste/releases).
2. Drag EcoPaste into `Applications` and launch it — it runs in the menu bar.
3. On the first paste, macOS asks for Accessibility access. Enable EcoPaste under System Settings → Privacy & Security → Accessibility.

Release builds are ad-hoc signed and not notarized. If macOS blocks the first launch, allow it under System Settings → Privacy & Security → Open Anyway.

Upgrading from 1.x? History (including groups), settings and app exclusions are imported automatically on first launch. Old `.ecopastebak` backups and saved window state are not imported.

## Default shortcuts

| Shortcut | Action |
| --- | --- |
| `⌥C` (Alt+C) | Open or hide the clipboard panel |
| `⌥X` (Alt+X) | Open preferences |
| `↑` / `↓`, Page Up/Down, Home/End | Move through history |
| Return / `⌘V` | Paste the selected entry |
| `⌘1`–`⌘0` | Paste one of the first ten visible entries |
| Space | Preview the selected entry |
| `⌘C` / `⌥⌘C` | Copy / copy as plain text |
| `⌘O` | Open link or mail address, or reveal in Finder |
| `⌘D` / `⌘T` | Favorite / pin |
| `⌘M` | Edit note |
| `⌘N` | Create a group |
| `⌘P` | Pin the panel |
| `⌘F` | Focus search |
| `⌘K` | Shortcut reference |
| `⌫` | Delete the selected entry |
| Esc | Close the panel or preview |

Both global shortcuts can be re-recorded in Settings.

## Data on disk

```text
~/Library/Application Support/com.ayangweb.eco-paste/
└── prod/                  # Data folder
    ├── db/                # SQLite database
    ├── resources/         # Image, app icon and file icon cache
    ├── config/
    │   └── settings.json  # Preferences
    ├── state/             # Panel and window state
    └── logs/              # Logs
```

You can move the data folder in Settings → Data.

## Contributing

Found a bug or have an idea? Open an [issue](https://github.com/ayangweb/EcoPaste/issues). For security vulnerabilities, use GitHub's private security advisory instead of a public issue.

Want to build from source or send a pull request? Read [CONTRIBUTING.md](./CONTRIBUTING.md) — it covers the toolchain, project layout, checks and commit workflow.

## License

[Apache License 2.0](./LICENSE). Third-party icon attributions are listed in [NOTICE](./NOTICE).