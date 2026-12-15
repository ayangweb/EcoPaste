# 06 · 清理报告

> 初次清理：2026-11-13；旧栈参考目录删除：2026-11-29
> 分支：`refactor/nsgo-migration`
> 目标：当前工作区只维护 Go + NSGo + AppKit，旧实现统一从历史分支查阅。

## 1. 旧实现参考入口

旧 Tauri/Rust/React 工程统一查阅 [pre-refactor-tauri-v2](https://github.com/ayangweb/EcoPaste/tree/pre-refactor-tauri-v2)。

2026-11-29 通过 `git ls-remote` 确认该分支存在，指向 `5139d30b0f4c1309356a9b308c05092f1038bc9b`。需要复核本次清理依据时可使用该提交；日常查阅使用上述分支入口。

| 历史分支路径 | 参考内容 |
| --- | --- |
| `src-tauri/src/clipboard/` | 监听、读取/写回、去重、回环抑制、来源应用、资源存储与敏感内容 |
| `src-tauri/src/db/` | SQLite 模型、全文搜索、分组与图标缓存 |
| `src-tauri/src/settings/` | 设置模型、默认值、patch/merge 与持久化 |
| `src-tauri/src/backup/` | 旧备份容器与导入导出规则 |
| `src-tauri/src/keystroke/` | 模拟粘贴 |
| `src-tauri/migrations/` | 旧数据库定义 |
| `src/pages/`、`src/components/` | 页面、卡片、快捷键提示与弹窗等 UI 参考 |
| `src/hooks/`、`src/stores/` | 键盘导航、窗口生命周期与状态划分 |
| `src/locales/`、`src/styles/`、`src/unocss/` | 文案、颜色、间距与主题参考 |
| `.github/workflows/` | 旧构建与发布流程参考 |

这些路径不属于当前工作区。旧行为和数据格式仅供参考，2.0.0 的契约以当前 Go 实现与功能清单为准。

## 2. 清理记录

### 2026-11-13：移出旧工程

- 移除可运行的 Tauri 外壳、Cargo/Tauri 配置、旧构建与发布脚本。
- 当时在 `legacy/backend/` 保留剪贴板核心、数据库、设置和备份等参考代码，在 `legacy/frontend/` 保留 React UI 参考；均不参与构建。
- 移除旧 AI 工具目录，统一使用根目录 `AGENTS.md`。
- 当时记录的临时归档 `/tmp/ecopaste-legacy-20261113-123221` 现已不存在，不再作为参考或恢复入口。

### 2026-11-29：删除本地旧栈参考

按用户决定，整体删除 `legacy/`，需要旧实现时直接查阅 `pre-refactor-tauri-v2` 历史分支。

- Go 代码、测试、Makefile、CI 与 NSGo 打包配置均未发现对该目录的读取或资源依赖。
- 删除对应的 `.gitignore` 构建产物规则。
- 更新 README、AGENTS.md 与迁移文档，将旧代码路径解释为历史分支路径。
- 核心功能和主要 UI 已有新实现；继续保留本地旧栈副本不再是迁移或验收的必要条件。

此决定替代原先“P0/P1 全部通过后才删除本地参考目录”的清理条件。**目录删除不表示功能或发布验收完成**：多屏、正式更新、登录自启、崩溃日志、正式包身份及快捷键徽标视觉等未完成项，继续按 `04-feature-parity-checklist.md` 的原状态跟踪。

## 3. 当前维护范围

| 路径 | 内容 |
| --- | --- |
| `cmd/ecopaste/` | Go 入口、NSGo 配置与应用图标 |
| `internal/` | 应用编排、业务模块、AppKit 桥接与测试 |
| `docs/nsgo-migration/` | 架构、阶段计划、功能清单、风险及验证记录 |
| `.github/workflows/` | macOS Go/NSGo CI |
| `AGENTS.md`、`docs/platforms/` | AI 规范入口与各平台专属规则 |
| `README.md`、`LICENSE`、`Makefile`、`go.mod`、`go.sum`、`.gitignore`、`.gitattributes` | 项目说明、许可、构建、依赖与仓库配置 |

不恢复旧 Tauri 构建，不在当前分支维护双栈工程。后续迁移工作继续在 `refactor/nsgo-migration` 分支推进。

## 4. 清理验证

- 确认当前工作区不存在 `legacy/`。
- 检查代码、测试、构建配置及文档，不再依赖已删除的本地旧栈路径。
- 确认历史分支可查阅，文档不再要求访问临时归档。
- `make verify check build-dev` 通过：Go 格式检查、`go vet ./...`、`go test ./...`、`nsgo check cmd/ecopaste` 与独立开发身份构建全部成功。本机 NSGo CLI 输出版本为 v0.3.4，Go module 依赖仍为 v0.4.0，本次未调整工具链或依赖。
- `git diff --check` 通过；删除的 198 个文件全部位于 `legacy/`，没有修改 Go 源码，P0/P1/P2 功能验收状态保持不变。
- 本次只清理参考源码及文档，不替代功能清单中尚未完成的真机与发布验收。
