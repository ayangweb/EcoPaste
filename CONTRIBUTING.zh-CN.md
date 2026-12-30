# 参与贡献 EcoPaste

[English](./CONTRIBUTING.md) | 简体中文

感谢你愿意改进 EcoPaste。这是一个使用 Go 和 NSGo 编写的原生剪贴板管理器：macOS 使用 AppKit 视图和系统能力，Windows 与 Linux 共用 `internal/desktopui` 下的 NSGo 官方 UI 组件。下面的约定用于保持代码库精简、原生且可预测，任何改动（包括小修复）都请遵守。

## 范围

- **支持 macOS、Windows 与 Linux**：macOS 13 Ventura 或更高版本（Apple Silicon 与 Intel）、Windows 10/11（x64 与 ARM64）以及需要 GTK 4.14 或更高版本的 Linux（x64 与 ARM64；Ubuntu 24.04 LTS+/Debian 13+ `.deb`、Arch `.pkg.tar.gz`、`.AppImage`）。Linux 以 X11 为完整验收基线；Wayland 支持范围与限制见 [`docs/platforms/linux.md`](./docs/platforms/linux.md)。ARM64 安装包已接入 CI 构建、包元数据与 ELF 架构校验，ARM64 真机或模拟环境的桌面运行验收仍待补。改动不要超出这些平台边界。
- **只做原生 UI**：macOS 使用 AppKit 控件；Windows/Linux 共用 UI 使用 NSGo 官方 `ui`/`desktop` 组件。不要引入 WebView、React、CSS UI 或第三方跨平台控件层，也不要把 AppKit 视图复制进共享 UI。
- **一次只做一件事**：每次改动交付一个完整、可验证的功能，不要留下只接一半的实现。

## 环境准备

- macOS 13 Ventura 或更高版本并安装 Xcode Command Line Tools（`xcode-select --install`），或 Windows 10/11（x64 或 ARM64），或安装了 GTK 4.14+（Ubuntu 24.04 LTS+、Debian 13+ 或 Arch Linux）与 X11 运行库 `libx11`、`libxfixes`、`libxtst` 的 Linux（x64 或 ARM64）桌面；音效还需要 GStreamer（Debian/Ubuntu 为 `gstreamer1.0-plugins-base` 与 `gstreamer1.0-plugins-good`，Arch 为 `gst-plugins-base` 与 `gst-plugins-good`）。Ubuntu 24.04 CI 安装 `libgtk-4-1 libx11-6 libxfixes3 libxtst6 xvfb xclip x11-utils dbus dbus-daemon` 并运行无头 GTK/X11 剪贴板冒烟测试，桌面完整验收在 Ubuntu 26.04 LTS（x64）上进行。
- 与 `go.mod` 一致的 Go，当前为 **1.27.5 或更新**。
- 与 `go.mod` 锁定同一版本的 NSGo CLI，当前为 **v0.7.0**。
- Task（go-task），当前为 **v3.55.0**。
- 不使用 CGO：所有命令都在 `CGO_ENABLED=0` 下运行。

## 本地开发

```bash
git clone https://github.com/ayangweb/EcoPaste.git
cd EcoPaste

CGO_ENABLED=0 go install github.com/nsgo-dev/nsgo/cmd/nsgo@v0.7.0
go install github.com/go-task/task/v3/cmd/task@v3.55.0

task help        # 查看全部任务
task dev         # 以开发身份运行
task build-dev   # 在 build/dev/ 下构建开发应用
```

项目任务定义在 `Taskfile.yml`，由 Task（go-task）执行，不需要安装 `make`，macOS、Linux 与 Windows 使用同一组 `task <任务名>` 命令；`task --list` 中标注 macOS 的任务（例如安装包体积统计）仍需要 macOS 工具链与 NSGo CLI。如果 `go install` 后找不到 `task`，把 Go 的 bin 目录（`go env GOPATH` 下的 `bin`）加入 `PATH`；也可以使用 Homebrew（`brew install go-task`）或 winget（`winget install Task.Task`）。

