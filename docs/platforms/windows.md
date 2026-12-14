# Windows 平台开发规则

> 状态：**未启动**。当前不新增 Windows 代码、依赖、构建目标或兼容承诺；本文件只记录已确认的架构边界、已知风险和待决策项，未生效前不得作为实施依据。
> 全局规则见根目录 [`AGENTS.md`](../../AGENTS.md)；平台接入流程见 [`README.md`](./README.md)。

## 1. 接入前提

- 由用户明确启动 Windows 支持，并确认功能范围、技术选型与验收标准后，才能新增代码或构建目标。
- 以 macOS parity 清单为业务基线，另建 Windows parity 清单；未完成真机验收前不得宣称支持。
- 先完成平台规则补全，再开始实现；实现顺序按“核心与数据契约 → 系统服务 → 原生 UI → 发布链路”推进。

## 2. 已确认的架构边界

- 平台桥接放在 `internal/native/windows/`，保持叶子层：不读数据库、不写设置、不依赖 UI。
- 复用无平台依赖能力：`internal/presentation`、`internal/capture`、`internal/shortcut`、`internal/database`、`internal/sourceapp`、`internal/i18n`、`internal/logging`、`internal/menu`、`internal/boundedcache` 等；不复制 AppKit 视图或 macOS 窗口语义。
- 剪贴板读写、权限、粘贴注入、全局快捷键、托盘、菜单、单实例、窗口坐标、文件关联、更新机制必须按 Windows 重新实现，不复用 macOS 实现。
- 开发版与正式版必须使用独立应用标识和独立数据目录；具体 ID、目录和打包事实待定，不得照搬 macOS bundle ID 或路径。
- 公共数据契约（历史、拖拽、设置值、分组、几何策略等）继续复用 `internal/presentation`，平台只提供屏幕、窗口和事件事实。

## 3. 已知风险与阻塞（2026-12-10 基线，接入时重新复核）

- `renameio/v2 v2.0.2` 不在 Windows 导出；`internal/settings`、`internal/storage` 以及依赖它们的 `internal/backup`、`internal/clipboard` 因此不能直接跨平台构建。接入时评估成熟的原子替换实现，保持设置、备份和存储的写入可靠性。
- `GOOS=windows CGO_ENABLED=0 go build` 已对 `internal/presentation`、`internal/capture`、`internal/shortcut`、`internal/database`、`internal/sourceapp`、`internal/i18n`、`internal/logging`、`internal/menu`、`internal/boundedcache` 做过构建体检；这只代表可编译，不代表功能可用或已验收。
- 历史中的外部文件路径、来源应用 ID 和窗口坐标分别属于来源主机、平台应用标识和 macOS 坐标；备份格式可复用不代表资源与窗口状态可跨系统直接使用。不得新增路径探测、旧数据转换或跨系统窗口恢复。
- NSGo 是否提供满足需求的 Windows 原生后端、线程模型和打包支持，必须先按官方文档与源码评估，不能假设与 macOS 行为一致。

## 4. 待决策（不得按推测实施）

- UI 引擎/原生后端选型，以及与 NSGo 的分工。
- 安装包格式、签名、自动更新、文件关联、单实例、数据目录与构建 CLI。
- 权限模型、粘贴注入、剪贴板监听与全局快捷键方案。
- 多显示器坐标、DPI 缩放与窗口状态的平台契约。

## 5. 接入时必须补齐

按 [`README.md`](./README.md) 的模板补全技术选型、目录与桥接、UI 规范、系统能力与限制、数据与发布身份、构建测试与手工验收；完成后在本目录平台矩阵登记，并更新 `AGENTS.md` 的当前平台描述。
