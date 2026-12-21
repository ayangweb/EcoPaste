# Linux 平台开发规则

> 状态：**开发中**（2026-12-21 起在独立分支 `feat/linux-support` 的 PR #1521 内推进）。已完成共享 NSGo UI 壳子与真机桌面验收，接入真实数据根、设置读写、SQLite 历史读取与分组/备注/收藏/置顶/删除/清空，X11 剪贴板监听/写回（文本、图片、文件）与 XTEST 粘贴注入，系统集成切片（全局快捷键、快捷键录制暂停/恢复、StatusNotifier 托盘、应用菜单/托盘重启与退出、面板置顶与跳过任务栏、默认托盘启动），面板拖拽导出（文本/图片/文件到文件管理器），诊断信息复制与 NSGo 原生更新检查，以及备份导出（明文/加密）、合并/覆盖导入、数据目录迁移与恢复默认；Wayland 与打包尚未接入，未完成后续功能与真机验收前不得宣称正式支持。
> 全局规则见根目录 [`AGENTS.md`](../../AGENTS.md)；平台接入流程见 [`README.md`](./README.md)；迁移顺序与架构研究见 [`25-cross-platform-adaptation.md`](../nsgo-migration/25-cross-platform-adaptation.md)；开发与验收环境见 [`26-linux-development-environment.md`](../nsgo-migration/26-linux-development-environment.md)。

## 1. 技术选型与范围

- 使用 **Go + NSGo**：UI 使用 NSGo 官方 `ui` 组件（GTK4/Pango/Cairo 后端），与 Windows 共用 `internal/desktopui` 代码，不单独维护 Linux 视图。
- 不使用 WebView、React、GTK 自绘或另起跨平台 UI 框架；不为 Linux 复制 AppKit/macOS 视图。
- 当前已接入真实数据、设置、剪贴板、系统集成与拖拽导出：`internal/desktopapp/linux.go` 按 Windows 相同顺序打开数据根、设置、SQLite 与窗口状态；`linux_history.go` 提供共享面板的行列表/预览/分组/备注/收藏/置顶/删除/清空、打开文件/链接/保存图片及复制/粘贴；`linux_clipboard.go` 通过 XFixes 监听 CLIPBOARD 变化，经 NSGo GDK 读取文本/图片/文件 URI 并写回，去重与自写入抑制复用共享 `clipboard.Service`，并支持托盘暂停/恢复采集；全局快捷键（XGrabKey，录制时暂停注册并在保存后恢复）、StatusNotifier 托盘（图标、菜单、暂停/恢复、设置、Restart、Quit）与应用菜单栏（主窗口 scope、Linux 常显 `MenuBarShown`）均复用共享 `internal/desktopapp/shell.go` 与 `internal/menu`；剪贴板面板通过 EWMH 跳过任务栏/分页器并保持置顶。拖拽导出复用共享 `drag.go` 的 `dragState.resolve`（NSGo GTK `GtkDragSource` 在 Linux 发布 `text/uri-list` 与 GdkFileList）：文件条目传现有文件、图片条目暂存 `Image <时间>.png`、文本条目暂存 `Text <时间>.txt`（富文本取纯文本回退），拖入 Thunar 后落盘且面板隐藏，取消拖拽面板保持打开；诊断信息复制复用共享 `diagnostics.go` 报告结构（系统信息取 `/etc/os-release` 与 `/proc/sys/kernel/osrelease`，不包含路径或剪贴板内容，经 `history.CopyText` 自写入抑制避免入库），检查更新复用 NSGo `updater.Check`（设置“关于”页、应用菜单与托盘共用）；备份和数据根迁移复用新抽出的共享 `backup_service.go`（Windows/Linux 共用导出/合并/覆盖/切根与各存储 rebase 流程，平台仅提供 runtime 锁、暂停采集、通知与回调注入），Linux 在 `linux_backup.go` 接入 `settings_backup.go` 现有接口与 `pathbox.go` 原子路径；打包尚未接入。
- 默认启动驻留托盘（`startHidden`）；Settings 与剪贴板面板通过托盘、全局快捷键（默认 `Alt+X` / `Alt+C`）、应用菜单或 `ECOPASTE_SHOW_SETTINGS=1` / `ECOPASTE_SHOW_ON_LAUNCH=1` 开发环境变量打开。
- 保持 `CGO_ENABLED=0`；NSGo Linux 后端通过 purego 动态加载 GTK4，运行环境需要系统安装 GTK4 与其依赖（以 NSGo 官方文档为准）。

