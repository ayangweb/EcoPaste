# Windows 平台开发规则

> 状态：**在研**（2026-12-16 启动）。Windows 是跨平台适配的优先平台，在长期分支 `feat/cross-platform-adaptation` 上按小模块逐步实现实际功能；未完成 parity 真机验收前不得宣称正式支持。
> 全局规则见根目录 [`AGENTS.md`](../../AGENTS.md)；平台接入流程见 [`README.md`](./README.md)；迁移顺序与架构研究见 [`25-cross-platform-adaptation.md`](../nsgo-migration/25-cross-platform-adaptation.md)。

## 1. 技术选型与范围

- 使用 **Go + NSGo**：窗口、托盘、全局快捷键、主菜单、通知与更新检查优先使用 NSGo `desktop`/`core` 官方能力；UI 使用 NSGo 官方 `ui` 组件（Direct2D/DirectWrite 后端），与 Linux 共用 `internal/desktopui` 代码。
- 不使用 WebView、React、Electron 或其他跨平台 UI 框架；不为 Windows 单独维护一套与 Linux 不同的视图代码。
- 与 macOS 一样保持 `CGO_ENABLED=0`；确需例外时在本文件说明原因。
- 当前阶段优先 Windows 核心功能：数据与设置 → 剪贴板管线 → 系统能力 → 更新与发布；Linux 只保留 UI 壳子。
- 当前已落地：`cmd/ecopaste/main_desktop.go` 经 `internal/desktopapp` 启动 NSGo 双窗口桌壳（`nsgo.Run` app scope，启动默认隐藏并常驻托盘，`desktop.ShutdownOnExplicit`）：主窗口是与 macOS 同构的设置窗口（固定宽 480、最小高 420、原生标题栏，顶部 6 个 Kubai 图标 tab：通用/外观/剪贴板/交互/数据/关于），内容按 macOS 设置页分组成卡片并为每条设置配 Kubai 图标色块，下拉选项直接复用 `internal/settings` 的值常量，修改后即时更新选中项并在保存失败时回滚；剪贴板面板为独立无边框透明面板（436×576，内容为 420×560 圆角卡片，含顶部“全部/收藏”胶囊、带线型搜索图标的搜索框、筛选菜单、窗口置顶/清空/打开设置按钮、富行列表、选中行预览浮层、底部计数与通知条、快捷键帮助弹层与键盘图标按钮），点击/粘贴/失焦按置顶状态隐藏，面板激活自动聚焦搜索框并支持完整面板快捷键（Ctrl+K 快捷键帮助、上下选择、Enter 粘贴、Ctrl+1–0 按序号粘贴、Ctrl+C 复制、Ctrl+D 收藏、Ctrl+T 置顶、Ctrl+P 固定窗口、Ctrl+F 聚焦搜索、Space 预览、Delete 删除、Esc 逐级关闭弹层/预览/面板），`history.onPaste` 隐藏面板后注入 Ctrl+V，`content.copyThenHideWindow` 控制复制后隐藏面板；设置窗口关闭按钮拦截为隐藏回托盘。数据读取真实 `settings.Store` 与历史数据库；`internal/native/windows` 已接入同步剪贴板读写与前台应用识别，`desktopapp` 轮询剪贴板变更并自动写入历史（含文本/HTML/RTF/图片/文件）；历史预览支持“复制 / 复制为纯文本 / 粘贴”动作（写回剪贴板并抑制自身写入）、收藏/置顶标记持久化与删除（遵守收藏/置顶保护、确认删除设置，图片同时清理图片存储）、清空历史（共享确认框提供“保留收藏和置顶 / 清除全部 / 取消”，经 `clipboard.Service.Clear` 删除并清理图片资源）；共享桌面壳已接入系统托盘（左键切换面板、菜单打开剪贴板/暂停恢复采集/设置/退出）与启动期注册的全局快捷键（Alt+C 切换面板、Alt+X 显示设置窗口；显示托盘图标设置可动态生效）；开机自启通过 NSGo `desktop.SetLaunchAtLogin`/`LaunchAtLogin` 同步系统登录项与 `general.autoStart` 设置（共用 `internal/autostart` 服务，启动时与设置修改时均验证系统状态）。剪贴板面板显示前按 `clipboard.window.position`（跟随光标 / 屏幕居中 / 记住位置）经共享 `presentation.PanelOrigin` 定位，NSGo 左上角坐标与共享左下角空间的转换集中在 `desktopapp/panel_placement.go`；面板 frame 写入共享 `storage.WindowState`（数据根 `state/panel-frame.json`），隐藏、粘贴或打开设置前保存，重启后恢复记住的位置；胶囊栏空白区域设置 `WindowDragOn` 支持拖动面板（按钮仍可点击）。已真机验证跟随光标（含屏幕边缘 clamp）、居中、记住位置（拖拽后隐藏重开与重启恢复）；多显示器仅单测覆盖。分组管理已接入共享数据库与行右键菜单：胶囊栏“全部/收藏”后显示自定义分组（靛蓝圆点、标签 10 字符截断，超过可用宽度时将未显示的组成员收进 `…` 溢出菜单并始终保留当前选中分组，避免挤压右侧新建按钮）；新建/重命名使用 260 宽浮层（Enter 提交、失焦/Esc 取消），分组名经共享 `presentation.GroupNameMaxChars`（32 字符）与 `NormalizeGroupName` 校验后交 `windowsHistory` 落库（trim、空/超长本地化提示、大小写不敏感重名拒绝）；分组胶囊右键可重命名或删除（居中确认框，删除后记录保留并移入未分组）；历史行右键提供粘贴/复制/复制为纯文本/收藏/置顶/移动到分组子菜单（未分组 + 各分组勾选当前项）/删除。面板功能性图标复用 macOS `clipboard_icons.go` 同一套 `nsgo-iconify` 源（Tabler，窗口置顶状态使用 Lets Icons `Pin`/`PinFill`），覆盖胶囊、搜索、工具栏、筛选菜单、分组/行右键菜单（含“移动到分组”子菜单图标）、预览动作与底部计数，收藏/置顶标记使用对应填充图标；设置页、空状态与文件类型等展示图标继续使用 Kubai。字体/布局在浅色中文与深色英文下目视检查（含功能性线型图标、分组溢出菜单与设置页下拉浮层）。来源应用图标已接入：采集剪贴板时经 `internal/native/windows/appicon.go` 从当前前台进程可执行文件提取 64×64 PNG 图标，按可执行路径在 `desktopapp/windows_icons.go` 缓存并由共享 `storage.AppIconStore` 存入 `resources/app-icons`，随应用记录写入数据库；历史行与预览头部优先显示来源应用图标（图片行左列仍保留缩略图），缺失或加载失败时回退原有 Kubai 类型图标块。设置页“通用”已补齐 macOS 同款的键盘快捷键分组（打开剪贴板 / 打开设置）：点击字段进入录制，录制态显示 Windows 规则文案（含 Ctrl、Alt 或 Win，F1–F12 可单独使用）、Esc 取消、无修饰键 Delete/Backspace 清除、字段内 Tabler `CircleX` 清除按钮（tooltip 与无障碍标签齐全），与另一字段冲突时显示重复提示并保持录制；保存后立即注销旧全局快捷键并注册新值，录制期间暂停全局快捷键避免误触发旧动作，清空快捷键后不再注册。设置页分组已按 macOS 调整：通用页为启动、菜单栏、快捷键三段；外观页为主题/语言与显示密度（分组标题 + 说明 footer）；剪贴板页为采集限制（文本/图片大小上限）与历史（排序、保留时间、最大条数、最大存储空间，选项与文案复用 macOS 定义并经 `internal/settings/retention` 编解码持久化到 settings.json）；交互页为打开面板（位置/清空筛选/滚动到顶部）与内容处理（点击操作/复制后隐藏/保存后收藏/悬停预览，footer 使用 Windows 文案，不再提示 macOS 的辅助功能权限）；数据页为敏感内容、删除行为与存储（数据目录）；窗口位置与内容选项不再分散在外观/通用/剪贴板页。剪贴板页末尾已补齐 macOS 同款“来源应用”分组：列出运行中应用（Win32 `EnumWindows` 可见且带标题的顶层窗口，按进程可执行路径去重）与已保存规则的应用，行内展示应用图标与规则摘要按钮，点击弹出 286 宽规则浮层（禁止采集 / 复制为纯文本 / 跳过敏感内容 / 粘贴为纯文本 / 禁用面板快捷键，粘贴与快捷键两项前有分隔线），禁止采集时禁用并置灰复制格式与敏感内容选项，底部说明随冲突/全局跳过设置切换；修改持久化到 SQLite 并通过共享 `sourceapp.Policy` 即时生效（禁止采集、复制为纯文本、跳过敏感内容由共享 `clipboard.Service` 采集执行，粘贴为纯文本按显示面板前记录的目标前台进程生效，禁用面板快捷键在全局快捷键回调中检查前台进程），运行中应用列表在打开设置窗口与切回剪贴板页时刷新。尚未接入声音设置、备份、更新与单实例；采集阈值过滤由共享 `clipboard.Service` 在采集时按设置实时执行；历史保留/条数/容量清理通过共享 `clipboard.StartCleanupLoop` 接入 Windows 运行时（启动、设置变更与每 15 分钟检查，无限额时不建计时器、不访问数据库，清理后刷新面板）。

