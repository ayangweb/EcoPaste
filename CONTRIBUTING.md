# Contributing to EcoPaste

English | [简体中文](./CONTRIBUTING.zh-CN.md)

Thanks for taking the time to improve EcoPaste. It is a native macOS clipboard manager written in Go on top of NSGo and AppKit. The notes below keep the codebase small, native and predictable — please follow them for any change, including small fixes.

## Scope

- **macOS only**: Apple Silicon and Intel. Windows/Linux code, build targets and compatibility promises are out of scope.
- **Native UI only**: AppKit controls and system services. Do not introduce WebViews, React, CSS-based UI, or a cross-platform widget layer.
- **One complete unit per change**: ship a complete, testable capability instead of a partially wired feature.

## Prerequisites

- macOS 13 Ventura or later.
- Xcode Command Line Tools (`xcode-select --install`).
- Go matching `go.mod` — currently **1.27.5 or newer**.
- NSGo CLI pinned to the same version as `go.mod` — currently **v0.7.0**.
- Task (go-task) — currently **v3.55.0**.
- No CGO: every command runs with `CGO_ENABLED=0`.

## Local development

```bash
git clone https://github.com/ayangweb/EcoPaste.git
cd EcoPaste

CGO_ENABLED=0 go install github.com/nsgo-dev/nsgo/cmd/nsgo@v0.7.0
go install github.com/go-task/task/v3/cmd/task@v3.55.0

task help        # list every task
task dev         # run the app with the development identity
task build-dev   # build build/dev/EcoPaste.app
```

Tasks are defined in `Taskfile.yml` and run with Task (go-task), so no `make` installation is required and the same commands work on macOS, Linux and Windows. Tasks marked as macOS in `task --list` still need macOS tooling and the NSGo CLI. If `task` is not found after `go install`, add the Go bin directory (`go env GOPATH` + `/bin`) to `PATH`; Homebrew (`brew install go-task`) and winget (`winget install Task.Task`) are alternatives.

A development run uses bundle ID `com.ayangweb.eco-paste.dev` and writes only to `~/Library/Application Support/com.ayangweb.eco-paste/dev`. It refuses to start with the release bundle ID, so a checkout never shares LaunchServices state, a login item or clipboard history with an installed release. Use `ECOPASTE_HOME=/path/to/scratch` to isolate a run even further.

`task build` builds the release identity. Keep it for release verification; daily work belongs on `task dev` or `task build-dev`.

## Project layout

| Path | Responsibility |
| --- | --- |
| `cmd/ecopaste/` | Entry point, `nsgo.yaml` packaging configuration |
| `internal/app/` | Application wiring, window lifecycle, service assembly |
| `internal/ui/` | NSGo views: layout, state, event forwarding |
| `internal/presentation/` | Pure data contracts shared by app, UI and AppKit views |
| `internal/native/macos/` | AppKit/CoreGraphics bridge — a leaf layer |
| `internal/clipboard/` | Watcher, representation choice, write-back, deduplication, sensitive content |
| `internal/database/` | SQLite schema initialization, validation and repositories |
| `internal/settings/` | Settings model, patch merging, persistence |
| `internal/sourceapp/` | Source application identification and per-app policies |
| `internal/backup/` | `.ecopastebak` export and import |
| `internal/storage/` | Data roots, image and icon storage |
| `internal/keystroke/` | Paste injection |
| `internal/menu/`, `internal/tray/`, `internal/shortcut/` | Menus, status item, global hotkeys |
| `internal/update/` | Built-in NSGo updater entry |
| `internal/i18n/` | Chinese and English catalogs |
| `internal/boundedcache/` | In-memory bounded cache |
| `internal/logging/`, `internal/permission/` | Logging and privacy permissions |

Dependency direction is one-way: `cmd` → `app` → domain modules. `native` never reads the database, writes settings or drives UI; `ui` never touches SQLite, the filesystem or raw AppKit pointers.

## Go conventions

- CGO is disabled. Do not add dependencies that require it.
- Wrap errors with context: `fmt.Errorf("...: %w", err)`. Keep user-facing messages separate from technical detail.
- IO, database, network and external commands take a `context.Context` and respect cancellation.
- Do not `panic` on expected errors; return them and handle them at the entry point.
- Shared state is protected by a channel or an explicit lock. Every goroutine needs an owner and a shutdown path.
- Database writes go through a single writer or a controlled connection; never run long transactions on the AppKit main thread.
- Prefer explicit structs, enums and `time.Time` over untyped `any` and stringly-typed values.
- Files are 300–500 lines as a working target and must be split past 600 lines, except generated code, data tables and schema upgrade definitions.
- Write comments that explain *why*, never comments that restate the code. No stage numbers, ticket IDs or stale references.
- Do not add abstractions, compatibility shims or optimizations that the current change does not need.

## Native UI conventions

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

## Settings and localization

Adding a setting means touching every layer:

