# 07 · NSGo 与依赖升级记录

> 本文件记录依赖升级的依据与结论，按 `AGENTS.md` §4.1 对 NSGo 新 API/新特性做官方能力评估。
> 当前版本：**NSGo v0.8.0**（2026-12-30 完成升级）。此前的升级记录保留在下方，便于追溯版本与验证依据。

## 2026-12-30 · NSGo v0.8.0 与全部 Go 依赖升级

### 版本与来源

NSGo **v0.8.0** 发布于 **2026-12-28**，为最新正式版（非预发布），仍要求 Go **1.27.5**。依据为官方 [v0.8.0 release](https://github.com/nsgo-dev/nsgo/releases/tag/v0.8.0)、[CHANGELOG](https://github.com/nsgo-dev/nsgo/blob/v0.8.0/CHANGELOG.md)、模块缓存中的 v0.8.0 源码（`~/go/pkg/mod/github.com/nsgo-dev/nsgo@v0.8.0`）及与 v0.7.0 的源码 diff；核对时 GitHub API 曾限流，未使用 main 分支或 nightly 行为作为依据。

本地 CLI 已安装并统一到 `~/go/bin/nsgo` 与 `~/.local/bin/nsgo`（`which -a nsgo` 两处一致），`nsgo version` 输出 `nsgo v0.8.0`，与 `go.mod` 一致；安装命令为 `CGO_ENABLED=0 go install github.com/nsgo-dev/nsgo/cmd/nsgo@v0.8.0`。

### 破坏性变更与适配

| 官方变更 | 项目影响 | 处理 |
| --- | --- | --- |
| 移除 `ui.Text`/`Textf`/`Icon`/`IconOf` 及 `ui.Colored`/`Filled`/`Fixed` 等辅助 API | 共享 `internal/desktopui` 用它们拼装设置页、面板分组与预览中的文字/图标 | 新增 [`internal/desktopui/elements.go`](../../internal/desktopui/elements.go) 本地等价 helper（`uiText`/`uiTextf`/`uiIcon`/`uiIconOf`），替换 `controls.go`、`panel_groups.go`、`panel_preview.go`、`settings*.go` 中全部调用，保持原排版与图标观感。 |
| `ui.FocusRing`、`ui.Hovered` 去掉 `*core.Scope` 参数 | 共享设置页/控件焦点环调用 | 改为 `ui.FocusRing(n)` 等新签名。 |
| macOS 绘制操作 `DrawOp` 字段改方法 | `internal/native/macos/clipboard_icons.go` 设置/读取 `A`/`EvenOdd`/`Cap`/`Join`，预览 Popover 测试构造弧线与操作 | 改用 `A()`/`EvenOdd()`/`Cap()`/`Join()` 及测试中的 arc/op 方法。 |
| `ui.Toasts` Overlay 改为 `Topmost: true` | 面板通知 Toast 会盖住预览浮层，原“点击 Toast 后预览仍打开/被盖”测试假设变化 | `internal/desktopui/notices_test.go` 改为点击 Toast 关闭按钮后断言预览保持打开（`WaitFor history-preview-text`）。 |
| 非商店 macOS 包在无 `-sign` 或 `sign.identity` 时默认 unsigned | `task build-dev`/`task build` 原本隐式 ad hoc 签名，产物无法通过本地 `codesign --verify --deep --strict` | `Taskfile.yml` 的 macOS `build-dev`/`build` 增加 `-sign -`；`nsgo dev` 仍由 `macdev.go` 自动 ad hoc 签名，不改；`release.yml` macOS 已显式 `-sign "$MACOS_SIGN_IDENTITY"`。 |
| `nsgo i18n` 生成单行 catalog | `cmd/ecopaste/locales/catalog_gen.go` 过期，`nsgo check` 报错 | 在 `cmd/ecopaste` 运行 `nsgo i18n` 重新生成，仅 `textsEn`/`textsZhHans` 改为 `i18n.NewTextLines` 单行格式。 |
| `apple.info` 拒绝 NSGo 自写 key；`nsgo check` 窄化跨目标检查 | `cmd/ecopaste/nsgo.yaml` 与 `task check` 多目标检查命令 | `nsgo.yaml` 通过校验无需改；`task check` 仍显式传目标列表，macOS 两目标与 Windows/Linux 四目标均通过。 |
| `core.Color` 扩为 `uint64` 语义色、移除 `DeferredColor*`/`PaintDeferred`、移除 `Style.Box`/`ui.HStack`/`ui.Spacer`/`ui.Tabular`、`ui.CardStyle` 改值、`ui.Link.OnPress` 传 `core.PressEvent`、`core.View` wheel API、keyframe Fill、`Ref.Evaluate`、`nsgotest` 多处 API 变化 | 项目 UI 以 AppKit 原生控件为主，共享桌面页不使用这些组件/颜色 API；`nsgotest` 仅用到已适配的断言能力 | 无改动。 |

### 相关新能力与行为评估（AGENTS.md §4.1）

| 官方能力或修复 | 评估与决定 |
| --- | --- |
| `core.Color` 语义色、`SplitView`、richeditor 工具栏、DataTable、GPU compute/压缩与 CUDA 纹理、Terminal、WebView 新能力 | **不采用/不适用**：项目保持 AppKit 原生界面与现有共享桌面 UI，不引入这些组件与 GPU/Terminal/WebView 能力。 |
| `desktop.SetAppIcon`、`PanelOptions.Floating`、`WindowLevelScreenSaver`、Linux primary selection | **不采用**：应用图标与面板层级沿用现有 AppKit/NSWindow 实现，Linux 选区沿用现有 Wayland data-control/XWayland 桥；不改变已验收的窗口与剪贴板行为。 |
| `ClipboardOptions.HTML`/`Done`、`SaveOptions` 过滤、`Scope.PickMedia` 等 | **不采用**：macOS 保留自建 NSPasteboard 同步桥，Windows/Linux 保留自建富文本写回与既有文件选择路径。 |
| 纯 Go mountless DMG 打包 | **默认采用**：`nsgo build` 在 macOS 直接生成 DMG（本地双架构开发包验证产物存在；真实挂载安装与更新仍待发布验收）。 |
| 二进制增量补丁（`nsgo sign updates -patch-from`） | **不启用**：现有 `release.yml` 未使用 `-patch-from`，本轮不改变发布资产与更新清单格式；后续需要时再评估。 |
| `nsgo check -format json`、`FocusOnTyping`、`WatchBounds`、`WatchDirection`、`NewLinkedSignal`、`AppDirs` 等核心新能力 | 暂不采用或未接入；不为此扩大本轮升级范围。 |
| Updater/CLI 修复：跨进程更新锁、macOS bundle 原地替换、无 Xcode 图标回退、`nsgo sign updates` 清单 app ID 校验 | 随升级直接获得；`release.yml` 的 `nsgo sign updates -o ...` 三端清单合并无需额外 `-app`（清单自带 app ID 且合并校验一致），未改动发布流程。 |
| 安全加强：清单校验 app ID、镜像重验、下载长度上限、macOS helper 仅接受父应用请求并重验 staged bundle | 随升级直接获得，无项目代码改动。 |
| `nsgo i18n` 单行 catalog | 已采用并重新生成 `catalog_gen.go`。 |
| Toasts `Topmost: true` 行为变化 | 已适配共享 UI 测试，保持 Toast 与预览浮层的实际交互符合预期。 |
| Windows resource overlay 与全局小键盘热键 | 与 v0.7.0 源码核对：resource overlay 生成逻辑未变，保留 `Taskfile.yml`/`release.yml` 的 `-jobs 1` workaround（注释版本更新）；v0.8.0 Windows `globalSpecialKeys` 仍无小键盘虚拟键，保留 `numpad_hotkey.go` 与 `shell_hotkey_windows.go` 绕行。 |
| Linux 自动隐藏菜单栏修复（#5621、#5953） | v0.8.0 修复了自动隐藏菜单栏在菜单关闭后未隐藏及 Alt+首字母展开菜单的问题，删除 `trayicon_linux.go` 中过时的 v0.7.0 限制注释，并更新 `docs/platforms/linux.md` 当前限制描述；`MenuBarAutoHide` 下鼠标点击展开行为仍需 Linux 真机复验。 |
| 其他相关修复 | Apple 修复（macOS 27 titlebars/trays/privacy、autorelease pools，含 #6455 by @ayangweb）、Windows 修复（busy-file 重装/卸载 #6164 by @ayangweb）、Updater/CLI 修复随升级获得；Input 修复（insert/printscreen/f13–f20）不影响 Windows 小键盘结论。 |

### 全部 Go 依赖更新

以 `go get github.com/nsgo-dev/nsgo@v0.8.0` 与 `go mod tidy` 更新，`go.mod`/`go.sum` 变化如下：

| 依赖 | 更新前 | 更新后 | 本项目相关变化 |
| --- | --- | --- | --- |
| `github.com/nsgo-dev/nsgo` | v0.7.0 | **v0.8.0** | 直接依赖，见上。 |
| `github.com/lucasb-eyer/go-colorful`（间接） | v1.4.1 | **v1.5.0** | 仅经 NSGo TUI 后端 `gdamore/tcell/v3/color` 传递引用（`go mod why` 确认），桌面运行路径不经过；v1.5.0 调整 Okhsl/Okhsv、BlendHcl/BlendOkLch、OkLab/OkLch 矩阵等，项目未直接 import。 |
| `github.com/ncruces/go-strftime`（间接） | v1.2.2 | **v1.3.0** | 经 `database -> modernc.org/sqlite -> modernc.org/libc` 传递；仓库未直接调用 strftime，全量测试通过。 |
| `modernc.org/libc`（间接） | v1.83.2 | **v1.83.6** | SQLite 依赖链间接升级，见下兼容性例外；未新增直接依赖。 |

其余直接依赖均已是各自最新稳定版。`go list -m -u all` 仍列出 16 个非最新模块（`MoeForge/moego` alpha.3、`MoeForge/moejs` alpha.5、`dlclark/regexp2/v2`、`dop251/goja` 伪版本、`go-ole/go-ole`、`google/jsonschema-go`、`google/pprof` 伪版本、`saltosystems/winrt-go` 伪版本、`sirupsen/logrus`、`yuin/goldmark`、`zeebo/assert`、`golang.org/x/exp` 伪版本、`golang.org/x/tools`、`modernc.org/gc/v2`、`modernc.org/gc/v3`、`tinygo.org/x/espradio`），`go list -deps -test ./...` 对它们全部 0 命中；它们位于上游 build/test 边，不为它们新增根 require。

### libc 的明确兼容性例外

`modernc.org/sqlite v1.64.0` 的 `go.mod` 仍固定 `modernc.org/libc v1.80.1`；本项目沿用 2026-12-07 记录的兼容性例外，因 macOS `Xfsctl` 修复必须使用更新的 libc，不降回 v1.80.1，也不代表上游保证兼容。本轮在该例外内由 v1.83.2 更新到 v1.83.6（含 abi0 callbacks、darwin arm64 生成代码、exit_unwind、headers SDK、ccgo/v4 等传递变化），未新增直接依赖；真实 SMB/AFP 路径仍未验证，继续等待上游 SQLite 正式适配。

### 文档与配置同步

- `cmd/ecopaste/nsgo.yaml`：通过 v0.8.0 校验（`updates.key` 与 `legacy_appcasts` 不变）；`nsgo i18n` 重新生成 `cmd/ecopaste/locales/catalog_gen.go`。
- `Taskfile.yml`：macOS `build-dev`/`build` 增加 `-sign -`，保留 Windows `-jobs 1` workaround 并更新注释版本。
- `.github/workflows/check.yml`、`.github/workflows/release.yml`：NSGo CLI 升级为 `@v0.8.0`；发布流程的 `-sign "$MACOS_SIGN_IDENTITY"` 与三端 `nsgo sign updates` 无需额外改动。
- `CONTRIBUTING.md`、`CONTRIBUTING.zh-CN.md`：本地 CLI 安装命令更新为 `@v0.8.0`。
- `docs/platforms/macos.md`：说明非商店 macOS 构建默认 unsigned 及 `-sign -`，本地构建命令同步。
- `docs/platforms/linux.md`、`docs/platforms/windows.md`：当前 NSGo 版本、GTK 要求、更新策略与源码链接同步 v0.8.0；Linux 菜单栏限制按 v0.8.0 修复更新并标记真机复验；历史验收记录保留原版本。
- `docs/nsgo-migration/README.md`、`04-feature-parity-checklist.md`、`05-risk-register.md`、`09-message-system.md`、`10-permission-management.md`、`11-project-optimization.md`、`25-cross-platform-adaptation.md`、`26-linux-development-environment.md`：当前版本表述同步 v0.8.0；`02`/`03`/`19`/`25-updater-signing-migration`/`27` 等历史日期记录保留原版本。
- `internal/desktopapp/trayicon_linux.go`、`internal/desktopapp/shell_hotkey_windows.go`、`internal/native/windows/numpad_hotkey.go`：注释版本同步 v0.8.0，删除 Linux 过时限制说明。
- `README.md`/`README.zh-CN.md`：无 NSGo 版本正文可改（仅保留英文版 Awesome NSGo 徽章）。

### 验证结果

本地环境为 Go `1.27.5 darwin/arm64`，NSGo CLI `v0.8.0`（`~/go/bin/nsgo` 与 `~/.local/bin/nsgo` 一致）：

- `gofmt -l $(git ls-files --cached --others --exclude-standard '*.go')`：空输出（通过）。
- `git diff --check`：通过。
- `CGO_ENABLED=0 go vet ./...`、`CGO_ENABLED=0 go build ./...`：通过。
- `CGO_ENABLED=0 go test ./... -count=1`：全部通过。
- `CGO_ENABLED=1 go test -race ./... -count=1`：全部通过。首次运行发现 `internal/desktopui` 的 `TestSettingsSourceAppsRulesPopoverCombinesRules` 竞态，根因是测试 `fakeSettings.Load` 返回的 `Apps` 切片与测试回调并发写入共享底层数组；改为返回 `Apps`/`Shortcuts` 快照副本后，定向与全量 race 均通过。
- `go mod verify`：`all modules verified`；`go mod tidy -diff`：无输出（通过）。
- `govulncheck v1.11.0 ./...`：`No vulnerabilities found`（漏洞库更新于 2026-12-16；仅代表当前目标与可达代码）。
- `staticcheck ./...`：退出码 1，报告 57 条既有告警（`internal/desktopapp` 等未改动文件的 `U1000` 及 `internal/ui/history_actions.go` 的 `S1023`）；在临时 HEAD worktree 复现同样 57 条、diff 完全一致，本次改动未新增告警。该命令不在 `task verify` 门禁内。
- `nsgo check -target macos_arm64,macos_x64 cmd/ecopaste` 与 `nsgo check -target windows_x64,windows_arm64,linux_x64,linux_arm64 cmd/ecopaste`：均通过（含 catalog 与各目标 vet）。
- `nsgo test cmd/ecopaste`：`0 passed, 0 failed, 0 skipped`（正常退出，不计作额外 UI 验收）。
- `task verify`、`task check`、`task changelog`、`task fmt`：均通过。
- `task build-dev`（实际执行 `nsgo build -id com.ayangweb.eco-paste.dev -output build/dev -sign - -target macos_arm64,macos_x64 cmd/ecopaste`）：通过，产物位于 `cmd/ecopaste/build/dev/`（2.4.1，arm64 22.1 MB、x64 23.9 MB，并生成两架构纯 Go DMG 与 `nsgo-update.yaml`；无 `NSGO_UPDATES_KEY` 时的 unsigned appcast / 清单警告属预期）。
  - 两架构 `.app` 的 `codesign --verify --deep --strict` 均通过，`Signature=adhoc`、`Identifier=com.ayangweb.eco-paste.dev`、`CFBundleShortVersionString=2.4.1`，`Info.plist` 的 `SUPublicEDKey` 与 `nsgo.yaml` 一致，可执行文件架构分别为 arm64 与 x86_64。
  - arm64 DMG 经 `hdiutil attach -readonly` 成功挂载，内含 `EcoPaste.app`（Bundle ID 与 arm64 架构符合预期）；`nsgo-update.yaml` 含 `app: com.ayangweb.eco-paste.dev`、版本 2.4.1 与 arm64/x64 两个 dmg 目标的大小和 SHA-256。

未验证项：未做真实设备手工验收（macOS 面板/托盘/快捷键/剪贴板交互，Windows/Linux 真机桌面与安装器，Linux 自动隐藏菜单栏鼠标点击展开复验，Intel Mac 真机运行）；本地无 `NSGO_UPDATES_KEY`，未做真实签名发布、更新预检与端到端更新安装验收；CI 未实际运行；libc 兼容性例外涉及的 SMB/AFP 路径未验证。

## 2026-12-18 · NSGo v0.7.0 与全部 Go 依赖升级

### 版本与来源

GitHub Releases 与 Go module 元数据确认最新正式版为 **v0.7.0**，发布于 **2026-12-17**，非预发布；仍要求 Go **1.27.5**。本地 CLI 已安装并统一到 `~/go/bin/nsgo` 与 `~/.local/bin/nsgo`，`nsgo version` 输出 `nsgo v0.7.0`，与 `go.mod` 一致。

评估依据为官方 [v0.7.0 release](https://github.com/nsgo-dev/nsgo/releases/tag/v0.7.0)、[CHANGELOG](https://github.com/nsgo-dev/nsgo/blob/v0.7.0/CHANGELOG.md)、[更新架构文档](https://github.com/nsgo-dev/nsgo/blob/v0.7.0/docs/architecture/updates.md)、[发布文档](https://github.com/nsgo-dev/nsgo/blob/v0.7.0/docs/public/zh/building/publishing.md)、[`updater/updatekey`](https://github.com/nsgo-dev/nsgo/blob/v0.7.0/updater/updatekey/updatekey.go)、[`updater`](https://github.com/nsgo-dev/nsgo/blob/v0.7.0/updater/updater.go) 与 [`cmd/nsgo/updates.go`](https://github.com/nsgo-dev/nsgo/blob/v0.7.0/cmd/nsgo/updates.go)，并对照 v0.6.0 源码核实密钥格式。完整签名与迁移结论见 [25-updater-signing-migration.md](./25-updater-signing-migration.md)。

### 破坏性变更与行为变化评估

| 官方变更 | 项目影响 | 处理 |
| --- | --- | --- |
| 移除 Sparkle.framework 与 WinSparkle，桌面端改用 NSGo 内置直连更新器（`nsgo-update.yaml` 签名清单、分块下载与大小/SHA-256 校验） | 原 `core.CheckForUpdates` 的 Sparkle 原生流程不再存在；`internal/native/macos.Activate` 无调用方 | `internal/update/update.go` 改为调用 `updater.Check(cx)`；删除 `Activate` 及旧更新文案/Toast 分支，补齐 NSGo 自带提示的中英文注册。 |
| 更新签名沿用 Ed25519，并可选用 `mldsa65-ed25519` 混合签名；`NSGO_UPDATES_KEY` 支持多私钥 | 现有 `updates.key` 与 GitHub Secret 格式兼容 | **不生成或替换密钥**；`nsgo.yaml` 保留原公钥并显式设置 `legacy_appcasts: true`，保证 v2.0.0 Sparkle 用户可升级。 |
| `nsgo build` 写出 `nsgo-update.yaml`、旧版 appcast，并在长说明时写 `nsgo-update-notes-*.md` | 发布工作流原先只上传 appcast，未上传新清单/说明，也未做更新预检 | CI 安装 v0.7.0；构建后校验 `SUPublicEDKey`、`nsgo-update.yaml`、appcast 并执行 `nsgo publish preflight updates cmd/ecopaste`；发布资产增加清单与说明文件。 |
| NSGo 组件按应用语言目录解析文案，新增 `i18n.SetApp(catalog)` | 内置 `updater.Check` 提示若不注册会落回 NSGo 默认语言 | `internal/i18n` 的 `init` 调用 `nsgoi18n.SetApp(catalog)`；删除不再使用的旧更新 key 与两语言条目，保留设置失败用的 `update.checkFailed.*`。 |
| `nsgotest.WaitUntil` 在无 manualFrames 时推进虚拟时钟 | `internal/app/hotkeys_registration_test.go` 的 `runSettingsWorker` 用 `WaitUntil` 等待 worker 时推进了音效播放，导致 `TestSoundSelectionAndBurstPlayback` 失败 | 改为轮询 worker channel + `app.Settle()` + 1ms 真实 sleep，不再推进虚拟时间。 |
| 发布预检新增 `nsgo publish preflight updates`，检查清单签名、目标包摘要/大小及 legacy appcast | 可在上传前拦截清单/appcast/包不一致 | 接入 `release.yml`；本地无 `NSGO_UPDATES_KEY`，真实签名预检留待 CI/发布验收。 |

### 相关新能力与行为评估（AGENTS.md §4.1）

| 官方能力 | 评估与决定 |
| --- | --- |
| 内置更新器（`updater.Check`/`Status`/`Find`/`Download`/`Install`/`InstallOnQuit`、说明读取） | **采用默认 `updater.Check`**，用官方原生提示替换 Sparkle 窗口与自建 loading Toast；保持“不恢复独立 WebView 更新窗口”的产品决策。无头 API 自定义窗口路径已核实并记录，暂不自绘更新界面。 |
| 自定义更新界面不影响安全校验 | 核实 `Find`/`Download`/`Install` 仍经核心清单签名、大小/SHA-256 与 macOS codesign/Team ID/Bundle ID/build 校验；界面与密钥无耦合。 |
| `legacy_appcasts` 与 Sparkle 偏好迁移 | 默认 true 已满足历史升级；显式写入 `nsgo.yaml` 防误关；旧用户自动检查/下载偏好由 NSGo 首次启动迁移到自己的存储。 |
| 混合 ML-DSA-65 + Ed25519 密钥 | 可选抗量子升级路径，非强制；会要求新密钥与过渡版本，当前不采用，步骤记录在 25。 |
| 运行时 `updater.Configure`、多私钥 `NSGO_UPDATES_KEY`、镜像、发布渠道/分阶段推送、`nsgo sign updates`/`sign feed` | 当前单渠道、直接 GitHub 发布不需要；`Configure` 的多公钥能力作为未来密钥轮换方案保留，不提前引入配置。 |
| 说明本地化与外部说明文件 | 当前 `scripts/release-notes.sh --mode appcast` 生成单个双语文件，`nsgo build` 在超过内联上限时写 `nsgo-update-notes-*.md` 并自动纳入清单；本轮上传该旁文件。后续若需真正分语言说明，再拆 `localized_notes`，不阻塞升级。 |

### 全部 Go 依赖更新

以 `go get github.com/nsgo-dev/nsgo@v0.7.0 golang.org/x/crypto@v0.62.0 github.com/ncruces/go-strftime@v1.2.2` 与 `go mod tidy` 更新：

| 依赖 | 更新前 | 更新后 | 本项目相关变化 |
| --- | --- | --- | --- |
| `github.com/nsgo-dev/nsgo` | v0.6.0 | **v0.7.0** | 见上。 |
| `golang.org/x/crypto` | v0.61.0 | **v0.62.0** | 直接依赖补丁升级，现有备份加密与测试通过。 |
| `github.com/ncruces/go-strftime`（间接） | v1.2.1 | **v1.2.2** | 间接依赖补丁升级。 |

其余直接依赖已是各自最新稳定版。`go list -m -u all` 仍列出 11 个非最新模块（`MoeForge/moego` alpha.3、`dlclark/regexp2/v2`、`dop251/goja` 伪版本、`google/jsonschema-go`、`google/pprof` 伪版本、`yuin/goldmark`、`zeebo/assert`、`golang.org/x/tools`、`modernc.org/ccgo/v4`、`modernc.org/gc/v2`、`modernc.org/gc/v3`），`go list -deps -test ./...` 对它们全部 0 命中；它们位于上游 build/test 边，不为它们新增根 require。

### 文档同步

- `cmd/ecopaste/nsgo.yaml`：保留 `updates.key`，注释说明迁移前不得轮换，新增 `legacy_appcasts: true`，更新本地化注释。
- `.github/workflows/check.yml`、`.github/workflows/release.yml`：NSGo CLI 升级到 v0.7.0；发布上传 `nsgo-update.yaml`、`nsgo-update-notes-*.md`；新增 `SUPublicEDKey`、清单与 appcast 校验及 `nsgo publish preflight updates`。
- `README.md`、`README.zh-CN.md`、`CONTRIBUTING.md`、`CONTRIBUTING.zh-CN.md`、`docs/platforms/macos.md`、`docs/nsgo-migration/README.md`、`04/05/09/10/11/15` 等当前状态文案已同步；`02/03/19` 保留历史记录并加注指向 07/25。
- 新增 [25-updater-signing-migration.md](./25-updater-signing-migration.md)，记录密钥兼容、历史升级、跨平台证书、自定义界面与密钥轮换方案。
- `scripts/measure-package-size.py` 将缺失的 `Sparkle.framework` 记为 0 B，修复 v0.7.0 构建在 CI 体积统计步骤的失败，历史基线仍可比较。

## 2026-12-12 · NSGo v0.6.0 与全部 Go 依赖升级

### 版本与来源

GitHub Releases 与 Go module 元数据确认最新正式版为 **v0.6.0**，发布于 **2026-12-10**，非预发布。该版本要求 Go **1.27.5**；本地工具链为 `go1.27.5 darwin/arm64`。README、CI 与本地 CLI 已同步到 v0.6.0，仍只使用固定 tag。

评估依据为官方 [v0.6.0 release](https://github.com/nsgo-dev/nsgo/releases/tag/v0.6.0)、[CHANGELOG](https://github.com/nsgo-dev/nsgo/blob/v0.6.0/CHANGELOG.md)、模块 `go.mod` 与已下载的 v0.6.0 源码（[`core/updates.go`](https://github.com/nsgo-dev/nsgo/blob/v0.6.0/core/updates.go)、[`internal/driver/mount.go`](https://github.com/nsgo-dev/nsgo/blob/v0.6.0/internal/driver/mount.go)），不以 main 分支或 nightly 行为作为依据。

### 破坏性变更评估

| 官方变更 | 项目影响 | 处理 |
| --- | --- | --- |
| `core.Scope.CheckForUpdates` 由 `(background bool, done)` 改为 `core.UpdateRequest` | 唯一调用在 `internal/update/update.go` 的手动检查 | 改为 `core.UpdateRequest{Background: false}`，保持只在“检查更新”菜单触发、非后台检查，回调与提示流程不变。 |
| `MountItem.Data` 由字段改为方法 `Data() any` | `internal/ui/settings_notices_test.go` 读取通知负载 | 测试改为 `item.Data()`；生产代码未使用该字段。 |
| Go 1.27.5 下限 | `go.mod` 的 `go` 指令为 1.27.4 | `go get` 自动升到 1.27.5；CI 使用 `go-version-file` 选取。 |
| `core.Keyframes`、`RSXform`/`DrawAtlas`、`CanvasMesh`、`KeyLabel` 语言参数 | 项目未使用 canvas 动画、图集、网格与快捷键标签 | 无改动。 |
| `project.MiniGameSubpackage`/`MatchMiniGameResource` 重命名、`ParseCapabilities` 移除、`WebConfig.Offline` 结构变化 | 项目不读 `project.Config`，也不构建小程序或 web | 无改动。 |
| TSX 移出独立模块、`ui.Menu` 等移除 `Presentation`、`ui.Switch.Variant` 移除、`ui.SetAdapt` 改为显式启用、`TextSelection.Bounds`、`ShellTab.TestID` 变化 | UI 全部由 AppKit 原生控件构成，不使用 NSGo 视图组件、TSX 或文本选择 | 无改动；不调用 `ui.SetAdapt`，macOS 桌面样式保持。 |

### 相关新能力与行为评估（AGENTS.md §4.1）

| 官方能力或修复 | 评估与决定 |
| --- | --- |
| macOS 面板在 `Show()` 前保留显式 `desktop.SetWindowFrame`（#2839） | 本项目面板定位由 AppKit 同步 `setFrameOrigin:` 完成（`internal/native/macos/panel_placement.go`），不经过 NSGo 的 panel frame 命令；保留现有定位路径。 |
| 托盘 `HideOnBlur` 面板的 blur guard（#2875），点击托盘图标关闭而非重开 | 剪贴板面板由托盘点击切换并失焦隐藏，此修复直接相关；采用框架行为，托盘真机回归。 |
| macOS `FrameAt` 保持全刷新率、文本/画布 backing store 滚动释放、系统探针延迟、release tree-shaking | 正向性能与内存改进，无应用侧代码改动；构建产物需重新测量体积。 |
| `desktop.PanelOptions.Frame`/`NoAnimation`、`Window.Frame`、`desktop.Capabilities`、`WatchPointer`、`ScreenPosition` | 新能力，不采用；现有 AppKit 定位、面板动画与窗口状态契约保持不变。 |
| `updater.SetChannel`、`nsgo build -release-channel`/`-phased-rollout`、`updates.interval`、`updater/updatekey` | 当前只有单渠道自动更新，`nsgo.yaml` 的 `updates.key` 不变；不引入渠道与分段发布。 |
| macOS `OnDownloadUpdate` 修复、`nsgo sign`/`nsgo publish` 扩展 | 项目使用手动 `CheckNow` 与 Sparkle 原生流程，不新增回调；`nsgo publish` 不在现有发布流程中使用。 |
| `file_types folders`、`keyboard`、`screencapture`、`attest`、`nativeext`、GPU/游戏服务/TSX 模板 | 不适用；只保留 `.ecopastebak` 文件关联。 |
| `nsgo keygen` 只打印 update keys、SPDX `MIT-0` 许可证识别 | 项目不运行 keygen（key 已写入 `nsgo.yaml`）；许可证识别增强由 `nsgo build` 验证。 |
| `NSGO_LOG` 环境变量 | 项目使用自有 `internal/logging`，不采用。 |

### 全部 Go 依赖更新

以 `go get -u ./...` 与 `go mod tidy` 更新：

| 依赖 | 更新前 | 更新后 | 本项目相关变化 |
| --- | --- | --- | --- |
| `github.com/nsgo-dev/nsgo` | v0.5.0 | **v0.6.0** | 见上。 |
| `golang.org/x/crypto` | v0.60.0 | **v0.61.0** | 实际使用的 `argon2`、`chacha20poly1305` 生产源码与 v0.60.0 无差异，备份加密协议与参数不变。 |
| `golang.org/x/image` | v0.48.0 | **v0.49.0** | 实际使用的 `draw`、`tiff`、`webp` 无差异；`bmp` 读取新增带调色板 24/32bpp 的偏移校验，属图片识别的兼容扩展。 |
| `golang.org/x/net`（间接） | v0.63.0 | **v0.65.0** | 随 NSGo 模块图。 |
| `golang.org/x/sys`（间接） | v0.50.0 | **v0.51.0** | 随模块图。 |
| `golang.org/x/term`（间接） | v0.48.0 | **v0.49.0** | 随模块图。 |
| `golang.org/x/text`（间接） | v0.44.0 | **v0.45.0** | 随模块图。 |
| `modernc.org/libc`（间接） | v1.83.0 | **v1.83.2** | 补丁版本；SQLite 上游固定组合的既有例外继续有效。 |
| `modernc.org/memory`（间接） | v1.13.1 | **v1.13.2** | 补丁版本。 |
| `github.com/ncruces/go-strftime`（间接） | v1.2.0 | **v1.2.1** | 补丁版本。 |

其余直接依赖（`purego`、`renameio/v2`、`uuid`、`nsgo-icons-kubai`、`nsgo-iconify` 两个图标包、`blake3`、`lumberjack`、`modernc.org/sqlite`）已是各自最新稳定版。模块图 71 项，`go.mod` 30 个 require（12 直接、18 间接）。

`go list -m -u all` 仍列出 9 个非最新模块：`MoeForge/moego`（alpha.3 → alpha.5）、`dop251/goja`（2026-10-27 → 2026-12-12 伪版本）、`google/jsonschema-go` v0.4.3 → v0.4.4、`google/pprof`、`modelcontextprotocol/go-sdk` v1.9.0 → v1.9.1、`zeebo/assert` v1.1.0 → v1.3.1、`golang.org/x/mod` v0.43.0 → v0.44.0、`golang.org/x/tools` v0.53.0 → v0.54.0、`modernc.org/gc/v3` v3.2.0 → v3.2.1。`go list -deps -test ./...` 对它们全部 0 命中，说明不进入 Darwin 应用与测试的包闭包；它们由上游 build/test 边或 NSGo 的预发布依赖声明保留，不为它们新增根 require。

### 文档同步

按 `AGENTS.md` §4.2 复核所有版本引用：README/CONTRIBUTING 的徽章、环境要求与安装命令、CI、`docs/nsgo-migration/README.md` 的当前版本声明，以及 05/09/10/11 的当前依赖表述已同步到 NSGo v0.6.0 / Go 1.27.5。带日期、基线 commit 或历史验证/测量数据的记录保留当时版本，并加注指向本节；升级时最初遗漏的 README 徽章、环境要求与 CONTRIBUTING 已在本轮补齐。

### 验证结果

本机 Go 1.27.5 / darwin-arm64，模块与本地 CLI 均为 NSGo v0.6.0：

```text
gofmt -l $(git ls-files --cached --others --exclude-standard '*.go')   # 通过
git diff --check                                                        # 通过
CGO_ENABLED=0 go vet ./...                                              # 通过
CGO_ENABLED=0 go test ./... -count=1                                    # 通过
CGO_ENABLED=1 go test -race ./... -count=1                              # 通过
CGO_ENABLED=0 go build ./...                                            # 通过
staticcheck ./...                                                       # 通过
go mod verify                                                           # all modules verified
go mod tidy -diff                                                       # 无差异
govulncheck ./...                                                       # No vulnerabilities found
nsgo check -target macos_arm64,macos_x64 cmd/ecopaste                   # 通过
nsgo test cmd/ecopaste                                                  # 0 个场景
nsgo build -id com.ayangweb.eco-paste.dev -output <tmp> cmd/ecopaste    # 双架构通过
```

开发构建产出 arm64 19.8 MB、x64 21.2 MB 的应用与 DMG，Bundle ID 均为 `com.ayangweb.eco-paste.dev`；未提供 `NSGO_UPDATES_KEY` 的 appcast 警告与历次开发构建一致，不属于构建失败。

自动检查与构建已验证 API 适配和打包；面板/托盘点击切换、失焦隐藏、全局快捷键、真实剪贴板读写、Sparkle 手动检查更新与签名发布仍需按 `AGENTS.md` §6.2 在 macOS 真机复核。

## 2026-12-07 · NSGo v0.5.0 与 Toast 官方能力评估

### 版本与来源

GitHub Releases 与 Go module 元数据均确认最新正式版为 **v0.5.0**，发布于 **2026-12-04**，非预发布版本。模块要求 Go 1.27.4；本项目已经满足。升级仅使用固定 tag，README、CI 与本地 CLI 同步到同一版本。

评估依据为官方 [v0.5.0 release](https://github.com/nsgo-dev/nsgo/releases/tag/v0.5.0)、[CHANGELOG](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/CHANGELOG.md)、[原生代码文档](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/docs/public/en/native-code.md)、[`apple` API](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/apple/apple_darwin.go)、[`base/toast` 管理器](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/base/toast/manager.go) 与 [`ui.Toasts`](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/ui/toast.go) 的已发布源码，不以 main 分支或 nightly 行为作为依据。

### Toast 相关结论与采用范围

| 官方能力 | 对本项目的评估与决定 |
| --- | --- |
| `base/toast.Manager`、`PushPriority`、`Advance`、`Motion` | v0.4.0 → v0.5.0 仅修改一处内部结构体字面量写法，生命周期、优先级、暂停与计时语义未变；继续复用现有 Manager，不另建计时系统。 |
| `ui.Toasts` 长 Action 标签自动换行 | 新版在标签超过内容宽度 40% 时换到下一行。本项目使用 AppKit 箭头 `NSButton`，不需要文字按钮换行。官方 UI 的 Action 点击会自动 Dismiss，也不符合当前点击不重置计时、不隐式关闭的契约，因此保留原生视图与 Action API。 |
| 新公开 `apple.NewBlock` | 官方明确说明 purego `objc.NewBlock` 的 block 可能指向已移动的 Go 栈；已用官方实现替换原生层所有既有构造，覆盖事件 monitor、拖动、输入控件、富文本枚举及测试。保持回调签名、原生 API 与每处 Release 时机。 |
| 新公开 `apple.OnMain` | 官方实现异步投递到主 dispatch queue，不等待。已替换自维护的 NSOperationQueue 调度；保留 `onMain` 主线程直接执行、后台调用同步等待，以及测试的主线程执行接缝，未将同步调用改为异步。 |
| `apple.WithAutoreleasePool` | 可用于后台 Objective-C 工作，但当前 Toast 的视图与时钟均由 AppKit 主线程拥有，测试已有明确的 pool 生命周期；不为本次升级重写无关采集路径。 |
| 普通窗口与面板 key view loop | 新版仍仅为普通窗口开启 `autorecalculatesKeyViewLoop`，面板没有；现有 Toast 动态操作入口的定向重算仍必需。 |
| 默认标题栏融合、HideOnBlur 外部点击修复 | 源码复核确认：融合仅针对普通窗口顶边为全宽不透明背景的情况；设置页根布局无该背景，Panel 直接排除，因此不强制修改 TitleBar。外部点击修复由框架处理，不改变现有非激活 HUD 的窗口策略。 |
| 资源打包限制、TSX 引擎与公式/图表拆包 | 打包现在跳过隐藏资源、拒绝 symlink 和疑似凭据；需要开发包检查。当前应用不使用 TSX、公式或图表模块，不加入相应模块与运行时。 |

### 验证结果

本地使用 Go 1.27.4 / darwin-arm64，模块与本地 CLI 均为 v0.5.0：格式、`git diff --check`、`go vet ./...`、`go test ./... -count=1`、`go test -race ./... -count=1`、`go build ./...`、`staticcheck ./...`、`go mod verify`、`go mod tidy -diff`、`nsgo check cmd/ecopaste` 和独立开发身份 `nsgo build` 全部通过。普通构建与检查使用 CGO_ENABLED=0，race 使用 CGO_ENABLED=1。`nsgo test cmd/ecopaste` 正常退出但为 **0 个场景**，不计作额外 UI 验收。

新增主线程回归重复三轮通过，验证实际 NSRunLoop 中 worker 调度、GC 后回调、嵌套主线程执行以及调用返回前结果可见；全部原生 Toast、操作入口、真实 NSTimer 自动关闭、Loading 转终态、键盘导航、跨宿主转移、预览及事件资源测试也通过普通与 race 全量测试。独立审查确认 block 的原生复制、Release 和 monitor 退出路径保留。新打包资源规则通过开发包验证，无需放宽 allowlist。

真实授权、物理键盘、VoiceOver、托盘/全局快捷键、跨应用粘贴和真实多屏/Spaces 未作人工验收，仍按功能清单跟踪，不以编译或合成原生测试替代。

## 2026-12-07 · 全部项目依赖盘点与更新

NSGo 升级单独提交；其余依赖完成官方变更评估后另行更新，不混入业务重构，也不更改数据库 schema、备份加密参数或文件格式。

| 依赖 | 更新前 | 更新后 | 本项目相关变化 |
| --- | --- | --- | --- |
| `golang.org/x/crypto` | v0.59.0 | **v0.60.0** | 主要为 NaCl/SSH 修改；实际使用的 `argon2`、`chacha20poly1305` 生产源码在两 tag 间相同，备份协议不变。 |
| `modernc.org/sqlite` | v1.63.0 | **v1.64.0** | Go 1.27 直接扫描数值、字符串和 `sql.Null*`，持久 prepare 使用 `SQLITE_PREPARE_PERSISTENT`，连接关闭清理遗留 statement。新增 VFS 加密为 opt-in，本项目不启用。 |
| `modernc.org/libc`（间接） | v1.82.14 | **v1.83.0** | Darwin 与共享生产源码相对原版本没有行为差异，保留较新版本的 macOS 文件锁修复；与 SQLite 固定值的偏离见下文。 |
| `github.com/ncruces/go-strftime`（间接） | v1.1.0 | **v1.2.0** | 修正 `%j` 对未补零年内日序的解析，公共 API 不变。 |

官方依据：[crypto tag 比较](https://go.googlesource.com/crypto/+log/refs/tags/v0.59.0..refs/tags/v0.60.0)、[SQLite v1.64.0 CHANGELOG](https://gitlab.com/cznic/sqlite/-/blob/v1.64.0/CHANGELOG.md)、[SQLite 固定版本说明](https://gitlab.com/cznic/sqlite/-/blob/v1.64.0/doc.go)、[libc tag 比较](https://gitlab.com/cznic/libc/-/compare/v1.82.14...v1.83.0)、[strftime tag 比较](https://github.com/ncruces/go-strftime/compare/v1.1.0...v1.2.0)。均使用实际下载的对应 tag 源码复核变更。

### libc 的明确兼容性例外

SQLite v1.64.0 文档要求下游使用与其 `go.mod` **精确相同的 libc v1.80.1**，不是普通的最低版本建议。本项目此前已使用 v1.82.14。本次没有降回 v1.80.1：官方后续 [macOS `Xfsctl` 修复](https://gitlab.com/cznic/libc/-/commit/96df60ba0f43113902ce47d72ea71eb2d682c30e) 指出 SQLite 在 AFP/SMB 卷锁文件时会进入旧版本未实现的 panic 路径；应用支持自定义数据目录，不能丢弃这一修复。

因此选择 v1.83.0 是有记录的兼容性例外，**不代表 SQLite 上游已为这一组合提供兼容保证**。v1.82.14 → v1.83.0 的 Darwin/shared 生产源码保持一致，主要版本差异为 Linux 生成文件、模块要求与 Windows 弃用说明。使用实际组合 `libc v1.83.0 + memory v1.13.1 + strftime v1.2.0` 在隔离临时模块运行上游 `TestFsctl` 通过：本机 APFS 同步、缺失路径和 AFP 锁请求能正常返回结果/错误，而不是 panic。项目数据库、FTS、nullable 扫描、并发 worker、存储切换、明文/加密备份往返测试也通过普通与 race 全量检查。真实 SMB/AFP 挂载仍未验证；后续 SQLite 更新须重新检查其生成代码与 libc 固定值，不能仅依赖版本号或当前测试。

### 盘点完整性与未强制加入的模块

`go list -m -u -json all` 与 `CGO_ENABLED=0 go list -deps -test -json ./...` 联合检查：模块图共 72 项（含主模块），当前 Darwin 程序及项目测试闭包共 420 个包、22 个外部模块；**go.mod 的 31 个 require（11 个直接、20 个间接）均无可更新版本**。其余直接依赖 `purego`、`renameio/v2`、`go-i18n/v2`、`nsgo-icons-kubai`、`blake3`、`x/image`、`x/text`、`lumberjack` 已为最新稳定版。

全模块图仍包含六个上游选择的非最新版本，均不进入当前 Darwin 应用或本项目测试的实际包闭包；不为它们额外增加根 require：

| 模块 | 未强制更新的原因 |
| --- | --- |
| `MoeForge/moego` alpha.3 → alpha.5 | NSGo 模块声明携带；当前主模块不需要，且仅为预发布。 |
| `dop251/goja` → 2026-12-03 commit | Kubai 上游生成工具依赖；当前主模块不需要。 |
| `google/pprof` → 2026-12-02 commit | 仅 `sqlite.test → pprof/profile`。 |
| `zeebo/assert` v1.1.0 → v1.3.1 | 仅 `blake3.test → assert`。 |
| `x/tools` v0.52.0 → v0.53.0 | 仅 `libc.test → go/packages`。 |
| `modernc.org/gc/v3` v3.2.0 → v3.2.1 | 仅 `libc.test → ccgo/v4/lib → internal/secret_sauce → gc/v3`。 |

Go 1.27.4 与 CI 的 `actions/checkout@v7.0.1`、`actions/setup-go@v7.1.0` 也已核对官方发布元数据，均无需变更。仓库没有 npm、Cargo、Python 清单或单独固定的 Sparkle 框架版本；不为“更新全部依赖”恢复旧技术栈。部分 `go.mod` 间接依赖由上游不同 build tag / 测试需求保留，交由 `go mod tidy` 管理，不代表 EcoPaste 新增跨平台支持。

### 最终验证

四项升级后的最终模块组合再次在本地通过完整矩阵：gofmt、diff check、vet、全量普通/race 测试、build、staticcheck、模块 verify/tidy、NSGo check/test 与独立开发包构建。NSGo CLI 仍为 v0.5.0，`nsgo test` 仍为 0 个独立场景。`govulncheck v1.10.0 ./...` 当前返回 **No vulnerabilities found**，结论仅限当前目标与可达代码，不等于清除了默认分支的历史 Dependabot 告警。未验证真实网络卷、系统权限、物理键盘、VoiceOver、跨应用粘贴和发布签名。

远端 CI 不能记为全通过：v0.5.0 提交 [4d67cbc4 的运行](https://github.com/ayangweb/EcoPaste/actions/runs/47766021728) 暴露了依赖宿主动态效果、键盘导航和滚动条偏好的测试前提，以及既有 `TestPreviewKeepsReopenedContentAfterAnimatedClose` 竞态。复核升级前的 [521fc86c](https://github.com/ayangweb/EcoPaste/actions/runs/47755746948)、[076c7ba9](https://github.com/ayangweb/EcoPaste/actions/runs/47761457193) 与 [e8fe4334](https://github.com/ayangweb/EcoPaste/actions/runs/47764965318) 均已出现相同的预览失败，因此不能归为 NSGo v0.5.0 新回归。预览问题按仓库“无关 bug 不顺手修”规则登记，不修改生产逻辑、不跳过测试；定位与后续范围见风险登记。

## 0. 本次升级（v0.3.4 → v0.4.0）

### 0.1 版本变更

| 依赖 | 升级前 | 升级后 | 说明 |
| --- | --- | --- | --- |
| `github.com/nsgo-dev/nsgo` | `v0.3.4` | **`v0.4.0`**（2026-11-28 正式版） | 稳定 tag；同步更新本地 CLI、README 与 CI |
| `modernc.org/libc`（间接） | `v1.82.13` | **`v1.82.14`** | 最新稳定补丁版本 |
| `golang.org/x/mod`（间接） | `v0.42.0` | **`v0.43.0`** | 随 NSGo v0.4.0 模块图升级 |
| `go` 指令 | `1.27.3` | **`1.27.4`** | 与本机及 CI 使用的 Go 版本一致 |
| `actions/setup-go` | `v7.0.0` | **`v7.1.0`** | CI action 最新稳定 tag；`actions/checkout` 已为最新 `v7.0.1` |

使用 `go list -m -u all` 和各模块的 release tags 检查其余直接依赖；`purego`、`renameio/v2`、`go-i18n`、`nsgo-icons-kubai`、`blake3`、`x/crypto`、`x/image`、`x/text`、`lumberjack`、`sqlite` 均已是当前最新稳定版本，因此没有强制加入无实际升级的改动。`go mod tidy` 同步刷新了 NSGo v0.4.0 所需的校验和。

### 0.2 v0.4.0 官方能力评估

对照 NSGo v0.4.0 的 `CHANGELOG.md`、`go.mod` 与源码，确认本项目使用的 `core`、`desktop`、`nsgotest` 和 `nsgo.Component` 表面保持源码兼容，`go vet`、`go test`、`nsgo check`、`nsgo test` 与开发构建均通过。与本项目相关的变化评估如下：

| v0.4.0 能力或行为 | 项目关联 | 结论 |
| --- | --- | --- |
| `core.CanvasNode` 增加值、状态、Hint、Live 区域、Actions 和无障碍焦点节点 | UI 由 AppKit 原生控件及 `core.Native` 桥接组成，没有使用 `CanvasNode` | 不采用；不改变现有 AppKit 可访问性语义 |
| `core.DevKeep` / `DevKeepFunc` 与 `base.NewNav` 的开发态状态恢复 | 项目没有 NSGo 导航栈或可序列化的 NSGo UI 状态；用户设置、剪贴板和窗口状态有自己的持久化契约 | 不采用；不把开发热重启状态混入应用数据 |
| macOS Go-only 修改时原位更新 `nsgo dev` 应用，并等待新窗口首帧后退出旧进程 | 仅影响开发工具的热重载生命周期 | 使用新版 CLI 默认行为；不需要应用源码改动 |
| macOS 窗口 surface mount 批次合并到一个 Core Animation transaction | 可能影响原生窗口及视图提交时序 | 保持框架实现；自动检查与构建通过，窗口/面板动画和布局仍需真机回归 |
| Quick Look 扩展、组件复制与许可证检查、更多移动/桌面端能力 | 项目没有 Quick Look 扩展或复制的 NSGo 组件，当前发布目标仅为 macOS | 不适用；不增加依赖或跨平台实现 |

现有 AppKit 剪贴板桥接与自绘预览不应替换为上述不同语义的能力，因此不引入额外业务源码重构。

### 0.3 验证

验证使用 `go1.27.4 darwin/arm64` 与 NSGo CLI `v0.4.0`：

```text
gofmt -l $(git ls-files --cached --others --exclude-standard '*.go')
go vet ./...
go test ./...
go test -race ./...
go mod verify
go mod tidy -diff
nsgo check cmd/ecopaste
nsgo test cmd/ecopaste
nsgo build -id com.ayangweb.eco-paste.dev -output <tmp> cmd/ecopaste
```

自动检查覆盖源码、模块完整性、NSGo 检查/无头测试与开发包构建；主面板、托盘、全局快捷键、真实剪贴板读写、拖放和签名发布仍需按 `AGENTS.md` §6.2 在 macOS 真机上复核。

## 1. 升级范围（v0.2.0 → v0.3.4）

| 依赖 | 升级前 | 升级后 | 说明 |
| --- | --- | --- | --- |
| `github.com/nsgo-dev/nsgo` | `v0.2.0` | **`v0.3.4`**（2026-11-26 正式版） | 稳定 tag |
| `github.com/nsgo-dev/nsgo-icons-kubai` | `v0.0.0-20261112151732-...`（伪版本） | **`v0.1.0`**（2026-11-26 正式版） | 首个稳定 tag；其 `go.mod` 要求 NSGo v0.3.4 / Go 1.27.3 |
| `modernc.org/sqlite` | `v1.62.0` | `v1.63.0` | |
| `modernc.org/libc`（间接） | `v1.82.2` | `v1.82.13` | |
| `modernc.org/memory`（间接） | `v1.13.0` | `v1.13.1` | |
| `golang.org/x/net`（间接） | 未直接列出 | `v0.63.0` | 随 NSGo v0.3.4 构建面进入 |
| `golang.org/x/term`、`golang.org/x/xerrors`（间接） | 未直接列出 | `v0.48.0` / `v0.0.0-20240903120638` | 随 NSGo 构建面进入 |
| `gdamore/tcell/v3`、`gdamore/encoding`、`clipperhouse/displaywidth`、`clipperhouse/uax29/v2`、`lucasb-eyer/go-colorful`、`makiuchi-d/gozxing`（间接） | 未列出 | 见 `go.mod` | NSGo v0.3.4 新增的传递依赖（终端/图标/二维码等） |
| `go` 指令 | `1.27.3` | `1.27.3` | NSGo v0.3.4 与 kubai v0.1.0 均要求 Go 1.27.3+，不变 |

其余直接依赖（`purego` v0.11.3、`renameio/v2` v2.0.2、`go-i18n` v2.7.0、`blake3` v0.2.4、`x/crypto` v0.59.0、`x/image` v0.48.0、`x/text` v0.44.0、`lumberjack` v2.2.1）经 `go list -m -u` 确认已是各自最新稳定版本，无需变更。

### 1.1 仍显示「有新版本」的模块

`go list -m -u all` 仍会列出 `untie`、`regexp2/v2`、`dop251/goja`、`pprof`、`segmentio/asm`、`sergi/go-diff`、`zeebo/assert`、`x/mod`、`x/oauth2`、`x/time`、`x/tools`、`modernc.org/gc/v3`。它们不在本模块的编译图里：`go mod why` 显示只经由依赖模块的 `*.test` 边（如 `modernc.org/sqlite.test`、`modernc.org/libc.test`、`blake3.test`）或 `go.mod` 需求出现，`go list -deps ./...` 证实主程序不构建这些包。强行升级只会增加 `go.mod` 噪声、不改变产物，故保持依赖图给出版本。

`nsgo-icons-kubai` 此前只有伪版本；v0.1.0 发布后改为稳定 tag，符合 `AGENTS.md` §4「不使用伪版本」。

### 1.2 工具链

`nsgo` CLI 必须与模块版本一致：`README.md`、`.github/workflows/check.yml` 已从 `@v0.2.0` 改为 `@v0.3.4`。v0.3.3+ 的 CLI 在 `go.mod` 声明 `tool github.com/nsgo-dev/nsgo/cmd/nsgo` 时会自动委派给模块内版本；本项目未声明 tool（避免把 CLI 全部依赖写进 `go.mod`），因此由文档与 CI 固定安装 v0.3.4。

## 2. 兼容性结论

- **无需修改任何业务或桥接源码**：`go build ./...`、`go vet ./...`、`go test ./...`、`go test -race ./...`、`nsgo check cmd/ecopaste`、`nsgo build` 全部通过。
- 已使用的 NSGo 表面（`nsgo.Run/Component/HideDock`、`core.*`、`desktop.OpenPanel/OpenWindow/NewTray/SetApplicationMenu/OnReopen/OnOpenFiles/Restart/SetShutdownMode`、`nsgotest`）在 v0.3.4 保持源码兼容。
- 与项目直接相关的行为变化，经核对均为改进或与现状一致：
  - `desktop.OpenPanel/OpenWindow/NewTray` 改为绑定传入的 `*core.Scope`（#1259），而不是运行中的 handler owner。本项目 `internal/app/panel_host.go` 传入应用 scope，面板不再随触发它的批次销毁，生命周期更稳定。
  - 面板帧动画只在尺寸变化且经 `desktop.SetWindowFrame` 时触发；本项目的 `applyPlacement` 只在显示后用 `setFrameOrigin:` 改位置、不改尺寸，不受影响。窄面板（宽或高 < 2×12pt）才改方角，本项目面板 420×560 保持 12pt 圆角。
  - `OnQuitRequest` 新增系统会话结束（`Forced`）语义；本项目未注册该处理器，仍走 `ShutdownOnExplicit` + `OnQuit` 清理，行为不变。
  - `desktop.Restart` 语义不变；`desktop.RequestRestart`（先询问 `OnQuitRequest`）为新增可选能力，本项目无未保存状态，不需要。
- `nsgo-icons-kubai` v0.1.0 的 `icon.go` 与升级前伪版本逐字节一致：`Symbol`/`Icon`/`Variant` API 不变，本项目现有的设置导航、空白状态、关于页图标无需改动；新增 `Icon.Click` 与更多图标资源，图标悬停动效沿用框架帧时钟。

## 3. NSGo v0.3.x 新 API / 新特性评估（按 AGENTS.md §4.1）

对照 v0.3.0–v0.3.4 的 CHANGELOG 与源码，逐项判断是否存在「更合适且行为等价」的官方实现可替换自研代码。

| 新特性 | 相关现有实现 | 结论 | 依据 |
| --- | --- | --- | --- |
| `Scope.ReadClipboardItems` / `WriteClipboardItems` / `ClipboardChangeCount` / `ClipboardFormats`（v0.3.0 #264、#2216，macOS/Windows 原生剪贴板表示） | `internal/native/macos/pasteboard.go`（AppKit `NSPasteboard` 同步读写 + `changeCount`）、`internal/clipboard/watcher.go`（后台 goroutine 每 120ms 轮询） | **暂不采用，保留窄桥接** | 新 API 经 `*core.Scope` 的引擎树异步回调：本项目的 watcher 在后台 goroutine 同步读取，并「读前读后各取一次 `changeCount`」以排除读到一半被改写；改为异步回调需要重写 watcher 并把每次轮询搬到 UI 线程。`ReadClipboardItems` 返回原始 native representation（48 MiB 配额），文本/HTML/RTF/PNG（含 TIFF→PNG）与文件 URL 仍需自行解码；写入还要把纯文本回退放进同一 item。且来源 App 追踪（`FrontmostApp`）在采集瞬间同步读取，不在该 API 内。替换会造成采集时序/来源判定回归 |
| `desktop.QuickLook` / `CanQuickLook`（#370） | `internal/native/macos/preview.go`：面板内 `NSPopover` + `NSTextView`/`NSImageView` 预览文本、富文本、图片 | **不采用** | QuickLook 是系统文件预览面板（Space/Escape 关闭），不能替换面板内的就地内容预览；若为文件项新增系统预览属新交互，超出本次依赖升级范围 |
| `desktop.Monitors` / `desktop.CursorPoint`（v0.3.0） | `internal/native/macos/panel_placement.go` 的 `screensBounds()`/`mouseLocation()`，同步在 AppKit 主线程计算面板位置，并与子胶囊窗一起移动 | **不采用** | 定位逻辑需要「显示瞬间」的同步值，且刻意使用整屏 frame（允许压住菜单栏/Dock）、AppKit 左下角全局坐标；`CursorPoint` 是异步回调，`Monitors` 的坐标空间/可见区域语义不同，替换会改变定位行为并拆分同步路径 |
| `desktop.PanelDock` / `CanDockPanels`（v0.3.4） | 面板定位模式：remember / center / 光标下方（`panelOrigin`） | **不适用** | 边缘停靠是另一种定位模式，与现有三种模式不等价；是否增加属产品决策 |
| `nsgo.StartHidden`（v0.3.0 #670） | 应用无主窗口：`nsgo.Run(app.Run, nsgo.HideDock())`，面板按需 `Show` | **不适用** | 启动时没有主窗口需要隐藏 |
| `desktop.RequestQuit` / `RequestRestart` + `QuitRequest.Forced`（v0.3.0） | `desktop.SetShutdownMode(..., ShutdownOnExplicit)`、`app.OnQuit` 清理、`desktop.Restart` | **不采用** | 本项目没有需要确认的未保存状态，也没有 `OnQuitRequest` 处理器；直接退出/重启的语义即所需 |
| `desktop.MenuIcon`（v0.3.x） | `internal/menu` 构造的文字菜单项 | **不采用** | 当前菜单设计为纯文字；加图标属视觉调整，非升级必需 |
| `desktop.StandardDir` / `UserDir`（v0.3.x） | `internal/storage` 自管理数据目录（支持自定义目录、`storage.json` 锚点） | **不适用** | 项目的数据目录契约是 2.0.0 基线的一部分，不能换成系统标准目录 |
| 新增 `PermissionContacts/Photos/Automation/Notifications`（v0.3.0） | `internal/native/macos/permission.go` 全盘访问探测 | **不适用** | 此为 v0.3.x 当时评估；2026-12-07 已重新核对现有 v0.5.0 的 FullDiskAccess、RequestPermission 与 GuidePermission 并采用，结论以 `10-permission-management.md` 为准 |
| `core.Style.GlassInteractive`、`ui/terminal`、`gpu`、`cloud`、`gameservices`、`gamepad` 等 | 无 | **不适用** | UI 为纯 AppKit，不使用 NSGo 视图/GPU/终端组件，当前只支持 macOS |

### 3.1 结论

v0.3.x 的新能力集中在跨平台视图形状、GPU、终端、云与游戏服务，与本项目的 AppKit 原生剪贴板应用不重合；唯一直接相关的是原生剪贴板表示 API，但其异步模型、来源 App 缺失与表示解码负担都劣于现有窄桥接。因此**本次不为用新特性而重构**，仅升级版本。

## 4. 新增构建门禁：第三方许可证声明

v0.2.0 的 `nsgo build` 不检查许可证；v0.3.4 会分类依赖许可证、生成并打包 `THIRD_PARTY_NOTICES.txt`，且默认 `licenses.unknown: error`。升级后首次打包因两个模块的附加文件报错：

- `modernc.org/memory` 的 `LICENSE-LOGO` 只有一个 Wikimedia 徽标链接（署名引用，不是许可证正文），分类器无法识别；
- `modernc.org/sqlite` 的 `LICENSE-SQLITE` 是 SQLite 公有领域声明，分类器同样无法识别；其扁平化的 `LICENSE-3RD-PARTY.md` 里还含 MPL-2.0 文本，但对应的是 `hashicorp/golang-lru`（`go list -deps ./...` 证实并未链接进程序，仅测试期依赖）。

复核后只对这两个模块做精确豁免，其余模块仍保持 `unknown: error`：

```yaml
licenses:
  allow:
    - modernc.org/memory
    - modernc.org/sqlite
```

后续引入剪贴板面板 Tabler 图标集时，`nsgo-iconify` 包内的 `license.go`、`license-off.go` 是名为 license 的**图标**源码，分类器把它们误读为许可证文本；同样只对该模块做精确豁免，实际 MIT 文本仍进入声明文件。窗口 Pin 另用 Lets Icons（CC BY 4.0），作者署名写入仓库根目录 `NOTICE`，详见 [17-clipboard-icon-set.md](./17-clipboard-icon-set.md)。

豁免不会隐藏声明：上述文本仍完整进入 `Contents/Resources/THIRD_PARTY_NOTICES.txt`（本机打包已确认）；Tabler 的 MIT 许可证与署名同样会加入。

另外，v0.3.4 打包会在 `cmd/ecopaste/.nsgo/` 生成 `notices-*.go`（已由 `.gitignore` 忽略）。`gofmt -l .` 会遍历该目录并误报未格式化，因此 `Makefile` 的 `fmt` 目标、CI 的格式检查以及 `AGENTS.md` 的验证命令都改为只检查 Git 索引与未忽略的新增 Go 文件。

## 5. 依赖能力审查：BLAKE3 v0.3.0

`go list -m -u all` 显示直接依赖中只有 `github.com/zeebo/blake3` 有可用更新（v0.2.4 → v0.3.0）；NSGo `v0.5.0`、`nsgo-icons-kubai v0.1.0`、`purego v0.11.3`、`renameio/v2 v2.0.2`、`go-i18n v2.7.0` 与 `x/crypto`、`x/image`、`x/text` 均已是当前稳定版。项目没有自研哈希、压缩或图标缩放实现，不存在可由 NSGo 新 API 直接替换的重复代码。

v0.3.0 的导出 API 与 v0.2.4 完全一致（`New`、`NewKeyed`、`DeriveKey`、`Sum256`、`Sum512`、`Hasher`、`Digest`），只新增 NEON/SVE2 加速与内部小输入路径，并移除对 `klauspost/cpuid/v2` 的间接依赖。BLAKE3 是固定规范，升级不会改变摘要；用升级前的 v0.2.4 记录 `text:"hello"`、空内容、64/65 字节边界、含 NUL 与非 UTF-8 字节以及 1 MiB 输入的实际摘要，升级后逐项一致。已在 `hash_test.go` 增加 `TestHashKeepsPublishedDigest` 锁定这组内容指纹，避免未来依赖替换悄悄改变 `content_hash` 契约。

本机 arm64 基准（`-benchtime=200ms -count=3`，同一台机器、同一输入构造）：

| 输入 | v0.2.4 | v0.3.0 | 变化 |
| --- | --- | --- | --- |
| 32 B | ≈330 ns/op | ≈346 ns/op | 小输入略慢，绝对差约 16 ns |
| 1 KiB | ≈1.97 µs/op | ≈1.81 µs/op | 约快 8% |
| 1 MiB | ≈1.58 ms/op | ≈0.60 ms/op | 约快 2.6 倍 |

剪贴板去重会哈希文本与 PNG 字节，大内容收益明显；小文本的纳秒级差异不影响交互。升级后 `go mod tidy` 移除了 `klauspost/cpuid/v2` 的求和项，依赖图更小。

验证：`gofmt`、`go vet ./...`、`staticcheck ./...`、`go test ./...`、`go mod tidy -diff` 通过；`nsgo build` 使用 v0.3.0 的 NEON 汇编路径成功产出 .app/.dmg。未在 Intel Mac 上验证无 NEON 的回退路径，但该库保留纯 Go 实现且 CI 构建通过。

## 6. 验证清单

| 检查 | 命令 | 结果 |
| --- | --- | --- |
| 格式 | `gofmt -l $(git ls-files --cached --others --exclude-standard '*.go')` | 通过（无输出） |
| 静态分析 | `go vet ./...` | 通过 |
| 单元测试 | `go test ./...` | 通过 |
| 并发测试 | `go test -race ./...` | 通过 |
| 模块完整性 | `go mod verify` | 全部 verified |
| 模块整洁 | `go mod tidy -diff` | 无差异 |
| 漏洞扫描 | `govulncheck ./...` | 未发现漏洞 |
| NSGo 检查 | `nsgo check cmd/ecopaste`（v0.3.4 CLI） | 通过（catalogs + vet） |
| NSGo 无头测试 | `nsgo test cmd/ecopaste`（v0.3.4 CLI） | 通过 |
| 打包 | `nsgo build -id com.ayangweb.eco-paste.dev -output <tmp> cmd/ecopaste`（v0.3.4 CLI） | 通过（.app + .dmg，含 THIRD_PARTY_NOTICES.txt） |

未自动化覆盖、仍需真机手工验收：面板/托盘/全局快捷键、文本/HTML/RTF/图片/文件复制与粘贴、预览与拖出、失焦隐藏、深浅色与中英文、备份导入导出（见 `AGENTS.md` §6.2）。

## 7. 历史：v0.2.0（2026-11-19）

首个稳定化升级：把 NSGo 从预览伪版本 `v0.0.0-20261112150101-70cef6a4ed17` 固定到 `v0.2.0`，同步升级 `purego` v0.11.2→v0.11.3、`renameio/v2` v2.0.0→v2.0.2、`x/image` v0.45.0→v0.48.0、`libc` v1.80.1→v1.82.2、`memory` v1.12.1→v1.13.0，`go` 指令 1.26.0→1.27.3。当时评估了 `desktop.FrontmostApp`、`SetWindowWorkspaces`、`Window.ShowAt/MoveTo`、`PanelOptions.FitContent/Transparent`、`ImageSource.Pixels` 等，结论均为保留自研桥接或框架已默认满足，未做重构。
