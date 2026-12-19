<div align="center">
  <img src="https://socialify.git.ci/ayangweb/EcoPaste/image?font=Inter&forks=1&issues=1&language=1&logo=https%3A%2F%2Fgithub.com%2Fayangweb%2FEcoPaste%2Fblob%2Fmaster%2Fcmd%2Fecopaste%2Fassets%2FIcon.png%3Fraw%3Dtrue&name=1&owner=1&pulls=1&stargazers=1&theme=Auto" alt="EcoPaste" />
</div>

<div align="center">
  <p>
    English | <a href="./README.zh-CN.md">简体中文</a>
  </p>

  <div>
    <a href="https://github.com/ayangweb/EcoPaste/releases"><img alt="macOS" src="https://img.shields.io/badge/macOS-000000?style=flat-square&logo=apple&logoColor=white" /></a>
    <!--
    Enable these badges when Windows and Linux are supported:
    <a href="https://github.com/ayangweb/EcoPaste/releases"><img alt="Windows" src="https://img.shields.io/badge/Windows-0078D6?style=flat-square&logo=windows&logoColor=white" /></a>
    <a href="https://github.com/ayangweb/EcoPaste/releases"><img alt="Linux" src="https://img.shields.io/badge/Linux-FCC624?style=flat-square&logo=linux&logoColor=black" /></a>
    -->
  </div>

  <p>
    <a href="https://github.com/ayangweb/EcoPaste/blob/master/LICENSE"><img alt="License Apache 2.0" src="https://img.shields.io/badge/license-Apache--2.0-2EA043?style=flat-square" /></a>
    <a href="https://github.com/ayangweb/EcoPaste/releases"><img alt="Latest release" src="https://img.shields.io/github/v/release/ayangweb/EcoPaste?style=flat-square&color=2F6FEB&label=release" /></a>
    <a href="https://github.com/ayangweb/EcoPaste/releases"><img alt="Downloads" src="https://img.shields.io/github/downloads/ayangweb/EcoPaste/total?style=flat-square&color=0E8A8A&label=downloads" /></a>
  </p>
</div>

## About

EcoPaste lives in the menu bar and remembers what you copy — text, images, files and folders. Press `⌥C`, search, preview with Space, and paste back with Return. Everything stays on your Mac in local storage: no account, no sync and no telemetry.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="./docs/assets/readme/panel-en-US-dark.png" />
    <source media="(prefers-color-scheme: light)" srcset="./docs/assets/readme/panel-en-US-light.png" />
    <img src="./docs/assets/readme/panel-en-US-light.png" width="320" alt="EcoPaste clipboard panel" />
  </picture>
</p>

## Features

- **Capture** — plain and rich text, images, files and folders from any app; duplicate copies collapse into one entry, and capture can be paused from the menu bar.
- **Find** — full-text search for Chinese words and short queries, built-in categories, custom groups, favorites, pins and notes.
- **Reuse** — Return pastes into the frontmost app, `⌘1`–`⌘0` paste one of the first ten entries, and you can copy entries, copy them as plain text, drag text, images or files out to other apps, reveal them in Finder, or save images to disk.
- **Preview** — Space opens a native preview popover for rich text, images and files while arrow keys keep navigating.
- **Privacy** — private keys, tokens and passwords can be skipped or masked; per-app rules can block capture, copy as plain text, paste as plain text, skip sensitive content, or disable the panel shortcut; macOS password managers are blocked by default.
- **Cleanup** — old entries are removed by age, count or storage limit, always protecting favorites and pinned entries.
- **Settings** — theme, language, list density, copy and paste sound effects, custom data folder, launch at login, global shortcuts and built-in signed updates.
- **Backup** — `.ecopastebak` backups as plain ZIP or password-protected archives, restored by merge or overwrite.

## Install

EcoPaste requires macOS 13 Ventura or later, on Apple Silicon or Intel Macs.

1. Download the DMG for your architecture from [Releases](https://github.com/ayangweb/EcoPaste/releases).
2. Drag EcoPaste into `Applications` and launch it — it runs in the menu bar.
3. On the first paste, macOS asks for Accessibility access. Enable EcoPaste in **System Settings → Privacy & Security → Accessibility**.

Accessibility permission is required to paste into other apps. Full Disk Access is only needed to preview image files stored on disk.

Release builds are ad-hoc signed and not notarized. If macOS blocks the first launch, allow it in **System Settings → Privacy & Security → Open Anyway**.

Upgrading from 1.x? History (including groups), settings and app exclusions are imported automatically on first launch. Old `.ecopastebak` backups and saved window state are not imported.

## Default shortcuts

| Shortcut | Action |
| --- | --- |
| `⌥C` (Alt+C) | Open or hide the clipboard panel |
| `⌥X` (Alt+X) | Open settings |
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

## Star History

<div align="center">
  <a href="https://star-history.com/#ayangweb/EcoPaste&Date">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=ayangweb/EcoPaste&type=Date&theme=dark" />
      <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=ayangweb/EcoPaste&type=Date" />
      <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=ayangweb/EcoPaste&type=Date" />
    </picture>
  </a>
</div>

## License

[Apache License 2.0](./LICENSE). Third-party icon attributions are listed in [NOTICE](./NOTICE).