1. `internal/settings/settings.go` — camelCase field, default in `Default()`, validation in `Update`.
2. The settings window — one control, bound to its own path, placed in exactly one of the six categories (General, Appearance, Clipboard, Interaction, Data, About).
3. `TestSettingsModelAcceptsEveryVisiblePath`, `TestSettingsControlsEmitTheirOwnPath` and `TestEveryScalarSettingBelongsToOneCategory` must still pass.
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

`task verify` is the standard pre-commit gate: bilingual Changelog, `gofmt`, `go vet`, `go test`. CI runs the same checks plus `nsgo check` and a development build.

Formatting is not negotiable — `gofmt -l` must print nothing.

### Manual acceptance

Automated tests do not replace using the app on a real Mac. Depending on your change, cover the relevant subset:

- Cold start, hot start, quit and relaunch.
- Global shortcut show/hide, menu bar menu, login item.
- Copy and paste of text, HTML, RTF, images and files; duplicate copies dedupe; pasting creates no capture loop.
- Search (single characters and long phrases), favorites, pins, notes, groups, cleanup.
- Space preview, drag-out, note editing, panel pinning and hide-on-blur.
- Permission allow/deny, custom data directory, backup export and import.
- Light/dark appearance, Chinese/English, basic VoiceOver use.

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

`CHANGELOG.md` is the English source and `CHANGELOG.zh-CN.md` is the Chinese mirror. They must match version by version, section by section and entry by entry.

- Changelogs are user-facing and record only important features, new capabilities and major improvements that matter to end users. Ordinary bug fixes, internal refactors, UI tweaks, code optimizations and temporary issues stay out; only fixes with significant user impact (crash, data loss, security or compatibility) are merged into one user-facing entry. See `AGENTS.md` §9 for the full guidelines.
- Entries must come from real commits or PRs: the English entry summarizes the change in user-facing terms (the commit subject may be rewritten), the Chinese entry translates it, and both use the same contributor, PR and commit links in the format `Description - by @username in https://github.com/ayangweb/EcoPaste/pull/PR ([short](https://github.com/ayangweb/EcoPaste/commit/<full>))`, where GitHub auto-links the @mention and the bare PR URL. Verify contributors and PRs from Git and GitHub data; `scripts/changelog-attribution.sh <commit>` prints the suffix from GitHub metadata. Omit the PR or contributor part instead of guessing. Merge multiple commits of the same feature or fix into one entry.
- Section order is fixed: `✨ Features`, `🐛 Bug Fixes`, `⚡️ Performance`, `⏪ Reverts`, `⚠️ Upgrade Notice`. Chinese uses the existing mapped titles (`✨ 新功能`, `🐛 问题修复`, `⚡️ 性能优化`, `⏪ 回退`, `⚠️ 升级说明`).
- Keep pending changes under the `[Unreleased]` heading until the release is tagged; when releasing, rename it to `## [<version>](<release-url>) (YYYY-MM-DD)` in both files.
- Run `task changelog` after editing either file.

## Release process (maintainers)

1. Set `version` and `build_number` together in `cmd/ecopaste/nsgo.yaml`.
2. Update both Changelogs: verify every entry's contributor, PR and commit links, then rename the `Unreleased` heading to the release version and date.
3. Run `task verify`.
4. Tag `v<version>` and push the tag. `.github/workflows/release.yml` then:
   - verifies the tag matches `nsgo.yaml`,
   - builds Apple Silicon and Intel DMGs,
   - signs `nsgo-update.yaml` and the legacy Sparkle appcasts with `NSGO_UPDATES_KEY`, generates release notes from both Changelogs, runs the update preflight,
   - publishes the GitHub Release with a bilingual download table for the architectures actually built.
5. Run `scripts/release-notes.sh` locally only for preview; do not hand-write release notes or keep `docs/releases/*.md`.

`NSGO_UPDATES_KEY` exists only as a GitHub Actions secret. Never print it, commit it or paste it into an issue.

## Pull request checklist

- [ ] The change is scoped to one feature or fix and respects the macOS-only, native-UI boundaries.
- [ ] `task verify` passes; `task race` added for concurrency, watcher or database changes.
- [ ] `task check` and `task build-dev` pass for view, window or packaging changes.
- [ ] New or changed strings exist in both `zh-CN.json` and `en-US.json`.
- [ ] New settings fields are wired end to end: model, default, validation, UI control, category and tests.
- [ ] The affected paths were exercised manually on a real Mac, and untested paths are called out.
- [ ] User-visible changes update both Changelogs with verified contributor, PR and commit links, and the sync script passes.
- [ ] No clipboard contents, secrets, build artifacts, logs or local data appear in the diff.

## License and third-party assets

Contributions are accepted under the [Apache License 2.0](./LICENSE). New dependencies must be license-compatible, support Apple Silicon and Intel without CGO, and be pinned to an exact version. Evaluate maintenance activity, security record and bundled size before adding one, and record the reason in the pull request.

Display icons may come from `nsgo-icons-kubai`; functional clipboard icons come from `nsgo-iconify`. CC-BY icon sets require updating `NOTICE`, and any new attribution must be packaged into `THIRD_PARTY_NOTICES.txt` in the built app.
