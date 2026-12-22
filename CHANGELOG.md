# Changelog

## [Unreleased](https://github.com/ayangweb/EcoPaste/compare/v2.0.0...HEAD)

### ✨ Features

* Add Windows platform support: EcoPaste now runs natively on Windows with its clipboard panel, settings, history groups and search, rich previews, notes, source app rules, sounds, backup and restore, and update checks ([#1497](https://github.com/ayangweb/EcoPaste/pull/1497))
* Add Linux platform support: EcoPaste now runs natively on Linux with its clipboard panel, settings, history groups and search, rich previews, notes, source app rules, sounds, backup and restore, update checks, and DEB, Arch and AppImage packages ([#1521](https://github.com/ayangweb/EcoPaste/pull/1521))

### 🐛 Bug Fixes

* Preserve whitespace-only clipboard content ([e13f4629](https://github.com/ayangweb/EcoPaste/commit/e13f4629183427b7d7dd87e764300035913d1a94))

### ⚠️ Upgrade Notice

* This release adds Windows 10/11 and Linux support alongside macOS 13 Ventura or later, with separate macOS and Windows x64 and ARM64 builds as well as Linux x64 packages.
* Linux builds are available as DEB, Arch package and AppImage. On Wayland, background clipboard capture requires a compositor that provides the data-control protocol; on GNOME, copying existing history entries still works, but new copies made in other apps are not recorded.
* The Windows installer is not code-signed yet. If Microsoft Defender SmartScreen warns when you open it, choose **More info → Run anyway**.

## [2.0.0](https://github.com/ayangweb/EcoPaste/releases/tag/v2.0.0) (2026-12-15)

EcoPaste 2.0.0 is a ground-up rewrite as a native macOS app built with Go, NSGo and AppKit. The core clipboard workflow is unchanged; the interface, rendering and system integration are new.

### ✨ Features

* Rebuild the app with Go, NSGo and AppKit, dropping the WebView and web UI stack ([d7e3113](https://github.com/ayangweb/EcoPaste/commit/d7e3113d1502419919e6e8bcb567dd59e2c8e3a9))
* Replace the web interface with a native panel: translucent materials, card-based history rows, a separate category bar holding All, Favorites and groups, and a filter menu for content types ([ef10a84](https://github.com/ayangweb/EcoPaste/commit/ef10a844a2cd1d396432dc73e265ad564a9a6bf5))
* Add a native preview popover anchored to the selected row, so plain text, rich text, images and files can be previewed without leaving the panel ([753010c](https://github.com/ayangweb/EcoPaste/commit/753010c1545379c900328c070875c675aac80d4f))
* Add a native settings window with sidebar navigation and six pages: General, Appearance, Clipboard, Interaction, Data and About ([ff500ab](https://github.com/ayangweb/EcoPaste/commit/ff500ab9de93593dd7fbb4744760493735adc622))
* Unify success, warning, error and loading feedback in native notice cards that stack and expand on hover ([b9506ebc](https://github.com/ayangweb/EcoPaste/commit/b9506ebc019cdf2bb4c70c845529698d954c2fa7))
* Give each app its own clipboard rules, combining options such as Don't Capture, Copy as Plain Text, Paste as Plain Text, Skip Sensitive Content and Disable Panel Shortcut ([c51a163](https://github.com/ayangweb/EcoPaste/commit/c51a163372485f0cb1c4f2a64939bea6dc56e5a2))
* Hand update checks to Sparkle, with EdDSA-signed appcasts and the standard macOS update flow ([f7b96ad](https://github.com/ayangweb/EcoPaste/commit/f7b96ad1db04ce0802d115138d8fc47a738d9bf0))

### ⚠️ Upgrade Notice

* EcoPaste 2.0.0 requires macOS 13 Ventura or later and ships as separate Apple Silicon (arm64) and Intel (x86_64) builds.
* Windows and Linux are not part of 2.0.0; both are planned on the same native architecture in a later release.
* On first launch, history (including groups), settings and app exclusions from a released 1.x install are imported automatically; the old database is archived in the data directory. Old `.ecopastebak` backups and saved window state are not imported.
* Several 1.x settings and actions were removed or replaced by fixed behavior: per-type capture switches and capture order, the hover toolbar, middle-click actions, forced plain-text paste, and settings search and reset.
* The build is ad-hoc signed and not notarized. If macOS blocks the first launch, allow it in System Settings → Privacy & Security → Open Anyway.
* Accessibility permission is required for pasting, and Full Disk Access is only needed to preview image files stored on disk.
