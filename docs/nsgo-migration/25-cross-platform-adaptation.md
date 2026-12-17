# 25 · Windows 与 Linux 跨平台适配

> 状态：进行中。长期分支 `feat/cross-platform-adaptation`，所有跨平台适配围绕同一个 PR 推进；合并前 macOS 行为保持不变。
> 平台专属规则见 [`docs/platforms/windows.md`](../platforms/windows.md) 与 [`docs/platforms/linux.md`](../platforms/linux.md)。

## 1. 范围与原则

- **Windows 优先**：按垂直切片逐步实现实际核心功能，以 macOS 当前功能和行为为参考，但不复制 AppKit 实现。
- **Linux 先做 UI 壳子**：与 Windows 共用同一套 NSGo 官方 UI 代码，先保证可构建、可显示、可交互的壳子，不接数据库、剪贴板、快捷键等实际功能。
- **UI 统一**：Windows 与 Linux 共用 `internal/desktopui`，基于 NSGo `ui` 组件、`core` 状态与 `desktop` 窗口能力；不为两个平台分别维护 UI。macOS 的 AppKit 原生视图（`internal/ui` + `internal/native/macos`）继续保留，不受影响。
- **复用优先**：共享业务与数据契约继续使用 `internal/presentation`、`internal/database`、`internal/settings`、`internal/storage`、`internal/backup`、`internal/clipboard`、`internal/sourceapp`、`internal/i18n` 等；平台差异只放在消费方定义的窄接口或平台叶子层。
- **不预先抽象**：只有出现实际消费者（Windows 或共享 UI）时才提取接口，避免为“以后可能需要”建立大而全的平台接口。
- **NSGo 优先**：窗口/面板/托盘/全局快捷键/通知/文件选择/主菜单/剪贴板异步服务先查 NSGo 官方能力；只有同步时序或平台缺口（如 Windows 同步剪贴板读写、粘贴注入）才在 `internal/native/<platform>/` 补窄桥接。

## 2. 现有 macOS 实现研究

### 2.1 分层与依赖

| 层 | 目录 | 当前职责 | 跨平台判断 |
| --- | --- | --- | --- |
| 入口 | `cmd/ecopaste` | 注册 AppKit 组件并启动 `Application.Run` | 需按平台拆分入口；共享 NSGo UI 入口新建 |
| 应用编排 | `internal/app` | 存储/设置/数据库初始化、剪贴板运行时、历史/设置模型、备份、分组、托盘/快捷键/通知编排 | 大部分业务可复用；直接引用 `native/macos` 的函数需要改为平台实现或共享入口 |
| macOS UI 状态 | `internal/ui` | 历史面板与设置页的 AppKit 视图状态机、事件转发、查询/分页/通知命令 | 与 AppKit 组件和 `core.Native` props 强绑定；macOS 保持现状，不强行改造为跨平台 UI |
| 展示契约 | `internal/presentation` | `HistoryItem`/`HistoryRow`/`HistoryQuery`/`PreviewContent`/`SettingsValues`/`SettingsChange`/面板几何/选择分页规则 | **纯 Go，直接复用** |
| 业务模块 | `internal/clipboard`、`internal/database`、`internal/settings`、`internal/storage`、`internal/backup`、`internal/sourceapp`、`internal/shortcut`、`internal/i18n`、`internal/logging` 等 | 采集/表示/去重/敏感检测、SQLite schema 与仓储、设置 patch/merge、资源路径、`.ecopastebak`、来源应用策略、文案与日志 | 基本可复用；`renameio/v2` 与 `storage.Mode` 是已知平台边界 |
| macOS 原生叶子层 | `internal/native/macos` | NSPasteboard、AX/FDA/TCC、CGEvent 粘贴、NSPanel/设置控件、通知、文件面板、应用枚举与图标、备份导入导出对话框 | 全部 darwin-only，不移植到其他平台；新平台按相同职责重写 |
| 更新 | `internal/update` | 检查更新与 Sparkle/appcast 集成 | 依赖 macOS 通知与更新服务，后续 Windows 单独处理 |
| 粘贴注入 | `internal/keystroke` | darwin-only `SendPaste` | 需要 Windows 实现（如 SendInput），Linux 暂不实现 |

### 2.2 macOS 平台耦合点（适配前）

- `internal/app` 的共享业务文件直接 import `internal/native/macos`，并在包级变量/函数中调用 `OpenURL`、`OpenPath`、`RevealPaths`、`SavePanel`、`Confirm`、`FrontmostApp`、`ShowNotice`、`Pasteboard*`、`Permission*`、`AppIcon*` 等。Windows 入口若直接编译 `internal/app` 会因 AppKit 桥接（`purego/objc`）失败。
- `internal/ui` 与 `internal/ui` 测试直接引用 `macos.PanelComponent`、`macos.SettingsComponent`、`macos.Notice`、`macos.InitialSettingsTab` 等。
- `internal/update` 直接调用 `macos.Notice` / `ShowNotice` / `Confirm` / `Activate`。
- `internal/keystroke` 只有 darwin 实现。
- `internal/settings`、`internal/storage`（以及依赖它们的 `backup`、`clipboard`）使用 `github.com/google/renameio/v2 v2.0.2`，该库不带 Windows 实现，导致 Windows 构建报 `undefined: renameio.WriteFile`。
- `internal/storage/paths.go` 的 `Mode()` 依赖可执行路径 `.app/Contents/MacOS/` 与 bundle ID 判断开发/正式模式；`DefaultBase()` 使用 `os.UserConfigDir()` + `com.ayangweb.eco-paste`，未区分 Windows/Linux 数据根。
- `internal/app/instance.go` 使用 `syscall.Flock` + `SIGUSR1` 单实例唤醒，仅 darwin 编译。

### 2.3 已确认的平台边界

- 历史、预览、分组、设置值、面板几何、列表选择/分页、字节格式化等纯规则已在 `internal/presentation`，Windows/Linux 直接复用。
- 剪贴板业务 `internal/clipboard` 定义 `Source` / `Writer` / `Service` / `Watcher` 接口，平台只需实现同步读写适配器。
- 来源应用策略与 `sourceapp.AppInfo` 通用；应用枚举是平台能力。
- 备份格式、加密容器、数据库 schema、设置 patch/merge 通用；文件选择器、密码输入对话框是平台 UI 能力。
- 窗口状态、外部文件路径、来源应用 ID 属于平台事实；不跨系统迁移，不增加旧格式探测或兼容层。

## 3. Windows 与 Linux 共用 UI 方案

### 3.1 结构