## 2. 目录与桥接边界

- 共享 NSGo UI：`internal/desktopui`（与 Windows 同一套代码），不导入平台专属包。
- 跨平台装配层：`internal/desktopapp`，Linux 注入真实数据/设置/历史模型与 `linuxClipboardRuntime`。
- 原生叶子层：`internal/native/linux/` 仅承载 X11 专属能力——`clipboard.go`（xgb XFixes 监听）、`focus.go`（从 `_NET_CLIENT_LIST_STACKING` 找回前一应用窗口并 `SetInputFocus`）、`keystroke.go`（XTEST 注入 Ctrl+V）、`ewmh.go`（`SkipTaskbar` 发送 `_NET_WM_STATE_SKIP_TASKBAR/SKIP_PAGER`）；不读数据库、不写设置、不依赖 UI。粘贴/面板流程复用共享 `paste.go`（与 Windows 共用 `pasteIntoForeground`、`preparePanelPaste`、`hideAndPaste`），平台差异只在 `sendPaste` 变量指向各自 `paste_*.go`。
- 复用 `internal/presentation`、`internal/i18n`、`internal/storage`、`internal/settings`、`internal/database`、`internal/backup`、`internal/legacyimport` 等共享契约；行/预览展示由 `history_view.go` 在 Windows 与 Linux 间共享，平台差异仅通过回调注入（文件图标、图片尺寸、打开/另存文件）。

## 3. UI 与交互规范

- 与 Windows 共用 NSGo 官方 `ui` 组件、布局、主题语义与交互状态；文案使用 `internal/i18n` 现有目录，不新增 Linux 专属文案分叉。
- 未接入的能力明确返回“不可用”或静默跳过（不伪造系统能力）；HTML/RTF 富文本暂按纯文本写回（NSGo 0.7.0 Linux 未启用 clipboardItems），拖拽文本也暂以纯文本回退，后续富文本切片再补。
- 展示图标沿用 `nsgo-icons-kubai`；不引入第三方图标库。Linux 文件行暂不显示系统文件图标（回调留空，后续接图标主题时再补）。
- 剪贴板写回通过 pending payload 指纹抑制自捕获：文本文本需完全一致，图片比较解码后的 RGBA 像素摘要（GDK 读回会重新编码 PNG），文件比较路径列表；GDK 读取与写回都在 NSGo 主循环/UI 线程执行，避开通用的 `clipboard.Guard`。
- 设置页已可写：General（开机启动经 `autostart.New(app)` 写 XDG autostart 条目；显示托盘图标接入 SNI 图标创建/移除）、Appearance（主题/语言经 `onAppearance` 应用）、Clipboard/Interaction（落盘）、提示音使用共享 `desktopSounds`；全局快捷键经 NSGo `desktop.RegisterHotKey` 注册，录制期间暂停注册并在保存/取消后恢复；关于页“诊断信息/日志目录/检查更新”已接入（诊断报告写入剪贴板且不触发新历史条目）；Data 页“导出备份/导入备份/更改数据目录/恢复默认”已接入：导出明文/加密 `.ecopastebak` 经 NSGo 保存对话框，导入经文件选择器后选择合并或覆盖，数据目录迁移与恢复通过 `storage.ChangeRoot`/`RestoreDefaultRoot` 热切换并原子替换路径，无需重启进程。
- 托盘与菜单：Linux 上 `shellTrayIcon` 返回 nil，让 NSGo 把 app ID 作为 StatusNotifierItem `IconName`，图标由已安装的 hicolor `com.ayangweb.eco-paste[.dev]` 提供（Xfce 的 ayatana-indicator-application 忽略 IconPixmap）；托盘菜单含 Open Clipboard、Pause/Resume Recording、Settings、Check Updates、Version、Restart、Quit。应用菜单必须挂在主窗口 scope（`run.go` 的 `onMainScope` 回调），Linux 使用 `MenuBarShown` 常显菜单栏（NSGo v0.7.0 的 AutoHide 点击会被 surface press 先隐藏）。在 Linux 上从菜单/托盘菜单/启动器/托盘主激活打开面板前，先隐藏 Settings（`prepareOpenClipboardFromMenu`），避免 Xfwm4 在非输入事件触发的显示请求中把焦点还给 Settings 导致面板被 NSGo 当作失焦立即隐藏；快捷键直接触发的显示不受影响，Settings 保持在面板后。

