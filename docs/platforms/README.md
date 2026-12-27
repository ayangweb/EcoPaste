# 平台规则

本目录保存 EcoPaste 各平台的专属开发规则。项目架构、代码风格、Git、依赖、数据安全、测试与协作等全局规范在根目录 [`AGENTS.md`](../../AGENTS.md)，这里只写平台差异，不重复全局规则。

## 阅读规则

- 修改某个平台的代码、UI、系统 API、构建、打包或验收前，先完整阅读该平台规则。
- 平台规则可以补充或收紧全局规则，但不得放宽安全、Git 与架构约束；确需例外时必须在平台文件中写明原因。
- 平台规则只约束该平台，不得让其他平台继承无关限制；共享模块不得引入某个平台的专属约束。
- 全局规则与平台规则冲突时，以全局的安全、Git 与架构约束为准，并记录 ADR 或迁移文档说明。

## 平台矩阵

| 平台 | 状态 | 规则 |
| --- | --- | --- |
| macOS | 现有构建与验收基线，支持 Apple Silicon 与 Intel；跨平台适配不得改变其行为 | [macos.md](./macos.md) |
| Windows | 已实现并接入发布（支持 x64 与 ARM64）；剩余真机验收项按 windows.md 跟踪 | [windows.md](./windows.md) |
| Linux | 已实现核心功能并具备发版条件（2026-12-22 发版前审计通过，x64 与 ARM64 安装包已接入构建；跟踪 PR #1521 收尾中；ARM64 运行时验收待补）；以 X11 为完整验收基线，Wayland 支持范围与限制见 linux.md | [linux.md](./linux.md) |

跨平台适配范围、共用 UI 方案与迁移顺序见 [`25-cross-platform-adaptation.md`](../nsgo-migration/25-cross-platform-adaptation.md)；Linux 开发与验收环境见 [`26-linux-development-environment.md`](../nsgo-migration/26-linux-development-environment.md)。

## 新增平台

1. 确认平台范围、技术选型、功能范围和验收标准。
2. 复制 [`_template.md`](./_template.md) 为 `<platform>.md`，逐节填写；不适用的章节写明“不适用”，不要留空泛表述。
3. 平台实现放在 `internal/native/<platform>/`，作为叶子层；优先复用 `internal/presentation`、`internal/shortcut`、`internal/database`、`internal/sourceapp` 等无平台依赖能力，不复制其他平台的视图。
4. 在平台矩阵登记状态，并同步更新根目录 `AGENTS.md` 的“当前平台”描述（只改事实性阶段信息，不改通用规则）。
5. 平台规则至少覆盖：
   - 状态与适用范围；
   - 技术选型与 UI 框架；
   - 目录与桥接边界；
   - UI 与交互规范；
   - 系统能力与平台限制；
   - 数据根、应用标识与发布身份；
   - 构建、测试与手工验收；
   - 官方参考文档。
6. 平台接入完成并通过 parity 验收前，不得在 README 或正式发布说明中宣称该平台已正式支持；开发分支 `Unreleased` / `未发布` 的 Changelog 可按「支持 xx 平台」主题保留简洁汇总，但仅作为未发布开发记录，合并发布前须完成 parity 验收。