```text
cmd/ecopaste/
  main_darwin.go        # macOS 现有入口（AppKit 组件）
  main_desktop.go       # Windows/Linux 共用入口，启动 internal/desktopapp
  nsgo.yaml             # 平台构建配置（macOS 现有；Windows/Linux 目标逐步接入）
internal/desktopui/     # Windows + Linux 共用的 NSGo 官方 UI（双窗口视图）
  models.go             # 消费方窄接口（HistoryModel / SettingsModel / Model）
  history.go            # 历史状态层：列表/搜索/筛选/收藏/预览/复制粘贴/删除/清空
  icons.go              # Kubai 展示图标、颜色映射、设置 tab 与筛选定义
  functional_icons.go   # 功能性图标映射（与 macOS 相同的 nsgo-iconify Tabler/Lets Icons 源）
  controls.go           # 面板图标按钮/菜单触发面、pill 与分段按钮、Kubai 图标色块
  settings.go           # 设置主窗口视图（macOS 同款顶部 6 tab + 分组卡片）
  settings_shortcut.go  # 设置页快捷键录制字段（录制/清除/重复校验与暂停热键）
  panel.go              # 剪贴板面板根视图：胶囊栏/搜索/筛选/工具栏/失焦隐藏
  panel_list.go         # 面板列表、富行（来源应用图标/图片缩略图/类型图标回退）与空状态
  panel_preview.go      # 预览浮层、操作按钮、底部计数条与确认框
internal/desktopapp/    # Windows/Linux 共用装配与平台实现注入
  run.go                # nsgo.Run 启动、双窗口创建与切换、主题/语言应用
  shell.go              # 托盘/全局快捷键到面板与设置窗口的路由
  settings.go           # 设置路径映射、设置值读取与持久化
  windows.go / linux.go # 平台服务组装（Windows 接设置与历史数据库，Linux 空壳占位）
  windows_icons.go      # Windows 来源应用图标缓存（按 exe 路径提取并写入 AppIconStore）
internal/native/windows/ # Windows 原生叶子层（同步剪贴板、粘贴注入、前台应用与图标提取）
internal/native/linux/   # Linux 原生叶子层（后续需要时添加）
```

### 3.2 UI 复用约束

- `internal/desktopui` 只依赖 NSGo `ui`/`core`/`desktop`、`internal/i18n`、`internal/presentation` 和自身定义的窄接口；不导入 `internal/native/macos`、`internal/ui`、AppKit 类型或平台专属包。
- 两个平台使用同一套 NSGo 官方 UI 组件（`ui.View`/`ui.Button`/`ui.Input`/`ui.List`/`ui.Tabs` 等，按实际 API 使用），不各自绘制或维护分叉组件。
- 展示数据统一走 `internal/presentation` 契约；平台入口只负责把真实的数据库/剪贴板/设置服务或 Linux 占位模型注入。
- Linux 壳子展示与 Windows 相同的导航、历史与设置布局，但模型返回空数据并禁用写操作；不连接数据库、不监听剪贴板、不注册全局快捷键。
- 功能完成后逐步把 Windows 真实行为接入共享 UI；macOS 的 `internal/ui` 与 `internal/native/macos` 保持不变。

### 3.3 为何不直接复用 `internal/ui`

`internal/ui` 的状态机建立在 AppKit `core.Native` 组件、props/command 协议和 macOS 专属交互之上；把它硬改成跨平台会同时牵动 macOS 面板与设置窗口，违背“保持 macOS 现有功能和行为不受影响”。因此共享的是展示契约、业务模块与 i18n，Windows/Linux 视图统一在 `internal/desktopui` 基于 NSGo 官方 UI 重建。

## 4. 迁移顺序

每个步骤是独立可验证的小模块，完成检查后单独提交并推送到长期分支，持续更新 PR。

| 顺序 | 模块 | 内容 | 验证 |
| --- | --- | --- | --- |
| 0 | 分支、规则与调研 | **已完成（2026-12-16）**：长期分支 + PR；平台规则、平台矩阵、本文件 | `git status`、文档一致性 |
| 1 | 跨平台原子写入 | 用标准库实现的原子写替换 `renameio/v2`，保留 macOS/Linux 的目录 fsync 与 Windows 的 ReplaceFile/MoveFileEx 语义 | 全仓 `go vet ./...`、`go test ./...`、Windows/Linux 交叉编译共享包 |
| 2 | 共享 NSGo UI 壳子 | **已完成（2026-12-16）**：新增 `internal/desktopui` 与 `internal/desktopapp`、平台入口拆分；Windows/Linux 可构建并显示同一套壳子，Linux 为占位模型 | `go build` Windows/Linux、`nsgo check -target windows_x64,linux_x64`、共享 UI 单元测试 |
| 3 | Windows 数据与设置 | Windows 接真实数据根、设置存储与历史查询；共享 UI 显示真实历史/设置值，Linux 仍占位（设置读写、数据目录打开与历史只读查询已随步骤 2 接入，剩余数据根与身份规则） | Windows 构建/单测；临时数据根运行验证 |
| 4 | Windows 剪贴板管线 | **进行中（2026-12-16）**：`internal/native/windows` 同步剪贴板读写（文本/HTML/RTF/DIB→PNG/文件）、`ForegroundApp` 来源应用、`desktopapp` 轮询监听与自动入库已接入；共享剪贴板面板支持“复制 / 复制为纯文本 / 粘贴”动作（写回经 `Service.WriteItem` 与自写抑制）、收藏/置顶切换、删除（受收藏/置顶保护，按设置弹确认框；图片同步清理资源）与清空历史（确认框提供保留收藏置顶/清除全部/取消，经 `clipboard.Service.Clear` 删除并清理图片文件）。`SendPaste` 使用 `SendInput` 注入 Ctrl+V，已完成一次性文本框真机验证；粘贴动作隐藏剪贴板面板后由 `SendInput` 粘贴；面板失焦隐藏经共享 `desktopui` 生命周期回调 + 宿主 `panel.Hide()` 接入并支持置顶，托盘菜单支持暂停/恢复采集，完整应用内交互与真机失焦隐藏仍待真机验收 | 剪贴板单测 + Windows 真机复制/粘贴验收 |
| 5 | Windows 系统能力 | **进行中（2026-12-16）**：已接入 NSGo 托盘（左键切换面板、菜单打开剪贴板/暂停恢复采集/设置/退出、显示托盘图标开关动态生效）、app scope 启动与全局快捷键（Alt+C 切换面板、Alt+X 显示设置窗口）、复制后隐藏面板（`content.copyThenHideWindow`）与开机自启（`internal/autostart` 共享服务 + NSGo `SetLaunchAtLogin`/`LaunchAtLogin`）；设置窗口关闭拦截为隐藏回托盘；分组管理已落地（`presentation.GroupNameMaxChars`/`NormalizeGroupName` 共享校验、`HistoryModel` 扩展分组 CRUD 与移动、`windowsHistory` 落库、分组胶囊栏含溢出菜单、分组新建/重命名 Popover 与删除确认、历史行右键菜单与移动到分组子菜单、`CompactOff` 修正菜单/对话框形态）；设置页快捷键录制与动态重绑已落地（通用页 Keyboard Shortcuts 分组、录制/清除/重复校验、保存后即时重绑且录制期间暂停旧热键）；后续继续文件与确认对话框、备份导出导入、单实例 | Windows 真机手工验收 |
| 6 | Windows 更新与发布 | 更新检查、`nsgo.yaml` Windows 目标、安装包与 CI | `nsgo check/build`、安装包安装/卸载/自启验收 |
| 7 | Linux 收尾 | 共用 UI 跟随 Windows 功能演进；后续再立项 Linux 核心功能 | `nsgo check -target linux_x64`、Linux 桌面手工验收 |

