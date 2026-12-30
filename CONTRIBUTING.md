# Contributing to EcoPaste

English | [简体中文](./CONTRIBUTING.zh-CN.md)

Thanks for taking the time to improve EcoPaste. It is a native clipboard manager written in Go on top of NSGo: macOS uses AppKit views and system services, while Windows and Linux share NSGo's official UI components under `internal/desktopui`. The notes below keep the codebase small, native and predictable — please follow them for any change, including small fixes.

## Scope

- **macOS, Windows and Linux**: macOS 13 Ventura or later (Apple Silicon and Intel), Windows 10/11 (x64 and ARM64), and Linux (x64 and ARM64) with GTK 4.14 or later (Ubuntu 24.04 LTS+/Debian 13+ `.deb`, Arch `.pkg.tar.gz`, `.AppImage`). X11 is the complete Linux baseline; Wayland capability and limitations are documented in [`docs/platforms/linux.md`](./docs/platforms/linux.md). ARM64 packages are built and verified for package metadata and ELF architecture in CI, while desktop runtime acceptance on ARM64 hardware or an emulated environment is still pending. Keep changes within these platform boundaries.
- **Native UI only**: AppKit controls on macOS; NSGo's official `ui`/`desktop` components for the shared Windows/Linux UI. Do not introduce WebViews, React, CSS-based UI, or third-party cross-platform widget layers, and do not copy AppKit views into the shared UI.
- **One complete unit per change**: ship a complete, testable capability instead of a partially wired feature.

## Prerequisites

- macOS 13 Ventura or later with Xcode Command Line Tools (`xcode-select --install`), Windows 10/11 (x64 or ARM64), or a Linux (x64 or ARM64) desktop with GTK 4.14 or later (Ubuntu 24.04 LTS+, Debian 13+, or Arch Linux) and the X11 libraries `libx11`, `libxfixes` and `libxtst`; sound effects additionally need GStreamer (`gstreamer1.0-plugins-base` and `gstreamer1.0-plugins-good` on Debian/Ubuntu, `gst-plugins-base` and `gst-plugins-good` on Arch). Ubuntu 24.04 CI installs `libgtk-4-1 libx11-6 libxfixes3 libxtst6 xvfb xclip x11-utils dbus dbus-daemon` and runs a headless GTK/X11 clipboard smoke test; full desktop acceptance is performed on Ubuntu 26.04 LTS (x64).
- Go matching `go.mod` — currently **1.27.5 or newer**.
- NSGo CLI pinned to the same version as `go.mod` — currently **v0.8.0**.
- Task (go-task) — currently **v3.55.0**.
- No CGO: every command runs with `CGO_ENABLED=0`.

## Local development

```bash
git clone https://github.com/ayangweb/EcoPaste.git
cd EcoPaste

CGO_ENABLED=0 go install github.com/nsgo-dev/nsgo/cmd/nsgo@v0.8.0
go install github.com/go-task/task/v3/cmd/task@v3.55.0

task help        # list every task
task dev         # run the app with the development identity
task build-dev   # build the development app under build/dev/
```

Tasks are defined in `Taskfile.yml` and run with Task (go-task), so no `make` installation is required and the same commands work on macOS, Linux and Windows. Tasks marked as macOS in `task --list` (for example package size reporting) still need macOS tooling and the NSGo CLI. If `task` is not found after `go install`, add the Go bin directory (`go env GOPATH` + `/bin`) to `PATH`; Homebrew (`brew install go-task`) and winget (`winget install Task.Task`) are alternatives.

A development run uses app ID `com.ayangweb.eco-paste.dev` and writes only to `~/Library/Application Support/com.ayangweb.eco-paste/dev` on macOS, `%LocalAppData%\com.ayangweb.eco-paste\dev` on Windows, or `$XDG_DATA_HOME/com.ayangweb.eco-paste/dev` (default `~/.local/share/com.ayangweb.eco-paste/dev`) on Linux. On macOS it refuses to start with the release bundle ID, so a checkout never shares LaunchServices state, a login item or clipboard history with an installed release. Use `ECOPASTE_HOME=/path/to/scratch` to isolate a run even further.

`task build` builds the release identity. Keep it for release verification; daily work belongs on `task dev` or `task build-dev`.

## Project layout