## 2. 目录与桥接边界

- 共享 NSGo UI：`internal/desktopui`，只依赖 NSGo 官方 UI 与 `internal/presentation`、`internal/i18n` 等共享契约，不导入 `internal/native/macos` 或 AppKit 类型。
- 跨平台装配层：`internal/desktopapp`，负责生命周期、服务组装与模型注入；Windows 使用真实服务，Linux 使用占位模型。
- 平台原生叶子层：`internal/native/windows/`，保持不读数据库、不写设置、不依赖 UI；只暴露业务需要的最小同步能力（如剪贴板、粘贴注入、应用图标）。
- 复用无平台依赖与已抽象能力：`internal/presentation`、`internal/clipboard`（实现其 `Source`/`Writer` 接口）、`internal/database`、`internal/settings`、`internal/storage`、`internal/backup`、`internal/sourceapp`、`internal/shortcut`、`internal/i18n`、`internal/logging`、`internal/boundedcache`。
- 不复制 AppKit 视图或 macOS 窗口语义；macOS 的 `internal/ui` 与 `internal/native/macos` 不因 Windows 适配而改写。

## 3. UI 与交互规范

- 使用 NSGo 官方 `ui` 组件与 `core` 状态/布局，优先系统原生行为和语义色，不硬编码浅色/深色主题。
- 共享 UI 的结构、文案、状态与交互顺序以 macOS 当前实现为功能参考；字段、筛选、分页和选择规则复用 `internal/presentation`。
- 展示图标沿用 `nsgo-icons-kubai`（设置 tab 与行色块、空状态、文件类型/图片占位、加载与状态图标）；剪贴板功能性图标统一复用 macOS `internal/native/macos/clipboard_icons.go` 的 `nsgo-iconify` 方案（Tabler 为默认，窗口置顶使用 Lets Icons `Pin`/`PinFill`，24×24 网格、2px 线宽），面板胶囊/搜索、工具栏、筛选与分组/行菜单、预览动作与收藏/置顶状态标记均使用该套图标，不把功能性图标替换为 Kubai；NSGo 特有的搜索框、预览关闭与分组溢出菜单补充同套 Tabler 图标（Search/CircleX/Dots）。`ui.MenuItem.Icon` / `ui.Submenu.Icon` 使用 NSGo 官方 SVG 图标字段，不引入第三方图标库。NSGo 对 `SVGFunc` 图标使用延迟渲染，设置窗口以隐藏状态创建时其首帧可能错过图标绘制（快捷键清除按钮实测）；首帧即需显示的图标按钮通过 `iconButtonSpec.staticIcon` 预解析 SVG。
- Windows 窗口/面板的显示、失焦隐藏、托盘弹窗、快捷键与对话框优先使用 NSGo `desktop` 能力；NSGo 不足时在 `internal/native/windows` 增加窄桥接，不在 UI 层堆 Win32 细节。
- 菜单/右键菜单/对话框固定使用浮层与居中对话框：面板 436 宽与设置窗口 480 宽都小于 NSGo `ui.CompactWidth`（600），`ui.SetAdapt` 的默认 `CompactAuto` 会把它们降级为底部 sheet；共享 `desktopui` 的两个窗口根视图统一设置 `ui.Compact: ui.CompactOff`，保持与 macOS 一致的锚点菜单、子菜单、Popover 与 AlertDialog（深色/英文下同样生效）。
- UI 必须支持键盘导航与高 DPI；窗口坐标、屏幕与 DPI 事实由平台层提供，纯几何策略复用 `internal/presentation`。

