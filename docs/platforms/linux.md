# Linux 平台开发规则

> 状态：**已启动 UI 壳子**（2026-12-16），自 2026-12-21 起全部 Linux 工作在独立分支 `feat/linux-support` 的同一个 PR 内完成。Linux 现阶段只完成与 Windows 共用的 NSGo 官方 UI 壳子和基础运行能力，暂不实现实际核心功能；未完成后续功能与真机验收前不得宣称正式支持。
> 全局规则见根目录 [`AGENTS.md`](../../AGENTS.md)；平台接入流程见 [`README.md`](./README.md)；迁移顺序与架构研究见 [`25-cross-platform-adaptation.md`](../nsgo-migration/25-cross-platform-adaptation.md)；开发与验收环境见 [`26-linux-development-environment.md`](../nsgo-migration/26-linux-development-environment.md)。

## 1. 技术选型与范围

- 使用 **Go + NSGo**：UI 使用 NSGo 官方 `ui` 组件（GTK4/Pango/Cairo 后端），与 Windows 共用 `internal/desktopui` 代码，不单独维护 Linux 视图。
- 不使用 WebView、React、GTK 自绘或另起跨平台 UI 框架；不为 Linux 复制 AppKit/macOS 视图。
- 当前只实现 UI 壳子与基础窗口运行：`internal/desktopapp/linux.go` 注入只读占位模型，展示与 Windows 相同的导航、历史（空状态）与设置（禁用写操作）布局；不接数据库、不监听剪贴板、不注册全局快捷键、不实现托盘/备份/更新等实际功能。
- 保持 `CGO_ENABLED=0`；NSGo Linux 后端通过 purego 动态加载 GTK4，运行环境需要系统安装 GTK4 与其依赖（以 NSGo 官方文档为准）。

## 2. 目录与桥接边界

- 共享 NSGo UI：`internal/desktopui`（与 Windows 同一套代码），不导入平台专属包。
- 跨平台装配层：`internal/desktopapp`，Linux 注入占位模型；后续接入真实功能时再增加 `internal/native/linux/` 叶子层。
- 不新增 `internal/native/linux/` 空实现或提前抽象；出现实际消费者时再定义窄接口。
- 复用 `internal/presentation`、`internal/i18n` 等纯共享契约；Linux 壳子阶段不触碰 `internal/settings`、`internal/storage`、`internal/clipboard` 的真实数据路径。

## 3. UI 与交互规范

- 与 Windows 共用 NSGo 官方 `ui` 组件、布局、主题语义与交互状态；壳子中的文案使用 `internal/i18n` 现有目录，不新增 Linux 专属文案分叉。
- 占位状态要明确（空历史、禁用设置写操作/权限入口），不伪造历史条目或系统能力。
- 展示图标沿用 `nsgo-icons-kubai`；不引入第三方图标库。
- 壳子阶段不实现 Linux 快捷键录制、托盘、弹窗文件选择等平台交互；只保留窗口显示与基础导航。

## 4. 系统能力与平台限制（后续阶段评估）

- X11 与 Wayland 在全局快捷键、窗口定位、剪贴板、托盘和输入注入上的行为不同；未来接入核心功能时不得假设单一实现同时覆盖两者。
- 桌面环境（GNOME、KDE 等）对托盘、菜单和快捷键的支持存在差异；未来必须明确支持矩阵。
- 当前壳子阶段不调用 `desktop.RegisterHotKey`、剪贴板、`SetLaunchAtLogin` 等平台服务；即使 NSGo 支持，也不在 Linux 占位模型中启用。

## 5. 数据、身份与发布

- 壳子阶段不打开数据库、不写设置、不创建正式数据目录；不读取 macOS 或 Windows 数据。
- Linux 文件关联构建要求：`cmd/ecopaste/nsgo.yaml` 的 `file_types` 为 `.ecopastebak` 显式声明 `mime: [application/x-com.ayangweb.eco-paste.backup]`，NSGo 据此生成 shared-mime-info 定义与 desktop 条目 `MimeType`（提交 `15c152fa`）；缺少该 MIME 时 `nsgo build -target linux_x64` 会因未知扩展名直接失败。
- 后续接入真实功能时再确定 Linux 应用标识、数据根、打包格式（deb/rpm/AppImage/Flatpak 等）与文件关联；未确定前不宣称发布可用。

## 6. 构建、测试与验收

- 任务入口：`task help`；只编译入口可用 `go build ./cmd/ecopaste`（Linux 下 `go build ./...` 会包含 macOS/Windows 专属包并失败）；NSGo 检查：`task check`（等价 `nsgo check -target linux_x64 cmd/ecopaste`）；开发构建：`task build-dev`（`-target linux_x64 -installers=false`）。
- 自动检查：`task verify`（`vet`/`test` 经 `scripts/pkglist` 仅检查当前平台可构建的包）；共享 UI 测试在 Windows 本机以 headless / `nsgotest` 覆盖，Linux 目标以 `nsgo check` 验证可构建。
- 手工验收（壳子阶段）：已于 2026-12-21 在 Windows 主机上的 VMware Workstation 虚拟机 Xubuntu 26.04.1 LTS（Xfce 4.20 / X11 / GTK 4.22.4，1920×1080）完成首次验收：`Settings` 窗口 508×649 居中显示，General/Appearance/Clipboard/Data 六个 tab 可点击切换，布局与共享壳一致，显示只读占位提示、写操作与数据页按钮禁用，`SIGTERM` 后进程干净退出。接入方式、日常命令与验收记录见 [`26-linux-development-environment.md`](../nsgo-migration/26-linux-development-environment.md)。
- AI 调试与验收配方（新会话 60 秒接手清单、SSH 别名与环境变量、代码同步、构建产物路径、启动/截图/`xdotool`/`xclip`/托盘/AT-SPI 标准命令、故障排查）统一维护在 [`26-linux-development-environment.md`](../nsgo-migration/26-linux-development-environment.md) 第 6 节；每次在客户机做验收前按该节执行并回写结果，不要依赖会话记忆。
- 已知壳子阶段限制：关闭 Settings 窗口后进程仍驻留（共享 `run.go` 使用 `desktop.ShutdownOnExplicit`，Linux 尚未接入托盘/菜单入口）；在接入托盘或改为最后窗口关闭即退出前，手工验收以 `pkill -TERM` 结束进程，不视为最终退出行为。
- 不得以交叉编译通过代替 Linux 桌面手工验收。

## 7. 官方参考

- NSGo：<https://github.com/nsgo-dev/nsgo>（固定版本见 `go.mod` 与 [`07-nsgo-upgrade-log.md`](../nsgo-migration/07-nsgo-upgrade-log.md)）
- NSGo Linux 要求与源码：`docs/public/en/linux.md`（以模块内文档为准）、`internal/platform/linux`（v0.7.0）