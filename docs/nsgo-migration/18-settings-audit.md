# 18 · 设置窗口配置项审计

> 审计日期：2026-12-11
> 分支：`refactor/nsgo-migration`
> 范围：设置窗口全部可见配置项，以及它们对应的 `internal/settings` 模型、`internal/app` 应用逻辑和 `internal/clipboard` 行为。

## 1. 审计口径

设置项按四个问题判断：

1. 用户是否真的需要做这个决定，还是应用可以给出合理默认值。
2. 这个决定是否影响用户已经形成的高频操作习惯。
3. 这个配置是否只是实现细节，例如日志级别、采集表示顺序。
4. 保留它带来的理解成本和维护成本，是否高于它提供的实际价值。

2.0.0 保留 1.x 配置的一次性启动映射，但映射集中在 `internal/settings/legacy.go`，不进入日常设置读写；2.0.0 内部产生的配置不做迁移。因此可以直接删除没有必要的旧入口，不需要在设置模型中保留兼容垫片。

审计前设置模型有 **34 个叶子配置项**，优化后为 **24 个叶子配置项**。其中 10 项被删除或合并，8 项在精简后按用户复核意见恢复：菜单栏图标、采集大小限制、格式优先级、悬停显示原内容、备注自动收藏、打开时滚动到顶部、打开时清空搜索内容；排序方式一直保留。

> 2026-12-14：按用户要求删除格式优先级，叶子配置项变为 **23 个**，见第 9 节。
>
> 2026-12-15：把“恢复上次筛选”和“清空搜索”合并为“清空上次筛选”，叶子配置项变为 **22 个**，见第 10 节。
>
> 2026-12-15：移除全局“复制为纯文本”设置，叶子配置项由 23 个减为 **22 个**，见第 15 节。
>
> 2026-12-26：新增“保留多种格式”设置，叶子配置项由 22 个增至 **23 个**，见第 17 节。

## 2. 优化后的完整配置清单

### 通用

| 配置 | 形式 | 默认值 | 处理 |
| --- | --- | --- | --- |
| 开机自动启动 `general.autoStart` | 开关 | 关 | 保留。系统集成能力，用户需要决定。 |
| 显示菜单栏图标 `general.trayIcon` | 开关 | 开 | 恢复。应用以菜单栏常驻方式运行，用户可能希望隐藏图标，只保留快捷键入口。 |

> 2026-12-25：快捷键从“通用”页独立为“快捷键”设置页（全局快捷键 / 窗口快捷键两区）。`shortcuts.openClipboard`（默认 `Alt+C`）与 `shortcuts.openPreference`（默认 `Alt+X`）改为带独立 `enabled` 与 `keys` 的绑定；窗口快捷键新增 `shortcuts.window.<action>` 同样逐项启用/自定义，详情见 [`04-feature-parity-checklist.md`](./04-feature-parity-checklist.md) 的 S-03 / U-03 行与 `internal/settings/shortcuts.go`。

### 外观

| 配置 | 形式 | 默认值 | 处理 |
| --- | --- | --- | --- |
| 主题 `appearance.theme` | 自动 / 浅色 / 深色 | 自动 | 保留。视觉习惯差异明确。 |
| 语言 `appearance.language` | 自动 / 简体中文 / English | 自动 | 保留。 |
| 信息密度 `display.density` | 紧凑 / 标准 / 宽松 | 标准 | 由三个数字输入合并而来，保留三档可感知的列表密度。 |

### 剪贴板

| 配置 | 形式 | 默认值 | 处理 |
| --- | --- | --- | --- |
| 保留多种格式 `capture.keepAllFormats` | 开关 | 关 | 新增（2026-12-26，Issue #1413）。剪贴板同时包含多种格式时分别保存为独立历史记录；默认关闭，保持固定优先级只保留最具体的一种，见第 17 节。 |
| 文本大小上限 `capture.maxTextMb` | 不限 / 1 MB … 32 MB 预设 | 不限 | 恢复。用户需要控制大段文本占用的历史空间。 |
| 图片大小上限 `capture.maxImageMb` | 不限 / 10 MB … 200 MB 预设 | 不限 | 恢复。图片是历史体积的主要来源，保留粗粒度上限。 |
| 排序 `content.sort` | 最近使用 / 创建时间 / 使用次数 | 最近使用 | 保留。历史列表的核心浏览方式。 |
| 保留时长 `history.retention` | 永久 / 1 小时 … 1 年 | 永久 | 保留。数据清理的主要策略。 |
| 最大记录数 `history.maxCount` | 不限 / 500 / 1,000 / 2,000 / 5,000 / 10,000 | 不限 | 保留为粗粒度预设。与保留时长是两个独立维度，暂不合并。 |

### 交互

| 配置 | 形式 | 默认值 | 处理 |
| --- | --- | --- | --- |
| 窗口位置 `window.position` | 跟随鼠标 / 屏幕居中 / 上次位置 | 跟随鼠标 | 保留。多显示器与使用姿势差异明显。 |
| 清空上次筛选 `window.clearFiltersOnOpen` | 开关 | 关 | 由“恢复上次筛选”和“清空搜索”合并而来：关闭时完整保留上次的集合、分类、分组和搜索词；开启后打开面板统一回到默认视图。 |
| 打开时滚动到顶部 `window.scrollToTopOnOpen` | 开关 | 关 | 与筛选独立，控制打开后是否回到列表顶部。 |
| 鼠标左键操作 `content.autoPaste` | 关闭 / 单击粘贴 / 双击粘贴 / 单击复制 / 双击复制 | 双击粘贴 | 保留。直接改变用户操作方式。 |
| 保存备注后自动收藏 `content.autoFavorite` | 开关 | 关 | 恢复。保存非空备注时自动收藏，清空备注不会取消收藏。 |
| 悬停显示原内容 `content.showOriginalPreview` | 开关 | 开 | 恢复。关闭后，有备注的记录在悬停时仍显示备注。 |
| 复制为纯文本 `content.copyPlain` | 开关 | 关 | 已移除（2026-12-15，见第 15 节）；复制为纯文本动作与来源应用规则保留。 |
| 复制后隐藏 `content.copyThenHideWindow` | 开关 | 关 | 保留。影响连续取用与单次取用的工作流。 |
| 复制音效 `sounds.copy` | 开关、选择、试听 | 关，预选轻触 | 剪贴板变化成功入库或从面板复制成功后播放。 |
| 粘贴音效 `sounds.paste` | 开关、选择、试听 | 关，预选水滴 | 从面板发送粘贴按键成功后播放。两项都可独立导入自定义音效，见 [复制与粘贴音效](./23-clipboard-sounds.md)。 |

