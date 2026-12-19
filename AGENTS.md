# AGENTS.md

> 本文件是 EcoPaste 所有 AI 编码工具的唯一入口。
> 规则分两层：本文件承载所有平台共用的架构、代码、Git、依赖、数据安全、测试、文档与协作规范；[`docs/platforms/`](./docs/platforms/) 承载平台专属的技术选型、UI、系统 API、构建发布与验收规则。
> 修改任何平台代码前，必须先完整阅读 `docs/platforms/<platform>.md` 与 [`docs/platforms/README.md`](./docs/platforms/README.md)。平台规则可以补充或收紧本文件，但不得放宽安全、Git 与架构约束；确需例外时必须在平台规则中写明原因。
> 平台规则只能约束该平台，不得让其他平台继承无关限制。迁移文档中的历史记录只保留当时事实，不作为当前规则。不要新增 `.trellis`、`.agents`、`.claude`、`.codex` 等工具目录。

## 0. 项目现状与阶段

EcoPaste 2.0.0 是用 **Go + NSGo** 重写的新架构，旧 Tauri/Rust/React 项目仅作功能与实现参考。

- **macOS（Apple Silicon 与 Intel）** 是现有构建与验收基线，平台规则见 [`docs/platforms/macos.md`](./docs/platforms/macos.md)；macOS 现有功能和行为不得因其他平台适配而改变。
- **Windows** 在长期分支 `feat/cross-platform-adaptation` 上已完成主要功能适配，继续围绕同一个 PR 收尾发布链路与剩余真机验收，平台规则见 [`docs/platforms/windows.md`](./docs/platforms/windows.md)；**Linux** 当前只保留与 Windows 共用的 NSGo UI 壳子，平台规则见 [`docs/platforms/linux.md`](./docs/platforms/linux.md)。共享 NSGo UI 方案与迁移顺序见 [`25-cross-platform-adaptation.md`](./docs/nsgo-migration/25-cross-platform-adaptation.md)。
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
- 迁移全程使用长期分支 `refactor/nsgo-migration`（Windows/Linux 跨平台适配使用独立的长期分支 `feat/cross-platform-adaptation`），从最新 `master` 创建，不按阶段另开分支。
- 长期分支只承载各自范围的改动；无关功能、修复或文档走 `feat/<scope>`、`fix/<scope>`、`docs/<scope>`。
- 跨平台适配分支按小模块提交并推送到同一个 PR；每完成一个独立小模块并通过对应检查后即可在用户本轮明确授权范围内提交、推送。
- 不把无关格式化、依赖升级或历史清理混入迁移提交。
- 长期分支只在 parity 通过后合并/切回 `master`。

### 1.2 提交与推送授权

