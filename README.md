<div align="center">
  <img src="./cmd/ecopaste/assets/Icon.png" alt="EcoPaste" width="96" height="96" />

  # EcoPaste

  **A local-first clipboard manager for macOS, built natively with Go, NSGo and AppKit.**

  English | [简体中文](./README.zh-CN.md)

  <br />

  <img alt="Go 1.27.5+" src="https://img.shields.io/badge/Go-1.27.5%2B-00ADD8?style=flat-square&logo=go&logoColor=white" />
  <img alt="NSGo v0.6.0" src="https://img.shields.io/badge/NSGo-v0.6.0-4B8BBE?style=flat-square" />
  <img alt="macOS 13+" src="https://img.shields.io/badge/macOS-13%2B-000000?style=flat-square&logo=apple&logoColor=white" />
  <img alt="License Apache 2.0" src="https://img.shields.io/badge/License-Apache%202.0-D22128?style=flat-square" />
  <img alt="Version 2.0.0" src="https://img.shields.io/badge/Version-2.0.0-2F6FEB?style=flat-square" />
</div>

## About

EcoPaste lives in the menu bar and remembers what you copy — plain and rich text, images, files and folders. Press `⌥C`, search, preview with Space, and paste back with Return. Everything is stored in a local SQLite database: no account, no sync service, no telemetry, and no WebView.