### 数据

| 配置 | 形式 | 默认值 | 处理 |
| --- | --- | --- | --- |
| 敏感内容 `sensitive.handling` | 不记录 / 记录并遮盖 / 记录并显示 | 记录并遮盖 | 由两个布尔开关合并为互斥三态，消除非法组合。 |
| 删除前确认 `content.confirmDelete` | 开关 | 开 | 由三套删除行为合并而来，只保留安全确认。 |
| 存储位置与备份 | 按钮 / 弹窗 | 默认数据目录 | 保留。属于数据管理操作，不是普通偏好。 |

### 系统

权限状态、诊断信息、打开日志目录和复制诊断信息属于系统状态与排障入口，不是可调配置。日志级别入口已删除，固定使用 `error`，日志目录入口并入诊断卡片。诊断信息复制为结构化报告，包含版本、系统、权限、设置与历史统计，不包含数据目录、文件路径或剪贴板内容。

## 3. 已实施的合并、删除与内置化

| 原配置 | 处理 | 现在的行为 | 理由 |
| --- | --- | --- | --- |
| `logging.level` 日志级别 | 删除 | 固定 `error` | 开发者/诊断项；默认只记录错误，诊断信息可通过设置页复制。 |
| `feedback.copySound` 复制提示音 | 删除 | 2026-12-15 新增 `sounds.copy` 和 `sounds.paste` | 原单一提示音随设置精简删除。新设置按动作独立启用，默认静音。 |
| `preview.spaceEnabled` 空格预览 | 删除 | 空格始终预览 | 原默认即为开启；空格预览是面板的固定键盘约定。 |
| `content.deleteNormal`、`deleteFavorite`、`deletePinned` | 三个下拉合并为一个开关 | `content.confirmDelete`；收藏/置顶记录固定受保护，取消收藏/置顶后才可删除 | 三套“直接/确认/禁止”组合让删除行为难以预测，也产生大量重复 UI 和策略分支。 |
| `window.selectRangeOnOpen`、`selectCategoryOnOpen`、`selectGroupOnOpen` | 三个控件合并为一个开关 | `window.clearFiltersOnOpen`；范围、分类、分组与搜索统一保留或统一重置 | 打开面板的筛选细节组合过多，用户只需要决定“是否从默认视图开始”。滚动位置保留独立开关。 |
| `display.textMaxLines`、`display.imageMaxHeight`、`display.fileMaxCount` | 三个数字输入合并为一个下拉 | `display.density`：紧凑 (1 行/40px/2 个文件名)、标准 (3/64/3)、宽松 (5/100/4) | 三个数字互相耦合，单独调整很容易得到不协调的行高；预设密度更稳定。 |
| `sensitive.collectSecrets`、`sensitive.redactSecrets` | 两个开关合并为一个三态 | `sensitive.handling`：不记录 / 记录并遮盖 / 记录并显示 | 原布尔组合存在“不记录却要求遮盖”等无意义状态，三态直接表达互斥策略。 |

合计删除或合并 **10 个叶子配置项**，并移除分组联动、音效实现和自定义数字输入。格式优先级恢复为可排序列表，采集大小限制继续使用预设下拉，避免重新引入整套数字输入控件。

## 4. 精简后按复核意见恢复的配置

| 配置 | 恢复原因 | 当前实现 |
| --- | --- | --- |
| `general.trayIcon` | 隐藏菜单栏图标是部分用户的明确习惯；快捷键仍可打开面板和设置 | `tray_setup.go` 按设置决定是否创建图标，`settingsWiring.setTrayIcon` 在保存前应用 |
| `capture.maxTextMb`、`capture.maxImageMb` | 大小上限直接影响历史体积和采集行为，属于用户可感知的资源控制 | 两行预设下拉；`capturePolicyFor` 读取设置，默认不限（`0`） |
| `capture.order` | 同一份剪贴板内容可能同时带文件、图片、HTML、RTF 和纯文本，用户需要决定优先保留哪一种 | 恢复可排序列表与上移/下移按钮；`capturePolicyFor` 读取顺序，缺失或重复的格式由 `capture.NormalizeOrder` 补齐（2026-12-14 已全部移除，见第 9 节） |
| `content.showOriginalPreview` | 备注可能很长，部分用户希望悬停时完全不切换内容 | `PanelDisplay.ShowOriginal` 参与行高测量、行渲染和悬停状态 |
| `content.autoFavorite` | 备注与收藏联动能减少一次手动操作 | `SaveNote` 在备注非空且开关开启时调用 `MarkFavorite`；清空备注不取消收藏 |
| `window.scrollToTopOnOpen` | 打开面板时直接看到最新记录，还是保留上次滚动位置，属于可感知的浏览习惯 | `OpenBehavior` 读取设置并控制 `HistoryOpenBehavior.ScrollTop`；默认关闭 |
| `window.clearFiltersOnOpen` | 打开面板时保留上次筛选和搜索词，还是每次回到默认视图，是明确的浏览习惯差异 | 并入“打开面板时”卡片；`OpenBehavior` 返回非 `preserve` 选择，`HistoryOpenBehavior.ResetsView()` 在打开时重置集合、分类、分组与搜索；默认关闭 |

## 5. 重点取舍说明

### 删除行为：从九种组合到一种安全默认

旧模型允许普通、收藏、置顶分别选择“直接删除 / 删除前确认 / 禁止删除”。这会产生 27 种组合，其中大量组合没有实际意义，例如“普通记录禁止删除”或“收藏记录直接删除”。新模型固定为：

- 收藏和置顶记录受保护，必须先取消收藏/置顶才能删除。
- 其余记录由“删除前确认”统一控制。

代价是用户不能再为三类记录分别设定策略。考虑到 2.0.0 是首个基线，且保护收藏/置顶是更符合直觉的默认行为，这个取舍成立。

### 打开行为：从多个细节开关到三个明确选择

旧模型把滚动位置、范围、分类、分组等拆成多个独立开关，用户很难预测组合后的结果，代码还需要维护分组下拉和分类编码。2.0 起初把范围、分类、分组合并为“恢复上次筛选”，又单独保留“清空搜索”，两个开关对“筛选”的理解互相重叠，还要求用户理解它们是不同时机生效的。现在合并为一个“清空上次筛选”：关闭（默认）时重新打开面板会保留上次的集合、分类、分组和搜索词，滚动位置由“滚动到顶部”单独控制；开启后统一回到“全部”并从列表顶部开始。打开行为因此只剩三个选择：窗口位置、是否清空上次筛选、是否回到列表顶部。