## 4. 系统能力与平台限制（后续阶段评估）

- X11 当前为已验收基线（Xfce 4.20 / X11 / GTK 4.22.4，1920×1080）；X11 与 Wayland 在全局快捷键、窗口定位、剪贴板、托盘和输入注入上的行为不同，后续接入核心功能时不得假设单一实现覆盖两者，需分别验收。当前剪贴板监听与粘贴注入只支持 X11（XFixes/XTEST），Wayland 未验证。
- 桌面环境（GNOME、KDE 等）对托盘、菜单和快捷键的支持存在差异；当前只验收 Xfce，其他环境后续建矩阵。
- Xfce 在历史面板隐藏后会把焦点还给桌面而不是上一应用；`SendPaste` 先调用 `FocusPreviousApp`（按 `_NET_CLIENT_LIST_STACKING` 逆序找非本进程、`_NET_WM_WINDOW_TYPE_NORMAL/DIALOG/UTILITY` 且未隐藏/跳过任务栏的窗口）并 `SetInputFocus`，等待 80ms 后再注入 Ctrl+V。
- Ubuntu 26.04 的 glycin 2.1.5 在 NSGo 0.7.0 解码图片行时触发 GLib thread-guard panic（`Value accessed from different thread than where it was created` → SIGABRT）；`newPlatformRunner` 在用户未显式设置 `NSGO_GLYCIN` 时默认写入 `NSGO_GLYCIN=0`，改用 NSGo 官方 Go 解码回退（PNG/JPEG/GIF/WebP 正常，图片行与复制均已验收）。
- 当前阶段已调用 `SetLaunchAtLogin`（autostart）、主题/语言应用、GDK 剪贴板读写、XFixes 监听、XTEST 输入注入、`RegisterHotKey`、StatusNotifierItem 托盘、`SetWindowLevel`（面板置顶）、EWMH 跳过任务栏、`SetMenuBar`/`SetApplicationMenu`、`DragFiles`（NSGo GTK `GtkDragSource` 文件拖拽）与 `updater.Check`（Linux 走 NSGo 内置发布清单/安装策略）。
- NSGo v0.7.0 Linux 交互约束：应用菜单与菜单栏挂 app scope 不显示，必须挂在主窗口 scope；`MenuBarAutoHide` 下 Alt 唤出的 GTK 菜单栏被鼠标点击时先被 NSGo surface press 逻辑隐藏，因此 Linux 采用 `MenuBarShown`；Xfwm4 对非 X 输入事件触发的面板显示会把焦点交回仍活动的 Settings，导致 NSGo 触发 `OnFocusLost` 隐藏面板，因此菜单/托盘入口打开面板前先隐藏 Settings（见 §3）。Xfce 的 Indicator Plugin 用左键打开应用托盘菜单、右键打开插件自身菜单，托盘图标需安装分尺寸 hicolor 图标（见 26 号文档 §5.2/§6.5）。

## 5. 数据、身份与发布

- 数据根使用 `$XDG_DATA_HOME/com.ayangweb.eco-paste`（未设置时为 `~/.local/share/com.ayangweb.eco-paste`），与 1.x Tauri appDataDir 对齐；共享 `storage` 契约在其下按 `dev`/`prod` 环境隔离，不读取 macOS 或 Windows 数据。1.x 静默导入与 Windows 复用同一启动流程。
- 更改数据目录：`storage.ChangeRoot` 将现有数据目录移动到选定父目录下的 `EcoPasteData/<dev|prod>`，写入 bootstrap `storage.json` 的 `dataDir` 后由共享 `backupService.reloadPaths` 在 runtime 数据锁内热重开 SQLite、rebase 图片/应用图标/窗口状态/日志/提示音与设置存储，并加载来源应用权限；面板与设置随 `pathBox` 读取新路径。恢复默认目录把数据迁回 `storage.json` 所在的 bootstrap 目录，原默认目录已有内容时保留为 `<env>-backup-<时间戳>` 备份。`ECOPASTE_HOME` 可将整套数据根放到隔离目录用于验收。
- Linux 文件关联构建要求：`cmd/ecopaste/nsgo.yaml` 的 `file_types` 为 `.ecopastebak` 显式声明 `mime: [application/x-com.ayangweb.eco-paste.backup]`，NSGo 据此生成 shared-mime-info 定义与 desktop 条目 `MimeType`（提交 `15c152fa`）；缺少该 MIME 时 `nsgo build -target linux_x64` 会因未知扩展名直接失败。
- 打包格式（deb/rpm/AppImage/Flatpak 等）与发布链路尚未确定；未完成前不宣称发布可用。