开发运行使用应用 ID `com.ayangweb.eco-paste.dev`，macOS 数据只写入 `~/Library/Application Support/com.ayangweb.eco-paste/dev`，Windows 数据只写入 `%LocalAppData%\com.ayangweb.eco-paste\dev`，Linux 数据只写入 `$XDG_DATA_HOME/com.ayangweb.eco-paste/dev`（默认 `~/.local/share/com.ayangweb.eco-paste/dev`）。macOS 开发二进制误用正式 bundle ID 时会拒绝启动，因此本地检出不会与已安装的正式版共享 LaunchServices 状态、登录项或剪贴板历史。需要进一步隔离时，用 `ECOPASTE_HOME=/path/to/scratch` 指定目录。

`task build` 构建正式身份，仅用于发布验收；日常开发请使用 `task dev` 或 `task build-dev`。

## 目录结构

| 路径 | 职责 |
| --- | --- |
| `cmd/ecopaste/` | 入口与 `nsgo.yaml` 打包配置 |
| `internal/app/` | macOS 应用编排、窗口生命周期、服务组装 |
| `internal/ui/` | macOS AppKit 视图与事件转发 |
| `internal/desktopapp/` | Windows/Linux 共享桌面装配：生命周期、服务注入与窗口路由 |
| `internal/desktopui/` | Windows/Linux 共享 NSGo UI 视图 |
| `internal/presentation/` | 所有平台共享的纯数据契约 |
| `internal/native/macos/` | AppKit/CoreGraphics 桥接，叶子层 |
| `internal/native/windows/` | Win32 剪贴板、粘贴注入与图标桥接，叶子层 |
| `internal/native/linux/` | X11 剪贴板、富文本与 XTEST 桥接，以及 Wayland data-control 与 XDG portal 集成，叶子层 |
| `internal/clipboard/` | 监听、表示选取、写回、去重、敏感内容 |
| `internal/database/` | SQLite schema 初始化、版本校验与仓储 |
| `internal/settings/` | 设置模型、patch 合并与持久化 |
| `internal/sourceapp/` | 来源应用识别与按应用规则 |
| `internal/backup/` | `.ecopastebak` 导出与导入 |
| `internal/storage/` | 数据根、图片与图标存储 |
| `internal/keystroke/` | 粘贴注入（各平台实现） |
| `internal/menu/`、`internal/tray/`、`internal/shortcut/` | 菜单、状态栏菜单项、全局快捷键 |
| `internal/update/` | NSGo 内置更新入口 |
| `internal/i18n/` | 中英文文案目录 |
| `internal/boundedcache/` | 内存有界缓存 |
| `internal/logging/`、`internal/permission/` | 日志与隐私权限 |

依赖方向单向：`cmd` → `app`/`desktopapp` → 业务模块。`native` 不读数据库、不写设置、不驱动 UI；`ui`/`desktopui` 不直接访问 SQLite、文件系统或平台原始指针。

## Go 规范

- 禁用 CGO，不引入需要 CGO 的依赖。
- 错误带上下文包装：`fmt.Errorf("...: %w", err)`；用户可读信息与技术细节分开。
- IO、数据库、网络和外部命令接收 `context.Context` 并响应取消。
- 可预期错误不要 `panic`，返回错误并在入口处理。
- 共享状态用 channel 或显式锁保护；每个 goroutine 都要有明确的负责人和退出路径。
- 数据库写入走单写 worker 或受控连接；不要在 UI 主线程（macOS 为 AppKit 主线程）执行长事务。
- 优先使用明确的 struct、枚举和 `time.Time`，避免无约束 `any` 和字符串魔法值。
- 单个文件以 300–500 行为参考上限，超过 600 行必须拆分；生成代码、数据表和 schema 升级定义除外。
- 注释只解释“为什么”，不复述代码；不保留阶段编号、工单号或过期引用。
- 不为当前需求之外的场景提前抽象、做兼容垫片或优化。

## 原生 UI 规范

### macOS（AppKit）

