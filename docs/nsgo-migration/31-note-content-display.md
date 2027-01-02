# 备注显示模式

## 需求与选择

Issue #1340 的场景是多个不同内容使用相同备注后，列表只展示备注，难以区分目标记录。420pt 面板继续沿用现有单列内容布局，在原内容与类型/时间之间增加独立的次级备注区，避免新增两列挤压文本、图片和文件名。

“交互 → 内容处理 → 备注显示”以一个下拉提供三种互斥模式：

- `both`（“同时显示原内容与备注”）：始终展示现有原内容预览，再显示独立备注；悬停不替换内容，也不改变行高。
- `hover`（默认，“悬停时显示原内容”）：平时显示备注，移入后显示原内容，移出恢复备注；条目宽度由列表决定，备注与原内容各自计算高度，切换时交叉淡化并同步平滑调整行高。
- `only`（“仅显示备注”）：有备注时以备注替代原内容，悬停也不替换。文本、颜色、图片、单图片文件与多文件使用相同规则；无备注仍显示原内容。

唯一当前设置路径是 `clipboard.content.noteDisplay`。设置存储使用现有默认值合并、严格枚举校验与原子写回，不增加格式别名或数据库变更；独立的悬停开关及其当前字段已删除。用途说明通过标题旁问号展示，不占用常驻说明行。仅在既有一次性 1.x 导入器中，将当时的悬停偏好映射为 `hover` / `only`；日常设置不识别旧字段。

## 渲染与边界

- `presentation.HistoryNoteReplacesContent` 集中定义三模式对原内容的可见性，两套 UI 的测量与渲染共同使用；原内容继续使用已有文本、颜色、图片、单图片文件与多文件渲染器，仅消费应用层已处理和脱敏的 `HistoryRow`。
- 三种模式共用轻量备注区：13pt `Tabler.Note` 图标、中性低对比背景、左右 8pt / 上下 4pt 内边距、6pt 圆角与 6pt 图文间距；正文使用 12pt 常规字重、15pt 行高。macOS 使用原生 `NSBox` 与文本/图像控件，Windows/Linux 使用 NSGo 原生容器。选中时文字和图标服从选择前景，背景同步调整；不增加另一套强调色。
- `both` 的独立备注位于原内容之后，间隔 6pt，最多显示 `min(TextMaxLines, 2)` 行；紧凑/标准/宽松密度对应 1/2/2 行，长备注尾部省略，备注到 metadata 沿用 6pt。备注区自身为 23pt 或 38pt 高，空白备注不增加区域或间距。`hover` / `only` 按原有 `TextMaxLines` 展示备注，`only` 不预留隐藏的原内容高度。
- `presentation.HistoryNotePreview` 仅将 `both` 摘要的换行和连续空白压成空格；移除可视的“备注：”前缀，以图标和背景区分角色，辅助功能标签保留本地化备注语义及全文。`both` / `only` 提供保留换行的全文 tooltip，`hover` 不注册与原内容展开竞争的 tooltip。保存的备注和复制、粘贴、拖拽内容不改变。
- macOS 将显示模式纳入高度缓存键，测量与布局同时计入独立备注，跳过此模式下不需要的悬停变体。复用 cell 时明确清空/隐藏备注，并同步选中态、搜索高亮与原生背景样式。
- macOS 刷新期间暂时允许原生选区为空，刷新后按事先捕获的稳定 ID 恢复，再恢复选区策略，避免 AppKit 在行高或内容重载中自动改选首行。真实挂载并显示的窗口测试覆盖非首行、80 行列表中滚动后的第 46 行、全部模式切换、有序与空多选，并检查不发送错误的选择事件。
- Windows/Linux 使用共享 NSGo 行布局，在原内容之后追加同样的备注区；运行时切换只刷新展示，不清空搜索、当前行或有序多选。
- 不修改备注编辑、自动收藏、内容复用时间、预览窗口与数据库字段。

## 悬停尺寸与过渡

