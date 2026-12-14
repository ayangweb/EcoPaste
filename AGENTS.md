# AGENTS.md

> 本文件是 EcoPaste 所有 AI 编码工具的单一真相源。其它工具入口只应引用本文件，不要重复维护规则。
> 本文件也是仓库内唯一的 AI 指令文件。不要新增 `.trellis`、`.agents`、`.claude`、`.codex` 等工具目录。
> 迁移分析、阶段计划和功能对照表在 `docs/nsgo-migration/`。

## 0. 当前阶段

EcoPaste 2.0.0 是使用 **Go + NSGo + AppKit** 开发的全新 macOS 项目。旧 Tauri/Rust/React 项目仅作功能与实现参考。

- **当前只支持 macOS（Apple Silicon 与 Intel）。** 新架构不新增 Windows/Linux 代码、依赖、构建产物或兼容承诺。
- 仓库不保留旧栈源码；需要参考旧实现时查阅 [pre-refactor-tauri-v2](https://github.com/ayangweb/EcoPaste/tree/pre-refactor-tauri-v2)。
- 不恢复 `legacy/`、`src/`、`src-tauri/` 或 Cargo/Tauri 配置。
- 旧行为可从上述历史分支、git history 和迁移文档查阅，不能作为兼容要求。
- 当前工作以模块化实现和持续交付为主；按垂直切片推进，不进行一次性大重写。
- 功能是否完成以 `docs/nsgo-migration/04-feature-parity-checklist.md` 为准，不以“代码看起来写完了”为准。
- 当前阶段验收标准：EcoPaste 能在 macOS 正常构建和运行，核心剪贴板功能完整，UI 与系统交互尽可能符合 macOS 原生体验。
- 旧项目只作为业务参考；功能取舍以产品判断为准，不要求逐项复刻。
- 当前以 macOS 为实现和验收基准，同时准备合理的跨平台架构：优先采用 NSGo 已有系统能力，将已有明确复用价值的业务规则和数据契约移出平台层；不为 Windows/Linux 预写适配代码，未来平台同样坚持原生 UI 优先。

### 0.1 产品设计与功能取舍

1. 不要求新版本完全复刻旧版本，旧项目仅作为业务参考，不是必须遵循的设计标准。
2. 根据自己的技术判断和产品理解，合理决定功能的保留、删除、简化或新增。
3. 优先考虑实际使用体验、功能实用性、操作效率和整体产品一致性。
4. 对于使用频率低、设计不合理、实现成本过高或没有必要保留的功能，可以主动精简。
5. 如果发现更合理的功能设计或交互方式，可以主动优化，不必受旧实现限制。
6. 核心目标是打造一款简洁、现代、易用且符合 macOS 原生体验的剪贴板管理工具，而不是机械地迁移旧代码。
7. 重要的功能调整需要同步更新功能清单和迁移文档，记录调整原因。

执行要求：

- 自主规划重构优先级，一次只做一个模块或一项相对独立的功能。
- 每完成一个模块，运行必要的格式化、构建、测试和静态检查。
- 确认没有明显问题后保留未提交改动，等待用户审阅；不要自动提交或推送。
- 非关键决策自行调研并选择合理方案，不频繁停下等待确认。

## 1. Git 规范

### 1.1 分支

- `master` 是基线分支，禁止直接提交或推送。
- NSGo 迁移全程使用长期分支 `refactor/nsgo-migration`，从最新 `master` 创建一次；不按 Phase 另开分支。
- 迁移分支只承载 NSGo 迁移相关改动；无关的独立功能/修复仍走 `feat/<scope>`、`fix/<scope>`。
- 不把无关格式化、依赖升级或历史清理混入迁移提交。
- 迁移模块完成并验证后保留在工作区，不自动提交或推送；只有用户明确要求时才执行相应的 Git 操作。不推送 `master`、不创建 PR、不打 tag、不触发 release。
- 迁移分支合并/切回 `master` 只在 parity 通过后执行。

### 1.2 提交与推送授权

- 默认只修改工作区，**不执行 `git commit`，也不执行 `git push`**。
- 用户需要先查看全部改动；只有用户明确确认功能完成并要求推送时，才提交并推送。
- 同一功能可能经过多次修改；修改次数、完成度或“看起来已经没问题”都不构成提交或推送授权。
- 用户说“提交”不代表“推送”；除非同时明确要求推送，否则不要推送。
- 只有用户一开始就明确要求“每改完一个功能就提交/推送”时，才按该授权执行；该授权只覆盖明确指定的范围，不自动扩展到后续无关改动。

### 1.3 提交信息

- 遵循 Conventional Commits，使用单行格式：

```text
<type>(<scope>): <summary>
```

- 常用 type：`feat`、`fix`、`refactor`、`docs`、`test`、`chore`、`build`、`perf`。
- summary 使用祈使语气，准确描述结果，不写“update code”“fix bug”“wip”等无意义信息。
- 一个独立功能、一个迁移阶段或一个可验证修复一个提交；不要积累大量无关改动后一次性提交。
- 提交前必须通过该阶段要求的检查；不要把明显不可构建的状态提交到共享分支。
- 不在提交信息中写内部阶段编号、临时 TODO 或未验证的承诺。

示例：

```text
feat(clipboard): add native pasteboard watcher
fix(history): preserve updated_at on metadata updates
docs(migration): record NSGo parity checks
refactor(settings): isolate JSON patch merging
```

## 2. 代码规范

### 2.1 基本要求

- 保持代码简洁，函数和类型职责单一。
- 优先复用已有实现；重复逻辑先提取，不复制粘贴。
- 优先早返回，减少嵌套；主流程保持线性可读。
- 只写解释“为什么”的注释，不写复述代码的注释；不保留历史残留注释、阶段号或外部行号。
- 命名使用完整英文单词；Go 导出标识符按 Go 规范，包名短小且语义明确。
- 不做超出当前需求的抽象、兼容垫片或提前优化。

### 2.2 文件与模块边界

- 单个 Go 文件以 300–500 行为参考上限；超过 600 行必须拆分，生成代码、纯数据表或迁移定义除外。
- 按职责拆分文件，不按“少建文件”拆分；不要为了减少文件数量把仓储、业务、桥接混在一个文件。
- 目录边界：

```text
docs/nsgo-migration/       # 迁移分析、计划与验收文档
cmd/ecopaste/              # 入口与 wiring
internal/app/              # 应用编排、窗口生命周期、服务组装
internal/ui/               # NSGo 视图：布局、状态、事件转发
internal/presentation/     # app、UI 与原生视图共享的纯数据契约
internal/capture/          # 采集表示类型与顺序规则等平台无关领域能力
internal/native/macos/     # AppKit/CoreGraphics 桥接，叶子层
internal/clipboard/        # 采集、写回、去重、敏感内容
internal/database/         # SQLite、migration、仓储
internal/settings/         # 设置模型、patch、持久化
internal/backup/           # .ecopastebak
internal/storage/          # 数据目录、图片/图标存储
internal/keystroke/        # 粘贴注入
internal/menu/             # 原生菜单构建
internal/tray/             # 托盘
internal/shortcut/         # 全局快捷键
internal/update/           # Sparkle/appcast
internal/i18n/             # 文案目录
```

- 依赖方向必须单向：`cmd` → `app` → 业务模块；`native` 是叶子层，不读数据库、不写设置、不依赖 UI。
- `ui` 不直接访问 SQLite、文件系统或 AppKit 原始指针；通过 app service 接口。
- 业务模块不依赖 AppKit；平台能力通过窄接口注入。
- 接口定义在消费方，避免为未来平台预建大而全的抽象。

### 2.3 Go 约定

- Go 版本与依赖以 `go.mod` 为准；不要引入需要 CGO 的依赖，NSGo macOS 后端要求 `CGO_ENABLED=0`。
- 错误使用 `fmt.Errorf("...: %w", err)` 包装；用户可读错误与技术上下文分开。
- 不用 `panic` 处理可预期错误；初始化失败返回错误并在入口处理。
- IO、数据库、网络、外部命令必须接收 `context.Context` 并尊重取消。
- 并发任务必须有明确 owner 和退出路径；不要启动无法停止的 goroutine。
- 共享状态优先通过 channel 或明确锁保护；不要用“应该不会同时发生”作为并发假设。
- 数据库写入使用单写 worker 或受控连接；不要在 AppKit 主线程执行长事务。
- 类型优先使用明确 struct、枚举常量和 `time.Time`；避免无约束 `any` 和字符串魔法值。
- 跨模块复用的字面量集中为常量，不散落重复字符串。

### 2.4 旧栈代码

- 旧栈源码统一从 `pre-refactor-tauri-v2` 历史分支查阅，不在当前分支维护副本。
- 旧前端仅用于对照页面、组件、文案、样式和交互；不要恢复 WebView/Tauri 构建。
- 新功能与修复使用 Go/NSGo；数据契约以当前实现和迁移文档为准。

## 3. macOS UI 规范

### 3.1 原生优先

- **优先使用 AppKit 原生控件和系统能力。**
- 页面布局、文案、状态和交互顺序可参考历史分支中的 `src/`，但实现必须用 AppKit。
- NSGo 负责应用结构、状态、布局和事件编排；不要用 NSGo 通用 UI 组件替代 AppKit 控件。
- 不使用 WebView、React、Ant Design、UnoCSS 或 CSS 实现新 UI。
- 能用系统控件表达时，不自定义绘制；自定义视图只用于系统控件无法满足的卡片/预览等场景。
- 偏好设置窗口内的展示型图标（导航、分组、状态、插图等）必须统一使用 [nsgo-icons-kubai](https://github.com/nsgo-dev/nsgo-icons-kubai)，保持整个窗口的图标风格一致。
- 剪贴板窗口的功能性图标统一使用 [nsgo-iconify](https://github.com/ayangweb/nsgo-iconify)，具体规则见 §3.1.1；设置窗口等非剪贴板区域的功能性图标继续优先使用 macOS 系统符号（SF Symbols 或系统控件）。不要为功能性图标引入 nsgo-iconify 之外的第三方图标库。

### 3.1.1 剪贴板窗口图标

- **功能性图标一律来自 nsgo-iconify**：剪贴板面板的工具栏、导航条、右键菜单、面板通知的关闭/操作等由应用设置的图标，不再新增 SF Symbols。
- **先查当前集合**：当前主集合为 Tabler，窗口 Pin 使用 Lets Icons。新增或替换图标时，先在当前已经使用的集合中找语义最合适的图标；当前集合没有合适图标时，再到 nsgo-iconify 的其他集合中找。
- **等大、描边相同**：跨集合选图标必须与现有图标保持同一规格：24×24 viewBox、2px 描边、圆头圆角，16pt 下视觉重量接近；不要仅凭名称匹配，按实际功能语义选择。混合集合是有意接受的方案，但只允许在单个图标缺失时跨集。
- **统一渲染**：复用 `internal/native/macos/clipboard_icons.go` 的 `clipboardIconImage`，输出 1x/2x template `NSImage`；工具栏/导航/菜单保持 16pt，通知保持 13/14pt，由 AppKit 自动适配浅色/深色和 `contentTintColor`，不要另做两套图标资源。
- **不自行绘制**：不手写图标路径，不把 SVG 直接内联到业务代码；通过 nsgo-iconify 对应模块的访问器引用，并固定正式版本。
- **展示性图标不在此列**：空状态插图、通知状态图标、应用来源图标、文件类型图标等展示性图标继续使用 Kubai 或系统资源，不强行替换。
- **许可证与署名**：新增图标集前按 §4 评估许可证；CC-BY 等要求署名的图标集必须更新根目录 `NOTICE`，并确认打包进入 `THIRD_PARTY_NOTICES.txt`。
- **设置窗口不适用**：设置窗口的功能性图标暂不纳入本规则，继续使用 macOS 系统符号；设置窗口展示图标仍使用 Kubai。

### 3.2 推荐映射

| 需求 | 首选 |
| --- | --- |
| 搜索 | `NSSearchField` |
| 分类/分段 | `NSSegmentedControl` |
| 下拉/排序 | `NSPopUpButton` |
| 开关 | `NSSwitch` |
| 按钮 | `NSButton` |
| 文本输入 | 统一 `textInput`（见 3.7，复用 `drawSettingsInputChrome`） |
| 历史列表 | `NSTableView` / `NSCollectionView` |
| 图片 | `NSImageView` / `NSImage` |
| 剪贴板窗口功能图标 | `nsgo-iconify`（当前 Tabler；Pin 用 Lets Icons） |
| 剪贴板窗口展示图标 | Kubai / 系统资源（不纳入功能图标替换） |
| 设置窗口展示图标 | `nsgo-icons-kubai` |
| 设置窗口删除/清除/关闭等功能图标 | macOS 系统符号 |
| 进度 | `NSProgressIndicator` |
| 弹窗 | `NSAlert` / `NSPanel` |
| 文件选择 | `NSOpenPanel` / `NSSavePanel` |
| 菜单 | `NSMenu` |
| 托盘 | `NSStatusItem` |
| 拖出 | `NSDraggingSession` + `NSPasteboardItem` |
| 材质/背景 | `NSVisualEffectView` |
| 颜色 | `NSColor.labelColor` 等语义色 |

### 3.3 控件高度

- 以当前 `NSSwitch` 的实际高度（24pt，`settingsControlHeight`）作为设置窗口及同类表单内交互控件的统一高度基准。
- 快捷键录入框、自定义下拉等行内交互控件应与 Switch 同高；新增控件和修改现有控件时先核对实际 frame 高度，不凭视觉观感调整。
- 统一高度时不得破坏控件自身比例、图标间距、点击区域和交互体验；确需例外时在代码和迁移文档中说明原因。

### 3.4 原生体验

- 使用系统语义色、系统字体、系统间距和 `NSAppearance`，不要硬编码浅色/深色。
- 窗口、菜单、弹窗、工具栏、文件选择器、快捷键录入优先使用系统 API。
- 剪贴板面板使用 `NSPanel`，保持非激活、可成为 key、失焦隐藏等原生行为。
- 尊重系统减少动态效果、键盘导航、VoiceOver 和全键盘操作。
- 自定义视图必须提供 `accessibilityLabel`、`accessibilityRole`、`accessibilityHelp`。
- 改 UI 后必须实际操作主路径和边界，不能只靠编译通过。

### 3.5 交互状态过渡（Transition）

- 所有具有 Hover、Focus、Active 等交互状态的自定义控件，状态切换必须使用统一的 Transition 过渡，不允许直接跳变颜色、背景或描边。
- 唯一实现为 `internal/native/macos/transition.go`：`transition` 值在 `0..1` 之间按共享曲线逼近目标，`transitionFrameInterval`、`transitionEasing`、`transitionSnap` 等常量集中定义，任何人不得在组件内另写缓动函数或独立帧计时器。
- 颜色过渡统一用 `blendColors`（语义色之间插值）或 `fadeColor`（按透明度淡入淡出），不要硬编码中间色值。
- 新增自定义 Hover 状态的步骤：`newTransition(redraw)`（`redraw` 内调用 `setNeedsDisplay:`）；`mouseEntered:` 里 `setTarget(1)`；`mouseExited:` 里 `setTarget(0)`；视图销毁时调用 `stop()` 释放引用。需要立即切换时用 `snap`，不要另设定时器。
- 使用 AppKit 原生控件（`NSSwitch`、`NSSegmentedControl`、`NSButton` 等）时沿用系统自带的动画，不要重复实现；只有自定义绘制的交互区域才需要接入统一 Transition。
- 下拉菜单的选项列表由原生 `NSMenu` 负责，不自行实现；折叠状态的 `Select` / `NSPopUpButton` 交互区域必须接入统一 Transition。
- 过渡应自然、轻量，避免可感知的延迟或生硬切换，符合 macOS 原生交互体验；新增或修改交互控件时必须核对是否遗漏过渡。

### 3.6 NSGo 能力不足时

- 在 `internal/native/macos/` 增加窄桥接，不在 `internal/ui/` 里堆平台细节。
- 桥接层只暴露业务需要的最小接口；不要让业务代码直接依赖 `core.Native` 的 props/命令细节。
- 只为已有实际消费者的公共规则和数据契约建立共享模块；不为“可能以后需要”的平台差异预建总接口或空实现，当前只实现 macOS。
- 如果 NSGo 组件行为与 AppKit 冲突，优先保留 AppKit 原生行为。

### 3.7 输入组件统一规范（Input / Textarea）

- 全应用只有一套输入框视觉：边框、圆角、背景色、默认/Hover/Focus 状态全部由 `internal/native/macos/settings_input_chrome.go` 的 `drawSettingsInputChrome` 统一绘制，任何页面或组件都不得另写一套。
- 外边框的交互状态统一由 `internal/native/macos/input_chrome.go` 的 `inputChrome` 管理：组件通过 `newInputChrome(view, field)` 把内部输入控件绑定到绘制边框的外层视图，内部输入框获得/失去焦点时由它自动同步 Focus；非文本型输入（如快捷键录入）用 `newInputChrome(view, 0)` 并手动调用 `syncFocus`。组件自身不得再各自维护焦点监听或另一套 Hover/Focus 过渡。
- 单行输入必须复用 `internal/native/macos/text_input.go` 的 `textInput`（它内部已接入 `inputChrome`）；需要多行文本域时，在同一个公共文件内扩展共享组件，而不是在业务页面里复制样式。
- 禁止直接使用带 bezel 的系统 `NSTextField` 作为就地输入框样式，也不得手写输入框边框、圆角、背景或 Hover/Focus 颜色；确需系统弹窗内嵌字段（如 `NSAlert` 的输入框）时，应说明为何不复用，并保持与系统弹窗一致。
- 新增输入框默认高度对齐 `settingsControlHeight`（24pt），内边距、字体、语义色沿用共享组件；确有例外需在代码注释和迁移文档中说明。
- 修改任一输入框样式或状态逻辑时，只改公共实现并同步验证设置页、Popover 等所有使用处，确保不出现样式分裂。

### 3.8 Popover 统一规范（NSPopover）

- 所有 Popover 必须通过 `internal/native/macos/popover.go` 的公共能力构建：`newPopoverContentView` 创建根内容视图、`newPopoverController` 绑定控制器、`setPopoverContentSize` 调整内容尺寸、`showPopover` 负责展示。
- **内容视图的 frame origin 由 AppKit（NSPopover）管理，禁止再用 `setFrame(view, 0, 0, …)` 移动根内容视图。** NSPopover 会把内容视图放在自己窗口内约 13pt 的内缩原点；改写 origin 会把内容挤进箭头/阴影边距，表现为内容贴边、内边距消失。需要改变尺寸时只能调用 `setPopoverContentSize`，它会保留 AppKit 分配的 origin。
- 统一使用 `popoverContentPadding`（14pt）作为内容外内边距；不同业务可在其内部继续细分间距，但不得各自另定外层内边距或另写尺寸管理逻辑。
- 固定尺寸的 Popover 只在构建时确定一次内容尺寸；动态尺寸（如预览）通过 `setPopoverContentSize` 调整，且不得在 show/refresh 时重设根视图原点。
- Popover 内的滚动区域必须用 `newPopoverContentScrollView` 创建、`layoutPopoverContentScroll` 铺满内容宽度，让滚动条始终贴近 Popover 右边缘；内容左右内边距由文档视图（如 `NSTextView` 的 `textContainerInset`）提供，禁止通过缩小滚动视图 frame 来加内边距（那会把滚动条一起内移）。

### 3.9 按钮统一规范（设置窗口）

- 偏好设置窗口内的操作按钮统一通过 `internal/native/macos/settings_button.go` 的 `addSettingsButton` 构建，使用共享的胶囊按钮类；禁止在设置页面直接新建裸 `NSButton` 或各自实现按钮绘制。
- 统一度量：高度必须引用 `settingsControlHeight`（当前 24pt），不得为按钮另设高度常量；圆角为高度的一半、字号 13pt、左右内边距 14pt（`link` 为 8pt）、图标 13pt、图标与文字间距 6pt。按钮宽度按文案自动撑开并保留最小宽度，右对齐时通过 `RightEdge` 固定右边缘；不得让翻译后的文案被裁切。
- 变体与用途（只保留四种胶囊层级）：
  - `primary`：强调色填充、白色文字，每页至多一个主操作；
  - `outline`：0.5pt 浅色发丝描边、透明填充，承载所有中性次级操作，如更改、导入、打开、查看、上移、下移；描边使用系统分隔色并降低透明度，不使用 1pt 深色实线；
  - `destructive`：红色浅填充、红色文字与 0.5pt 红色发丝描边，仅用于重置、清理等危险操作；
  - `link`：强调色文字、无填充，用于关于页导航和轻量动作。
- 不再设无边框的 `ghost` 或灰色填充的 `secondary`：中性操作统一使用 `outline`，避免同一窗口出现两种中性按钮轮廓。
- 状态统一：Hover 使用共享 `transition`；Pressed 读取 `NSButtonCell.isHighlighted`；Disabled 同时降低填充、描边与文字透明度且清除 Hover；Focus 使用系统焦点色绘制胶囊描边。新增变体必须同时补齐这四种状态。
- 输入框内的清除按钮使用 `newSettingsIconButton`（18pt 图标动作，无边框、无胶囊轮廓）；`settings_info_button` 的 “?” 提示按钮属于行内提示控件。两者不参与胶囊层级。权限状态胶囊属于状态控件，不套用按钮变体，但必须复用 `settingsControlHeight`、字号、图标与内边距等共享度量，保持 24pt 高度并与相邻控件对齐。
- `settings_button_test.go` 校验度量、变体分配和点击分发；新增或调整设置页按钮时同步更新该测试的按钮数量与变体统计。

## 4. 第三方库规范

- UI 层优先使用 AppKit；不要为了统一外观引入跨平台 UI 库。
- 非 UI 能力只要存在成熟、合适的开源库，就优先使用，不重复造轮子。
- 引入依赖前评估：
  - 维护活跃度与发布节奏；
  - License 是否允许分发；
  - macOS Apple Silicon 与 Intel 支持；
  - 是否需要 CGO；
  - 安全记录与传递依赖；
  - 能否被薄封装替换。
- 依赖版本必须可复现：Go module 固定版本；NSGo 固定到正式发布的稳定版本 tag（如 `v0.3.4`），不使用 floating branch、`latest` 或 preview/beta/伪版本。
- NSGo 升级单独提交，并跑完整兼容矩阵；升级说明写入迁移文档。
- 自研只用于：没有合适库、库无法满足原生体验、或桥接成本明显更低。自研前先查 NSGo 官方文档和源码。
- 新增非显然依赖时记录原因、替代方案和移除条件。

### 4.1 依赖升级与新特性评估（强制）

升级 NSGo 或其他依赖前，必须先做官方能力评估，不能只看版本号：

1. **先读官方文档与变更记录**：查阅新版本的 CHANGELOG、API 文档和源码，列出与项目直接相关的新增/变更 API 与行为差异。
2. **优先采用官方实现**：若新版本提供了更合适的官方能力，优先替换项目中重复维护的自定义实现或冗余代码，并删除不再需要的自研逻辑，避免长期双轨维护。
3. **以实际代码为准**：只有确认官方能力在语义、时序、线程和原生体验上确实更合适时才采用；不要为了“用新特性”而盲目重构。
4. **记录评估结论**：采用或拒绝都要在 `docs/nsgo-migration/` 写明依据（API、限制、行为差异），供后续复核。
5. **升级后必须验证**：至少运行 `gofmt -l $(git ls-files --cached --others --exclude-standard '*.go')`、`go vet ./...`、`go test ./...`，涉及并发/剪贴板/数据库 worker 追加 `go test -race ./...`，涉及 NSGo 视图/窗口/打包追加 `nsgo check`、`nsgo build`，并完成主面板/托盘/快捷键/粘贴真机回归。

### 4.2 依赖升级的文档同步（强制）

依赖升级不能只改 `go.mod` / `go.sum`。版本号散落在面向用户的说明、CI、徽章和迁移文档中，任何一处遗漏都会让文档与代码不一致。升级前先盘点、升级后逐项回写：

1. **先盘点旧版本。** 升级前执行 `git grep -n --untracked -E "<旧版本号>|<新版本号>"`，同时检索 `vX.Y.Z`、`X.Y.Z+` 和徽章的 URL 编码形式（如 `1.27.4%2B`）。记录全部命中，区分“当前状态”与“历史记录”。
2. **必须同步的当前状态位置：**
   - `README.md` / `README.zh-CN.md`：徽章的 alt 与图片 URL、环境要求、安装命令；
   - `CONTRIBUTING.md` / `CONTRIBUTING.zh-CN.md`：工具链版本、安装命令；
   - `.github/workflows/*.yml`：`go install ...@vX.Y.Z`、action 版本；
   - `cmd/ecopaste/nsgo.yaml`：与版本相关的声明（如有）；
   - `docs/nsgo-migration/07-nsgo-upgrade-log.md`：顶部“当前版本”与本次升级记录；
   - `docs/nsgo-migration/README.md`：文档索引描述、“当前固定正式发布版本”、重要提醒；
   - 各模块文档中的“当前固定依赖”“当前版本”表述和依赖表（如 05、09、10、11）；
   - 其他面向用户的安装、构建和发布说明。
3. **NSGo 版本四处必须一致：** `go.mod` 的模块版本、本地 CLI、CI 的 `go install ...@vX.Y.Z`、README/CONTRIBUTING 的安装命令。Go 的 `go` 指令、README 徽章与最低 Go 版本也要同步。
4. **历史记录不追溯改写。** 带日期、基线 commit、历史验证命令或历史测量数据的段落保留当时的版本，避免伪造历史；若其中的“当前”措辞会误导，补一句指向 `07-nsgo-upgrade-log.md` 的注记，而不是改写成新版本。
5. **提交前复核。** 再次执行同一检索：剩余命中必须全部属于历史记录；`git diff` 中每处版本变化都要能对应到依赖文件或当前状态文档。`CHANGELOG` 只记录用户可见变更，不因依赖升级手写条目。

## 5. 数据与安全

### 5.1 版本兼容策略

- **2.0.0 是新架构的首个正式版本，但已发布的 1.x 是唯一需要兼容的历史版本。** 2.0.0 启动时对已发布 1.x 数据执行一次静默导入：检测 `user_version=0` 且 `clipboard_items` 含 `platform` 列，备份旧数据库，导入到全新 v2 库后归档旧库；设置显式映射，图片和图标按原路径复用。用户不需要额外操作。
- 除这条一次性 1.x 导入路径外，2.0.0 内部开发数据、2.0.0 起的格式以及 1.x 之外的其他历史格式都不迁移、不识别、不兼容。不得增加旧字段别名、旧格式双解析、旧 `.ecopastebak` v1 导入、旧窗口状态读取等通用兼容层。
- 旧备份 `.ecopastebak`、旧窗口状态、分组图标/隐藏/排序、条目与应用的 `platform` 列不在本次迁移范围。迁移代码是独立的启动边界，待 1.x 升级窗口结束后删除，不作为长期兼容承诺。
- 2.0.0 发布后，仅对 2.0.0 及以后版本，根据实际影响评估配置、数据和功能的向后兼容性；必要时为已发布格式提供迁移、恢复和验证方案。发布前不预先编写其他迁移或兼容层。

发布前必须遵守：

1. **单一当前格式。** SQLite schema、`settings.json`、`.ecopastebak`、数据目录锚点和窗口状态只维护当前定义；空库/首次运行直接创建完整结构，不在启动时补表、补列、补索引或替换触发器。1.x 导入器只读取旧库并构建全新的 v2 库，不原地修改旧库。
2. **无历史分支。** 不保留 `migrationV*`、按旧 `user_version` 放宽校验、旧快照版本接受、旧备份设置补丁转换等通用分支。`internal/*/legacy*` 只允许承载上述一次性 1.x 导入及其测试，不得扩展成其他旧格式入口。
3. **无兼容兜底。** 不为缺失的旧字段填默认值，不为旧枚举值做映射，不为旧文件位置/命名做探测，不保留已废弃 API 的适配或双实现；1.x 设置映射必须集中在导入器内并显式列出，不能渗入日常读写路径。`settings.json` 缺少当前字段时按当前默认值解码属于 patch/merge 契约，与读取旧字段无关。
4. **测试只覆盖当前契约和 1.x 导入。** 当前格式只验证创建、读写、拒绝非法输入和往返一致性；旧版只保留 1.x schema/设置夹具，验证一次性导入，不写其他历史版本的兼容测试。
5. **提交前自查。** 搜索 `legacy`、`compat`、`backward`、`deprecated`、`oldVersion`、`old*`、`v1`、`migration`、`version ==` 等关键词，确认新增代码中的旧格式逻辑只存在于一次性 1.x 导入器、对应测试和迁移文档中。

以下是 2.0.0 的初始契约：

- SQLite schema、索引、FTS5 trigram 表和触发器。
- `settings.json` 的 camelCase 字段、默认值和 patch/merge 语义。
- 数据目录：`<app_local_data>/<dev|prod>`、`storage.json` 锚点、自定义目录。
- `content_hash`：`blake3("<kind>:<content>")`。
- 图片文件名与 `resources/clipboard-images/{origin,thumbnails}` 分片路径。
- `updated_at`：表示内容最近一次被复用；备注、收藏、置顶、分组更新不得刷新。
- `.ecopastebak` 明文 ZIP 与加密容器格式。
- Bundle ID、文件关联扩展名与 UTI。

#### 5.1.1 兼容性代码的处理

- **只减不增，1.x 导入器除外。** 发现历史版本兼容、旧数据迁移、向后兼容逻辑、废弃 API 适配或仅为旧格式存在的冗余判断时，直接删除相关代码、测试、注释和文档；不保留“标记 deprecated 但继续维护”的中间状态。1.x 导入器是唯一例外，必须保持独立、一次性、可删除。
- **禁止模式。** 旧字段别名或双 json tag、旧枚举值映射、旧路径/文件名探测、旧格式双解析、按旧 `user_version` 或版本号放宽校验、新旧两套实现、仅为旧数据存在的夹具与测试，以及没有当前调用方的兼容包装 API。`internal/database/legacy.go`、`internal/settings/legacy.go` 和 `internal/app/legacy_migration.go` 中的旧格式读取只能服务于 1.x 导入，不得被日常读写路径调用。
- **删除不破坏当前功能。** 删除前确认调用方已使用当前契约；若调用方仍依赖旧行为，按当前契约重写调用方，而不是恢复兼容分支。
- **文档边界。** 历史版本沿革只写在 `docs/nsgo-migration/`；运行代码注释、README、CHANGELOG 不保留“兼容旧版”的开发要求或未发布版本的适配说明。

### 5.2 变更规则

- 2.0.0 发布前直接维护初始 schema，不新增 migration；正式发布后不回改已发布 migration，需要迁移时新增 migration。
- 改 schema 时同步检查所有 `SELECT`、`INSERT`、`UPDATE`、`bind` 和测试结构体。
- 修改 2.0.0 起的已发布数据契约时，按影响确定迁移、回滚和备份策略；不确定时先只读检测，不直接写。
- 设置写入使用临时文件 + rename 原子替换；数据库写入使用事务。

### 5.3 安全

- 禁止在日志、崩溃报告、测试快照中记录完整剪贴板内容、密码、token、私钥。
- 敏感内容识别与脱敏逻辑必须可测试；默认不采集私钥/密码类内容。
- 备份密码、Sparkle 私钥、签名证书不得进入仓库或 CI 日志。
- 开发版必须使用独立 bundle ID 和独立数据目录，禁止读写正式用户数据。
- 数据测试使用临时数据或 2.0.0 起的测试副本，不直接操作生产目录。

## 6. 测试与验收

### 6.1 自动检查

Go/NSGo 变更至少运行：

```bash
gofmt -l $(git ls-files --cached --others --exclude-standard '*.go')
go vet ./...
go test ./...
```

涉及并发、剪贴板监听、数据库 worker 时追加：

```bash
go test -race ./...
```

涉及 NSGo 视图、窗口或打包时追加：

```bash
nsgo check
nsgo test
nsgo build
```

旧栈不参与自动检查；不要为了跑旧检查而恢复旧前端或 Tauri 工程。

### 6.2 手工验收

自动检查不能替代 macOS 真机验收。至少覆盖：

- 冷启动、热启动、退出、重启。
- 全局快捷键唤起/隐藏、托盘、菜单。
- 文本/HTML/RTF/图片/文件复制与粘贴。
- 重复复制去重、点击粘贴无回环。
- 搜索长词/短词、收藏/置顶/备注/分组、清理。
- 预览、拖出、备注编辑、窗口固定/失焦隐藏。
- 权限允许/拒绝、自启、数据目录切换、备份导入导出。
- 深浅色、中文/英文、VoiceOver 基本可用。

### 6.3 完成定义

- 不把“编译通过”当作功能完成。
- 数据验收基于 2.0.0 的格式与当前功能，不要求旧版本互操作。
- 每个迁移项在 parity 清单中更新状态，并记录验证方式。
- 重要的功能取舍必须写明原因。

## 7. 迁移执行规则

- 按 `docs/nsgo-migration/03-migration-plan.md` 的阶段推进，一次只做一个垂直切片。
- 先数据契约，再剪贴板管线，再 UI，再发布链路。
- UI 需要对照旧实现时，查阅历史分支中的 `src/pages/` 与 `src/components/`，再按 parity 清单逐项验收。
- 旧栈仅在历史分支保留；新栈使用独立 bundle id 与数据目录。
- 本地旧栈参考已于 2026-11-29 删除；删除不代表 parity 或发布验收通过，未完成项继续按清单跟踪。
- 不为了迁移而盲目推翻已有业务逻辑；能复用规则、文案、数据结构的先复用。
- 可以提前分离通用能力并复用 NSGo 系统服务；Windows/Linux 的具体适配、构建与验收仍单独立项。
- 迁移中发现的隐藏耦合、行为差异和临时方案，记录到 `05-risk-register.md` 或对应任务。

## 8. 文档与决策

- 迁移相关事实写在 `docs/nsgo-migration/`，不要只留在聊天记录里。
- 功能完成情况更新 `04-feature-parity-checklist.md`。
- 新的架构取舍、依赖选择、桥接方案记录为 ADR 或迁移文档小节。
- 文档中的路径、命令、行为必须基于真实代码；不要凭空设计。
- 外部参考：
  - NSGo：<https://github.com/nsgo-dev/nsgo>
  - AppKit：<https://developer.apple.com/documentation/appkit>
  - Human Interface Guidelines：<https://developer.apple.com/design/human-interface-guidelines/>
  - Go：<https://go.dev/doc/>

## 9. 双语 Changelog 与 Release Notes

### 9.1 文件与版本状态

- `CHANGELOG.md` 是英文源文件，`CHANGELOG.zh-CN.md` 是简体中文镜像；两者必须逐版本、逐章节、逐条目对应。
- 版本标题统一为 `## [<version>](<url>) (<status>)`：英文状态使用 `Unreleased` 或 `YYYY-MM-DD`，中文使用 `未发布` 或同一日期。
- 2.0.0 在正式打 tag 前必须保持 `Unreleased` / `未发布`；发布时只把该版本状态改成实际日期，不改动条目内容。
- 2.0.0 之前的版本记录保留在 `pre-refactor-tauri-v2` 分支，不在当前分支补写或改写。
- 不再维护 `docs/releases/*.md`；发布说明与 appcast 更新说明统一从两个 Changelog 生成。

### 9.2 条目来源与顺序

- 新条目只能来自实际 Git 提交或 PR：英文使用提交标题，中文做对应翻译，并保留短哈希及完整链接。
- 只记录 `feat`、`fix`、`perf`、`revert` 等用户可见变更；`docs`、`chore`、`test` 和纯内部重构不进入 Changelog。
- 章节顺序固定为 `✨ Features`、`🐛 Bug Fixes`、`⚡️ Performance`、`⏪ Reverts`、`⚠️ Upgrade Notice`；中文标题按既有映射翻译。
- 不得新增、删除、改写或总结 Release Notes 中的条目；Release Notes 必须与对应 Changelog 版本完全一致。
- 新增版本时先改 `CHANGELOG.md`，再同步 `CHANGELOG.zh-CN.md`，最后运行校验。

### 9.3 校验

```bash
python3 scripts/check-changelog-sync.py
```

校验覆盖版本顺序、发布状态、章节数量与顺序、条目数量与类型、每个 Markdown 链接目标；只允许中文翻译不同，版本、提交链接和条目结构必须一致。

### 9.4 Release Notes 生成

- 发布说明由 `scripts/release-notes.sh` 生成，不手写、不另建发布说明文件。
- GitHub Release 使用 `--mode github --assets-dir cmd/ecopaste/build/releases`：英文 Changelog → 英文下载区 → `<hr>` → 中文 Changelog → 中文下载区。
- appcast 使用 `--mode appcast`：只输出双语 Changelog，不包含下载区，作为 `nsgo build -release-notes` 的输入。
- 下载区标题固定为 `Download based on your OS:` / `根据你的操作系统下载：`，表头随语言本地化：`| OS | Download |` / `| 操作系统 | 下载 |`，每行只列实际构建出的安装包。
- 同一操作系统的多个架构（如 macOS 的 Apple Silicon 与 Intel）在同一行用 `<br>` 并列，不虚构未构建的架构。
- 安装包 badge 必须链接到 `https://github.com/<repo>/releases/download/v<version>/<asset>`；不得虚构不存在的安装包、架构或下载链接。
- 发布工作流在打 tag 后调用脚本；脚本会拒绝仍标记为 `Unreleased` / `未发布` 的版本，必须先更新 Changelog 状态。

## 10. 通用协作

- 尊重 dirty worktree；不要回滚或覆盖非本轮改动。
- 需要动到已修改文件时先读清楚，再做最小改动。
- 发现与当前任务无关的 bug，不顺手修；在最终汇报中说明。
- 不提交构建产物、用户数据、日志、备份包或本地临时文件。
- 仓库内只保留 `AGENTS.md` 这一份 AI 指令文件，不恢复已移除的工具目录。
- 任务完成后汇报：做了什么、验证了什么、哪些未验证、下一步是什么。
