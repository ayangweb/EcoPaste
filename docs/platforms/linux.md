# Linux 平台开发规则

> 状态：**开发中**（2026-12-21 起在独立分支 `feat/linux-support` 的 PR #1521 内推进）。已完成共享 NSGo UI 壳子与真机桌面验收，接入真实数据根、设置读写、SQLite 历史读取与分组/备注/收藏/置顶/删除/清空，以及 X11 剪贴板监听/写回（文本、图片、文件）与 XTEST 粘贴注入；全局快捷键、托盘、菜单/退出入口、拖拽、备份/改数据目录、更新、Wayland 与打包尚未接入，未完成后续功能与真机验收前不得宣称正式支持。
> 全局规则见根目录 [`AGENTS.md`](../../AGENTS.md)；平台接入流程见 [`README.md`](./README.md)；迁移顺序与架构研究见 [`25-cross-platform-adaptation.md`](../nsgo-migration/25-cross-platform-adaptation.md)；开发与验收环境见 [`26-linux-development-environment.md`](../nsgo-migration/26-linux-development-environment.md)。

## 1. 技术选型与范围

- 使用 **Go + NSGo**：UI 使用 NSGo 官方 `ui` 组件（GTK4/Pango/Cairo 后端），与 Windows 共用 `internal/desktopui` 代码，不单独维护 Linux 视图。
- 不使用 WebView、React、GTK 自绘或另起跨平台 UI 框架；不为 Linux 复制 AppKit/macOS 视图。
- 当前已接入真实数据、设置与剪贴板：`internal/desktopapp/linux.go` 按 Windows 相同顺序打开数据根、设置、SQLite 与窗口状态；`linux_history.go` 提供共享面板的行列表/预览/分组/备注/收藏/置顶/删除/清空、打开文件/链接/保存图片及复制/粘贴；`linux_clipboard.go` 通过 XFixes 监听 CLIPBOARD 变化，经 NSGo GDK 读取文本/图片/文件 URI 并写回，去重与自写入抑制复用共享 `clipboard.Service`。全局快捷键注册、拖拽暂不实现（`DragFiles` 返回空，不弹失败提示）；托盘、备份、改数据目录、诊断与更新尚未接入。
- 默认启动显示 Settings（当前无托盘入口）；`ECOPASTE_SHOW_ON_LAUNCH=1` 时隐藏 Settings 主窗口并打开历史面板，供开发验收使用。
- 保持 `CGO_ENABLED=0`；NSGo Linux 后端通过 purego 动态加载 GTK4，运行环境需要系统安装 GTK4 与其依赖（以 NSGo 官方文档为准）。

## 2. 目录与桥接边界

- 共享 NSGo UI：`internal/desktopui`（与 Windows 同一套代码），不导入平台专属包。
- 跨平台装配层：`internal/desktopapp`，Linux 注入真实数据/设置/历史模型与 `linuxClipboardRuntime`。
- 原生叶子层：`internal/native/linux/` 仅承载 X11 专属能力——`clipboard.go`（xgb XFixes 监听）、`focus.go`（从 `_NET_CLIENT_LIST_STACKING` 找回前一应用窗口并 `SetInputFocus`）、`keystroke.go`（XTEST 注入 Ctrl+V）；不读数据库、不写设置、不依赖 UI。粘贴/面板流程复用共享 `paste.go`（与 Windows 共用 `pasteIntoForeground`、`preparePanelPaste`、`hideAndPaste`），平台差异只在 `sendPaste` 变量指向各自 `paste_*.go`。
- 复用 `internal/presentation`、`internal/i18n`、`internal/storage`、`internal/settings`、`internal/database`、`internal/backup`、`internal/legacyimport` 等共享契约；行/预览展示由 `history_view.go` 在 Windows 与 Linux 间共享，平台差异仅通过回调注入（文件图标、图片尺寸、打开/另存文件）。

## 3. UI 与交互规范