- 两种内容均按同一个固定内容列宽布局。图片只在该列和最大图片高度内等比适配，不参与决定条目宽度；macOS 保留传统纵向滚动条的占位，避免行高跨越可滚动阈值时改变内容列宽。
- macOS 缓存备注与原内容两个独立高度端点及各自文本测量，当前行高按悬停进度插值，不再取两者的最大值。原生备注、原内容保持挂载，由既有共享 `transition` 同步控制透明度和 `NSTableView` 行高；不重载悬停 cell，不叠加另一套隐式高度动画。内容顶部对齐，收缩过程裁剪在 metadata 上方，来源图标和 metadata 只保留一份。
- Windows/Linux 的两层内容占用相同列宽，各自保留自然布局；当前层贡献高度，另一层绝对定位并裁剪。使用 NSGo 官方 180ms easeOut 布局动画与相同曲线的透明度动画，后续条目同步移动。隐藏层不接收鼠标，并从辅助功能树隐藏。
- 快速移入移出从当前进度反向；macOS 动画按稳定条目 ID 管理，刷新、重排和翻页保持进度，改宽重新测量两个端点；删除条目、切换模式、关闭面板会停止对应动画。内部行高变化不重新判断鼠标悬停归属，避免静止指针在收缩时反复切换目标。
- macOS 共享驱动先推进同一帧的全部过渡值，再批量更新相关行高，避免列表底部在“旧条目收缩、新条目展开”之间短暂缩短文档并钳制滚动位置。减少动态效果时先展开新目标，再收缩旧目标，同样保持滚动稳定。
- 尊重系统减少动态效果：开启时直接应用内容与高度。Windows/Linux 在动画过程中才开启该选项时，淡化立即结束，已经交给 NSGo 的布局动画最多完成剩余的 180ms；后续悬停直接切换。

## 2027-01-01 验证

宿主为 macOS 27.3（26C62）、Apple Silicon；Go 1.27.5、NSGo 0.8.0，常规检查使用 `CGO_ENABLED=0`。

- `task verify` 通过：Changelog、格式、全量 vet 和全量 Go 测试。
- `CGO_ENABLED=1 task race` 全量通过。
- 设置测试覆盖默认值、缺省字段、三种合法模式、持久化、非法类型/枚举拒绝、其它设置保留，以及一次性 1.x 悬停偏好映射；app 与 desktopapp 接线和设置通知均有测试。
- 原生与共享列表测试覆盖所有内容类型、空白/多行/长备注、悬停显隐、明暗与选中颜色、搜索高亮，以及热切换保留搜索与多选；macOS 另外覆盖独立行高端点、测量与缓存失效、单元格复用清理、底部滚动稳定，以及首帧前快速掠过多条目后取消/关闭的动画引用释放。共享 headless 测试覆盖中间帧的透明度/高度/后续条目位置同步、快速逆转和减少动态效果。
- 两套设置页测试覆盖内容处理四行顺序、中英文三个选项、准确设置路径，以及问号帮助默认关闭、悬停/聚焦展示和无多余状态行。
- `task check` 与 `task build-dev` 通过 macOS arm64/x64 检查及独立开发身份构建。隔离 AppKit 夹具使用生产 Panel/SettingsView 和内存合成数据，在英文浅色、中文深色实际操作三项下拉并完成 `hover → both → only → hover`，核对原内容与独立备注、仅备注替换、第二行选中及搜索保持；未接入采集服务、数据库或系统剪贴板。
- Windows/Linux amd64、arm64 的 `CGO_ENABLED=0 go build ./cmd/ecopaste` 通过；对应共享包 vet 通过。交叉编译与 headless 测试不代表目标桌面运行验收。

## 2027-01-02 悬停验收

本节保留 PR 原悬停改动的验收事实；后续备注视觉优化的验证范围见文末。

最终修复后再次通过 `CGO_ENABLED=0 task verify`、`CGO_ENABLED=1 task race`、`CGO_ENABLED=0 task check` 与 `CGO_ENABLED=0 task build-dev`。