- **AppKit 优先。** 使用 `NSSearchField`、`NSSegmentedControl`、`NSPopUpButton`、`NSSwitch`、`NSButton`、`NSTableView`、`NSImageView`、`NSMenu`、`NSStatusItem`、`NSVisualEffectView` 以及 `NSColor.labelColor` 等语义色。不要硬编码浅色/深色。
- **不使用 WebView、React、Ant Design、UnoCSS 或 CSS。**
- **输入框只有一套样式。** 单行输入复用 `internal/native/macos/text_input.go`（`textInput`）与 `settings_input_chrome.go` / `input_chrome.go` 的共享外框。不要手写边框、圆角或 Hover/Focus 颜色，也不要把带 bezel 的 `NSTextField` 当作就地输入框。
- **Popover 只有一条路径。** 统一用 `popover.go` 的 `newPopoverContentView`、`newPopoverController`、`setPopoverContentSize`、`showPopover` 构建。内容视图的原点归 AppKit 管理，禁止改写；需要改尺寸时只调用 `setPopoverContentSize`。
- **过渡只有一套实现。** 自定义 Hover/Focus 状态使用 `internal/native/macos/transition.go` 的 `newTransition`，配色用 `blendColors` / `fadeColor`。不要另写缓动函数或帧计时器；原生控件沿用系统动画。
- **无障碍：** 自定义视图提供 `accessibilityLabel`、`accessibilityRole`、`accessibilityHelp`；保持键盘导航与“减少动态效果”可用。
- **图标：**
  - 剪贴板面板的功能图标来自 `nsgo-iconify`：主集合为 Tabler，固定按钮用 Lets Icons。保持 24×24 viewBox、2px 描边、圆头圆角，经 `clipboardIconImage` 以 16pt 渲染。
  - 设置窗口展示图标使用 `nsgo-icons-kubai`；设置窗口功能图标使用 SF Symbols。
  - 不要手写图标路径或把 SVG 内联进业务代码，也不要引入其他第三方图标库。
- **交互状态**必须有平滑过渡；请在真机上核对 Hover、Focus、Pressed，不能只看编译通过。

### Windows 与 Linux（共享 NSGo UI）

- 使用 NSGo 官方 `ui`、`desktop` 组件与 `internal/desktopui` 现有代码；不要把 AppKit 视图复制进共享 UI，也不要引入第三方控件层。
- 保持共享 UI 平台中立：平台能力通过 `internal/desktopui/models.go` 的窄接口注入，平台专属行为放在各自的 `internal/desktopapp` 实现或 `internal/native/<platform>`（`windows` 或 `linux`）。
- 共享设置布局、交互状态、图标规则与平台差异见 [`docs/platforms/windows.md`](./docs/platforms/windows.md) 与 [`docs/platforms/linux.md`](./docs/platforms/linux.md)。展示图标使用 `nsgo-icons-kubai`，剪贴板功能图标与 macOS 一样复用 `nsgo-iconify`（Tabler 与 Lets Icons）。
- 请在目标平台上核对 Hover、Focus、Pressed、键盘导航、高 DPI 与浅色/深色状态，不能只看编译通过。

## 设置与本地化

新增一个设置项需要打通每一层：

1. `internal/settings/settings.go`：camelCase 字段、`Default()` 默认值、`Update` 校验。
2. 设置窗口：macOS 设置窗口与 Windows/Linux 共享设置页（`internal/desktopui/settings_pages.go`）各有一个控件绑定自己的路径，并且只归入六个分类中的一个（通用、外观、剪贴板、交互、数据、关于）。
3. `TestSettingsModelAcceptsEveryVisiblePath`、`TestSettingsControlsEmitTheirOwnPath`、`TestEveryScalarSettingBelongsToOneCategory` 必须继续通过，`internal/desktopui/settings_layout_test.go` 的共享设置布局测试也需通过。
4. 两份文案目录：`internal/i18n/locales/zh-CN.json` 与 `en-US.json`。

约束：

- 设置落盘到 `config/settings.json`，使用 `.tmp` + rename 原子替换；对象深合并，数组整体替换。
- 设置中不保存剪贴板正文。
- 所有用户可见文案走 `internal/i18n`，不要在视图里硬编码。英文缺失时才回退中文，正常情况下必须翻译。
- 文案键缺失由 `TestCatalogsShareEveryKey` 拦截，两份目录结构保持一致。

## 数据规范

