<div align="center">
  <img src="https://socialify.git.ci/ayangweb/EcoPaste/image?font=Inter&forks=1&issues=1&language=1&logo=https%3A%2F%2Fgithub.com%2Fayangweb%2FEcoPaste%2Fblob%2Fmaster%2Fdocs%2Fassets%2Freadme%2Flogo.png%3Fraw%3Dtrue&name=1&owner=1&pattern=I+Like+Food&pulls=1&stargazers=1&theme=Auto" alt="EcoPaste" />
</div>

<div align="center">
  <p>
    English | <a href="./README.zh-CN.md">简体中文</a>
  </p>

  <div>
    <a href="https://github.com/ayangweb/EcoPaste/releases"><img alt="macOS" src="https://img.shields.io/badge/macOS-000000?style=flat-square&logo=apple&logoColor=white" /></a>
    <!-- Simple Icons no longer ships the Windows logo, so the white SVG is embedded as a custom logo. -->
    <a href="https://github.com/ayangweb/EcoPaste/releases"><img alt="Windows" src="https://img.shields.io/badge/Windows-0078D6?style=flat-square&logo=data:image/svg%2Bxml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCAyNCAyNCI%2BPHBhdGggZmlsbD0iI2ZmZiIgZD0iTTAgMy40NDlMOS43NSAyLjF2OS40NTFIMG0xMC45NDktOS42MDJMMjQgMHYxMS40SDEwLjk0OU0wIDEyLjZoOS43NXY5LjQ1MUwwIDIwLjY5OU0xMC45NDkgMTIuNkgyNFYyNGwtMTIuOS0xLjgwMSIvPjwvc3ZnPg==" /></a>
    <a href="https://github.com/ayangweb/EcoPaste/releases"><img alt="Linux" src="https://img.shields.io/badge/Linux-FCC624?style=flat-square&logo=linux&logoColor=black" /></a>
  </div>

  <p>
    <a href="https://github.com/ayangweb/EcoPaste/blob/master/LICENSE"><img alt="License Apache 2.0" src="https://img.shields.io/badge/license-Apache--2.0-2EA043?style=flat-square" /></a>
    <a href="https://github.com/ayangweb/EcoPaste/releases"><img alt="Latest release" src="https://img.shields.io/github/v/release/ayangweb/EcoPaste?style=flat-square&color=2F6FEB&label=release" /></a>
    <a href="https://github.com/ayangweb/EcoPaste/releases"><img alt="Downloads" src="https://img.shields.io/github/downloads/ayangweb/EcoPaste/total?style=flat-square&color=0E8A8A&label=downloads" /></a>
    <br />
    <a href="https://awesomensgo.dev/apps/ecopaste-ayangweb"><img alt="Listed on Awesome NSGo" src="https://awesomensgo.dev/badge.svg" /></a>
  </p>
</div>

<div align="center">
  <a href="https://www.huamiangan.ai/register?aff=MTQ8QC9G6NE6"><picture><source media="(prefers-color-scheme: dark)" srcset="./docs/assets/readme/workaider-dark.png" /><source media="(prefers-color-scheme: light)" srcset="./docs/assets/readme/workaider-light.png" /><img src="./docs/assets/readme/workaider-light.png" width="300" alt="WorkAider — One API for GPT · Claude · Gemini · Grok (Sponsored)" /></picture></a>&nbsp;&nbsp;<a href="https://api.nexarelay.com"><picture><source media="(prefers-color-scheme: dark)" srcset="./docs/assets/readme/nexarelay-dark.png" /><source media="(prefers-color-scheme: light)" srcset="./docs/assets/readme/nexarelay-light.png" /><img src="./docs/assets/readme/nexarelay-light.png" width="300" alt="NexaRelay — One API for GPT · Claude · Gemini (Sponsored)" /></picture></a>&nbsp;&nbsp;<a href="https://api.choosec.cn/sign-up?aff=k9s9"><picture><source media="(prefers-color-scheme: dark)" srcset="./docs/assets/readme/choosec-dark.png" /><source media="(prefers-color-scheme: light)" srcset="./docs/assets/readme/choosec-light.png" /><img src="./docs/assets/readme/choosec-light.png" width="300" alt="ChooseC API — One API for 260+ AI models (Sponsored)" /></picture></a>
</div>

## About

EcoPaste lives in the menu bar on macOS and the system tray on Windows and Linux, and remembers what you copy — text, images, files and folders. Press `Alt+C` (`⌥C` on macOS), search, preview with Space, and paste back with Return. Everything stays on your computer in local storage: no account, no sync and no telemetry.