## 6. 构建、测试与验收

- 任务入口：`task help`；只编译入口可用 `go build ./cmd/ecopaste`（Linux 下 `go build ./...` 会包含 macOS/Windows 专属包并失败）；NSGo 检查：`task check`（等价 `nsgo check -target linux_x64 cmd/ecopaste`）；开发构建：`task build-dev`（`-target linux_x64 -installers=false`）。
- 自动检查：`task verify`（`vet`/`test` 经 `scripts/pkglist` 仅检查当前平台可构建的包）；共享 UI 测试在 Windows 本机以 headless / `nsgotest` 覆盖，Linux 目标同时以 `nsgo check` 和客户机 `task verify` 验证（含新增 `internal/storage` XDG 路径与 `internal/desktopapp/linux_history_test.go`）。
- 手工验收：2026-12-21 在 Windows 主机上的 VMware Workstation 虚拟机 Xubuntu 26.04.1 LTS（Xfce 4.20 / X11 / GTK 4.22.4，1920×1080）完成壳子首次验收（Settings 508×649 居中、6 tab 切换、只读占位、`SIGTERM` 干净退出）；同日完成真实数据与设置验收：启动创建 `~/.local/share/com.ayangweb.eco-paste/dev`（`settings.json`、`db/clipboard.db`、`logs`、`resources`、`state`、`storage.json`），Settings 显示真实可编辑状态且 `trayIcon`/`autoStart` 开关落盘，开启开机启动生成 `~/.config/autostart/com.ayangweb.eco-paste.dev.desktop`（关闭后移除），Appearance tab 正常切换；用 `ECOPASTE_SHOW_ON_LAUNCH=1` 启动面板显示数据库预置的文本/链接/文件行（共 3 条，含备注与收藏态）并显示 `Items: 3`。同日完成剪贴板切片验收：`xclip` 文本、PNG 图片、Thunar 复制文件均被 XFixes 实时捕获进 SQLite（图片存 origin/thumbnail，文件存两个路径，记录来源应用 `org.xfce.mousepad`/`org.xfce.Thunar`），面板实时刷新并渲染 4 条（文件/图片缩略图/文本）；面板 `Ctrl+C` 可将文本、PNG（xclip 读回 208 字节与原图一致）、文件（Thunar 粘贴到 `/tmp/files-dest` 出现 `a.txt`/`b.txt`）写回剪贴板且不重复入库；面板选中文本 `Return` 先隐藏面板、`FocusPreviousApp` 聚焦 Mousepad、XTEST 注入 Ctrl+V 并成功粘贴；`task verify`/`task check`/`task build-dev` 全过。同日完成系统集成切片验收：安装 `xfce4-indicator-plugin`/`ayatana-indicator-application`、顶栏加 `plugin-19=indicator` 并在 `~/.local/share/icons/hicolor/{22,24,32,48,64}x{22,24,32,48,64}/apps/` 安装 `com.ayangweb.eco-paste.dev.png` 后，默认启动驻留托盘且顶栏显示 p 图标；托盘菜单 Open Clipboard、Pause/Resume Recording、Settings、Restart、Quit 与 Show Tray Icon 开关生效；`Alt+C` / `Alt+X` 全局快捷键生效，快捷键录制期间热键暂停、重复快捷键校验正常、保存后恢复；面板 `_NET_WM_STATE` 含 `SKIP_TASKBAR/SKIP_PAGER/ABOVE/FOCUSED` 且 Xfce 任务栏无任务项；Settings 应用菜单栏常显、可点击展开 Open Clipboard/Settings/Restart/Quit，菜单 Open Clipboard 隐藏 Settings 后面板保持焦点、Restart 重启进程（PID 变化且 Settings 重开）、Quit 干净退出；`task build-dev` 与 Windows 侧 `go test ./internal/desktopapp ./internal/desktopui` 通过。同日完成拖拽导出验收（提交 `827ba272`）：抽出共享 `drag.go` 后 Windows/Linux 共用文本/图片/文件暂存与缓存；在 Xfce/Thunar 实测将面板中的图片、文本、文件行拖入 Thunar 目标目录，分别得到字节一致的 PNG、内容为 `drag-text-eco-123` 的 `.txt` 和原文件 `report.txt`，拖放被接受后面板隐藏；拖到无接收目标区域释放时面板保持打开；Linux 侧 `task verify`/`task check`/`task build-dev` 与 Windows `task verify` 通过，`linux_drag_test.go` 覆盖文本/富文本回退/文件过滤/图片暂存与缓存。同日完成诊断与更新检查验收（提交 `b3490442`）：关于页点击 Copy 后 `xclip -selection clipboard -o` 读回 JSON 报告，含 `system.os=Linux`、`version=Ubuntu 26.04.1 LTS`、`build=7.0.0-48-generic`、`arch=x86_64`、`storage.environment=dev`/`location=default`、设置与历史统计，不含数据根路径或剪贴板内容，且复制后历史条数未增加；点击 Check for Updates… 弹出 NSGo 原生更新对话框 “You're up to date / EcoPaste 2.0.0 is the newest version available.”，点击 OK 正常关闭；`linux_diagnostics_test.go` 覆盖报告结构、脱敏与缺失依赖，Linux `task verify`/`task check`/`task build-dev` 与 Windows `task verify` 通过。次日完成备份与数据目录验收（提交 `60759d80`）：抽取共享 `backup_service.go` + `pathbox.go`，Windows 侧 `windowsBackup` 保留原字段与回调仅做薄封装，新增 `linux_backup.go` 和 `linux_backup_test.go`（导出/检查/取消、合并含权限与设置、覆盖含资源替换与错误密码回滚、无效设置提示、切根/恢复默认与运行时锁、无 runtime 不可用）；在隔离 `ECOPASTE_HOME=/tmp/eco-backup-home` 的 Xfce 会话实测：Data 页导出明文与加密备份（5 条、约 6.6 KB），复制新条目后导入明文备份合并（保留新条目、跳过 5 条重复、6 条仍在），错误密码合并提示失败且数据库保持 6 条，正确密码覆盖确认后恢复为备份的 5 条且新条目被移除；更改数据目录到 `/tmp/eco-move-parent` 后生成 `EcoPasteData/dev`、bootstrap `storage.json` 指向新根、旧目录仅保留 manifest，迁移后 `xclip` 新文本仍实时入库到新库（6 条），恢复默认目录后迁回 `/tmp/eco-backup-home/dev`、原默认目录备份为 `dev-backup-20261222-054208`、自定义根清空且新采集条目保留；截图归档 `linux-backup-data/export/merge/overwrite/wrong-password/dir-moved/dir-restored.png`，配方见 26 号文档 §6.5 ⑥-4。接入方式、日常命令与验收记录见 [`26-linux-development-environment.md`](../nsgo-migration/26-linux-development-environment.md) 第 6、7 节。
- AI 调试与验收配方（新会话 60 秒接手清单、SSH 别名与环境变量、代码同步、构建产物路径、启动/截图/`xdotool`/`xclip`/托盘/AT-SPI 标准命令、故障排查）统一维护在 [`26-linux-development-environment.md`](../nsgo-migration/26-linux-development-environment.md) 第 6 节；每次在客户机做验收前按该节执行并回写结果，不要依赖会话记忆。
- 已知限制：X11 only（Wayland 未验证）；HTML/RTF 富文本暂按纯文本写回，拖拽文本同样暂回退纯文本；来源应用图标与文件行系统图标未接；打包未接入；更新检查在开发构建下走 NSGo 发布清单（真实发布包/签名升级验收留到打包阶段）；Xfce 托盘图标依赖安装的 hicolor 分尺寸图标与 `xfce4-indicator-plugin`，左键打开应用菜单、右键是 Indicator Plugin 自身菜单；应用菜单在 Linux 上常显并占用 Settings 内容区顶部（`MenuBarShown`），且从菜单/托盘入口打开剪贴板面板时会先隐藏 Settings 窗口（Xfwm4 焦点时序限制）；Linux 默认启动驻留托盘，在不提供 StatusNotifierWatcher 的桌面会没有可见窗口。
- 不得以交叉编译通过代替 Linux 桌面手工验收。

## 7. 官方参考

- NSGo：<https://github.com/nsgo-dev/nsgo>（固定版本见 `go.mod` 与 [`07-nsgo-upgrade-log.md`](../nsgo-migration/07-nsgo-upgrade-log.md)）
- NSGo Linux 要求与源码：`docs/public/en/linux.md`（以模块内文档为准）、`internal/platform/linux`（v0.7.0）