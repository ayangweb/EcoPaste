# Changelog

## [Unreleased](https://github.com/ayangweb/EcoPaste/compare/v2.0.0...HEAD) (Unreleased)

### ✨ Features

* Align the Windows and Linux desktop UI with the macOS dual-window layout: a settings window with six Kubai-icon tabs and a separate borderless clipboard panel with categories, search, a filter menu, a rich history list, a preview overlay and pinned window behavior ([193e75de](https://github.com/ayangweb/EcoPaste/commit/193e75deef294938905c35e90575a63a0d7e177a))
* Add clipboard panel keyboard shortcuts and a Kubai-icon shortcut help popover on Windows and Linux: auto-focused search, arrow navigation, Enter and numbered paste, copy, favorite, pin, fixed window, search focus, preview, delete and layered Escape handling ([a07d2d3c](https://github.com/ayangweb/EcoPaste/commit/a07d2d3c19370bad6efc78a618fcec1ac465fd21))
* Place the Windows clipboard panel at the cursor, screen center or its remembered position, with drag-to-move and frame persistence across restarts ([9831cd34](https://github.com/ayangweb/EcoPaste/commit/9831cd3425f77de6d40e8352fe833cb484216436))
* Add group management and row context menus on Windows: create, rename and delete groups from the capsule bar with overflow access to hidden groups, filter history by group, and use a right-click menu to paste, copy, favorite, pin, move to a group or delete items; menus and dialogs stay anchored instead of collapsing into bottom sheets ([6300d7ee](https://github.com/ayangweb/EcoPaste/commit/6300d7ee0b9a5d3fc02961c2d8aaeeae360dd40c))
* Unify the Windows clipboard panel's functional icons with macOS using the same nsgo-iconify Tabler and Lets Icons Pin/PinFill set: capsules, search, toolbar, filter menu, group and row menus (including the move-to-group submenu), preview actions and favorite/pin markers now share consistent line icons, while Kubai display icons stay unchanged ([2506fef0](https://github.com/ayangweb/EcoPaste/commit/2506fef075217413538ec9f12642d7bf94cd9b1a))
* Show source application icons in the Windows clipboard panel: extract a 64×64 PNG icon from the foreground executable once per path, store it with the app record, and display it on history rows and preview headers with Kubai type-icon fallback ([2752dfdd](https://github.com/ayangweb/EcoPaste/commit/2752dfdd56c764587766f51cb52affac6e379c30))
* Add shortcut recording and dynamic rebinding to the Windows settings window: click a shortcut field to record or clear the open-clipboard and open-settings shortcuts, reject duplicates, pause global hotkeys while recording, and apply new bindings immediately ([8984f784](https://github.com/ayangweb/EcoPaste/commit/8984f784e4a0ec9d384b38e5a6ebdc8febeeca35))
* Align the Windows settings window's page layout with macOS: group startup, menu bar and shortcuts on General; theme, language and display density on Appearance; history sorting on Clipboard; panel opening and content actions on Interaction; sensitive content, deletion behavior and storage on Data ([6199263b](https://github.com/ayangweb/EcoPaste/commit/6199263b7952c4f448ea15935bf799d571bd88be))
* Add capture limits and history controls to the Windows clipboard settings page: configure maximum text and image sizes, plus history retention, item count and storage limits with macOS-matching options and persistent settings ([2265a09f](https://github.com/ayangweb/EcoPaste/commit/2265a09f075b078ac7de62b8107672ec02b7fec8))
* Run the Windows history cleanup loop to enforce retention, item-count and storage limits at startup, on settings changes and periodically, refreshing the panel after removed items ([dc1c552b](https://github.com/ayangweb/EcoPaste/commit/dc1c552b450f90637148b8e756b660cba1ddde9d))
* Add macOS-matching source app rules to the Windows clipboard settings page: list running and configured apps, combine capture, paste, sensitive-content and shortcut rules in a per-app popover, and apply them to capture, plain-text paste and the panel shortcut ([b56c7e35](https://github.com/ayangweb/EcoPaste/commit/b56c7e35f600e3c5317239c5ea3e229d7886f933))
* Align the Windows settings About page with macOS: show the app icon and title above a rounded info card with version and update checks, GitHub source and issue links, a clipboard-safe diagnostics report and an Open Log Folder action ([2fea26ec](https://github.com/ayangweb/EcoPaste/commit/2fea26ec189f93ec504969f429c45bfb96f7838d))
* Add macOS-matching sound settings and real sound playback on Windows: configure copy and paste sounds with Tap, Water Drop or Chime presets, import, replace or remove custom audio files and preview selections, with sounds triggered only after successful clipboard capture, copy and paste actions ([1ca4d9cc](https://github.com/ayangweb/EcoPaste/commit/1ca4d9ccf00dbe86840d3e2f7076bc6b354ea2c4))
* Add macOS-matching backup export and restore on Windows: export unencrypted or password-protected `.ecopastebak` archives, import with merge or overwrite confirmation, and reload settings, source app rules, sounds and runtime state or replace the database, resources and settings ([db414d58](https://github.com/ayangweb/EcoPaste/commit/db414d5821964f6d49ccc12903c8a5da62ea1446))
* Show the settings window when EcoPaste is launched again on Windows, and open `.ecopastebak` files handed to the app by the system through the real import flow with password prompt and merge or overwrite confirmation ([96335044](https://github.com/ayangweb/EcoPaste/commit/96335044fd535a6741fc13ae7e689e796c386da7))
* Add macOS-matching data folder controls on Windows: open, change and restore the default data folder, migrating live data and reloading storage, settings, sounds and runtime paths with confirmation dialogs and progress notices ([9fa27762](https://github.com/ayangweb/EcoPaste/commit/9fa27762fc9bad48eff3acada288e6259f57496d))
* Add update check, version and restart items to the Windows tray menu, matching the macOS menu order and behavior ([e7697136](https://github.com/ayangweb/EcoPaste/commit/e769713620bde3c955e1e09e625be44eab03a493))
* Align Windows file history rows and file previews with macOS: rows expand up to five file entries with type icons and missing-file styling, and previews show structured file lists with type and size details, truncation notes and single-image previews ([5c9a17a2](https://github.com/ayangweb/EcoPaste/commit/5c9a17a22ee2f067f8ad1e6d2ff1365243c9b494))
* Show native Windows shell icons for files and folders in history rows and previews: extract 32×32 icons, cache them per file type in the database and resources folder at capture time so they survive source removal, and rebase them with data folder changes and backup restores ([7fbe0377](https://github.com/ayangweb/EcoPaste/commit/7fbe03778ac81425fddb3f4245b61658de7d60c9))

### 🐛 Bug Fixes

* Fix Windows settings dropdowns showing blank or stale selections; values now use the stored settings constants and update immediately, rolling back if saving fails ([a1516dfb](https://github.com/ayangweb/EcoPaste/commit/a1516dfbaf9460e97fc66ac3f3f7c731357694b2))
* Serialize Windows history cleanup with backup restore and data folder migration so the cleanup loop never touches a replaced database or resource root ([fd0758a9](https://github.com/ayangweb/EcoPaste/commit/fd0758a9541b672f08060e5419edf4a7fb6fbd13))
* Handle unavailable Windows global shortcuts when saving settings: show the localized occupied or registration failure reason, roll the stored shortcut back and restore the previous binding, ignore unchanged bindings already taken, and validate shortcut changes even while recording is paused ([3bd9783f](https://github.com/ayangweb/EcoPaste/commit/3bd9783f8f83d12f901a4e973204300b92d678a9))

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