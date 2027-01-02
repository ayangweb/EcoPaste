# Changelog

## [2.5.0](https://github.com/ayangweb/EcoPaste/releases/tag/v2.5.0) (2027-01-02)

### ✨ Features

* Add a multi-select mode to clipboard history with a header toggle beside the search field, batch copy and paste (including reverse-order copy and paste), favorite, pin, move to a group, and delete from the right-click menu, with the toolbar trash button also deleting only the selected items (disabled when nothing is selected), plus click-order numbering, keyboard navigation, cross-page selection, protection for favorites and pinned items, and a descriptive tooltip for the multi-select toggle. - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1592 ([1dcae88](https://github.com/ayangweb/EcoPaste/commit/1dcae887a1af218d1eec836f2a16bf28fa8434f3))

* Add text editing for clipboard history entries from the right-click menu or a customizable shortcut (⌘E / Ctrl+E), with a dedicated editor that saves or cancels explicitly, warns before discarding unsaved edits, keeps search, preview and paste in sync with the edited text, and tells rich-text entries that saving keeps plain text only. - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1603 ([54b91a8](https://github.com/ayangweb/EcoPaste/commit/54b91a831b555620857d6bffe38534c2405c4879))

* Configure middle-clicking to copy, paste, or paste an item as plain text, independently of opening the clipboard window with the middle mouse button. - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1606 ([7114db2](https://github.com/ayangweb/EcoPaste/commit/7114db2e4efbc2acfdec8223eac5fd1a332995f3))

* Add a Time Display option under List Layout to switch clipboard history timestamps between relative time and the full date and time (`YYYY-MM-DD HH:mm:ss`). - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1605 ([1edef22](https://github.com/ayangweb/EcoPaste/commit/1edef22cc7863ba80a0fda49e68bdecaed0e40c9))

* Give clipboard groups distinct indicator colors in creation order so neighboring groups are easier to tell apart. - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1619 ([cb32898](https://github.com/ayangweb/EcoPaste/commit/cb328980656b9752a5f020bf05cc294258f81e8d))

* Add three note display modes with distinct note areas, readable multiline previews and full-note tooltips; show content and notes together, reveal original content on hover, or display notes alone, with stable widths and smooth hover transitions. - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1610 ([23ce617](https://github.com/ayangweb/EcoPaste/commit/23ce61790a97f5dfd74eaf360034d70d9d83db2f))

* Move selected clipboard items to a group with a customizable keyboard shortcut. - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1608 ([8180ac4](https://github.com/ayangweb/EcoPaste/commit/8180ac4c21b4c6546bccea833c5e0d6bbda10b9a))

* Browse every collection in a horizontally scrolling tab bar that keeps neighboring collections in view, and switch collections with the Left and Right arrow keys from the history list or an empty search field. - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1622 ([f58c052](https://github.com/ayangweb/EcoPaste/commit/f58c0528b00281a2ca590569d743af3048769a85))

* Choose to pin the clipboard window by default so it stays on top and remains visible when switching apps. - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1627 ([7456725](https://github.com/ayangweb/EcoPaste/commit/7456725a3d410a9f333041b60121f23cd9f89660))

* Use Shift as the only modifier for global and window shortcuts, with text input and range selection retaining priority inside the panel. - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1628 ([0a22a4c](https://github.com/ayangweb/EcoPaste/commit/0a22a4c1101232e4208c0f06ff8bb088481f95c4))

* Allow customizing the shortcuts for selecting the previous or next item and the previous or next collection independently, including single-letter window keys such as WASD or J/K, with conflict checks, updated shortcut settings and in-panel shortcut help, and continued text input priority while the search field is focused. - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1629 ([975ef5a](https://github.com/ayangweb/EcoPaste/commit/975ef5a8ab1d6fff232235a95fb70aa95fc3c0fe))

### 🐛 Bug Fixes

* Capture copied links on macOS when the source app writes only URL pasteboard representations without plain text - by @dyyxs-2007 in https://github.com/ayangweb/EcoPaste/pull/1594 ([76a25e6](https://github.com/ayangweb/EcoPaste/commit/76a25e6672cb5e481c58734314eb3758f9476cf0))

* Fix the unpinned macOS clipboard panel not hiding when clicking or right-clicking other apps - by @dyyxs-2007 in https://github.com/ayangweb/EcoPaste/pull/1593 ([faab9ec](https://github.com/ayangweb/EcoPaste/commit/faab9ec7b8e4d5361aec13aaaa5aaf458665bc36))

* Fix window shortcuts bound to Enter not running while the clipboard search field has focus - by @jay23606 in https://github.com/ayangweb/EcoPaste/pull/1602 ([ebcc2f0](https://github.com/ayangweb/EcoPaste/commit/ebcc2f03530c9a0ad9cb5c1aed73834e5773f5b9))

* Remove the system blue focus border from macOS input fields so every input uses the unified focus style - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1611 ([d057f81](https://github.com/ayangweb/EcoPaste/commit/d057f81f0d9f2f73847b618b81b57ff859815671))

## [2.4.2](https://github.com/ayangweb/EcoPaste/releases/tag/v2.4.2) (2026-12-31)

### ✨ Features

* Keep macOS Accessibility and Full Disk Access permissions across updates by signing every release with the same fixed self-signed certificate instead of an ad-hoc signature - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1587 ([9d44a06](https://github.com/ayangweb/EcoPaste/commit/9d44a06358354a57221689491bec44044163dbfd))

### 🐛 Bug Fixes

* Fix the Windows clipboard panel growing to fill the screen as a blank white overlay and becoming unusable after display or DPI changes - by @CommonerOfWestWall in https://github.com/ayangweb/EcoPaste/pull/1578 ([bfb116e](https://github.com/ayangweb/EcoPaste/commit/bfb116e6f8778eb4b1067de7ca3aa9917cb297ae))

* Fix the macOS settings window tab bar not updating its colors when switching between light and dark appearance - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1585 ([2d9cc7b](https://github.com/ayangweb/EcoPaste/commit/2d9cc7b3b09c68e47687094564a229d1802c1a1e))

* Remove the blue focus border from the macOS clipboard panel search field - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1591 ([93ea338](https://github.com/ayangweb/EcoPaste/commit/93ea338b56d45a4419edbbe94bcafac01e3cf70b))

* Preserve rollback data when backup overwrite restoration fails and skip ZIP directory entries during backup import - by @lose-sea in https://github.com/ayangweb/EcoPaste/pull/1596 ([613d448](https://github.com/ayangweb/EcoPaste/commit/613d448fb0e38ec92c1e7aff7d6109d43cc358eb))

### ⚠️ Upgrade Notice

* On macOS, upgrading from an ad-hoc signed release (2.4.1 or earlier) to the first certificate-signed release requires granting Accessibility and Full Disk Access once more; later updates keep these permissions

* Fix macOS update checks failing and showing an error; macOS 2.1.0–2.4.1 cannot receive this release automatically, so download and install it manually once, after which update checks work normally

## [2.4.1](https://github.com/ayangweb/EcoPaste/releases/tag/v2.4.1) (2026-12-28)

### ✨ Features

* Add a single-file portable Windows executable to releases and support installing and updating EcoPaste with Scoop through the ayangweb/Scoop-EcoPaste bucket - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1577 ([adf4bec](https://github.com/ayangweb/EcoPaste/commit/adf4bec7570c5cc137224df00b513e0f5d4b3691))

* Support numeric keypad keys as global shortcuts on Windows, so combinations such as Ctrl+Alt+Numpad0 or Alt+NumpadAdd can be recorded and used to open the clipboard panel - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1568 ([622df5d](https://github.com/ayangweb/EcoPaste/commit/622df5df6d9268c8bcee57ce4640e040a2f2fa6c))

### 🐛 Bug Fixes

* Fix Windows global shortcuts such as a standalone F1–F12 key or a custom key combination not hiding the clipboard panel when pressed again while the panel is open - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1569 ([8c0799d](https://github.com/ayangweb/EcoPaste/commit/8c0799d27f4019c1d51e245c1fc1e8fe80145bc1))

* Fix mouse wheel scrolling not working when hovering over the inactive clipboard panel on Windows with the "Scroll inactive windows when I hover over them" option disabled or while focus remains in the foreground app - by @stdinin in https://github.com/ayangweb/EcoPaste/pull/1573 ([7a0c7c0](https://github.com/ayangweb/EcoPaste/commit/7a0c7c0aece9941f8a258d5bf43c5616deb54403))

## [2.4.0](https://github.com/ayangweb/EcoPaste/releases/tag/v2.4.0) (2026-12-26)

### ✨ Features

* Add a Run as Administrator option on Windows that restarts the app elevated, keeps login startup working without a UAC prompt through a per-user scheduled task, and restores standard permissions when turned off - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1561 ([459c537](https://github.com/ayangweb/EcoPaste/commit/459c53725bdf042c22897ff20dcc53f4cb442e39))

* Add a Keep Multiple Formats setting to the Clipboard settings page: when enabled, files, images, HTML, RTF and plain text copied together are saved as separate history items; it is off by default - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1559 ([24704f7](https://github.com/ayangweb/EcoPaste/commit/24704f71760a87e243fcaf54a930482c0c57a605))

* Add a Windows Override Win+V setting, enabled by default, so pressing Win+V opens the EcoPaste clipboard panel instead of Windows clipboard history; turn it off in Shortcuts settings to restore the system shortcut - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1562 ([93c411d](https://github.com/ayangweb/EcoPaste/commit/93c411dc3665e4e47e78be1cf4d312d4976f4c85))

### 🐛 Bug Fixes

* Fix EcoPaste quitting when the Settings window is opened on macOS 13, restoring the card background fill on systems without the newer system fill color API - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1560 ([a32ce6f](https://github.com/ayangweb/EcoPaste/commit/a32ce6f4ac24fdeca740977f8d42fd1f29489231))

* Fix macOS confirmation dialogs for deleting an item, clearing history and backup actions so they appear centered over the clipboard panel or Settings window from the first frame, keep that window visible, and return focus to it after closing - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1564 ([f5b5818](https://github.com/ayangweb/EcoPaste/commit/f5b5818fe41ffc87291b4a98052dd82fe060f54c))

* Make permission prompts, error messages and settings copy name EcoPaste when referring to the app itself, leaving “this app” only for the third-party app configured in source app rules - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1565 ([c177063](https://github.com/ayangweb/EcoPaste/commit/c177063db1a6d19cc859d3f3aaa62e93c371af3e))

## [2.3.0](https://github.com/ayangweb/EcoPaste/releases/tag/v2.3.0) (2026-12-26)

### ✨ Features

* Add a dedicated Shortcuts settings page with Global Shortcuts and Window Shortcuts sections, where each shortcut can be enabled or disabled independently, customizable shortcuts support recording and conflict checks, and fixed shortcuts such as paste by number, preview, close and list navigation are shown as read-only; Delete can now be disabled or rebound so pressing Backspace in an empty search box no longer has to delete the selected item - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1554 ([3b9b4c4](https://github.com/ayangweb/EcoPaste/commit/3b9b4c4331923faf3488f744d786b70d8eb44c36))

* Remove the modifier-key shortcut hints from the clipboard panel; the shortcut help popup now follows the current shortcut settings, hides disabled actions and shows customized keys - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1554 ([3b9b4c4](https://github.com/ayangweb/EcoPaste/commit/3b9b4c4331923faf3488f744d786b70d8eb44c36))

* Add an Update Record on Reuse option that refreshes a history item's usage time and usage count when copying or pasting it from EcoPaste; it is off by default - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1553 ([3b783d9](https://github.com/ayangweb/EcoPaste/commit/3b783d9acd7f7c0f5ed941e17a60ce0bb5ba9f0c))

### 🐛 Bug Fixes

* Fix Windows clipboard panel shortcuts stopping after the search box loses focus, so Enter still pastes the selected item from toolbar buttons, list rows or a blurred search field, and Escape consistently dismisses previews, shortcut help and the panel - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1554 ([3b9b4c4](https://github.com/ayangweb/EcoPaste/commit/3b9b4c4331923faf3488f744d786b70d8eb44c36))

* Make confirmation dialogs, the note editor and popups in the Windows clipboard panel respond to clicks when they open over the blank history list background - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1541 ([9975cf4](https://github.com/ayangweb/EcoPaste/commit/9975cf483a6dd76a2b321383f046c1d703e31669))

* Fix the Windows clipboard getting stuck after copying images or files, which made copying and pasting stop working until EcoPaste restarted - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1542 ([5fdbc6b](https://github.com/ayangweb/EcoPaste/commit/5fdbc6b88407491d2f1b8edd58a7e33cc536311f))

* Make single-click copy and paste in the clipboard panel run immediately instead of waiting for the double-click interval - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1549 ([6a9d24d](https://github.com/ayangweb/EcoPaste/commit/6a9d24d0a6f17ec0c58fe09d33682adf92421409))

## [2.2.0](https://github.com/ayangweb/EcoPaste/releases/tag/v2.2.0) (2026-12-24)

### ✨ Features

* Add Linux platform support: EcoPaste now runs natively on Linux with its clipboard panel, settings, history groups and search, rich previews, notes, source app rules, sounds, backup and restore, update checks, and DEB, Arch and AppImage packages - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1521 ([9334eec](https://github.com/ayangweb/EcoPaste/commit/9334eec7b79b83b9de0fb7b43093099a026d320a))

### ⚠️ Upgrade Notice

* Linux builds are available for x64 and ARM64 as DEB, Arch package and AppImage and require GTK 4.14 or later (for example Ubuntu 24.04 LTS+, Debian 13+, or Arch Linux; Ubuntu 22.04 and Debian 12 are too old). The AppImage requires FUSE, or run it with `--appimage-extract-and-run`. Sound effects require GStreamer (`gstreamer1.0-plugins-base` and `gstreamer1.0-plugins-good` on Debian/Ubuntu, `gst-plugins-base` and `gst-plugins-good` on Arch).
* On Wayland, global shortcuts are registered through the XDG GlobalShortcuts portal, which may ask for confirmation the first time they are set or changed. Installing the optional GTK 4 layer-shell package (`libgtk4-layer-shell0` on Ubuntu 25.04+ or Debian 13+, `gtk4-layer-shell` on Arch) docks the panel at the top of the main screen. Background clipboard capture uses the data-control protocol when the compositor provides it, and GNOME without data-control falls back to the Xwayland clipboard bridge (requires Xwayland and XAUTHORITY); without either, new copies made in other apps are not recorded and rich text is written as plain text. Wayland also cannot identify the foreground app or inject paste keystrokes, so source app rules apply only where the app can be identified and Return or double-click copies the entry and hides the panel.

## [2.1.0](https://github.com/ayangweb/EcoPaste/releases/tag/v2.1.0) (2026-12-21)

### ✨ Features

* Add Windows platform support: EcoPaste now runs natively on Windows with its clipboard panel, settings, history groups and search, rich previews, notes, source app rules, sounds, backup and restore, and update checks - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1497 ([bc42e06](https://github.com/ayangweb/EcoPaste/commit/bc42e06289ba2ea40c21c88213a524b1c660952c))

### 🐛 Bug Fixes

* Preserve whitespace-only clipboard content - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1510 ([e13f462](https://github.com/ayangweb/EcoPaste/commit/e13f4629183427b7d7dd87e764300035913d1a94))

### ⚠️ Upgrade Notice

* This release adds Windows 10/11 support alongside macOS 13 Ventura or later, with separate x64 and ARM64 builds.
* The Windows installer is not code-signed yet. If Microsoft Defender SmartScreen warns when you open it, choose **More info → Run anyway**.

## [2.0.0](https://github.com/ayangweb/EcoPaste/releases/tag/v2.0.0) (2026-12-15)

EcoPaste 2.0.0 is a ground-up rewrite as a native macOS app built with Go, NSGo and AppKit. The core clipboard workflow is unchanged; the interface, rendering and system integration are new.

### ✨ Features

* Rebuild the app with Go, NSGo and AppKit, dropping the WebView and web UI stack - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1478 ([d7e3113](https://github.com/ayangweb/EcoPaste/commit/d7e3113d1502419919e6e8bcb567dd59e2c8e3a9))
* Replace the web interface with a native panel: translucent materials, card-based history rows, a separate category bar holding All, Favorites and groups, and a filter menu for content types - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1478 ([ef10a84](https://github.com/ayangweb/EcoPaste/commit/ef10a844a2cd1d396432dc73e265ad564a9a6bf5))
* Add a native preview popover anchored to the selected row, so plain text, rich text, images and files can be previewed without leaving the panel - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1478 ([753010c](https://github.com/ayangweb/EcoPaste/commit/753010c1545379c900328c070875c675aac80d4f))
* Add a native settings window with sidebar navigation and six pages: General, Appearance, Clipboard, Interaction, Data and About - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1478 ([ff500ab](https://github.com/ayangweb/EcoPaste/commit/ff500ab9de93593dd7fbb4744760493735adc622))
* Unify success, warning, error and loading feedback in native notice cards that stack and expand on hover - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1478 ([b9506eb](https://github.com/ayangweb/EcoPaste/commit/b9506ebc019cdf2bb4c70c845529698d954c2fa7))
* Give each app its own clipboard rules, combining options such as Don't Capture, Copy as Plain Text, Paste as Plain Text, Skip Sensitive Content and Disable Panel Shortcut - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1478 ([c51a163](https://github.com/ayangweb/EcoPaste/commit/c51a163372485f0cb1c4f2a64939bea6dc56e5a2))
* Hand update checks to Sparkle, with EdDSA-signed appcasts and the standard macOS update flow - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1478 ([f7b96ad](https://github.com/ayangweb/EcoPaste/commit/f7b96ad1db04ce0802d115138d8fc47a738d9bf0))

### ⚠️ Upgrade Notice

* EcoPaste 2.0.0 requires macOS 13 Ventura or later and ships as separate Apple Silicon (arm64) and Intel (x86_64) builds.
* Windows and Linux are not part of 2.0.0; both are planned on the same native architecture in a later release.
* On first launch, history (including groups), settings and app exclusions from a released 1.x install are imported automatically; the old database is archived in the data directory. Old `.ecopastebak` backups and saved window state are not imported.
* Several 1.x settings and actions were removed or replaced by fixed behavior: per-type capture switches and capture order, the hover toolbar, middle-click actions, forced plain-text paste, and settings search and reset.
* The build is ad-hoc signed and not notarized. If macOS blocks the first launch, allow it in System Settings → Privacy & Security → Open Anyway.
* Accessibility permission is required for pasting, and Full Disk Access is only needed to preview image files stored on disk.