- 与 Windows 共用 NSGo 官方 `ui` 组件、布局、主题语义与交互状态；文案使用 `internal/i18n` 现有目录，不新增 Linux 专属文案分叉。
- 未接入的能力明确返回“不可用”或静默跳过（拖拽当前返回空路径，不伪造系统能力）；HTML/RTF 富文本暂按纯文本写回（NSGo 0.7.0 Linux 未启用 clipboardItems），后续富文本切片再补。
- 展示图标沿用 `nsgo-icons-kubai`；不引入第三方图标库。Linux 文件行暂不显示系统文件图标（回调留空，后续接图标主题时再补）。
- 剪贴板写回通过 pending payload 指纹抑制自捕获：文本文本需完全一致，图片比较解码后的 RGBA 像素摘要（GDK 读回会重新编码 PNG），文件比较路径列表；GDK 读取与写回都在 NSGo 主循环/UI 线程执行，避开通用的 `clipboard.Guard`。
- 设置页已可写：General（开机启动经 `autostart.New(app)` 写 XDG autostart 条目；显示托盘图标暂只落盘）、Appearance（主题/语言经 `onAppearance` 应用）、Clipboard/Interaction（落盘）、提示音使用共享 `desktopSounds`；备份/数据目录/诊断/更新按钮尚未接入。快捷键录制可落盘但暂不注册全局热键。

## 4. 系统能力与平台限制（后续阶段评估）

- X11 当前为已验收基线（Xfce 4.20 / X11 / GTK 4.22.4，1920×1080）；X11 与 Wayland 在全局快捷键、窗口定位、剪贴板、托盘和输入注入上的行为不同，后续接入核心功能时不得假设单一实现覆盖两者，需分别验收。当前剪贴板监听与粘贴注入只支持 X11（XFixes/XTEST），Wayland 未验证。
- 桌面环境（GNOME、KDE 等）对托盘、菜单和快捷键的支持存在差异；当前只验收 Xfce，其他环境后续建矩阵。
- Xfce 在历史面板隐藏后会把焦点还给桌面而不是上一应用；`SendPaste` 先调用 `FocusPreviousApp`（按 `_NET_CLIENT_LIST_STACKING` 逆序找非本进程、`_NET_WM_WINDOW_TYPE_NORMAL/DIALOG/UTILITY` 且未隐藏/跳过任务栏的窗口）并 `SetInputFocus`，等待 80ms 后再注入 Ctrl+V。
- Ubuntu 26.04 的 glycin 2.1.5 在 NSGo 0.7.0 解码图片行时触发 GLib thread-guard panic（`Value accessed from different thread than where it was created` → SIGABRT）；`newPlatformRunner` 在用户未显式设置 `NSGO_GLYCIN` 时默认写入 `NSGO_GLYCIN=0`，改用 NSGo 官方 Go 解码回退（PNG/JPEG/GIF/WebP 正常，图片行与复制均已验收）。
- 当前阶段已调用 `SetLaunchAtLogin`（autostart）、主题/语言应用、GDK 剪贴板读写、XFixes 监听与 XTEST 输入注入；尚未调用 `desktop.RegisterHotKey` 与托盘。

## 5. 数据、身份与发布

- 数据根使用 `$XDG_DATA_HOME/com.ayangweb.eco-paste`（未设置时为 `~/.local/share/com.ayangweb.eco-paste`），与 1.x Tauri appDataDir 对齐；共享 `storage` 契约在其下按 `dev`/`prod` 环境隔离，不读取 macOS 或 Windows 数据。1.x 静默导入与 Windows 复用同一启动流程。
- Linux 文件关联构建要求：`cmd/ecopaste/nsgo.yaml` 的 `file_types` 为 `.ecopastebak` 显式声明 `mime: [application/x-com.ayangweb.eco-paste.backup]`，NSGo 据此生成 shared-mime-info 定义与 desktop 条目 `MimeType`（提交 `15c152fa`）；缺少该 MIME 时 `nsgo build -target linux_x64` 会因未知扩展名直接失败。
- 打包格式（deb/rpm/AppImage/Flatpak 等）与发布链路尚未确定；未完成前不宣称发布可用。