| Path | Responsibility |
| --- | --- |
| `cmd/ecopaste/` | Entry point, `nsgo.yaml` packaging configuration |
| `internal/app/` | macOS application wiring, window lifecycle, service assembly |
| `internal/ui/` | macOS AppKit views and event forwarding |
| `internal/desktopapp/` | Windows/Linux shared desktop assembly: lifecycle, services and window routing |
| `internal/desktopui/` | Windows/Linux shared NSGo UI views |
| `internal/presentation/` | Pure data contracts shared by all platforms |
| `internal/native/macos/` | AppKit/CoreGraphics bridge — a leaf layer |
| `internal/native/windows/` | Win32 clipboard, paste injection and icon bridge — a leaf layer |
| `internal/native/linux/` | X11 clipboard, rich text and XTEST bridge, plus Wayland data-control and XDG portal integration — a leaf layer |
| `internal/clipboard/` | Watcher, representation choice, write-back, deduplication, sensitive content |
| `internal/database/` | SQLite schema initialization, validation and repositories |
| `internal/settings/` | Settings model, patch merging, persistence |
| `internal/sourceapp/` | Source application identification and per-app policies |
| `internal/backup/` | `.ecopastebak` export and import |
| `internal/storage/` | Data roots, image and icon storage |
| `internal/keystroke/` | Paste injection (platform implementations) |
| `internal/menu/`, `internal/tray/`, `internal/shortcut/` | Menus, status item, global hotkeys |
| `internal/update/` | Built-in NSGo updater entry |
| `internal/i18n/` | Chinese and English catalogs |
| `internal/boundedcache/` | In-memory bounded cache |
| `internal/logging/`, `internal/permission/` | Logging and privacy permissions |

Dependency direction is one-way: `cmd` → `app`/`desktopapp` → domain modules. `native` never reads the database, writes settings or drives UI; `ui`/`desktopui` never touch SQLite, the filesystem or raw platform pointers.

## Go conventions

- CGO is disabled. Do not add dependencies that require it.
- Wrap errors with context: `fmt.Errorf("...: %w", err)`. Keep user-facing messages separate from technical detail.
- IO, database, network and external commands take a `context.Context` and respect cancellation.
- Do not `panic` on expected errors; return them and handle them at the entry point.
- Shared state is protected by a channel or an explicit lock. Every goroutine needs an owner and a shutdown path.
- Database writes go through a single writer or a controlled connection; never run long transactions on the UI main thread (the AppKit main thread on macOS).
- Prefer explicit structs, enums and `time.Time` over untyped `any` and stringly-typed values.
- Files are 300–500 lines as a working target and must be split past 600 lines, except generated code, data tables and schema upgrade definitions.
- Write comments that explain *why*, never comments that restate the code. No stage numbers, ticket IDs or stale references.
- Do not add abstractions, compatibility shims or optimizations that the current change does not need.

## Native UI conventions

### macOS (AppKit)

- **AppKit first.** Use `NSSearchField`, `NSSegmentedControl`, `NSPopUpButton`, `NSSwitch`, `NSButton`, `NSTableView`, `NSImageView`, `NSMenu`, `NSStatusItem`, `NSVisualEffectView` and semantic colors such as `NSColor.labelColor`. No hardcoded light/dark values.
- **No WebView, React, Ant Design, UnoCSS or CSS.**
- **One input style.** All text fields reuse `internal/native/macos/text_input.go` (`textInput`) and the shared chrome in `settings_input_chrome.go` / `input_chrome.go`. Do not hand-draw borders, radii or hover/focus colors, and do not use bezeled `NSTextField` as an inline input.
- **One popover path.** Build every popover with `popover.go` (`newPopoverContentView`, `newPopoverController`, `setPopoverContentSize`, `showPopover`). Never rewrite the content view origin — AppKit owns it; change size only.
- **One transition.** Custom hover/focus states use `newTransition` from `internal/native/macos/transition.go` with `blendColors` / `fadeColor`. Do not add local easing functions or frame timers. Native controls keep their own animation.
- **Accessibility:** custom views provide `accessibilityLabel`, `accessibilityRole` and `accessibilityHelp`; keep keyboard navigation and Reduce Motion working.
- **Icons:**
  - Clipboard panel functional icons come from `nsgo-iconify` — Tabler as the main set, Lets Icons for the pin. Keep 24×24 viewBox, 2px stroke, round caps, rendered at 16pt through `clipboardIconImage`.
  - Settings display icons use `nsgo-icons-kubai`; settings functional icons use SF Symbols.
  - Never hand-draw icon paths or inline SVG into business code, and never add another third-party icon library.
- **Interaction states** must transition smoothly; verify the real hover, focus and pressed states on a Mac, not only via compilation.

### Windows and Linux (shared NSGo UI)