### 显示密度：从三个数字到三档预设

文本行数、图片高度、文件名数量共同决定行高和排版。独立数字输入看似灵活，实际上很容易出现“文本 5 行但图片高度只有 40px”的不协调组合。密度预设把三者绑定为经过验证的组合，同时保留紧凑、标准、宽松三种可感知差异。

### 采集大小：保留配置，但不恢复数字输入

采集上限是用户能理解的资源控制，但与显示密度不同，它更适合离散的安全档位。文本提供不限及 1 MB 到 32 MB 的常用档位，图片提供不限及 10 MB 到 200 MB 的档位；默认值为不限，需要限制的用户再选择具体上限。这样既保留控制能力，也不重新引入已删除的自定义数字输入、步进按钮和无障碍辅助代码。

### 格式优先级：保留完整顺序

> 2026-12-14 已按用户要求移除该配置，相关字段、控件、文案与排序规则全部删除，见第 9 节；以下保留当时的设计理由。

同一份剪贴板内容可能同时带文件、图片、HTML、RTF 和纯文本。固定顺序会迫使用户接受一种默认，例如复制网页内容时始终保留 HTML 还是纯文本。恢复列表后，用户可以按上移/下移调整完整顺序；列表不引入拖拽，保持原生表格的选择、键盘和辅助功能行为。

## 6. 保留项与理由

- **主题、语言**：视觉与语言偏好差异明确，无法用单一默认值覆盖。
- **全局与窗口快捷键**：两个全局快捷键用于高频入口，必须允许用户避开系统或其他应用的占用；窗口快捷键同样需要按用户习惯逐项启用、禁用或自定义（2026-12-25 起），其中序号粘贴、预览、关闭、首尾跳转与翻页保持固定键位并禁用录制控件；2027-01-02 起选择上一项/下一项与上一个/下一个集合也改为可启用并自定义（支持单字母），见 [33-navigation-shortcuts.md](./33-navigation-shortcuts.md)。
- **格式优先级**：决定多表示剪贴板内容最终保留哪一种格式，影响粘贴结果和搜索文本，属于真实的内容取舍。2026-12-14 已移除，见第 9 节。
- **排序与保留时长**：历史列表的核心浏览与清理策略。
- **最大记录数**：与保留时长独立。仅靠时间无法防止高频复制在短时间内占满磁盘；保留 不限 及 500–10,000 六档。
- **窗口位置、清空上次筛选**：多显示器和不同使用姿势下差异明显；是否复用上次视图也是两种明确的浏览习惯。
- **打开时滚动到顶部**：控制打开位置，开启后不会影响其他功能，默认关闭以保留上次的滚动位置。
- **左键动作**：直接改变单击/双击的语义，是用户肌肉记忆的一部分。
- **备注自动收藏、悬停显示原内容**：备注工作流的两种真实习惯，保留开关比强制统一更合适。
- **复制为纯文本、复制后隐藏**：分别影响输出格式和取用流程，属于真实工作流差异。
- **敏感内容处理**：涉及密码、密钥等数据的留存与展示，必须让用户选择。
- **删除前确认**：数据安全相关，保留一个总开关是合理的。
- **信息密度**：列表可读性偏好，三档预设的成本很低。
- **菜单栏图标、开机启动**：系统集成偏好，保留开关。

### 暂不合并的争议项

`history.retention` 与 `history.maxCount` 没有合并。两者分别约束“时间”和“数量”，在低频用户和高频用户身上的作用不同：低频用户可能只需要时间上限，高频用户则需要数量上限防止磁盘被快速填满。强行合并成“保留最近 N 条 / N 天”的套餐会减少灵活性，也会让默认值更难解释。当前保留为同一卡片内的两个下拉，已经足够紧凑。

## 7. 日志默认行为

日志级别入口删除后，日志固定按 `error` 级别收集：

- 写入数据目录下的 `logs/ecopaste.log`，按大小轮转并压缩旧文件，过期日志自动清理。
- 同时输出到标准错误，便于开发版在终端观察。
- 使用异步有界队列，队列满时丢弃低优先级记录并写入一条 `WARN` 汇总，避免日志阻塞主流程。
- 写入前统一脱敏，密码、token、私钥等敏感片段不会进入日志。
- 崩溃日志单独写入 `ecopaste-crash-*.log`。
- 设置页“系统”页保留“打开日志目录”和“复制诊断信息”，需要排查时不需要先改日志级别。

## 8. 清理与验证

已删除的实现文件：

- `internal/native/macos/settings_number_input.go`
- `internal/native/macos/settings_number_targets.go`
- `internal/native/macos/sound.go` 及测试

已恢复的实现文件：

- `internal/native/macos/settings_capture.go` 及测试（格式优先级列表）
- `internal/native/macos/settings_list.go` 及测试（原生列表选择与上下移动）

> 以上文件已于 2026-12-14 随格式优先级设置一起删除，见第 9 节。

已同步清理：

- `Settings` 中的 `Logging`、`Preview`、`Feedback` 子结构及相关枚举；`Capture` 保留大小上限和 `order` 格式优先级，不再包含其他采集策略字段。
- 设置窗口的分组下拉、数字输入、日志级别下拉和提示音开关；格式优先级表格与上下移动按钮已恢复。
- 面板行为中的 `SpacePreview`；`ShowOriginal` 保留并接回 `PanelDisplay`；搜索清空改由打开时的视图重置处理，不再挂在 `PanelBehavior` 上。
- i18n 中不再使用的 `settings.number.*`、`settings.preserve`、`settings.all`、`settings.allGroups`、`settings.history.cleanup`、`settings.interaction.keyboard` 等键；保留键与两份 locale 文件仍由 `TestCatalogCoversEveryDeclaredKey` 做一一对应校验。

> 2026-12-14：上文 `Capture` 的 `order` 字段、格式优先级表格与上下移动按钮已随该设置删除，见第 9 节。

验证结果：

