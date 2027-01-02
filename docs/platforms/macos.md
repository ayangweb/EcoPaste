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

- 最低支持 macOS 13；通过 purego 调用 macOS 14+ 新增的 AppKit/Foundation selector 前必须先用 `respondsToSelector:` 检测并提供等效回退，禁止无条件发送高版本 selector（否则会抛出 `NSInvalidArgumentException` 直接终止进程，见 [风险登记 R-04 / 6.1](../nsgo-migration/05-risk-register.md#61-已确认的崩溃根因)）。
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
- 外边框的交互状态统一由 `internal/native/macos/input_chrome.go` 的 `inputChrome` 管理：组件通过 `newInputChrome(view, field)` 把内部输入控件绑定到绘制边框的外层视图，内部输入框获得/失去焦点时由它自动同步 Focus；非文本型输入（如快捷键录入）用 `newInputChrome(view, 0)` 并手动调用 `syncFocus`。组件自身不得再各自维护焦点监听或另一套 Hover/Focus 过渡。所有输入必须通过 `suppressNativeFocusRing` 关闭 AppKit 原生焦点环（`newInputChrome` 绑定字段时已自动处理，搜索框等未接入 `inputChrome` 的输入也需显式调用），焦点态只由 `drawSettingsInputChrome` 的描边呈现，不得让系统蓝色焦点框叠加在自定义样式上；关闭原生焦点环不得影响键盘输入、光标与焦点切换。系统 `NSAlert` 内嵌字段保持系统弹窗样式。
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
- `settings_info_button` 的 “?” 提示按钮属于行内提示控件，不参与胶囊层级。权限状态胶囊属于状态控件，不套用按钮变体，但必须复用 `settingsControlHeight`、字号、图标与内边距等共享度量，保持 24pt 高度并与相邻控件对齐。
- `settings_button_test.go` 校验度量、变体分配和点击分发；新增或调整设置页按钮时同步更新该测试的按钮数量与变体统计。

## 4. 系统能力与平台限制

以下能力属于 macOS 平台层，共享业务模块不得直接依赖；未来平台应在自己的适配层重新实现，不复制 AppKit 视图：

- 剪贴板同步读写：`NSPasteboard` 多表示读取、文件 URL、写回后立即读取 `changeCount` 再发送 Cmd+V；NSGo 异步剪贴板 API 不替代该时序。当剪贴板仅提供 `public.url`、`WebURLsWithTitlesPboardType` 或 `Apple URL pasteboard type` 且没有纯文本、图片或文件表示时，回退提取 URL 作为文本表示；保留多种格式开关开启时，同一快照读取到的多表示交给共享 `clipboard.Service` 分别写入独立历史记录；默认关闭时仍按固定优先级只保留最具体的一种。
- 权限与粘贴：AX 同步探针、完全磁盘访问判定、`tccutil` 重置和 CGEvent 按键注入；即时权限复核与输入注入之间不插入异步查询。
- 面板与窗口：非激活 `NSPanel`、失焦策略（窗口失去焦点与可见期间的全局外部鼠标按下监听，不依赖辅助功能权限）、固定窗口、`NSScreen` 枚举与窗口 frame 读写；打开位置、拖拽落点等纯策略复用 `internal/presentation`。
- 通知渲染：`NoticeAction` 回调在主线程执行，`NoticeHandle` 持有 host/epoch 生命周期，继续留在 `internal/native/macos`。
- 原生对话框与文件面板：`NSAlert` accessory、`NSSecureTextField`、复用 `NSOpenPanel`/`NSSavePanel` 实例并以 sheet 附着到触发窗口（无可用窗口时回退 app-modal），工作线程通过主线程桥接等待结果，主线程调用使用异步 completion。
- 应用发现与图标：`NSWorkspace`/`NSRunningApplication` 枚举、bundle 解析和图标栅格化；公共数据契约是 `sourceapp.AppInfo`。
- 单实例与窗口状态：`flock` + `SIGUSR1`、AppKit screen points；开发/正式数据根由 `.app/Contents/MacOS`、bundle ID 与开发构建标记决定。
- 托盘、菜单、主题和更新：使用 NSGo desktop/core 服务；NSGo v0.8.0 内置更新器接管检查、签名验证、下载、安装与重启，平台层只保留菜单角色。
- 文件图片元数据：`storage.ImagePixelSize` 使用标准解码器，不依赖 AppKit，可继续作为共享能力复用。

## 5. 数据、身份与发布

- 数据根：`~/Library/Application Support/com.ayangweb.eco-paste/<dev|prod>`，其中 `<dev|prod>` 是构建身份对应的环境目录；`storage.json` 锚点指向真实数据根，支持自定义目录。测试用 `ECOPASTE_HOME` 指向临时目录，禁止读写正式数据。
- 开发版必须使用独立 bundle ID 和独立数据目录；正式版 bundle ID 为 `com.ayangweb.eco-paste`，开发版为 `com.ayangweb.eco-paste.dev`。
- macOS 发布使用固定的自签名代码签名证书（CN `EcoPaste Code Signing`）签名，不依赖 Apple Developer 会员：`scripts/macos-signing-cert.sh` 生成一次，`MACOS_SIGNING_CERTIFICATE`（p12 base64）与 `MACOS_SIGNING_CERTIFICATE_PASSWORD` 存入 GitHub Actions secrets；`.github/workflows/release.yml` 在临时钥匙串导入证书后以 `nsgo build -sign "EcoPaste Code Signing"` 构建，并校验两个架构的指定要求都是 `identifier "com.ayangweb.eco-paste" and certificate …` 且彼此一致。证书私钥不进入仓库；更换证书会让所有用户的辅助功能与完全磁盘访问授权失效一次。
- 本地 `task build` / `task build-dev` 保持临时签名：NSGo v0.8.0 对非商店 macOS 包默认不签名，Taskfile 在 macOS 显式传入 `-sign -` 做 ad hoc 签名；`sign.identity` 不写入 `nsgo.yaml`，只有发布 CI 通过 `-sign` 使用固定证书，避免本地没有证书时构建失败。方案、限制与验证见 [27-macos-code-signing.md](../nsgo-migration/27-macos-code-signing.md)。
- `storage.Mode` 由 `.app/Contents/MacOS`、bundle ID 和开发构建标记决定；不要绕过或硬编码环境判断。
- 文件关联：`.ecopastebak`，UTI `com.ayangweb.eco-paste.backup`，role `editor`，conforms `public.data`。
- 构建与打包配置在 `cmd/ecopaste/nsgo.yaml`；`LSUIElement`、`CFBundleAllowMixedLocalizations` 等 Apple 配置保持现有注释说明的语义。图标资源使用 NSGo 约定文件名，`nsgo.yaml` 不写 `icon` 配置：`cmd/ecopaste/assets/AppIcon.icon` 是 Icon Composer 文档（macOS 与未来 iOS/watchOS 共用；`icon.json` 定义蓝色底色与 `Assets/glyph.png` 白色字形图层），`cmd/ecopaste/assets/AppIcon.icns` 由 `.icon` 编译生成，作为旧版 Xcode `actool` 不支持 `.icon` 时的回退并配置为 `macos.dmg_icon`（DMG 卷图标）；Windows 使用 `assets/IconWindows.png`，Linux 使用 `assets/IconLinux.png`。未来接入 Android 时在 `nsgo.yaml` 增加 `icon.android`（自适应前景/背景或独立 PNG），不新增通用 `icon.png`。
- 更新由 NSGo v0.8.0 内置更新器负责：读取签名的 `nsgo-update.yaml` 清单，下载 DMG 并校验大小、SHA-256、`codesign --verify --deep --strict`、Bundle ID/Team ID 与更高 build，退出时替换应用。`scripts/release-notes.sh --mode appcast` 生成的双语 Changelog（不含下载区）作为 `nsgo build -release-notes` 的输入，长说明会写入 `nsgo-update-notes-*.md`。
- **历史兼容**：`v2.0.0`（NSGo v0.6.0 + Sparkle）用户仍通过同路径的 `appcast-macos_<arch>.xml` 和 `SUPublicEDKey` 升级。保持 `updates.key`、`NSGO_UPDATES_KEY` 不变与 `legacy_appcasts: true`，直到旧版用户迁移完成；不得在依赖升级中生成或替换密钥。核实结论见 [25-updater-signing-migration.md](../nsgo-migration/25-updater-signing-migration.md)。
- 更新签名私钥（`NSGO_UPDATES_KEY`）、签名证书与备份密码不得进入仓库或 CI 日志；CI 在发布前运行 `nsgo publish preflight updates cmd/ecopaste` 校验清单签名、包摘要和 legacy appcast。

## 6. 构建与验证

- 全局 Go 检查按 `AGENTS.md` §6.1 执行。
- 涉及视图、桥接或打包配置时运行：

```bash
task check
nsgo test cmd/ecopaste
nsgo build -sign - -target macos_arm64,macos_x64 cmd/ecopaste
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
- 快捷键设置与动态帮助：独立“快捷键”页的全局/窗口两区、逐项启用与自定义、序号粘贴/预览/关闭及首尾跳转/翻页（含 Home/End、PageUp/PageDown 与 Command+↑/↓ 别名）固定不可录制，选择上一项/下一项与上一个/下一个集合（默认 ↑/↓/←/→）可逐项启用并自定义（支持单字母如 WASD、J/K，搜索框聚焦时字母仍用于输入），删除快捷键禁用与自定义；底部快捷键帮助弹层随当前配置过滤禁用项并显示自定义键位；按住修饰键不再显示 Hints 徽标。
- 文本/HTML/RTF/图片/文件复制与粘贴。
- 重复复制去重、点击粘贴无回环。
- 搜索长词/短词、收藏/置顶/备注/分组、清理；分组栏横向滚动、普通鼠标滚轮、切换集合时前后各一个相邻项的最小揭示、窄窗口选中项优先、首尾无额外空白、手动滚动保持与固定新建按钮；列表或空搜索框（包括点击搜索与 Command+F 聚焦后）左右键循环切换集合，输入后左右键移动光标，清空后恢复切换；搜索文本选区、IME 组合、编辑器、预览与弹层保留左右键；在快捷键设置中把选择上一项/下一项与上一个/下一个集合改录为 J/K 与 Control+PageUp/Control+PageDown 后，列表与预览按新键导航，搜索框聚焦时字母仍输入且组合键可切换集合，原方向键不再触发导航。
- 预览、拖出、备注编辑、窗口固定/失焦隐藏。
- 权限允许/拒绝、自启、数据目录切换、备份导入导出。
- 深浅色、中文/英文、VoiceOver 基本可用。
- 改 UI 后实际操作主路径和边界，不能只靠编译通过。
- 发布前另行验收签名安装包的登录项、检查更新提示、legacy appcast（v2.0.0 升级路径）与 `nsgo-update.yaml` 发布链路。
- 签名升级：用同一把固定证书连续构建两个不同 build 的版本，确认指定要求一致、覆盖安装后辅助功能与完全磁盘访问保持；同时确认首次从临时签名版本升级需要重新授权一次的限制。

## 8. 参考文档

- [AppKit](https://developer.apple.com/documentation/appkit)
- [Human Interface Guidelines](https://developer.apple.com/design/human-interface-guidelines/)
- [NSGo](https://github.com/nsgo-dev/nsgo)
- [跨平台架构准备](../nsgo-migration/15-cross-platform-foundation.md)
- [剪贴板图标集](../nsgo-migration/17-clipboard-icon-set.md)
- [NSGo 升级记录](../nsgo-migration/07-nsgo-upgrade-log.md)