- Use NSGo's official `ui` and `desktop` components in `internal/desktopui`; do not copy AppKit views into the shared UI or add a third-party widget layer.
- Keep the shared UI platform-neutral: platform services are injected through the narrow interfaces in `internal/desktopui/models.go`; platform-specific behavior lives in each platform's `internal/desktopapp` implementation or `internal/native/<platform>` (`windows` or `linux`).
- Follow [`docs/platforms/windows.md`](./docs/platforms/windows.md) and [`docs/platforms/linux.md`](./docs/platforms/linux.md) for the shared settings layout, interaction states, icon rules and platform-specific expectations. Display icons use `nsgo-icons-kubai`; clipboard functional icons reuse `nsgo-iconify` (Tabler and Lets Icons) the same way as macOS.
- Verify hover, focus, pressed, keyboard navigation, high-DPI and light/dark states on the target platform, not only via compilation.

## Settings and localization

Adding a setting means touching every layer:

1. `internal/settings/settings.go` — camelCase field, default in `Default()`, validation in `Update`.
2. The settings window — one control in the macOS settings window and the shared Windows/Linux settings pages (`internal/desktopui/settings_pages.go`), bound to its own path and placed in exactly one of the six categories (General, Appearance, Clipboard, Interaction, Data, About).
3. `TestSettingsModelAcceptsEveryVisiblePath`, `TestSettingsControlsEmitTheirOwnPath` and `TestEveryScalarSettingBelongsToOneCategory` must still pass, along with the shared settings layout tests in `internal/desktopui/settings_layout_test.go`.
4. Both locale catalogs: `internal/i18n/locales/zh-CN.json` and `en-US.json`.

Rules:

- Settings persist to `config/settings.json` with atomic `.tmp` + rename replacement; objects deep-merge, arrays are replaced.
- Never store clipboard contents in settings.
- Every user-facing string goes through `internal/i18n`; do not hardcode copy in views. English falls back to Chinese only as a safety net — always translate.
- Missing keys are caught by `TestCatalogsShareEveryKey`; keep the two catalogs structurally identical.

## Data rules

- **2.0.0 is the compatibility baseline.** It is also the first public release: the app reads and writes only the formats introduced in 2.0.0. Do not add aliases, fallbacks, dual parsers or version branches for anything else.
- Before the first public release, edit the initial schema in `internal/database` directly. After a release, add a schema upgrade and never rewrite the published one.
- Touch every `SELECT`, `INSERT`, `UPDATE`, `bind` and test struct when a schema changes.
- Keep the published contracts stable: `content_hash = blake3("<kind>:<content>")`, `updated_at` means last reuse (notes, favorites, pins and groups must not refresh it), image files are `<digest>.png` under `origin/<digest[:2]>/`.
- Never log clipboard contents, passwords, tokens or private keys; sensitive-content detection and redaction must stay testable.
- Backup passwords, the update signing private key (`NSGO_UPDATES_KEY`) and signing certificates never enter the repository, CI logs or test fixtures.

## Checks

Run the checks that match your change before asking for review.

| Change | Command |
| --- | --- |
| Any Go change | `task fmt`, `task vet`, `task test` |
| Concurrency, watcher, database workers | `task race` |
| NSGo views, windows, packaging | `task check`, `nsgo test cmd/ecopaste`, `task build-dev` |
| Settings, i18n, Changelog | `task verify`, `task changelog` |

`task verify` is the standard pre-commit gate: bilingual Changelog, `gofmt`, `go vet`, `go test`. CI runs the same checks on macOS, Windows and Linux (Ubuntu 24.04), plus `nsgo check` and a development build. On Windows and Linux, `task race` requires a working C toolchain; skip it when unavailable and say so in the pull request.

Formatting is not negotiable — `gofmt -l` must print nothing.

### Manual acceptance

Automated tests do not replace using the app on real hardware for the affected platform. Depending on your change, cover the relevant subset:

- Cold start, hot start, quit and relaunch.
- Global shortcut show/hide, menu bar (macOS) or tray menu (Windows and Linux), login item.
- Copy and paste of text, HTML, RTF, images and files; duplicate copies dedupe; pasting creates no capture loop.
- Search (single characters and long phrases), favorites, pins, notes, groups, cleanup.
- Space preview, drag-out, note editing, panel pinning and hide-on-blur.
- Custom data directory and backup export and import.
- Platform permissions and limits: Accessibility (and Full Disk Access for disk image previews) on macOS; no permission prompt on Windows; no Accessibility permission on Linux, with Wayland compositor confirmation for global shortcuts and the Wayland foreground-app and paste-injection limits documented in [`docs/platforms/linux.md`](./docs/platforms/linux.md).
- Light/dark appearance, Chinese/English, basic VoiceOver (macOS) or Narrator (Windows).

