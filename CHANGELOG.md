# Changelog

## [2.0.1](https://github.com/ayangweb/EcoPaste/releases/tag/v2.0.1) (Unreleased)

### ✨ Features

* feat(plugin): add out-of-process plugin runtime and SDK ([f23f3ce7](https://github.com/ayangweb/EcoPaste/commit/f23f3ce79de45baff4059947dfdd963a8e6531b5))
* feat(plugin): integrate plugin runtime into app lifecycle ([690b72f9](https://github.com/ayangweb/EcoPaste/commit/690b72f9620f449c5493baa78e6e579bf4e7e587))
* feat(plugin): add WeChat IME sync plugin ([53fedfd3](https://github.com/ayangweb/EcoPaste/commit/53fedfd3bedbf625321be4bf2f0805f458d2b291))
* feat(plugin): add image OCR plugin ([8b790c09](https://github.com/ayangweb/EcoPaste/commit/8b790c0933425e0af81d5c3b1c5b2409365eb72e))
* feat(plugin): add plugin management settings page ([321a99c9](https://github.com/ayangweb/EcoPaste/commit/321a99c970b7d8b7f42de3281a8cae5fca7f47f1))
* feat(history): add OCR action for image items ([7d4987e5](https://github.com/ayangweb/EcoPaste/commit/7d4987e5d12932e707b146d7c9eae31265269ca5))
* feat(plugin): include stored image path in clipboard events ([4e54e967](https://github.com/ayangweb/EcoPaste/commit/4e54e967b2a832cf407159b8e1bee510d1b5a080))
* feat(ocr): index copied images in background for search ([160902ac](https://github.com/ayangweb/EcoPaste/commit/160902ac12b9be9de67c7068d8c0def136f2b99c))
* feat(ocr): backfill OCR search index for existing images ([51b9865e](https://github.com/ayangweb/EcoPaste/commit/51b9865ed8ae0f3636714bc06f991e5a627ce42e))
* feat(plugin): render plugin config form in settings page ([f30a0692](https://github.com/ayangweb/EcoPaste/commit/f30a0692668605c4f2029c169d9ad8a898b274a7))
* feat(plugin): add plugin command buttons to settings page ([ac4eda34](https://github.com/ayangweb/EcoPaste/commit/ac4eda34fec6ab4bb7ad4ab25defd2353e10a23e))
* feat(plugin): confirm permissions before enabling plugin ([a3cd342d](https://github.com/ayangweb/EcoPaste/commit/a3cd342d5ba015cfe0dd6f83ad29dc612b130e0d))

### 🐛 Bug Fixes

* fix(ocr): skip retrying images with empty OCR results ([2922cdf2](https://github.com/ayangweb/EcoPaste/commit/2922cdf20b8f4a9c3de5a3c31f09be84b3e54848))
* fix(plugin): tighten host plugin integration and update flags ([8f061eff](https://github.com/ayangweb/EcoPaste/commit/8f061eff63d25fb0f886ba6601c4504ff06956b5))
* fix(plugin): harden wechat ime receipt retry and lifecycle ([06d16513](https://github.com/ayangweb/EcoPaste/commit/06d16513e388614410c92f187f3e801c1aae54b5))
* fix(ocr): harden remote requests and context handling ([0418a377](https://github.com/ayangweb/EcoPaste/commit/0418a3775d536e42c05a607052fe6aa182d77169))
* fix(plugin): clean persisted plugin data on uninstall ([e4af75b3](https://github.com/ayangweb/EcoPaste/commit/e4af75b38dc248e501623748dd86098dd9d93902))
* fix(plugin): honor call contexts and gate host API on initialize ([79cc4b40](https://github.com/ayangweb/EcoPaste/commit/79cc4b40418dc1a2b554126bb855b5d67a897459))
* fix(plugin): harden plugin discovery and archive install ([017d7a73](https://github.com/ayangweb/EcoPaste/commit/017d7a73ea6d9a580b4f4ed979f67856a863f3a5))
* fix(clipboard): preserve whitespace-only clipboard content ([e13f4629](https://github.com/ayangweb/EcoPaste/commit/e13f4629183427b7d7dd87e764300035913d1a94))
* fix(plugin): resolve release build output directory ([d02c5486](https://github.com/ayangweb/EcoPaste/commit/d02c5486d9d460e07d84ca41bc694e0dd145ee61))
* fix(plugin): discover local packages from development builds ([7fd63bc6](https://github.com/ayangweb/EcoPaste/commit/7fd63bc69408758c6cc6a95bb9abce4fa7231b7a))
* fix(plugin): prevent crash when rendering plugin config form ([1f1fcd6e](https://github.com/ayangweb/EcoPaste/commit/1f1fcd6e23265541aca61412eb11f416650806da))
* fix(plugin): use puzzle icon for plugin settings tab ([c80d82e9](https://github.com/ayangweb/EcoPaste/commit/c80d82e933f00f7c25fbdc2a39be945860827bf8))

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