The app is a native macOS program. AppKit draws the panels, popovers, menus and settings window; Go and [NSGo](https://github.com/nsgo-dev/nsgo) handle application structure, state and event wiring. It targets macOS 13 Ventura or later on both Apple Silicon and Intel.

## Features

**Capture**

- Plain text, HTML, RTF, images and file/folder lists from any app.
- A fixed representation precedence (files → image → HTML → RTF → plain text), plus size limits for text and images; either limit can be unlimited (`0`).
- Every entry remembers its source application, with the app icon cached locally.
- Duplicate copies collapse into a single record; repeated use raises the usage count and refreshes the last-used time.
- Pause or resume capture from the menu bar.

**Find and organize**

- Full-text search on SQLite FTS5 trigram indexes, with a `LIKE` fallback for one- and two-character queries, so Chinese words and short tokens still match.
- Built-in categories for text, images and files, plus user-defined groups.
- Favorites, pins and notes; writing a note can favorite the entry automatically.
- Native virtualized history list with paging, keyboard navigation and match highlighting.
- Retention cleanup by age and by count, always protecting favorites and pinned entries.

**Reuse**

- Paste with Return: the full representation is written back to the pasteboard and `⌘V` is sent to the frontmost app.
- Copy, copy as plain text, drag text/images/files out, reveal in Finder, open links and mail addresses, save images to disk.
- Paste one of the first ten visible entries directly with `⌘1`–`⌘0`.
- Pin the panel open, or let it hide as soon as focus leaves.

**Preview**

- Space opens a native popover anchored to the selected row: rich text keeps bold, explicit colors and lists; images and files get dedicated layouts.
- Arrow keys keep navigating while the preview stays open.

**Privacy**

- Detects private keys, tokens, AWS keys, JWTs and labeled secrets; entries can be skipped or redacted.
- Per-app capture rules: never record a given app, ignore the panel shortcut while it is frontmost, or both. macOS password managers are blocked by default.
- Clipboard contents, passwords and tokens never reach the logs.

**Data and settings**

- Seven settings categories: General, Appearance, Clipboard, Interaction, Data, System, About.
- Theme `auto` / `light` / `dark`, language `auto` / 简体中文 / English.
- Custom data directory with live relocation and automatic orphaned cache cleanup.
- Backup and restore as `.ecopastebak`: plain ZIP or password-protected (Argon2id + XChaCha20-Poly1305), imported by merge or overwrite.
- Login item, global shortcut recording, permission guidance, log folder diagnostics, and Sparkle updates signed with EdDSA.

## Requirements

- macOS 13 Ventura or later.
- Apple Silicon or Intel Mac.
- Accessibility permission to paste into other apps.
- Full Disk Access only if you want to preview image files that live on disk.

## Install

1. Download the DMG for your architecture from [Releases](https://github.com/ayangweb/EcoPaste/releases).
2. Drag EcoPaste into `Applications` and launch it — it runs as a menu bar agent, and the Dock icon only appears while the settings window is open.
3. On the first paste, macOS asks for Accessibility access. Enable EcoPaste under System Settings → Privacy & Security → Accessibility.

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

| Path | Contents |
| --- | --- |
| `~/Library/Application Support/com.ayangweb.eco-paste/prod` | Release data root |
| `~/Library/Application Support/com.ayangweb.eco-paste/dev` | Development build data root |
| `db/` | SQLite database |
| `resources/` | Image, app icon and file icon cache |
| `config/settings.json` | Preferences |
| `state/` | Panel frame and window state |
| `logs/` | Rotating logs |

`storage.json` records the active data root, so a custom folder chosen in Settings → Data survives relaunches. Set `ECOPASTE_HOME` to point a development run at an isolated directory.

## Build from source

Requires macOS 13+, Xcode Command Line Tools, Go matching `go.mod` (1.27.5 or newer), the NSGo CLI pinned to the same version (`v0.6.0`), and Task (go-task) **v3.55.0**. CGO is not used.

```bash
git clone https://github.com/ayangweb/EcoPaste.git
cd EcoPaste

CGO_ENABLED=0 go install github.com/nsgo-dev/nsgo/cmd/nsgo@v0.6.0
go install github.com/go-task/task/v3/cmd/task@v3.55.0

task help        # list every task
task verify      # changelog + gofmt + vet + tests
task dev         # run with the development identity
task build-dev   # build build/dev/EcoPaste.app
task check       # NSGo view/bridge/package checks for arm64 and x64
```

Tasks are defined in `Taskfile.yml` and run with Task (go-task), so no `make` is needed and the same `task <name>` commands work on macOS, Linux and Windows. Tasks marked as macOS in `task --list` still require the macOS toolchain and NSGo CLI. If `task` is not found after `go install`, add the Go bin directory (`go env GOPATH` + `/bin`) to `PATH`; Homebrew (`brew install go-task`) and winget (`winget install Task.Task`) are alternatives.

Development builds use bundle ID `com.ayangweb.eco-paste.dev` and only read and write `.../dev`. A development binary started with the release bundle ID exits immediately, so a checkout can never touch a real installation's LaunchServices entry, login item or history.

`task build` produces a release-identity app for signed distribution; use it for release verification, not daily development.

## Architecture

| Path | Responsibility |
| --- | --- |
| `cmd/ecopaste/` | Entry point and NSGo packaging configuration |
| `internal/app/` | Application wiring, window lifecycle, service assembly |
| `internal/ui/` | NSGo views: layout, state, event forwarding |
| `internal/presentation/` | Pure data contracts shared by app, UI and AppKit views |
| `internal/native/macos/` | AppKit/CoreGraphics bridge (leaf layer) |
| `internal/clipboard/` | Watcher, representation choice, write-back, deduplication, sensitive content |
| `internal/database/` | SQLite schema initialization, validation and repositories |
| `internal/settings/` | Settings model, patch merging, persistence |
| `internal/backup/` | `.ecopastebak` export and import |
| `internal/storage/` | Data roots, image and icon storage |
| `internal/keystroke/` | Paste injection |
| `internal/menu/`, `internal/tray/`, `internal/shortcut/` | Menus, status item, global hotkeys |
| `internal/update/` | Sparkle update integration |
| `internal/i18n/` | Chinese and English catalogs |
| `internal/logging/`, `internal/permission/` | Logging and privacy permissions |

Dependency direction is one-way: `cmd` → `app` → domain modules, while `native` stays a leaf and never reads the database, writes settings or drives UI. UI code never touches SQLite, the filesystem or raw AppKit pointers directly.

## Security

Clipboard data is sensitive by nature. If you find a vulnerability, please use GitHub's private security advisory instead of opening a public issue, and avoid attaching real clipboard contents, credentials or backup files to the report.

## Contributing

Read [CONTRIBUTING.md](./CONTRIBUTING.md) before opening a pull request. It covers the toolchain, native UI conventions, the test matrix, commit format and the bilingual changelog workflow.

## License

[Apache License 2.0](./LICENSE). Third-party icon attributions are listed in [NOTICE](./NOTICE).
