# AGENTS.md

> 本文件是 EcoPaste 所有 AI 编码工具的唯一入口，承载全局架构、代码、Git、依赖、数据安全、测试与协作规范。
> 平台专属规则在 [`docs/platforms/`](./docs/platforms/README.md)，各平台细节以对应文档为准；本文件只写跨平台共性，不重复平台实现细节。
> 修改任何平台代码、UI、系统 API、构建、打包或验收前，必须先完整阅读该平台规则。平台规则可补充或收紧全局规则，但不得放宽安全、Git 与架构约束；确需例外时在平台文件中写明原因。平台规则只约束该平台，不得让其他平台继承。
> 迁移文档中的历史记录只保留当时事实，不作为当前规则。不要新增 `.trellis`、`.agents`、`.claude`、`.codex` 等工具目录。

## 1. 项目与范围

- EcoPaste 2.0.0 使用 **Go + NSGo** 原生架构，支持 macOS（Apple Silicon 与 Intel）、Windows（x64 与 ARM64）和 Linux（x64 与 ARM64）。各平台状态、目录边界与限制见 [`docs/platforms/README.md`](./docs/platforms/README.md)；Linux 以 X11 为完整验收基线，Wayland 限制见 [`docs/platforms/linux.md`](./docs/platforms/linux.md)。
- 旧 Tauri/Rust/React 实现只保留在 `pre-refactor-tauri-v2` 历史分支，用于对照页面、文案、交互和旧实现；不恢复 `legacy/`、`src/`、`src-tauri/`、Cargo/Tauri 配置，也不把旧实现当作兼容要求。唯一兼容范围是已发布 1.x 数据的一次性导入，见 [`20-legacy-data-migration.md`](./docs/nsgo-migration/20-legacy-data-migration.md)。
- 功能是否完成以 [`04-feature-parity-checklist.md`](./docs/nsgo-migration/04-feature-parity-checklist.md) 为准，不以“代码看起来写完了”为准。按垂直切片推进，一次只做一个模块或一项独立功能，不做一次性大重写；重要功能取舍同步更新功能清单和迁移文档并记录原因。
- 产品目标是简洁、现代、易用、符合各平台原生体验的剪贴板管理工具，不必复刻旧版本；低频、设计不合理或成本过高的功能可主动精简，发现更合理的实现方式可直接优化，不受旧实现限制。
- 非关键决策自行调研并选择合理方案，不频繁停下确认。默认只修改工作区，**不自动提交、推送、打标签或发版**，改动留给用户审阅；只有用户明确要求推送时才执行 Git 远端操作。

## 2. Git 与 PR

### 2.1 分支与提交

- `master` 是受保护基线，禁止直接提交或推送；功能与修复从 `master` 切 `feat/<scope>`、`fix/<scope>`、`refactor/<scope>`、`docs/<scope>` 或 `chore/<scope>`。专项分支只承载对应主题，不把无关改动混入同一提交。
- 提交遵循 Conventional Commits，单行格式：`<type>(<scope>): <summary>`。`summary` 使用祈使语气并描述结果，不写 `update code`、`fix bug`、`wip`；一个独立功能、阶段或可验证修复一个提交，不把无关格式化、依赖升级或历史清理混进来。
- 提交前通过对应检查；不提交明显不可构建的状态。提交信息不写内部阶段编号、临时 TODO 或未验证承诺。

### 2.2 提交与推送授权

- 默认只改工作区，不 `git commit`、不 `git push`。用户说“提交”不等于“推送”；只有用户明确要求提交或推送时才提交。
- 用户在主项目仓库明确说“推送代码”/“推送”即视为授权：通过检查后提交当前改动；若在 `master` 则创建符合命名规范的工作分支；推送分支并用 `gh pr create` 创建指向 `master` 的 PR，无需再确认。
- 已有开放 PR 的分支：本次改动属于同一主题就直接推送更新当前 PR；属于独立主题或无关改动，则从最新 `master` 创建新分支单独提交、推送并新建 PR，原分支用 `--force-with-lease` 恢复为不包含本次改动的提交。
- 不推送 `master`、不打 tag、不触发 release，除非用户明确要求。修改次数或“看起来没问题”不构成提交/推送授权；用户一次性的提交/推送要求只覆盖其明确范围，不扩展到后续无关改动。