- 默认只修改工作区，**不执行 `git commit`，也不执行 `git push`**。
- 只有用户明确确认功能完成并要求推送时才提交并推送；用户说“提交”不代表“推送”。
- 在主项目仓库开发时，用户明确说“推送代码”或“推送”即视为提交、创建分支、推送并创建 PR 的完整授权：通过对应检查后直接提交当前改动；若当前位于 `master`，创建新的工作分支（按 `feat/<scope>`、`fix/<scope>` 或 `docs/<scope>` 命名）；将当前分支推送到 `origin` 后，使用 `gh pr create` 创建指向 `master` 的 PR（已存在则沿用并更新），无需再次确认。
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
cmd/ecopaste/                # 入口与 wiring（macOS 入口、Windows/Linux 桌面入口）
internal/app/                # macOS 应用编排、窗口生命周期、服务组装
internal/ui/                 # macOS AppKit/NSGo 视图状态、绑定与事件转发
internal/desktopapp/         # Windows/Linux 共享桌面装配：生命周期、服务注入与窗口路由
internal/desktopui/          # Windows/Linux 共享 NSGo UI 视图
internal/presentation/       # 所有平台共享的纯数据契约与展示规则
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
internal/native/<platform>/  # 平台原生桥接（macos、windows），叶子层
```

- 依赖方向必须单向：`cmd` → `app`/`desktopapp` → 业务模块；`native` 是叶子层，不读数据库、不写设置、不依赖 UI。
- `ui`/`desktopui` 不直接访问 SQLite、文件系统或平台原生指针；通过 app service 接口。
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

## 3. 平台规则与原生优先

### 3.1 平台规则索引

- 平台专属规则统一放在 [`docs/platforms/`](./docs/platforms/)；索引、平台状态与新增流程见 [`docs/platforms/README.md`](./docs/platforms/README.md)。
- 当前平台：macOS（[`docs/platforms/macos.md`](./docs/platforms/macos.md)，现有行为基线）、Windows（[`docs/platforms/windows.md`](./docs/platforms/windows.md)，已完成主要功能适配，发布链路与真机验收收尾中）、Linux（[`docs/platforms/linux.md`](./docs/platforms/linux.md)，当前只做共用 UI 壳子）。
- 修改平台代码、UI、原生 API、构建、打包或验收前，必须完整阅读对应平台规则。

### 3.2 原生优先（全局原则）

- 各平台 UI 一律原生优先：使用平台官方控件与系统能力，不用 WebView、跨平台 UI 框架或 CSS 实现应用 UI。
- NSGo 负责应用结构、状态与事件编排；原生渲染与系统交互由平台层实现，具体分工见平台规则。
- 能用系统控件表达时不自定义绘制；自定义视图只用于系统控件无法满足的卡片、预览等场景。
- 平台能力通过消费方定义的窄接口注入；共享业务模块不得直接依赖任何平台的 UI 框架或系统 API。
- 已有明确复用价值的业务规则和数据契约（如 `presentation`、`capture`）移出平台层；平台层只保留系统事实、原生渲染与交互实现，只有出现实际消费者时才定义接口。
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
- 除这条一次性 1.x 导入路径外，2.0.0 内部开发数据、2.0.0 起的格式以及 1.x 之外的其他历史格式都不迁移、不识别、不兼容。不得增加旧字段别名、旧格式双解析、旧 `.ecopastebak` v1 导入、旧窗口状态读取等通用兼容层。
- 旧备份、旧窗口状态、分组图标/隐藏/排序、条目与应用的 `platform` 列不在迁移范围。导入代码是独立的启动边界，待 1.x 升级窗口结束后删除，不作为长期兼容承诺。
- 2.0.0 发布后，仅对 2.0.0 及以后版本按实际影响评估配置、数据和功能兼容性；必要时提供迁移、恢复和验证方案。发布前不预先编写其他迁移或兼容层。

发布前必须遵守：

1. **单一当前格式。** SQLite schema、`settings.json`、`.ecopastebak`、数据目录锚点和窗口状态只维护当前定义；空库/首次运行直接创建完整结构，不在启动时补表、补列、补索引或替换触发器。1.x 导入器只读取旧库并构建全新的 v2 库，不原地修改旧库。
2. **无历史分支。** 不保留 `migrationV*`、按旧 `user_version` 放宽校验、旧快照版本接受、旧备份设置补丁转换等通用分支。`internal/*/legacy*` 只承载上述一次性 1.x 导入及其测试，不得扩展成其他旧格式入口。
3. **无兼容兜底。** 不为缺失的旧字段填默认值、不为旧枚举值做映射、不为旧文件位置/命名做探测、不保留已废弃 API 的适配或双实现；1.x 设置映射必须集中在导入器内。`settings.json` 缺少当前字段时按当前默认值解码属于 patch/merge 契约，与读取旧字段无关。
4. **测试范围。** 当前格式只验证创建、读写、拒绝非法输入和往返一致性；旧版只保留 1.x schema/设置夹具，验证一次性导入，不写其他历史版本的兼容测试。
5. **提交前自查。** 搜索 `legacy`、`compat`、`backward`、`deprecated`、`oldVersion`、`old*`、`v1`、`migration`、`version ==` 等关键词，确认新增代码中的旧格式逻辑只存在于一次性 1.x 导入器、对应测试和迁移文档。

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

- **只减不增，1.x 导入器除外。** 发现历史版本兼容、旧数据迁移、向后兼容逻辑、废弃 API 适配或仅为旧格式存在的冗余判断时，直接删除相关代码、测试、注释和文档；不保留“标记 deprecated 但继续维护”的中间状态。1.x 导入器是唯一例外，必须保持独立、一次性、可删除。
- **禁止模式。** 旧字段别名或双 json tag、旧枚举值映射、旧路径/文件名探测、旧格式双解析、按旧 `user_version` 或版本号放宽校验、新旧两套实现、仅为旧数据存在的夹具与测试，以及没有当前调用方的兼容包装 API。`internal/database/legacy.go`、`internal/settings/legacy.go` 和 `internal/app/legacy_migration.go` 中的旧格式读取只能服务于 1.x 导入，不得被日常读写路径调用。
- **删除不破坏当前功能。** 删除前确认调用方已使用当前契约；若调用方仍依赖旧行为，按当前契约重写调用方，而不是恢复兼容分支。
- **文档边界。** 历史版本沿革只写在 `docs/nsgo-migration/`；运行代码注释、README、CHANGELOG 不保留“兼容旧版”的开发要求或未发布版本的适配说明。

### 5.2 变更规则

- 2.0.0 发布前直接维护初始 schema，不新增 migration；正式发布后不回改已发布 migration，需要迁移时新增 migration。
- 改 schema 时同步检查所有 `SELECT`、`INSERT`、`UPDATE`、`bind` 和测试结构体。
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

平台构建、窗口、打包检查按对应平台规则执行：macOS 见 [`docs/platforms/macos.md`](./docs/platforms/macos.md) 的“构建与验证”章节，Windows 见 [`docs/platforms/windows.md`](./docs/platforms/windows.md) 的“构建、测试与手工验收”章节，Linux 见 [`docs/platforms/linux.md`](./docs/platforms/linux.md) 的“构建、测试与验收”章节。

旧栈不参与自动检查；不要为了跑旧检查而恢复旧前端或 Tauri 工程。跨平台任务定义在 `Taskfile.yml`（Task / go-task v3.55.0），`task --list` 查看全部任务；提交前可运行 `task verify`（changelog + fmt + vet + test）。

### 6.2 手工验收

- 自动检查不能替代目标平台真机验收；各平台验收清单由平台规则维护。
- 当前 macOS 清单见 [`docs/platforms/macos.md`](./docs/platforms/macos.md) 的“手工验收”章节，Windows 清单见 [`docs/platforms/windows.md`](./docs/platforms/windows.md) 的“构建、测试与手工验收”章节，Linux 壳子验收见 [`docs/platforms/linux.md`](./docs/platforms/linux.md) 的“构建、测试与验收”章节。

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

### 9.1 受众原则与内部迭代边界

- **Change Log 是写给最终用户看的正式更新日志，不是开发过程的流水账。** 只描述用户能够感知和理解的功能、平台支持与重要改进；不按提交逐条罗列问题修复、UI 调整、对齐微调、视觉细节或内部优化。
- **区分内部修复记录与正式更新日志。** 开发过程中的 Bug 修复、UI 调整、细节优化、重构与测试补充记录在提交信息、PR 描述及 [`docs/nsgo-migration/25-cross-platform-adaptation.md`](./docs/nsgo-migration/25-cross-platform-adaptation.md) 等开发文档中，不写入 Changelog。
- **只有具备独立用户价值的重要功能，或平台支持级别的更新，才写入 Changelog。** 同一个用户可感知的结果合并为一条简洁描述，不拆成多条开发记录。
- **Windows 跨平台适配分支在正式合并前统一以「支持 Windows 平台」为更新主题。** `feat/cross-platform-adaptation` 上无论完成多少 Bug 修复、UI 调整或细节优化，都属于 Windows 平台开发过程中的内部迭代，不逐项写入 Changelog，也不为单次修复创建 `docs(changelog): record ...` 之类的提交；`Unreleased` / `未发布` 只保留一条面向用户的简洁 Windows 平台支持汇总。只有出现具有独立用户价值的重要功能时，才在汇总之外补充一条独立的用户视角条目。
- **不得删除或覆盖其他独立 PR 的 Changelog 条目。** 合并 `master` 带入的、或单独合并的非 Windows 适配 PR 条目（按真实提交链接区分）属于独立的面向用户更新，整理 Windows 主题汇总时必须原样保留，只清理和收敛本分支内部迭代产生的记录。
- 平台完成 parity 验收并正式发布前，分支 `Unreleased` 中的汇总仅代表开发进度，不代表在 README 或已发布版本中宣称该平台已正式支持。

### 9.2 文件与版本状态

- `CHANGELOG.md` 是英文源文件，`CHANGELOG.zh-CN.md` 是简体中文镜像；两者必须逐版本、逐章节、逐条目对应。
- **PR 按用户价值同步更新 Changelog**：PR 包含具备独立用户价值的重要功能、平台支持更新或已确认的用户可见变更时，必须在同一个 PR 内更新 `CHANGELOG.md` 与 `CHANGELOG.zh-CN.md`，在 `Unreleased` / `未发布` 下的对应章节补充条目并通过 `task changelog`；不得拆到单独的文档 PR。纯 `docs`、`chore`、`test`、内部重构，以及 Windows 适配分支内的常规修复、UI 调整和细节优化不写条目。
- 版本标题统一为 `## [<version>](<url>) (<status>)`：英文状态使用 `Unreleased` 或 `YYYY-MM-DD`，中文使用 `未发布` 或同一日期。
- 2.0.0 在正式打 tag 前必须保持 `Unreleased` / `未发布`；发布时只把该版本状态改成实际日期，不改动条目内容。
- 2.0.0 之前的版本记录保留在 `pre-refactor-tauri-v2` 分支，不在当前分支补写或改写。
- 不再维护 `docs/releases/*.md`；发布说明与平台更新说明统一从两个 Changelog 生成。

### 9.3 条目来源与顺序

- 常规条目来自实际 Git 提交或 PR：英文以面向用户的简洁结果描述，中文做对应翻译，并保留短哈希及指向该提交的完整链接；PR 尚未合并时使用 PR 分支中的实际提交哈希，Changelog 自身的提交不单独写入。
- 平台级汇总条目可以概括同一主题的多个提交，不要求逐条对应单个提交或使用提交标题；可链接到跟踪 PR（如 `[#1497](https://github.com/ayangweb/EcoPaste/pull/1497)`），不得虚构提交链接。
- 只记录符合 §9.1 用户价值门槛的 `feat`、`fix`、`perf`、`revert` 等变更；`docs`、`chore`、`test`、纯内部重构，以及不构成独立用户价值的逐项修复、UI 调整与细节优化不进入 Changelog。
- 章节顺序固定为 `✨ Features`、`🐛 Bug Fixes`、`⚡️ Performance`、`⏪ Reverts`、`⚠️ Upgrade Notice`；中文标题按既有映射翻译。
- 不得新增、删除、改写或总结 Release Notes 中的条目；Release Notes 必须与对应 Changelog 版本完全一致。
- 新增版本时先改 `CHANGELOG.md`，再同步 `CHANGELOG.zh-CN.md`，最后运行校验。

### 9.4 校验

```bash
task changelog
```

校验覆盖版本顺序、发布状态、章节数量与顺序、条目数量与类型、每个 Markdown 链接目标；只允许中文翻译不同，版本、提交链接和条目结构必须一致。

### 9.5 Release Notes 生成

- 发布说明由 `scripts/release-notes.sh` 生成，不手写、不另建发布说明文件。
- GitHub Release 使用 `--mode github --assets-dir cmd/ecopaste/build/releases`：英文 Changelog → 英文下载区 → `<hr>` → 中文 Changelog → 中文下载区。
- 下载区标题固定为 `Download based on your OS:` / `根据你的操作系统下载：`，表头随语言本地化，macOS 行固定标注 `macOS 13+`；每行只列实际构建出的安装包，同一 OS 的多个架构在同一行用 `<br>` 并列，并追加链接到 Homebrew tap（`https://github.com/ayangweb/Homebrew-EcoPaste`）的安装徽标；不虚构未构建的架构。
- 安装包 badge 必须链接到 `https://github.com/<repo>/releases/download/v<version>/<asset>`；不得虚构不存在的安装包、架构或下载链接。
- 平台更新清单（如 macOS appcast）使用 `--mode appcast`：只输出双语 Changelog，不包含下载区，作为平台构建的更新说明输入；具体接入见平台规则。
- 发布工作流在打 tag 后调用脚本；脚本会拒绝仍标记为 `Unreleased` / `未发布` 的版本，必须先更新 Changelog 状态。

## 10. 通用协作

- 尊重 dirty worktree；不要回滚或覆盖非本轮改动。
- 需要动到已修改文件时先读清楚，再做最小改动。
- 发现与当前任务无关的 bug，不顺手修；在最终汇报中说明。
- 不提交构建产物、用户数据、日志、备份包或本地临时文件。
- AI 规范只维护本文件与 `docs/platforms/`，不恢复已移除的工具目录。
- 任务完成后汇报：做了什么、验证了什么、哪些未验证、下一步是什么。
