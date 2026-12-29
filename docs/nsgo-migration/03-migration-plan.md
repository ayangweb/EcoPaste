# 03 · 渐进式迁移计划

> 2026-12-18 注：本文是迁移计划的历史记录；第 8 节的 Sparkle/更新窗口安排已被 NSGo v0.7.0 内置更新器取代，现状见 [07](./07-nsgo-upgrade-log.md)、[25](./25-updater-signing-migration.md)。跨平台实施进展见 [25-cross-platform-adaptation.md](./25-cross-platform-adaptation.md)，下文“仅 macOS”范围仅代表当时计划。

> 目标：以 Go + NSGo + AppKit 实现 EcoPaste 2.0.0。旧工程仅供参考；2.0.0 是兼容性基线。
> 当前范围：macOS。Windows/Linux 不进入新架构的实现与验收。
> 下文旧代码路径均相对于 [pre-refactor-tauri-v2](https://github.com/ayangweb/EcoPaste/tree/pre-refactor-tauri-v2) 历史分支；当前工作区不再保留旧栈源码。

## 1. 执行原则

1. **按新项目交付。** 已发布的 1.x 数据由启动时一次性静默导入进入 2.0；2.0 内部开发数据和其他历史格式不迁移、不导入、不清理。详见 [20-legacy-data-migration.md](./20-legacy-data-migration.md)。
2. **单运行时目标。** 长期架构只保留 Go 进程；不采用 Rust sidecar、Rust staticlib + cgo、或 Tauri 内嵌 NSGo。
3. **历史可查阅。** 旧工程统一从上述历史分支和 git history 查阅；当前分支只维护 Go/NSGo 构建。
4. **UI 原生优先。** NSGo 负责窗口结构、状态、布局和事件编排；可见控件与系统交互优先使用 AppKit。
5. **一次只切一条主路径。** 每个阶段必须能独立运行和验证，不允许“全部写完再联调”。
6. **不提前抽象。** 只为当前 macOS 需求定义接口；未来平台适配在真正需要时再引入。

## 2. 分支与提交策略

| 项目 | 规则 |
| --- | --- |
| 基线分支 | `master` |
| 工作分支 | `refactor/nsgo-migration`，从最新 `master` 创建一次的长期集成分支 |
| 分支策略 | 所有 NSGo 迁移阶段都在此分支进行，不按 Phase 另开分支 |
| 提交粒度 | 一个阶段、一个垂直切片或一个可独立验证的修复一个提交 |
| 提交格式 | Conventional Commits 单行，如 `feat(clipboard): add native pasteboard watcher` |
| 禁止 | 直接提交 `master`、混合无关改动、提交构建产物、提交用户真实剪贴板数据 |
| 检查点 | 每个 Phase 结束时打本地 tag 或记录 commit SHA，便于回滚与对比 |
| 发版 | 旧 Tauri 流水线已归档；NSGo 从 Phase 6 建立新构建，当前不发版 |
| 合并 | parity 通过并获批后才把迁移分支合并回 `master` |

建议阶段提交：

```text
docs: add NSGo migration analysis
chore: remove ignored build artifacts
feat(app): bootstrap Go and NSGo shell
feat(clipboard): add macOS pasteboard and watcher
feat(history): port SQLite repositories and search
feat(ui): add native history list
feat(settings): port settings and preferences UI
feat(release): add Sparkle appcast packaging
```

## 3. Phase 0 · 技术基线与测试夹具

**目标**：建立可重复验证的新数据库、设置与备份夹具，记录有参考价值的旧版行为。

### 工作项

1. 固定 NSGo：
   - 模块：`github.com/nsgo-dev/nsgo`
   - 基线版本：`v0.4.0`（2026-11-28）；历史基线 commit `70cef6a4ed17f7c8428faabc9bb419ff4223745b`（2026-11-12）
   - Go 要求：`go 1.27.4`；本机验证版本 `go1.27.4 darwin/arm64`
   - `go.mod` 固定稳定 tag；升级必须单独提交并跑完整兼容矩阵。
2. 建立数据夹具（不入库）：
   - 在独立临时目录生成测试数据，不操作正式目录。
   - 至少准备：空库、1k 条、10k 条、含 FTS 特殊字符、含 1–2 字符关键词、含收藏/置顶/分组/备注、含图片/文件/HTML/RTF/敏感内容。
   - 记录每份夹具的 schema、行数、查询结果和文件清单。
3. 录制旧版行为：
   - `list_clipboard_items` 在固定筛选条件下的 JSON 输出。
   - `search` 在长/短关键词下的结果顺序。
   - `content_hash`、图片文件名、缩略图尺寸、来源应用图标映射。
   - `.ecopastebak` 明文与加密样本；加密样本只记录可解析结构和 round-trip 结果，不记录密码。
4. 建立持久化测试：
   - Go 新建数据库、重开及查询测试。
   - 备份 round-trip 测试。
   - 设置 JSON patch/merge 测试。
5. 记录旧版构建基线（仅归档保留，当前仓库不执行）：
   - 旧工程构建配置见历史分支与 git history；当前工作区不保留旧栈源码。
   - 不为了跑旧检查恢复可运行的 `package.json`、`Cargo.toml` 或 `src-tauri/`。

### 退出条件

- 可重复生成和清理测试夹具。
- 新建数据库可写入、重开和查询。
- 已记录“旧版正确输出”，后续不需要靠记忆判断 parity。

## 4. Phase 1 · Go + NSGo 应用壳

**目标**：建立可启动、可退出、可唤起的最小 macOS 应用，不写入用户数据。

### 工作项

1. 建立工程：

```text
go.mod
nsgo.yaml
cmd/ecopaste/main.go
internal/app/
internal/ui/
internal/native/macos/
```

2. 开发期隔离：
   - 独立 bundle id，例如 `com.ayangweb.eco-paste.dev`。
   - 独立数据目录，禁止读写现有 `prod/`。
   - 不上传、不覆盖旧版设置。
3. 应用壳：
   - `nsgo.Run` 启动。
   - 无边框 `NSPanel` 作为剪贴板主面板。
   - 托盘图标与最小菜单。
   - `Alt+C` 全局快捷键唤起/隐藏。
   - `NSSearchField` + 关闭按钮的最小布局。
   - `desktop.OnReopen` 与退出清理。
4. 工程边界：
   - `internal/native/macos` 不依赖数据库和设置。
   - `internal/ui` 不直接访问 SQLite/文件系统。
   - `cmd/ecopaste` 只做 wiring。

### 退出条件

- `go build ./...`、`go vet ./...`、`gofmt -l $(git ls-files --cached --others --exclude-standard '*.go')` 无输出。
- `nsgo check` 通过。
- 应用可启动、显示面板、托盘可退出。
- `Alt+C` 可稳定唤起，不抢错焦点。
- 不产生任何业务数据写入。

## 5. Phase 2 · 剪贴板垂直切片

**目标**：打通“监听 → 读取 → 识别 → 入库 → 列表 → 写回 → 粘贴”的最小闭环。

### 工作项

1. `internal/native/macos/pasteboard`：
   - `NSPasteboard.changeCount` 轮询，间隔 120ms。
   - 读取 plain text、HTML、RTF、PNG/TIFF、file URL。
   - 多表示同时存在时按固定顺序（文件 → 图片 → HTML → RTF → 纯文本）选择主类型，同时保留可写回表示。
   - 写入时使用单个 `NSPasteboardItem`，一次写入 plain + HTML/RTF 或多文件 URL。
2. `internal/clipboard`：
   - 表示选取顺序（固定）与大小上限。
   - `blake3("<kind>:<content>")` 去重。
   - 图片 PNG 直通/重编码、原图与缩略图落盘。
   - 文件路径换行拼接与 `file_types`。
   - 来源应用同步抓取；首次遇到应用时取原生图标，降采样为 128px PNG 放入 `resources/app-icons/`，按内容哈希去重，启动时清理无引用文件。
   - 来源应用规则支持多选。「不记录」优先，自动取消并禁用「复制为纯文本」和「跳过敏感内容」。向该应用粘贴、在该应用前台使用面板快捷键可独立配置。
   - 回环抑制：写回前登记所有实际写出的表示 hash（记录内容、plain fallback、HTML、RTF），2 秒 TTL。
3. `internal/database`：
   - `modernc.org/sqlite`，WAL、foreign_keys、busy timeout。
   - 在空数据库中原子初始化基线 schema，用 SQLite `user_version` 标记版本。
   - `clipboard_app_permissions` 每个应用一行，`mode` 保存规则组合，`origin` 区分系统默认和用户选择。清空规则保留用户「不限制」记录，启动时仅补齐缺少的系统默认。1.x 一次性导入仅将 `filters.excludedAppIds` 写为用户「不记录」规则。设置列表展示已配置和运行中的应用，排除 EcoPaste 自身。
4. `internal/keystroke`：
   - `CGEvent` 发送 ⌘V。
   - 粘贴前 hide 或 resign key；固定窗口粘贴后恢复 key。
   - 辅助功能权限检查与引导。
5. 最小列表：
   - 只显示最近 N 条，验证入库、排序、缩略图和来源图标。

### 必须通过的场景

| 场景 | 预期 |
| --- | --- |
| 复制纯文本 | 新增一条 `text` 记录，`search_text` 正确 |
| 复制网页富文本 | 主类型按设置选择，HTML/RTF 可写回 |
| 复制图片 | 原图与缩略图落盘，列表显示缩略图 |
| 复制多个文件 | `content` 为换行路径，`file_types` 正确 |
| 重复复制同一内容 | 不新增记录，`use_count + 1`，`updated_at` 刷新 |
| 点击历史项粘贴 | 目标 App 收到内容，不新增回环记录 |
| 暂停监听 | 复制不入库，恢复后继续 |
| 来源应用规则 | 「不记录」跳过整次采集。全局或来源应用要求跳过敏感内容时，识别命中即跳过。两项纯文本规则分别作用于从来源应用采集和从面板向前台应用粘贴，可同时启用，仅去掉 HTML/RTF 格式。图片和文件保留原表示。「禁用面板快捷键」仅阻止快捷键打开面板，仍可从托盘打开。 |
| 敏感内容 | 按设置跳过或脱敏，日志不出现原文 |

### 退出条件

- 2.0.0 空库初始化后可直接打开、查询并新增记录。
- 剪贴板格式矩阵全部通过。
- 连续复制 100 次无重复、无丢失、无回环。

## 6. Phase 3 · 历史、搜索与整理

**目标**：达到旧版历史管理能力。

### 工作项

1. 查询与分页：
   - kind/group/favorite/pinned/group filter/keyword/sort/limit/offset。
   - `list + total + has_more` 一次返回。
   - 列表不返回完整 HTML/RTF content，只返回 summary。
2. 搜索：
   - FTS5 trigram，≥3 字符走 FTS。
   - 1–2 字符走 `LIKE`，中文按字符计数。
   - 关键词转义，避免 FTS 语法错误。
   - 面板打开时始终聚焦搜索框；默认保留上次搜索词，开启“清空上次筛选”后打开面板会清空关键词并恢复完整列表。
3. 整理：
   - 收藏、置顶、备注、分组、分组布局、移动到分组。
   - 备注/收藏/置顶/分组更新不刷新 `updated_at`。
   - 删除条目时清理图片文件。
4. 清理与统计：
   - 保留时长 + 最大条数；收藏/置顶保留。
   - 启动清理、定时清理、清空记录。
   - 存储占用、缓存清理。
5. 来源应用与图标：
   - 运行中、历史来源、平台默认密码应用与已配置应用合并展示；未运行时也可解析名称与图标。
   - `NSWorkspace` 图标抽取与缓存。

### 退出条件

- 固定夹具上的查询满足当前筛选与排序规则。
- 10k 条数据下列表首屏与翻页无可感知卡顿。
- 收藏/置顶/备注/分组操作不改变复用时间。
- 清理后 DB 引用与磁盘文件一致，无孤儿图片。

## 7. Phase 4 · 原生历史 UI 与预览

**目标**：用 AppKit 实现主交互，不依赖 WebView。

### 工作项

1. `NSTableView` / `NSCollectionView`：
   - 原生虚拟化、选中态、键盘上下移动、PageUp/PageDown、Home/End；同时兼容 macOS 的 Fn+↑/↓ 翻页。
   - 文本/图片/文件卡片使用 `NSTableCellView` 或自定义 `NSView`。
   - 空状态、加载态、分组切换。
2. 搜索与筛选：
   - `NSSearchField` 实时搜索，防抖。
   - `NSSegmentedControl` 分类，`NSPopUpButton` 排序/分组。
3. 预览：
   - 原生 `NSPopover`（产品调整）：锚定所选行弹出，保持面板可操作；临时 popover 支持点击外部、Space、Esc 关闭，避免独立窗口抢焦点和多屏定位复杂度。
   - `NSImageView` 图片预览；文本/文件使用只读 `NSTextView`，支持选择复制。
   - Space 打开或关闭、Esc 返回；预览态下回车沿用历史复用路径；正文有选中文本时 `⌘C` 复制所选片段并保留富文本格式，无选中时 `⌘C`/`⌥⌘C` 等快捷键继续作用于所选行；敏感文本按设置脱敏。hover 预览暂不实现，按实际反馈再评估。

   **2026-11-29：预览定位更新修复**

   - 根因：定位只在异步预览内容回写时更新；原生选中已经改变，Popover 仍可能保留上一条的 `positioningRect`。原实现还用行索引判断是否需要重新定位，无法覆盖同一行索引下的行高、布局和可见区域变化。
   - 修复：在原生选中、滚动和表格布局链路同步更新锚点，已显示时直接设置 AppKit 的 `positioningRect`。程序化选中须等 `scrollRowToVisible:` 完成后再定位，原生选中通知避免提前隐藏尚未滚入视口的新条目。定位不依赖内容回写、延迟定时器或偏移量补偿。
   - 虚拟化：用当前所选 ID 查找索引，并通过 `rectOfRow:` 获取表格文档坐标，不持有会被复用的 cell。锚点取所选行与 `visibleRect` 的交集；部分可见时箭头对齐可见部分，完全离屏时暂隐，返回后恢复。暂隐同步关闭并保留预览会话，避免关闭动画与重新展示竞争；用户正常关闭后不会因导航重新弹出。
   - 官方依据：macOS SDK `AppKit/NSPopover.h` 的 `positioningRect` 契约要求应用在定位矩形变化时更新该属性，定位视图自身的位置和大小变化由 AppKit 跟踪。保留表格坐标系、系统侧边选择及屏幕边缘避让，不移动 Popover 根内容视图。
   - 回归：`preview_position_test.go` 使用独立原生 `NSWindow`、80 条合成数据及真实表格 delegate，覆盖预览按键路由、原生选中通知、翻页/首尾、内容未回写及重复内容、长短内容尺寸变化、滚动、可变行高/重排、未实例化 cell、分页追加、部分可见/离屏恢复和原生动画。断言真实窗口位置、`positioningRect` 以及跨可见范围导航不发生关闭/重开；另对长预览在首行/末行的原生截图进行视觉检查。测试不访问真实剪贴板历史或用户设置。
   - 验证边界：自动原生回归、Go/NSGo 检查与开发身份构建通过；用户真实历史、连续物理按键、多屏切换和完整粘贴链路仍待手工复核，不沿用此前 P-10 的定位验收结论。

   **2026-12-14：预览选中文本复制修复**

   - 根因：面板的本地 key-down monitor 在 AppKit 分发前接管预览态按键，`⌘C` 被统一映射为“复制所选条目”，预览正文的 `NSTextView` 永远收不到原生复制，选中片段无法单独复制。
   - 修复：预览正文存在用户可见选区时，`⌘C` 直接调用正文 `NSTextView` 的 `copy:`，复制所选片段及富文本格式，不再触发条目复制或关闭预览；无选区、popover 已隐藏或正在关闭时仍走列表复制。搜索框等既有复制路径不变。
   - 回归：`preview_copy_test.go` 用记录型 `NSTextView` 子类验证 `copy:` 只调用一次且预览保持打开，并覆盖无选区、隐藏 popover 时仍复制条目；测试不写系统剪贴板。

4. 右键菜单：
   - `NSMenu` 动作分组、快捷键、分组子菜单。
   - 菜单动作回到 Go 业务层，不在 UI 内写业务逻辑。
   - 按内容动态精简菜单：URL/邮件提供打开，路径/文件提供 Finder 定位，图片提供另存，避免所有条目堆同一套无关动作。
   - 文本提供“纯文本粘贴/复制为纯文本”，文件提供“粘贴为路径”；动作只在对应内容类型出现，避免菜单噪音。
   - 标准编辑菜单的复制/粘贴作用于当前历史行；`⌘C`、`⌘V`、`⌥⌘C`、`⌥⌘V` 与右键菜单动作保持一致。
   - 备注使用面板侧边的原生 `NSPopover` 内联编辑（箭头对齐目标卡片垂直中心，按屏幕空间显示在面板左侧或右侧），移除备注会归一为 NULL；非空备注遵循 `autoFavorite` 联动收藏。
5. 拖出：
   - `NSDraggingSession` + `NSPasteboardItem`。
   - 文件、图片、纯文本、HTML/RTF 多格式。
6. 交互细节：
   - 单击/双击/中键动作。
   - 悬停快捷动作：已移除（产品调整），操作由右键菜单与快捷键提供；保留行悬停高亮与“悬停备注条目显示原始内容”。
   - 备注内联编辑。
   - 固定窗口、失焦隐藏、编辑中不隐藏。
   - NSGo 的 `HideOnBlur` 无法临时暂停，改为在原生面板监听 resign-key 后回传隐藏事件；系统保存面板等 modal 操作期间暂停隐藏。
   - 图片另存使用附着在剪贴板面板上的 `NSSavePanel` sheet；备份导入导出、数据目录和音效文件选择同样以 sheet 附着到偏好设置窗口，只有没有可附着窗口时才回退 app-modal。`NSSavePanel` 与 `NSOpenPanel` 各复用一个实例，避免每次打开都重新初始化面板服务；面板关闭时先 `orderOut:` 再回调后续弹窗，避免 sheet 尚未离屏。

### 分组产品调整

- 首版保留分组的创建、重命名、删除、条目移动与筛选，不迁移 SVG 图标编辑器、隐藏分组和拖拽排序。
- 自定义分组按创建时间展示，2.0.0 不保留旧的图标、隐藏和手动排序列。
- 分组管理收进面板内的原生操作菜单，减少独立管理窗口和复杂布局；删除分组时条目保留并回到“未分组”。
- 新建分组使用锚定在分类栏「+」按钮下方的 `NSPopover` 内联输入框，输入框自动聚焦，回车提交、Esc 或点击外部取消；重命名复用同一个 `NSPopover`（锚定分组胶囊并预填当前名称），两者共用一处组件和交互；删除分组仍沿用居中模态 `NSAlert`。
- 该取舍优先保证主路径效率与 macOS 原生交互一致性；若真实使用中出现排序需求，再基于反馈增加简单上移/下移，而不恢复旧版复杂管理页。
- 顶部胶囊栏按产品调整收敛为「全部」「收藏」加用户分组：文本/图片/文件分类不再占用分类栏宽度，避免分组增多后与固定分类争抢空间；有限宽度优先留给用户自己的分组。
- 收敛后的分类统一放进筛选按钮下拉菜单，用图标+文本列出「全部、文本、图片、文件、链接、邮箱、颜色、路径」，分类只是换入口、不丢能力；收藏与分组只在顶部胶囊栏展示，不在筛选菜单重复，分组的重命名与删除改为右键分组胶囊，右键只打开菜单、不切换当前分组，左键单击才选中分组并按该分组加载列表；选中菜单分类时筛选按钮以强调色提示当前筛选，避免胶囊栏无选中项时不显示筛选状态。
- 顶部胶囊与筛选菜单是两个独立维度：胶囊选择集合（全部/收藏/自定义分组），筛选菜单选择内容类型（全部/文本/图片/文件/链接/邮箱/颜色/路径），两者叠加生效，例如「收藏 + 图片」只显示收藏中的图片；选择胶囊不会清空内容类型，选择内容类型也不会清空收藏或分组。分组胶囊与分类胶囊共用同一套选中高亮，但分组只表达集合维度，不再压掉筛选菜单的分类勾选；分组名过长时胶囊内省略显示，总宽度不足时先收紧内边距、再隐藏末尾分组胶囊，保证「全部」「收藏」始终可见。

### 提示音产品调整

- 复制、粘贴音效独立设置，默认关闭。NSGo 异步加载内置短音或导入的音频，选择和试听入口位于“交互”页。
- 复制音效跟随剪贴板变化成功入库或从面板复制成功。粘贴音效仅在 EcoPaste 成功发送 ⌘V 后触发，避免准备粘贴时写回剪贴板产生双响。见 [复制与粘贴音效](./23-clipboard-sounds.md)。

### 退出条件

- 主路径全键盘可完成：唤起 → 搜索 → 选择 → 粘贴。
- 1k/10k 条滚动稳定，无整表重绘。
- 预览不抢焦点、不闪烁、不越界。
- 菜单、拖出、备注、分组在真实 App 中可用。

## 8. Phase 5 · 设置与系统集成

**目标**：覆盖日常系统行为。

### 工作项

1. 设置：
   - Go struct 与 `settings.json` 使用 camelCase；缺省值取自当前设置模型。
   - 深度合并 patch，数组整体替换，跨字段校验。
   - `.tmp` + rename 原子写。
   - 7 个偏好 Tab 的设置项、搜索、高亮定位。
2. 引导：
   - 产品调整：macOS 首版不提供首启引导浮层、旧版导入步骤和 `internal/onboarding` 包，冷启动直接进入日常使用；1.x 数据在启动阶段静默迁移，不进入引导 UI。
   - 2.0.0 的设置模型不含 `onboarding` 及相关字段。
   - 权限缺失在粘贴动作与设置“权限”页提示，快捷键/排除应用/备份恢复分别由设置页和备份导入承担。
3. 权限：
   - 辅助功能、完全磁盘访问、通知（如使用）。
   - 权限状态检测、系统设置跳转、失败提示。
   - 辅助功能和完全磁盘访问由 `internal/app/permissions.go` 复用 NSGo v0.5.0 的公开权限服务；两项检测完成后统一发布 `PermissionState`，保留 unknown/unavailable。权限标签、诊断和文件预览共享快照，不重复实现磁盘探测。选型、Swift 桥接实验及能力边界见 [10-permission-management.md](./10-permission-management.md)。
   - `permission_observer.go` 在应用/窗口恢复焦点、系统设置往返、唤醒或会话恢复时通知 app；80ms 合并密集刷新，旧检测结果不得覆盖新轮次。非激活面板重获 key 也刷新，不仅依赖系统设置访问。应用不新增常驻权限轮询。
   - 权限变化同步更新已打开的系统设置页，并通过既有历史更新信号重载列表、清除旧预览。文件类型的单张图片仅在完全磁盘访问缓存已授权且实际可解码时读取图片，否则沿用普通文件布局/文本预览；剪贴板原生图片不受此门控影响。
   - 完全磁盘访问未授权时，单图片文件的列表结果和预览结果携带权限提示标记；UI 保留降级展示，同时复用「操作未完成」Toast 和箭头进入完全磁盘访问设置。无法获取图片路径元数据时也保留授权提示；普通文件、目录及多文件不额外提示。连续列表刷新和追加分页不重复弹出，授权恢复或重新打开面板后可再次提示；显式 Space 重试沿用同一 Toast ID 更新提示。
   - 粘贴写回前及延迟发送 `⌘V` 前使用窄的同步 `AXIsProcessTrusted` 检查，防止快照刷新前撤销权限仍发送输入。未授权沿用 `keystroke.ErrPermission` 与 Toast；`keystroke` 仍只发送事件。设置页及 Toast 的前往授权操作先做官方无提示 `PermissionStatus` 检测：`unavailable` 直接反馈不可用；仅在 `denied` 时于后台对当前 Bundle 的对应权限执行 `tccutil reset`，成功后再做系统设置跳转和 `desktop.GuidePermission`，不调用会弹出辅助功能系统提示的请求接口；已授权、未询问、未知等状态不重置，直接走设置跳转与引导。重置仅白名单服务且限制 10 秒，替换/退出取消旧任务并忽略过期回调；重置失败停止流程；启动/被动刷新不重置或请求权限。该重置保留用于旧 ad-hoc 版本首次升级、本地 ad-hoc 开发构建、证书更换或用户拒绝后清理陈旧 TCC 记录；固定自签名证书让后续正式版连续升级保留授权。
4. 系统集成：
   - 托盘菜单、应用菜单、Dock 显隐。
   - 全局快捷键录制、暂停/恢复、冲突提示。
   - 开机自启 `SMAppService`。
   - 单实例、`OnOpenFiles`、`.ecopastebak` 文件关联。
   - 数据目录切换、恢复默认与热迁移；恢复默认前保留旧默认目录的带时间戳备份。

### 权限缓存验证（2026-12-07，前序记录）

以下保留前序缓存改造记录；当前 NSGo 权限集成、真实跳转及待验收范围以 [10-permission-management.md](./10-permission-management.md) 为准。

- 通过全仓 `gofmt` 检查、`CGO_ENABLED=0 go vet ./...`、`CGO_ENABLED=0 go test ./...`、`CGO_ENABLED=1 go test -race ./...`；缓存与监听测试使用合成权限结果和真实两个通知中心，不修改系统 TCC。
- 使用项目固定的 NSGo v0.5.0 CLI 通过 `check cmd/ecopaste`、`test cmd/ecopaste`（0 个独立用例）及 `build -id com.ayangweb.eco-paste.dev -output build/dev cmd/ecopaste`，应用构建保持 `CGO_ENABLED=0`。
- 独立开发身份和临时 `ECOPASTE_HOME` 的实际界面确认权限页两项未授权，以及可解码 PNG 在未授权时保留普通文件卡片；测试实例已停止。真实系统设置授权/撤销、固定面板即时刷新及跨应用粘贴未完成本轮人工验收，继续保留验证边界。
- 同日补齐完全磁盘访问 Toast：`TestFullDiskAccessListNoticeFollowsRequirementAndVisibility` 验证首次提示、刷新/分页去重及授权/撤销与重开；预览重试及两条链路的取消/过期结果测试验证提示时机。全仓 Go/vet/race 和 NSGo check/test/独立开发构建再次通过；隔离开发实例截图确认「操作未完成」Toast、完全磁盘访问文案及授权箭头实际显示，普通文件卡片仍保留。未修改真实系统授权。

### 退出条件

- 旧 `settings.json` 可被读取、修改、写回，字段不丢失。
- 首次启动全流程可完成，权限拒绝时有可恢复路径。
- 托盘、快捷键、自启、文件关联、数据目录切换全部通过人工验收。

## 9. Phase 6 · 备份、更新、发布与诊断

**目标**：补齐数据安全与发布链路。

### 工作项

1. 备份：
   - 2.0.0 的明文 ZIP 和加密备份可独立导出及恢复；拒绝旧格式。
   - `merge` / `overwrite` 导入策略。
   - 打开文件、拖放接收、pending slot。
   - 大文件流式处理，避免整包进内存。
2. 更新：
   - Sparkle appcast + EdDSA 签名。
   - stable/beta/nightly 渠道映射。
   - 下载进度、安装、重启、跳过版本。

   实现调整：macOS 首版只用单一 stable appcast，不恢复独立更新窗口；设置、应用菜单和托盘共用检查入口，下载/安装/重启/跳过由 Sparkle 管理。beta/nightly 需要独立 appcast 与签名渠道，单独立项后再接入。
3. 其他：
   - 复制与粘贴音效、i18n（zh-CN/en-US）、日志轮转、诊断信息。
   - 缓存清理、存储占用、图片另存、Finder reveal、打开链接/邮件。
4. 发布：
   - `nsgo build` 生成 `.app` / `.dmg`。
   - 应用图标由 `cmd/ecopaste/assets/Icon.png` 生成 `AppIcon.icns`，同步用于 Dock、设置侧栏、关于窗口与 DMG。
   - Developer ID 签名、公证、Sparkle 签名。
   - GitHub Actions 维护 macOS Go/NSGo 流水线；旧流水线仅在历史分支保留。

### 退出条件

- 2.0.0 导出的明文和加密备份可导入，旧备份不触及当前数据。
- Sparkle 可从测试 appcast 完成一次真实升级。
- 签名、公证、安装、首次启动通过。

## 10. Phase 7 · Parity 验收与旧工程封存

### 工作项

1. 按 `04-feature-parity-checklist.md` 逐项验收。
2. 在干净的 2.0.0 测试目录完成首次启动、采集、导出与恢复。
3. 内部 dogfood：
   - 至少一周日常使用，覆盖复制、搜索、粘贴、分组、清理、备份、更新。
4. 发布 beta：
   - 独立下载入口，不替换 stable。
5. 完成迁移与发布验收：
   - 旧栈参考已于 2026-11-29 按用户决定从当前工作区删除，统一从 `pre-refactor-tauri-v2` 历史分支查阅。
   - 清理目录不代表以下切换门槛通过；剩余功能与发布验收继续按清单推进。
   - 按实际验收结果更新 README、CHANGELOG 和 AGENTS.md。

### 切换门槛

- `04` 中所有 P0/P1 项通过；P2 项有明确例外记录。
- 无未解决的数据丢失、回环、粘贴失败、崩溃问题。
- 2.0.0 明文与加密备份往返通过。
- 更新链路可用。
- 至少一个 beta 周期无阻断性回归。

## 11. 测试矩阵

| 层级 | 内容 | 工具/方式 |
| --- | --- | --- |
| Go 单元 | 类型识别、敏感内容、hash、设置 merge、备份 header、路径 | `go test ./...` |
| 数据集成 | 基线 schema、FTS/LIKE、分页、触发器、清理 | 固定夹具 + SQL 断言 |
| 剪贴板矩阵 | text/html/rtf/image/files、多格式并存、空内容、超大内容 | 手工 + 可自动化的 pasteboard 测试 |
| 系统集成 | 快捷键、托盘、菜单、权限、自启、文件关联、单实例 | macOS 手工验收 |
| UI | 键盘导航、滚动、预览、拖出、备注、分组、主题 | `nsgotest` + 手工验收 |
| 备份 | 明文/加密 round-trip、拒绝不支持的格式、损坏包 | Go 测试 + 样本 |
| 更新 | appcast 解析、下载、签名校验、安装 | Sparkle 测试源 |
| 性能 | 启动、10k 列表、搜索、图片预览、内存 | Instruments + 基准测试 |
| 可访问性 | VoiceOver 标签/角色、键盘焦点 | Accessibility Inspector |
| 发布 | 签名、公证、安装、升级 | 测试机 |

### 每次提交的最低门槛

```bash
gofmt -l $(git ls-files --cached --others --exclude-standard '*.go')
go vet ./...
go test ./...
```

涉及并发时追加：

```bash
go test -race ./...
```

涉及 NSGo 视图或打包时追加：

```bash
nsgo check
nsgo test
nsgo build
```

旧栈不参与自动检查；不要为了跑旧前端或 Rust 检查恢复旧工程。

## 12. 停止条件与回滚

出现以下任一情况，停止当前阶段，不继续叠加改动：

- 当前数据库出现写入失败、schema 漂移或 FTS 结果异常。
- 同一内容重复入库或粘贴产生回环记录。
- 备份在 2.0.0 内无法完成导出/导入 round-trip。
- AppKit 主线程崩溃、窗口无法恢复、权限流程卡死。
- 真实数据目录被开发版读写。

回滚方式：

1. 保留 `state/legacy-backup` 中的旧库与 `settings.legacy-*.json`，必要时把 `db-original` 恢复到数据目录。
2. 删除开发版独立数据目录，重新从夹具开始。
3. 回退到上一阶段 commit/tag。
4. 记录失败场景到 `05-risk-register.md` 和对应任务，不靠口头记忆。

## 13. 阶段完成定义

一个阶段只有同时满足以下条件才算完成：

- 代码通过该阶段要求的自动检查。
- 对应 parity 项已更新状态。
- 主路径和边界在 macOS 真机手工验证。
- 数据契约未被破坏，或已有明确 migration。
- 文档记录了新增差距、临时方案和回滚点。
- 变更已按阶段提交，提交信息准确。