State what you actually verified, and what you did not, in the pull request.

## Commits and branches

- `master` is the protected baseline. Do not commit or push to it directly.
- Branch from `master` as `feat/<scope>`, `fix/<scope>`, `refactor/<scope>`, `docs/<scope>` or `chore/<scope>`.
- Commits follow Conventional Commits in a single line: `<type>(<scope>): <summary>`.
- One commit per independent feature, release step or verifiable fix. Do not accumulate unrelated changes.
- `summary` is imperative and describes the outcome — no "update code", "fix bug" or "wip".
- Do not mix unrelated formatting, dependency bumps or historical cleanup into a feature commit.
- Do not commit build artifacts, user data, logs, backups or local scratch files.
- The maintainer reviews the changes before committing and pushing. Opening a pull request is not permission to merge it.

## Changelog

`CHANGELOG.md` is the English release history and `CHANGELOG.zh-CN.md` is the Chinese mirror. They must match version by version, section by section and entry by entry. Pull requests do not edit either file directly; the release maintainer folds `changelog.d/` fragments into both changelogs when releasing.

- Changelogs are user-facing and record only important features, new capabilities and major improvements that matter to end users. Ordinary bug fixes, internal refactors, UI tweaks, code optimizations and temporary issues stay out; only fixes with significant user impact (crash, data loss, security or compatibility) are merged into one user-facing entry. See `AGENTS.md` §9 for the full guidelines.
- When a pull request contains a user-visible change, add one bilingual fragment under `changelog.d/`, for example `changelog.d/windows-panel-dpi.md` (concise lowercase kebab-case topic name; no PR number prefix is required):

  ```markdown
  ---
  type: fix
  ---

  EN: User-visible description of the change
  ZH: 对应的中文说明
  ```

  `type` is one of `feature`, `fix`, `perf`, `revert` or `upgrade`; `upgrade` maps to `⚠️ Upgrade Notice` and has no attribution. Write the description directly in user-facing terms without a list marker, Conventional Commits prefix, attribution, PR link or commit link. Multi-line descriptions are joined with a single space, and Markdown links must match between `EN` and `ZH`. See [`changelog.d/README.md`](./changelog.d/README.md) for the complete format.
- Optional front matter `commit: <40-character lowercase SHA>` selects the master commit used for attribution and ordering (for example when migrating an existing entry or a cherry-picked change). Otherwise the commit that first added the fragment on the current branch is used.
- If a follow-up pull request adjusts the same unreleased change, edit the existing fragment instead of adding another one; if the fragment is not on the default branch yet, cherry-pick it onto the follow-up branch first.
- Changelogs contain only released versions; there is no `Unreleased` placeholder section. Descriptions are authored in fragments during pull requests; fragment filenames do not need a PR number, and attribution (contributor, PR and commit links) is generated from the fragment commit's GitHub metadata when the release is folded, not written by hand in a PR. The folding command verifies every fragment commit is already in the current branch history before writing.
- Run `task changelog` after adding or editing a fragment. The check validates both rollup files and all fragments, and rejects direct edits to `CHANGELOG.md` or `CHANGELOG.zh-CN.md` in pull requests; maintainers can add the `changelog-rollup` label to a release rollup or migration PR to allow intentional Changelog edits.
- Section order is fixed: `✨ Features`, `🐛 Bug Fixes`, `⚡️ Performance`, `⏪ Reverts`, `⚠️ Upgrade Notice`. Chinese uses the existing mapped titles (`✨ 新功能`, `🐛 问题修复`, `⚡️ 性能优化`, `⏪ 回退`, `⚠️ 升级说明`).

## Release process (maintainers)

The automated release workflow builds and publishes macOS DMGs, Windows x64 and ARM64 setup installers, and Linux x64 and ARM64 packages (`.deb`, Arch `.pkg.tar.gz`, `.AppImage` with `.zsync` and `install.sh`).