## 5. 构建与检查基线

- 工具链：Go 1.27.5、NSGo CLI v0.6.0（与 `go.mod` 一致）、Task（go-task）v3.55.0；`CGO_ENABLED=0`。
- 任务入口：仓库根目录的 `Taskfile.yml` 提供跨平台任务，Windows/macOS/Linux 统一用 `task <name>`，不依赖 make。`task vet`/`task test`/`task race` 通过 `scripts/pkglist` 只针对当前平台可构建的包执行（仅跳过 `build constraints exclude all Go files` 类错误，真实依赖/编译错误仍会失败）；`task check`、`task build-dev` 与 `task build` 按宿主平台选择 NSGo target。
- Windows 本机构建：`task verify`、`task check`（`nsgo check -target windows_x64,linux_x64 cmd/ecopaste`）、`task build-dev`（`-target windows_x64 -installers=false`）；只编译入口用 `go build ./cmd/ecopaste`。
- 每次推送前至少运行：`task verify`（changelog + fmt + vet + test）；涉及并发追加 `task race`；涉及 NSGo 入口运行 `task check` 与 `task build-dev`。
- macOS 回归：仅修改共享模块时，在可用的 macOS 环境/CI 上运行对应检查；本机 Windows 无法运行 AppKit 测试时需在汇报中明确未验证项。

## 6. 决策记录