## 6. 构建、测试与验收

- 任务入口：`task help`；只编译入口可用 `go build ./cmd/ecopaste`（Linux 下 `go build ./...` 会包含 macOS/Windows 专属包并失败）；NSGo 检查：`task check`（等价 `nsgo check -target linux_x64 cmd/ecopaste`）；开发构建：`task build-dev`（`-target linux_x64 -installers=false`）。
- 自动检查：`task verify`（`vet`/`test` 经 `scripts/pkglist` 仅检查当前平台可构建的包）；共享 UI 测试在 Windows 本机以 headless / `nsgotest` 覆盖，Linux 目标同时以 `nsgo check` 和客户机 `task verify` 验证（含新增 `internal/storage` XDG 路径与 `internal/desktopapp/linux_history_test.go`）。
- 手工验收：2026-12-21 在 Windows 主机上的 VMware Workstation 虚拟机 Xubuntu 26.04.1 LTS（Xfce 4.20 / X11 / GTK 4.22.4，1920×1080）完成壳子首次验收（Settings 508×649 居中、6 tab 切换、只读占位、`SIGTERM` 干净退出）；同日完成真实数据与设置验收：启动创建 `~/.local/share/com.ayangweb.eco-paste/dev`（`settings.json`、`db/clipboard.db`、`logs`、`resources`、`state`、`storage.json`），Settings 显示真实可编辑状态且 `trayIcon`/`autoStart` 开关落盘，开启开机启动生成 `~/.config/autostart/com.ayangweb.eco-paste.dev.desktop`（关闭后移除），Appearance tab 正常切换；用 `ECOPASTE_SHOW_ON_LAUNCH=1` 启动面板显示数据库预置的文本/链接/文件行（共 3 条，含备注与收藏态）并显示 `Items: 3`。同日完成剪贴板切片验收：`xclip` 文本、PNG 图片、Thunar 复制文件均被 XFixes 实时捕获进 SQLite（图片存 origin/thumbnail，文件存两个路径，记录来源应用 `org.xfce.mousepad`/`org.xfce.Thunar`），面板实时刷新并渲染 4 条（文件/图片缩略图/文本）；面板 `Ctrl+C` 可将文本、PNG（xclip 读回 208 字节与原图一致）、文件（Thunar 粘贴到 `/tmp/files-dest` 出现 `a.txt`/`b.txt`）写回剪贴板且不重复入库；面板选中文本 `Return` 先隐藏面板、`FocusPreviousApp` 聚焦 Mousepad、XTEST 注入 Ctrl+V 并成功粘贴；`task verify`/`task check`/`task build-dev` 全过。接入方式、日常命令与验收记录见 [`26-linux-development-environment.md`](../nsgo-migration/26-linux-development-environment.md) 第 6、7 节。
- AI 调试与验收配方（新会话 60 秒接手清单、SSH 别名与环境变量、代码同步、构建产物路径、启动/截图/`xdotool`/`xclip`/托盘/AT-SPI 标准命令、故障排查）统一维护在 [`26-linux-development-environment.md`](../nsgo-migration/26-linux-development-environment.md) 第 6 节；每次在客户机做验收前按该节执行并回写结果，不要依赖会话记忆。
- 已知限制：关闭 Settings 窗口后进程仍驻留（共享 `run.go` 使用 `desktop.ShutdownOnExplicit`，Linux 尚未接入托盘/菜单入口）；拖拽、全局快捷键注册、托盘、备份/改数据目录、诊断、更新、Wayland 与打包未接入；手工验收以 `pkill -TERM` 结束进程，不视为最终退出行为。
- 不得以交叉编译通过代替 Linux 桌面手工验收。

## 7. 官方参考

- NSGo：<https://github.com/nsgo-dev/nsgo>（固定版本见 `go.mod` 与 [`07-nsgo-upgrade-log.md`](../nsgo-migration/07-nsgo-upgrade-log.md)）
- NSGo Linux 要求与源码：`docs/public/en/linux.md`（以模块内文档为准）、`internal/platform/linux`（v0.7.0）