## 4. 系统能力与平台限制

- 剪贴板：**已落地** `internal/native/windows` 的同步读取/写入（`internal/native/windows/clipboard.go`、`dib.go`、`htmlfmt.go`、`foreground.go`），使用 `syscall.NewLazyDLL` 调用 `OpenClipboard`/`GetClipboardData`/`SetClipboardData`/`GetClipboardSequenceNumber` 等 Win32 API（未新增 `golang.org/x/sys` 依赖）。读取覆盖 Unicode 文本、CF_HTML、RTF、DIB/V5（转 PNG）与 `CF_HDROP`；写入按文件 → 图片 → 文本/富文本优先级写入。`desktopapp/windows_clipboard.go` 实现 `clipboard.Source`/`Writer` 并复用共享 `clipboard.Watcher`/`Guard`/`Service` 轮询采集与自写抑制。NSGo 异步剪贴板 API 仍不用于“写入后立即读取序列号再发送粘贴”的时序。
- 粘贴注入：**已落地** `internal/native/windows/keystroke.go` 的 `SendPaste`，使用 `SendInput` 注入 Ctrl+V（VK_CONTROL/VK_V 按下与抬起四个键盘 INPUT 记录）；与 macOS 的 AX 权限不同，Windows 不要求辅助功能授权。共享历史面板“粘贴”动作先通过 `Service.WriteItem` 写回剪贴板，再在 `app.Post` 中隐藏剪贴板面板（`panel.Hide()`），延迟 120ms 调用 `SendPaste` 让焦点回到前一个应用；完整应用内粘贴交互待真机验收。
- 全局快捷键：**已落地启动期注册与设置页动态重绑**：`internal/desktopapp/shell.go` 用 NSGo `desktop.RegisterHotKey` 在独立子 scope 注册 `shortcuts.openClipboard`（默认 Alt+C）与 `shortcuts.openPreference`（默认 Alt+X），`openClipboard` 调用宿主 `togglePanel` 显示/隐藏剪贴板面板，`openPreference` 调用 `navigate(PageSettings)` 显示并聚焦设置主窗口；托盘菜单“打开剪贴板”同样显示面板。键名归一化复用 `internal/shortcut.NSGoKey`（macOS 的快捷键注册同步改用同一实现）。设置页录制并保存后，`desktopSettings.onShortcuts` 经 `app.Post` 把新值交给 `shell.updateShortcuts`，先 `Dispose` 旧子 scope 注销旧热键再按新值注册（NSGo 的 `RegisterHotKey` owner 取当前运行 scope，必须让子 scope 成为 running owner）；录制期间 `onShortcutRecording` 将热键暂停并在取消/失焦后恢复。清空快捷键只落盘空值、不注册热键；被其他应用占用的注册失败提示与回退尚未处理。
- 托盘与菜单：**已落地** `desktop.NewTray`（嵌入 256×256 ARGB PNG 图标 `internal/desktopapp/assets/tray.png`，非 macOS template），左键切换剪贴板面板，右键菜单提供“打开剪贴板 / 暂停（恢复）采集 / 设置 / 退出”；暂停项读取共享 `clipboard.Watcher.Paused()` 并在选择时切换 `SetPaused`；`general.trayIcon` 设置变更经 `desktopSettings.onTrayIcon` 动态创建或移除托盘；关闭设置窗口已拦截为隐藏回托盘（`Window.OnClosing`），应用常驻托盘并使用 `desktop.ShutdownOnExplicit`。检查更新、版本、重启等菜单项尚未接入；应用菜单后续按需接入 `desktop.SetApplicationMenu`。
- 文件与图标：文件选择/保存对话框优先使用 NSGo `core`/`desktop` 官方能力；设置页“数据”分组已提供“打开数据目录”按钮（经 `desktopSettings.OpenDataDir` → `core.Scope.OpenFile` 在资源管理器打开当前数据根，失败显示统一提示，Linux 只读壳子禁用）。来源应用图标**已落地**：`internal/native/windows/appicon.go` 用 `PrivateExtractIconsW` 取前台进程可执行文件的 64×64 图标，经 `CreateDIBSection` + `DrawIconEx` 绘制后转 straight-alpha PNG；`desktopapp/windows_icons.go` 按可执行路径缓存（含失败缓存，上限 256）并复用共享 `storage.AppIconStore`（内容哈希命名 PNG，写入 `resources/app-icons`）与数据库 `SourceAppIcon` 字段；历史行（非图片行）与预览头部显示来源应用图标并在缺失时回退 Kubai 类型图标块。文件图标与更复杂 Shell 图标能力后续按需评估。
- 权限：Windows 无 TCC/AX 等价授权流程；`core.Permission` 不适用的项目在共享 UI 中按平台能力隐藏或禁用，不伪造授权状态。
- 开机自启：**已落地** `internal/autostart`（从 macOS `internal/app/autostart.go` 抽出的共享服务）在 app scope 调用 NSGo `desktop.SetLaunchAtLogin`/`LaunchAtLogin`；Windows 下写入用户 Run 键（MSIX 使用 StartupTask），不覆盖用户或策略禁用的启动项。设置页切换 `general.autoStart` 时先校验系统状态再持久化，失败不写入设置；启动时异步按已存设置对齐系统登录项。NSGo 会记录系统调用失败日志；真实登录自启与“用户禁用启动项”场景待真机验收。
- 失焦隐藏：**已落地剪贴板面板**：共享 `desktopui.ClipboardPanel` 监听 `cx.Env().Lifecycle()`，仅在面板经历过 `LifecycleActive` 后转为 `LifecycleInactive` 时经 `Model.OnFocusLost` 通知宿主；Windows 在 app scope `Post` 中调用面板 `panel.Hide()`（隐藏/最小化进入 `LifecycleBackground` 不误触发）。面板窗口置顶（`Model.Pinned` 信号，界面“置顶”按钮切换）时失焦不隐藏；打开设置窗口或执行复制/粘贴动作也会隐藏面板。设置主窗口不随失焦隐藏，只拦截关闭按钮改为隐藏到托盘。headless 测试覆盖面板焦点丢失只隐藏面板、设置窗口保持可见、重复失焦不重复触发、置顶不触发与首选项/面板双窗口分离；真实桌面焦点切换待真机验收。Linux 壳子不安装失焦隐藏回调，避免无托盘/快捷键入口时无法恢复窗口。
- 窗口位置与状态：**已落地面板定位与记忆**：`desktopapp` 在显示面板前查询 NSGo `desktop.Monitors` 与 `CursorPoint`，把顶层左上角屏幕坐标转换为共享 `presentation.PanelOrigin` 使用的左下角空间后计算目标位置，再经面板 scope 的 `desktop.SetWindowFrame` 定位；三种 `clipboard.window.position` 模式（跟随光标、居中、记住位置，无保存位置时回退居中）与 macOS 共用纯几何规则。面板隐藏时把 NSGo `Window.Frame()` 写入共享 `storage.OpenWindowState(paths.State)`，只保存 Windows 本机左上角坐标（`state/panel-frame.json`）；不导入 macOS 或 1.x 的窗口状态。胶囊栏作为 `WindowDragOn` 拖动区域，使“记住位置”模式可以移动面板。单实例仍不复用 macOS `flock`/`SIGUSR1`，后续按 Windows 事实实现。
- 更新：不复用 Sparkle/appcast；后续按 NSGo 更新能力与 Windows 发布链路单独接入。