### 2.3 PR 规范

- 按 [`.github/PULL_REQUEST_TEMPLATE.md`](./.github/PULL_REQUEST_TEMPLATE.md) 填写完整内容并删除不适用的小节/占位内容；PR 标题遵循 Conventional Commits。改动概述、动机、具体变更、变更类型、涉及平台、测试与验证、审查重点与风险都要如实填写。
- 测试说明必须真实：列出平台、系统版本与架构、执行过的命令与结果、手工验证路径及未验证项；不得把未运行的检查写成通过。新增功能和 Bug 修复补充对应测试，无法补充时说明原因。
- 涉及 UI 或布局调整必须附修改后截图；交互或动态效果尽量附 GIF/视频；Bug 修复尽量附修复前后对比。非 UI 改动在测试说明中给出结果即可。
- Issue 关联按实际解决程度选择：只有完整解决全部问题才用 `Closes #123` / `Fixes #123` / `Resolves #123`，部分解决或仅建立引用用 `Refs #123`。创建或更新 PR 只在“关联 Issue”中填写关键词，不评论或通知 Issue 作者；只有维护者确认 PR 值得保留后明确要求回复，才按 Issue 撰写语言回复作者一次（自然简洁礼貌，不重复评论，更正时编辑原评论）并附 PR 链接。
- 新依赖、潜在风险、维护者重点关注项和后续工作写入“审查重点与风险”。

## 3. 代码与架构

- 保持代码简洁，函数和类型职责单一；优先复用已有实现，重复逻辑先提取；优先早返回，减少嵌套。注释只解释“为什么”，不保留历史残留注释、阶段号或外部行号；不做超出当前需求的抽象、兼容垫片或提前优化。
- 单个 Go 文件以 300–500 行为参考上限，超过 600 行必须拆分（生成代码、纯数据表、迁移定义除外）。按职责拆分文件，不按“少建文件”拆分。

目录边界：