- `go build ./...` 通过。
- `go vet ./...` 通过。
- `go test ./...` 全部通过。
- 设置项测试覆盖：每个控件只发出自己的路径、加载值能正确回显、每个标量配置只属于一个页面。
- 备注自动收藏、悬停开关、采集上限写入、菜单栏图标、打开时滚动到顶部和清空上次筛选均有应用层或设置层测试覆盖。
- 格式优先级覆盖默认值、持久化、非法类型拒绝、快照不共享底层切片、采集策略按配置顺序选择表示，以及原生列表重排后的选中保持（2026-12-14 随设置移除，见第 9 节）。
- 布局沿用现有 `settingsRowHeight`、`settingsGroupGap`、`addSectionCard`、`addPopup`、`addSwitch` 常量与辅助函数，没有引入新的视觉样式。

尚未完成：真机逐页视觉截图复核。当前环境里开发版由用户手动操作，未在用户操作期间强行接管窗口；建议在方便时打开设置窗口过一遍各配置页，重点看“剪贴板”页的“大小限制”卡片与“历史记录”卡片，以及“交互”页的“打开面板时”三行卡片和五行“内容处理”卡片。

## 9. 2026-12-14 移除格式优先级

用户要求删除「格式优先级」设置及其全部代码。该配置在多表示剪贴板内容上让用户重排格式顺序，但实际使用中顺序调整频率低，还带来一整套排序控件、事件、校验与跨层词汇。

删除内容：

- 设置模型：`clipboard.capture.order` 字段、默认值、逐项校验与快照切片克隆；`settings.json` 中的旧 `order` 键在下次写入时自然消失。
- 应用层：`capture.updateOrder` 命令、`applyCaptureOrder`、`SettingsValues.CaptureOrder`，以及诊断报告中的 `captureOrder`。
- 原生设置页：`settings_capture.go` 与 `settings_list.go` 及各自测试、剪贴板页的排序区块、排序按钮与列表尺寸辅助函数。
- 采集实现：`internal/capture` 整个包（类型词汇、默认顺序、`NormalizeOrder`、`IsKind`）。`internal/clipboard` 直接按固定的 files → image → html → rtf → text 选取主表示；来源应用的“复制为纯文本”仍跳过 HTML/RTF。
- 文案：`settings.capture.text/html/rtf/order/hint/moveUpA11y/moveDownA11y/priorityLabel`、`settings.moveUp/moveDown`、`error.invalidCaptureOrder/unknownCaptureKind`。

保留与替换：

- 采集大小上限、来源应用规则、历史记录与其余设置不受影响；剪贴板页由“大小限制 → 历史记录 → 来源应用”三段组成。
- 1.x 导入不再映射采集类型开关与顺序；曾关闭任一类型时写入一条 `legacy capture type filters are no longer configurable` 告警，避免静默扩大采集范围。
- 测试改为验证固定顺序：`TestCaptureKeepsMostSpecificRepresentation` 覆盖 HTML 优先于 RTF、RTF 优先于纯文本与纯文本回退；文件图标缓存测试改为按表示类型断言，不再依赖可配置顺序。

验证：`gofmt` 检查（忽略已删除文件）、`go vet ./...`、`go test ./...`、`go test -race ./internal/clipboard ./internal/settings ./internal/app`、`nsgo check -target macos_arm64,macos_x64`、`nsgo test cmd/ecopaste`（0 个场景）与 `nsgo build cmd/ecopaste`（双架构）全部通过。原生设置页测试同步更新按钮计数，页面高度仍由内容测量得出，未做真机截图复核。

## 10. 2026-12-15 打开行为与配置文案收敛

用户提出把“恢复上次筛选”改为反向表达“清空上次筛选”，默认关闭；同时要求按参数名、默认值、配置逻辑和整体一致性复查全部设置。实际复查后做了以下调整：

- **合并筛选与搜索**：`window.restoreSelection` 与 `search.clearOnHide` 合并为 `window.clearFiltersOnOpen`，默认关闭。两个旧开关对“筛选”的定义重叠，且生效时机不同（一个在打开时恢复，一个在隐藏时清空），组合结果难以预测。新开关关闭时完整保留上次状态，开启时在打开面板时统一重置集合、分类、分组和搜索词；`Search` 子结构随之删除。
- **表达方向统一**：“恢复上次筛选”（默认开）改为“清空上次筛选”（默认关），让“打开面板时”卡片里的每个开关都表示一个可选的额外动作，默认全部关闭、不做任何改变。
- **命名对齐**：设置页“鼠标左键”改为“左键操作”，避免被理解为鼠标硬件设置；其“禁用”选项改为“无操作”，说明点击不触发任何动作；“文本大小 / 图片大小”改为“文本上限 / 图片上限”，与“大小限制”卡片和 MB 单位一致；“数据”页维护卡片的“数据目录”改为“在访达中显示”，不再与存储位置卡片的数据目录重名。
- **内部路径统一**：`sort`、`copyPlain`、`copyThenHideWindow` 三个设置路由统一为 `content.sort`、`content.copyPlain`、`content.copyThenHideWindow`，与同组 `content.*` 保持一致。
- **搜索清空时机**：原先由原生面板在隐藏时调用 `clearSearch`，现在由 `historyPanel.setVisible` 在打开且需要重置时发出 `clearSearch` 命令，设置语义与实现时机对齐；`PanelBehavior.ClearOnHide`、`searchCleared` 事件和对应分支删除。
- **1.x 导入**：`selectRangeOnOpen=preserve` → `clearFiltersOnOpen=false`，其他取值 → `true`；旧的 `search.clearOnHide` 无法单独表达，不再映射，映射规则记录在 `20-legacy-data-migration.md`。
- **重置即回到顶部**：`OpenBehavior` 在 `clearFiltersOnOpen` 开启时同时返回 `ScrollTop=true`，避免重置筛选后仍停在旧列表的中段；“滚动到顶部”只负责保留筛选时是否回到顶部。
- **说明文案**：卡片说明改为“重新打开面板时保留上次的筛选、分组和搜索词；开启后从‘全部’和列表顶部开始”，不再把滚动位置算进该开关；“大小限制”卡片补充“超过上限的文本或图片不会保存到历史记录”，说明超限内容是跳过而不是截断；“内容处理”说明统一为“左键操作只在剪贴板面板内生效”。
- **顺序整理**：“内容处理”卡片按操作、复制、备注与预览重排为左键操作、复制为纯文本、复制后隐藏面板、保存备注后自动收藏、悬停显示原内容，把复制相关配置放在一起。

验证：`gofmt`、`go vet ./...`、`go test ./...` 通过；`TestOpenBehaviorDefaults`、`TestOpenBehaviorClearsFiltersWhenEnabled`、`TestOpenBehaviorEnablesScrollTop`、`TestOpenBehaviorResetsView`、`TestConcurrentUpdatesKeepCompleteSettings` 覆盖新语义与持久化。未做真机截图复核，打开面板的搜索清空行为与“大小限制”卡片的说明图标位置建议在真机确认一次。