- **2.0.0 是兼容性基线，也是首个正式发布版本。** 应用只读写 2.0.0 引入的数据格式，不为其他格式添加别名、回退、双解析或版本分支。
- 首次公开发布前直接维护 `internal/database` 的初始 schema；发布后新增 schema 升级，不回改已发布版本。
- 改 schema 时同步检查所有 `SELECT`、`INSERT`、`UPDATE`、`bind` 与测试结构体。
- 已发布契约保持稳定：`content_hash = blake3("<kind>:<content>")`；`updated_at` 表示最近一次复用，备注、收藏、置顶和分组更新不得刷新；图片文件名 `<digest>.png`，位于 `origin/<digest[:2]>/`。
- 日志、崩溃报告和测试快照中不得出现剪贴板正文、密码、Token 或私钥；敏感内容识别与脱敏逻辑必须可测试。
- 备份密码、更新签名私钥（`NSGO_UPDATES_KEY`）和签名证书不进入仓库、CI 日志或测试夹具。

## 检查

提交评审前，按改动类型运行对应检查。

| 改动 | 命令 |
| --- | --- |
| 任意 Go 改动 | `task fmt`、`task vet`、`task test` |
| 并发、监听、数据库 worker | `task race` |
| NSGo 视图、窗口、打包 | `task check`、`nsgo test cmd/ecopaste`、`task build-dev` |
| 设置、i18n、Changelog | `task verify`、`task changelog` |

`task verify` 是标准提交门禁：双语 Changelog、`gofmt`、`go vet`、`go test`。CI 在 macOS、Windows 与 Linux（Ubuntu 24.04）上运行相同检查，并追加 `nsgo check` 和开发构建。Windows 与 Linux 上 `task race` 需要可用的 C 工具链，不可用时跳过并在 PR 中说明。

格式化没有例外：`gofmt -l` 必须没有输出。

### 手工验收

自动化测试不能替代在目标平台真机上使用应用。根据改动覆盖相关子集：

- 冷启动、热启动、退出与重启。
- 全局快捷键唤起/隐藏、菜单栏（macOS）或托盘菜单（Windows 与 Linux）、登录启动。
- 文本、HTML、RTF、图片、文件复制与粘贴；重复复制去重；粘贴不产生采集回环。
- 搜索（单字与长短语）、收藏、置顶、备注、分组、清理。
- 空格预览、拖出、备注编辑、面板固定与失焦隐藏。
- 自定义数据目录、备份导出与导入。
- 平台权限与限制：macOS 覆盖辅助功能权限（以及预览磁盘图片的完全磁盘访问权限）；Windows 无需权限弹窗；Linux 无需辅助功能权限，但需注意 Wayland 合成器会要求确认全局快捷键，以及 [`docs/platforms/linux.md`](./docs/platforms/linux.md) 中记录的 Wayland 前台应用识别与粘贴注入限制。
- 浅色/深色、中文/英文、基本 VoiceOver（macOS）或讲述人（Windows）使用。

在 PR 中写明你实际验证了什么、还有哪些没有验证。

## 提交与分支

- `master` 是受保护的基线，禁止直接提交或推送。
- 从 `master` 切出 `feat/<scope>`、`fix/<scope>`、`refactor/<scope>`、`docs/<scope>` 或 `chore/<scope>`。
- 提交遵循 Conventional Commits，单行格式：`<type>(<scope>): <summary>`。
- 一个独立功能、一个阶段或一个修复对应一个提交，不积累无关改动。
- `summary` 使用祈使语气并描述结果，不写 "update code"、"fix bug" 或 "wip"。
- 不把无关格式化、依赖升级或历史清理混入功能提交。
- 不提交构建产物、用户数据、日志、备份包或本地临时文件。
- 改动在维护者审阅通过后才提交和推送；打开 PR 不代表可以直接合并。

## Changelog

`CHANGELOG.md` 是英文发布历史，`CHANGELOG.zh-CN.md` 是简体中文镜像，两者必须逐版本、逐章节、逐条目对应。PR 不直接修改这两个文件；发布时由维护者把 `changelog.d/` 中的片段聚合进两份 Changelog。