```text
cmd/ecopaste/                # 入口与 wiring
internal/app/                # macOS 应用编排、窗口生命周期、服务组装
internal/ui/                 # macOS AppKit 视图、UI 状态与事件转发
internal/desktopapp/         # Windows/Linux 共享桌面装配、生命周期、服务与窗口路由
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

- 依赖方向必须单向：`cmd` → `app` → 业务模块；`native` 是叶子层，不读数据库、不写设置、不依赖 UI。`ui` 不直接访问 SQLite、文件系统或平台原生指针，通过 app service 接口访问；业务模块不依赖平台 UI 框架，平台能力由消费方定义窄接口注入。接口定义在消费方，不为“以后可能用到”的差异预建大而全抽象或空实现。
- Go 版本与依赖以 `go.mod` 为准；默认保持 `CGO_ENABLED=0`，不引入需要 CGO 的依赖，平台例外必须写入对应平台规则。错误使用 `fmt.Errorf("...: %w", err)` 包装，用户可读错误与技术上下文分开；不用 `panic` 处理可预期错误，初始化失败在入口返回错误。
- IO、数据库、网络和外部命令必须接收 `context.Context` 并尊重取消；并发任务有明确 owner 和退出路径，不启动无法停止的 goroutine；共享状态用 channel 或明确锁保护，不做并发假设。数据库写入使用单写 worker 或受控连接，不在 UI 主线程执行长事务；类型优先明确 struct、枚举常量和 `time.Time`，跨模块复用的字面量集中为常量。

### 设置页布局与帮助信息

- macOS、Windows 与 Linux 的设置页在页签划分、分组归属与顺序、行顺序、控件位置和信息层级上保持尽可能一致，以 macOS 当前实现（`internal/native/macos/settings_*.go`）为参考基准；不得随意重排已有分组，确需平台差异时在对应平台规则中写明原因并保持相同信息层级，不得把差异扩展到其他平台。
- 说明性文字统一通过标题旁或分组标题旁的问号帮助按钮展示：macOS 使用既有 `addInfoAfterText` / `addSectionCardInfo`（`NSPopover`），Windows/Linux 共享页使用 `internal/desktopui/settings_info.go` 的 `settingsInfoButton`、`settingsSection`、`settingsInfoRow`（`ui.HoverCard`）。禁止把说明文字直接铺在设置页上，也不新增 `ui.FormRow.Detail`、分组 `Footer`、行 `Below` 等内联承载方式。
- 设置行只保留标题（必要时带问号按钮）与右侧控件，保持标题优先、无装饰性前导图标的布局。帮助卡只写一句简洁的用途说明，不堆砌实现细节、运行权限或任务状态；数据目录当前路径等需要用户核对的事实信息可作为次级详情展示，但不得把帮助卡变成状态面板。
- 新增或修改设置项时，同时核对 macOS 参考实现与共享 `internal/desktopui` 布局：复用上述封装，补齐中英文文案，并更新 headless 测试，至少断言说明默认不显示、悬停或聚焦问号后可见；仅提供用途说明的帮助卡还应断言卡内没有多余状态行。仅让控件可用或只更新业务测试不视为完成。完成后主动复核布局顺序、问号帮助、应用名称指代与多语言一致性。

## 4. 平台与原生优先

- 修改平台代码、UI、原生 API、构建、打包或验收前，必须完整阅读对应平台规则：[`macos.md`](./docs/platforms/macos.md)、[`windows.md`](./docs/platforms/windows.md)、[`linux.md`](./docs/platforms/linux.md)；平台状态与新增平台流程见 [`docs/platforms/README.md`](./docs/platforms/README.md)。
- 各平台 UI 一律原生优先：使用平台官方控件与系统能力，不用 WebView、跨平台 UI 框架或 CSS 实现应用 UI；能用系统控件表达时不自定义绘制，自定义视图只用于系统控件无法满足的卡片、预览等场景。
- NSGo 负责应用结构、状态与事件编排；原生渲染与系统交互由平台层实现。跨平台复用的业务规则、数据契约和展示规则优先移到共享模块（如 `internal/presentation`、`internal/clipboard`、`internal/shortcut`、`internal/database`、`internal/sourceapp`）；平台层只保留系统事实、原生渲染与交互实现，共享模块不得依赖某个平台的 UI 框架或系统 API。

## 5. 第三方依赖与升级

- 非 UI 能力优先使用成熟、合适的开源库，不重复造轮子；引入前评估维护活跃度、License、目标平台与架构、是否需要 CGO、安全记录和体积。版本必须可复现：Go module 固定版本，NSGo 与图标依赖固定正式稳定 tag，不用 floating branch、`latest`、preview/beta 或伪版本。自研只用于没有合适库、库无法满足原生体验或桥接成本明显更低；新增非显然依赖记录原因、替代方案和移除条件。
- 框架或核心依赖升级单独提交，升级前先读官方 CHANGELOG、API 文档和源码，列出与项目直接相关的变化；新版本有更合适的官方能力时替换重复的自研实现并删除旧逻辑，避免双轨维护。采用或拒绝都要在 [`docs/nsgo-migration/`](./docs/nsgo-migration/) 写明依据（API、限制、行为差异）；升级后运行全局与对应平台检查（涉及 UI、窗口或打包时追加真实构建和回归），跑完整兼容矩阵。升级记录索引见 [`07-nsgo-upgrade-log.md`](./docs/nsgo-migration/07-nsgo-upgrade-log.md)。
- 依赖版本必须同步维护：升级前用 `git grep -n --untracked -E "<旧版本>|<新版本>"` 及 `vX.Y.Z`、`X.Y.Z+`、徽章 URL 编码形式盘点，区分当前状态与历史记录；同步 README/README.zh-CN 徽章与安装说明、CONTRIBUTING、CI workflow、平台构建配置、迁移文档中的当前版本表述等。核心依赖版本在依赖文件、本地 CLI、CI、README/CONTRIBUTING 保持一致。
- 升级 `go.mod` 中的 `github.com/nsgo-dev/nsgo` 时，必须同时把当前 shell 实际调用的 `nsgo` 可执行文件升级到同一正式版本，不能只改依赖、只更新某个副本或让 PATH 中旧版本继续生效；用 `which -a nsgo` 与 `nsgo version` 复核，其他同名副本不得残留旧版本。
- 带日期、基线 commit、历史验证命令或测量数据的段落保留当时版本，不追溯改写；若“当前”措辞会误导，加注指向升级记录而不是改写成新版本。提交前再次检索确认剩余命中均属历史记录，`git diff` 中每处版本变化都能对应依赖文件或当前状态文档；Changelog 不因依赖升级手写条目。

## 6. 数据与安全

- **版本兼容策略**：2.0.0 是新架构首个正式版本，已发布 1.x 是唯一需要兼容的历史版本；2.0.0 启动时静默执行一次 1.x 导入（触发条件、备份/归档与设置映射见 [`20-legacy-data-migration.md`](./docs/nsgo-migration/20-legacy-data-migration.md)）。除这条一次性导入路径外，2.0.0 内部开发数据、2.0.0 起格式以及其他历史格式都不迁移、不识别、不兼容；不增加旧字段别名、旧格式双解析、旧 `.ecopastebak` v1 导入、旧窗口状态读取等通用兼容层，也不为新旧格式维护双实现。旧备份、旧窗口状态、分组图标/隐藏/排序、条目与应用的 `platform` 列不在迁移范围。
- **只减不增，1.x 导入器除外**：发现历史版本兼容、旧数据迁移、向后兼容逻辑、废弃 API 适配或仅为旧格式存在的判断时，直接删除相关代码、测试、注释和文档，不保留“标记 deprecated 但继续维护”的中间状态。禁止旧字段别名/双 json tag、旧枚举或路径映射、旧路径探测、旧格式双解析、按旧 `user_version` 或版本号放宽校验、新旧两套实现，以及没有当前调用方的兼容包装 API；`internal/*/legacy*` 与 `internal/app/legacy_migration.go` 只承载一次性 1.x 导入及对应测试，不得被日常读写路径调用；删除前确认调用方已按当前契约实现。
- **单一当前格式**：SQLite schema、`settings.json`、`.ecopastebak`、数据目录锚点和窗口状态只维护当前定义。2.0.0 发布前直接维护初始 schema，不新增 migration；正式发布后不回改已发布 migration，需要时新增 migration。空库/首次运行直接创建完整结构，不在启动时补表、补列、补索引或替换触发器；1.x 导入器只读旧库并构建全新 v2 库，不原地修改旧库。2.0.0 初始契约包括 SQLite schema/索引/FTS5 trigram 与触发器、`settings.json` camelCase 字段/默认值/patch-merge 语义、`content_hash = blake3("<kind>:<content>")`、`resources/clipboard-images/{origin,thumbnails}` 分片路径、`updated_at` 仅表示内容最近一次被复用（备注/收藏/置顶/分组更新不得刷新）、`.ecopastebak` 明文 ZIP 与加密容器、打包身份/文件关联/平台数据根由平台规则定义。
- **测试与自查**：当前格式只验证创建、读写、拒绝非法输入和往返一致性；旧版只保留 1.x 夹具验证一次性导入，不写其他历史版本兼容测试。提交前搜索 `legacy`、`compat`、`backward`、`deprecated`、`oldVersion`、`old*`、`v1`、`migration`、`version ==`，确认旧格式逻辑只存在于一次性 1.x 导入器、测试和迁移文档。
- **变更规则**：改 schema 时同步检查所有 `SELECT`、`INSERT`、`UPDATE`、`bind` 和测试结构体。修改 2.0.0 起的已发布数据契约时，按影响确定迁移、回滚和备份策略；不确定时先只读检测，不直接写。设置写入使用临时文件 + rename 原子替换，数据库写入使用事务；平台不支持该替换方式时由平台规则给出等价可靠性方案。
- **安全**：禁止在日志、崩溃报告、测试快照中记录完整剪贴板内容、密码、token、私钥；敏感内容识别与脱敏逻辑必须可测试，默认不采集私钥/密码类内容。备份密码、更新签名私钥、签名证书不得进入仓库或 CI 日志，开发版必须使用独立应用标识和独立数据目录，禁止读写正式用户数据，具体标识与数据根见平台规则。数据测试使用临时数据或 2.0.0 起的测试副本，不直接操作生产目录。

## 7. 测试与验收

- Go 变更至少运行 `gofmt -l $(git ls-files --cached --others --exclude-standard '*.go')`、`go vet ./...`、`go test ./...`；涉及并发、剪贴板监听或数据库 worker 时追加 `go test -race ./...`。平台构建、窗口、打包与验收按对应平台规则的“构建、测试与手工验收/验证”章节执行；跨平台任务定义在 [`Taskfile.yml`](./Taskfile.yml)（Task v3.55.0），`task --list` 查看全部任务。
- 提交前可运行 `task verify`（changelog + fmt + vet + test）；涉及并发、监听或数据库补跑 `task race`；涉及视图、窗口或打包补跑 `task check` 与 `task build-dev`。自动检查不能替代目标平台真机验收，不把“编译通过”当作功能完成；未在真机验证的路径在 PR/汇报中明确说明。
- 任务完成后汇报：做了什么、验证了什么、哪些未验证、下一步是什么；迁移项同步更新 parity 清单并记录验证方式。发现与当前任务无关的 bug 不顺手修，在汇报中说明。

## 8. 文档与决策

- 迁移相关事实、隐藏耦合、行为差异和临时方案写在 [`docs/nsgo-migration/`](./docs/nsgo-migration/)（计划见 [`03-migration-plan.md`](./docs/nsgo-migration/03-migration-plan.md)，风险见 [`05-risk-register.md`](./docs/nsgo-migration/05-risk-register.md)）；新的架构取舍、依赖选择、桥接方案记录为 ADR 或迁移文档小节，不只留在聊天记录里。功能完成情况更新 [`04-feature-parity-checklist.md`](./docs/nsgo-migration/04-feature-parity-checklist.md)。
- 文档中的路径、命令、行为必须基于真实代码，不凭空设计。旧栈只作参考，查历史实现用 `pre-refactor-tauri-v2`；旧栈已删除不代表 parity 或发布验收通过，未完成项按清单继续跟踪。
- 外部参考：NSGo <https://github.com/nsgo-dev/nsgo>；Go <https://go.dev/doc/>；平台官方 API 与设计指南见各平台规则。
- 规范只维护本文件与 `docs/platforms/`，不恢复已移除的工具目录；重复或平台专属细节优先归入平台规则或对应文档，本文件只保留跨模块约束和引用。

## 9. 双语 Changelog 与 Release Notes

Changelog 面向最终用户，只记录对用户有实际意义的重要功能、新增能力和重大改进：

- 只写用户能感知到的最终变化（新增能力、体验/性能/兼容性改善），不按 commit/PR 逐条罗列，不写内部函数名/类型名/模块名、实现机制、测试环境或验收步骤。同一用户可见功能仅写一条，后续打磨/重构/修复归并到该条目；普通 Bug 修复、内部重构、UI 微调、代码优化及纯 `docs`/`chore`/`test` 不写条目，仅崩溃、数据丢失、安全或兼容性等显著影响才合并为面向用户的说明。新增平台支持只写一条总说明，补齐该平台体验的内部修复不另列问题修复。
- 章节顺序固定为 `✨ Features`、`🐛 Bug Fixes`、`⚡️ Performance`、`⏪ Reverts`、`⚠️ Upgrade Notice`；中文使用既有映射（`✨ 新功能`、`🐛 问题修复`、`⚡️ 性能优化`、`⏪ 回退`、`⚠️ 升级说明`）。条目不使用 Conventional Commits 前缀（如 `feat(clipboard):`），署名只标注代表性来源，不按提交拆条。

**PR 阶段只写片段，不直接改 Changelog：**

- 包含用户可见重要变更的 PR，在 `changelog.d/` 新增一个双语片段（文件名使用简洁的主题短名，小写 kebab-case，如 `windows-panel-dpi.md`；不需要也不要求填写 PR 编号，已有带编号前缀的片段保持原样），格式、字段和示例见 [`changelog.d/README.md`](./changelog.d/README.md)。`type` 只能是 `feature`、`fix`、`perf`、`revert`、`upgrade`，分别对应上述章节；正文必须同时有 `EN:` 与 `ZH:` 描述，直接写用户可感知结果，不以列表符号或 Conventional 前缀开头，不写署名、PR/Commit 链接；多行描述以单空格拼接，中英文 Markdown 链接必须一致。条目必须来自实际存在的 Git 提交或 PR，英文概括最终用户可见结果，中文做对应翻译；Changelog 自身的提交不单独写入。
- 可选 front matter `commit: <40 位小写 SHA>` 指定署名与排序使用的主分支 Commit，用于迁移已有条目、复用旧改动或 cherry-pick；默认使用片段首次进入当前分支历史的 Commit。同一未发布功能的后续调整直接修改已有片段，不新增第二条；片段尚未进入默认分支时先 cherry-pick 到当前分支再改。
- PR 不直接编辑 `CHANGELOG.md` / `CHANGELOG.zh-CN.md`；普通 PR 修改 Changelog 会被 [`.github/workflows/changelog.yml`](./.github/workflows/changelog.yml) 拒绝，维护者确认的发布折叠或迁移 PR 可添加 `changelog-rollup` 标签放行。新增/修改片段后运行 `task changelog`。

**发布时折叠生成正式 Changelog：**

- 两份 Changelog 只保存已发布版本，不设 `Unreleased` 占位段落；下一版本号确定前不写死版本号。已发布版本标题统一为 `## [<version>](<release-url>) (YYYY-MM-DD)`，中英文日期一致；版本折叠后不再改动该版本段落。2.0.0 之前的版本记录保留在 `pre-refactor-tauri-v2` 分支，不在当前分支补写或改写；本节规范适用于所有分支，平台规则不得放宽，开发分支从 `master` 同步本文件。
- 发布维护者运行 `task changelog-release -- <version> [--date YYYY-MM-DD] [--dry-run]`：校验当前 Changelog 与全部片段，按 `type` 分章节，章节内按引入 Commit 时间升序（同时间按文件名）排列；对每个非 `⚠️ Upgrade Notice` 片段解析 Commit（或 `commit:` 覆盖值），要求其已在当前分支历史中，再调用 `scripts/changelog-attribution.sh` 根据该 Commit 关联的 GitHub PR/Commit 元数据自动解析贡献者、PR 编号与 Commit 署名（缺失项按现有规则省略，但保留有效 Commit 链接）；`⚠️ Upgrade Notice` 不署名。随后在最新已发布版本前插入新版本段落、写入两份 Changelog 并删除已消费片段。`--dry-run` 只打印中英文预览，不改文件；`--date` 省略时使用当天日期。
- 发布前确认待发布 PR 均已合并且无遗漏片段，审阅折叠后的 diff 与自动生成的署名；不得手写猜测署名或用分支提交填充。作者、PR 与 Commit 署名格式为 `描述 - by @username in https://github.com/ayangweb/EcoPaste/pull/PR ([短哈希](https://github.com/ayangweb/EcoPaste/commit/<完整哈希>))`（GitHub 自动识别 @用户名与裸 PR URL，短哈希为完整哈希至少 5 位前缀）。
- 校验命令 `task changelog` 覆盖两份 Changelog 的版本顺序、标题与日期、章节/条目数量与类型、禁止 Conventional 前缀、署名格式与链接一致性，以及 `changelog.d/` 全部片段；只允许中英文翻译不同，版本、提交链接和条目结构必须一致。`task changelog-release` 写入前会再校验生成结果；CI 运行校验与 `go test ./scripts/changelog`。
- 发布说明由 [`scripts/release-notes.sh`](./scripts/release-notes.sh) 从两份 Changelog 的对应版本段落生成，不手写、不另建 `docs/releases/*.md`，不得增删、改写或总结条目，Release Notes 必须与对应版本 Changelog 完全一致；生成前必须先折叠片段，脚本会拒绝缺少目标版本段落的 Changelog。GitHub Release 使用 `--mode github --assets-dir cmd/ecopaste/build/releases`（英文 Changelog → 英文下载区 → `<hr>` → 中文 Changelog → 中文下载区），appcast 使用 `--mode appcast`（只输出双语 Changelog，不含下载区）。发布工作流在打 tag 后调用脚本；下载区标题、本地化表头、macOS `macOS 13+` + Homebrew 徽标、Windows `Windows 10+` + Scoop 徽标、Linux 三行（`Linux` / `Ubuntu 24.04+` / `GTK 4.14+`）、实际构建架构和 badge 链接规则以脚本及 [`CONTRIBUTING.md`](./CONTRIBUTING.md) 发布流程为准；不得虚构安装包、架构或下载链接。完整发布步骤与 PR 检查清单见 [`CONTRIBUTING.md`](./CONTRIBUTING.md) / [`CONTRIBUTING.zh-CN.md`](./CONTRIBUTING.zh-CN.md)。

**Windows 发版后提交 Microsoft Defender 误报：**

- Windows 安装包与便携版尚未代码签名，Defender 的机器学习启发式检测（如 `Trojan:Win32/Wacatac.B!ml`）可能误报新版本。每次 Windows 版本发布完成后，AI 主动提醒并协助维护者向 Microsoft Security Intelligence 提交误报：入口 `https://www.microsoft.com/en-us/wdsi/filesubmission`，提交身份选 Software developer。
- 准备材料：4 个文件（`ecopaste-<version>-windows-{x64,arm64}-setup.exe` 与 `ecopaste-<version>-windows-{x64,arm64}.exe`，便携版与安装后的主程序为同一二进制）、各自 SHA-256（取 Release 附带的 `.sha256`）、对应 GitHub Release 链接，以及简短说明（未签名的开源安装包被 `!ml` 启发式误报）。AI 负责整理、核对并代填表单；Microsoft 账号登录与验证码由维护者本人完成。
- 提交只解除当前版本，下个版本可能复发，每个 Windows 版本都要做；若结论仍为恶意，通过提交结果中的开发者联系表单申诉。后续引入可信代码签名后重新评估该步骤。

## 10. 通用协作

- 尊重 dirty worktree；不要回滚、覆盖或清理不是本轮产生的改动。需要动到已修改文件时先读清楚，再做最小改动。
- 不提交构建产物、用户数据、日志、备份包或本地临时文件；不恢复已移除的工具目录。
- 迁移中发现的隐藏耦合、行为差异和临时方案记录到 [`05-risk-register.md`](./docs/nsgo-migration/05-risk-register.md) 或对应任务；重要功能和取舍同步更新清单与文档。