## 11. 2026-12-15 移除维护功能

按用户要求彻底移除设置“数据”页的「维护」区域：删除存储用量、查看、未使用的缓存、清理等全部界面元素，以及对应的设置命令、状态字段、事件处理、组件和 i18n 文案。

保留未使用缓存清理能力，但改为后台自动定时清理：`startCacheCleanup` 随 `startClipboard` 启动，立即执行一次后每 24 小时执行；按数据库引用只删除未引用的图片、应用图标和文件图标，并跳过最近 1 小时内修改的缓存文件，避免误删仍在使用的缓存。不再提供手动清理入口，界面上也不展示任何相关信息。

## 12. 2026-12-15 新增历史记录存储空间上限

按用户请求新增 `clipboard.history.maxStorageMb`（单位 MB，默认 `0` 不限）：设置页“剪贴板 → 历史记录”卡片在“最大记录数”后增加一行“存储空间上限”下拉，选项为 不限 / 1 GB / 2 GB / 4 GB / 8 GB / 16 GB。它与保留时长、最大记录数并列为第三项历史清理规则，字段、默认值、校验和 `history.maxStorageMb` 设置命令沿用现有设置模型与控件风格，叶子配置项由 22 个增至 23 个。

容量统计不直接汇总 `clipboard_items.size`（不含 search text、索引、FTS5 页和缩略图），而是用 `dbstat` 汇总 `clipboard_items` 相关对象页占用，再加 `resources/clipboard-images` 原图与缩略图文件大小。超过上限时按 `created_at` 从旧到新删除未收藏、未置顶记录，删到刚好不超过上限为止；详情与取舍见 [22-history-storage-limit.md](./22-history-storage-limit.md)。

## 13. 2026-12-15 数字选项下拉菜单与容量上限档位调整

设置窗口的 5 个数字选项下拉菜单原来档位数量差别较大：文本上限 11 档、保留时长 10 档、图片上限 7 档、存储空间上限 6 档、最大记录数 4 档；部分菜单档位过密（相邻只差 2 倍，实际区分度低），最大记录数则明显偏少。统一按各配置的使用场景重新划分档位，并复核容量上限的实际上限，调整后 6–7 档：

| 设置 | 调整前（档数） | 调整后 |
| --- | --- | --- |
| 文本上限 `capture.maxTextMb` | 1 / 2 / 4 / 8 / 16 / 32 / 64 / 128 / 256 / 512 / 1024 MB（11） | 不限 / 1 / 2 / 4 / 8 / 16 / 32 MB（7） |
| 图片上限 `capture.maxImageMb` | 10 / 25 / 50 / 100 / 200 / 500 / 1024 MB（7） | 不限 / 10 / 25 / 50 / 100 / 200 MB（6） |
| 保留时长 `history.retention` | 永久 / 1 小时 / 6 小时 / 1 天 / 3 天 / 7 天 / 2 周 / 1 个月 / 3 个月 / 1 年（10） | 永久 / 1 天 / 7 天 / 1 个月 / 3 个月 / 1 年（6） |
| 最大记录数 `history.maxCount` | 不限 / 1,000 / 5,000 / 10,000 条（4） | 不限 / 500 / 1,000 / 2,000 / 5,000 / 10,000 条（6） |
| 存储空间上限 `history.maxStorageMb` | 不限 / 1 / 2 / 4 / 8 / 16 GB（6） | 不限 / 1 / 2 / 4 / 8 / 16 GB（6） |

- 文本与图片上限新增“不限”（值 `0`）并设为默认值，不再默认丢弃超过 4 MB 的文本或超过 100 MB 的图片；设置校验、`applyCaptureLimit` 与 1.x 导入映射同步允许 `0` 保持不限，超限过滤仍只在选择正数上限时生效。
- 文本上限以常见文本体量为依据：32 MB 可容纳完整书籍、长日志等极端长文本，1 GB 上限没有实用价值，改为 1–32 MB 的 2 倍梯度。
- 图片上限按截图、照片常见约 1–20 MB、高清原图可达数十 MB 的分布设为 不限 / 10–200 MB（6 档）；不沿用文本的数值梯度，1 GB 档位同样没有实际意义。
- 存储空间上限按用户指定使用 不限 / 1 / 2 / 4 / 8 / 16 GB（6 档）：1–4 GB 覆盖日常使用，8–16 GB 覆盖较大存储需求；`storageLimitBytes` 按 1024 进制换算，`TestStorageLimitBytes` 覆盖 1/2/4/8/16 GB 各档位，`0` 表示关闭该上限。
- “文件”没有大小上限配置：文件记录只在 `clipboard_items.content` 保存路径字符串，不读取也不复制文件内容（`filesItem`），不受 `capture.maxTextMb`、`capture.maxImageMb` 约束；不为此新增配置项。
- 保留时长只保留天、月、年尺度的 5 个时段与“永久”，删去 1 小时、6 小时、3 天、2 周这几个在实际清理（15 分钟周期）中区分度低的档位。
- 最大记录数补上 500 和 2,000 两档，使 500 → 1,000 → 2,000 → 5,000 → 10,000 的梯度更连贯，补足低端与中段。
- 同步删除不再使用的 `settings.retention.1h/6h/3d/2w` 文案和 `SettingsRetention*` 常量，新增 `settings.history.maxCount500/2000` 的中英文文案与 `SettingsMaxCount500/2000` 常量。新增 `TestSettingsNumericOptionSets` 锁定 5 组数字选项的取值与 4–7 档的均衡区间。

## 14. 2026-12-15 来源应用规则控件统一为配置项样式

来源应用行右侧原来使用带 `checklist` 图标的 outline 胶囊按钮，与上方「大小限制」「历史记录」卡片的下拉选择控件视觉不一致。按用户要求把规则选择控件统一为普通配置项样式，同时保留原有的 Popover 多选交互：

