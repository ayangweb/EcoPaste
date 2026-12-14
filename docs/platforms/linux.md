# Linux 平台开发规则

> 状态：**未启动**。当前不新增 Linux 代码、依赖、构建目标或兼容承诺；本文件只记录已确认的架构边界、已知风险和待决策项，未生效前不得作为实施依据。
> 全局规则见根目录 [`AGENTS.md`](../../AGENTS.md)；平台接入流程见 [`README.md`](./README.md)。

## 1. 接入前提

- 由用户明确启动 Linux 支持，并确认目标发行版、桌面环境、打包格式与验收标准后，才能新增代码或构建目标。
- 以 macOS parity 清单为业务基线，另建 Linux parity 清单；未完成目标环境真机验收前不得宣称支持。
- 实现顺序按“核心与数据契约 → 系统服务 → 原生 UI → 发布链路”推进。

## 2. 已确认的架构边界

- 平台桥接放在 `internal/native/linux/`，保持叶子层：不读数据库、不写设置、不依赖 UI。
- 复用无平台依赖能力：`internal/presentation`、`internal/capture`、`internal/shortcut`、`internal/database`、`internal/sourceapp`、`internal/i18n`、`internal/logging`、`internal/menu`、`internal/boundedcache` 等；不复制 AppKit 视图或 macOS 窗口语义。
- 剪贴板读写、全局快捷键、粘贴注入、托盘、菜单、单实例、窗口坐标、权限与更新机制必须按 Linux 重新实现，不复用 macOS 实现。
- 开发版与正式版必须使用独立应用标识和独立数据目录；具体 ID、目录和打包事实待定，不得照搬 macOS bundle ID 或路径。
- 公共数据契约继续复用 `internal/presentation`，平台只提供屏幕、窗口和事件事实。

## 3. 已知风险与阻塞（2026-12-10 基线，接入时重新复核）

- `renameio/v2` 的 Windows 缺口不影响 Linux 构建路径的判断，但设置、备份和存储的原子写入在目标文件系统上是否可靠仍需重新确认；不得因为 macOS 已使用就假设 Linux 行为一致。
- `GOOS=linux CGO_ENABLED=0 go build ./...` 尚未作为平台验收项；共享包的可编译性不代表系统能力可用。
- X11 与 Wayland 在全局快捷键、窗口定位、剪贴板、托盘和输入注入上的行为不同；不得假设单一实现同时覆盖两者。
- 桌面环境（GNOME、KDE 等）对托盘、菜单和快捷键的支持存在差异，必须明确支持矩阵。
- 历史中的外部文件路径、来源应用 ID 和窗口坐标属于 macOS 事实；备份格式可复用不代表资源与窗口状态可跨系统直接使用。

## 4. 待决策（不得按推测实施）

- UI 引擎/原生后端选型，以及与 NSGo 的分工。
- 支持的发行版、桌面环境、包格式（deb/rpm/AppImage/Flatpak 等）与构建 CLI。
- X11/Wayland 的剪贴板、全局快捷键、输入注入、窗口定位与托盘方案。
- 权限模型、单实例、数据目录、文件关联与自动更新机制。

## 5. 接入时必须补齐

按 [`README.md`](./README.md) 的模板补全技术选型、目录与桥接、UI 规范、系统能力与限制、数据与发布身份、构建测试与手工验收；完成后在本目录平台矩阵登记，并更新 `AGENTS.md` 的当前平台描述。