- Changelog 面向最终用户，只记录对用户有实际意义的重要功能、新增能力和重大改进；普通 Bug 修复、内部重构、UI 微调、代码优化和临时性问题不写入，仅崩溃、数据丢失、安全或兼容性等显著影响的修复合并为一条面向用户的说明。完整规范见 `AGENTS.md` §9。
- PR 包含用户可见变更时，在 `changelog.d/` 新增一个双语片段，例如 `changelog.d/windows-panel-dpi.md`（使用简洁的主题短名，小写 kebab-case；不需要填写 PR 编号前缀）：

  ```markdown
  ---
  type: fix
  ---

  EN: 面向用户的英文变更说明
  ZH: 对应的中文说明
  ```

  `type` 只能是 `feature`、`fix`、`perf`、`revert` 或 `upgrade`；`upgrade` 对应 `⚠️ Upgrade Notice`，不生成署名。描述直接从用户可感知的结果写起，不要以列表符号、Conventional Commits 前缀、署名、PR 链接或 Commit 链接开头。多行描述会用单个空格拼接，`EN` 与 `ZH` 中的 Markdown 链接必须一致。完整格式见 [`changelog.d/README.md`](./changelog.d/README.md)。
- 可选 front matter `commit: <40 位小写 SHA>` 用于指定署名与排序使用的主分支 Commit（例如迁移已有条目或 cherry-pick 场景）；未填写时使用片段首次进入当前分支历史的 Commit。
- 同一未发布功能的后续调整直接修改已有片段，不新增第二条；若该片段尚未进入默认分支，先将其 cherry-pick 到当前分支再修改。
- 两份 Changelog 只保留已发布版本，不设 `Unreleased` 占位段落。PR 阶段只写片段描述，片段文件名不需要填写 PR 编号；贡献者、PR 与 Commit 署名在发布折叠时从片段 Commit 的 GitHub 元数据自动生成，不在 PR 中手写；折叠命令会检查每个片段对应的 Commit 已存在于当前分支历史中。
- 新增或修改片段后运行 `task changelog`。该检查同时校验两份 Changelog 与全部片段，并禁止在 PR 中直接修改 `CHANGELOG.md` 或 `CHANGELOG.zh-CN.md`；维护者确认的发布折叠或迁移 PR 可添加 `changelog-rollup` 标签放行直接修改检查。
- 章节顺序固定为 `✨ Features`、`🐛 Bug Fixes`、`⚡️ Performance`、`⏪ Reverts`、`⚠️ Upgrade Notice`；中文使用既有映射（`✨ 新功能`、`🐛 问题修复`、`⚡️ 性能优化`、`⏪ 回退`、`⚠️ 升级说明`）。

## 发布流程（维护者）

当前自动发布流水线构建并发布 macOS DMG、Windows x64/ARM64 安装包，以及 Linux x64/ARM64 安装包（`.deb`、Arch `.pkg.tar.gz`、带 `.zsync` 的 `.AppImage` 与 `install.sh`）。

1. 在 `cmd/ecopaste/nsgo.yaml` 中同时递增 `version` 与 `build_number`。
2. 运行 `task changelog-release -- <version>` 聚合待发布片段（可加 `--date YYYY-MM-DD`，先用 `--dry-run` 预览）。审阅两份 Changelog 的 diff 与生成的署名后，提交本次发布日志聚合再打标签。
3. 运行 `task verify`。
4. 打 `v<version>` 标签并推送。`.github/workflows/release.yml` 会：
   - 校验标签与 `nsgo.yaml` 版本一致；
   - 将 macOS 签名证书（`MACOS_SIGNING_CERTIFICATE` 与 `MACOS_SIGNING_CERTIFICATE_PASSWORD`，由 `scripts/macos-signing-cert.sh` 生成一次）导入临时钥匙串，以固定的 `EcoPaste Code Signing` 身份构建两个 macOS 架构，并校验指定要求始终是标识符 + 证书；
   - 构建 Apple Silicon 与 Intel 两个架构的 DMG、Windows x64 与 ARM64 安装包，以及 Linux x64 与 ARM64 的 DEB、Arch、AppImage 安装包与 `install.sh`；
   - 合并并用 `NSGO_UPDATES_KEY` 签名 macOS、Windows 与 Linux 三端更新清单，由两份 Changelog 生成发布说明并运行更新预检；
   - 创建 GitHub Release，下载区只列出实际构建的平台与架构（Windows 行标注 `Windows 10+`，Linux 行分三行标注 `Linux`、`Ubuntu 24.04+`、`GTK 4.14+`，macOS 行附 Homebrew 徽标，Windows 行附 Scoop 徽标）。