使用独立身份、内存合成数据的 AppKit 窗口实际移动鼠标并操作生产 Panel：中文浅色覆盖长原文展开、长备注收缩、宽图、高图、小图、多文件、颜色与移出恢复；深色覆盖长文本、宽图、高图及传统滚动条跨越溢出阈值。记录的每种视口宽度内条目宽度保持一致，高度和内容透明度使用相同进度；原生窗口录屏保存在仓库外。该夹具未启动采集服务、访问数据库或修改系统剪贴板。

原有模式与设置截图随本任务 PR 提供。Windows/Linux 桌面运行、Intel Mac 运行、VoiceOver 与真实跨应用复制/粘贴未在本轮验收，不能以构建通过代替。

## 2027-01-02 备注视觉调研与优化

PR #1610 的备注已有独立显示模式，但与普通预览和类型/时间文字接近。调研以官方仓库的固定提交为依据，区分真实备注实现与列表层级类比：

| 参考 | 实际实现与取舍 |
| --- | --- |
| [CopyQ 备注控件](https://github.com/hluk/CopyQ/blob/95d8f8ccecdd098dc25be63ff7bef62408f61f64/plugins/itemnotes/itemnotes.cpp#L68-L130)、[指示条](https://github.com/hluk/CopyQ/blob/95d8f8ccecdd098dc25be63ff7bef62408f61f64/plugins/itemnotes/itemnotes.cpp#L178-L199) | 真实备注与原内容分别布局，以缩进、半透明竖条和可选图标建立区别；采用独立区域的思路，不照搬其自然增高布局。 |
| [PasteBar 备注入口](https://github.com/PasteBar/PasteBarApp/blob/5494e48c5f70fe7530d40429b0f645b85aecbbdb/packages/pastebar-app-ui/src/pages/components/Dashboard/components/ClipCard.tsx#L969-L1010)、[备注浮层](https://github.com/PasteBar/PasteBarApp/blob/5494e48c5f70fe7530d40429b0f645b85aecbbdb/packages/pastebar-app-ui/src/components/atoms/tooltip-notes/index.tsx#L29-L112) | 真实备注使用标题旁小会话图标及有边框、主题背景和尺寸上限的全文浮层；采用语义图标和全文按需阅读，列表仍直接显示备注，避免只剩图标而难以发现内容。 |
| [Maccy 列表标题](https://github.com/p0deje/Maccy/blob/4f63376667ef8f104f3e211d615551b1983df0ef/Maccy/Views/ListItemTitleView.swift#L8-L23)、[选择样式](https://github.com/p0deje/Maccy/blob/4f63376667ef8f104f3e211d615551b1983df0ef/Maccy/Views/ListItemView.swift#L121-L136) | 列表层级类比，此路径没有附加备注：单行标题受限、选择前景与系统强调背景配合；采用受限高度和选中对比原则，不将中间省略用于备注句子。 |
| [Joplin compact 列表](https://github.com/laurent22/joplin/blob/bfa65da86c9860df12062cbf652d927e47a6d381/packages/lib/services/noteList/defaultListRenderer.ts#L35-L185) | 笔记列表层级类比，默认 compact 渲染器没有附加备注区：语义图标靠近标题，hover/selected 使用主题色；采用语义标识与主题状态协同，不声称其默认列表展示备注或多行摘要。 |

通过浏览器实际查看了 PasteBar 官方[浅色截图](https://github.com/PasteBar/PasteBarApp/blob/5494e48c5f70fe7530d40429b0f645b85aecbbdb/assets/screenshots/9.pastebar-saved-clip-emails.png)与[深色截图](https://github.com/PasteBar/PasteBarApp/blob/5494e48c5f70fe7530d40429b0f645b85aecbbdb/assets/screenshots/15.pastebar-saved-clip-types-dark.png)：可见标题旁会话图标及分层表面。图片是仓库保留的 2024 年素材，只说明当时视觉；当前参数由上述源码确认。其他参考只核对源码与官方文档，未运行应用，不据此声称完成其交互或明暗主题目测。

EcoPaste 因此使用中性轻底与小图标建立备注身份，限制摘要行数，保持原内容、备注、metadata 的层级；保留三模式、默认值和既有悬停过渡。背景、图标与文字共同参与测量、选中配色、搜索高亮、复用清理、裁剪及透明度更新，避免悬停时背景残留或覆盖原内容。

最终保留 13pt Tabler 线框图标，验证基于该版本重新执行：

- `CGO_ENABLED=0 task verify` 通过，包含 Changelog、格式、全量 vet 和全量 Go 测试；`task check` 与 `task build-dev` 通过 macOS arm64/x64 检查及独立开发身份构建。
- Windows/Linux amd64、arm64 的 `CGO_ENABLED=0 go vet ./internal/desktopui ./internal/presentation` 与入口交叉构建全部通过。`CGO_ENABLED=0 nsgo test cmd/ecopaste` 命令通过，入口未声明 NSGo 测试（0 tests），不计作功能覆盖。
- 原生与共享测试覆盖 320/420/560pt 宽度、中英文及长词/多行、显示密度、选中与主题、搜索高亮、全文 tooltip、辅助功能语义去重、复用清理和悬停裁剪/透明度；装饰背景与图标不重复提供全文 tooltip 或辅助功能标签。
- 隔离生产 AppKit 窗口的实际操作检查了 Tabler 版本 `both` 深浅主题、宽窄布局及点击/键盘选择；最终版本另生成覆盖中英文、深浅主题、三模式与文字/长备注/媒体场景的 36 组原生截图，并复核下方中英文深浅主题的 `both` / `only` 截图。截图使用生产 Panel 和内存合成数据，按对应 `effectiveAppearance` 进行 AppKit 位图捕获，未接入采集服务、数据库或系统剪贴板。

本轮视觉改动未新增并发、监听或数据库逻辑，未重新执行全量 race；上节记录的 race 与实际鼠标悬停验收属于此前悬停版本。新备注区的悬停过渡由自动化测试覆盖，最终版本的物理鼠标悬停、Windows/Linux 桌面运行、Intel Mac 运行、完整 VoiceOver 与真实跨应用复制/粘贴仍需补充验收。

| 最终截图 | English · Light | 中文 · 深色 |
| --- | --- | --- |
| 同时显示原内容与备注 | ![英文浅色：原内容下方的独立备注区](../assets/nsgo-migration/note-display-both-en-US-light.png) | ![中文深色：长备注与原内容的层级](../assets/nsgo-migration/note-display-both-zh-CN-dark.png) |
| 仅显示备注 | ![英文浅色：仅备注与选中状态](../assets/nsgo-migration/note-display-only-en-US-light.png) | ![中文深色：多行和长备注](../assets/nsgo-migration/note-display-only-zh-CN-dark.png) |

### 同时显示的顺序取舍

`both` 保留“原内容 → 备注 → metadata”。用户截图中的短 URL、三行中文原文与各自的短备注已经可以同时辨认；备注置顶会将短编号或重复标记提升为第一阅读信息，削弱相同备注下区分不同原内容的能力。短原文配长备注时，保留下方也让复制目标的位置稳定，避免一到两行说明占据条目开头。文字按密度最多显示 1/3/5 行，图片最大高度为 40/64/100pt，文件列表也有数量上限；备注位于这些有界预览之后，仍可直接看到，并能明确说明整张图片或整组文件。

上置的收益是长内容之前先看到说明，并与 `hover` / `only` 的备注起点一致；但 `both` 的用途是直接核对原内容，备注仍是对复制对象的补充说明。三模式通过相同的图标、背景和字体保持备注身份，顺序不按类型或备注长短变化；完整备注继续按需查看，保持原内容、备注和类型/时间的角色清晰。
