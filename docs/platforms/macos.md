# macOS 平台开发规则

> 适用范围：所有 macOS 相关代码、UI、系统集成、打包与验收。
> 全局架构、代码、Git、依赖、数据安全与协作规范见根目录 [`AGENTS.md`](../../AGENTS.md)；本文件只补充 macOS 专属约束，不重复全局规则。
> 当前状态：**现有构建与验收基线**，支持 Apple Silicon 与 Intel；Windows 平台见 [`windows.md`](./windows.md)，Linux 平台见 [`linux.md`](./linux.md)，跨平台改动不得改变 macOS 现有功能和行为。

## 1. 技术选型

- 使用 **Go + NSGo + AppKit**：NSGo 负责应用结构、状态、布局与事件编排；AppKit 负责原生控件、窗口与系统交互。
- 不使用 WebView、React、Ant Design、UnoCSS 或 CSS 实现 UI；不用 NSGo 通用 UI 组件替代 AppKit 控件。
- 能用 AppKit 系统控件表达时不自定义绘制；自定义视图只用于系统控件无法满足的卡片、预览等场景。
- NSGo 组件行为与 AppKit 冲突时，优先保留 AppKit 原生行为。
- NSGo macOS 后端要求 `CGO_ENABLED=0`，不引入需要 CGO 的依赖。
- NSGo 与图标依赖固定正式稳定 tag（当前版本以 `go.mod` 与 [`07-nsgo-upgrade-log.md`](../nsgo-migration/07-nsgo-upgrade-log.md) 为准），不使用 floating branch、`latest`、preview/beta 或伪版本。
- 自研前先查 NSGo 官方文档和源码；官方能力在语义、时序和原生体验上更合适时优先采用。

## 2. 目录与桥接边界

- AppKit/CoreGraphics 桥接统一放在 `internal/native/macos/`，是叶子层：不读数据库、不写设置、不依赖 UI。
- NSGo 能力不足时，在 `internal/native/macos/` 增加窄桥接，不在 `internal/ui/` 里堆平台细节。
- 桥接层只暴露业务需要的最小接口；不要让业务代码直接依赖 `core.Native` 的 props/命令细节。
- 业务模块不依赖 AppKit；平台能力通过消费方定义的窄接口注入。
- 不要在 AppKit 主线程执行长事务或阻塞操作。

## 3. AppKit UI 规范

### 3.1 原生优先