1. Set `version` and `build_number` together in `cmd/ecopaste/nsgo.yaml`.
2. Fold pending fragments with `task changelog-release -- <version>` (optionally `--date YYYY-MM-DD`; use `--dry-run` to preview first). Review the diff of both changelogs and the generated attribution, then commit the release changelog rollup before tagging.
3. Run `task verify`.
4. Tag `v<version>` and push the tag. `.github/workflows/release.yml` then:
   - verifies the tag matches `nsgo.yaml`,
   - imports the macOS signing certificate (`MACOS_SIGNING_CERTIFICATE` and `MACOS_SIGNING_CERTIFICATE_PASSWORD`, generated once with `scripts/macos-signing-cert.sh`) into a temporary keychain, builds both macOS architectures with the fixed `EcoPaste Code Signing` identity, and verifies their designated requirement stays identifier + certificate,
   - builds Apple Silicon and Intel DMGs, Windows x64 and ARM64 setup installers, and Linux x64 and ARM64 DEB, Arch and AppImage packages plus `install.sh`,
   - merges and signs the macOS, Windows and Linux update manifests with `NSGO_UPDATES_KEY`, generates release notes from both Changelogs, runs the update preflight,
   - publishes the GitHub Release with a bilingual download table for the platforms and architectures actually built (`Windows 10+` label, `Linux`, `Ubuntu 24.04+` and `GTK 4.14+` on separate lines, Homebrew badge on the macOS row, Scoop badge on the Windows row).
5. Run `scripts/release-notes.sh` locally only for preview; do not hand-write release notes or keep `docs/releases/*.md`.

`NSGO_UPDATES_KEY`, `MACOS_SIGNING_CERTIFICATE` and `MACOS_SIGNING_CERTIFICATE_PASSWORD` exist only as GitHub Actions secrets. Never print them, commit them or paste them into an issue. Replacing the macOS signing certificate makes every user's Accessibility and Full Disk Access grants invalid once, so keep it stable.

## Pull requests

[`.github/PULL_REQUEST_TEMPLATE.md`](./.github/PULL_REQUEST_TEMPLATE.md) loads automatically for new pull requests on GitHub and is the canonical PR description format. PR titles follow Conventional Commits, for example `fix(clipboard): ...` or `feat(settings): ...`.

- Fill in the summary, motivation, concrete changes, related issues, change type, affected platforms, testing and review notes with real content. Delete sections or checklist items that do not apply instead of leaving empty headings or placeholders.
- Linking an issue and replying to its author are separate steps: link related issues in the PR description only and do not comment on or notify issue authors when opening a PR; the maintainer handles replies after confirming the PR is worth keeping.
- Provide visual evidence when it matters: UI or layout changes must include after screenshots; interaction or motion changes should include a GIF or video; bug fixes should include before/after screenshots. Non-UI changes can rely on test results and verification notes instead.
- Testing notes must be factual: state the platform, OS version and architecture, the commands you ran and their results, and what you verified manually — including paths you did not test. Add tests for new features and bug fixes, or explain why none were added.
- Put review focus, potential risks, new dependencies and follow-up work under "Review Notes". New dependencies must explain why they are needed, the alternatives considered and when they can be removed.
- When opening a PR with `gh pr create`, load the template with `--template .github/PULL_REQUEST_TEMPLATE.md` (or fill in the same sections manually), then replace the prompts and delete unused sections; do not leave raw template text in the description.

## Pull request checklist

- [ ] The diff is self-reviewed, scoped to a single purpose, and respects the supported-platform (macOS, Windows and Linux x64/ARM64; Linux limits in `docs/platforms/linux.md`) and native-UI boundaries.
- [ ] `task verify` passes; `task race` passes for concurrency, watcher or database changes; `task check` and `task build-dev` pass for view, window or packaging changes.
- [ ] New features and bug fixes include tests, or the PR explains why none were added.
- [ ] Affected documentation is updated (`docs/`, platform rules, README, CONTRIBUTING, ...).
- [ ] User-visible changes add a bilingual fragment under `changelog.d/` and `task changelog` passes (do not edit `CHANGELOG.md` / `CHANGELOG.zh-CN.md` directly); otherwise the PR explains why no fragment is needed.
- [ ] When UI strings or settings are involved, both `zh-CN.json` and `en-US.json` are updated and new settings fields are wired end to end: model, default, validation, UI control, category and tests (delete if not applicable).
- [ ] The affected paths were exercised manually on real hardware for the affected platform(s), and untested paths are called out.
- [ ] No clipboard contents, secrets, build artifacts, logs or local data appear in the diff.
- [ ] New dependencies were evaluated for license, supported platforms, CGO and size, and justified in the PR (delete if none).

## License and third-party assets

Contributions are accepted under the [Apache License 2.0](./LICENSE). New dependencies must be license-compatible, support the supported targets (macOS Apple Silicon/Intel, Windows x64/ARM64 and Linux x64/ARM64) without requiring CGO, and be pinned to an exact version. Evaluate maintenance activity, security record and bundled size before adding one, and record the reason in the pull request.

Display icons may come from `nsgo-icons-kubai`; functional clipboard icons come from `nsgo-iconify`. CC-BY icon sets require updating `NOTICE`, and any new attribution must be packaged into `THIRD_PARTY_NOTICES.txt` in the built app.