## 5. 数据、身份与发布

- 数据根按平台约定规划：正式/开发版使用独立应用标识与独立数据目录；具体路径、目录布局和 `storage.Mode` 的平台打包事实随启动装配落地并在实施时回写本节。当前壳子阶段复用 `storage.Default()`：`os.UserConfigDir()/com.ayangweb.eco-paste/dev`（Windows 下即 `%AppData%\com.ayangweb.eco-paste\dev`，可用 `ECOPASTE_HOME` 覆盖），因尚未具备 Windows 打包事实，`storage.Mode()` 现阶段回退为 `dev`；正式/开发身份区分与 `%LocalAppData%` 根路径在发布配置阶段落地后回写本节。
- 开发版与正式版必须隔离；测试使用临时目录或 `ECOPASTE_HOME`，禁止读写正式用户数据。
- 历史、备份格式可复用；外部文件路径、来源应用 ID 与窗口坐标属于 Windows 本机事实，不做跨系统迁移或旧格式探测。
- 打包与安装包格式在发布链路阶段确定；未验证前不宣称自动更新、文件关联与安装器可用。

## 6. 构建、测试与手工验收

- 任务入口：在仓库根目录运行 `task help` 查看全部任务（Task / go-task v3.55.0，不依赖 make）。
- 构建与检查：`task check`（等价 `nsgo check -target windows_x64,linux_x64 cmd/ecopaste`）；`task build-dev`（`-target windows_x64 -installers=false`，开发身份）；只编译入口可用 `go build ./cmd/ecopaste`（`go build ./...` 会包含 macOS 专属包并失败）。
- 自动检查：`task verify`（changelog + fmt + vet + test）；涉及并发/剪贴板监听/数据库 worker 时追加 `task race`（Windows 上 `-race` 需要可用的 C 工具链，不可用时按可用环境执行）。`vet`/`test`/`race` 通过 `scripts/pkglist` 仅检查当前平台可构建的包，自动跳过依赖 macOS 专属包的包。
- 手工验收基线（随功能逐步补齐）：启动与单实例、剪贴板面板显示/失焦隐藏/置顶、设置窗口打开与关闭隐藏回托盘、全局快捷键（Alt+C 切换面板/Alt+X 显示设置窗口，设置页录制/取消/清除/重复提示与保存后立即重绑，录制期间旧热键不触发）、开机自启开关（Run 键写入/删除、重登验证、用户禁用后不被覆盖）、复制文本/图片/文件后历史更新、面板列表实时刷新、分类胶囊/筛选菜单/搜索、功能性与展示图标（功能性线型图标与 macOS 同套：窗口置顶 Pin/PinFill、筛选菜单、分组与行右键菜单及移动到分组子菜单、预览动作、收藏/置顶填充标记；来源应用图标：新复制条目左列与预览头部显示来源应用图标，无图标条目和图片行缩略图回退正常）、分组管理（新建/重命名/删除确认、分组胶囊选中与空状态、多分组溢出菜单、右键行菜单、移动到分组勾选与落库、删除后记录转入未分组）、面板键盘快捷键与底部快捷键帮助弹层（搜索自动聚焦、上下选择、Enter/序号粘贴、Space 预览、Esc 逐级关闭）、面板位置模式（跟随光标/边缘 clamp、屏幕居中、拖拽后在记住位置模式隐藏重开与重启恢复）、点击历史预览与粘贴/复制（隐藏面板 + Ctrl+V）、开启“复制后隐藏窗口”后复制隐藏面板、收藏/置顶/删除/清空历史（保留收藏置顶与清除全部两种确认动作）、托盘左键切换面板与暂停/恢复采集、设置持久化与六页 tab（分组归属与 macOS 对齐：通用三段、外观主题/语言与显示密度、剪贴板采集限制（文本/图片上限）与历史（排序/保留/条数/存储）、交互打开面板/内容处理、数据敏感内容/删除行为/存储；托盘图标开关实时生效、数据页按钮打开数据目录）、备份导出导入、托盘菜单与退出。自动测试在 headless `nsgotest` 中覆盖面板/设置窗口渲染、列表刷新、预览动作、分类筛选、确认框、置顶失焦保护、分组 CRUD/筛选/移动/溢出菜单、功能性图标源完整性（24×24 SVG 与筛选菜单图标绑定）、来源应用图标（Win32 抽取系统图标解码为 64×64 PNG、路径缓存与缺失缓存、历史行映射与缺失文件回退）、设置窗口与面板在 `CompactOff` 下的菜单与对话框形态、设置页分组归属（与 macOS 页面对应、错误页不残留旧设置）、剪贴板下拉应用采集限制与保留时间、托盘菜单项、快捷键回调、快捷键录制状态机（组合键/方向键映射、Delete 清除、重复冲突与 Esc 取消、清除按钮）、设置保存后触发重绑与暂停恢复、shell 动态注销/注册子 scope、动态托盘开关与打开数据目录；真实桌面托盘图标、快捷键系统占用、透明面板阴影与焦点回退需 Windows 真机验收。
- 未完成真机验收的功能不得在 PR 或文档中标记为完成。

## 7. 官方参考

- NSGo：<https://github.com/nsgo-dev/nsgo>（固定版本见 `go.mod` 与 [`07-nsgo-upgrade-log.md`](../nsgo-migration/07-nsgo-upgrade-log.md)）
- NSGo Windows 文档与源码：`docs/public/en/windows.md`、`desktop/`、`core/`、`ui/`（v0.6.0）
- Windows API：OpenClipboard / GetClipboardData / SetClipboardData / GetClipboardSequenceNumber / SendInput / MoveFileExW