- **2026-12-16 · 长期分支**：新建 `feat/cross-platform-adaptation` 并从最新 `origin/master` 创建，所有 Windows/Linux 适配提交只进入该分支，PR 合并前不改 `master`。
- **2026-12-16 · UI 引擎**：Windows 与 Linux 统一使用 NSGo 官方 `ui` 组件（Windows Direct2D/DirectWrite，Linux GTK4/Pango/Cairo）；不使用 WebView/自绘跨平台 UI，不改 macOS AppKit 视图。
- **2026-12-16 · 原子写入**：移除 `renameio/v2`，以标准库实现 `internal/atomicfile`（写入同目录临时文件、Sync、原子替换），Windows 用 `MoveFileExW(MOVEFILE_REPLACE_EXISTING|MOVEFILE_WRITE_THROUGH)`，Unix 保留目录 fsync；同步更新 `go.mod`、`go.sum` 与文档中的依赖记录。
- **2026-12-16 · Linux 范围**：只做共享 UI 壳子与基础窗口运行，使用占位模型，不接入真实数据/剪贴板/快捷键。
- **2026-12-16 · 共享 UI 壳子（步骤 2）**：新增 `internal/desktopui`（NSGo `ui` 组件，导航侧栏 + 历史列表/搜索/筛选/只读预览 + 设置分组页）与 `internal/desktopapp`（`nsgo.Run` 装配、主题/语言应用）；`cmd/ecopaste` 拆为 `main_darwin.go` 与 `main_desktop.go`。Linux 注入只读占位模型；Windows 同步接入现有 `settings.Store` 读写与 `database`/`storage` 历史只读查询，作为步骤 3 的首个切片。Windows 打包身份与数据根仍沿用现有 `storage.Default()` 开发模式，待发布配置阶段实现并回写 `docs/platforms/windows.md`。
- **2026-12-16 · 主题与语言**：共享 UI 设置页的 `appearance.theme` / `appearance.language` 经 `desktopSettings` 持久化后，通过 `cx.Post` 在 UI 图线程调用 `cx.SetAppearance` 与 `i18n.Publish`，与 macOS 的“保存在先、运行态随后应用”策略一致。
- **2026-12-16 · Windows 剪贴板桥接**：`internal/native/windows` 使用 `syscall.NewLazyDLL`（与 NSGo 相同，不引入 `golang.org/x/sys` 等新依赖）调用 Win32 剪贴板 API；读支持 `CF_UNICODETEXT`、`HTML Format`（按 CF_HTML 偏移取 fragment）、`Rich Text Format`、`CF_DIB`/`CF_DIBV5`（24/32 位 BI_RGB 与 32 位 BI_BITFIELDS，转 PNG）、`CF_HDROP`；写按 文件 → 图片（`CF_DIB` + 注册格式 `PNG`）→ 文本/HTML/RTF 的优先级写入，文本附带 `HTML Format`（标准 CF_HTML 头）与 `Rich Text Format`。来源应用取前台窗口进程可执行路径（ID）与去扩展名文件名（展示名），暂不缓存应用图标。`desktopapp` 复用共享 `clipboard.Watcher`/`Guard`/`Service` 轮询 `GetClipboardSequenceNumber` 并自动入库，通过 `changed` 通道驱动共享 UI 刷新。
- **2026-12-16 · 共享桌面壳（Windows 系统能力）**：启动从 root view 迁到 `nsgo.Run(func(app){ nsgo.SetMainView(...) })` app scope，使 Windows 全局快捷键可注册；共享 UI 通过 `Model.Navigate` 通道接收宿主页面切换请求，托盘/快捷键统一经 `shell.show(page)` 导航并聚焦主窗口。托盘图标使用打包 PNG（`internal/desktopapp/assets/tray.png`），菜单为“打开剪贴板 / 设置 / 退出”，`general.trayIcon` 变更经 `desktopSettings.onTrayIcon` 动态创建/移除；快捷键默认值来自 `settings.Shortcuts`，经 `shortcut.NSGoKey` 归一化后由 `desktop.RegisterHotKey` 在启动时注册（macOS `internal/app/hotkeys_registration.go` 同步复用 `shortcut.NSGoKey`，行为等价）。`content.copyThenHideWindow` 开启时，历史复制写回成功后经 `app.Post` 的 `window.Hide()` 隐藏主窗口；粘贴动作同样改为隐藏主窗口后延迟 120ms `SendPaste`，替代此前的最小化。Linux 壳子仍不调用托盘/快捷键平台服务，但共用 `shell.go` 参与 Linux 编译以免分叉；托盘/快捷键的真机焦点回退与系统快捷键占用尚未验收。快捷键录制/动态重绑、暂停采集/检查更新菜单项与关闭窗口隐藏到托盘留待后续切片。
- **2026-12-16 · 开机自启**：把 macOS `internal/app/autostart.go` 的并发/时序逻辑抽到共享 `internal/autostart.Service`（gate 串行化、5 秒超时、系统状态查询/设置均在 app scope 的临时 child scope 执行、验证系统状态后再持久化、启动时异步同步），macOS `internal/app` 保留薄适配层与原有测试；Windows 在 `desktopapp` app 启动时创建并 `SyncAsync`，`desktopSettings.Apply("general.autoStart")` 经 `Service.ApplySetting` 先调用 NSGo `desktop.SetLaunchAtLogin`/`LaunchAtLogin` 再写入 `settings.json`，失败不落盘。Windows Run 键/MSIX StartupTask 由 NSGo 处理，不覆盖用户或策略禁用的启动项；NSGo 系统调用失败按日志记录，设置页显示通用保存失败提示。
- **2026-12-16 · 清空历史**：共享 `desktopui` 历史页在非只读模式提供“清除历史”按钮与三动作确认框（取消 / 保留收藏和置顶 / 清除全部，后两者分别调用 `HistoryModel.Clear(ctx, false)` 与 `Clear(ctx, true)`），成功后将列表选择与预览清空并重载，失败在列表上方显示统一错误提示；Windows `windowsHistory.Clear` 复用 `clipboard.Service.Clear`（删除数据库行并清理对应图片文件）并触发历史刷新信号；Linux 占位模型返回不可用。只读壳子不显示该按钮。
- **2026-12-16 · 打开数据目录**：共享设置页“数据”分组新增“打开数据目录”按钮（`shell.openDataFolder`），`SettingsModel` 增加 `OpenDataDir() error`；`desktopSettings` 委托宿主回调，Windows 在 app scope 通过 `core.Scope.OpenFile(core.SharedFile{Path: paths.Root})` 打开资源管理器并等待平台结果（5 秒超时与失败提示），Linux 只读壳子按钮禁用。headless 测试验证按钮触发 `OpenDataDir` 以及 NSGo `OpenedFiles` 记录到当前数据根。
- **2026-12-16 · 跨平台任务入口**：master 用 `Taskfile.yml` 替换 Makefile 后，为 Windows 补齐跨平台行为：`vet`/`test`/`race` 经 `scripts/pkglist` 过滤当前平台可构建的 Go 包；`check`/`build-dev`/`build` 根据宿主平台选择 NSGo target，Windows/Linux 开发构建附加 `-installers=false`；Windows/Linux 平台规则同步改用 `task` 命令。
- **2026-12-16 · 托盘暂停采集**：共享桌面壳 `shell` 增加 `paused`/`onTogglePause` 回调，托盘菜单在“打开剪贴板”与“设置”之间插入“暂停 / 恢复采集”项（按当前状态动态显示 `TrayPause` 或 `TrayResume`）；Windows 在 `onApp` 绑定到 `windowsClipboardRuntime.watcher` 的 `Paused()` / `SetPaused(!Paused())`，复用共享 `clipboard.Watcher` 的暂停与唤醒逻辑（暂停后停止轮询且不写入历史）。Linux 壳子不安装托盘服务。headless 测试覆盖菜单切换与恢复。同时为共享 `clipboard.Watcher` 增加 `Start(ctx) <-chan struct{}`（在返回前同步记录当前剪贴板计数基线并启动 goroutine），Windows 运行时改用 `Start`，避免 watcher 启动调度窗口吞掉构造后立即发生的首次复制；新增单测覆盖基线捕获与取消退出。
- **2026-12-16 · 双窗口 UI 对齐（首个 UI 模块）**：把共享桌壳从 960×640 侧栏单窗口重构为与 macOS 一致的双窗口架构：主窗口是固定宽 480、最小高 420 的设置窗口（顶部 6 个 Kubai 图标 tab，视觉尺寸/颜色/双图层选中图标沿用 `internal/ui/settings.go` 的 NSGo 版本；内容区 6 页分组卡片保留全部既有设置项、TestID 与 Apply 路径，每条设置增加 Kubai 图标色块；只读提示与错误条使用 Kubai 图标）；剪贴板面板改用独立 `desktop.OpenPanel` 透明无边框面板（436×576，含 8pt 阴影留白，内容为 420×560 连续圆角卡片），包含顶部“全部/收藏”胶囊、带 Kubai 图标的搜索框、筛选菜单、窗口置顶/清空/设置工具按钮、富行列表（图片缩略图/Kubai 类型图标块、标题/预览/meta/收藏与置顶标记）、选中行绝对定位预览浮层（标题/meta/关闭、Kubai 图标动作 pill、加载/图片/文件/文本/富文本内容、通知）、底部计数/通知条与清空/删除确认框；空状态按加载/失败/搜索无结果/收藏/类型分别配 Kubai 图标与文案。`Model` 改为 `OpenSettings func()`、`OnFocusLost func()`、`Pinned *core.Signal[bool]` 等双窗口回调；`historyState` 改为纯状态层并新增 `FavoriteOnly`、筛选/搜索与选择清理；`panelList` 用 `core.Dynamic` 订阅 `rows` 信号，修复列表数据刷新不重绘（新增更新通道回归测试）。宿主 `desktopapp` 用 `nsgo.StartHidden` 隐藏启动主设置窗口、`desktop.ShutdownOnExplicit` 常驻托盘、拦截设置窗口关闭改为隐藏；托盘左键与 Alt+C 切换面板，托盘菜单/Alt+X/面板设置按钮显示设置窗口；面板失焦经 `Model.OnFocusLost` 在非置顶时隐藏，复制/粘贴隐藏面板后注入 Ctrl+V。Windows/Linux 共用该双窗口视图；Linux 仍无托盘/快捷键且启动显示设置窗口。headless 测试覆盖面板渲染与预览动作、分类胶囊与筛选菜单、列表更新刷新、删除/清空确认、设置六页 tab 与打开数据目录、失焦仅隐藏面板与置顶保护、托盘/快捷键路由；Windows 真机已目视检查设置窗口与面板布局、搜索/列表/预览浮层（截图验收，不含高 DPI/多显示器）。下一步继续 UI 对齐：图标字重与空状态、窗口定位/记忆、键盘导航与更多 macOS 交互细节，再补功能细节。
- **2026-12-16 · 面板键盘快捷键与快捷键帮助（第二个 UI 模块）**：对照 macOS `panel_shortcuts.go`、`panel_search_keys.go` 与 `panel_selection.go`，在共享面板补齐键盘交互：面板激活时搜索框自动聚焦（`ui.Input.AutoFocus`/`core.Ref.Focus`），上下键用 `presentation.NextRowIndex` 移动选择并滚动列表（不强行打开预览浮层，鼠标点击行仍打开预览），Enter 或 `ui.List.OnActivate` 粘贴，Ctrl+1–0 按序号粘贴，Ctrl+C 复制、Ctrl+D 收藏、Ctrl+T 置顶、Ctrl+P 固定窗口、Ctrl+F 聚焦搜索、Space 预览、Delete 请求删除、Esc 逐级关闭快捷键帮助→预览→面板；`mod+c`/`space`/`delete` 保持 NSGo 默认 `KeyAuto`，搜索框聚焦时让位文本编辑，其余应用级组合键使用 `KeyAlways` 覆盖。新增 `Model.OnHide` 供 Esc 显式关闭面板（不受窗口置顶保护，只有失焦隐藏受 `Pinned` 保护）。面板底部新增 Kubai `Keyboard` 图标按钮（Soft 变体）与 `base.Popover` 快捷键帮助弹层（11 条快捷键，键位通过 `cx.KeyLabel` 生成 Windows 文案如 `Ctrl+1–0`/`Del`/`Esc`），Ctrl+K 同步切换；`kubaiMenuFace` 透传 `Variant`。新增 `panel_keys_test.go` 覆盖弹层开合、键盘导航粘贴、序号粘贴、功能开关、搜索自动聚焦与 Esc 语义；Windows 真机已目视检查弹层布局与键位，尚未覆盖全部快捷键的真机焦点场景。
- **2026-12-16 · 设置下拉值对齐与即时刷新（UI 修复）**：修复设置页主题、语言、窗口位置下拉框显示空白：桌面 UI 原先使用 `system`/`follow`，而真实设置值是 `auto`/`followCursor`；改为直接引用 `internal/settings` 的常量（`ThemeAuto`、`LanguageAuto`、`PositionFollowCursor` 等）。同时修复选择后字段仍显示旧值：NSGo 主题切换会重建窗口 scope 并丢弃绑定到旧 scope 的完成回调，改为先乐观更新 `settingsState.values`，通过 `Model.Post`（Windows 宿主接 `app.Post`）回传保存结果，失败时恢复 `SettingsModel.Load()` 并显示统一错误提示；`OpenDataDir` 也改用宿主的 `Post`。为下拉框补充 `settings-<path>` TestID，新增 `TestSettingsSelectsRenderStoredValues`、`TestSettingsSelectAppliesAndShowsNewValue`、`TestSettingsSelectRollsBackOnApplyFailure` 覆盖默认值显示、即时更新与失败回滚；Windows 真机已验证主题切换时界面主题与选中项同步更新。
- **2026-12-16 · 面板位置模式与位置记忆（第三个 UI 模块）**：`desktopapp/panel_placement.go` 在显示剪贴板面板前读取 `clipboard.window.position`，通过 NSGo `desktop.Monitors` 与 `CursorPoint` 获取顶层屏幕点和指针位置，翻转成共享 `presentation.PanelOrigin` 使用的左下角坐标空间计算 origin 后再翻转回 NSGo 左上角 `WindowFrame`，经面板 scope 的 `desktop.SetWindowFrame` 定位；三种模式（跟随光标、屏幕居中、记住位置，无保存 frame 时回退居中）与 macOS 共享纯几何策略与 `PanelScreenMargin`。`windows.go` 打开 `storage.OpenWindowState(paths.State)`，隐藏面板（含失焦、Esc、粘贴、打开设置、切换面板）统一经 `hidePanel` 写回 `panel.Frame()`，重启后按保存的左上角坐标恢复；所有窗口显示路径共用同一 `showPanel`，用序号避免隐藏后迟到的光标回调再次显示。共享面板胶囊栏设置 `Desktop.WindowDrag: core.WindowDragOn`，空白处可拖动窗口（按钮仍接收点击），供“记住位置”模式调整位置。新增 `panel_placement_test.go` 覆盖跟随光标、边缘 clamp、多显示器居中、记住位置/越界回退居中与 frame 保存；Windows 真机验证 followCursor 显示在指针处、屏幕右下 clamp 到 1263,483、center 居中到 635,245、remember 无保存时回退居中、拖拽后隐藏写回 `panel-frame.json` 并在重开与重启后恢复到 135,375。
- **2026-12-16 · 分组管理与行右键菜单（UI 模块）**：把共享分组名校验抽到 `internal/presentation/group.go`（`GroupNameMaxChars=32`、`NormalizeGroupName` 处理 trim、空与超长本地化错误），`internal/app/groups.go` 改为委托，避免 macOS 与 Windows 规则分叉。`desktopui` 扩展 `HistoryModel`（`Groups/CreateGroup/RenameGroup/DeleteGroup/MoveToGroup`），`desktopapp/windows_groups.go` 实现 Windows 持久化（trim、空/超长、大小写不敏感重名拒绝；移动校验分组存在；删除返回受影响结果），Linux 占位模型与 shell 测试 fake 同步补齐。面板状态新增 `groupID/groups/groupPrompt*/groupDelete*`，列表查询携带 `GroupID` 并与内容类型筛选正交；新建/重命名 260 宽 `base.Popover`（`ui.Input` Enter 提交、失焦取消，Kubai `CirclePlus` 锚定右侧）、删除确认改用居中 `ui.AlertDialog`；胶囊栏“全部/收藏”后渲染动态分组胶囊（7px 靛蓝圆点、10 字符截断、右键重命名/删除），宽度不足时用 `core.Scope.MeasureText` 按同一胶囊尺寸预算将放不下的分组收进 `…` 溢出菜单（`ui.Menu`，保留当前选中分组始终可见，避免挤压新建按钮）。每行包一层 `ui.ContextMenu`，提供粘贴/复制/复制为纯文本/收藏/置顶/移动到分组子菜单（未分组 + 各分组勾选）/删除（遵守保护项禁用），右键同时选中该行。另将面板与设置窗口根视图 `ui.SetAdapt` 从 `CompactAuto` 改为 `CompactOff`：两者宽度小于 `ui.CompactWidth`（600），否则 NSGo 在 Windows 上会把锚点菜单、右键菜单、Popover 与 AlertDialog 全部降级为底部 sheet；修正后真机确认行右键菜单/子菜单、分组右键菜单、新增与重命名 Popover、删除对话框均为正常浮层/居中对话框。headless 测试新增分组 CRUD/筛选/移动与溢出菜单回归；Windows 真机验证分组创建、胶囊截断、筛选空状态、重命名、删除确认、行右键菜单、移动到分组落库、4 分组溢出菜单选中后同步显示选中胶囊，并目视检查深色英文与设置页下拉浮层；未对重命名预填文本全选（NSGo `AutoFocus` 光标在开头）做改动。
- **2026-12-16 · 面板功能性图标与 macOS 统一（UI 模块）**：对照 macOS `internal/native/macos/clipboard_icons.go`，新增 `internal/desktopui/functional_icons.go` 集中映射同一套 `nsgo-iconify` 源：Tabler 负责 Filter、Settings、Trash、Keyboard、Plus、Star、StarFilled、Copy、Clipboard、FileText、Folder、FolderOpen、ExternalLink、Mail、Photo、PhotoDown、Files、Palette、Note、Pencil、X、ArrowRight，窗口置顶使用 Lets Icons `Pin`/`PinFill`；搜索框、预览关闭与分组溢出菜单是 NSGo 特有控件（无 AppKit 原生对应），补充同套 Tabler `Search`/`CircleX`/`Dots`。面板胶囊、搜索框、工具栏、筛选菜单、分组与行右键菜单、预览动作、底部计数与收藏/置顶标记全部改用 `ui.Icon`/`ui.IconOf`；菜单改用 NSGo 官方 `ui.MenuItem.Icon` / `ui.Submenu.Icon` 字段（同时补齐“移动到分组”子菜单图标并删除 Kubai `Leading` 包装）。`controls.go` 的图标按钮/菜单触发面/分段按钮改为接受 SVG 图标源，pill 按钮改为通用 `pillButton`：面板预览动作使用 `functionalPillIcon`，设置页“打开数据目录”保留 `kubaiPillIcon(kubai.FolderOpen)`。展示类图标（设置 tab 与行色块、空状态、文件类型/图片占位、加载与成功/失败状态、通知）继续使用 Kubai，与 macOS 分工一致。新增 `functional_icons_test.go` 校验全部功能性图标返回 24×24 SVG 且筛选定义均绑定菜单图标。Windows 真机验证深色英文与浅色中文面板：胶囊、搜索、筛选菜单（带图标与勾选）、工具栏（含置顶按钮 Pin/PinFill 切换）、行右键菜单与移动到分组子菜单、分组右键菜单、预览动作（收藏/置顶填充状态切换）、底部计数图标均为清晰线型；设置页 Kubai 图标保持不变。
- **2026-12-16 · 来源应用图标显示（UI 模块）**：对照 macOS `appicon.go`/`history_rows.go`/`table_row.go` 的来源应用图标管线，为 Windows 补齐完整链路。新增 `internal/native/windows/appicon.go`：用 `PrivateExtractIconsW`（user32）取可执行文件首个图标并按 64×64 绘制到 32bpp top-down DIB（`gdi32` 的 `CreateCompatibleDC`/`CreateDIBSection`/`SelectObject`/`DeleteObject` + `DrawIconEx`），将 DIB 预乘颜色还原为 straight alpha 后编码 PNG；无 alpha 的旧式图标按绘制像素转不透明，路径为空或无图标返回 nil。`internal/desktopapp/windows_icons.go` 新增 `windowsAppIconCache`（按可执行路径缓存、上限 256、失败结果缓存 nil，复用共享 `storage.AppIconStore` 以内容哈希写入 `resources/app-icons`）；`windowsClipboardSource.Read` 在识别前台应用后填入 `SourceApp.IconFile`，经共享 `clipboard` 入库链路写入 `clipboard_apps.icon_file`；`windowsHistory.item` 把数据库 `SourceAppIcon` 解析为 `AppIconStore.Path`（文件存在才填，缺失回退空）。`desktopui` 的 `panel_list.go` 新增 `sourceAppIconWell`（`ui.Image` 64px 图标 `Contain` 显示 + Kubai 类型图标占位回退）：非图片行在 `SourceIconPath` 非空时显示来源应用图标，图片行继续保留缩略图，无图标记录回退原 Kubai 类型图标块；`panel_preview.go` 预览头部优先显示来源应用图标。新增测试覆盖 Win32 图标提取解码 64×64 PNG、路径缓存与缺失缓存、历史行 `SourceAppIcon`/`SourceIconPath` 映射与缺失文件回退；Windows 真机从临时 PowerShell 表单窗口复制文本，确认 `apps.icon_file` 与 `resources/app-icons` 写入，浅色中文与深色英文面板行、预览头部均显示 PowerShell 图标，其余无图标条目与图片行缩略图回退正常。
- **2026-12-16 · 设置页快捷键录制与动态重绑（UI 模块）**：对照 macOS `SettingsGeneral` 的 Shortcuts 分组，在共享设置页通用页新增 Keyboard Shortcuts 表单卡片（打开剪贴板 / 打开设置，Kubai `Keyboard`/`KeyboardCog` 图标色块），保留 macOS 原有文案键，新增 Windows 规则文案 `settings.shortcuts.ruleWindows`（快捷键需包含 Ctrl、Alt 或 Win，F1–F12 可单独使用）。`desktopSettings` 新增 `shortcuts.openClipboard`/`shortcuts.openPreference` 写入映射与 `onShortcuts`/`onShortcutRecording` 回调（仅落盘成功后通知）；`shell` 用独立子 scope 持有全局热键，动态重绑时先 `Dispose` 旧子 scope 再按新值注册，录制期间暂停并在结束/失焦后恢复，清空快捷键不再注册。共享 UI 新增 `settings_shortcut.go` 录制状态机：点击/聚焦进入录制并显示 Press Shortcut，Esc 取消，无修饰键 Delete/Backspace 清除，组合键实时预览，方向键等按 `shortcut.NSGoKey` 展示，重复快捷键按 `shortcut.Same` 拒绝并显示 `ShortcutInUse` 且保持录制，字段内 Tabler `CircleX` 清除按钮经 `DisplayNone` 响应式显隐；保存通过乐观更新 + 失败回滚写入设置。修复 NSGo `SVGFunc` 图标在隐藏创建的设置窗口首帧漏绘：`panelIconButton` 支持 `staticIcon` 预解析 SVG（仅清除按钮启用，面板动态图标保持 `IconOf`），清除按钮外层使用常驻节点 + `StyleFunc` 控制显隐，避免首屏与录制切换时的重挂缺失。新增 headless 测试覆盖组合键/方向键/Delete 清除/重复冲突/Esc 取消、设置保存回调与暂停恢复、shell 动态重绑；Windows 真机验证深色英文与浅色中文设置页两行清除按钮首帧可见，录制 Ctrl+Shift+F9 保存后新热键立即弹出面板、点击清除后落盘空值且字段恢复 Click to Record。未验证系统占用热键的失败提示/回退。
- **2026-12-16 · 设置页分组布局对齐 macOS（UI 模块）**：对照 macOS `settings_general.go`/`settings_appearance.go`/`settings_clipboard.go`/`settings_interaction.go`/`settings_data.go`，把共享设置窗口的现有设置项重新归属到对应 tab，消除 Windows 版分散放置：通用页拆为“启动”（仅登录自启）、“菜单栏”（托盘图标）与快捷键；外观页保留主题/语言并新增独立“显示密度”分组（分组标题 `SettingsDisplayDensity`、行标题 `SettingsDensityLevel`、footer `SettingsDensityHint`）；剪贴板页只保留历史排序（采集限制与保留/容量选项留待下一模块补齐）；交互页集中“打开面板”（面板位置/清空筛选/滚动到顶部，footer `SettingsWindowHint`）与“内容处理”（鼠标点击操作/复制后隐藏/保存后自动收藏/悬停显示原内容，footer 改用新增 Windows 专用 `settings.interaction.introWindows`，去掉不适用于 Windows 的辅助功能权限提示）；数据页新增“敏感内容”（秘密处理顺序 mask/skip/show + `HistoryHint`）与“删除行为”（删除前确认 + `DeletionIntro`）并保留数据目录存储段。已有设置路径与持久化逻辑不变，仅调整页面归属与 Windows footer 文案；新增 `TestSettingsPagesFollowMacOSLayout` 断言各页包含/不再包含对应设置项，并同步更新下拉框测试先切换 tab。Windows 真机浅色中文验证通用页（启动/菜单栏/快捷键）与交互页（打开面板/内容处理）分组与 macOS 一致、图标色块与 footer 正常。
- **2026-12-16 · Windows 剪贴板页补齐采集限制与历史容量（UI 模块）**：把 macOS `settings_clipboard.go` 的剪贴板页选项接入共享设置窗口，保持相同分组、顺序与选项定义：第一段“采集限制”（标题 `SettingsCaptureLimits`、footer `SettingsCaptureHint`）含最大文本长度 `capture.maxTextMb`（不限/1/2/4/8/16/32 MB，FileText 蓝）与最大图片大小 `capture.maxImageMb`（不限/10/25/50/100/200 MB，Image 紫）；第二段“历史”（`SettingsHistoryTitle`）在排序后补全保留时间 `history.retention`（永久/1 天/7 天/1 个月/3 个月/1 年，History 橙）、最大条数 `history.maxCount`（不限/500/1000/2000/5000/10000，List 青）与最大存储空间 `history.maxStorageMb`（不限/1/2/4/8/16 GB，HardDrive 橙），MB/GB 标签按 macOS 字面值本地生成。为避免 macOS 与 Windows 两套编解码，把 `encodeRetention`/`decodeRetention` 的纯逻辑提取到 `internal/settings/retention.go`（`FormatRetention`/`ParseRetention` 与可判别错误 `ErrInvalidRetention`/`ErrInvalidRetentionUnit`），`internal/app/settings.go` 包装为原 i18n 错误文案保持 macOS 行为不变；桌面端 `desktopapp/settings.go` 新增 `history.retention`/`maxCount`/`maxStorageMb` 路径与值归一化（字符串下拉值转 uint32/Settings.Retention、采集限制上限 1024 MB 校验），`settingsValues` 补上 `Retention`，`desktopui` 下拉乐观更新同步字段。新增 `internal/settings/retention_test.go`、`TestClipboardSelectAppliesCaptureAndHistoryLimits`、`TestDesktopSettingsAppliesCaptureAndHistoryLimits`，扩展 `TestSettingsPagesFollowMacOSLayout` 断言剪贴板页两段选项齐全。该模块完成 UI 与持久化，运行时执行随后续功能模块接入。
- **2026-12-16 · Windows 历史清理运行时（功能模块）**：把 macOS `internal/app/cleanup.go` 的清理循环抽到共享 `internal/clipboard/cleanup_loop.go`（`HistoryCleanupEnabled` + `StartCleanupLoop`），`internal/app/cleanup.go` 保留薄包装与原有测试接口，macOS 行为不变；Windows `newWindowsClipboardRuntime` 启动时传入 15 分钟间隔并持有 `cleanupDone`，退出时与 watcher 一并等待取消，清理删除记录后通过 `runtime.signal()` 刷新面板。无任何历史限额时不创建计时器、不访问数据库；启用/修改保留时间、最大条数或存储上限时立即清理一次并按间隔周期执行，复用共享 `clipboard.Service.Cleanup` 的收藏/置顶保护与图片文件清理。采集阈值过滤已在共享 `clipboard.Service` 中按 `settings.Clipboard.Capture` 实时生效，本次补充 Windows 运行时测试覆盖超限文本/图片被忽略与合法内容落库。新增 `internal/clipboard/cleanup_loop_test.go` 与 `internal/desktopapp/windows_cleanup_test.go`，覆盖禁用/启用切换、周期清理、无关设置不触发、通知刷新和采集上限。
- **2026-12-16 · Windows 来源应用规则（UI + 功能模块）**：对齐 macOS 剪贴板页末尾的“来源应用”分组与全部五项规则。UI 侧在 `internal/desktopui/settings_apps.go` 实现：应用行含 24px 图标（真实图标或 Kubai `AppWindow` 占位）、名称与摘要按钮，点击打开 286 宽 NSGo `Popover`，内含五个 `ui.Checkbox`（禁止采集 / 复制为纯文本 / 跳过敏感内容 / 粘贴为纯文本 / 禁用面板快捷键）及分隔线、底部说明（冲突 / 全局跳过 / 默认帮助）；规则文本与 macOS 共用 `settings.apps.*` 文案，新增 Windows 专用说明 `settings.apps.introWindows`（不提及 macOS 钥匙串）；禁止采集时与 macOS 一样禁用其余复制/敏感选项；点击后乐观更新摘要并提交 `SourceAppModePath`，失败回滚；切回剪贴板页时后台重载设置以刷新运行中应用列表。平台侧新增 `internal/native/windows/running.go` 的 `RunningApps()`（`EnumWindows` 筛选可见、无 owner、带标题窗口，复用 `processImagePath` 得到可执行路径并按路径去重排序）与 `internal/desktopapp/windows_sourceapps.go`（合并已保存权限、运行中应用与数据库应用名/图标，排除自身进程；`SetMode` 校验合法模式、写 `EnsureApp` 与应用权限表并即时 `policy.Apply`）。运行时接入：启动时加载的权限继续由共享 `clipboard.Service` 执行禁止采集/复制为纯文本/跳过敏感内容；显示面板前记录目标前台进程，`windowsHistory.Paste` 在文本项粘贴时按 `policy.PastePlain(target)` 强制纯文本；共享桌面壳新增 `wakeBlocked`，快捷键回调在面板打开前检查 `policy.BlocksWake(前台进程)`（面板可见时前台为自身进程，仍可关闭）。新增 UI 测试 `TestSettingsSourceAppsRulesPopoverCombinesRules` 与平台测试 `TestWindowsSourceAppsListAndSetMode`、`TestWindowsClipboardSourceAppRulesAffectCaptureAndPaste`、`TestRunningAppsAreUniqueAndSorted`，覆盖规则组合、冲突禁用、持久化、非法/自身进程拒绝、采集阻断、纯文本复制与粘贴以及运行中应用枚举。
- **2026-12-17 · Windows 关于页 Hero 与信息卡（UI + 功能模块）**：对照 macOS `internal/native/macos/settings_about.go` 重做共享设置窗口“关于”页：顶部居中 110pt 应用图标（Windows 嵌入 `internal/desktopapp/assets/app.png` 静态资源，保留 macOS 同等视觉尺寸；无图标时回退蓝底 Kubai `AppWindow` 占位）与 24pt Semibold `EcoPaste` 标题；下方 16 圆角信息卡包含 5 行 × 50pt（版本 + `检查更新…`、源代码 `GitHub ↗`、问题反馈 `GitHub Issues ↗`、诊断信息 `复制`、日志目录 `打开`），沿用 macOS 同款 Kubai 图标与色值（Tag #30D158、Link #5393FF、MessageSquare #FF9F0A、HeartPulse #BF5AF2、FolderOpen #A2845E），行间 1px 分隔线左右 inset 16，右侧动作为 Ghost small accent 文字按钮并带 tooltip/无障碍标签；版本为空显示 `SettingsDevBuild`。`SettingsModel` 新增 `CheckForUpdates`/`CopyDiagnostics`/`OpenLogs`/`OpenSource`/`OpenIssues`，操作统一经 `settingsState.runAboutAction` 后台执行并在卡片下方显示成功提示、失败写入 footer 错误，切走关于 tab 清空提示。平台侧：`desktopSettings` 增加对应回调与 `openExternalURL`/`openFolderWithFailure`；启动时 `logging.Open(paths.Logs)` 并在退出时关闭；`windowsDiagnostics` 生成稳定英文键 JSON（应用/系统版本与构建、设置摘要、存储位置模式、历史条数/类型统计，不含剪贴板内容与绝对路径），经 `windowsHistory.copyText` 走 `clipboard.Guard` 写入剪贴板避免记为历史；`internal/native/windows/version.go` 通过 `ntdll!RtlGetVersion` 读取真实 Windows 版本与构建号；`windows_update.go` 调用 NSGo `CheckForUpdates`：开发版弹原生提示不请求更新，发布版由平台 updater 展示窗口，否则按结果弹原生 alert（已是最新 / 有新版本可跳转下载页 / 检查失败）。新增 Windows 专用说明文案 `settings.about.diagnosticsHelpWindows` 与 `settings.about.logsHelpWindows`；补 `TestSettingsAboutHeroCardAndActions`、`TestSettingsAboutFallsBackToDevelopmentBuild`、`TestDesktopSettingsAboutActions`、`TestWindowsAboutPageRunsRealActions`、`TestWindowsAboutDevelopmentUpdateNotice`、`TestWindowsDiagnosticsHandlesMissingDependenciesAndCustomRoot` 与 `TestSystemVersionReportsRunningWindows`。WinSparkle 端到端更新、真实资源管理器/浏览器打开与关于页真机目视待验收。
- **2026-12-17 · Windows 音效设置与播放（UI + 功能模块）**：将 macOS `internal/app/sounds.go` 的播放核心抽到共享 `internal/sound`（`Event`/`Clip`/`Player`，保留 `NewPlayer`/`Configure`/`Trigger`/`Preview`/`Validate` 与内置 WAV `internal/sound/assets/sounds/{tap,drop,chime}.wav`；`internal/app/sounds.go` 保留原 `soundEvent`、`copySound`/`pasteSound`、`soundPlayer` 小写方法薄包装，只有 `backup_sounds_test.go` 改读导出槽位 `rt.sounds.Copy`，macOS 行为不变）。共享设置页“交互”增加第三段“音效”（`internal/desktopui/settings_sounds.go`）：复制/粘贴两行带 Kubai `Music`/`Speaker` 图标色块与开关，开启后显示自绘 NSGo 菜单触发面（当前音效名 + 同套 Tabler `ChevronDown`，自定义名 tooltip）与 outline 试听按钮；菜单项为 Tap/Drop/Chime、导入后保留的自定义项、分隔线与 Import/Replace/Remove，导入经 `core.PickFiles`（单选、.wav/.aif/.aiff/.m4a/.mp3/.flac）并回传绝对路径，取消不应用；`applySettingValue` 为 `sounds.*` 提供乐观更新（import 设 custom + 文件名，remove 清名并按动作回退 Tap/Drop），`state.apply` 对音效错误在 footer 显示本地化真实原因。Windows 平台侧新增 `desktopapp/windows_sounds.go` 的 `windowsSounds`（`sound.Player` + `settings.Store` + `resources` + 互斥锁）实现与 macOS `settings_sounds.go` 相同的 enabled/effect/import/remove/preview 语义与共享文件引用清理；`desktopSettings` 增加 `sounds` 字段，`Apply` 拦截 `presentation.SoundCommand` 并设 10 秒超时，`settingsValues` 填充 `CopySound`/`PasteSound`；`windowsClipboardRuntime` 用 `atomic.Pointer[windowsSounds]` 持有播放器并在 `onApp` 创建（共享 app scope），采集成功、面板复制成功与 `hideAndPaste` 的 `SendPaste` 成功分别触发 copy/paste 音效，失败路径静音。新增 `internal/desktopapp/windows_sounds_test.go`（启用/切换/突发去重/试听/禁用释放、导入解码与大小/格式校验、共享引用移除、缺失自定义文件报错、音频不可用试听提示、采集/复制/粘贴时机与失败静音）与 `internal/desktopui/settings_sounds_test.go`（表单布局、控件显隐、菜单选择、文件选择与取消、自定义音效与移除回退、失败提示、乐观更新单测）；更新 `docs/platforms/windows.md` 与 `23-clipboard-sounds.md` 资源路径。Windows 真机扬声器听感、真实文件选择器与音频设备切换待验收。