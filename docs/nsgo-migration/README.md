# EcoPaste × NSGo 迁移文档

本目录记录 EcoPaste 从 **Tauri v2 + React 19 + Rust** 迁移到 **Go + NSGo + AppKit** 的前期分析与渐进式迁移计划。

## 当前结论

- [2.0.0 是新项目的首个发布与兼容性基线](../../AGENTS.md#51-版本兼容策略)。低于 2.0.0 的配置、数据和备份不迁移、不兼容，用户自行清理；旧项目仅用于参考。
- NSGo 是 Go 原生 UI 引擎，不是 Tauri 的替代前端框架。接入 NSGo 意味着应用运行时从 Rust/Tauri 切换为 Go。
- 现有 Rust 侧约 22,580 行、前端约 20,687 行。剪贴板、数据库、设置、备份、窗口和系统集成等核心能力都在 Rust，不能直接复用为 NSGo 组件。
- 推荐路线是 **Go 重写核心 + NSGo 负责应用结构/状态/布局 + AppKit 原生控件负责 macOS UI**，而不是把 Rust 作为 sidecar 或 cgo 静态库长期保留。
- 迁移必须分阶段进行。旧实现统一查阅 [pre-refactor-tauri-v2](https://github.com/ayangweb/EcoPaste/tree/pre-refactor-tauri-v2)，当前分支不再保留旧栈副本。
- 当前阶段只保证 macOS，同时按 [跨平台架构准备](./15-cross-platform-foundation.md) 复用 NSGo 系统能力、分离通用规则与数据契约。Windows/Linux 具体适配暂不实现；旧代码需要时从上述历史分支或 git history 查看。

## 文档索引

| 文档 | 内容 |
| --- | --- |
| [01-current-architecture.md](./01-current-architecture.md) | 现有代码、功能、模块、依赖、数据契约和平台能力梳理 |
| [02-nsgo-mapping.md](./02-nsgo-mapping.md) | NSGo 实际能力、功能映射、差距分析和目标架构 |
| [03-migration-plan.md](./03-migration-plan.md) | 分阶段迁移步骤、验收标准、测试与回滚点 |
| [04-feature-parity-checklist.md](./04-feature-parity-checklist.md) | 逐项功能对照表，防止迁移遗漏 |
| [05-risk-register.md](./05-risk-register.md) | 技术、数据、平台、发布和产品风险 |
| [06-cleanup-report.md](./06-cleanup-report.md) | 旧栈清理范围、历史参考入口和验证边界 |
| [07-nsgo-upgrade-log.md](./07-nsgo-upgrade-log.md) | NSGo v0.4.0 与依赖升级记录、新特性评估结论 |
| [08-performance-audit.md](./08-performance-audit.md) | 性能、定时任务与资源生命周期排查、基准及验证边界 |
| [11-project-optimization.md](./11-project-optimization.md) | 全项目逐模块检查、优化顺序与本轮验证 |
| [12-custom-code-replacement-audit.md](./12-custom-code-replacement-audit.md) | 自定义实现与 NSGo/成熟方案的逐模块替换审计、保留理由与验证边界 |
| [13-missing-file-presentation.md](./13-missing-file-presentation.md) | 文件丢失后的历史图标保留、Kubai 回退与原生删除线 |
| [14-custom-code-replacement-audit-round2.md](./14-custom-code-replacement-audit-round2.md) | 第二轮自定义实现复核、已替换项、保留理由与验证边界 |
| [15-cross-platform-foundation.md](./15-cross-platform-foundation.md) | 当前模块的平台边界、NSGo 复用评估、公共契约与分模块调整验证 |
| [17-clipboard-icon-set.md](./17-clipboard-icon-set.md) | 剪贴板面板 Tabler + Lets Icons Pin 图标集、替换范围、渲染与许可证说明 |
| [18-settings-audit.md](./18-settings-audit.md) | 设置窗口配置项全量审计、合并/删除/内置化决策、保留项理由与验证 |

## 证据来源

- 迁移前实现：[pre-refactor-tauri-v2](https://github.com/ayangweb/EcoPaste/tree/pre-refactor-tauri-v2) 中的 `src-tauri/src/`、`src/`、`src-tauri/migrations/`、`src-tauri/tauri.conf.json`。
- NSGo 源码：`github.com/nsgo-dev/nsgo`（用户给出的 `oneo-me/nsgo` 为同一仓库入口）。当前固定正式发布版本 **v0.5.0**（2026-12-04）；早期分析的 commit `70cef6a4ed17f7c8428faabc9bb419ff4223745b`（2026-11-12）仅作历史基线。
- NSGo 关键文档：`CHANGELOG.md`、`ARCHITECTURE.md`、`docs/architecture/application.md`、`docs/architecture/services.md`、`docs/architecture/updates.md`、`docs/architecture/tool.md`。

## 重要提醒

NSGo 已发布正式稳定版本（v0.1.0 为首个 release，当前 v0.4.0），不再使用 preview/beta 或伪版本。但 0.x 阶段 API 仍可能变动：迁移方案固定到稳定 tag，并为 AppKit 桥接层保留可替换边界，不把业务代码直接耦合到 NSGo 内部实现。每次升级 NSGo 或其他依赖前，按 `AGENTS.md` §4.1 先评估官方新 API/新特性，合适时优先用官方实现替换重复的自研代码（评估记录见 [07-nsgo-upgrade-log.md](./07-nsgo-upgrade-log.md)）。

## 路径说明

01、02、04 中的 `src-tauri/src/...` 和 `src/...` 均相对于上述历史分支，不是当前工作区路径。旧行为仅供参考，不构成兼容要求。
