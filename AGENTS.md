# AGENTS.md

> 本文件是 EcoPaste 所有 AI 编码工具的唯一入口。
> 规则分两层：本文件承载所有平台共用的架构、代码、Git、依赖、数据安全、测试、文档与协作规范；[`docs/platforms/`](./docs/platforms/) 承载平台专属的技术选型、UI、系统 API、构建发布与验收规则。
> 修改任何平台代码前，必须先完整阅读 `docs/platforms/<platform>.md` 与 [`docs/platforms/README.md`](./docs/platforms/README.md)。平台规则可以补充或收紧本文件，但不得放宽安全、Git 与架构约束；确需例外时必须在平台规则中写明原因。
> 平台规则只能约束该平台，不得让其他平台继承无关限制。迁移文档中的历史记录只保留当时事实，不作为当前规则。不要新增 `.trellis`、`.agents`、`.claude`、`.codex` 等工具目录。

## 0. 项目现状与阶段

EcoPaste 2.0.0 是用 **Go + NSGo** 重写的新架构，旧 Tauri/Rust/React 项目仅作功能与实现参考。

- 当前支持平台：**macOS（Apple Silicon 与 Intel）**、**Windows（x64 与 ARM64）** 与 **Linux（x64 与 ARM64）**，平台规则分别见 [`docs/platforms/macos.md`](./docs/platforms/macos.md)、[`docs/platforms/windows.md`](./docs/platforms/windows.md) 与 [`docs/platforms/linux.md`](./docs/platforms/linux.md)。
- Linux 已接入真实核心功能、打包与发布链路，并于 2026-12-22 通过发版前审计、具备正式发版条件；当前在独立分支 `feat/linux-support` 的跟踪 PR 内收尾。Linux 以 X11 为完整验收基线，Wayland 支持范围与限制见 [`docs/platforms/linux.md`](./docs/platforms/linux.md)，开发与验收环境见 [`docs/nsgo-migration/26-linux-development-environment.md`](./docs/nsgo-migration/26-linux-development-environment.md)。
- 仓库不保留旧栈源码；参考旧实现查 [pre-refactor-tauri-v2](https://github.com/ayangweb/EcoPaste/tree/pre-refactor-tauri-v2)。不恢复 `legacy/`、`src/`、`src-tauri/` 或 Cargo/Tauri 配置。
- 旧行为只作参考，不构成兼容要求；2.0.0 仅对已发布 1.x 做一次性导入（见 §5）。
- 按垂直切片推进，一次只做一个模块或一项独立功能，不做一次性大重写。
- 功能是否完成以 [`04-feature-parity-checklist.md`](./docs/nsgo-migration/04-feature-parity-checklist.md) 为准，不以“代码看起来写完了”为准。

### 0.1 产品设计与功能取舍

- 不要求复刻旧版本；核心目标是简洁、现代、易用、符合目标平台原生体验的剪贴板管理工具。
- 自主判断功能的保留、删除、简化或新增，优先实际使用体验、功能实用性、操作效率和整体一致性；低频、设计不合理或实现成本过高的功能可主动精简。
- 发现更合理的实现或交互方式可主动优化，不受旧实现限制。
- 重要功能调整同步更新功能清单和迁移文档，记录调整原因。

执行要求：

- 自主规划优先级，一次只做一个模块；非关键决策自行调研并选择合理方案，不频繁停下等待确认。
- 每完成一个模块，运行对应检查（见 §6 与平台规则）。
- 确认没有明显问题后保留未提交改动，等待用户审阅；不要自动提交或推送。

## 1. Git 规范

### 1.1 分支

- `master` 是基线分支，禁止直接提交或推送。
- NSGo 迁移全程使用长期分支 `refactor/nsgo-migration`，从最新 `master` 创建一次，不按 Phase 另开分支。
- 迁移分支只承载迁移相关改动；无关功能、修复或文档走 `feat/<scope>`、`fix/<scope>`、`docs/<scope>`。
- 不把无关格式化、依赖升级或历史清理混入迁移提交。
- 迁移分支只在 parity 通过后合并/切回 `master`。

### 1.2 提交与推送授权

- 默认只修改工作区，**不执行 `git commit`，也不执行 `git push`**。
- 只有用户明确确认功能完成并要求推送时才提交并推送；用户说“提交”不代表“推送”。
- 在主项目仓库开发时，用户明确说“推送代码”或“推送”即视为提交、创建分支、推送并创建 PR 的完整授权：通过对应检查后直接提交当前改动；若当前位于 `master`，创建新的工作分支（按 `feat/<scope>`、`fix/<scope>` 或 `docs/<scope>` 命名）；将当前分支推送到 `origin` 后，使用 `gh pr create` 创建指向 `master` 的 PR，无需再次确认。
- 当前位于已有开放 PR 的分支时，不要不加判断地直接推送到当前分支：先判断本次改动是否属于该 PR 的主题。属于同一主题就直接推送更新当前 PR；属于独立主题或与当前 PR 无关，则从最新 `master` 创建新的工作分支单独提交（已提交可 cherry-pick），推送并创建新的 PR，同时把原分支重置回不包含本次改动的提交并用 `--force-with-lease` 推送，避免把无关改动混入原 PR。
- 修改次数、完成度或“看起来已经没问题”都不构成提交或推送授权。
- 不推送 `master`、不打 tag、不触发 release，除非用户明确要求。
- 用户一开始明确要求“每改完一个功能就提交/推送”时，授权只覆盖该明确范围，不扩展到后续无关改动。

### 1.3 提交信息

- 遵循 Conventional Commits，使用单行格式：`<type>(<scope>): <summary>`
- 常用 type：`feat`、`fix`、`refactor`、`docs`、`test`、`chore`、`build`、`perf`。
- summary 使用祈使语气，准确描述结果；不写 `update code`、`fix bug`、`wip` 等无意义信息。
- 一个独立功能、一个迁移阶段或一个可验证修复一个提交；不积累大量无关改动后一次性提交。
- 提交前通过对应检查；不把明显不可构建的状态提交到共享分支。
- 不在提交信息中写内部阶段编号、临时 TODO 或未验证的承诺。

示例：

```text
feat(clipboard): add native pasteboard watcher
fix(history): preserve updated_at on metadata updates
```

### 1.4 Pull Request 规范

- 创建 PR 时按 [`.github/PULL_REQUEST_TEMPLATE.md`](./.github/PULL_REQUEST_TEMPLATE.md) 的结构填写正文；无论人工还是 AI Agent，都不得只写一句话或跳过模板字段。通过 `gh pr create` 创建时用 `--template .github/PULL_REQUEST_TEMPLATE.md` 载入模板（或手动套用相同结构），并填入实际内容、删除不适用的提示与占位文字，不要把 HTML 注释或空模板原样贴进 PR 描述。
- PR 标题遵循 Conventional Commits，例如 `fix(clipboard): ...`、`feat(settings): ...`；正文如实填写改动概述、修改动机、具体变更、关联 Issue、变更类型、涉及平台、测试与验证和审查重点。不适用的小节、字段或检查项直接删除，不保留空标题、占位文字或无意义内容。
- 可视化证据：涉及 UI 或界面调整必须附修改后的截图；涉及交互逻辑或动态效果尽量附 GIF 或视频；Bug 修复尽量附修复前后对比截图。非 UI 改动在“测试与验证”中给出必要的测试结果或验证说明即可。
- 测试说明必须真实：列出测试环境（平台、系统版本与架构）、测试方式、实际执行过的命令与结果、手工验证路径及未验证项。新增功能和 Bug 修复应补充对应测试，无法补充时说明原因；不得把未运行的检查写成通过。
- 检查清单只勾选实际完成的项目；文档按 §8、Changelog 按 §9、界面文案与设置项按 `CONTRIBUTING.md` 的对应规范同步，确实无需更新时在 PR 中说明原因。
- 需要维护者重点关注的内容、潜在风险、新依赖（原因、替代方案与移除条件）及后续工作写在“审查重点与风险”中。
- Issue 关联关键词按实际解决情况选择：只有当前 PR 已完整解决某 Issue 提出的全部问题时，才使用 `Closes #123`、`Fixes #123` 或 `Resolves #123`；Issue 中仍有未解决的问题、当前 PR 只处理其中一部分，或仅需建立引用关系时，一律使用 `Refs #123`。不得为了关联 Issue 而错误地使用会关闭 Issue 的关键词；一个 PR 关联多个 Issue 时逐个判断，不要求统一关键词。
- 关联 Issue 与回复 Issue 作者是两个独立动作：创建或更新 PR 时只在 PR 描述的“关联 Issue”一节填写关键词，不向 Issue 发表评论，也不通知 Issue 作者；PR 后续调整或放弃时无需撤回回复。
- 回复 Issue 作者必须延后，并由维护者手动触发：只有维护者在 PR 经检查确认改动符合预期、值得保留后明确要求回复时才执行（例如“确认保留，回复 Issue 作者”或“回复关联 Issue”）。PR 创建、PR 描述或代码更新、推送提交、CI 通过、PR 合并或关闭，以及仅要求“关联 Issue”时都不自动触发回复；已关闭且未合并的 PR 不回复。
- 触发回复时，先核对 PR 的最终关联 Issue 和改动范围（范围有变化时先更新 PR 描述中的关联关键词），再对每个最终关联且尚未收到当前 PR 回复的 Issue 回复作者一次：感谢作者提交 Issue 和反馈问题，按最终改动如实说明该问题已由哪个 PR 处理（只处理部分内容时说明已处理范围），并附上对应的 PR 链接。回复使用该 Issue 的撰写语言，自然、简洁、礼貌，避免机械化的模板措辞；同一 PR 已回复过同一 Issue 时不重复评论，回复需要更正时直接编辑原评论。

## 2. 代码规范

### 2.1 通用要求

- 保持代码简洁，函数和类型职责单一；优先复用已有实现，重复逻辑先提取。
- 优先早返回，减少嵌套；主流程保持线性可读。
- 只写解释“为什么”的注释，不写复述代码的注释；不保留历史残留注释、阶段号或外部行号。
- 命名使用完整英文单词；Go 导出标识符按 Go 规范，包名短小且语义明确。
- 不做超出当前需求的抽象、兼容垫片或提前优化。

### 2.2 文件与模块边界

- 单个 Go 文件以 300–500 行为参考上限；超过 600 行必须拆分（生成代码、纯数据表、迁移定义除外）。
- 按职责拆分文件，不按“少建文件”拆分；不要把仓储、业务、桥接混在一个文件。

目录边界：

```text
docs/platforms/              # 各平台专属规则
docs/nsgo-migration/         # 迁移分析、计划与验收文档
cmd/ecopaste/                # 入口与 wiring
internal/app/                # macOS 应用编排、窗口生命周期、服务组装
internal/ui/                 # macOS AppKit 视图、UI 状态与事件转发
internal/desktopapp/         # Windows/Linux 共享桌面装配：生命周期、服务与窗口路由
internal/desktopui/          # Windows/Linux 共享 NSGo UI 视图
internal/presentation/       # 跨层共享的纯数据契约与展示规则
internal/clipboard/          # 采集、表示选取、写回、去重、敏感内容
internal/database/           # SQLite、migration、仓储
internal/settings/           # 设置模型、patch、持久化
internal/backup/             # .ecopastebak
internal/storage/            # 数据目录、图片/图标存储
internal/keystroke/          # 粘贴注入（平台实现）
internal/menu/               # 原生菜单构建
internal/tray/               # 托盘
internal/shortcut/           # 快捷键词汇、录制规则与注册边界
internal/update/             # 更新检查与发布接入
internal/sourceapp/          # 来源应用识别与策略
internal/i18n/               # 文案目录
internal/logging/            # 日志、脱敏与保留
internal/boundedcache/       # 有界缓存
internal/native/<platform>/  # 平台原生桥接（macos / windows / linux），叶子层
```

- 依赖方向必须单向：`cmd` → `app` → 业务模块；`native` 是叶子层，不读数据库、不写设置、不依赖 UI。
- `ui` 不直接访问 SQLite、文件系统或平台原生指针；通过 app service 接口。
- 业务模块不依赖平台 UI 框架；平台能力通过消费方定义的窄接口注入。
- 接口定义在消费方；不为“可能以后需要”的平台差异预建大而全的抽象或空实现。

### 2.3 Go 约定

- Go 版本与依赖以 `go.mod` 为准；默认保持 `CGO_ENABLED=0`，不引入需要 CGO 的依赖；平台例外必须在该平台规则中说明。
- 错误使用 `fmt.Errorf("...: %w", err)` 包装；用户可读错误与技术上下文分开。
- 不用 `panic` 处理可预期错误；初始化失败返回错误并在入口处理。
- IO、数据库、网络、外部命令必须接收 `context.Context` 并尊重取消。
- 并发任务必须有明确 owner 和退出路径；不要启动无法停止的 goroutine。
- 共享状态优先通过 channel 或明确锁保护；不要用“应该不会同时发生”作为并发假设。
- 数据库写入使用单写 worker 或受控连接；不要在 UI 主线程执行长事务。
- 类型优先使用明确 struct、枚举常量和 `time.Time`；避免无约束 `any` 和字符串魔法值。
- 跨模块复用的字面量集中为常量，不散落重复字符串。

### 2.4 旧栈代码

- 旧栈源码统一从 `pre-refactor-tauri-v2` 历史分支查阅，不在当前分支维护副本。
- 旧前端仅用于对照页面、组件、文案、样式和交互；不要恢复 WebView/Tauri 构建。
- 新功能与修复使用 Go/NSGo；数据契约以当前实现和迁移文档为准。

### 2.5 设置页布局与帮助信息

- macOS、Windows 与 Linux 三个平台的设置页在页签划分、设置项分组归属、分组顺序、行顺序、控件位置与信息层级上必须尽可能保持一致，以 macOS 当前设置页实现（`internal/native/macos/settings_*.go`）为参考基准。不得随意调整或重新排列已有分组顺序；确需平台差异时，必须在 `docs/platforms/<platform>.md` 写明原因并保持相同的信息层级，不得把平台差异扩展到其他平台。
- 设置项或分组的说明性文字统一通过标题旁或分组标题旁的问号帮助按钮展示：macOS 使用既有 `addInfoAfterText` / `addSectionCardInfo`（`NSPopover`），Windows/Linux 共享设置页使用 `internal/desktopui/settings_info.go` 的 `settingsInfoButton`、`settingsSection`、`settingsInfoRow`（`ui.HoverCard`）。禁止把说明文字直接铺在设置页面上，不新增 `ui.FormRow.Detail`、分组 `Footer`、行 `Below` 等内联说明承载方式。
- 设置行只保留标题（必要时标题旁带问号按钮）与右侧控件，保持与 macOS 一致的标题优先、无装饰性前导图标布局。帮助卡文案只说明该设置项或分组是做什么的，用简洁的一句话讲清作用，不堆砌实现细节或修饰语；运行权限、任务就绪情况等冗余状态不要写进帮助卡，也不要另起状态段落铺在页面上。数据目录当前路径等需要用户核对的事实信息仍可作为 `settingsHelp.detail` 次级说明展示，但不得借此把帮助卡变成状态面板。
- 新增或修改设置项时必须同时核对 macOS 参考实现与共享 `internal/desktopui` 布局：复用 `settingsSection`、`settingsInfoRow` 等共享封装，补齐中英文文案，并更新 headless 测试，至少断言说明默认不出现在页面上、悬停或聚焦问号按钮后可见；仅提供用途说明的帮助卡还应断言卡内只包含该说明，不附带多余状态行。仅让控件可用或只更新业务测试不视为完成。
- 新增或修改功能前，必须先核对本节与 `docs/platforms/<platform>.md` 中的平台设计规范和文案规范；完成后主动复核布局顺序、问号帮助、应用名称指代与多语言一致性，发现规范未落实时同步修正代码、测试与文档。

## 3. 平台规则与原生优先

### 3.1 平台规则索引

- 平台专属规则统一放在 [`docs/platforms/`](./docs/platforms/)；索引、平台状态与新增流程见 [`docs/platforms/README.md`](./docs/platforms/README.md)。
- 当前平台：macOS（[`docs/platforms/macos.md`](./docs/platforms/macos.md)）、Windows（[`docs/platforms/windows.md`](./docs/platforms/windows.md)）与 Linux（[`docs/platforms/linux.md`](./docs/platforms/linux.md)；x64 与 ARM64，X11 为完整基线，Wayland 支持与限制见平台规则）。
- 修改平台代码、UI、原生 API、构建、打包或验收前，必须完整阅读对应平台规则。

### 3.2 原生优先（全局原则）

- 各平台 UI 一律原生优先：使用平台官方控件与系统能力，不用 WebView、跨平台 UI 框架或 CSS 实现应用 UI。
- NSGo 负责应用结构、状态与事件编排；原生渲染与系统交互由平台层实现，具体分工见平台规则。
- 能用系统控件表达时不自定义绘制；自定义视图只用于系统控件无法满足的卡片、预览等场景。
- 平台能力通过消费方定义的窄接口注入；共享业务模块不得直接依赖任何平台的 UI 框架或系统 API。
- 已有明确复用价值的业务规则和数据契约（如 `presentation`、`capture`）移出平台层；平台层只保留系统事实、原生渲染与交互实现，只有出现实际消费者时才定义接口。
- 跨平台设置页的页签、分组与行顺序、信息层级和问号帮助交互遵循 §2.5，统一以 macOS 当前实现为参考基准；平台规则只补充平台专属差异，不得放宽全局一致性要求。
- 平台规则只能约束该平台；不得把某平台限制提升为全局规则，也不得让其他平台继承无关约束。

## 4. 第三方库规范

- 非 UI 能力优先使用成熟、合适的开源库，不重复造轮子。
- 引入依赖前评估：维护活跃度与发布节奏；License 是否允许分发；目标平台与架构支持；是否需要 CGO；安全记录与传递依赖；能否被薄封装替换。
- 版本必须可复现：Go module 固定版本；NSGo 与图标等框架依赖固定正式稳定 tag，不使用 floating branch、`latest`、preview/beta 或伪版本。
- 自研只用于没有合适库、库无法满足原生体验或桥接成本明显更低；自研前先查所选框架官方文档与源码。
- 新增非显然依赖时记录原因、替代方案和移除条件。
- 框架/核心依赖升级单独提交，并跑完整兼容矩阵。

### 4.1 依赖升级与新特性评估（强制）

1. **先读官方文档与变更记录**：查阅新版本的 CHANGELOG、API 文档和源码，列出与项目直接相关的新增/变更 API 与行为差异。
2. **优先采用官方实现**：新版本提供更合适的官方能力时，替换项目中重复维护的自定义实现或冗余代码，并删除不再需要的自研逻辑，避免长期双轨维护。
3. **以实际代码为准**：只有确认官方能力在语义、时序、线程和原生体验上确实更合适时才采用；不要为了“用新特性”盲目重构。
4. **记录评估结论**：采用或拒绝都在 [`docs/nsgo-migration/`](./docs/nsgo-migration/) 写明依据（API、限制、行为差异）。
5. **升级后必须验证**：运行 §6 全局检查与对应平台检查；涉及 UI、窗口或打包时追加平台构建和真机回归。

### 4.2 依赖升级的文档同步（强制）

依赖升级不能只改 `go.mod` / `go.sum`。版本号散落在面向用户的说明、CI、徽章和迁移文档中，遗漏会造成文档与代码不一致。升级前先盘点、升级后逐项回写：

1. **先盘点旧版本**：执行 `git grep -n --untracked -E "<旧版本号>|<新版本号>"`，同时检索 `vX.Y.Z`、`X.Y.Z+` 和徽章的 URL 编码形式；记录全部命中，区分“当前状态”与“历史记录”。
2. **同步当前状态位置**：`README.md` / `README.zh-CN.md` 的徽章、环境要求与安装命令；`CONTRIBUTING*.md` 的工具链与安装命令；`.github/workflows/*.yml`；平台构建配置；依赖升级记录；迁移文档索引与各模块“当前版本”表述；其他安装、构建和发布说明。平台相关文件清单由平台规则补充。
3. **核心依赖版本四处一致**：依赖文件、本地 CLI、CI、README/CONTRIBUTING；Go 指令、徽章与最低 Go 版本同步。
4. **本地 `nsgo` CLI 与模块版本强制同步**：升级 `go.mod` 中的 `github.com/nsgo-dev/nsgo` 时，必须同时把当前 shell 实际调用的 `nsgo` 可执行文件升级到同一正式版本；不能只改依赖、只更新某一个副本，或让 PATH 中先命中的旧版本继续生效。升级后用 `which -a nsgo` 与 `nsgo version` 复核：PATH 中优先命中的必须是新版本，其他同名副本（如 `~/.local/bin/nsgo`）不得残留旧版本，`nsgo version` 必须与 `go.mod` 和升级记录一致。
5. **历史记录不追溯改写**：带日期、基线 commit、历史验证命令或测量数据的段落保留当时版本；若“当前”措辞会误导，加注指向升级记录，而不是改写成新版本。
6. **提交前复核**：再次执行同一检索，剩余命中必须全部属于历史记录；`git diff` 中每处版本变化都要能对应依赖文件或当前状态文档；`CHANGELOG` 不因依赖升级手写条目。

## 5. 数据与安全

### 5.1 版本兼容策略

- **2.0.0 是新架构的首个正式版本，已发布的 1.x 是唯一需要兼容的历史版本。** 2.0.0 启动时对 1.x 数据执行一次静默导入，用户无需操作；触发条件、备份/归档与设置映射见 [`20-legacy-data-migration.md`](./docs/nsgo-migration/20-legacy-data-migration.md)。
- 除这条一次性 1.x 导入路径外，2.0.0 内部开发数据和 1.x 之外的其他历史格式都不迁移、不识别、不兼容。2.0.0 及以后已发布版本的 SQLite schema 变更统一通过 §5.2 的嵌入式 SQL 迁移文件前向升级；不得增加旧字段别名、旧格式双解析、旧 `.ecopastebak` v1 导入、旧窗口状态读取等通用兼容层。
- 旧备份、旧窗口状态、分组图标/隐藏/排序、条目与应用的 `platform` 列不在迁移范围。导入代码是独立的启动边界，待 1.x 升级窗口结束后删除，不作为长期兼容承诺。
- 2.0.0 发布后，仅对 2.0.0 及以后版本按实际影响评估配置、数据和功能兼容性；SQLite schema 变更使用 §5.2 迁移文件，其他已发布数据契约必要时提供迁移、恢复和验证方案。

数据版本规则：

1. **单一当前数据库链。** SQLite schema 只由 `internal/database/migrations/` 的基线迁移与顺序增量迁移维护；空库按顺序执行完整迁移链，已发布 2.x 库登记 baseline 后执行待应用迁移，不在 Go 代码里写 `switch user_version` 或临时补表、补列、补索引、替换触发器。`settings.json`、`.ecopastebak`、数据目录锚点和窗口状态只维护当前定义，空库/首次运行直接创建完整结构。1.x 导入器只读取旧库并构建全新的当前 schema 库，不原地修改旧库。
2. **无历史分支。** 除迁移 runner 对已发布 baseline 的登记外，不按旧 `user_version` 放宽校验；不保留 `migrationV*`、旧快照版本接受、旧备份设置补丁转换等通用分支。`internal/*/legacy*` 只承载上述一次性 1.x 导入及其测试，不得扩展成其他旧格式入口。
3. **无兼容兜底。** 不为缺失的旧字段填默认值、不为旧枚举值做映射、不为旧文件位置/命名做探测、不保留已废弃 API 的适配或双实现；1.x 设置映射必须集中在导入器内。`settings.json` 缺少当前字段时按当前默认值解码属于 patch/merge 契约，与读取旧字段无关。
4. **测试范围。** 当前格式只验证创建、读写、拒绝非法输入和往返一致性；数据库迁移链验证空库执行、已发布 baseline 升级、重复启动幂等、失败回滚、校验和与未知版本拒绝；旧版只保留 1.x schema/设置夹具，验证一次性导入，不写 1.x 之外其他历史格式的兼容测试。
5. **提交前自查。** 搜索 `legacy`、`compat`、`backward`、`deprecated`、`oldVersion`、`old*`、`v1`、`migration`、`version ==` 等关键词，确认新增代码中的旧格式逻辑只存在于一次性 1.x 导入器、数据库迁移链及对应测试和迁移文档。

2.0.0 初始契约（全局部分）：

- SQLite schema、索引、FTS5 trigram 表和触发器；
- `settings.json` 的 camelCase 字段、默认值和 patch/merge 语义；
- 数据根 `<app_local_data>/<dev|prod>`、`storage.json` 锚点、自定义目录；
- `content_hash`：`blake3("<kind>:<content>")`；
- 图片文件名与 `resources/clipboard-images/{origin,thumbnails}` 分片路径；
- `updated_at`：表示内容最近一次被复用；备注、收藏、置顶、分组更新不得刷新；
- `.ecopastebak` 明文 ZIP 与加密容器格式；
- 打包身份、文件关联与平台数据根的具体值由平台规则定义。

#### 5.1.1 兼容性代码的处理

- **只减不增，1.x 导入器与数据库前向迁移链除外。** 发现历史版本兼容、旧数据迁移、向后兼容逻辑、废弃 API 适配或仅为旧格式存在的冗余判断时，直接删除相关代码、测试、注释和文档；不保留“标记 deprecated 但继续维护”的中间状态。1.x 导入器必须保持独立、一次性、可删除；已发布 schema 的前向迁移只保留在 `internal/database/migrations/` 迁移链中。
- **禁止模式。** 旧字段别名或双 json tag、旧枚举值映射、旧路径/文件名探测、旧格式双解析、按旧 `user_version` 或版本号放宽校验、新旧两套实现、仅为旧数据存在的夹具与测试，以及没有当前调用方的兼容包装 API。`internal/database/legacy.go`、`internal/settings/legacy.go` 和 `internal/app/legacy_migration.go` 中的旧格式读取只能服务于 1.x 导入，不得被日常读写路径调用。
- **删除不破坏当前功能。** 删除前确认调用方已使用当前契约；若调用方仍依赖旧行为，按当前契约重写调用方，而不是恢复兼容分支。
- **文档边界。** 历史版本沿革只写在 `docs/nsgo-migration/`；运行代码注释、README、CHANGELOG 不保留“兼容旧版”的开发要求或未发布版本的适配说明。

### 5.2 数据库迁移与变更规则

- 已发布的 2.0.0 基线为 `internal/database/migrations/0002_baseline.sql`（对应 `PRAGMA user_version = 2`）。后续每次新增或修改 SQLite schema，只新增 `internal/database/migrations/NNNN_<name>.sql`；文件名中的四位版本号必须连续递增，并与该迁移完成后的 `PRAGMA user_version` 一致。禁止直接修改 `schemaVersion` 常量、在 Go 代码里写升级分支或临时补表/补列，也禁止回改、重命名、删除已发布的迁移文件。
- 迁移文件是完整的 SQLite DDL/DML 脚本，不包含 `BEGIN`/`COMMIT`/`ROLLBACK`、`PRAGMA journal_mode` 等事务或连接级控制语句。runner 通过 `_txlock=immediate` 在一个事务内依次执行所有待应用迁移、写入 `schema_migrations`（version/name/checksum/applied_at）并更新 `PRAGMA user_version`；任一迁移失败或进程中断会整体回滚，下次启动可安全重试。
- 启动时按版本顺序校验 `schema_migrations` 中已应用迁移的文件名和 SHA-256 校验和，拒绝回改已应用迁移、未知版本或比当前程序更新的 schema。修正错误只能新增迁移；不写 down migration 或回滚分支，数据恢复依赖事务回滚和备份。
- 新增或修改 schema 时同步检查所有 `SELECT`、`INSERT`、`UPDATE`、`bind` 和测试结构体，并补充迁移链测试（新库全量执行、已发布库升级、重复启动幂等、失败原子回滚与重试、校验和不匹配和未知版本拒绝）。最新版本号由嵌入式迁移自动推导，诊断读取的 `PRAGMA user_version` 随迁移链更新。
- 修改 2.0.0 起的已发布数据契约时，按影响确定迁移、回滚和备份策略；不确定时先只读检测，不直接写。
- 设置写入使用临时文件 + rename 原子替换；数据库写入使用事务。平台不支持该替换方式时，由平台规则给出等价的可靠性方案。

### 5.3 安全

- 禁止在日志、崩溃报告、测试快照中记录完整剪贴板内容、密码、token、私钥。
- 敏感内容识别与脱敏逻辑必须可测试；默认不采集私钥/密码类内容。
- 备份密码、更新签名私钥、签名证书不得进入仓库或 CI 日志。
- 开发版必须使用独立应用标识和独立数据目录，禁止读写正式用户数据；具体标识见平台规则。
- 数据测试使用临时数据或 2.0.0 起的测试副本，不直接操作生产目录。

## 6. 测试与验收

### 6.1 自动检查

Go 变更至少运行：

```bash
gofmt -l $(git ls-files --cached --others --exclude-standard '*.go')
go vet ./...
go test ./...
```

涉及并发、剪贴板监听、数据库 worker 时追加：

```bash
go test -race ./...
```

平台构建、窗口、打包检查按平台规则执行；macOS、Windows 与 Linux 分别见 [`docs/platforms/macos.md`](./docs/platforms/macos.md)、[`docs/platforms/windows.md`](./docs/platforms/windows.md) 与 [`docs/platforms/linux.md`](./docs/platforms/linux.md) 的“构建、测试与手工验收”或“构建与验证”章节。

旧栈不参与自动检查；不要为了跑旧检查而恢复旧前端或 Tauri 工程。跨平台任务定义在 `Taskfile.yml`（Task / go-task v3.55.0），`task --list` 查看全部任务；提交前可运行 `task verify`（changelog + fmt + vet + test）。

### 6.2 手工验收

- 自动检查不能替代目标平台真机验收；各平台验收清单由平台规则维护，入口见 [`docs/platforms/macos.md`](./docs/platforms/macos.md)、[`docs/platforms/windows.md`](./docs/platforms/windows.md) 与 [`docs/platforms/linux.md`](./docs/platforms/linux.md) 的“手工验收”章节。
- Linux 的 X11/Wayland 支持矩阵与已知限制以 `docs/platforms/linux.md` 为准；不得以交叉编译通过代替 Linux 桌面手工验收。

### 6.3 完成定义

- 不把“编译通过”当作功能完成。
- 数据验收基于 2.0.0 的格式与当前功能，不要求旧版本互操作。
- 每个迁移项在 parity 清单中更新状态，并记录验证方式。
- 重要的功能取舍必须写明原因。

## 7. 迁移执行规则

- 按 [`03-migration-plan.md`](./docs/nsgo-migration/03-migration-plan.md) 的阶段推进，先数据契约，再剪贴板管线，再 UI，再发布链路；一次只做一个垂直切片。
- UI 需要对照旧实现时，查历史分支中的 `src/pages/` 与 `src/components/`，再按 parity 清单逐项验收。
- 旧栈仅在历史分支保留；新栈使用独立应用标识与数据目录（见平台规则）。本地旧栈参考已于 2026-11-29 删除，删除不代表 parity 或发布验收通过，未完成项继续按清单跟踪。
- 不为了迁移而盲目推翻已有业务逻辑；能复用规则、文案、数据结构的先复用。
- 可以提前分离通用能力并复用 NSGo 系统服务；未启动平台的具体适配、构建与验收仍单独立项。
- 迁移中发现的隐藏耦合、行为差异和临时方案，记录到 [`05-risk-register.md`](./docs/nsgo-migration/05-risk-register.md) 或对应任务。

## 8. 文档与决策

- 迁移相关事实写在 `docs/nsgo-migration/`，不要只留在聊天记录里。
- 功能完成情况更新 `04-feature-parity-checklist.md`。
- 新的架构取舍、依赖选择、桥接方案记录为 ADR 或迁移文档小节。
- 文档中的路径、命令、行为必须基于真实代码；不要凭空设计。
- 外部参考：NSGo <https://github.com/nsgo-dev/nsgo>；Go <https://go.dev/doc/>；平台官方 API 与设计指南见各平台规则。

## 9. 双语 Changelog 与 Release Notes

Changelog 面向最终用户，只说明每个版本中真正值得用户了解的变化，不是开发过程流水账。

### 9.1 编写原则与适用范围

- **面向用户，而非记录开发过程**：只记录对最终用户有实际意义的重要功能、新增能力和重大改进；条目只描述用户能感知到的最终变化（新增了什么能力、体验/性能/兼容性有什么改善），而不是项目内部做了哪些改动。判断标准：只关心使用体验的用户应能直接看懂“我能做什么了/哪里变好了”；如果需要知道提交历史或平台对齐背景才能理解，就是写法不合格。
- **按用户可见能力归并，不按提交或 PR 拆条**：一个对用户可见的功能、能力或改进只写一条（复杂功能可按用户可理解的主要方面拆成少量条目）；同一功能的实现、重构、对齐、尺寸/文案微调、边界修复、测试与文档提交都归并进该条目，不单独成条。新增平台支持只写一条总说明，发布前为补齐该平台体验所做的内部修复不进入 `Bug Fixes` / `问题修复`。例如为新增平台补齐面板尺寸、来源应用名称、设置页高度、快捷键提示与窗口焦点，都属于该平台支持的一部分，不另列多条问题修复。
- **过滤无意义的修复记录**：`Bug Fixes` / `问题修复` 只记录已发布版本中用户实际遇到并感知到的问题；普通 Bug 修复、内部重构、UI 微调、代码优化、平台对齐以及开发过程中产生并当轮解决或未发布新功能的调优修复，原则上不单独写入 Changelog。仅当修复对用户有显著影响（如崩溃、数据丢失、安全或兼容性问题）时，才合并为面向用户影响的说明，不按提交逐条罗列。
- **禁止内部流水账写法**：不得按 commit、PR 或验收轮次逐条罗列改动，不得写“对齐 macOS/Windows 的某某行为”、内部函数名/类型名/模块名、实现机制（用户需要了解的兼容性要求除外）、提交数量、测试环境或验收步骤。署名只用于追溯条目来源，不构成按提交拆条目的理由。
- **保持更新日志简洁**：只保留有必要让用户了解的更新内容，避免过度细分和堆砌修复条目；同一功能或同一问题的多个提交合并为一条说明。
- **统一所有分支的规范**：以上标准以及 §9.3 的条目格式与署名要求适用于项目的所有开发分支，不因平台或分支类型不同而改变；无论在哪个分支执行版本发布或更新 Changelog，都必须遵循本套规范。规则统一维护在 `master` 的 `AGENTS.md`，各开发分支通过新建或同步自 `master` 继承，不在分支内单独修改。平台规则不得放宽本节要求。

### 9.2 文件与版本状态

- `CHANGELOG.md` 是英文源文件，`CHANGELOG.zh-CN.md` 是简体中文镜像；两者必须逐版本、逐章节、逐条目对应。
- **PR 按需同步更新 Changelog**：只有 PR 包含符合 §9.1 的用户可见重要变更时，才必须在同一个 PR 内同时更新 `CHANGELOG.md` 与 `CHANGELOG.zh-CN.md`，在 `[Unreleased]` 标题下的对应章节补充条目并通过 `task changelog`；不得等合并后再补或拆到单独的文档 PR。同一未发布功能的后续打磨或修复直接改写已有条目或并入该条目，不追加新的问题修复条目。PR 未合并前，`[Unreleased]` 下的条目只写用户可感知的变更描述，整段不写署名，不得引用仅存在于 PR 分支的提交哈希或链接；PR 合并进 `master` 后、发布新版本前，再从 `master` 上已合并的 Commit 与对应 PR 记录补齐并核对署名。普通 Bug 修复、内部重构、UI 微调、代码优化、开发过程中的临时性问题以及纯 `docs`、`chore`、`test` 变更不写条目。
- **每次发布都必须同步检查并更新 Changelog**：每次发布新版本时，都必须先同步检查并更新 `CHANGELOG.md` 与 `CHANGELOG.zh-CN.md`，对照已合并进 `master` 的 PR 与 Commit 记录确认没有遗漏用户可见的重要变更，为每个已收录条目补齐并核对贡献者、PR 与 Commit 信息，再把 `[Unreleased]` 标题改为版本号与发布日期；提交记录只用于查漏和核对署名，不按提交数量拆条，也不把内部修复补成条目；不得跳过检查，不得把 PR 阶段暂缺的署名留到发布时仍不补，也不得带着信息不完整或未核对的条目发布。
- 待发布内容统一放在 `## [Unreleased](<compare-url>)` 标题下（例如 `compare/v2.0.0...HEAD`），中英文标题与链接保持一致，标题不附加状态；下一版本号确定前不得写死版本号。
- 已发布版本标题统一为 `## [<version>](<release-url>) (YYYY-MM-DD)`，中英文日期保持一致；发布时直接把 `Unreleased` 标题改写为版本号与发布日期，不改动条目内容。
- 2.0.0 之前的版本记录保留在 `pre-refactor-tauri-v2` 分支，不在当前分支补写或改写。
- 不再维护 `docs/releases/*.md`；发布说明与平台更新说明统一从两个 Changelog 生成。

### 9.3 条目来源与顺序

- 新条目必须来自实际存在的 Git 提交或 PR，不得凭空编造：英文使用面向用户的简洁表述概括该变更的最终结果（可改写提交标题以突出用户可感知的结果，不照搬提交标题或内部实现术语），中文做对应翻译；一个条目可概括同一用户可见变更的多个提交；署名引用的 Commit 必须是 `master` 历史中已存在的提交（PR 合并后的提交或 `master` 上的既有提交），不得引用仅存在于 PR 分支的提交，找不到可核对的主分支 Commit 时保持留空；Changelog 自身的提交不单独写入。
- 条目不使用 Conventional Commits 前缀（如 `feat(clipboard):`、`fix(clipboard):`、`docs:`）：前缀只属于提交信息，更新日志直接从用户可感知的变更写起，不得照搬提交标题。
- 署名只标注代表性来源：一个归并后的条目引用该变更的代表性 PR 与 Commit（主要实现提交或合并提交）即可，不要求覆盖同一功能的所有提交，也不得为了覆盖每个提交而拆条。
- 每条变更条目（`✨ Features`、`🐛 Bug Fixes`、`⚡️ Performance`、`⏪ Reverts` 下的列表项）最终都必须附带贡献者、PR 与 Commit 信息，统一写作：

  ```text
  描述 - by @username in https://github.com/ayangweb/EcoPaste/pull/PR ([短哈希](https://github.com/ayangweb/EcoPaste/commit/<完整哈希>))
  ```

  其中 `@username` 直接写 GitHub 用户名（GitHub 会自动识别并链接到个人主页），PR 直接写完整 URL（GitHub 会自动识别为链接），这两处不要额外用 Markdown 包裹；短哈希是完整哈希的前缀（至少 5 位）并链接到完整 Commit；中英文条目的贡献者、PR 与 Commit 署名必须完全一致。
- **PR 阶段留空，发布前必须补齐**：PR 尚未合并时，`[Unreleased]` 下的条目只写面向用户的变更描述，整段不写署名；PR 分支上的提交不会随合并进入 `master`，不得用它们填写 Commit 或 PR 链接，也不得猜测或伪造链接。PR 合并进 `master` 后、发布新版本前，所有待发布条目都必须从 `master` 上已合并的 Commit 与 PR 记录补齐并核对完整署名；找不到对应主分支 Commit 时保持留空，不要用分支提交填充。不能因为 PR 阶段没写，发布时也就不写；已发布版本中的变更条目必须带完整署名。
- 贡献者、PR 与 Commit 必须经过核实，不得根据提交内容猜测：贡献者以 Git 提交作者在 GitHub 上的账号为准（例如 `gh api repos/ayangweb/EcoPaste/commits/<sha>` 返回的 `.author.login`，必要时参考 PR 作者）；PR 以 GitHub 的提交关联为准（例如 `gh api repos/ayangweb/EcoPaste/commits/<sha>/pulls`）；PR 编号与 Commit 哈希必须实际存在。可用 `scripts/changelog-attribution.sh <commit>` 按 GitHub 元数据输出署名片段。
- 填写署名时，无法确定关联 PR 则省略 ` in https://github.com/ayangweb/EcoPaste/pull/PR` 片段，只保留 ` - by @username` 与 Commit 链接；无法确认 GitHub 账号则省略 ` - by ...` 片段，不得生成猜测或错误的 GitHub 链接；只要填写署名，就必须保留有效的 Commit 短哈希与链接（PR 未合并时整段省略，待合并后从 `master` 的 Commit 补齐）。`⚠️ Upgrade Notice` 下的说明性条目不属于变更条目，不套用该署名格式。
- 条目按 §9.1 筛选：只记录对用户有实际意义的重要功能、新增能力和重大改进；`docs`、`chore`、`test`、内部重构与普通 Bug 修复不进入 Changelog。
- 章节顺序固定为 `✨ Features`、`🐛 Bug Fixes`、`⚡️ Performance`、`⏪ Reverts`、`⚠️ Upgrade Notice`；中文标题按既有映射翻译。
- 不得新增、删除、改写或总结 Release Notes 中的条目；Release Notes 必须与对应 Changelog 版本完全一致。
- 新增版本时先改 `CHANGELOG.md`，再同步 `CHANGELOG.zh-CN.md`，最后运行校验。

### 9.4 校验

```bash
task changelog
```

校验覆盖版本顺序、标题格式与发布状态（`Unreleased` 标题不得附加状态，已发布版本必须带 `YYYY-MM-DD` 日期）、章节数量与顺序、条目数量与类型、条目不得使用 Conventional Commits 前缀、变更条目的署名格式（贡献者 GitHub 用户名、PR URL、Commit 短哈希与完整链接的一致性）、每个 Markdown 链接目标；只允许中文翻译不同，版本、提交链接和条目结构必须一致。已发布版本的变更条目必须带完整署名；`[Unreleased]` 下的待发布条目在 PR 阶段允许暂缺署名，但已填写的署名仍会校验格式及中英文一致性，发布前必须补齐，否则无法通过发布校验。校验不检查 Commit 是否位于 `master` 历史中，填写署名时需自行确认（例如 `git merge-base --is-ancestor <sha> origin/master`）；仅存在于 PR 分支的提交不得写入。

### 9.5 Release Notes 生成

- 发布说明由 `scripts/release-notes.sh` 生成，不手写、不另建发布说明文件。
- GitHub Release 使用 `--mode github --assets-dir cmd/ecopaste/build/releases`：英文 Changelog → 英文下载区 → `<hr>` → 中文 Changelog → 中文下载区。
- 下载区标题固定为 `Download based on your OS:` / `根据你的操作系统下载：`，表头随语言本地化，macOS 行固定标注 `macOS 13+` 并追加链接到 Homebrew tap（`https://github.com/ayangweb/Homebrew-EcoPaste`）的安装徽标，Windows 行标注 `Windows 10+`，Linux 行以 `<br>` 分三行标注 `Linux`、`Ubuntu 24.04+` 与 `GTK 4.14+`；每行只列实际构建出的安装包，同一 OS 的多个架构在同一行用 `<br>` 并列，不虚构未构建的架构。
- 安装包 badge 必须链接到 `https://github.com/<repo>/releases/download/v<version>/<asset>`；不得虚构不存在的安装包、架构或下载链接。
- 平台更新清单（如 macOS/Windows/Linux appcast）使用 `--mode appcast`：只输出双语 Changelog，不包含下载区，作为平台构建的更新说明输入；具体接入见平台规则。
- 发布工作流在打 tag 后调用脚本；脚本会拒绝仍处于 `[Unreleased]` 状态的版本，必须先把标题改为发布版本号与日期；本地可用 `--allow-unreleased` 生成预览。

## 10. 通用协作

- 尊重 dirty worktree；不要回滚或覆盖非本轮改动。
- 需要动到已修改文件时先读清楚，再做最小改动。
- 发现与当前任务无关的 bug，不顺手修；在最终汇报中说明。
- 不提交构建产物、用户数据、日志、备份包或本地临时文件。
- AI 规范只维护本文件与 `docs/platforms/`，不恢复已移除的工具目录。
- 任务完成后汇报：做了什么、验证了什么、哪些未验证、下一步是什么。