- **优先使用 AppKit 原生控件和系统能力。**
- 页面布局、文案、状态和交互顺序可参考历史分支中的 `src/`，但实现必须用 AppKit。
- 不要用 NSGo 通用 UI 组件替代 AppKit 控件；原生渲染与系统交互交给 AppKit。
- 偏好设置窗口内的展示型图标（导航、分组、状态、插图等）必须统一使用 [nsgo-icons-kubai](https://github.com/nsgo-dev/nsgo-icons-kubai)，保持整个窗口的图标风格一致。
- 剪贴板窗口的功能性图标统一使用 [nsgo-iconify](https://github.com/ayangweb/nsgo-iconify)，具体规则见 §3.2；设置窗口等非剪贴板区域的功能性图标继续优先使用 macOS 系统符号（SF Symbols 或系统控件）。不要为功能性图标引入 nsgo-iconify 之外的第三方图标库。

### 3.2 剪贴板窗口图标

- **功能性图标一律来自 nsgo-iconify**：剪贴板面板的工具栏、导航条、右键菜单、面板通知的关闭/操作等由应用设置的图标，不再新增 SF Symbols。
- **先查当前集合**：当前主集合为 Tabler，窗口 Pin 使用 Lets Icons。新增或替换图标时，先在当前已使用的集合中找语义最合适的图标；当前集合没有合适图标时，再到 nsgo-iconify 的其他集合中找。
- **等大、描边相同**：跨集合选图标必须与现有图标保持同一规格：24×24 viewBox、2px 描边、圆头圆角，16pt 下视觉重量接近；不要仅凭名称匹配，按实际功能语义选择。混合集合是有意接受的方案，但只允许在单个图标缺失时跨集。
- **统一渲染**：复用 `internal/native/macos/clipboard_icons.go` 的 `clipboardIconImage`，输出 1x/2x template `NSImage`；工具栏/导航/菜单保持 16pt，通知保持 13/14pt，由 AppKit 自动适配浅色/深色和 `contentTintColor`，不要另做两套图标资源。
- **不自行绘制**：不手写图标路径，不把 SVG 直接内联到业务代码；通过 nsgo-iconify 对应模块的访问器引用，并固定正式版本。
- **展示性图标不在此列**：空状态插图、通知状态图标、应用来源图标、文件类型图标等展示性图标继续使用 Kubai 或系统资源，不强行替换。
- **许可证与署名**：新增图标集前按 `AGENTS.md` §4 评估许可证；CC-BY 等要求署名的图标集必须更新根目录 `NOTICE`，并确认打包进入 `THIRD_PARTY_NOTICES.txt`。
- **设置窗口不适用**：设置窗口的功能性图标暂不纳入本规则，继续使用 macOS 系统符号；设置窗口展示图标仍使用 Kubai。

### 3.3 推荐映射

| 需求 | 首选 |
| --- | --- |
| 搜索 | `NSSearchField` |
| 分类/分段 | `NSSegmentedControl` |
| 下拉/排序 | `NSPopUpButton` |
| 开关 | `NSSwitch` |
| 按钮 | `NSButton` |
| 文本输入 | 统一 `textInput`（见 §3.7，复用 `drawSettingsInputChrome`） |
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

### 3.4 控件高度

- 以当前 `NSSwitch` 的实际高度（24pt，`settingsControlHeight`）作为设置窗口及同类表单内交互控件的统一高度基准。
- 快捷键录入框、自定义下拉等行内交互控件应与 Switch 同高；新增控件和修改现有控件时先核对实际 frame 高度，不凭视觉观感调整。
- 统一高度时不得破坏控件自身比例、图标间距、点击区域和交互体验；确需例外时在代码和迁移文档中说明原因。

### 3.5 原生体验

- 使用系统语义色、系统字体、系统间距和 `NSAppearance`，不要硬编码浅色/深色。
- 窗口、菜单、弹窗、工具栏、文件选择器、快捷键录入优先使用系统 API。
- 剪贴板面板使用 `NSPanel`，保持非激活、可成为 key、失焦隐藏等原生行为。
- 尊重系统减少动态效果、键盘导航、VoiceOver 和全键盘操作。
- 自定义视图必须提供 `accessibilityLabel`、`accessibilityRole`、`accessibilityHelp`。
- 改 UI 后必须实际操作主路径和边界，不能只靠编译通过。

### 3.6 交互状态过渡（Transition）

- 所有具有 Hover、Focus、Active 等交互状态的自定义控件，状态切换必须使用统一的 Transition 过渡，不允许直接跳变颜色、背景或描边。
- 唯一实现为 `internal/native/macos/transition.go`：`transition` 值在 `0..1` 之间按共享曲线逼近目标，`transitionFrameInterval`、`transitionEasing`、`transitionSnap` 等常量集中定义，任何人不得在组件内另写缓动函数或独立帧计时器。
- 颜色过渡统一用 `blendColors`（语义色之间插值）或 `fadeColor`（按透明度淡入淡出），不要硬编码中间色值。
- 新增自定义 Hover 状态的步骤：`newTransition(redraw)`（`redraw` 内调用 `setNeedsDisplay:`）；`mouseEntered:` 里 `setTarget(1)`；`mouseExited:` 里 `setTarget(0)`；视图销毁时调用 `stop()` 释放引用。需要立即切换时用 `snap`，不要另设定时器。
- 使用 AppKit 原生控件（`NSSwitch`、`NSSegmentedControl`、`NSButton` 等）时沿用系统自带的动画，不要重复实现；只有自定义绘制的交互区域才需要接入统一 Transition。
- 下拉菜单的选项列表由原生 `NSMenu` 负责，不自行实现；折叠状态的 `Select` / `NSPopUpButton` 交互区域必须接入统一 Transition。
- 过渡应自然、轻量，避免可感知的延迟或生硬切换，符合 macOS 原生交互体验；新增或修改交互控件时必须核对是否遗漏过渡。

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

### 3.10 快捷键设置与面板快捷键（2026-12-24）

- 设置窗口新增独立「快捷键」页（位于「交互」与「数据」之间的第 5 个 tab，共 7 个 tab），分为「全局快捷键」与「应用内快捷键」两区，动作统一注册在 `internal/shortcut/actions.go`。每行统一提供「绑定字段 / 恢复默认按钮（`<path>.reset`）/ 启用开关（`<path>.enabled`）」；加载值统一为 `presentation.SettingsValues.Shortcuts map[string]shortcut.Value`（`Binding`、`Default`、`Enabled`、`Custom`），设置页显示、实际生效与持久化共用同一份动作注册表和值。
- 全局快捷键沿用 `shortcuts.openClipboard` / `shortcuts.openPreference` 保存绑定，并由 `shortcuts.globalDisabled.<id>` 保存独立开关（旧版空串仍按“已停用但显示默认绑定”读取）；应用内快捷键保存为 `shortcuts.app.<action>` 的 `shortcut.Override{Binding, Disabled}`。可自定义动作（全局 2 项及应用内 `paste`、`copy`、`copyPlain`、`open`、`favorite`、`pin`、`note`、`search`、`pinWindow`、`newGroup`、`shortcutHelp`）可录制新绑定，停用后保留绑定且允许继续改键；固定动作 `activate`、`preview`、`delete`、`pasteNth` 的绑定字段只读灰显（`ShortcutFixed` 提示），仍保留独立开关与恢复默认。绑定修改不再通过空值清空；校验统一经 `shortcut.NextGlobal` / `shortcut.NextOverride`（仅启用项参与冲突，含 `pasteNth` 数字键族与全局/应用内互斥），冲突返回 `error.shortcutInUse`；被停用的全局快捷键不会注册。
- 面板 `internal/native/macos/panel_keymap.go` 持有生效键位（props `"shortcuts"` → `setPanelShortcuts`），`table_keys.go` 的 `historyKeyActionWith`、搜索框按键、预览导航、右键菜单快捷键与快捷键帮助弹层都按该键位实时求值（禁用的动作不绑定并显示已停用）；修改设置后经 `history.updates` 刷新面板并热重绑，无需重启。
- 默认删除键保持平台习惯：macOS 固定删除动作为 `Backspace`（其它平台为 `Delete`），可通过设置页开关整体启用或停用；搜索框为空时删除动作可删除选中项，查询非空时 Backspace/Delete 留给文本编辑。
- 历史行底部详情行在收藏/置顶标记后追加 12pt 填充小图标（`table_row.go` 的 `rowFavoriteTag`/`rowPinnedTag`，颜色随行选中态取详情墨色，长详情文本为其预留宽度截断），「全部」列表即可辨认标记；切换收藏/分组列表时选中首行并回到内容偏移 0（保留列表顶部内边距，不隐藏顶部间距）。
- 「交互 → 打开面板」新增「合并分类栏到搜索栏」开关（`clipboard.window.compactCategories`，默认关闭）：开启且没有自定义分组时不再显示胶囊窗口，改在搜索框右侧显示全部（`clipboardIconClipboard`）与收藏（`clipboardIconStarFilled`）两个图标并高亮当前集合；存在自定义分组时保留胶囊栏。实现见 `panel_collections.go`（`compactCollections`、`navVisible`、`updateCollectionButtons`、`syncCompactCategories`）、`panel_layout.go` 的 `layoutHeaderFor`（为两个图标预留约 56pt，搜索框相应收窄）、`panel_placement.go`（只在胶囊可见时预留导航高度）、`panel_surface.go`（按 `navVisible` 显隐并同步位置）；设置变化经 props `"compactCategories"` 原地生效，不重建面板。
- 删除条目确认框改为与删除分组一致的 panel-aware 流程：`confirmDelete()` 在面板可见时用 `newAlert` + `presentPanelAlert` 将 `NSAlert` 置于浮动面板之上并抑制失焦隐藏，修复确认框被 level 25 浮动面板遮挡导致首次点击无效的问题。

## 4. 系统能力与平台限制

以下能力属于 macOS 平台层，共享业务模块不得直接依赖；未来平台应在自己的适配层重新实现，不复制 AppKit 视图：

- 剪贴板同步读写：`NSPasteboard` 多表示读取、文件 URL、写回后立即读取 `changeCount` 再发送 Cmd+V；NSGo 异步剪贴板 API 不替代该时序。
- 权限与粘贴：AX 同步探针、完全磁盘访问判定、`tccutil` 重置和 CGEvent 按键注入；即时权限复核与输入注入之间不插入异步查询。
- 面板与窗口：非激活 `NSPanel`、失焦策略、固定窗口、`NSScreen` 枚举与窗口 frame 读写；打开位置、拖拽落点等纯策略复用 `internal/presentation`。
- 通知渲染：`NoticeAction` 回调在主线程执行，`NoticeHandle` 持有 host/epoch 生命周期，继续留在 `internal/native/macos`。
- 原生对话框与文件面板：`NSAlert` accessory、`NSSecureTextField`、复用 `NSOpenPanel`/`NSSavePanel` 实例并以 sheet 附着到触发窗口（无可用窗口时回退 app-modal），工作线程通过主线程桥接等待结果，主线程调用使用异步 completion。
- 应用发现与图标：`NSWorkspace`/`NSRunningApplication` 枚举、bundle 解析和图标栅格化；公共数据契约是 `sourceapp.AppInfo`。
- 单实例与窗口状态：`flock` + `SIGUSR1`、AppKit screen points；开发/正式数据根由 `.app/Contents/MacOS`、bundle ID 与开发构建标记决定。
- 托盘、菜单、主题和更新：使用 NSGo desktop/core 服务；NSGo v0.7.0 内置更新器接管检查、签名验证、下载、安装与重启，平台层只保留菜单角色。
- 文件图片元数据：`storage.ImagePixelSize` 使用标准解码器，不依赖 AppKit，可继续作为共享能力复用。

## 5. 数据、身份与发布

- 数据根：`~/Library/Application Support/com.ayangweb.eco-paste/<dev|prod>`，其中 `<dev|prod>` 是构建身份对应的环境目录；`storage.json` 锚点指向真实数据根，支持自定义目录。测试用 `ECOPASTE_HOME` 指向临时目录，禁止读写正式数据。
- 开发版必须使用独立 bundle ID 和独立数据目录；正式版 bundle ID 为 `com.ayangweb.eco-paste`，开发版为 `com.ayangweb.eco-paste.dev`。
- `storage.Mode` 由 `.app/Contents/MacOS`、bundle ID 和开发构建标记决定；不要绕过或硬编码环境判断。
- 文件关联：`.ecopastebak`，UTI `com.ayangweb.eco-paste.backup`，role `editor`，conforms `public.data`。
- 构建与打包配置在 `cmd/ecopaste/nsgo.yaml`；`LSUIElement`、`CFBundleAllowMixedLocalizations` 等 Apple 配置保持现有注释说明的语义。图标资源使用 NSGo 约定文件名，`nsgo.yaml` 不写 `icon` 配置：`cmd/ecopaste/assets/AppIcon.icon` 是 Icon Composer 文档（macOS 与未来 iOS/watchOS 共用；`icon.json` 定义蓝色底色与 `Assets/glyph.png` 白色字形图层），`cmd/ecopaste/assets/AppIcon.icns` 由 `.icon` 编译生成，作为旧版 Xcode `actool` 不支持 `.icon` 时的回退并配置为 `macos.dmg_icon`（DMG 卷图标）；Windows 使用 `assets/IconWindows.png`，Linux 使用 `assets/IconLinux.png`。未来接入 Android 时在 `nsgo.yaml` 增加 `icon.android`（自适应前景/背景或独立 PNG），不新增通用 `icon.png`。
- 更新由 NSGo v0.7.0 内置更新器负责：读取签名的 `nsgo-update.yaml` 清单，下载 DMG 并校验大小、SHA-256、`codesign --verify --deep --strict`、Bundle ID/Team ID 与更高 build，退出时替换应用。`scripts/release-notes.sh --mode appcast` 生成的双语 Changelog（不含下载区）作为 `nsgo build -release-notes` 的输入，长说明会写入 `nsgo-update-notes-*.md`。
- **历史兼容**：`v2.0.0`（NSGo v0.6.0 + Sparkle）用户仍通过同路径的 `appcast-macos_<arch>.xml` 和 `SUPublicEDKey` 升级。保持 `updates.key`、`NSGO_UPDATES_KEY` 不变与 `legacy_appcasts: true`，直到旧版用户迁移完成；不得在依赖升级中生成或替换密钥。核实结论见 [25-updater-signing-migration.md](../nsgo-migration/25-updater-signing-migration.md)。
- 更新签名私钥（`NSGO_UPDATES_KEY`）、签名证书与备份密码不得进入仓库或 CI 日志；CI 在发布前运行 `nsgo publish preflight updates cmd/ecopaste` 校验清单签名、包摘要和 legacy appcast。

## 6. 构建与验证

- 全局 Go 检查按 `AGENTS.md` §6.1 执行。
- 涉及视图、桥接或打包配置时运行：

```bash
task check
nsgo test cmd/ecopaste
nsgo build -target macos_arm64,macos_x64 cmd/ecopaste
```

`task check` 等价于 `nsgo check -target macos_arm64,macos_x64 cmd/ecopaste`。

- 本地开发与构建：

```bash
task dev        # 开发模式，开发身份，Alt+C 打开剪贴板面板
task build-dev  # 开发身份应用，产物在 build/dev/
task build      # 正式身份 macOS 应用
task size       # 统计双架构应用与 DMG 体积
```

- 每次构建、运行和测试使用开发 bundle ID 与独立数据目录，不操作用户正式数据。
- 提交前运行 `task verify`（changelog + fmt + vet + test）。
- 依赖升级时，除 `AGENTS.md` §4.2 的通用位置外，还要同步 `cmd/ecopaste/nsgo.yaml`、`07-nsgo-upgrade-log.md` 顶部当前版本、`docs/nsgo-migration/README.md` 与各模块文档中的当前依赖表述，以及 README/CONTRIBUTING/CI 的 NSGo CLI 与 Go 版本。

## 7. 手工验收

自动检查不能替代 macOS 真机验收。至少覆盖：

- 冷启动、热启动、退出、重启。
- 全局快捷键唤起/隐藏、托盘、菜单。
- 文本/HTML/RTF/图片/文件复制与粘贴。
- 重复复制去重、点击粘贴无回环。
- 搜索长词/短词、收藏/置顶/备注/分组、清理。
- 预览、拖出、备注编辑、窗口固定/失焦隐藏。
- 权限允许/拒绝、自启、数据目录切换、备份导入导出。
- 深浅色、中文/英文、VoiceOver 基本可用。
- 改 UI 后实际操作主路径和边界，不能只靠编译通过。
- 发布前另行验收签名安装包的登录项、检查更新提示、legacy appcast（v2.0.0 升级路径）与 `nsgo-update.yaml` 发布链路。

## 8. 参考文档

- [AppKit](https://developer.apple.com/documentation/appkit)
- [Human Interface Guidelines](https://developer.apple.com/design/human-interface-guidelines/)
- [NSGo](https://github.com/nsgo-dev/nsgo)
- [跨平台架构准备](../nsgo-migration/15-cross-platform-foundation.md)
- [剪贴板图标集](../nsgo-migration/17-clipboard-icon-set.md)
- [NSGo 升级记录](../nsgo-migration/07-nsgo-upgrade-log.md)
