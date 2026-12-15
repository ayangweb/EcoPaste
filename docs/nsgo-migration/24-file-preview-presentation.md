# 24 · 文件预览的图标 + 文件名展示

2026-12-15 · macOS

## 设计

文件预览正文从「文件名 · 类型 · 大小」加整行路径的纯文本列表，改为每项一行的文件条目：

- 左侧是 40pt 文件类型图标（列表行 16pt 图标的 2.5 倍），右侧是 13pt 文件名和 11pt 的类型 · 大小说明。不使用卡片、底色、边框或分隔线，沿用文本、图片预览的同一内边距、语义色与字号层级。
- 图标优先使用 `fileIconCache` 已缓存的 Finder 文件类型图标，与历史列表一致；没有缓存或图标损坏时，按目录、图片、普通文件回退到 Kubai 的 Folder、Image、File，同样使用 40pt 尺寸。
- 文件名完整显示为单行，空间不足时使用中间截断（`NSLineBreakByTruncatingMiddle`），保留扩展名。正文不再直接显示完整路径：悬停文件行或文件名时通过 `toolTip` 查看，VoiceOver 的 `accessibilityHelp` 也提供完整路径；文件行使用 `AXGroup`，`accessibilityLabel` 为文件名。已丢失文件的名称使用次级语义色，说明文字显示「已丢失」。
- 原有标题与元信息保持不变。文件超过预览上限时，底部通过 `FilePreviewList.Note` 显示「仅显示前 N 项，共 M 项。」；内容超出最大高度后仍由原滚动区域滚动。
- 单图片文件可读时仍优先走图片预览；不可读或未获完全磁盘访问权限时回退到文件列表。

## 数据契约与实现

- `presentation.HistoryFile` 增加 `Path`、`Detail`（复用 `fileEntryDetail` 的「类型 · 大小」文案）；新增 `presentation.FilePreviewList { Files []HistoryFile; Note string }`，由 `HistoryPreview.FileList` 和 `PreviewContent.FileList` 以指针传递（`PreviewContent` 要满足 `core.Signal` 的可比较约束）。`ui` 原样透传 `FileList`。
- `app.historyModel.fillFilesPreview` 读取 `fileIconCache`，为预览条目补充 `IconPath`，并生成结构化 `FileList`。原 `Text` 保留作纯文本回退，不参与新的正文渲染。
- 原生文件列表集中在 `internal/native/macos/preview_files.go`：`buildFilePreview` 建立独立的 `previewFileList` document view，`setFilePreviewContent` 重建行视图，`layoutFilePreview` 按 44pt 行高、10pt 行距、12pt 图标文字间距布局；`previewFileListHeight` 参与 `previewSizeWithAttributedText` 的高度计算，超出 `previewMaxHeight` 时由 `previewScroll` 滚动。
- `previewScroll` 在 `previewText` 与 `previewFileList` 之间切换 document view；`NSScrollView` 换掉 document view 时会释放旧视图，因此 `previewText` 保留面板自己的引用，避免切换后访问已释放的文本视图。`clearFilePreviewContent` 在切换或关闭时移除行视图、恢复文本 document view，并关闭 Kubai 图标视图。`fileKindIcon` 缓存增加 `size`，`setFileKindIconSize` 与列表行共用。
- 文件行是自定义视图，按平台规则提供 `accessibilityLabel`、`accessibilityRole`、`accessibilityHelp`。

## 修复记录

首版在切入文件预览时于 `setTextPreview` 崩溃（SIGSEGV）：`NSScrollView.setDocumentView:` 替换 document view 会释放原 `previewText`，后续的 `setString:` 访问了已释放对象。现在构建时保留面板对 `previewText` 的引用，并在切换 document view 之前清空文本；`TestFilePreviewSwitchesDocumentViewAndClearsRows` 增加 retainCount 断言。

## 验证

- `TestFilePreviewShowsFileIconAndName`：图标加载、40pt 尺寸、文件名/说明、中间截断、tooltip、accessibilityHelp 与 document view 切换。
- `TestFilePreviewFallsBackToKindIcon`：无缓存图标时的 Kubai 回退及 40pt 尺寸。
- `TestFilePreviewSizeFollowsFileList`、`TestFilePreviewFileNoteShowsTruncatedMessage`：按文件数与 note 计算高度并封顶滚动、note 显隐。
- `TestFilePreviewSwitchesDocumentViewAndClearsRows`：文件/文本 preview 切换与关闭清理。
- `TestFilePreviewFileListCarriesCachedIcon`、`TestFilePreviewFileListMarksTruncatedTail`：应用层结构化文件列表、缓存图标与截断 note。
- `go test ./...`、`go vet ./...`、`gofmt -l`、`make check` 通过。未做真实屏幕的物理交互与 VoiceOver 人工验收。