- 新增共享的 `drawSettingsSelectSurface`（`settings_popup.go`）：字号 13pt、`labelColor`、12pt 文本内边距、15pt 双箭头徽标、24pt 高度、按文本自适应宽度并固定右边缘的算法，与现有 `NSPopUpButton` 下拉完全一致。`drawSettingsPopup` 与来源应用规则控件共用这一绘制和度量。
- 来源应用规则控件改为专用 `NSButton` 子类 `EcoPasteSettingsAppRuleControl`：移除 `checklist` 图标与 outline 胶囊描边，文字直接展示当前规则摘要；行高、分隔线、应用图标和左侧应用名的布局不变。
- 点击仍由 `appRulesPressed:` 打开现有 `NSPopover`，五条规则 checkbox、选项状态、规则优先级与联动逻辑均未改动；控件宽度随摘要变化并保持右边缘对齐。
- Hover 复用配置项下拉的共享 `transition`，Pressed 读取 `NSButtonCell.isHighlighted` 并加深底色；无障碍标签与 tooltip 保持原样。

验证：`gofmt`、`go vet ./...`、`go test ./...` 通过；新增 `TestSettingsSourceAppRuleControlUsesPopupSurface`、`TestSettingsSourceAppRuleControlTracksSummaryWidth`、`TestSettingsSourceAppRuleControlKeepsHoverAndPressedFeedback` 覆盖控件类、宽度/右边缘、hover/pressed；原有 Popover 多选与规则联动测试保持通过。

## 15. 2026-12-15 移除全局“复制为纯文本”设置

按用户要求移除“交互 → 内容处理”中的全局“复制为纯文本”开关：来源应用规则已经可以按应用分别设置「复制为纯文本」和「粘贴为纯文本」，全局开关与它们重叠，容易让用户误以为两处规则是同一件事。

删除内容：

- 设置模型：`clipboard.content.copyPlain` 字段与默认值；`settings.json` 中的旧键在下次写入时自然消失。
- 应用层：`content.copyPlain` 设置路由、`SettingsValues.CopyPlain`、复制时读取该开关的分支、诊断报告中的 `settings.copyPlain`。
- 原生设置页：“内容处理”卡片的“复制为纯文本”开关，卡片由五行改为四行；i18n 键 `settings.general.copyTextPlain` 与中英文文案。
- 测试：原生设置控件路径、分类归属、回显测试，应用设置与诊断测试，以及旧设置迁移的字段断言。

保留与行为变化：

- 右键菜单和快捷键 `⌥⌘C` 的「复制为纯文本」动作保留，用于把单条历史记录以纯文本写入剪贴板。
- 来源应用的「复制为纯文本」（采集时丢弃 HTML/RTF）与「粘贴为纯文本」（向目标应用粘贴时丢弃格式）保留，继续按应用生效。
- 普通复制与点击复制不再被全局开关改写，按历史记录原表示写回；需要纯文本时使用明确的复制为纯文本动作，或为目标应用配置粘贴为纯文本。
- 1.x 设置中的 `content.copyPlain=true` 不再映射，迁移时记录一条 warning；`20-legacy-data-migration.md` 同步更新。

验证：`gofmt`、`go vet ./...`、`go test ./...` 通过；`TestMigrateLegacyFileWarnsWhenCopyPlainWasEnabled` 覆盖旧配置告警，`TestReuseActionsPreserveRepresentations` 与 `TestPastePlainSourceAppForcesPlainText` 覆盖显式纯文本复制、原样复制与按目标应用粘贴纯文本。未做真机设置页截图复核。

## 16. 2026-12-15 「左键操作」标题改为「鼠标左键操作」

按用户要求，设置“交互 → 内容处理”的「左键操作」标题改为「鼠标左键操作」，卡片说明同步改为“鼠标左键操作只在剪贴板面板内生效；自动粘贴需要辅助功能权限。”，英文文案对应改为 “Mouse Left-Click Action” / “Mouse left-click actions apply inside the clipboard panel. Automatic pasting requires Accessibility permission.”，明确指代鼠标左键。第 2 节配置清单中的名称同步更新。

## 17. 2026-12-26 新增“保留多种格式”设置

Issue #1413 希望在剪贴板同时包含多种格式时，可以保留全部内容，而不是只按固定优先级保留最具体的一种。新增 `clipboard.capture.keepAllFormats`（设置路径 `capture.keepAllFormats`，默认 `false`），叶子配置项由 22 个增至 23 个。

- **设置模型与兼容**：布尔值零值为 `false`；首次安装、已有 `settings.json` 缺少该字段、备份合并、数据目录迁移与 1.x 旧配置导入均保持关闭。关闭时行为与之前一致，同名快照仍按 files → image → HTML → RTF → 纯文本只保留最具体的一种；开启后同一快照按格式拆分为多条独立历史记录，不修改数据库 schema，便于分别搜索、预览和复用。
- **界面与诊断**：macOS、Windows、Linux 设置“剪贴板”页的采集卡片标题由“大小限制”改为“采集”，首行新增“保留多种格式”开关与问号说明，后接文本/图片大小上限；中英文文案同步，诊断报告的 `settings` 字段新增 `keepAllFormats`。
- **平台读取**：macOS 与 Windows 原生剪贴板读取原本一次读取全部可用格式，共享 `clipboard.Service` 决定是否拆分；Linux X11 开启后用 `ReadRichClipboardAll` 同时读取 HTML/RTF，Wayland 与 Xwayland 开启后收集同一选区内的本地文件、PNG、纯文本、HTML/RTF 全部可用格式，单个可选格式失败跳过，选区变化仍中止，自写抑制指纹保持按基础表示计算。
- **验证**：`internal/clipboard/multiformat_test.go` 覆盖默认关闭、五格式拆分、全量/部分重复、同内容去重、来源应用复制为纯文本、敏感跳过/脱敏、超限、坏图跳过与文件图标缓存时机；三端设置读写与布局测试覆盖默认值、持久化、非法类型和控件路径；Linux payload 与 `RichClipboard` 测试覆盖多格式读取与失败跳过；Windows 原生测试覆盖文本/HTML/RTF 一次往返。macOS `CGO_ENABLED=0 task verify`、Linux 全包 `go vet`/`go test`、Windows 全包 `go vet`/`go test` 均通过，详见 `04-feature-parity-checklist.md` 的 Issue #1413 记录。


## 18. 2027-01-01 将左键与中键统一归入“鼠标操作”

> 本节记录初版分组及当时验证；中键最终采用窗口内动作下拉与窗口外打开开关，配置与最新快照见第 19 节。

PR #1606 增加默认关闭的中键操作后，将“交互”页统一为“打开面板时 → 鼠标操作 → 内容处理 → 音效”。左键和中键都属于鼠标输入，放入同一个两行卡片，避免中键独立成组、左键散落在内容处理中的分类差异。