| macOS | Windows | Linux |
| :---: | :---: | :---: |
| <picture><source media="(prefers-color-scheme: dark)" srcset="./docs/assets/readme/panel-macos-en-US-dark.png" /><source media="(prefers-color-scheme: light)" srcset="./docs/assets/readme/panel-macos-en-US-light.png" /><img src="./docs/assets/readme/panel-macos-en-US-light.png" width="280" alt="EcoPaste clipboard panel on macOS" /></picture> | <picture><source media="(prefers-color-scheme: dark)" srcset="./docs/assets/readme/panel-windows-en-US-dark.png" /><source media="(prefers-color-scheme: light)" srcset="./docs/assets/readme/panel-windows-en-US-light.png" /><img src="./docs/assets/readme/panel-windows-en-US-light.png" width="280" alt="EcoPaste clipboard panel on Windows" /></picture> | <picture><source media="(prefers-color-scheme: dark)" srcset="./docs/assets/readme/panel-linux-en-US-dark.png" /><source media="(prefers-color-scheme: light)" srcset="./docs/assets/readme/panel-linux-en-US-light.png" /><img src="./docs/assets/readme/panel-linux-en-US-light.png" width="280" alt="EcoPaste clipboard panel on Linux" /></picture> |

## Features

- **Capture** — plain and rich text, images, files and folders from apps; duplicate copies collapse into one entry, and capture can be paused from the menu bar (macOS) or tray menu (Windows and Linux). On Linux Wayland, background capture depends on the compositor (see the Linux install notes below).
- **Find** — full-text search for Chinese words and short queries, built-in categories, custom groups, favorites, pins and notes.
- **Reuse** — Return pastes into the frontmost app, and `⌘1`–`⌘0` on macOS or `Ctrl+1`–`Ctrl+0` on Windows and Linux paste one of the first ten entries. You can copy entries, copy them as plain text, drag text, images or files out to other apps, reveal them in Finder (macOS) or File Explorer (Windows) or open them in the Linux file manager, or save images to disk. On Linux Wayland, Return or double-click copies the entry and hides the panel instead of pasting.
- **Preview** — Space opens a native preview popover for rich text, images and files while arrow keys keep navigating.
- **Privacy** — private keys, tokens and passwords can be skipped or masked; per-app rules can block capture, copy as plain text, paste as plain text, skip sensitive content, or disable the panel shortcut; macOS password managers are blocked by default. On Linux Wayland, the foreground app cannot be identified, so source app rules only apply where it can be identified.
- **Cleanup** — old entries are removed by age, count or storage limit, always protecting favorites and pinned entries.
- **Settings** — theme, language, list density, copy and paste sound effects, custom data folder, launch at login, global shortcuts and built-in signed updates.
- **Backup** — `.ecopastebak` backups as plain ZIP or password-protected archives, restored by merge or overwrite.

## Install

EcoPaste supports macOS 13 Ventura or later (Apple Silicon and Intel), Windows 10/11 (x64 and ARM64), and Linux (x64 and ARM64; GTK 4.14 or later; see the Linux notes below).

**macOS**

