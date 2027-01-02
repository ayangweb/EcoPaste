# EcoPaste × NSGo 迁移文档

本目录记录 EcoPaste 从 **Tauri v2 + React 19 + Rust** 迁移到 **Go + NSGo**（macOS 使用 AppKit 原生 UI，Windows/Linux 共用 NSGo 官方 UI）的前期分析与渐进式迁移计划。平台专属开发规则见 [`docs/platforms/`](../platforms/README.md)，本目录只保留迁移事实、架构分析与验收记录。

## 当前结论

- 2.0.0 是新架构的首个发布版本；**已发布的 1.x 是唯一需要兼容的历史版本**，启动时执行一次静默导入，迁移后保留旧库备份。2.0.0 内部开发数据和 1.x 之外的历史格式不迁移、不兼容；详见 [20-legacy-data-migration.md](./20-legacy-data-migration.md)。
- NSGo 是 Go 原生 UI 引擎，不是 Tauri 的替代前端框架。接入 NSGo 意味着应用运行时从 Rust/Tauri 切换为 Go。
- 现有 Rust 侧约 22,580 行、前端约 20,687 行。剪贴板、数据库、设置、备份、窗口和系统集成等核心能力都在 Rust，不能直接复用为 NSGo 组件。
- 推荐路线是 **Go 重写核心 + NSGo 负责应用结构与共享 UI + macOS 使用 AppKit 原生控件（Windows/Linux 使用 NSGo 官方 UI）**，而不是把 Rust 作为 sidecar 或 cgo 静态库长期保留。
- 迁移必须分阶段进行。旧实现统一查阅 [pre-refactor-tauri-v2](https://github.com/ayangweb/EcoPaste/tree/pre-refactor-tauri-v2)，当前分支不再保留旧栈副本。
- 当前实际平台支持：**macOS**（AppKit 原生 UI）、**Windows**（NSGo 官方 UI，x64 与 ARM64）与 **Linux**（NSGo 官方 UI，x64 与 ARM64；ARM64 完成构建与包架构校验，运行时验收待补）均已接入真实核心功能与发布链路；macOS 是现有构建与验收基线，Windows 已随 v2.1.0（PR #1497）发布，Linux 在独立分支 `feat/linux-support` 的跟踪 PR #1521 内具备发版条件（2026-12-22 发版前审计通过，以 X11 为完整基线，Wayland 支持范围与限制见 [linux.md](../platforms/linux.md)，开发与验收环境见 [26-linux-development-environment.md](./26-linux-development-environment.md)）。跨平台方案、进度与决策见 [25-cross-platform-adaptation.md](./25-cross-platform-adaptation.md)，旧代码需要时从 `pre-refactor-tauri-v2` 或 git history 查看。

## 文档索引

| 文档 | 内容 |
| --- | --- |
| [01-current-architecture.md](./01-current-architecture.md) | 现有代码、功能、模块、依赖、数据契约和平台能力梳理 |
| [02-nsgo-mapping.md](./02-nsgo-mapping.md) | NSGo 实际能力、功能映射、差距分析和目标架构 |
| [03-migration-plan.md](./03-migration-plan.md) | 分阶段迁移步骤、验收标准、测试与回滚点 |
| [04-feature-parity-checklist.md](./04-feature-parity-checklist.md) | 逐项功能对照表，防止迁移遗漏 |
| [05-risk-register.md](./05-risk-register.md) | 技术、数据、平台、发布和产品风险 |
| [06-cleanup-report.md](./06-cleanup-report.md) | 旧栈清理范围、历史参考入口和验证边界 |
| [07-nsgo-upgrade-log.md](./07-nsgo-upgrade-log.md) | NSGo v0.8.0 与依赖升级记录、新特性评估结论、历史升级记录 |
| [08-performance-audit.md](./08-performance-audit.md) | 性能、定时任务与资源生命周期排查、基准及验证边界 |
| [11-project-optimization.md](./11-project-optimization.md) | 全项目逐模块检查、优化顺序与本轮验证 |
| [12-custom-code-replacement-audit.md](./12-custom-code-replacement-audit.md) | 自定义实现与 NSGo/成熟方案的逐模块替换审计、保留理由与验证边界 |
| [13-missing-file-presentation.md](./13-missing-file-presentation.md) | 文件丢失后的历史图标保留、Kubai 回退与原生删除线 |
| [14-custom-code-replacement-audit-round2.md](./14-custom-code-replacement-audit-round2.md) | 第二轮自定义实现复核、已替换项、保留理由与验证边界 |
| [15-cross-platform-foundation.md](./15-cross-platform-foundation.md) | 2026-12-09 跨平台架构准备的历史记录：平台边界、NSGo 复用评估、公共契约与分模块调整验证 |
| [17-clipboard-icon-set.md](./17-clipboard-icon-set.md) | 剪贴板面板 Tabler + Lets Icons Pin 图标集、替换范围、渲染与许可证说明 |
| [18-settings-audit.md](./18-settings-audit.md) | 设置窗口配置项全量审计、合并/删除/内置化决策、保留项理由与验证 |
| [19-package-size-audit.md](./19-package-size-audit.md) | 双架构应用与 DMG 体积拆解、模板反射依赖精简、逐项构建对比与保留方案 |
| [20-legacy-data-migration.md](./20-legacy-data-migration.md) | 1.x 数据库与设置的启动静默导入、备份/原子切换、失败兜底与真实数据验证 |
| [21-hot-data-reload.md](./21-hot-data-reload.md) | 备份导入与数据目录切换的进程内热切换、连接重建、缓存刷新与验证 |
| [22-history-storage-limit.md](./22-history-storage-limit.md) | 历史记录存储空间上限的容量口径、清理策略、配置与验证 |
| [23-clipboard-sounds.md](./23-clipboard-sounds.md) | 复制与粘贴音效的触发时机、资源授权、自定义文件和验收记录 |
| [24-file-preview-presentation.md](./24-file-preview-presentation.md) | 文件预览的图标 + 文件名展示、路径辅助信息与验证 |
| [25-updater-signing-migration.md](./25-updater-signing-migration.md) | NSGo v0.7.0 内置更新器、自定义更新界面、签名密钥兼容、历史升级与跨平台证书核实 |
| [25-cross-platform-adaptation.md](./25-cross-platform-adaptation.md) | Windows 与 Linux 跨平台适配的方案、实施进度、验证记录与决策 |
| [26-linux-development-environment.md](./26-linux-development-environment.md) | Linux 开发与测试环境的方案评估、落地配置、AI 调试与验收操作手册（第 6 节，新会话接手必读）与实施记录 |
| [27-macos-code-signing.md](./27-macos-code-signing.md) | macOS 无付费证书的固定自签名代码签名、TCC 权限跨版本保留、CI 接入、验证与限制 |
| [28-clipboard-text-editing.md](./28-clipboard-text-editing.md) | 剪贴板历史文本编辑的需求、原生编辑器、数据语义、草稿保护与验证 |
| [29-shortcut-interaction-routing.md](./29-shortcut-interaction-routing.md) | 快捷键与输入、选区、菜单及弹出层的全量审计、统一交互归属与回归矩阵 |
| [30-move-to-group-shortcut.md](./30-move-to-group-shortcut.md) | 移动到分组快捷键、稳定目标与取消语义、验证范围 |
| [31-note-content-display.md](./31-note-content-display.md) | 备注三种显示模式的设置、跨平台渲染、行高与验证边界 |

## 证据来源

- 迁移前实现：[pre-refactor-tauri-v2](https://github.com/ayangweb/EcoPaste/tree/pre-refactor-tauri-v2) 中的 `src-tauri/src/`、`src/`、`src-tauri/migrations/`、`src-tauri/tauri.conf.json`。
- NSGo 源码：`github.com/nsgo-dev/nsgo`（用户给出的 `oneo-me/nsgo` 为同一仓库入口）。当前固定正式发布版本 **v0.8.0**（2026-12-28）；早期分析的 commit `70cef6a4ed17f7c8428faabc9bb419ff4223745b`（2026-11-12）仅作历史基线。
- NSGo 关键文档：`CHANGELOG.md`、`ARCHITECTURE.md`、`docs/architecture/application.md`、`docs/architecture/services.md`、`docs/architecture/updates.md`、`docs/architecture/tool.md`。

## 重要提醒

NSGo 已发布正式稳定版本（v0.1.0 为首个 release，当前 v0.8.0），不再使用 preview/beta 或伪版本。但 0.x 阶段 API 仍可能变动：迁移方案固定到稳定 tag，并为 AppKit 桥接层保留可替换边界，不把业务代码直接耦合到 NSGo 内部实现。每次升级 NSGo 或其他依赖前，按 `AGENTS.md` §4.1 先评估官方新 API/新特性，合适时优先用官方实现替换重复的自研代码；升级后按 §4.2 同步所有当前状态文档（评估记录见 [07-nsgo-upgrade-log.md](./07-nsgo-upgrade-log.md)）。

本目录中带日期、基线 commit 或历史验证命令的记录保留当时的依赖版本，不随升级追溯改写；面向当前的版本声明以 07 升级记录顶部为准。

## 路径说明

01、02、04 中的 `src-tauri/src/...` 和 `src/...` 均相对于上述历史分支，不是当前工作区路径。旧行为仅供参考，不构成兼容要求。