- “左键操作”放在第一行，保留无操作、单击粘贴、双击粘贴、单击复制和双击复制五个选项；“中键操作”放在第二行，保留默认关闭的开关。中键开关仍同时控制面板外呼出和面板内纯文本粘贴，不增加动作枚举，也不改变设置路径 `content.autoPaste` / `window.middleClick`。
- 原“内容处理”分组说明只解释左键的面板内作用范围，改为左键行的问号说明；中键说明放在中键行的问号，单独解释面板外和面板内两种用途，避免共用说明造成作用范围混淆。两条说明都只展示用途，不增加状态或权限行。
- “内容处理”保留复制后隐藏面板、复用时更新记录、保存备注后自动收藏、悬停显示原内容四行，原有顺序保持一致。macOS AppKit 与 Windows/Linux 共享设置页采用相同分组和行序；中英文标题同步精简为“鼠标操作 / Mouse Actions”“左键操作 / Left-Click Action”“中键操作 / Middle-Click Actions”。
- 删除不再使用的独立中键分组标题和平台分支说明文案。此次只调整分组、文案和说明入口，不另加 Changelog 片段，沿用 `middle-click-panel.md` 的功能记录。

验证方式：原生测试核对四张卡片的行数和控件位置、两个问号与对应行对齐、说明默认隐藏且悬停可见、帮助卡没有额外详情行；共享界面通过 headless 测试核对相同分组和行序、悬停/聚焦说明及设置值读写。真实中键硬件端到端行为及 Windows/Linux 真机设置页验收仍待补，不以布局测试代替这些验收。

中键操作同时遵守输入占用：macOS 录制快捷键期间暂停中键呼出，结束录制后恢复，保留设置与监听状态；面板内容编辑器打开时阻止中键激活底层条目，避免粘贴关闭面板后丢失未保存草稿。共享桌面的编辑、备注与删除确认 Dialog 通过模态命中测试阻断底层中键。回归测试同时覆盖关闭编辑器或 Dialog 后恢复中键粘贴，避免把监听失效误判为成功拦截。

本次验证（macOS 27.3 / arm64、Go 1.27.5、NSGo v0.8.0）：

- `CGO_ENABLED=0 task verify`、`CGO_ENABLED=0 task check` 和 `CGO_ENABLED=0 task build-dev` 通过；NSGo 检查与开发构建覆盖 macos_arm64 / macos_x64。共享界面全包测试另以 `CGO_ENABLED=0 go test ./internal/desktopui -count=1` 运行通过。
- Windows / Linux 的 amd64 / arm64 四个 `CGO_ENABLED=0 GOOS=<os> GOARCH=<arch> go build ./cmd/ecopaste` 入口交叉构建通过，产物输出到仓库外。
- 使用新的隔离 `ECOPASTE_HOME` 启动开发包，实际通过设置控件选择“单击复制”和开启中键操作，随后切换英文与深色主题，核对两行分组、选项与回显；退出后确认仅测试目录中的 `content.autoPaste=singleClickCopy`、`window.middleClick=true` 及语言/主题已持久化。
- 初版两行鼠标卡片曾通过 AppKit 离屏快照核对布局；原快照现已更新为第 19 节最终三行版本。

## 19. 2027-01-01 中键动作配置与剪贴板窗口命名

鼠标卡片按“左键操作 → 中键操作 → 中键打开剪贴板窗口”排列。窗口内点击条目后的动作统一用下拉菜单：左键保留已有五个选项，中键提供“无操作 / 复制 / 粘贴 / 纯文本粘贴”，默认无操作。隐藏时重新打开剪贴板窗口是独立的触发入口，用一个默认关闭的开关控制。这样既能只启用其中一种用途，也能同时启用；不增加组合菜单、额外动作开关或中键双击。