5. 本地只用 `scripts/release-notes.sh` 预览发布说明，不手写说明，也不保留 `docs/releases/*.md`。

`NSGO_UPDATES_KEY`、`MACOS_SIGNING_CERTIFICATE` 与 `MACOS_SIGNING_CERTIFICATE_PASSWORD` 只存在于 GitHub Actions secret，禁止打印、提交或粘贴到 issue。更换 macOS 签名证书会让所有用户的辅助功能与完全磁盘访问授权失效一次，应保持证书不变。

## Pull Request 规范

在 GitHub 上新建 PR 时会自动加载 [`.github/PULL_REQUEST_TEMPLATE.md`](./.github/PULL_REQUEST_TEMPLATE.md)，它是 PR 描述的规范格式。PR 标题遵循 Conventional Commits，例如 `fix(clipboard): ...`、`feat(settings): ...`。

- 如实填写改动概述、修改动机、具体变更、关联 Issue、变更类型、涉及平台、测试与验证及审查重点等内容。不适用的小节或检查项直接删除，不要保留空标题或占位文字。
- 关联 Issue 与回复 Issue 作者分开处理：创建 PR 时只在“关联 Issue”中填写关联关键词，不要在 Issue 下评论或通知作者；回复由维护者在确认 PR 值得保留后单独处理。
- 涉及可视化变化时提供对应证据：UI 或界面调整必须附修改后的截图；交互逻辑或动态效果尽量提供 GIF 或视频；Bug 修复尽量提供修复前后的对比截图。非 UI 改动在“测试与验证”中给出实际结果即可。
- 测试说明必须真实：写明测试环境的平台、系统版本与架构、执行过的命令与结果、手工验证覆盖的路径以及未验证的项。新增功能和 Bug 修复请补充对应测试，无法补充时说明原因。
- 需要维护者重点关注的内容、潜在风险、新依赖或后续工作写在“审查重点与风险”中；新依赖需说明引入原因、考虑过的替代方案与移除条件。
- 使用 `gh pr create` 创建 PR 时，用 `--template .github/PULL_REQUEST_TEMPLATE.md` 载入模板（或手动套用相同结构），再填写实际内容并删除不适用的提示与占位文字，不要把原始模板原样留在描述中。

## PR 检查清单

- [ ] 已自查 diff，改动聚焦单一目的，未混入无关修改，并遵守受支持平台（macOS、Windows 与 Linux x64/ARM64；Linux 限制见 `docs/platforms/linux.md`）与原生 UI 边界。
- [ ] 相关检查已通过：`task verify`；涉及并发、监听或数据库时补跑 `task race`；涉及视图、窗口或打包时 `task check` 与 `task build-dev` 通过。
- [ ] 新增功能和 Bug 修复已补充对应测试，或在 PR 中说明未补充的原因。
- [ ] 受影响的文档已同步（`docs/`、平台规则、README、CONTRIBUTING 等）。
- [ ] 用户可见改动已在 `changelog.d/` 新增双语片段并通过 `task changelog`（不要直接修改 `CHANGELOG.md` / `CHANGELOG.zh-CN.md`）；无需片段时已在 PR 中说明原因。
- [ ] 涉及界面文案或设置项时，已同时更新 `zh-CN.json` 与 `en-US.json`，并端到端接通设置模型、默认值、校验、UI 控件、分类与测试（不适用可删除）。
- [ ] diff 中没有剪贴板正文、密钥、构建产物、日志或本地数据。
- [ ] 新依赖已完成许可证、受支持平台、CGO 与体积评估，并在 PR 中说明理由（无新依赖可删除）。

## 许可证与第三方资源

贡献按 [Apache License 2.0](./LICENSE) 接受。新依赖必须许可证兼容、支持受支持目标（macOS Apple Silicon/Intel、Windows x64/ARM64 与 Linux x64/ARM64）且不依赖 CGO，并锁定到确切版本。引入前评估维护活跃度、安全记录与包体积，并在 PR 中记录原因。

展示图标可使用 `nsgo-icons-kubai`，剪贴板功能图标使用 `nsgo-iconify`。CC-BY 图标集必须同步更新 `NOTICE`，新增署名需打包进应用内的 `THIRD_PARTY_NOTICES.txt`。