1. Download the DMG for your architecture from [Releases](https://github.com/ayangweb/EcoPaste/releases).
2. Drag EcoPaste into `Applications` and launch it — it runs in the menu bar.
3. On the first paste, macOS asks for Accessibility access. Enable EcoPaste in **System Settings → Privacy & Security → Accessibility**.

Accessibility permission is required to paste into other apps. Full Disk Access is only needed to preview image files stored on disk.

Release builds are signed with a fixed self-signed certificate (no Apple Developer account) and are not notarized. If macOS blocks the first launch, allow it in **System Settings → Privacy & Security → Open Anyway**. Because every release uses the same signing identity, Accessibility and Full Disk Access permissions are kept across updates; grant them once more after the first update from an earlier ad-hoc signed build.

**Windows**

1. Download the Windows setup installer for your architecture (x64 or ARM64) from [Releases](https://github.com/ayangweb/EcoPaste/releases).
2. Run the installer and launch EcoPaste — it runs in the system tray.

Or install from PowerShell:

```powershell
irm https://github.com/ayangweb/EcoPaste/releases/latest/download/install.ps1 | iex
```

Or install with [Scoop](https://scoop.sh/):

```powershell
scoop bucket add scoop-ecopaste https://github.com/ayangweb/Scoop-EcoPaste
scoop install ecopaste
```

Windows does not require Accessibility permission.

The Windows installer is not code-signed yet. If Microsoft Defender SmartScreen warns when you open it, choose **More info → Run anyway**.

**Linux**

1. Download the package for your architecture (x64 or ARM64) from [Releases](https://github.com/ayangweb/EcoPaste/releases): `.deb` for Debian 13+ or Ubuntu 24.04 LTS+, the Arch `.pkg.tar.gz`, or the `.AppImage`. The native packages install to `/opt/ecopaste` with an `/usr/bin/ecopaste` link and an app-menu entry. Linux builds require GTK 4.14 or later, which excludes releases still on GTK 4.6–4.12 such as Ubuntu 22.04 and Debian 12; full desktop acceptance has been carried out on Ubuntu 26.04 LTS (x64), while Ubuntu 24.04 LTS is covered by CI build and runtime smoke checks. ARM64 packages are built and checked in CI for package metadata and ELF architecture, but desktop runtime acceptance on ARM64 hardware or an emulated environment is still pending.
2. Launch EcoPaste — it stays in the system tray, which requires a StatusNotifier host.
3. On Wayland, the system compositor may ask you to confirm the global shortcuts (`Alt+C` and `Alt+X`) when they are first registered.

Or install from a shell on Debian/Ubuntu or Arch (the script picks the x64 or ARM64 package from `uname -m`; requires `curl` and root or `sudo`):

```bash
curl -fsSL https://github.com/ayangweb/EcoPaste/releases/latest/download/install.sh | sh
```

Linux builds require GTK 4.14 or later as well as the X11 libraries `libx11`, `libxfixes` and `libxtst`; the `.deb` and Arch packages declare GTK 4.14+ and these libraries so package managers reject older releases. Sound effects also require GStreamer (`gstreamer1.0-plugins-base` and `gstreamer1.0-plugins-good` on Debian/Ubuntu; `gst-plugins-base` and `gst-plugins-good` on Arch); without it the rest of EcoPaste still works and sound effects are unavailable. The AppImage requires FUSE (on Ubuntu 24.04+ install `libfuse2t64`), or you can run it with `--appimage-extract-and-run`. On Wayland, install the optional `libgtk4-layer-shell0` (Ubuntu 25.04+ or Debian 13+) or `gtk4-layer-shell` (Arch) to dock the panel at the top of the main screen; without it, or on GNOME without layer-shell support, the panel opens as a normal centered window. Linux does not require Accessibility permission.

On X11, clipboard capture (including rich text), paste injection, foreground-app detection and global shortcuts work as on the other platforms. On Wayland:

- Background capture uses the compositor's data-control protocol when available (`ext-data-control` or `wlr-data-control`, for example on Sway and KDE KWin). GNOME Mutter does not provide it, so EcoPaste falls back to the Xwayland clipboard bridge when Xwayland and `DISPLAY`/`XAUTHORITY` are available; without either, copies made in other apps are not recorded and rich text is written as plain text.
- The foreground app cannot be identified, so source app rules only apply where the app can be identified, and desktop-level paste injection is unavailable: Return or double-click copies the entry and hides the panel.

Upgrading from EcoPaste 1.x? History (including groups), settings and app exclusions are imported automatically on first launch. Old `.ecopastebak` backups and saved window state are not imported.

## Default shortcuts

| Action | macOS | Windows | Linux |
| --- | --- | --- | --- |
| Open or hide the clipboard panel | `⌥C` | `Alt+C` | `Alt+C` |
| Open settings | `⌥X` | `Alt+X` | `Alt+X` |
| Move through history | `↑` / `↓`, Page Up/Down, Home/End | `↑` / `↓`, Page Up/Down, Home/End | `↑` / `↓`, Page Up/Down, Home/End |
| Paste the selected entry | Return / `⌘V` | Enter / `Ctrl+V` | Enter / `Ctrl+V` |
| Paste one of the first ten visible entries | `⌘1`–`⌘0` | `Ctrl+1`–`Ctrl+0` | `Ctrl+1`–`Ctrl+0` |
| Preview the selected entry | Space | Space | Space |
| Copy / copy as plain text | `⌘C` / `⌥⌘C` | `Ctrl+C` / `Ctrl+Alt+C` | `Ctrl+C` / `Ctrl+Alt+C` |
| Open link or mail address, or reveal in Finder / File Explorer / file manager | `⌘O` | `Ctrl+O` | `Ctrl+O` |
| Favorite / pin | `⌘D` / `⌘T` | `Ctrl+D` / `Ctrl+T` | `Ctrl+D` / `Ctrl+T` |
| Edit note | `⌘M` | `Ctrl+M` | `Ctrl+M` |
| Create a group | `⌘N` | `Ctrl+N` | `Ctrl+N` |
| Pin the panel | `⌘P` | `Ctrl+P` | `Ctrl+P` |
| Focus search | `⌘F` | `Ctrl+F` | `Ctrl+F` |
| Shortcut reference | `⌘K` | `Ctrl+K` | `Ctrl+K` |
| Delete the selected entry | `⌫` | `Delete` | `Delete` |
| Close the panel or preview | Esc | Esc | Esc |

Both global shortcuts can be re-recorded in Settings. On Linux Wayland, the compositor may show a confirmation dialog when shortcuts are changed, and paste actions (Enter or Ctrl+V, or double-click) copy the entry and hide the panel instead of injecting a paste.

## Data on disk

The data folder uses the same layout on all platforms:

```text
db/                # SQLite database
resources/         # Image, app icon and file icon cache
config/
└── settings.json  # Preferences
state/             # Panel and window state
logs/              # Logs
```

On macOS it lives under `~/Library/Application Support/com.ayangweb.eco-paste/`; on Windows under `%LocalAppData%\com.ayangweb.eco-paste\`; on Linux under `$XDG_DATA_HOME/com.ayangweb.eco-paste/` (default `~/.local/share/com.ayangweb.eco-paste/`). Release builds use `prod/` and development builds use `dev/` on all three platforms.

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