这两条事件路径的作用范围不同，不应合成互斥选项；但窗口内的左右键都在选择点击动作，使用同类下拉控件比“左键选动作、中键开关某个动作”更一致。参考 [Maccy 的行为设置](https://github.com/p0deje/Maccy/blob/master/Maccy/Settings/GeneralSettingsPane.swift)与 [CopyQ 的历史设置](https://github.com/hluk/CopyQ/blob/master/src/ui/configtabhistory.ui) 时，只采纳相关行为可分别配置的原则，不照搬其控件组合。这些项目并未提供与本次相同的中键功能。

| 配置路径 | 默认值 | 作用范围 |
| --- | --- | --- |
| `window.middleClick` | `false` | 剪贴板窗口隐藏时，中键重新打开窗口；开启且平台支持时安装全局指针监听，关闭时卸载 |
| `content.middleClickAction` | `disabled` | 剪贴板窗口内中键点击条目的动作；`copy` / `paste` / `pastePlain` 分别表示复制、粘贴、纯文本粘贴，只走窗口内事件 |

- 保留现有全局打开路径，只新增当前格式的内容动作枚举；缺少新字段时保持禁用，1.x 一次性导入使用当前默认值，不新增旧字段映射、别名、迁移或依赖。设置深合并和原子落盘沿用 `settings.Store`，分别修改任一项不会改变另一项或左键行为。
- macOS AppKit 与 Windows/Linux 共享设置页使用相同的三行顺序；两条中键说明分别收进行标题旁问号，只解释自己的用途，补齐中英文文案。左键、内容处理及音效设置的行为保持一致。
- 打开开关默认关闭，未主动开启时不改变现有鼠标行为；名称保留“中键打开剪贴板窗口”，帮助说明为“剪贴板窗口隐藏时，可按鼠标中键重新打开。”英文同步强调隐藏后的重新打开，不暗示点击窗口外会切换或隐藏已打开的窗口。
- 全局监听仍只由打开项控制，不增加轮询；窗口内动作只读取内容动作枚举，分别调用既有复制、粘贴或纯文本粘贴入口，保留格式、复制后隐藏、来源应用和平台粘贴策略；三个动作都遵守多选和编辑保护。保留第 18 节的录制暂停与编辑草稿保护。
- macOS 覆盖恢复备份时，成功重新绑定设置后通知窗口宿主同步全局监听，修复恢复开关后监听状态未更新的问题；复用安全投递到 app scope 的 `Watcher.Update`，不另建订阅线程。
- 用户文案采用“剪贴板窗口 / clipboard window”：该界面是用户查看、搜索和复用历史记录的独立窗口，“面板”容易与设置卡片、系统界面混淆。“中键打开剪贴板窗口”在脱离帮助说明时仍明确。同步核对窗口位置、复制后隐藏、关闭/固定快捷键、来源应用规则、复用统计与音效说明等实际指代；Windows 系统剪贴板历史面板保留其独立名称。内部 `Panel` 类型、JSON 路径、AppKit `NSPanel` 和带日期的历史记录不做文字替换。

自动化覆盖：窗口内四种动作与打开开关的八种组合、逐项 patch 与重开持久化、非法类型及枚举值拒绝、默认值；macOS 与共享设置控件独立回显/操作/行序，以及问号说明的默认隐藏、悬停/聚焦显示和无多余详情；窗口内行为与全局监听独立，备份覆盖恢复双向装卸监听，快捷键录制与编辑器保护。Windows/Linux 的壳层测试另覆盖仅选择窗口内复制、粘贴或纯文本粘贴时不安装全局监听。文案测试区分剪贴板窗口与 Windows 系统面板。

以下最终布局由真实 AppKit 设置视图离屏渲染（480×714pt，2×），用于检查布局与文案；不含窗口标题栏、外部导航，中键示例选中“复制”，开关为非激活窗口外观，不作为完整真机截图验收。临时渲染测试已删除。

| 语言 | 浅色 | 深色 |
| --- | --- | --- |
| 简体中文 | [原生视图快照](../assets/nsgo-migration/mouse-actions-zh-CN-light.png) | [原生视图快照](../assets/nsgo-migration/mouse-actions-zh-CN-dark.png) |
| English | [Native view snapshot](../assets/nsgo-migration/mouse-actions-en-US-light.png) | [Native view snapshot](../assets/nsgo-migration/mouse-actions-en-US-dark.png) |

本轮最终验证（macOS 27.3 / Build 26C62 / arm64，Go 1.27.5，NSGo v0.8.0）：

- `CGO_ENABLED=0 task verify`、`CGO_ENABLED=1 task race`、`CGO_ENABLED=0 task check` 与 `CGO_ENABLED=0 task build-dev` 全部通过；检查与开发构建覆盖 macos_arm64 / macos_x64。完整竞态检查覆盖设置、监听、恢复备份、共享 UI 与原生 AppKit 测试；四项菜单定稿后的原生包耗时 70.673 秒。`CGO_ENABLED=0 nsgo test cmd/ecopaste` 成功但无独立 NSGo 用例（0 passed/failed/skipped），不作为交互覆盖。
- `CGO_ENABLED=0 go test ./internal/desktopui ./internal/desktopapp -count=1` 与这两个包的 `go vet` 通过；Windows / Linux × amd64 / arm64 的入口 `go build` 及这两个包的 `go test -c` 全部通过。交叉编译不等于在目标系统运行测试或手工验收。
- 在隔离的 `ECOPASTE_HOME` 下启动开发包，实际逐项选择中键下拉的四个选项，并操作打开开关，核对全关、仅窗口内动作、仅打开窗口、两者同时启用四类组合；修改左键为单击复制后中键设置不变。切换英文与深色主题，检查完整标题、位置行和三行鼠标布局；退出后只检查测试目录中的设置，再次启动确认左键单击复制、中键普通粘贴、打开开关启用及英文/深色回显保持。测试数据目录已清理。
- 默认值与文案复核：再次使用未提供中键配置的隔离开发数据启动，中文和英文设置页均显示打开开关关闭、条目动作为无操作，帮助的可访问性文案与当前语言一致；退出后确认落盘值为 `false` / `disabled`，清理测试目录。文案与测试调整后重跑 `task verify`、`task check`、`task build-dev` 及 `nsgo test` 通过；Windows 两个架构的测试交叉编译与 vet 通过，并修正左键行为测试对中键默认枚举的预期。
- 真实中键硬件从全局打开到目标应用纯文本粘贴的完整链路、Windows/Linux 真机界面与硬件操作尚未手工验收，也未测量 CPU/功耗，不把钩子生命周期测试或编译结果作为这些项目已通过的证据。


## 20. 2027-01-01 历史列表时间显示

Issue #1064 需要在历史列表直接核对完整年月日时分秒。“外观 → 列表显示”在密度下方增加“时间显示”，提供相对时间和具体时间，默认保持相对时间。macOS 原生设置页与 Windows/Linux 共享设置页使用相同的两行卡片，分组问号只展示一句用途说明，中英文同步。

- 当前设置路径为 `clipboard.display.timeFormat`，控件路径为 `display.timeFormat`，合法值为 `relative` / `absolute`。加载使用现有默认值合并，写入沿用深合并、校验和原子落盘；没有新增历史格式识别或迁移分支。修改密度不会重置时间格式，保存后重开设置仍保留选择。
- 历史行继续展示创建时间，只改变显示格式；具体时间先转换为当前本地时区，再按 `YYYY-MM-DD HH:mm:ss` 输出。零时间戳不显示时间详情，预览原有完整时间展示沿用原路径。
- 设置变更经已有列表通知重新加载条目，macOS 和共享桌面转换条目时均读取最新设置。共享设置本地状态更新位于 `settings_values.go`，与主分支的中键设置保持同一条更新路径。
- 回归覆盖具体时间的本地及异地时区输入、零时间戳、持久化与密度独立更新、每条设置路径的刷新通知、Windows/Linux 已打开列表双向切换，以及两端设置卡片的顺序、中英文选项与问号帮助。

本轮自动验证环境为 macOS 27.3 / Build 26C62 / arm64、Go 1.27.5、NSGo v0.8.0。`CGO_ENABLED=0 task verify`、`CGO_ENABLED=0 task check`、`CGO_ENABLED=0 task build-dev` 已通过；检查与开发构建覆盖 macos_arm64 / macos_x64。Windows/Linux × amd64/arm64 的入口构建及 `desktopui` / `desktopapp` 测试交叉编译均通过。交叉编译和 headless 测试不替代目标系统桌面验收，Windows/Linux 真机仍待补。


补充验证：`CGO_ENABLED=1 task race` 全量通过，`CGO_ENABLED=0 nsgo test` 成功但没有独立用例（0 passed / 0 failed / 0 skipped），不作为交互覆盖。隔离 `ECOPASTE_HOME` 的开发包实际操作确认中英文时间选项、相对与具体时间的双向切换、主题选项回显及退出后重启保留 `absolute`；只使用临时测试数据，验证后已退出并清理。原生历史窗口保持可见时的格式切换、深浅色截图视觉复核和 Windows/Linux 真机交互本轮未完成；本轮界面读取接口没有提供可用截图，未以控件树验证代替视觉验收。
