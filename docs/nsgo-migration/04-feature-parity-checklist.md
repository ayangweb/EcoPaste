# 04 · 功能 Parity 清单

> 用途：迁移期间逐项勾对，防止“代码搬完了但功能少了一块”。
> 状态说明：`待迁移`、`迁移中`、`已通过`、`参考`（只保留作为旧实现参考）、`不纳入 macOS 首版`。
> 优先级：P0 数据/主路径，P1 高频能力，P2 可后补能力。
> 旧实现路径均相对于 [pre-refactor-tauri-v2](https://github.com/ayangweb/EcoPaste/tree/pre-refactor-tauri-v2) 历史分支；当前工作区不保留旧栈源码。

> 2.0.0 是兼容性基线；旧版仅供功能参考，不作为数据或行为的兼容要求。
> 设置项已于 2026-12-11 精简，S-01 至 S-12 中出现的旧配置名以 [18-settings-audit.md](./18-settings-audit.md) 为准。

## 1. 剪贴板采集

| ID | 优先级 | 功能 | 现有实现 | NSGo/AppKit 目标 | 状态 | 验证方式 |
| --- | --- | --- | --- | --- | --- | --- |
| C-01 | P0 | 系统剪贴板监听 | `clipboard/watcher.rs` | 后台轮询 `NSPasteboard.changeCount`，120ms | 已通过 | `TestWatcherReportsChangesOnly` + 真机连续复制 |
| C-02 | P0 | 纯文本采集 | `read.rs`、`ingest.rs` | `NSPasteboard.string(forType:)`，保留非空原文及首尾空白 | 已通过 | 真机复制中英文、多行；`TestCaptureWhitespaceRoundTrip`、`TestHistoryWhitespacePreservesOriginalContent` 覆盖纯空白、边缘空白与各复用动作，见本页 Issue #1446 记录 |
| C-03 | P0 | HTML 采集 | `read.rs`、`ingest.rs` | `public.html` 读取，plain 作文本回退 | 已通过 | 真机 `NSPasteboardItem` 写入 html + plain |
| C-04 | P0 | RTF 采集 | `read.rs`、`ingest.rs` | `public.rtf` 读取，plain 作文本回退 | 已通过 | `TestCaptureOrder`；待真机 Pages/Word |
| C-05 | P0 | 图片采集 | `read.rs`、`storage.rs` | PNG 直通，其他 `NSImage` 转 PNG | 已通过 | 真机 NSImage → TIFF → PNG，尺寸 520×520 |
| C-06 | P0 | 文件/文件夹采集 | `read.rs`、`ingest.rs` | `public.file-url` 列表 | 已通过 | 真机多文件 URL；`TestCaptureFiles` |
| C-07 | P0 | 采集优先级 | `settings::Capture.order` | 固定 files → image → html → rtf → text，同一 pasteboard 多表示时选最具体的一种 | 已移除（2026-12-14 产品调整） | 设置项与 `internal/capture` 一并删除，不再提供优先级配置；`TestCaptureKeepsMostSpecificRepresentation` |
| C-08 | P0 | 类型开关 | `settings::Capture` | 已移除（产品调整）：默认采集全部类型，不再提供逐类开关 | 已通过（产品调整） | 默认捕获 text/html/rtf/image/files；`TestCaptureKeepsMostSpecificRepresentation` |
| C-09 | P0 | 文本大小上限 | `max_text_mb` | 字节数判断，0 为不限 | 已通过 | `TestTextSizeLimit` |
| C-10 | P0 | 图片大小上限 | `max_image_mb` | 解码前/后大小判断，0 为不限 | 已通过 | `TestImageSizeLimit` |
| C-11 | P0 | 内容去重 | `db/items::upsert_item` | `blake3("<kind>:<content>")` 命中更新 | 已通过 | 真机重复复制 `use_count` 2；数据库测试 |
| C-12 | P0 | 来源应用同步抓取 | `clipboard/source.rs` | 监听回调内取 frontmost app | 已通过 | 真机来源记录为 `com.openai.codex` |
| C-13 | P1 | 来源应用图标 | `clipboard/icon.rs`、`app_store.rs` | `NSRunningApplication` 取图标，128px PNG 去重缓存 | 已通过 | `TestAppIconStoreIsIdempotent`、`TestDownscalePNG`、`TestAppIconStoreRemovesUnreferenced`；真机 Finder 图标缓存为 9.4KB / 128×128 |
| C-14 | P0 | 来源应用规则 | `clipboard_app_permissions` | 五项规则可多选，共 20 种有效组合（含「不限制」）。「不记录」自动取消并禁用「复制为纯文本」和「跳过敏感内容」。「粘贴为纯文本」按前台目标生效，「禁用面板快捷键」仅限制快捷键打开面板。两项纯文本规则独立，敏感内容按全局和应用中较严格的设置处理。 | 已通过（自动验证与设置页实测） | `TestModeCombinations`、`TestModeBlockCaptureHasPriority`、`TestBuildItemSecretPolicyAcrossRepresentations`、`TestBuildItemCopyPlainSourceDropsRichText`、`TestPastePlainSourceAppForcesPlainText` 覆盖组合、优先级、敏感过滤、富文本与媒体处理。粘贴测试模拟前台应用和写入器，跨应用粘贴待真机复核。 |
| C-15 | P0 | 敏感内容识别 | `clipboard/secrets.rs` | 私钥、token、AWS key、JWT、标签 secret | 已通过 | `TestContainsSecret` 固定样本矩阵 |
| C-16 | P0 | 敏感内容策略 | `collectSecrets`、`redactSecrets` | 跳过或脱敏，日志不落原文 | 已通过 | `TestSecretCapturePolicy`、`TestPreviewRedactsSensitiveText` |
| C-17 | P0 | 回环抑制 | `clipboard/guard.rs` | 写回前登记所有实际写出的表示 hash，2 秒 TTL | 已通过 | `TestWriteItemSuppressesItsOwnCapture`、`TestWriteRichTextSuppressesHTMLAndPlainFallback`、`TestWriteFilesAsTextSuppressesFallbackCapture`；真机复制 HTML 后 DB 不新增纯文本回环 |
| C-18 | P1 | 监听暂停 | `WatcherPause`、托盘 | 暂停停止采样 ticker，以事件恢复，watcher 等待事件而不退出 | 已通过 | 既有真机托盘暂停/恢复验证；`TestWatcherPollSkipsWhilePaused`、`TestWatcherStopsPollingWhilePausedAndResumes`、`TestCanceledPollDoesNotReadPasteboard` 覆盖无轮询、恢复及取消 |
| C-19 | P2 | 复制与粘贴音效 | `clipboard/sound.rs` | NSGo 异步加载、单路播放 | 迁移中 | `TestSoundOnlyAfterSuccessfulClipboardAction`、`TestSoundSelectionAndBurstPlayback` 已通过，覆盖写回去重、发送失败和连续触发。跨应用粘贴与实际听感待真机验收。见 [音效记录](./23-clipboard-sounds.md) |
| C-20 | P1 | 手动读取剪贴板 | `read_clipboard` | 已移除（2026-12-15 产品调整）：手动读取属于内部行为，不暴露给用户；托盘入口、提示文案与强制读取分支一并删除 | 已移除（产品调整） | 自动监听与历史采集不受影响；`TestWatcherPollReadsOnlyChanges`、`TestWatcherStopsPollingWhilePausedAndResumes`、`TestCanceledPollDoesNotReadPasteboard` |
| C-21 | P1 | 多格式保留 | `clipboard.capture.keepAllFormats`（Issue #1413） | 默认关闭时保持固定优先级只选最具体的一种；开启后同一快照按格式拆分为 files、image、HTML、RTF、纯文本多条独立历史记录，单独搜索、预览和复用 | 已通过（三平台自动验证与 macOS 设置页检查） | `TestCaptureKeepAllFormats*`、`TestWaylandPayloadKeepAll*`、`TestX11ClipboardPayloadKeepAll`、`TestRichClipboardRoundTrip`、`TestRichTextClipboardRoundTripWhenClipboardIsTextOnly`；详见本页 Issue #1413 记录 |

## 2. 数据、历史与存储

| ID | 优先级 | 功能 | 现有实现 | NSGo/AppKit 目标 | 状态 | 验证方式 |
| --- | --- | --- | --- | --- | --- | --- |
| D-01 | P0 | SQLite 主库 | `db/init.rs`、`db/path.rs` | `modernc.org/sqlite`；空库初始化，时间统一写为定长 UTC | 已通过 | `go test ./internal/database` 覆盖新库创建与仓储操作 |
| D-02 | P0 | Schema 版本 | 历史 SQLx 仅供参考 | `Open` 只接受空库或 `user_version=2`；已发布 1.x 在启动时导入全新 v2 库，不原地改 schema | 已通过 | 空库初始化、仓储与备份导入测试；`TestImportLegacyDatabase`、`TestIsLegacyDatabaseRejectsCurrentSchema` 覆盖 1.x schema 检测、导入与当前库拒绝；无其他旧版本 schema 分支 |
| D-03 | P0 | 全文搜索 | FTS5 trigram | FTS 表与触发器；仅索引值变化时重建该行 | 已通过 | `TestSearchUsesFTSAndLikeFallback`、`TestMetadataUpdatesDoNotRewriteSearchIndex`、`TestSearchIndexTracksIndexedValuesAndRowID`；覆盖 FTS 完整性 |
| D-04 | P0 | 短词搜索 | `LIKE` 兜底 | 1–2 字符走 `LIKE` | 已通过 | 中文单字、英文双字测试 |
| D-05 | P0 | 历史筛选 | `db/items.rs` | kind/subkind/group/favorite/pinned/keyword | 已通过 | 仓储层 `Query` 已覆盖 kind、文本子类型（链接/邮箱/颜色/路径）与 `Favorite`；顶部集合胶囊（全部/收藏/分组）和内容类型筛选是两个独立维度，`收藏 + 图片`、`分组 + 图片` 会叠加查询；`TestPageFiltersTextSubKinds` 覆盖子类型，`TestPageCombinesCollectionAndContentCategory` 覆盖集合与类型组合 |
| D-06 | P0 | 排序 | `settings.clipboard.content.sort` | 置顶优先，再按时间/使用次数 | 已通过 | `TestPagePaginationAndPinnedFirst` |
| D-07 | P0 | 分页 | `ClipboardItemPage` | `list + total + has_more` | 已通过 | `Page` 返回 total/hasMore |
| D-08 | P0 | 收藏 | `toggle_item_favorite` | `is_favorite`，不刷新 `updated_at` | 已通过 | `TestMetadataUpdatesKeepUpdatedAt` |
| D-09 | P1 | 自动收藏 | `autoFavorite` | 写非空备注时联动收藏 | 已通过 | `TestSaveNoteNormalizesAndAutoFavorites`；清空备注不触发 |
| D-10 | P0 | 置顶 | `toggle_item_pinned` | `is_pinned`，排序最前 | 已通过 | 排序测试覆盖 |
| D-11 | P0 | 备注 | `update_item_note` | 更新 note，不刷新 `updated_at` | 已通过 | `SetNote` + `updated_at` 不变测试 |
| D-12 | P0 | 分组 | `db/groups.rs` | 原生创建、重命名、筛选；只保存当前需要的分组字段 | 基础已通过；导航改进自动验证通过，目标桌面待验 | `TestCreateGroupNormalizesAndSelects`、`TestCreateGroupRejectsEmptyLongAndDuplicateNames`、`TestRenameGroupValidatesName`；新建与重命名分组共用同一个锚定分类栏「+」按钮/分组胶囊的 `NSPopover` 内联输入框（自动聚焦、回车提交、Esc/点击外部取消，重命名预填当前名称），不再使用居中模态对话框；删除分组仍为以剪贴板面板为基准居中并在模态启动阶段同步维持锚定层级与位置的对话框，`TestCenterDialogOrigin*` 覆盖居中和屏幕边界；2027-01-02 针对多分组不可达（#1620），macOS 使用原生横向滚动容器、Windows/Linux 使用 NSGo 官方横向 ScrollView，保留全部标签及正常宽度并移除溢出菜单；新建按钮固定，集合切换最小滚动揭示选中项及其前后各一个相邻项，窄窗口优先保留选中项、首尾无额外留白，重复数据刷新保留手动滚动位置；`TestPanelNavOverflowKeepsEveryGroupAndCapsuleWidth`、`TestPanelNavScroll*`、`TestPanelNavWheel*` 覆盖可达性、命中、选择、重排、关闭及真实原生滚轮事件。共享 UI 新增横向滚动和键盘回归；左右方向键按集合顺序循环切换，可独立关闭，空搜索可直接左右导航，非空搜索/文本选区/编辑器/IME/预览/弹层保留按键归属。自动验证与桌面验收边界见 [32-collection-navigation.md](./32-collection-navigation.md) 及对应 PR，未将 headless/交叉构建记为目标桌面验收 |
| D-13 | P0 | 分组布局 | `update_clipboard_groups_layout` | 首版按创建顺序稳定展示，不做拖拽排序/隐藏 | 不纳入 macOS 首版（产品调整） | 决定与理由见 `03-migration-plan.md` Phase 4 分组产品调整 |
| D-14 | P0 | 删除分组 | `delete_group` | 条目 `group_id` 置 NULL | 已通过 | `TestDeleteGroupKeepsItemsAndClearsGroupID`；真机删除后 15 条记录保留，SQLite 校验 `group_id = NULL` |
| D-15 | P0 | 使用次数 | `increment_item_use_count` | `use_count + 1` 并刷新 `updated_at` | 已通过 | `TestUpsertDeduplicatesAndRefreshesUpdatedAt` |
| D-16 | P0 | 历史清理 | `cleanup.rs`、`db/items.rs` | 时长 + 最大条数 + 存储空间上限（2026-12-15 新增），收藏/置顶保留 | 已通过 | `TestCleanupHistoryByRetentionKeepsProtectedItems`、`TestCleanupRemovesExpiredImage`；`TestHistoryStorageBytesCountsHistoryIndexesAndFTS`、`TestCleanupByStorageKeepsNewest`、`TestCleanupByStoragePreservesProtectedItems`、`TestCleanupCombinesAllHistoryLimits` |
| D-17 | P0 | 启动与定时清理 | 内置调度 | 仅启用任一历史限制时清理 | 已通过（自动化） | 启用时启动清理一次，之后每 15 分钟运行；规则变化立即清理，全部禁用时没有清理调用和定时器；设置观察器仅阻塞等待规则变化；`TestCleanupLoopRunsOnBuiltInInterval`、`TestCleanupLoopFollowsEnabledLimits`、`TestUnrelatedSettingsDoNotTriggerCleanup`、`TestMaxStorageSettingCleansHistoryImmediately` 覆盖生命周期与退出 |
| D-18 | P0 | 清空记录 | `clear_items` | 可选保留收藏/置顶 | 已通过 | 面板顶部垃圾桶使用原生对话框，接取消、保留收藏/置顶、清除全部；`TestClearHistoryOptionallyKeepsFavoritesAndPinned` 校验行级策略，`TestClearRemovesOnlyDeletedImageFiles` 校验保留项图片不被删除、清除全部时对应图片同步移除；对话框与分组删除、单条删除确认共用 `runPanelAlert`（内部 `presentPanelAlert`）：先 `layout` 后按面板居中，再以 `NSAlert.runModal` 保持 AppKit 原生模态循环，并通过观察弹框窗口 `level` 的 KVO 观察者在 AppKit 把层级重置为 modal panel 时同步恢复锚定层级与位置（不依赖延迟定时器，也不手动驱动 `runModalSession` 循环），整个模态期间置 `suppressPanelBlur`，关闭后 `restorePanelFocus` 把 key 交回面板并聚焦搜索框；`TestPresentPanelAlertCentersOnPanelWindow`、`TestObserveAlertLevelRestoresAnchorSynchronously`、`TestRunPanelAlertPresentsAnchoredAcrossRepeatedOpens` 覆盖居中、层级重置同步恢复、首次显示即处于锚定层级及窗口隐藏再显示后的连续多次打开；真机面板点击垃圾桶确认框居中于面板、取消/保留收藏均不隐藏面板，清空后搜索框仍可直接输入 |
| D-19 | P0 | 数据根解析 | `core/paths.rs` | `<app_local_data>/<dev\|prod>` + `storage.json` | 已通过 | `internal/storage` 测试覆盖默认根、锚点与自定义目录 |
| D-20 | P0 | 自定义数据目录 | `commands/storage.rs` | 全量迁移并进程内热切换，非默认源删除原目录、默认源保留存储锚点 | 已通过（自动化） | `TestChangeDataDirCopiesLiveData`、`TestChangeDataDirFromCustomRemovesOldRootAndReloadsState`、`TestChangeDataDirRemovesTargetOnFailure`、`TestRestoreDefaultDataDir`；不改写原真机结论，热切换后连接/store 路径与数据即时生效；（Issue #1563）数据目录变更与恢复默认目录确认框经 `runSettingsAlert` 在可见设置窗口上方居中，关闭后焦点交回设置窗口；`TestPresentSettingsAlertCentersOnSettingsWindow` 覆盖 |
| D-21 | P0 | 资源目录 | `core/paths.rs` | 同目录结构，图片按 hash 分片 | 已通过 | `TestImageStoreIsIdempotent`；真机图片落盘 |
| D-22 | P1 | 存储占用 | `get_storage_usage` | — | 已移除（2026-12-15 产品调整） | 设置页维护区、存储用量界面、设置命令与 `internal/storage/usage.go` 全部删除，`TestMeasureUsageSumsParts` 一并删除 |
| D-23 | P1 | 缓存清理 | `clean_resource_cache` | 后台自动定时清理未被 DB 引用的图片/图标 | 已通过（2026-12-15 产品调整） | `TestCleanCacheKeepsReferencedFiles`、`TestCleanCacheKeepsRecentFiles`、`TestCacheCleanupLoopRunsAtStartupAndPeriodically` 覆盖图片、应用图标、文件图标；无手动入口与界面展示 |
| D-24 | P1 | 旧版数据导入 | `commands/onboarding.rs` | 启动时静默导入已发布 1.x 数据库与设置；图片/图标原地复用；旧库备份归档；不导入旧 `.ecopastebak`、窗口状态和分组图标 | 已通过（一次性导入） | `internal/database/testdata/legacy-1.1.0.sql` 与 `TestPrepareLegacyStorage` 覆盖 1.x schema、设置映射、原子切换和失败兜底；真实 1.1.0 数据复制到开发环境后导入 16 条、面板显示 16 条记录；本机安装版随后完成生产迁移，旧库归档且逐条字段比对无差异；详见 [20-legacy-data-migration.md](./20-legacy-data-migration.md) |
| D-25 | P1 | 来源应用注册表 | `db/apps.go`、`app/apps.go` | 仅展示已有权限记录的应用与当前运行中的应用，排除 EcoPaste 自身与仅出现在历史里的应用 | 已通过 | 设置列表复用普通设置卡片行（带分割线）；macOS 密码类默认记录与用户配置应用即使未运行也保留，运行中的应用在启动/退出通知后重新检查，退出且无配置的记录从列表消失。`TestAppRegistryListsRunningAppsAndDropsThemAfterQuit`、`TestAppRegistryIncludesConfiguredAppsThatAreNotRunning`、`TestAppRegistryExcludesEcoPasteAndHistoryOnlyApps` 覆盖 |
| D-26 | P1 | 文件图标缓存 | `db/file_icons.rs`、`file_icon_store.rs` | `NSWorkspace` 图标 + cache key；源文件丢失后优先使用历史缓存 | 已通过（本轮自动回归） | `TestFileIconCacheReusesType`；既有真机 PDF/TXT 图标正确，两个 PDF 共享 `.pdf` 缓存。2026-12-08 增加采集时保存，缺失路径先查内存/持久化缓存；`TestFileIconCachePreservesIconAfterSourceDisappears`、`TestCaptureKeepsFileIconsBeforeFirstHistoryList` 覆盖普通文件/目录/图片在首次列表前删除及重建缓存实例；缺失或损坏缓存由 Kubai 回退，资源释放由原生测试覆盖。详见 [文件丢失展示](./13-missing-file-presentation.md) |
| D-27 | P1 | 备份入口 | `commands/backup.rs` | 导出、格式检查、合并、覆盖（均进程内生效，无重启） | 已通过（自动化） | `TestStageAndApplyImport` 覆盖明文和加密覆盖恢复；`TestMergeImport` 覆盖去重、资源与设置；`TestImportRejectsUnsupportedBackupBeforeChangingLocalData` 验证拒绝旧格式和非当前 schema；`TestBackupOverwriteAppliesInProcess` 覆盖覆盖导入后连接、设置与缓存即时刷新；（Issue #1563）备份导入方式、导出方式、密码输入、明文导出确认与覆盖确认弹框经 `runSettingsAlert` 在可见设置窗口上方居中，关闭后焦点交回设置窗口；`TestPresentSettingsAlertCentersOnSettingsWindow` 覆盖；2026-12-26 真机复核导出方式选择框与加密备份密码输入框均居中于设置窗口上方、设置窗口保持可见，取消密码框后设置窗口恢复交互 |
| D-28 | P1 | 打开数据目录 | `commands/storage.rs` | `NSWorkspace` 打开目录 | 已通过 | 真机从设置“数据”页“存储位置”的“打开”按钮打开当前数据根 |

## 3. 内容识别与预览

| ID | 优先级 | 功能 | 现有实现 | NSGo/AppKit 目标 | 状态 | 验证方式 |
| --- | --- | --- | --- | --- | --- | --- |
| P-01 | P1 | URL 识别 | `clipboard/detect.rs` | 带协议或 `www.`、单行 | 已通过 | `TestDetectTextSubKind`；真机复制 `https://example.com/open-test` 入库 `sub_kind=url` |
| P-02 | P1 | Email 识别 | `detect.rs` | 常见 local-part 字符，支持中文 | 已通过 | `TestDetectTextSubKind` 覆盖 ASCII/中文/标签邮箱与反例 |
| P-03 | P1 | 颜色识别 | `detect.rs` | hex/rgb/hsl/hwb/lab/lch/oklab/oklch/color-mix/gradient | 已通过 | `TestDetectTextSubKind` 覆盖 hex、rgb、gradient 与注入反例 |
| P-04 | P1 | 路径识别 | `detect.rs` | 仅绝对路径且存在 | 已通过 | `TestDetectTextSubKind`；真机复制存在的目录后入库 `sub_kind=path` |
| P-05 | P1 | 列表摘要 | `ingest.rs` | 普通文本 trim 后最多 256 字符；纯空白保留最多 256 个原始字符并显示可见符号 | 已通过 | `summarize` + `TestPageStripsTextContent`；`TestSummarizeTruncatesAtCharacterBoundary`、`TestHistoryRowMakesWhitespaceOnlyTextVisible` |
| P-06 | P1 | 列表内容裁剪 | `commands/clipboard.rs` | 列表不返回完整 HTML/RTF content | 已通过 | `Page` 对 text 行返回空 content |
| P-07 | P1 | 图片缩略图 | `storage.rs` | 最长边 300px，缺失时懒生成 | 已通过 | `TestImageStoreCreatesBoundedThumbnail`、`TestEnsureThumbnailBackfillsMissingFile`；真机 3456×2234 截图使用 300×193 缩略图 |
| P-08 | P1 | 文件条目 | `commands/clipboard.rs` | 路径、名称、目录/图片标记、存在性、大小；列表用删除线表达丢失状态 | 已通过（产品调整，本轮自动回归） | `TestDescribeFileEntries`；2026-12-08 移除列表名称中的“已丢失”，使用 AppKit 原生单删除线、次级语义色与尾部省略，保留缓存图标、无障碍提示及详细预览信息。`TestHistoryMissingFileNameFollowsSelectionAppearanceAndRecovery` 覆盖中英文/emoji、搜索、选中、主题、恢复及复用；原生合成面板位图复核普通/丢失/多文件和 Kubai 回退。本轮物理交互与 VoiceOver 人工验收待完成，详见 [文件丢失展示](./13-missing-file-presentation.md) |
| P-09 | P1 | 文件预览模式 | `FilesPreviewKind` | 单图片按图片预览，未授权或无法读取时降级为文件行 | 已通过（权限缓存改造自动验证） | 单图片、单非图片、多文件测试覆盖；既有真机图片文件 Space 预览通过。2026-12-07 起列表和 Space 预览均先读取全局完全磁盘访问缓存，已授权且实际可解码才读取图片；未授权、文件删除/损坏/不可读时降级为「图片图标 + 文件名」卡片与文本预览，行高同步按文件行计算。未授权同时显示既有错误 Toast「需要开启完全磁盘访问权限才能预览图片文件」，箭头进入对应系统设置；单图片路径元数据不可读时仍提示，普通列表刷新/分页不重复，Space 重试可更新同一提示。`TestFileImageFollowsFullDiskAccessChanges` 覆盖同一文件拒绝→授权→撤销，`TestFilePermissionRecoveryMatchesImagePaths` 覆盖提示范围；保留不可读图片和原生布局测试。本轮真实 TCC 授权/撤销往返待验 |
| P-10 | P1 | 预览窗口 | `window/preview.rs`、`pages/Preview` | 原生 `NSPopover` 锚定所选行，Space/Esc，文本/图片/文件 | 定位回归已修复（原生自动回归通过，手工复核待完成） | 真机文本/HTML/图片预览锚定所选行弹出，面板保持可见；Space 与 Esc 关闭并回到搜索框，点击外部按原生临时 popover 行为关闭；预览态回车沿用粘贴路径并触发既有辅助功能提示，`⌘C` 在预览正文有选中文本时复制所选片段（保留富文本），无选中时仍复制所选条目；行内文本不拦截点击，点击正文可直接选中并预览该行；预览浮层使用原生背景，与面板半透明材质分离；`TestPreviewSizeFollowsTextHeight`、`TestPreviewSizeClampsLongText`；预览打开时 ↑/↓ 切换条目并同步刷新内容、重新锚定所选行，不关闭 popover，`TestPreviewKeyActionKeepsNavigation`、`TestPreviewNavigationIsNotHide` 覆盖；预览内容不再使用独立磨砂背景、卡片底色或分隔线，直接叠加在原生 popover 材质上；标题/元信息与正文统一内边距与行高，图片按可用屏幕区域等比缩放，长文本与多文件在屏幕内滚动，文件路径以次级小字呈现，明暗主题下均使用语义色；`TestPreviewSizeReservesMetaHeader`、`TestIsPreviewPathLine` 覆盖；所有 Popover 统一通过 `popover.go` 的 `setPopoverContentSize` 管理内容尺寸并保留 AppKit 分配的原点，修复预览内容贴左/贴边，`TestSetPopoverContentSizePreservesOrigin` 覆盖；预览滚动区域铺满内容宽度、滚动条贴右边缘，左右内边距由 `NSTextView` 的 `textContainerInset` 提供，`TestPreviewScrollKeepsScrollerAtEdge` 覆盖；2026-11-29 定位回归修复：原生选中/滚动/布局链路直接更新 `positioningRect`，不再等待异步内容返回或仅按行索引跳过；锚定行的可见部分，离屏暂隐、返回恢复，临时隐藏同步关闭以避免动画竞争；`TestPreviewPosition*` 使用独立原生窗口覆盖上下/翻页/首尾导航、重复内容、可变行高、虚拟化/分页、部分可见与离屏恢复、原生动画；2026-12-14 预览选中复制修复：预览态 `⌘C` 先交给正文 `NSTextView` 的 `copy:`，选中片段不再被条目复制覆盖，`TestPreviewCommandCCopiesSelectedText`、`TestPreviewCommandCWithoutSelectionCopiesEntry`、`TestPreviewSelectionCopyNeedsVisiblePopover` 覆盖；尚待用户真实历史、多屏及连续物理按键复核；产品调整与本轮验证记录在迁移计划；2026-12-15 文件预览改为 40pt 文件类型图标 + 文件名与类型/大小说明的条目列表，完整路径改由悬停 tooltip 与 accessibilityHelp 提供，长文件名中间截断，`TestFilePreviewShowsFileIconAndName` 等覆盖，详见 [24-file-preview-presentation.md](./24-file-preview-presentation.md) |
| P-11 | P2 | HTML/RTF 富文本预览 | 当前只用纯文本摘要 | `NSAttributedString` + `NSTextView`（增强项） | 已通过 | 真机 Space 预览 HTML/RTF，粗体、字号、颜色和段落生效，Esc 返回；HTML 列表标记不再与 AppKit 文本列表重复绘制，显式彩色文本保留原色，未指定或默认黑白色使用语义 `labelColor` 适配深浅色；敏感条目继续使用脱敏纯文本且不传递原始富文本；`TestPreviewIncludesRichText`、`TestAttributedPreview`、`TestAttributedPreviewDropsImportedListMarkers`、`TestAttributedPreviewPreservesExplicitColor`、`TestPreviewInkNeedsLabelForDefaultContrast`；仅渲染文本样式，不加载外部资源 |

## 4. 历史复用动作

| ID | 优先级 | 功能 | 现有实现 | NSGo/AppKit 目标 | 状态 | 验证方式 |
| --- | --- | --- | --- | --- | --- | --- |
| A-01 | P0 | 写回纯文本 | `clipboard/write.rs` | `NSPasteboard` plain text | 已通过 | 真机选中列表项 Enter 写入，`pbpaste` 校验一致 |
| A-02 | P0 | 写回 HTML | `write.rs` | plain + `public.html` 同一 item | 已通过 | 真机复制 `<b>rich hello</b>` 后剪贴板含 HTML + plain，`pbpaste` 得到 `rich hello`，DB 不新增回环 |
| A-03 | P0 | 写回 RTF | `write.rs` | plain + `public.rtf` 同一 item | 已通过 | 隔离实例复制历史 RTF 条目后，`NSPasteboard` 同时提供 `public.utf8-plain-text` 与 `public.rtf`，RTF 数据 148 B；未新增自身回环 |
| A-04 | P0 | 写回图片 | `write.rs` | `public.png` + TIFF（按需） | 已通过 | 隔离实例复制 520×520 历史图片后，剪贴板提供 `public.png` 5467 B，并由系统合成 `public.tiff`；未新增自身回环 |
| A-05 | P0 | 写回文件 | `write.rs` | `public.file-url` 多文件 | 已通过 | 隔离实例复制两项文件记录后，`NSPasteboard` 按 item 提供 `file:///tmp/ecopaste-a.txt` 与 `file:///tmp/ecopaste-b.txt`，同时提供 `NSFilenamesPboardType` |
| A-06 | P0 | 粘贴 | `paste_clipboard_item` | 写回 + 让出 key + `CGEvent` ⌘V | 已通过 | 真机 TextEdit 空文稿中选中历史文本后按回车，目标收到完整原文，面板按时隐藏，数据库无自身回环；`TestHistoryKeyAction` 覆盖回车/Enter 进入粘贴路径；拒绝权限提示路径沿用已验流程 |
| A-07 | P0 | 纯文本粘贴 | 已删除 | 粘贴保留原始文本格式；纯文本复制保留 | 已移除 | 设置、强制纯文本粘贴接口、菜单、悬停动作、快捷键分支和帮助行一并删除；复制偏好不再影响粘贴 |
| A-08 | P1 | 文件路径粘贴 | 已删除 | 文件记录始终写回原生文件对象 | 已移除 | 设置、菜单、快捷键、悬停动作及路径文本写回分支删除；`TestBuildWritePreservesRepresentations` 覆盖文件对象保留 |
| A-09 | P1 | 打开链接/邮件 | `open_clipboard_item_link` | `NSWorkspace.open` | 已通过 | `TestOpenDispatchesBySubKind`；URL/路径条目右键菜单显示对应动作 |
| A-10 | P1 | Finder 显示 | `reveal_clipboard_item` | `NSWorkspace.activateFileViewerSelecting` | 已通过 | `TestRevealFilesAndPath`；真机对路径条目执行后 Finder 选中目标目录 |
| A-11 | P1 | 图片另存 | `save_clipboard_image_to_file` | `NSSavePanel`，默认文件名规则 | 已通过 | `TestSaveImageWritesChosenFile`；真机保存 3456×2234 PNG，文件头与尺寸校验通过 |
| A-12 | P1 | 拖出文件 | `drag_out/macos.rs` | `tableView:writeRowsWithIndexes:toPasteboard:` 在会话开始前一次性写入：每个路径一个 `NSURL`，不依赖拖拽会话回调补写 | 已通过（自动化） | `TestDragFilesWritesEveryURL`、`TestDragWithoutRepresentationDoesNotStart`；应用层 `TestDragKeepsOnlyReadableFiles` 验证缺失文件被过滤，避免整批拖放失败。改写前的旧机制曾真机拖入 Finder 双文件 SHA-256 一致，改写后的数据契约只由 pasteboard 级测试覆盖，仍需真机复核一次 |
| A-13 | P1 | 拖出图片 | `drag_out/macos.rs` | 同一 item 同时提供 `public.png` 与暂存文件的 `public.file-url`（`NSImage` 写入时由系统派生 `public.tiff`） | 已通过（自动化） | 根因：旧实现只写 `public.png`，以文件 URL 解析落点的目标（Finder、聊天类应用、部分编辑器）收不到文件，拖出无反应或粘贴为空。修复后 `TestDragImageCarriesDataAndFileURL` 校验 PNG 字节一致、`public.file-url` 指向暂存文件、且 `public.tiff` 可从拖拽剪贴板读取；`TestDragImageWithoutStagedFileKeepsData` 覆盖暂存失败仍保留图像数据；`TestDragOffersImageBytesAndStagedFile`、`TestDragReplacesStaleFiles` 覆盖暂存文件内容与条目图片一致。真机跨应用拖放待复核 |
| A-14 | P1 | 拖出文本 | `drag_out/macos.rs` | plain/HTML/RTF 多表示同一 `NSPasteboardItem`，整条内容为链接时追加 `public.url` | 已通过（自动化） | `TestDragTextCarriesPlainRichAndLink` 覆盖四种表示与纯文本条目只写 plain；`TestLinkURL` 表驱动覆盖仅 http/https 且无空白才识别为链接，避免把普通文本误标成 URL；应用层 `TestDragOffersRichText`、`TestDragOffersLinkForBareAddress` 覆盖 HTML + RTF 同条拖出。改写前真机 HTML 条目拖入 TextEdit 保留粗体与红色前景；改写后需真机复核富文本仍未被纯文本回退替换 |
| A-15 | P1 | 备注编辑 | `NoteModal` | 面板侧边 `NSPopover` 内联编辑，256 字符上限 | 已通过 | `TestSaveNoteNormalizesAndAutoFavorites`、`TestSaveNoteClears`、`TestSaveNoteLimitsLength`；保存/取消/空值/自动收藏已覆盖；备注改为多行 Popover：箭头与目标卡片垂直中心对齐，按屏幕空间显示在面板左侧或右侧，含灰色取消与蓝色确定按钮，`⌘M`、右键菜单与悬停动作共用；2027-01-01 备注显示统一为同时显示、悬停显示原内容（默认）和仅显示备注三种模式；设置、所有内容类型、搜索与有序多选热切换，以及悬停宽度稳定、独立行高、同步淡化/高度动画和 macOS 缓存/复用均有自动回归；2027-01-02 备注增加统一图标与轻底区域，同时显示模式最多两行，完整备注提示、密度/窄宽、明暗/选中、搜索与复用清理已有原生和共享回归，验证范围见 [31-note-content-display.md](./31-note-content-display.md) |
| A-16 | P1 | 移动到分组 | 右键子菜单 | `NSMenu` 动态分组列表与当前分组勾选；可配置窗口快捷键 | 已通过；新快捷键自动验证通过、桌面验收见 PR | `TestMoveToGroupAndBackToUngrouped`；既有真机移动到“工作”后分组筛选仅显示 1 条。新增快捷键默认不分配以避免覆盖用户按键，录制并启用后打开单条/多选分组选择器，稳定 ID、取消与查询切换由测试覆盖，详见 [30-move-to-group-shortcut.md](./30-move-to-group-shortcut.md) |
| A-17 | P0 | 删除条目 | `delete_clipboard_item` | 删除 DB 行 + 图片文件 | 已通过 | 右键/Delete 按设置确认；`TestDeleteRemovesImageFile`、`TestDeletePolicyHonorsProtectionSettings`；删除策略统一为“数据”页“删除行为”中的三个下拉（`deleteNormal`/`deleteFavorite`/`deletePinned`，取值 `direct`/`confirm`/`forbidden`）：普通条目支持直接删除、删除前确认；收藏/置顶额外支持禁止删除，禁止后该类型不显示删除入口。原“收藏项仅在收藏分组可删除”独立开关与“禁止删除”语义重叠，随本次整合移除，收藏条目删除行为统一由下拉控制。列表、右键与 Delete 键共用同一策略；（Issue #1563）单条删除确认框改走 `runPanelAlert`：确认框从首次显示起即居中于剪贴板面板上方且处于锚定层级，模态期间面板保持可见，关闭后焦点回到面板搜索框；`TestCenterDialogOverWindowCentersOnAnchor`、`TestPresentPanelAlertCentersOnPanelWindow`、`TestRunPanelAlertPresentsAnchoredAcrossRepeatedOpens` 覆盖；2026-12-26 真机复核开启删除前确认后按 Backspace 弹出的确认框居中于面板上方、面板保持可见，Esc 取消后焦点回到搜索框可直接输入，Return 确认后当前项删除且面板与搜索框保持焦点 |
| A-18 | P1 | 自动粘贴 | `Content.auto_paste` | 单击/双击、粘贴/复制、禁用 | 已通过 | `TestClickActionModes`；真机 `singleClickCopy` 单击写入、双击不触发，`doubleClickCopy` 单击不触发、双击写入 |
| A-19 | P1 | 中键动作 | Issue #1330 | 窗口外中键打开与窗口内中键动作独立配置，默认关闭/禁用 | 已实现（自动化；硬件端到端待验） | 设置入口为“交互 → 鼠标操作”，按左键下拉、中键下拉、中键打开剪贴板窗口开关排列；`window.middleClick` 只控制打开与全局监听，`content.middleClickAction` 的 `disabled` / `copy` / `paste` / `pastePlain` 只控制窗口内动作。非文本表示与多选模式沿用既有行为；录制快捷键时不呼出，编辑器打开时保护草稿。NSGo 不支持全局指针监听的平台不安装该监听；真实中键硬件的完整呼出/粘贴，以及 Windows/Linux 真机交互验收待补。设计与验证见 `18-settings-audit.md` 第 19 节 |
| A-20 | P1 | 悬停快捷动作 | 已移除 | 产品精简，不再提供悬停工具栏 | 已移除（产品调整） | 删除悬停动作配置（`itemActions`/`itemActionOrder`）及其设置表、排序与整套原生悬浮栏（`hover.go` 浮层、按钮、`hoverActionPressed`、`QuickActions`、面板 `actions` 属性）；行悬停仍保留卡片高亮与“悬停备注条目显示原始内容”，完整操作统一由右键菜单（粘贴/复制/纯文本/打开链接/发送邮件/Finder 显示/保存图片/备注/收藏/置顶/移动分组/删除）与快捷键提供 |
| A-21 | P1 | 复制后隐藏 | `copyThenHideWindow` | 复制后按设置隐藏，固定窗口时保持可见 | 已通过 | `TestHideAfterActionRespectsPinnedPanel`；真机固定后复制面板保持，取消固定后复制面板隐藏 |

## 5. 窗口与系统集成

| ID | 优先级 | 功能 | 现有实现 | NSGo/AppKit 目标 | 状态 | 验证方式 |
| --- | --- | --- | --- | --- | --- | --- |
| W-01 | P0 | 剪贴板面板 | `window/macos.rs` | 双无边框 `NSPanel`：顶部分类栏子窗口 + 主面板，均非激活、`NSStatusWindowLevel`（25，高于菜单栏 24）、透明磨砂 | 迁移中 | 顶部分类栏为独立 `NSPanel`，通过 `addChildWindow:ordered:` 挂在主面板上方，保持 10pt 间距、同宽并随主窗口移动/显示/隐藏；两个窗口各自使用 `NSVisualEffectView` 磨砂与独立圆角，深色外观下面板为通透中灰而非发黑；分类胶囊、筛选菜单、设置、清除历史与固定按钮、卡片式历史列表和失焦隐藏已真机验证；多屏定位、负坐标屏幕、显示器间隙回退到最近屏幕、记忆位置部分越界钳制和“屏幕小于面板”边界由 `TestPanelOrigin*` 覆盖；定位只受屏幕 frame 约束，不再限制在可见工作区（可覆盖菜单栏/Dock 区域），由 `TestPanelOriginAllowsWorkAreaOverlap` 覆盖；当前环境仅单屏，多屏切换仍未真机复核；主面板与顶部分类栏的空白区域支持按住拖动整组窗口，移动在超过 3pt 阈值后开始，阈值内仍按点击处理；两个窗口改为无边框（主面板使用 `PanelOptions.Transparent`，分类栏使用无边框 `NSPanel`，均自绘圆角/窗口阴影），修复拖动到菜单栏附近时 AppKit 将标题栏窗口夹回 `visibleFrame`、分类栏被压到主面板上的问题，`TestClampDragOrigin*` 覆盖跨屏/菜单栏拖动的最小可见范围，真机单屏验证面板可越过菜单栏且两窗保持 10pt 间距，多显示器上下/左右拖动仍需有外接屏时复核 |
| W-02 | P0 | 窗口定位 | `window/position.rs` | 跟随鼠标/居中/记住位置 | 已通过 | 设置“面板打开位置”三档；真机 `osascript` 读取窗口 frame：居中 `654,217`、跟随光标 `300,393`（光标 `300,400`）、记住位置恢复 `654,217`；产品调整：定位仅受屏幕边界限制，取消工作区（`visibleFrame`）约束，面板可贴近或覆盖菜单栏/Dock 区域；拖动过程中可自由越过菜单栏和显示器边界，松手时由 `clampDragOrigin` 保留至少 24pt 可见范围，避免窗口拖丢 |
| W-03 | P0 | 失焦隐藏 | `window/macos.rs` | 自定义 resign-key 隐藏 + modal/固定窗口期间暂停 | 已通过 | 真机切换 Finder 后隐藏；系统另存/备注 Popover 期间保持；固定窗口保持可见；拖拽期间暂停失焦隐藏，拖放被接受后隐藏，取消拖拽保持；`TestShouldHideAfterDrag` 覆盖接受、取消、失 key、失活、固定和抑制分支 |
| W-04 | P0 | 固定窗口 | `set_clipboard_window_pinned`；`clipboard.window.defaultPinned`（Issue #1618） | 固定不隐藏；粘贴时 resign/restore key；可配置每次打开时默认固定 | 原有固定已通过；默认固定实现与验收见 §22 | 原生按钮与 `⌘P` 切换已接，`⌘T` 置顶选中条目；既有真机验证固定后失焦、切换 TextEdit 和回车粘贴均保持可见，粘贴时让出 key 并在完成后恢复表格焦点；`TestHistoryKeyAction` 覆盖两档快捷键；2027-01-02 新增默认关闭的“默认固定窗口”，开启时每次从隐藏状态打开均自动固定，手动切换不改默认设置，关闭时保留既有运行时固定行为，验证范围见 §22 |
| W-05 | P1 | 窗口生命周期 | `window/lifecycle/*` | 原生窗口状态机，无 WebView 重建 | 已通过 | 冷启动不显示面板、全局快捷键显示/隐藏、隐藏后写 窗口状态（见 W-06）；快捷键切换改为显式 `Show()`/`Hide()`，避免 Carbon 回调中的窗口命令未刷新；热键动作统一经 `Scope.Post` 投递到响应式图 goroutine，修复 Carbon 回调直接调用 `Show()` 触发的跨 goroutine panic（`TestHotKeyActionRunsOnGraphGoroutine`）；Esc 隐藏已复测；修复退出阶段热键清理阻塞主队列导致进程残留后，应用菜单退出、托盘“重新启动”与托盘“退出 EcoPaste”均真机通过：重启产生新进程，退出在 0.78 秒内结束且无残留 |
| W-06 | P1 | 窗口几何持久化 | `window/state.rs` | `state/panel-frame.json` 存单个 AppKit 面板 frame | 已通过（自动化） | `TestWindowStateRoundTrip`、`TestWindowStateDropsBrokenFile` |
| W-07 | P1 | 偏好窗口 | `window/mod.rs` | 原生侧栏 + `NSTabView` 设置窗口 | 已通过 | 左侧原生源码列表分类栏、右侧内容区；已打开窗口切换分类时同步选中侧栏行；已移除顶部设置项搜索入口，分类内的配置项保持不变 |
| W-08 | P1 | 更新窗口 | `window/mod.rs` | Sparkle 原生更新窗口 | 迁移中 | 产品调整：不恢复独立 WebView 更新窗，入口合并到设置“关于”页、应用菜单和托盘；v0.7.0 起由 NSGo 内置 `updater.Check` 显示原生检查/下载/安装/重启提示，中英文文案经注册的 i18n 目录提供；单元测试覆盖提示与动作，`updates`/release workflow 已按 v0.7.0 同步，legacy appcast 与真实发布升级待 staging 验收 |
| W-09 | P1 | 引导窗口 | `window/mod.rs` | 不提供首启引导浮层 | 不纳入 macOS 首版（产品调整） | 冷启动不再自动展开面板或显示引导；权限缺失在粘贴动作和设置“权限”页提示；引导代码与 `onboarding` 设置字段已移除，见 S-14 |
| W-10 | P0 | 托盘 | `tray/mod.rs` | `NSStatusItem` + `NSMenu`：打开剪贴板、暂停/继续、偏好、检查更新、版本、重启、退出 | 迁移中 | 状态栏菜单已收敛；首项统一为「打开剪贴板」/“Open Clipboard”，移除「读取剪贴板」（C-20）；清除、备份、存储占用、缓存清理、数据/日志目录、源代码移入面板工具栏或设置窗口，检查更新、版本、重启保留在托盘；更新项与应用菜单共用同一 `internal/update` / NSGo 内置检查路径；菜单仍每次点击重建以刷新暂停状态与快捷键；待真机回归托盘菜单 |
| W-11 | P0 | 全局快捷键 | `shortcut/mod.rs` | `desktop.RegisterHotKey` | 迁移中（NSGo 接入已自动验证） | 2026-12-09 删除自建 Carbon 注册器，改为 NSGo child owner 与 `HotKey.State`；启动异步、设置/备份 worker 等待逐键结果，支持占用反馈、失败回滚、清空、录制暂停/恢复、取消和退出。动作由应用 owner 执行，窗口关闭回调不随重绑销毁。2026-12-25 起 `shortcuts.*` 绑定带独立启用开关与键位，禁用或清空不注册，冲突按 global/window 分 scope 校验，仍固定或已被其他动作占用的快捷键不可重复绑定；窗口快捷键仅由面板热更新，不走系统热键注册。全仓 Go/vet/race、NSGo check/test/build 通过；隔离 bundle 录制、重复提示、持久化和退出已操作验证；跨应用物理唤起/隐藏和外部应用占用仍待复验。见 [15](./15-cross-platform-foundation.md) |
| W-12 | P1 | 快捷键录制 | 前端录制器 | 原生 `NSTextField` 捕获 | 已通过 | 原生输入框捕获组合键，Delete 清空、Esc 取消；`TestSettingsModelAppliesShortcutAndRejectsDuplicate`；真机快捷键页完成录制与写盘。2026-12-25 起设置页逐项录制全局/窗口快捷键，序号粘贴、预览、关闭与首尾跳转、翻页保持固定键位且录制控件禁用，清空键位同步关闭开关；2027-01-02 起选择上一项/下一项与上一个/下一个集合也可启用并录制（含窗口单字母），快捷键帮助与设置页显示当前键位 |
| W-13 | P1 | 开机自启 | `autostart/macos.rs` | NSGo 登录启动服务 | 迁移中（NSGo 接入已自动验证） | 2026-12-09：删除自建 SMAppService 桥接，设置/重置/启动/备份共享 app 协调器。`TestAutostart*` 覆盖查询→设置→复核、未生效不保存、gate 包含配置写入、最新值读取、超时/重复/晚到回调和退出；备份 worker 集成、全量 Go/vet/race 与 NSGo 检查/构建通过。隔离开发包启动和关闭状态展示正常；临时 bundle 注销被系统拒绝后仍查询 false，不能据此确认注销。官方 bool 无法区分待批准和所有失败原因；签名安装包的真实开关、系统批准、重新登录待验收，不沿用旧桥接的真机结论。详见 `15-cross-platform-foundation.md` |
| W-14 | P1 | Dock 图标显隐 | `show_taskbar_icon` | `NSApplication.setActivationPolicy` | 已通过（产品调整） | 移除设置项与 `general.dockIcon` 字段，改为偏好设置窗口打开时显示 Dock 图标、关闭最后一个设置窗口即隐藏；`internal/app/settings_wiring.go` 的 `open`/`OnClosing` 通过 `desktop.SetDockVisible` 切换，`NewSettings` 视图构造不改进程策略，避免 `go test` 的 `macos.test` 以 Regular 策略在 Dock 留下空白图标。`nsgo.yaml` 增加 `LSUIElement: true`：macOS 27 上进程若按 LaunchServices 默认的 Regular 策略启动、随后由 `nsgo.HideDock()` 切到 Accessory，整条菜单栏会在启动约 0.2s 后上移约 6px 再回弹；以 agent 身份启动后策略不再变化，菜单栏保持稳定。开发包冷启动（含全新 `ECOPASTE_HOME`）连续 3 次采样无位移；设置窗口打开/关闭仍正常切换 Regular/Accessory，托盘图标、`Alt+C` 面板和 Dock 图标显隐已操作验证；发布包真机待验收 |
| W-15 | P1 | 单实例 | `tauri-plugin-single-instance` | 数据根 `flock` + `OnReopen` | 已通过 | `TestLockInstanceRejectsSecond`；真机二次进程 0.1s 退出，主实例打开设置；`open` 重入同样打开设置 |
| W-16 | P1 | 文件关联 | `tauri.conf.json`、`backup/*` | `nsgo.yaml file_types` + `OnOpenFiles` | 已通过 | `com.ayangweb.eco-paste.backup` 写入 Info.plist；真机运行中与冷启动 `open -a` 均触发导入，导入后重启校验 DB |
| W-17 | P1 | 原生右键菜单 | `menu/clipboard_item.rs` | `NSMenu` 按内容动态生成动作 | 已通过 | URL/图片/路径菜单与分组子菜单已真机验证；`⌘C`/`⌘V`/`⌥⌘C`/`⌥⌘V` 与标准编辑菜单复制/粘贴已真机验证；所有已支持快捷键的动作在菜单项右侧显示对应提示——粘贴 `↩`、复制 `⌘C`、复制为纯文本 `⌥⌘C`、打开链接/邮件与 Finder 显示 `⌘O`、备注 `⌘M`、收藏 `⌘D`、置顶 `⌘T`、删除 `⌫`，保存图片与移动到分组无快捷键不显示；提示由 `NSMenuItem` 原生 keyEquivalent 渲染，映射集中在 `contextMenuAccelerator` 并由 `TestContextMenuAccelerators` 校验 |
| W-18 | P1 | 权限 | `PermissionControl` | NSGo 权限检测与原生引导；每次前往授权先重置对应权限 | 迁移中（自动重置与无提示跳转通过） | 2026-12-07：复用现有 NSGo v0.5.0，app 协调器将两项状态原子发布；unknown/unavailable 不折叠成拒绝。应用/非激活面板焦点、系统设置、唤醒/会话恢复刷新；粘贴前即时 AX 校验。按用户明确要求，设置页与 Toast 每次前往授权均先后台 `tccutil reset` 当前 Bundle 对应服务，成功后用无提示的 `PermissionStatus` 检测再打开设置，移除会触发系统辅助功能弹框的 `RequestPermission` 步骤；已授权和重复点击也执行，失败短路、串行与替换取消且不做全局重置。20 项应用权限测试及 4 项原生重置测试、全量 Go/vet、race 与 NSGo 检查/构建通过；两类权限在 NotAsked/Denied/Granted/Unknown 状态下重复操作仍只检测、不消费系统回答。独立开发身份和临时数据根真机连续点击辅助功能两次，均直接打开对应设置页且无系统请求弹框；完全磁盘访问跳转回归通过。真实授予/从已授权状态撤销、拖入引导、跨应用粘贴仍待人工验收。详见 `10-permission-management.md`；既有 Toast 定时历史波动与退出清理超时 R-52 保留记录 |
| W-19 | P2 | 防默认行为 | `core/prevent_default.rs` | 无 WebView，不需要 | 不纳入 macOS 首版 | 确认无 WebView 入口 |
| W-20 | P1 | 更新 | `update.rs` | NSGo 内置更新器 | 迁移中 | 已升级到 NSGo v0.8.0 并接入 `updater.Check`：检查、清单/包校验、下载、安装和重启由 NSGo 负责；`nsgo.yaml` 保持原 Ed25519 key 并显式保留 `legacy_appcasts: true`；应用菜单、托盘和设置“关于”页共用入口；`update_test.go` 与设置测试覆盖入口和提示；`nsgo.yaml`/CI 已同步，真实签名发布与 v2.0.0→v0.8.0 升级仍待 `NSGO_UPDATES_KEY` 与 staging 验收，签名核实见 25 |
| W-21 | P1 | 日志 | `tauri-plugin-log` | 结构化记录、脱敏、5 MB 轮转压缩、可调级别及内部固定保留期 | 迁移中 | 日志系统内部固定保留 14 天；启动和每小时清理过期归档/崩溃日志，仍最多保留 20 个归档；活动主日志不按年龄删除；级别与打开目录入口保留。`TestOpenAppliesBuiltInLogRetention`、`TestLogCleanupKeepsNewestTwentyArchives`、原级别/脱敏/轮转/权限测试覆盖；真实崩溃验收未执行 |

## 6. UI 页面与交互

| ID | 优先级 | 功能 | 现有实现 | NSGo/AppKit 目标 | 状态 | 验证方式 |
| --- | --- | --- | --- | --- | --- | --- |
| U-01 | P0 | Clipboard 主页面 | `src/pages/Clipboard` | AppKit 双窗口：分类胶囊栏 + 搜索/列表/卡片/Footer | 已通过（产品调整） | 分类移入独立顶部子窗口，按产品调整展示「全部」「收藏」与用户分组胶囊及新建按钮（文本/图片/文件改由筛选菜单选择）；主窗口保留搜索、筛选菜单、设置、固定按钮、圆角卡片历史列表与 Footer；类型标签、来源/时间、置顶/收藏状态、备注切换、搜索/分组筛选、实时刷新与复制已真机验证；行卡片默认显示轻量底色，选中态使用系统强调色并切换白色文字；真机 420×560 主面板 + 420×48 分类栏复核；卡片统一为左侧来源应用图标、右侧内容并移除图标角标的字体图标；文本卡片按配置行数自适应高度并在超出时省略，颜色条目在内容前显示双层圆形色块（外层为原色 50% 透明度、内层为原色实心，参考旧版实现；alpha 小于 1 时在色块内绘制透明棋盘格，像 `#1490` 这种 alpha 为 0 的四位十六进制色仍显示色块，不再因为透明度被整块隐藏；`TestRowColorSwatchAcceptsAnyParsedAlpha`、`TestHistoryRowColorSwatchPaintsTransparentColors` 覆盖；`linear-gradient()` 与 `radial-gradient()` 用 NSGradient 原生渲染，沿用纯色色块的双层圆叠加（外层 50% 透明度、内层实心，两层画同一渐变保证颜色连续），支持角度与方向关键字、shape/size 预置语、2 个以上色停靠点以及 rgb/hsl/hwb 停靠点，停靠点位置百分比在 20pt 色块内忽略；纯色色块同样支持 `hwb()`，按 whiteness/blackness 混出 sRGB，两者之和达到 100% 时退化为对应灰度；conic、repeating 渐变与 lab 系列颜色空间不渲染，仍只显示行内「颜色」标签；`TestParseRowGradient`、`TestHistoryRowColorSwatchPaintsGradients` 覆盖），标题同步避让色块宽度，图片按最大高度等比缩放，非图片文件逐行显示文件图标与名称，单个图片文件按图片预览展示；Finder 搜索结果复制得到的 `/.file/id=` 文件引用在采集时解析为真实路径，不再误报“已丢失”；搜索栏上下与左右留白一致、内部元素垂直居中，移除自定义居中绘制后输入框聚焦前后位置不再偏移；顶部搜索栏区域改用单一 `panelHeaderMargin` 推导上下左右四个方向的留白：工具栏图标定义行高、搜索文字与图标共用同一垂直轴、列表首张卡片与图标之间保留同样间距，真机截图像素复核四个方向留白一致（原上下约 22/29pt、左右约 16/22pt）；列表滚动到底时最后一张卡片不再被裁掉：`NSTableView` 把每行放进「行高 + 行间距」的槽位并居中单元格，原文档高度按「行高之和 + (n-1) × 行间距」计算，比末行卡片底边少 1pt，滚动到底即被裁掉 1～2px，现改为补齐末行尾部行间距；`TestHistoryRowIncludesMetadata`、`TestHistoryRowTypeLabels`、`TestParseRowColor`、`TestHistoryRowColorSwatchLayout`、`TestHistoryRowColorSwatchFollowsNoteReveal`、`TestHistoryTableContentHeightFollowsRows`、`TestHistoryTableContentHeightCoversLastCard`、`TestPanelSearchWidthLeavesRoomForToolbar`、`TestPanelHeaderKeepsEqualMargins`、`TestPanelHeaderCentersSearchOnIconAxis`、`TestPanelNavCapsulesFitPanelWidth`；列表选中态始终保持有且仅有一项：切换分组/分类/搜索必定选中第一项（即使原选中项仍在当前列表），删除时选中下一项（无下一项则上一项），返回顶部（含打开时滚动到顶部）选中第一项；新建分组后停留在原分组，不自动切换；`TestSelectionIndexAlwaysKeepsOneRow` 覆盖；搜索结果在标题、预览与备注中命中关键词时以低饱和奶油黄高亮（不透明底、近黑文字，浅/深色自适应），未选中/选中外观均清晰可读，查询更新时列表原地重绘高亮；`TestHighlightRanges`、`TestHighlightTokensDedupesAndSplits`、`TestHighlightedRowStringAppliesBackgroundToMatches` 覆盖；顶部子窗口内边距与主题适配调整：分类栏高度 48→42pt、左右内边距 16/12→12/8pt，胶囊高度与 5pt 间距不变，使留白与主面板 10pt 卡片、16pt 头部内边距协调，新尺寸由原生渲染测试覆盖、真机截图复核待补；分类标签前景色改用合法的 `NSColor` 属性键（原 `NSForegroundColor` 被 AppKit 忽略，导致深色模式仍绘制黑色文字），选中标签使用 `labelColor`（浅色近黑、深色近白），未选中标签使用同一语义色的 66% 不透明度作为轻量层级，既避免此前 `secondaryLabelColor` 过灰，也保留选中态的区分；`TestPanelNavLabelContrastFollowsAppearance` 在真实原生窗口内以浅/深色缓存位图断言选中与未选中标签的墨色对比度；「+」新建按钮的悬停/按下底色改为圆形，静止态仍只显示图标，其他工具栏图标保持圆角方形悬停，`TestCircularIconButtonUsesRoundHoverFill` 覆盖圆形半径与销毁清理；工具栏与「+」按钮的悬停/按下底色由 `quaternaryLabelColor`/`tertiaryLabelColor` 改为 `labelColor` 的 6%/12% 透明度，原语义色在毛玻璃面板上呈深灰块、按下时尤为明显，调整后悬停只作轻提示、按下仅比悬停高一档，`TestIconButtonFillStaysSubtle` 覆盖两档透明度与相对亮度；分类胶囊按产品调整收敛为「全部」「收藏」加用户分组，文本/图片/文件不再占用顶部子窗口（有限宽度留给用户分组），筛选按钮下拉菜单改用图标+文本列出「全部、文本、图片、文件、链接、邮箱、颜色、路径」，收藏与分组只在顶部胶囊栏展示、不在菜单重复，分组重命名与删除改为右键分组胶囊，分类胶囊按 `panelNavItem` 动态重建，分组增删与中英文切换复用同一条重建路径，宽度不足时先收紧内边距再隐藏末尾分组胶囊，顶部胶囊只表达集合（全部/收藏/分组），筛选菜单只表达内容类型，二者独立叠加、互不清空；收藏/分组与类型组合为空时，空状态标题按集合+类型写明缺少的记录，例如「该分组下没有文本记录」「收藏中没有链接记录」；选中菜单分类时筛选按钮以强调色提示当前筛选；`TestPanelNavLayoutMatchesReference`、`TestPanelNavSelectionFollowsCollection`、`TestPanelNavDrawingMatchesReference`、`TestFilterMenuListsContentCategoriesWithIcon`、`TestFilterMenuChecksActiveCategory`、`TestGroupCapsuleMenuEditsGroup`、`TestCollectionAndCategoryCombine`、`TestEmptyStateNamesMissingType` 覆盖；真机截图复核待补 |
| U-02 | P1 | Preview 页面 | `src/pages/Preview` | 原生 `NSPopover` 预览 | 已通过 | 真机 Space 打开、Space/Esc 关闭，popover 锚定列表行且不遮挡面板；文本、HTML、图片预览均正常；方向键在预览中切换条目并同步内容（不关闭 popover）；预览无额外背景、无分隔线，文本/图片/文件按类型排版，标题固定为「文本预览」「图片预览」「文件预览」，长内容在屏幕内滚动；`TestPreviewRedactsSensitiveText` |
| U-03 | P1 | Preference 页面 | `src/pages/Preference` | 原生分类导航与表单 | 已通过 | 当前偏好设置按通用、外观、剪贴板、交互、快捷键、数据、关于七类组织（原独立的系统页已按产品调整移除，2026-12-25 将快捷键从通用页独立为“快捷键”页）。登录启动和辅助功能/完全磁盘访问权限归通用；快捷键页为全局快捷键与窗口快捷键两区，逐项启用/自定义，不可自定义项仅展示固定键位并禁用录制控件；主题、语言和列表显示（密度、时间显示）归外观；大小限制与来源应用规则归剪贴板（格式优先级已于 2026-12-14 移除；2026-12-26 增加“保留多种格式”开关并放在采集设置首行）。面板打开、搜索、复制粘贴与预览动作归交互；排序、保留策略、敏感内容、删除、存储与备份归数据；版本、更新、项目链接、诊断信息复制和日志目录归关于。`TestEveryScalarSettingBelongsToOneCategory` 校验字段唯一归类，`TestSettingsPagesMatchNavigation` 校验导航页齐全；改组不改变设置 schema 路径。中英文标签通过共享 i18n catalog。权限行的状态改为胶囊按钮：已授权为绿色「✓ 已授权」只读徽章，无悬停/按下反馈也不响应点击；未授权为红色「↗ 去授权」并打开对应系统设置页；标题层级不再提供分组级帮助图标，仅保留每项权限自身的说明。关于页把诊断信息与日志目录并入同一信息卡片，行标题精简为「诊断信息」「日志目录」，补充 Kubai 图标，操作沿用卡片行右侧强调色文字按钮，不再单设分组标题。来源应用行显示「不限制」、单项规则名或规则数，点按按钮在原生 `NSPopover` 中连续勾选。`TestSettingsSourceAppRulesCombineAndEnforceCapturePriority` 验证多选与禁用状态。隔离开发包已实测中英文、深浅色、设置页切换、重启保留与清空规则。 |
| U-04 | P1 | Onboarding 页面 | `src/pages/Onboarding` | 不提供独立引导页面 | 不纳入 macOS 首版（产品调整） | 产品调整：移除首启引导流程与相关面板浮层，`internal/onboarding`、对应 UI、i18n 与设置字段均已删除；权限、快捷键、排除应用与备份恢复分别由设置页、系统权限提示和备份导入承担 |
| U-05 | P1 | Update 页面 | `src/pages/Update` | 原生更新状态/进度 | 迁移中 | 产品调整：不再自绘更新状态机，设置“关于”页展示当前版本与检查入口；v0.7.0 起下载进度、安装和重启交给 NSGo 内置更新器提示，不可用/检查失败使用本地化提示；真实发布升级待 staging 验收 |
| U-06 | P2 | ContextMenu 页面 | `src/pages/ContextMenu` | macOS 使用 `NSMenu`，不迁移 WebView 菜单窗 | 参考 | 对比菜单结构 |
| U-07 | P0 | 列表虚拟滚动 | `react-virtuoso` | `NSTableView` 原生虚拟化 | 已通过 | `NSTableView` 原生复用与 80 条分页；隔离数据目录导入 1 万条记录，首屏 80 条、原生滚动加载至 160 条、连续 End 导航加载至 240 条，搜索 `9999` 约 1.3 秒返回 1 条，无崩溃；选择态刷新只遍历可视行（`rowsInRect:` 取可视范围），键盘连续导航不再随已加载条数线性变慢；加载下一页时复用已测量行高、仅测量新增页，追加时不再重测全部已加载项，并用 `insertRowsAtIndexes:withAnimation:` 增量插入而非整表 `reloadData`，既有 cell 与滚动位置保持不变、加载更多不再闪烁；切换分类/分组/搜索强制选中首行并滚动到顶部，避免沿用旧滚动偏移；`TestReusedRowHeightsOnlyExtendsUnchangedPrefix`、`TestRowsExtendRequiresUnchangedPrefix`、`TestCanAppendRows` 覆盖行高复用与追加判定边界 |
| U-08 | P1 | 键盘导航 | `src/hooks` 的键盘逻辑 | 上下/Page/Home/End/Enter/Esc，以及打开/收藏/备注/新建分组/粘贴前 10 项 | 已通过（产品精简） | 真机 ↑/↓、Home/End、⌘F、⌘C、⌥⌘C、⌘V 通过；向表格发送原生 PageDown/PageUp 键码 121/116，选择从无选中跳到第 5 条、再回到第 1 条，页大小按可见行计算；兼容专用键与 Fn+↑/↓，并支持 macOS 首/末行快捷键 Fn+←/→ 与 ⌘↑/↓；`⌘D` 收藏、`⌘M` 编辑备注、`⌘N` 新建分组已真机验证，焦点在搜索框时同样生效，`⌘M` 由面板 event monitor 抢先处理以免被窗口菜单的最小化截获；`⌘O` 按内容打开链接/邮件或在 Finder 显示路径与文件，粘贴统一保留原始文本格式；`⌘1–0` 粘贴前 10 项，分别由 `TestHistoryKeyAction`、`TestCommandDigitIndex` 覆盖；真机按 `⌘1` 进入既有辅助功能权限提示，确认按键已路由；搜索框聚焦时，空搜索下 ↑/↓ 切换选中、Enter 粘贴、Backspace 删除，非空搜索下 Backspace/左右方向键仍编辑文本，`TestSearchModeKeyAction` 覆盖 |
| U-09 | P1 | 主题 | antd token + `light/dark` | AppKit 语义色 + `NSAppearance` | 已通过 | `TestSettingsModelAppliesTheme`；真机设置内切换深色立即生效并持久化，重启后面板与设置窗口保持深色；浅色下次启动验证 |
| U-10 | P1 | 动画 | `motion` | AppKit 动画/`Core Animation` | 已通过（产品调整） | 面板打开使用 0.14s 淡入；预览改用系统 `NSPopover` 自带过渡，减少重复动画；开启“减少动态效果”时面板直接显示；`TestAnimateInKeepsViewVisibleAndAddsFade`，真机面板与 HTML/RTF 预览正常显示、Space/Esc 返回 |
| U-11 | P2 | 滚动条 | `overlayscrollbars` | 系统 `NSScrollView` 滚动条 | 不纳入 macOS 首版（产品调整） | 原生 `NSScrollView` 已按系统“显示滚动条”偏好自动选择 overlay/legacy，强制 overlay 会覆盖用户系统设置；旧版自定义滚动条不再迁移 |
| U-12 | P2 | 诊断 | `pages/Preference` 诊断区 | 原生诊断面板/复制信息 | 已通过（自动化） | 关于页“复制诊断信息”写入结构化诊断报告并显示反馈；报告包含应用与系统版本、架构、权限、界面语言与主题设置、采集与历史设置、存储环境与位置类型、历史条目数量与数据库 schema 版本，不包含数据目录、文件路径或剪贴板内容；`TestDiagnosticReportIsStructuredAndPathFree`、`TestDiagnosticReportMarksUnavailableSections`、`TestStatsCountsItemsByKind` |
| U-13 | P2 | 快捷键速查 | `Clipboard/components/ShortcutList.tsx` | Footer 键盘按钮 + `NSPopover` 快捷键列表，⌘K 打开 | 已通过（产品精简） | Footer 仅保留 `keyboard` 图标按钮，⌘K 与点击均可打开原生 popover；面板底栏不再显示常驻快捷键文字提示，完整列表由 popover 承载；列表覆盖粘贴、前 10 项、预览、复制、打开、收藏、置顶、备注、删除、导航、搜索、固定窗口、新建分组与关闭；纯文本粘贴条目随功能移除；`TestShortcutHelpItemsAreComplete` 校验条目完整与按键不重复；2026-12-25 起列表随窗口快捷键设置动态过滤已禁用动作并显示自定义键位（`TestPanelShortcutHelpTracksLiveConfiguration`），2027-01-02 起导航快捷键的配置键位同样实时反映到帮助弹层（`TestPanelShortcutHelpShowsCustomNavigationKeys`、`TestShortcutHelpUsesConfiguredNavigationKeys`），不再维护按住修饰键的 Hints 徽标；速查 popover 与预览等所有 Popover 统一通过 `popover.go` 管理内容尺寸与内边距，修复内容视图原点被改写导致的内容贴边 |
| U-14 | P2 | 按住 Command 显示快捷键提示 | `src/components/KeyHint` | 不提供；由可自定义快捷键与动态快捷键帮助弹层取代 | 已移除（产品调整，2026-12-25） | 快捷键现可在独立“快捷键”设置页逐项启用/禁用与自定义，不再需要通过按住修饰键的 Hints 徽标提示固定键位；macOS `key_hint.go`/`key_hint_test.go`/`table_row_hint.go`、Windows/Linux `keymod.go` 与共享 `panel_key_hints.go`/`panel_key_hints_test.go` 及 `Model.ModifierHeld` 采样逻辑均已删除，相关 `TestKeyHint*`/`TestCommandHeld*`/`TestVisibleDigitIndex*` 测试不再保留。底部快捷键帮助按钮与 popover 保留并随当前配置动态更新；`TestPanelHasNoModifierKeyHintBadges` 覆盖按住修饰键不再出现徽标 |

## 7. 国际化与文案

| ID | 优先级 | 功能 | 现有实现 | NSGo/AppKit 目标 | 状态 | 验证方式 |
| --- | --- | --- | --- | --- | --- | --- |
| I-01 | P1 | 前端文案 | `src/locales/zh-CN`、`en-US` | Go i18n 目录，复用文案内容 | 已通过 | 剪贴板面板和偏好设置七个分类均由共享目录提供中英文文案；设置字段、选项、更新入口和结果提示，以及备份/清除/权限弹窗等文案均已接入；`TestHistoryPresentationFollowsLanguage`、`TestGroupValidationFollowsLanguage`、`TestBackupErrorsFollowLanguage` 覆盖英文；诊断报告使用稳定的英文键值，不随界面语言变化，避免维护者因语言不同而无法检索；`TestSettingsCopyDiagnosticsWritesReportAndShowsFeedback` 覆盖复制反馈；2026-12-09 完成全量中英文文案分批审计，Toast 按具体动作结果区分标题，设置、备份、面板、权限、更新和数据目录文案按实际行为本地化，详见 [国际化文案审计](./16-internationalization-copy-audit.md)
| I-02 | P1 | Rust 侧文案 | `src-tauri/src/i18n/` | 本地嵌套 JSON 文案目录 + NSGo catalog | 已通过 | `internal/i18n` 直接解析内嵌 `locales/zh-CN.json`、`locales/en-US.json`，翻译键按功能模块组织为多层 JSON 并展平为点分隔键；语言标签匹配使用 NSGo catalog，不再依赖 `go-i18n`；覆盖托盘、列表右键、清除/删除确认、备份/存储/缓存/数据目录提示、剪贴板面板、设置与权限弹窗，并按 `appearance.language` 选择；缺失文案回退 zh-CN；`TestCatalogFilesUseNestedObjects`、`TestCatalogsShareEveryKey`、`TestMissingTranslationFallsBackToDefault`、`TestSetLanguageSelectsCatalog`、`TestTfFormatsArguments` |
| I-03 | P1 | 语言切换 | `appearance.language` | 原生菜单/设置切换，原地响应式更新 | 已通过 | 设置“通用”页语言下拉写入 `appearance.language` 后，通过 NSGo Signal 更新语言状态；设置窗口标题、页签、表单标签/选项、面板工具栏/分类/列表行在原地更新，不关闭或重建窗口；真机中英文与跟随系统往返验证，窗口编号保持不变，托盘菜单、面板、设置与清空/备份弹窗文案同步切换；`TestSettingsModelAppliesLanguage` |
| I-04 | P2 | 系统本地化 | 部分系统菜单 | AppKit 本地化角色项 + 系统语言识别 | 已通过 | `appearance.language=auto` 为默认值，读取 `NSGlobalDomain` 的 `AppleLanguages`（避免 `NSLocale.preferredLanguages` 带入应用级语言覆盖），无法读取时回退 `NSLocale.systemLocale`；匹配 zh-CN/en-US，无法匹配时回退 zh-CN；`internal/menu` 提供“应用/编辑/窗口”原生菜单与角色项，语言切换时重建菜单栏但不重建窗口；`TestResolveLanguageUsesSystemForAuto`、`TestApplicationBuildsLocalizedMenuBar`、`TestApplicationUsesRoleLabels`、`TestApplicationSettingsItem`；真机中英文往返验证关于/设置/隐藏/退出、撤销/重做/剪切/复制/粘贴/全选、最小化/缩放/全屏/关闭均随系统语言更新，设置项可从菜单打开偏好窗口 |

## 8. 设置项

当前设置模型以 `internal/settings/settings.go` 为准；落盘 `config/settings.json`，缺字段补默认值，字段使用 camelCase。设置窗口每个开关/下拉/数字/快捷键控件的路径与回读绑定由 `TestSettingsControlsEmitTheirOwnPath`、`TestSettingsControlsShowLoadedValues` 全量校验，每个可见路径由 `TestSettingsModelAcceptsEveryVisiblePath` 校验可写入。

| ID | 设置组 | 字段 | 迁移要求 | 状态 | 验证方式 |
| --- | --- | --- | --- | --- | --- |
| S-01 | general | `autoStart`、`trayIcon` | `autoStart`/`trayIcon` 已接系统副作用；`runAsAdmin` 曾于 §8.1 移除，2026-12-26 按 #1525 重新作为 Windows 专用设置接入（见 S-20）；`dockIcon` 已移除，Dock 图标跟随偏好设置窗口显隐（见 W-14） | 已通过（产品调整；Windows runAsAdmin 见 S-20） | `TestSettingsModelAppliesTrayIcon`；真机开发版切换“显示菜单栏图标”后状态即时落盘，重启后保持隐藏，再次开启可恢复图标；默认值、原子写回与重置副作用沿用设置层测试 |
| S-02 | appearance | `theme`、`language` | `auto/light/dark`、`auto/zh-CN/en-US`，语言默认 `auto` | 已通过 | 主题三档已接入并即时应用；`TestSettingsModelAppliesTheme`；语言下拉即时原地更新界面并持久化，`auto` 清除应用级语言覆盖并跟随系统语言，真机中英文往返回读 `settings.json` 正确，`TestSettingsModelAppliesLanguage` |
| S-03 | shortcuts | `shortcuts.<action>` / `shortcuts.window.<action>`（`enabled` + `keys`） | 全局快捷键保留 `openClipboard`/`openPreference`；窗口快捷键覆盖 `paste`、`pasteNth`、`preview`、`copy`、`copyPlain`、`open`、`favorite`、`pin`、`note`、`delete`、`moveUp`、`moveDown`、`previousCollection`、`nextCollection`、`jumpFirst`、`jumpLast`、`pageUp`、`pageDown`、`search`、`pinWindow`、`newGroup`、`shortcutHelp`、`close`；Windows 重新启用 `winV` 并默认开启（见 N-07） | 已通过（自动验证；物理键盘 Win+V 待真机验收） | 每条绑定独立启用/禁用与自定义键位，清空键位同步关闭；`pasteNth`/`preview`/`close` 与首尾跳转、翻页（Home/End、PageUp/PageDown 与主修饰+↑/↓ 为固定别名）均固定不可自定义且设置页录制控件禁用；2027-01-02 起 `moveUp`/`moveDown`/`previousCollection`/`nextCollection` 可分别启用并自定义，默认仍为 ↑/↓/←/→，窗口作用域允许单字母（如 WASD、J/K），搜索框聚焦时字母仍用于输入，冲突按仍保留的键位校验（禁用项保留原键位，改录离开默认箭头后释放该键），见 [33-navigation-shortcuts.md](./33-navigation-shortcuts.md)；禁用删除后空搜索框与列表 Backspace 均不删除，自定义 Delete 后旧默认别名释放（默认空搜索 Backspace 删除保持预期行为，见 #1532）；冲突按 global/window 分 scope 校验，仍固定或已被其他动作占用的快捷键不可重复绑定；Windows “快捷键”页全局区另有默认开启的“接管 Win+V”开关（`settings-shortcut-win-v`），仅 Windows 显示，保存失败回滚并提示；`internal/settings/shortcuts_test.go`、`internal/presentation/shortcuts_test.go`、`internal/shortcut/shortcut_test.go`、`internal/desktopui/settings_shortcut_test.go`（含 `TestSettingsWinVTogglesAndExplains`、`TestSettingsWinVFailureRollsBackAndWarns`、`TestSettingsWinVRapidTogglesApplyInOrder`）、`panel_shortcuts_dynamic_test.go`、`internal/desktopapp/win_v_windows_test.go`（`TestDesktopSettingsWinV`、`TestWinVStartupFailureKeepsOrdinaryHotKeys`、`TestWinVRestoreFailureKeepsActiveBinding`）、macOS `settings_controls_test.go`/`settings_tabs_test.go` 覆盖持久化、开关、录制、热更新与帮助弹层；真机 `Alt+K` 改为 `Alt+J` 后立即写盘并重绑 |
| S-04 | clipboard.capture | `maxTextMb`、`maxImageMb`、`keepAllFormats` | 大小上限沿用既有配置；`keepAllFormats` 默认关闭（首次安装、缺字段旧配置、升级与 1.x 导入均为 false）；旧格式优先级与类型开关已移除（§C-07、§C-08） | 已通过（三平台自动验证） | `TestCaptureKeepAllFormatsPersistsAndDefaultsOff`、`TestSettingsModelAppliesPaths`、`TestSettingsModelAcceptsEveryVisiblePath`、`TestDesktopSettingsAppliesCaptureAndHistoryLimits`、`TestSettingsControlsEmitTheirOwnPath`、`TestEveryScalarSettingBelongsToOneCategory`、`TestSettingsPagesFollowMacOSLayout`；迁移与多格式采集测试见 Issue #1413 记录 |
| S-05 | clipboard.content | `autoPaste`、`copyThenHideWindow`、`updateOnReuse`、`noteDisplay`、删除行为、`autoFavorite`、`sort` | 行为语义逐项一致；全局 `copyPlain` 已移除（2026-12-15），显式「复制为纯文本」动作与来源应用规则保留 | 已通过 | 纯文本复制、复制后隐藏、复用时更新记录（默认关闭，开启后从面板复制或粘贴成功写回时刷新使用时间与次数，按当前排序刷新列表，issue #1544）、排序方式、单击/双击触发已接入；设置“交互”页可改左键动作、复用时更新记录、备注自动收藏和“悬停备注条目显示原始内容”；左键动作、备注自动收藏与悬停行为真机写盘验证通过；复用时更新记录已通过开发构建真机切换并写盘验证，另有设置路径、控件与读写测试覆盖；有备注条目默认显示备注、真实鼠标移入后切回原内容并在移出后恢复备注，`TestHistoryRowTextUsesNoteUntilHover` 覆盖同一逻辑；“删除行为”页以普通/收藏/置顶三个下拉统一控制 `direct`/`confirm`/`forbidden`，列表、右键和 Delete 键共用同一策略，真机确认下拉文案与选中值正确；悬停工具栏已移除，操作由右键菜单与快捷键提供；备注显示通过单个下拉选择同时显示原内容与备注、悬停时显示原内容（默认）或仅显示备注，三种模式一致覆盖所有内容类型，详见 [31 号文档](./31-note-content-display.md) |
| S-06 | clipboard.display | `density`、`timeFormat` | “外观 → 列表显示”共用卡片：密度为紧凑 / 标准 / 宽松；时间显示为相对时间 / 具体时间，默认相对时间。具体时间使用当前本地时区的 `YYYY-MM-DD HH:mm:ss`，时间来源仍为创建时间 | 已实现（自动验证；Windows/Linux 真机待验收） | `TestDensityPresetsMapToListMetrics`、`TestHistoryRowUsesAbsoluteTimeFormat`、`TestSettingsModelSignalsListRefresh`、`TestSettingsTimeFormatSelectApplies`、`TestPanelTimeFormatRefreshesWhileOpen`、`TestTimeFormatSharesListDisplayCard`、`TestSettingsTimeFormatSharesDisplayCardAndHelp`；覆盖默认值、非法输入、设置重开、密度独立更新、时区转换、已打开列表刷新和中英文问号帮助，详见 18 号文档 §20 |
| S-07 | clipboard.sensitive | `collectSecrets`、`redactSecrets` | 两种策略互斥语义一致 | 已通过 | 设置 UI 可切换；敏感样本与预览脱敏测试 |
| S-08 | clipboard.history | `retention{value,unit}`、`maxCount`、`maxStorageMb` | 三项可配置限制 + 内置条件调度 | 已通过（自动化） | 删除自定义清理间隔；启用限制时启动清理并在规则变化后立即执行，之后每 15 分钟执行；三项均停用时不调用清理服务、不创建定时器；`TestRetentionSettingCleansHistoryImmediately`、`TestMaxCountSettingCleansHistoryImmediately`、`TestMaxStorageSettingCleansHistoryImmediately`、`TestCleanupWithNoLimitsDoesNotAccessDatabase`、`TestCleanupLoopFollowsEnabledLimits`、`TestUnrelatedSettingsDoNotTriggerCleanup` |
| S-09 | clipboard.search | `clearOnHide` | 面板打开始终聚焦搜索；默认保留上次搜索词 | 已通过（产品调整） | 移除“打开时聚焦搜索”配置项，面板每次打开都聚焦搜索框；`clearOnHide` 与“恢复上次筛选”合并为 `window.clearFiltersOnOpen`（默认关闭）：关闭时重新打开保留搜索词，开启时打开面板清空搜索并恢复完整列表；`TestOpenBehaviorClearsFiltersWhenEnabled`、`TestOpenBehaviorResetsView` 覆盖 |
| S-10 | clipboard.window | `position`、`defaultPinned`（默认关闭）、`clearFiltersOnOpen`（由 `scrollToTopOnOpen`、`selectRangeOnOpen`、`selectCategoryOnOpen`、`selectGroupOnOpen` 与 `search.clearOnHide` 收敛） | 原生窗口等价行为；无运行时消费的 `lightweightMode`/`idleDestroySeconds` 已移除（§8.1） | 既有设置已通过；默认固定实现与验收见 §22 | `position` 三档已真机验证；默认保留上次筛选与搜索，开启“清空上次筛选”后打开面板统一回到“全部”并回到列表顶部；`TestOpenBehavior*`、`TestOpenSelectionAppliesCategoryAndGroup` 覆盖滚动/范围/分类/分组及集合与内容类型的组合；真机设置“分类=图片 + 分组=全部”冷启动后图片分类选中且仅显示 1 条图片，设置“分组=测试打开”冷启动后分组下拉选中该组且仅显示组内 1 条，分类与分组选择不再互相清空；收藏胶囊与内容分类同样保留彼此选择，`TestCollectionAndCategoryCombine` 覆盖「收藏 + 图片」「分组 + 图片」及清空类型后仍留在分组 |
| S-11 | clipboard.preview | `spaceEnabled` | Space 按开关生效；不实现的 hover 预览字段及校验已移除（§8.1），不影响备注悬停显示原文 | 已通过（产品调整） | `TestSpacePreviewHonorsSetting`；设置“预览”页关闭后 Space 不打开预览，开启后立即写入 `clipboard.preview.spaceEnabled`，面板下一次 props 即重读并恢复 Space 预览；`TestPanelBehaviorFollowsSettingsOnEveryPropsPass` 覆盖；设置页改用原生浮层的操作说明，不再暴露迁移计划文案；真机确认 `NSPopover` 按空间出现在面板左侧或右侧，Esc/Space 返回并保持当前行选中；短 HTML 预览按内容收缩至 406×158，长内容滚动到底完整可见，切换条目后回到顶部；默认字体为系统无衬线字体，保留粗体、显式颜色与列表，深色模式下默认深色墨水自动切换语义正文色；`TestAttributedPreviewKeepsNativeDefaultFont`、`TestAttributedPreviewPreservesExplicitColor`、`TestPreviewInkNeedsLabelForDefaultContrast`、`TestPreviewSizeFollowsTextHeight` 覆盖；悬停预览不实现的原因见 `03-migration-plan.md` Phase 4 |
| S-12 | clipboard.sounds | `copy`、`paste` | 独立开关、选择、导入与试听 | 已通过 | `TestSoundSettingsPersistIndependently`、`TestSoundImportValidationAndSharedFiles`、`TestBackupMergeRestoresCustomSound`。Apple Silicon 开发包已验证“交互”页控件显隐、导入与失败保留、试听操作和重启回显 |
| S-13 | clipboard_app_permissions | `app_id` + `mode` + `origin` | 每个应用一条规则组合。启动时为「密码」和「钥匙串访问」写入 `system` 默认「不记录」。清空规则保留 `user` 的 `allowed` 选择。1.x `filters.excludedAppIds` 一次性导入为 `blockCapture`/`user`。 | 已通过 | `TestSourceAppPermissionsKeepUserChoiceOverSeededDefault`、`TestSourceAppPermissionsExpandModeConstraint`、`TestSourceAppPermissionsRollBackModeCheckOnMergeFailure` 覆盖用户选择、已有配置与历史保留、事务回滚。`TestSettingsSourceAppEditsStayOrderedAcrossRefreshAndClose`、`TestBackupMergeRefreshesSourceAppRulesInOpenSettings` 覆盖连续勾选、失败恢复和合并后刷新。 |
| S-14 | onboarding | `completed`、`lastStep`、`legacyImport{checked,imported,importTypes,importedAt}` | 移除引导/导入设置 | 不纳入 macOS 首版（产品调整） | `Onboarding` 结构与设置字段已移除 |
| S-15 | update | 已移除 | 无独立更新配置，更新行为由 NSGo 内置更新器管理，旧 Sparkle appcast 仅作历史兼容（§8.1、25） | 已移除（产品调整） | 更新检查入口保留，正式 appcast 与签名升级验收仍见 W-20 |
| S-16 | 默认值 | `settings.Default()` | 缺字段时补当前默认值 | 已通过 | `TestLoadKeepsDefaultsForMissingFields`、`TestOpenFallsBackToDefaultsForUnreadableSettings`、`TestSettingsJSONRoundTripsPublishedCamelCase`：缺字段、空文件、损坏 JSON、类型错误和非法枚举均回退完整默认值，camelCase 编码可无损回环 |
| S-17 | 写入语义 | 对象深合并、数组替换、`.tmp` + rename | patch 语义与原子写一致 | 已通过 | `TestUpdateDeepMergesObjectsAndReplacesArrays`、`TestWriteIsAtomicAndReadable`、`TestConcurrentUpdatesKeepCompleteSettings`；并发 patch 不丢字段，残留 `.tmp` 不影响主文件读取，原子替换后可读 |
| S-18 | 跨字段校验 | 快捷键不重复、`selectGroupOnOpen` 编码合法 | 错误可定位且不破坏旧值 | 已通过 | `TestUpdateRejectsInvalidValuesWithoutChangingSettings`、`TestUpdateRejectsDuplicateShortcuts`：非法枚举、快捷键冲突和非法打开分组均拒绝，内存快照与磁盘文件保持原值 |
| S-19 | 重置 | `reset_settings` | 已移除（产品调整）：关于页不再提供“恢复默认设置”，页面底部操作区一并删除 | 已移除（产品调整） | 2026-12-14 随关于页精简移除设置窗口的重置入口、确认框、处理命令与相关文案；底层 `Store.Reset`、来源应用权限重置和数据库重置接口不再由界面触发 |
| S-20 | general（Windows 专用） | `runAsAdmin` | 默认 `false`；仅 Windows 通用页“系统权限”分组显示（`AdminLaunchSupported`，分组位于“系统托盘”之后，与 macOS 通用页“启动 → 系统托盘/菜单栏 → 系统权限”顺序一致），开启/关闭分别重启为管理员/普通权限；管理员模式下 `autoStart` 由每用户 Task Scheduler 最高权限任务的当前用户 `LogonTrigger` 承载并移除 HKCU Run 键，登录启动不弹 UAC；标准进程经 `schtasks /Run` 转交任务、登录标记缺任务时降级普通运行不触发 UAC；功能说明收在标题旁问号帮助卡中（不展示权限或任务状态文字） | 已实现；自动化通过，真机验证除真实注销重登外通过（注销重登待人工验收） | `internal/settings/store_test.go`（默认值/JSON/深合并）、`internal/desktopapp/settings_test.go`（原生接线/状态）、`internal/desktopapp/windows_admin_test.go`（转交/降级/回滚/同步/自动启动）、`internal/native/windows/admin_test.go`（任务 XML/匹配/编码/SID/旧任务）、`internal/desktopui/settings_admin_test.go`（显隐/简明帮助卡/确认/取消/关闭/失败回滚）、`settings_layout_test.go` 与 `settings_info_test.go`（通用页分组/行顺序与问号帮助展示）；开发版真机已验证确认框取消/确认、UAC 提权重启、管理员→普通权限重启、任务 `/Run`、任务缺失恢复、管理员模式下登录开关联动、Run 键移除；真实注销重登待人工验收 |

### 8.1 删除未接入配置字段（2026-11-20）

根据偏好设置审查后的明确取舍，删除以下 12 个没有运行时消费、也没有设置控件的字段：

| 配置路径 | 删除原因 |
| --- | --- |
| `general.runAsAdmin` | Windows 旧设置，当前 macOS 架构未接入；2026-12-26 已按 #1525 作为 Windows 专用设置重新接入，见 S-20 |
| `shortcuts.winV` | 当时仅支持 macOS，未接入 Windows 快捷键；Windows 适配后已重新启用并默认开启（见 S-03、N-07） |
| `clipboard.window.lightweightMode` | 原生面板没有轻量模式分支 |
| `clipboard.window.idleDestroySeconds` | 原生面板没有空闲销毁调度 |
| `clipboard.preview.hoverEnabled` | 不实现通用悬停预览，保留 Space 预览 |
| `clipboard.preview.hoverDelayMs` | 没有悬停预览调度，专属校验一并删除 |
| `update.autoCheck` | 未传入更新器，自动检查由 NSGo 内置更新器管理 |
| `update.frequency` | 没有对应调度，专属枚举与校验一并删除 |
| `update.includeBeta` | 未接入 Beta 发布渠道 |
| `update.includeNightly` | 未接入 Nightly 发布渠道 |
| `update.lastCheckedAt` | 没有更新检查时间写回 |
| `update.skippedVersion` | 没有接入更新器的版本过滤 |

整个 `Settings.Update` 组及专属类型、默认值和指针复制辅助函数一并移除；手动检查更新入口、Space 预览、备注悬停显示原文及其他有效设置不变。

2.0.0 不处理旧配置或旧动作值，不提供迁移或回滚到旧版的逻辑。

验证：`gofmt -l .` 无输出，`CGO_ENABLED=0 go vet ./...`、`CGO_ENABLED=0 go test -count=1 ./...`、`CGO_ENABLED=0 go build ./...` 通过。本项未修改视图或窗口行为，未做真机交互回归。

## 8.2 进一步精简偏好设置（2026-11-21）

以下功能在 2.0.0 基线中移除。

1. 中键：删除事件桥接、业务动作、接口、设置状态、校验、控件及专属文案；鼠标左键、右键和滚轮行为保留。

2. 文件路径粘贴：删除开关、菜单、快捷键和悬停动作；所有文件写回复用原生文件对象。

3. 纯文本粘贴：删除开关及所有强制纯文本粘贴入口；普通粘贴保留 HTML/RTF 表示。独立的纯文本复制偏好、复制菜单和 `⌥⌘C` 保留，仅在复制路径生效。

4. 复用排序：删除 `updateOnReuse` 开关；成功复制或准备粘贴后统一累加使用次数并刷新 `updated_at`，失败不更新。最近使用按 `updated_at` 排序，创建时间与使用次数排序各自保留原语义；备注/收藏/置顶/分组仍不刷新复用时间。

5. 自动清理间隔：删除可配置间隔，内部固定为 15 分钟（最短保留时长 1 小时，过期记录最多等待一个周期）。只在有效保留时长或正数上限启用时执行；启动、规则变更立即执行，后续按内置周期执行。全部禁用时停止并释放定时器，不调用清理服务或访问数据库，仅保留等待设置事件的观察器。规则仅启用一项时，数据库仅执行对应条件；收藏/置顶保护及被删图片清理保持不变。清理串行执行并复用应用取消上下文，退出等待清理循环结束后再关闭数据库；移除重复的 UI 清理回调。

6. 日志保留期限：删除配置字段、默认值、校验、持久化路径和 UI；移除运行时保留天数状态与调整 API。日志系统内部固定保留 14 天，启动先清理一次，运行期间每小时清理过期轮转/崩溃日志，并保留最多 20 个归档的容量上限；原 5 MB 轮转压缩、日志级别、脱敏、目录权限及打开目录入口保留。活动主日志仍按大小轮转，不按年龄直接删除。

验证：逐项执行相关 Go 包测试、`CGO_ENABLED=0 go vet ./...` 与 `CGO_ENABLED=0 go build ./...` 后再进入下一项。全部完成后，`gofmt -l .` 无输出，`git diff --check`、`CGO_ENABLED=0 go test -count=1 ./...`、`go test -race ./...`、`make check`、`make build-dev` 通过；`nsgo test cmd/ecopaste` 成功但没有独立 NSGo 测试用例（0 passed/failed/skipped）。开发版真机核对通用/界面/高级页面及滚动布局：六项配置和两个粘贴动作不再展示，纯文本复制、排序方式、保留时长、最大记录数、日志级别与打开日志目录入口保留。数据行为通过临时目录中的设置与备份、复用排序、清理生命周期、文件原生写回及日志保留测试验证；未执行真实目标应用粘贴、真实中键鼠标硬件与真实崩溃回归，不以 UI 展示验证替代这些交互验收。

## 8.3 偏好设置分类重组（2026-11-21）

设置导航按用户任务重组为七类，原有设置字段、存储路径与运行行为不变：

| 分类 | 内容 |
| --- | --- |
| 通用 | 登录启动、菜单栏图标、全局快捷键 |
| 外观 | 主题、语言、文本/图片/文件列表展示密度 |
| 剪贴板 | 大小限制、来源应用规则（多选） |
| 交互 | 面板打开位置与初始选择、搜索、复制/粘贴操作、预览、右键菜单与快捷键 |
| 数据 | 排序、历史保留和数量、敏感内容策略、删除规则、数据目录与备份恢复 |
| 系统 | macOS 权限、诊断信息与日志目录 |
| 关于 | 版本、更新检查、项目链接、设置重置 |

原先混在“通用/界面/高级”的设置按功能场景拆开；应用过滤与采集规则合并到“剪贴板”，历史生命周期及存储/备份归入“数据”。导航仍使用统一的七个图标按钮布局，并为中英文提供一致分类名。`TestEveryScalarSettingBelongsToOneCategory` 覆盖全部原生标量字段的唯一分类，`TestSettingsPagesMatchNavigation` 检查导航和页面一一对应；设置字段的读写路径不变。

### 8.4 恢复复用排序开关（2026-12-24）

按 issue #1544 恢复 1.x 的 `clipboard.content.updateOnReuse`（设置“交互 → 内容处理 → 复用时更新记录”，默认关闭）。开启后，从 EcoPaste 面板复制（含复制为纯文本）或粘贴成功写回剪贴板后，累加 `use_count` 并刷新 `updated_at`；仅 `updatedAtDesc` 与 `useCountDesc` 排序刷新列表，`createdAtDesc` 仅更新使用记录、不改变顺序；写回失败或关闭开关时不更新。1.x 设置导入保留该字段。

验证：`TestIncrementUseCountRefreshesUpdatedAt`、`TestWriteItemUpdatesUsageWhenReuseSettingEnabled`、`TestInternalReuseUpdatesUsageAndOrderWhenEnabled`、`TestSortRefreshesOnReuse`、1.x 设置迁移测试与设置路径/控件/分类及双语 Changelog 校验通过；macOS 开发构建真机确认“复用时更新记录”开关可切换并写入设置；Windows/Linux 复用集成用例已添加并交叉编译通过，真机交互待验收。

## 9. 2.0.0 数据契约

2.0.0 开发包已在独立临时目录完成首次启动与重启，SQLite 完整性检查通过，未生成 SQLx 元数据，也未处理旧版备份暂存目录。开发包与正式身份构建的应用版本和构建版本均为 `2.0.0`。签名、公证与正式更新链路仍需发布验收。

| ID | 优先级 | 契约 | 现有定义 | 迁移要求 | 状态 | 验证方式 |
| --- | --- | --- | --- | --- | --- | --- |
| X-01 | P0 | SQLite | `internal/database/schema.sql` | `user_version=2`；初始 schema 一次性包含全部表、索引与触发器，无运行时补表/替换触发器 | 已通过 | 仓储、备份快照和恢复测试 |
| X-02 | P0 | `updated_at` 语义 | 最近一次复用时间 | 备注/收藏/置顶/分组不刷新 | 已通过 | `TestMetadataUpdatesKeepUpdatedAt` |
| X-03 | P0 | `content_hash` | `blake3("<kind>:<content>")` | 字节级一致 | 已通过 | `TestHashMatchesPublishedFormat` |
| X-04 | P0 | 图片文件名 | `<blake3>.png` 分片 | 路径与命名一致 | 已通过 | `TestImageStoreUsesPublishedBLAKE3NameAndShard`：BLAKE3 空输入向量、文件名 `<digest>.png`、`origin/<digest[:2]>/` 路径符合当前布局 |
| X-05 | P0 | `settings.json` | camelCase、缺字段默认值 | 仅维护当前偏好和 patch 语义 | 已通过 | 设置默认值、校验、并发写入与原子持久化测试 |
| X-06 | P0 | 数据目录 | `storage.json` 锚点 | 当前默认/自定义目录与 dev/prod 隔离 | 已通过 | `TestResolveReadsCustomManifest`、`TestSetRootPointsManifestAtCustomDir`、`TestResolveFallsBackFromBrokenManifest`、`TestResolveRejectsForeignIdentity` |
| X-07 | P0 | `.ecopastebak` | ZIP manifest `formatVersion=2`；加密标识 `ECOPASTEBAK2` | 2.0.0 明文和密码备份；仅当前格式 | 已通过（自动化） | 导入前校验归档格式与数据库版本；加密头只存 salt 与 nonce，当前格式固定使用 Argon2id 与 XChaCha20-Poly1305 |
| X-08 | P0 | 文件关联 | `.ecopastebak` | 同扩展名/UTI | 已通过 | `nsgo.yaml` 声明 `com.ayangweb.eco-paste.backup`，构建产物 Info.plist 校验 `CFBundleDocumentTypes`；真机运行中/冷启动 `open -a` 均进入导入确认，导入后重启校验 DB |
| X-09 | P0 | Bundle ID | `com.ayangweb.eco-paste` | 正式版一致；开发版隔离 | 迁移中 | `make dev`/`make build-dev` 使用 `com.ayangweb.eco-paste.dev`；开发构建误用正式 ID 时启动退出；开发 bundle ID 在 `ECOPASTE_MODE` 之前映射到 `dev` 数据根，避免覆写正式数据；`lsof` 实测开发实例只访问 `dev/db`、`dev/logs`、`dev/state`；正式版安装与登录项待签名包验收 |

## 10. Windows/Linux 专用能力

当前不进入 macOS 首版实现；下表“保留参考”均指在上述历史分支查阅，不在当前工作区保留代码或流水线。

| ID | 功能 | 现有实现 | 当前处置 | 后续条件 |
| --- | --- | --- | --- | --- |
| N-01 | Windows 剪贴板监听 | `clipboard/watcher.rs` Windows 分支 | 保留参考 | 启动 Windows 适配时重写 |
| N-02 | Windows 低级键盘钩子 | `keyboard/windows.rs` | 保留参考 | Windows 主窗口键盘导航 |
| N-03 | Windows 全局鼠标钩子 | `mouse/windows.rs` | 保留参考 | 失焦隐藏 |
| N-04 | Windows 窗口实现 | `window/windows.rs` | 保留参考 | 窗口/菜单窗 |
| N-05 | Windows 拖出 | `drag_out/windows*.rs` | 保留参考 | 拖放 |
| N-06 | Windows 粘贴注入 | `keystroke/windows.rs` | 保留参考 | `SendInput` |
| N-07 | 接管 Win+V | `shortcut/win_v.rs` | 已迁移（自动验证通过；物理键盘待真机验收） | Windows 默认开启 `shortcuts.winV`，`internal/native/windows/win_v.go` 在独立消息循环线程安装 `WH_KEYBOARD_LL` 钩子并共享面板按压状态，吞掉 V 并注入配对菜单掩码键抑制开始菜单（注入失败则整组放行），关闭/退出卸载；`TestWinVRepeatedPressAndRelease`、`TestWinVPassesUnrelatedKeys`、`TestWinVPanelHookSharesPressState`、`TestWinVMaskFailureForwardsWholePress`、`TestWinVHookLifecycle` 及 `TestWinVUsesPanelShortcutPolicyAndStopsOnExit`、`TestWinVStartupFailureKeepsOrdinaryHotKeys`、`TestWinVRestoreFailureKeepsActiveBinding` 覆盖状态机、真实钩子生命周期与桌面接线；待真机确认物理 Win+V 只切换 EcoPaste 面板、松开 Win 不弹出开始菜单，关闭接管或退出后恢复系统行为 |
| N-08 | Windows 自启 | `autostart/windows.rs` | 保留参考 | 注册表/提权 |
| N-09 | Windows 管理员启动 | `admin.rs` | 已接入（2026-12-26，#1525）：`internal/native/windows/admin.go` + `internal/desktopapp/windows_admin.go` 以 Task Scheduler 最高权限任务承载管理员启动与登录自启，通用页“系统权限”分组管理，见 S-20 与 `docs/platforms/windows.md` §4 | 真实注销重登触发登录任务待人工验收 |
| N-10 | Windows 菜单窗 | `menu/context_window.rs`、`pages/ContextMenu` | 保留参考 | 避免菜单抢焦点 |
| N-11 | Windows 构建/发布 | `.github/workflows/*` Windows job | 保留参考 | 平台适配阶段重写 |
| N-12 | Linux 支持 | `feat/linux-support`（PR #1521）：Go + NSGo GTK4 原生 UI，`internal/desktopapp/linux*.go`、`internal/native/linux`、共享 `internal/desktopui` | 发布候选，功能与主要桌面验收完成（2026-12-23 复审：`50c1d196` 合并最新 `master` 解决 PR 冲突并恢复 CI；补充 GTK 4.14 版本约束依赖、GStreamer 推荐依赖、Ubuntu 24.04 CI 运行时冒烟、最低支持范围文档与 `Linux (GTK 4.14+)` 发布说明标签；PR #1521 待合并）：Linux 面板 420×612、Settings 每页自适应高度、来源应用设置/规则与 desktop entry 显示名、Ctrl 快捷键提示 GDK 查询、PastePlain 目标应用（`178fa54a`/`ce3dc2f4`）；GNOME Wayland portal `activation_token` + GTK `gtk_window_set_startup_id` + 面板自身焦点轮询（`4394a84f`，Settings 聚焦 `Alt+C` 正常显示/输入、点击 Settings 隐藏）；X11 剪贴板/粘贴/托盘/快捷键/菜单/拖拽/诊断更新/备份数据根/打包发布/来源应用与文件图标/X11 HTML/RTF 富文本已接入并真机验收；Wayland 剪贴板 data-control（`ext-data-control` 优先、`wlr-data-control` 回退，文本/图片/文件/HTML/RTF 后台捕获、复制自抑制、`Return` 复制并隐藏面板）、layer-shell 停靠与富文本多 MIME 写回已在嵌套 Sway 1.11 验收；Ubuntu 26.04 GNOME 50 Wayland（无 data-control）降级矩阵与 Xwayland 剪贴板桥已验收：watcher 降级后经 XFixes 监听 + `ReadX11Clipboard` 捕获 native `wl-copy`/Xwayland `xclip` 文本/PNG/文件/HTML/RTF 与 GNOME 截图 PNG，面板 HTML 行 `Ctrl+C` 经 `WriteRichClipboard` 写回 `text/html` + 纯文本且自捕获抑制（`b64bc955`，需 `DISPLAY`/`XAUTHORITY`；无 Xwayland/授权时退回仅历史复制/纯文本）、双击/Ctrl+数字降级复制并隐藏面板、GlobalShortcuts portal 快捷键（首次确认框等待上限 2 分钟，`80a365e5`；自建稳定 shortcut ID 客户端，`a304b9b4`/`125339da`，取消录制/重启静默重绑、改键经确认框切换）、SNI 托盘（`ubuntu-appindicators`）与普通 toplevel 居中面板；HTML/RTF 自动粘贴在 GNOME Wayland 按平台限制降级；Xfce X11 在 shell 快捷键分支重构后以嵌套 Xvfb/xfwm4 回归（Alt+C/Alt+X、XFixes 捕获、Ctrl+C 写回自抑制、Return XTEST 粘贴）通过（2026-12-22）；KDE KWin 6.6.7 在嵌套 windowed 环境验证 data-control 文本/文件/HTML/RTF/PNG 捕获与写回、文件 `Return` 降级、layer-shell 420×560 顶部停靠与 `xdg-desktop-portal-kde` GlobalShortcuts 注册/KGlobalAccel 回调，并在同一私有会话启动真实 Plasma Shell 验收 SNI 托盘图标/左键面板/右键菜单、首次 GlobalShortcuts 双向确认框、Right Ctrl 抓取后物理 `Alt+C`/`Alt+X` 打开面板/Settings、Settings 录制 `Alt+D` 经 KDE 确认框改键、Open at Login 写/删 autostart 文件，同时修复 KDE 取消/拒绝后空 `trigger_description` 被误判已绑定或误报占用（`e7560f1c` + `36d5214a`，运行时 Cancel→重启复现通过）；嵌套 KDE 双输出（`--output-count 2`）面板只停靠主输出 `X11-0`、`kscreen-doctor output.X11-0.scale.1.25` 下逻辑 970×587 面板约 525×700 物理像素实时重排居中清晰；嵌套 Weston 14.0.2 纯 Wayland（无 data-control/layer-shell/portal）降级为普通 toplevel 420×560、历史文本/图片经 GDK Wayland 写回且不增条目（富文本退回纯文本）、外部 `wl-copy` 不捕获；嵌套 labwc 0.9.3（layer-shell + data-control）面板顶部居中 8px 边距停靠、`wl-copy LABWC_TEXT_123` 捕获入库 16→17 且点击行 `Ctrl+C` 读回保持 17 条；嵌套 Wayfire 0.10.0（`zwlr-data-control` + layer-shell，无 `ext_data_control`）面板顶部居中 8px 边距停靠、`wl-copy WAYFIRE_TEXT_456` 捕获入库 16→17，`wtype -k Up` 选中后 `wtype -k Return` 复制隐藏、`wl-paste -n` 读回且 SQLite 保持 17（`wtype` 合成 `Ctrl+C` 未触发，按 `Return` 路径验收）（2026-12-22，截图 `linux-kde-wayland-nested-panel.png`、`linux-kde-plasma-*.png`、`linux-kde-wayland-multi-output.png`、`linux-kde-wayland-scale-125.png`、`linux-weston-fallback-panel.png`、`linux-labwc-panel.png`、`linux-wayfire-panel.png`，见 §6.5 ⑥-14/⑥-15/⑥-16/⑥-17/⑥-18/⑥-19）；发版前二次深挖修复 GTK 主线程修饰键采样（`063d9d8a`）、Wayland Settings 高度限制在当前工作区内（`04ae5421`）与 portal 会话清理/连接重试（`f8b629a4`），并修复设置页切换显示密度后已打开置顶面板即时重排（`f963a877`，GNOME Wayland 真机验收）；真实 Plasma 登录会话（重登自启/系统级多屏缩放）、其余 Wayland 桌面、Ubuntu 24.04 真实桌面与其他发行版真机、带签名更新链路与物理机抽查待验收；正式发布前需合并 PR #1521 并实跑 `release.yml` Linux 发布 job，现有 GitHub Release v2.1.0 早于 Linux 支持，尚不含 Linux 下载信息；2026-12-23 补充 Linux ARM64 安装包（`cf629b4f`）：`task build` 交叉构建 x64/ARM64 两套 `.deb`/Arch `.pkg.tar.gz`/`.AppImage` + `.zsync`、`.sha256`、`appcast-linux_{x64,arm64}.xml` 与双架构 `nsgo-update.yaml`，`check.yml`/`release.yml` 增加双架构资产、deb `Architecture`、Arch `.PKGINFO`、deb 二进制与 AppImage runtime ELF machine、`install.sh` 架构映射及两个 appcast 签名校验；Ubuntu 26.04.1 LTS x64 客户机实测 `task check`（`linux_x64,linux_arm64`）、`task verify`、`task build`（35.3s）、`task build-dev`（仅宿主 `linux_x64`）通过，arm64 包 `Architecture: arm64`、`.PKGINFO arch = aarch64`、deb 二进制与 AppImage runtime ELF `ELF64/AArch64`、全部 `.sha256` 通过，`scripts/release-notes.sh` 双架构占位资产输出 x64/ARM64 徽标与链接；ARM64 尚未在 ARM64 真机或模拟桌面运行验收，`release.yml` 签名发布与真实升级链路仍待发布环境实跑；GitHub Actions Check run `51368640719`（`3d899a99`）Linux job 已通过 `task build` 双架构包校验与 Xvfb 冒烟（三端全绿） | 见 `docs/platforms/linux.md`、`docs/nsgo-migration/26-linux-development-environment.md` §6.5 ⑥-8 至 ⑥-20 与 §7 2026-12-23 ARM64 记录 |

## 11. 性能与资源生命周期复核（2026-11-21）

完整依据、定时任务清单与基准见 [08-performance-audit.md](./08-performance-audit.md)。本轮没有改变既有功能的产品范围，也不以本轮局部回归代替所有既有人工验收。

| 关联项 | 本轮结果 | 验证与边界 |
| --- | --- | --- |
| C-01 / C-18 / C-20 | 暂停不创建/运行采样 ticker，恢复事件重新启用；手动读取保留且不再重复发送刷新信号 | watcher 生命周期测试与 race 测试；物理复制/粘贴矩阵未重跑 |
| D-03 / D-05 / U-01 / U-07 | 隐藏不读历史；快速搜索取消旧查询；搜索与筛选合并；行展示仅在数据/语言变化时重算 | `TestHiddenHistoryDefersRefreshUntilOpen`、`TestHistoryFollowsWindowVisibilityWithoutNativeNotifications`、`TestFilterConsumesPendingSearchWithoutDuplicateOrMixedPages`、`TestHistoryRowsAreMemoizedAcrossUnrelatedProps`；150 条隔离夹具真机验证首次加载、快速搜索与预览 |
| C-05 / D-21 | 已缓存缩略图不重复解码/缩放/编码；缺失仍重建 | `TestCachedThumbnailSkipsImageDecoding`、`TestImageStoreRecreatesMissingThumbnail`；重复 1600×1000 PNG 的局部基准约 30ms→0.08ms，不代表首次解码或整应用速度 |
| W-03 / W-05 / W-07 / S-05 | 隐藏/销毁取消加载与点击延时；未启用单击不安排任务；释放设置与面板的原生引用，复用 hover tracking area，cell 销毁清理 layout | 原生 lifecycle/tracking 测试；真机设置值 3→4→3、关闭重开通过；Carbon 全局热键、真实拖放与目标应用粘贴仍需人工复核；拖拽兜底保留并在原生结束时立即取消 |
| A-12 / A-13 / A-14 | 保留原生拖放与既有检测兜底；结束/隐藏/关闭统一释放拖拽资源 | `TestShouldHideAfterDrag`；本轮自动 drag 未能确认真实拖放，不更新为新一轮真机通过；2026-12-15 重写拖拽写入路径（见第 4 节 A-12 至 A-14），同样以 pasteboard 级测试为准 |

中断后复核补齐 runtime 上下文捕获的线程/owner 边界，以及服务不可用时首次显示的错误状态；增加设置 worker、服务缺失和原生延时任务取消测试，完整 Go / race / NSGo 检查与开发构建重新通过。隔离 150 条数据的加载、搜索、预览和设置重开回归通过；真实拖放与粘贴仍按表中边界保留。详见性能排查文档的“中断后的复核与补充”。

2026-11-30 续查：历史行普通内容只测一次高度，悬停备注仍为备注和原文预留最大高度；同次布局复用标题/预览测量。`TestHistoryRowHeightReservesNoteAndOriginalContent`、`TestLayoutHistoryRowFrames` 验证实际 AppKit 高度和控件 frame；全项目 Go/race 与 NSGo 检查、开发构建通过。仅减少重复计算，不改变功能状态；基准与人工验收边界见性能排查文档的同日记录。

同日图标存储续查：D-26 / C-13 的尺寸不变图标跳过重采样，仍统一转为 8 位 PNG；`TestDownscalePNGMatchesResampling` 的 54 组输入逐字节匹配原结果，`TestDownscalePNGRejectsInvalidInput` 覆盖失败路径。全项目 Go 检查、构建和静态分析通过；缓存格式和文件名契约不变。

同日来源应用列表续查：D-25 对已有图标的应用跳过无用 bundle 路径查询；`TestAppRegistrySkipsRequiredPathsForResolvedIcons`、`TestAppRegistryKeepsRequiredPathFallbacks` 验证查询次数、缺图标回退、排序与数据库内容。Go 检查、构建、应用包 race 和静态分析通过，来源应用规则与显示语义不变。

同日列表选择刷新续查：U-01 / U-07 只为选中状态变化的可见 cell 重建文字与搜索高亮；查询/内容/备注刷新及 cell 复用仍无条件填充，深浅色外观回调独立刷新高亮。`TestHistorySelectionOnlyUpdatesChangedCells`、`TestHistoryRowRefillRefreshesUnchangedSelection`、`TestHistoryRowAppearanceRefreshesHighlight` 验证原生选择事件、未变行不重建、复用和局部外观往返。全项目 Go/race、静态分析、NSGo 检查与独立开发包构建通过；未将原生自动化用例计为物理键鼠或完整主题流程的人工验收，功能状态不变。

同日全文索引续查：D-03 / C-11 的重复采集和元数据更新不再重建未变的全文索引。`clipboard_items_au` 随初始 schema 一次性创建，运行时不替换触发器；`TestMetadataUpdatesDoNotRewriteSearchIndex`、`TestSearchIndexTracksIndexedValuesAndRowID` 验证元数据更新不重写索引、索引与外部内容完整；全项目 Go/race 与构建通过。数据库版本、搜索语义及功能状态不变，基准与验证边界见性能排查文档。

同日日志续查：W-21 在队列饱和时不再复制将被丢弃的低级别记录，保留高级别同步脱敏、丢弃计数警告与退出排空。`TestAsyncWriter*` 覆盖复制隔离、饱和与恢复、零容量、关闭行为；全项目 Go/race 与构建通过。真实崩溃验收仍未完成，不改变 W-21 的迁移状态。

同日文件预览续查：P-09 / P-10 共用完整正文和路径两组富文本属性，减少逐行对象创建。`TestFilePreviewTextPreservesAttributedRuns` 对照旧实现的完整属性和 Unicode 范围，`TestFilePreviewTextPreservesSelectionAndScrollReset` 验证真实 Panel 的 selection 与滚动复位；全项目 Go/race、NSGo 检查与独立开发构建通过。隔离夹具冷启动确认历史加载，未确认自动按键打开 Popover，不更新为完整人工预览验收；文件展示行为和功能状态不变。

同日行高缓存续查：U-01 的完整列表替换重新测量高度，修复同 ID 备注增长/缩短后沿用旧高度的问题，仅加载下一页的严格追加复用前缀。`TestHistoryRowReplacementRemeasuresNote` 的 8 个实际 AppKit 分支覆盖悬停原文开/关、等长和更短列表、原生行槽高度与选择保留，旧代码的 4 个等长分支可复现失败；修复后定向 3 轮、全项目 Go/race、静态分析、NSGo 检查和独立开发构建通过，未更新为新一轮物理键鼠验收。

同日备份续查：导出一次复用 32KiB 复制缓冲，保留逐片段取消检查。`TestWritePayloadPreservesEntries` 验证条目顺序、过滤、mtime、跨缓冲区内容和原复制方式的逐条压缩字节；备份测试 3 轮、全项目 Go/race 与构建通过，明文/加密往返和取消测试继续通过。备份格式及导入行为不变，未操作真实用户备份。

同日敏感内容续查：`ContainsSecret` 通过必需字符跳过不可能命中的正则，五条规则和顺序不变。对照测试覆盖长文本、11 类合成凭据、Unicode 折叠、全角标点和损坏 UTF-8；30 秒模糊测试执行 98496 次无差异，全项目 Go/race、静态分析和依赖检查通过。检测策略与采集时序不变，未使用真实凭据或正式用户数据。

同日导航栏续查：每次胶囊绘制只翻译自身标签，同次布局复用标签宽度，移除不再需要的适配辅助函数。`TestPanelNavLayoutMatchesReference` 验证中英文切换、实际控件 frame、420pt 适配与无障碍标签；`TestPanelNavDrawingMatchesReference` 的 45 组原生图像对照保持绘制一致。全项目 Go/race、静态分析、NSGo 检查与独立开发构建通过，未计为新一轮物理键鼠或多屏人工验收，功能状态不变。

同日备份导入续查：解包与资源合并分别复用复制缓冲，保留逐片段取消及原子替换。`TestExtractPayload*`、`TestMergeResourcesPreservesFiles`、`TestCanceledCopyMissingFilePreservesTarget` 覆盖内容、权限、CRC、过滤、已有资源与取消清理；全项目 Go/race、构建和静态分析通过。明文/加密往返继续通过，未操作真实用户备份，格式及功能状态不变。

同日预览请求续查：P-10 在切换、关闭、隐藏或销毁时取消过期请求，继续用序号阻止迟到结果覆盖；隐藏时不依赖尚未显示的 Popover 发出关闭通知。`history_preview_test.go` 八个用例覆盖取消、迟到回调、Scope 清理及正常发布，全项目 Go/race、静态分析、NSGo 检查与独立开发构建通过。同步文件/原生调用不能被中途打断；连续物理按键、多屏及跨应用粘贴未重跑，P-10 的人工复核状态不变。

同日文件条目续查：P-08 / P-09 对被截断的路径列表仅解析可见范围的类型提示，保留末尾目录、真实元数据优先和原始索引语义；未截断输入及文件全部存在时的分配保持不变。`TestDescribeFileEntriesLimitedTypeHints`、`TestDescribeFileEntriesTypeHintsKeepOriginalIndices` 覆盖展示边界、空/短提示与混排，定向测试 3 轮、全项目 Go/race、构建和静态分析通过。基准及适用边界见性能排查文档；物理键鼠、多屏及跨应用粘贴未重跑，功能状态不变。

同日文件路径解码续查：C-06 / P-08 / P-09 的 `DecodeFiles` 直接压紧拆分结果，普通输入避免第二份路径切片及扩容；空内容仍返回 nil，原始路径字节、顺序与重复项不变。`TestDecodeFilesPreservesPaths`、`TestDecodeFilesMatchesReference` 覆盖边界及 162 组旧实现对照，全项目 Go/race、构建和静态分析通过；未重跑物理复制、Finder 拖放与跨应用粘贴，既有人工验收状态不变。

同日设置来源应用续查：D-25 的相同列表更新先比较再复制，保留变更与原生回调的切片隔离。`TestSettingsSourceApps*` 覆盖不变行、模式回调、输入隔离及增删/重排；真实 AppKit 基准的相同值更新不再分配应用切片。全项目 Go/race、静态分析、NSGo 检查和开发包构建通过，布局及功能状态不变，未计为新的物理键鼠人工验收。

同日加密备份续查：X-07 的导出读取为认证标签预留容量，再复用同一缓冲加密，减少约一份 ZIP 大小的累计分配。`TestEncryptPayloadMatchesAEAD` 对照原来的独立缓冲密文，新增空/大输入、容量回退、盐/nonce、篡改和读取取消测试；原有往返及错误密码测试继续通过，全项目 Go/race、构建与静态分析通过。容器与密码学参数不变，未操作真实用户备份，功能状态不变。

同日数据库接口续查：D-01 删除无调用方的路径字段/访问器与仅测试使用的原始 SQL 访问器，同包测试改用私有连接。全项目 Go、构建、静态分析及数据库包 race 通过，主库/只读快照/合并和备份行为由既有测试覆盖；数据库格式和功能状态不变。

同日设置下拉绘制续查：同帧复用标题和文字尺寸，保留宽度补偿、阈值、锚定、24pt 高度及原生菜单。151 组原生图像/frame 对照、全项目 Go/race、静态分析、NSGo 检查与独立开发构建通过；隔离开发实例实际验证来源应用模式选择、主题/语言切换、菜单取消与设置重开。功能状态不变，英文导航 Appearance 的既有换行问题单独记录于性能排查文档，未扩大本模块范围。

同日文件路径解码收尾：只在丢弃内部空行时复制紧凑结果，修正少量路径保留大量空槽数组的回归。新增 2 / 64 / 65536 个分隔符的内容与容量检查，修改前可复现、修正后通过；普通路径的单次分配收益保留，全项目 Go/race、构建和静态分析通过。文件行为及既有人工验收状态不变。

同日数据库分配续查：D-01 / C-11 的内容哈希复用栈上摘要/编码缓冲，行扫描直接复用可空字段的独立扫描容器，保持哈希、NULL 和列表省略契约。哈希边界对照、真实数据库跨行隔离、全项目 Go/race、构建和静态分析通过；80 条文本分页减少 880 次分配。未操作真实用户数据库或重跑跨应用粘贴，功能状态不变，详见性能排查文档。

同日历史行资源续查：P-08 / P-09 的历史 cell 隐藏图片及闲置文件图标时清空旧图片引用，删除未读的布局字段。真实 PNG / AppKit 序列回归先复现再通过；全项目 Go/race、静态分析、NSGo 检查与独立开发构建通过。隔离的 120 条合成记录实际验证混合内容滚动、末页分页、搜索和 Esc 隐藏；备注揭示恢复由原生测试覆盖，物理悬停、跨应用粘贴、拖放及多屏未重跑，功能状态不变。

2026-12-07 日志脱敏复核：W-21 的四条正则先匹配再替换，减少普通日志无命中时的字符串分配，规则及顺序保持不变。新增原规则对照、合成凭据/Unicode/无效 UTF-8 边界和 fuzz 测试；日志常规及 race 测试通过。命中路径二次匹配的耗时权衡和可复现对照基准记录在性能排查文档，不声称全部输入加速；真实崩溃验收及功能状态不变。

同日预览资源复核：P-10 / U-02 在会话结束后清空图片、正文、标题和元数据；可见 Popover 等待原生关闭完成，未显示或离屏结束时直接清理，临时离屏仍保留内容供恢复。资源回归覆盖图片/纯文本/RTF、重复与原生关闭、离屏恢复和重新打开；真实事件循环验证动画关闭与立即重开，两条新增用例重复 10 次通过。全项目 Go/race、静态分析、NSGo 检查与开发构建通过，详细边界见性能排查文档；未更新为新一轮物理键鼠或多屏人工验收。

2026-12-08 预览生命周期续查：P-10 使用原生 will/did close 回调区分关闭动画与可展示状态，合并期间的重开请求并保留最新内容；再次关闭取消重开。补充原生动画关闭后多次更新、重开再取消回归，验证记录见 `11-project-optimization.md`。交互与功能验收状态不变，物理键鼠和多屏仍待复核。

同日原生对象续查：C-01～C-06 / C-12 / C-19 与 A-01～A-05 的同步入口采用 NSGo 官方 `apple.WithAutoreleasePool`，返回值在池排空前复制为 Go 数据。私有命名 pasteboard 往返及真实 dealloc 哨兵覆盖内容、错误与线程释放边界，不操作用户剪贴板或播放声音；全项目 Go/race、静态检查、NSGo 检查与开发构建通过。详见 `11-project-optimization.md`，功能与人工验收状态不变。

同日退出生命周期续查：W-05 / W-11 / W-18 的原生清理移至 `nsgo.Run` 返回后的 main，权限任务取消继续在图 owner 执行；热键 manager 不再跨主线程派发持锁，最终关闭拒绝迟到 Set。合成回归覆盖清理顺序、重复 / 重入、排队请求及自有注册释放；全项目 Go / race、静态检查、NSGo 检查与开发构建通过。独立开发身份与临时数据实例完成菜单退出、数据目录迁移后重启及再次退出，未记录 OnQuit 超时；不据此勾选真实快捷键、托盘重启或其它人工验收项。详见 `11-project-optimization.md` 与 R-52。

## 12. 原生消息提示系统（2026-12-07）

状态：**已实现，自动化通过；原有折叠功能经用户实测确认正常，本轮补充实例复用与持续箭头动画，完整人工验收待补。** 调研、设计依据与实际行为见 [09-message-system.md](./09-message-system.md)。

| 范围 | 本轮结果 | 验证与边界 |
| --- | --- | --- |
| 统一反馈与业务迁移 | AppKit 成功/错误/警告/信息/加载组件；替代错误 footer、诊断提示与被动结果弹窗，覆盖历史、设置、备份、托盘及更新 | 全项目 Go/race、静态分析、NSGo 检查与独立开发构建通过；保留确认、密码与文件对话框，权限恢复使用可选操作入口 |
| 生命周期与窗口归属 | 同 ID 更新、去重、队列上限、手动关闭、暂停计时、加载转结果、非激活 HUD 与退出清理 | 原生测试覆盖实际控件/frame、隐藏/关闭、迟到结果、资源释放、减少动态效果与透明度；UI/app 测试覆盖取消与备份重启边界 |
| 重复触发与状态复用 | 重复提示只续时；稳定操作 ID 在终态与 Loading 间复用记录/卡片，公共入口跨窗口保持唯一归属；箭头持续平滑往返 | 真实 NSTimer 与 CALayer 回归覆盖新旧调用隔离、64 次快速切换、同文案不同 ID、退出中重试、隐藏转移、隐藏/最小化后的取消、等待取消、队列溢出和动画停止/恢复；更新检查另覆盖乱序结果及确认期间重试；新动画节奏与真实权限流程尚待人工复验 |
| 折叠消息堆叠 | 最新卡片在前，默认三层折叠，悬停/活动键盘焦点展开，离开收起；移除排队数量文案，保留有限队列与短窗口限制 | 全项目 Go/vet/race、NSGo check/test 和独立开发构建通过，用户实际试用后确认正常；实现与来源见消息系统文档 |
| 视觉和交互验收 | 生成深浅色折叠/展开合成 AppKit 位图并抽查布局，本轮 Toast 功能经用户实测通过 | 多屏/Spaces、VoiceOver、物理键盘遍历、跨应用粘贴及完整备份/托盘/快捷键流程仍待真机人工验收；不更改其它功能已有的验收状态 |

同日自动关闭修正：计时器改用 Foundation 导出的 common-modes 对象，修复错误模式导致消息不消失的问题。`notice_timer_test.go` 通过真实主事件循环验证四种普通状态、加载转结果和事件跟踪模式的自动关闭及资源清理；原有手动时钟用例不能替代该调度回归。默认成功/信息 4 秒、警告/错误 8 秒，加载常驻。

同日 Loading 复核：保留已正确的常驻和终态重新计时逻辑；隐藏/禁用 Loading 关闭按钮，并拦截迟到原生 action，保留程序取消与销毁清理。已显示条目更新时保留优先级，避免完成结果被等待中的 Loading 挤回队列。新增原生交互及实际时钟用例覆盖关闭恢复、重复调用、旧过期条件撤销和四种终态的新展示时长；原有窗口销毁及关闭周期隔离测试继续覆盖资源清理。

同日可见固定面板停钟修正：权限引导或粘贴让出 key 后，固定面板仍可见，原非 key 暂停策略使终态永不关闭。改为可见面板继续计时，隐藏、悬停和 Toast 关闭按钮的活动键盘焦点仍暂停；失焦窗口残留的 `firstResponder` 不算活动焦点。真实非 key NSPanel 回归在修正前复现停钟，修正后验证四种终态、默认 8 秒错误、Loading 转结果、重复更新、隐藏恢复及卡片/句柄/timer 清理通过；不将既有 HUD 时钟测试作为主面板验收依据。

同日可选操作入口：增加不可变 `NoticeAction` 与图标按钮，按需展示箭头、Tooltip 和无障碍名称；有限原生轻移动画尊重减少动态效果。辅助功能权限失败通过箭头前往现有系统设置入口，取消自动 Modal。点击不隐式关闭或续时；Loading 隐藏动作，终态恢复后沿用原计时器。具体 API、去重、焦点和生命周期规则见消息系统文档；真实系统设置跳转、物理键盘导航与 VoiceOver 人工验收仍待补。

同日跨宿主身份修正：句柄转移至 HUD 后继续保留初始业务 ID 与调用代次，目标已有同 ID 时只保留较新的调用，避免重复操作入口或迟到结果覆盖；队列仲裁与源卡片清理不影响目标句柄。隐藏、窗口关闭、队列驱逐及新旧目标冲突的原生回归通过，详见消息系统文档。

同日 NSGo v0.5.0 升级：调研正式版文档及源码后保留原生 Toast 和既有 Manager，采用官方 `apple.OnMain` / `apple.NewBlock` 替换自维护调度和回调构造。全项目普通/race、NSGo 检查、开发构建及实际 NSRunLoop 同步调度测试通过；人工验收状态不变，详见依赖升级记录。

同日折叠堆叠：参考 NSGo Gallery 与固定 v0.5.0 Go 源码，默认三层按 14pt 露出、每层缩窄 5%，悬停以 8pt 间距展开，统一跟踪区域包含间隙；活动按钮焦点维持展开，常驻消息也能在焦点离开后收起，销毁取消延迟回调。后层控件隐藏并拒绝迟到 action，不可见 Loading 停止 spinner；HUD 顶部锚点保持前景卡片位置。保留上限 16 条、同优先级先进先出的队列，短窗口可降为一张，移除排队数量标签。最终格式检查、Go/vet/race、NSGo check/test 及独立开发构建通过；用户实际试用后确认本次 Toast 功能正常，详细命令和未覆盖范围见消息系统文档。

同日实例复用优化：将操作 ID、调用代次与展示比较分开，重复 Show/Update 不再增加次数或刷新内容，只重置生命周期和当前回调；同一操作的 Success/Error → Loading → Success 复用原记录和原生卡片。检查更新及其它耗时入口使用稳定 ID，公共 `ShowNotice` 保持跨窗口归属，隐藏转移立即清理源展示，旧句柄不能影响新调用。箭头改为左右各 3pt、每程 0.36 秒的持续原生动画，重复触发不重置相位；隐藏、Loading、遮挡、减少动态效果和销毁均正确停止/恢复。等待取消和终态驱逐及时清理登记，不改变其它 Toast 的关闭时间；详细测试、命令及人工验收边界见消息系统文档。

推送前复核补齐隐藏/最小化窗口取消时的 Ending 清理，以及更新检查旧回调在确认和打开下载地址期间覆盖新调用的问题；均补充回归测试，不扩大原有人工验收结论。

同日来源应用权限：权限记录从 `settings.json` 移入 SQLite `clipboard_app_permissions`，增加 `origin` 区分系统默认与用户选择；设置列表只合并权限记录与实时运行应用并排除 EcoPaste 自身。按 2.0.0 兼容性基线，旧设置与旧备份规则不再迁移，相关导入代码与测试已删除。`TestAppRegistry*`、`TestSourceAppPermissions*`、`TestSettingsModel*` 与全项目 Go 测试通过；真实设置窗口的启动/退出刷新与重启持久化仍需人工复核。

## 13. 跨平台架构准备（2026-12-09）

> 2026-12-09 记录：当时仍只支持 macOS；以下记录公共边界的调整，不代表当时 Windows/Linux 可构建或已验收。后续 Windows/Linux 跨平台实施见 [25-cross-platform-adaptation.md](./25-cross-platform-adaptation.md)；系统服务变更另见 W-11 / W-13，完整能力评估见 `15-cross-platform-foundation.md`。

| ID | 模块 | 状态 | 验证方式 |
| --- | --- | --- | --- |
| A-01 | 历史、预览、备注事件与拖拽展示数据 | 已通过（公共契约分离） | 八个纯数据类型归属 `internal/presentation`，没有平台导入或 macOS 别名；所有消费者直接使用新类型。全仓 Go/vet/race、NSGo 检查与开发构建通过；文件行深浅色/搜索四张快照与基线字节一致，原生预览/选择/生命周期与命名 pasteboard 拖拽测试通过。物理拖放、多屏和完整主题验收仍按原条目跟踪 |
| A-02 | 设置展示数据与事件 | 已通过（公共契约分离） | 五个设置数据类型归属 `internal/presentation`，字段与事件不变；全仓 Go/vet/race 和 NSGo 检查/构建通过。原生控件/来源应用/快捷键事件测试通过；隔离开发包验证快捷键接受与重复拒绝、数字调整、采集顺序和来源应用模式变更，页面切换及文件持久化正确，退出成功 |
| A-03 | 采集格式与优先级规则 | 已移除（2026-12-14） | 格式优先级设置删除后，`internal/capture` 不再有调用方，随之删除；表示选取改用 `internal/clipboard` 内的固定顺序，设置、app 与 macOS 控件不再共享排序词汇。当时的抽取结论保留在 `15-cross-platform-foundation.md` 第 5 节 |
| A-04 | 图像文件元数据 | 已通过（公共文件能力） | `storage.ImagePixelSize` 统一承担图片文件尺寸读取与解码器注册，app 历史行和预览复用；空路径、缺失、目录、损坏与未知格式回退保持不变。`TestImagePixelSizeReadsRegisteredFormats`、`TestImagePixelSizeRejectsUnreadableInput` 与相关包测试通过；当前仍仅验证 macOS 构建，平台文件能力待接入时复核 |
| A-05 | 快捷键录制规则 | 已通过（公共领域规则） | `internal/shortcut` 集中修饰键、支持键名、独立功能键、比较与录制状态机；app 设置校验和 macOS 录制控件共用。纯逻辑测试与原生 glyph/录制测试通过；键码与显示仍为平台专属，Windows/Linux 接入时补各自事件映射 |
| A-06 | 面板与分组展示契约 | 已通过（公共契约复用） | 删除 `ui.GroupOption`、`ui.HistoryDisplay` 与三组行为结构，统一使用 `presentation.GroupOption`/`PanelDisplay`/`PanelBehavior`；app 设置快照和 UI props 只传共享契约。UI/app 测试通过，未改变原生布局与事件 |
| A-07 | 历史列表视图模型 | 已通过（公共视图模型） | 历史查询、条目、预览、面板选项、打开行为及行格式化逻辑移入 `internal/presentation`；app 历史模型不再引用 ui 数据类型，ui 只保留消费方接口与视图状态。presentation/app/UI 与全仓测试通过 |
| A-08 | 应用元数据契约 | 已通过（公共数据契约） | `RunningApp` 收敛为 `sourceapp.AppInfo`，macOS 应用发现返回公共类型，app 注册表与测试不再依赖 `native/macos` 的应用结构。sourceapp/native/app 测试通过；平台应用枚举与图标仍留在 macOS 桥接 |
| A-09 | 字节大小展示 | 已通过（公共展示规则） | `formatBytes` 移至 `presentation.FormatBytes`，文件行、预览、备份与托盘共用；输出格式与边界值不变。presentation/app 测试通过 |

## 14. 打包体积复核（2026-12-12）

完整体积清单、官方依据、未采用方案和复现命令见 [19-package-size-audit.md](./19-package-size-audit.md)。本轮不调整功能或数据契约，也不以构建成功替代既有人工验收。

| 范围 | 本轮结果 | 验证与边界 |
| --- | --- | --- |
| I-02 文案目录 | 移除只承担普通字符串查表的 `go-i18n` 及其模板反射路径，继续使用 NSGo 官方语言匹配；JSON、Key、格式化与响应式接口保留 | 隔离基线的 549 个 Key × 中英文 1,098 条旧实现输出逐条一致；缺失/空译文回退、未知 Key、非法目录值与并发切换测试通过；全仓 Go/vet/race、依赖校验通过；Apple Silicon 实测中英文切换、设置、容量通知、搜索空状态及图片预览，HTML 样本字符集问题与其余人工验收边界见审计文档 |
| macOS 双架构分发 | arm64 DMG 7,384,576 → 6,469,632 B（−12.39%），x64 DMG 8,705,024 → 7,599,616 B（−12.70%）；应用分别减少 3,701,816 / 4,066,136 B | 隔离同源构建、相同工具链与测量脚本；NSGo 双架构检查及构建通过，`nsgo test` 为 0 个场景；尚不代表签名公证、真实更新或完整物理交互验收 |
| 体积跟踪 | 增加普通文件逻辑字节统计、基线 JSON 比较、`make size` 与 CI 构建后记录 | 不重复计算符号链接；v0.7.0 已移除 Sparkle.framework，后续构建重新测量（历史基线见 19）；SQLite 内联和 shader tag 实验收益不足，未写入默认构建 |

## 15. 验收记录规则

- 每完成一项，把状态改为 `已通过`，并在验证列补充实际命令、截图路径或手动步骤编号。
- 重要的产品取舍必须写明理由，不能只写“已通过”。
- 新增功能先加入本表，再实现，避免 checklist 与代码脱节。
- 迁移完成与发布验收要求 P0/P1 不存在 `待迁移` 或 `迁移中`；P2 例外必须记录。旧栈参考目录的删除不改变验收状态。

## 16. 2026-12-15 移除维护功能

按用户要求彻底移除设置“数据”页的「维护」区域及存储用量、未使用的缓存相关界面与代码。删除设置页维护卡片和两个操作按钮，以及 `storage.usage` / `storage.clean` 设置命令、`settingsModel.showStorageUsage` / `cleanCache`、`settingsWiring.showStorageUsage` / `cleanCache`、`internal/app/settings_maintenance.go`、`internal/storage/usage.go` 与相关 i18n 文案和 Key。

未使用缓存清理能力保留并改为后台自动运行：`startCacheCleanup` 随 `startClipboard` 启动，立即执行一次后每 24 小时执行；按数据库引用只删除未被引用的图片、应用图标和文件图标，并跳过最近 1 小时内修改的文件，避免误删刚写入而记录尚未提交的缓存。无手动入口，也不在界面展示。

## 17. Issue #1446：空白文本采集与展示（2026-12-17）

Issue 在 1.1.0 中反馈 IDEA 复制换行、Tab 等内容后无记录；当前采集链路也先对 `payload.Text` 执行 `TrimSpace`，纯空白因此被判为空字符串，普通文本的首尾空白则在持久化前丢失。

修复后的约定：

- 采集保存原始文本，仅真正的空字符串不生成记录。正文、富文本的纯文本回退、搜索文本、内容哈希和字节大小均以原文为准；不同空白保持独立，相同内容继续去重。
- 普通文本摘要沿用 trim 与 256 字符上限；纯空白摘要保留原始前 256 个字符。展示层将空格、Tab、LF、CR、VT、FF 显示为 `␠`、`␉`、`␊`、`␍`、`␋`、`␌`，其他 Unicode 空白显示对应转义编码。
- 列表标题和纯空白预览标题使用可见摘要；预览正文保留原文，选区复制继续由 `NSTextView` 处理。纯空白的 HTML/RTF 预览使用原始纯文本回退，避免富文本解析折叠字符；整条复制、纯文本复制、粘贴及拖出仍使用各自原始表示。
- 预览不使用 `NSLayoutManager.showsInvisibleCharacters` / `showsControlCharacters`：本机强制重建字形布局后，单独 Tab、LF、CRLF 在开关前后的原生位图没有差异，无法稳定解决内容不可见的问题。标题使用系统文本控件，保持正文的原生选择和复制语义。

针对性回归：

- `TestCaptureWhitespaceRoundTrip`、`TestCaptureWhitespaceDistinguishesDifferentContent`、`TestCaptureEmptyTextRemainsExcluded`、`TestCaptureRichTextPreservesWhitespaceFallback`、`TestCaptureWhitespaceCountsTowardsTextLimit` 覆盖真实 SQLite 往返、哈希/大小、空串、去重、HTML/RTF、来源应用纯文本规则和大小边界；既有 Guard 用例补充空白及富文本空白写回。
- `TestHistoryWhitespacePreservesOriginalContent` 覆盖 Capture → List → Preview → Drag → Copy/CopyPlain → Activate → Delete，确认符号只参与展示。
- `TestPreviewWhitespacePreservesSelectedText` 使用独立命名 pasteboard 验证真实 AppKit 选区写回；`TestPreviewWhitespaceLabelsRenderInBothAppearances` 检查深浅色原生位图中的可见标题；`TestPreviewLongWhitespaceRemainsScrollable` 检查长空白滚动、尺寸限制和切回普通文本。

本轮检查通过：`CGO_ENABLED=0 task verify`（Changelog、格式、vet、全仓 Go 测试）、`CGO_ENABLED=1 go test -race ./...`、`CGO_ENABLED=0 task check` 与 `CGO_ENABLED=0 task build-dev`（arm64/x64 应用与 DMG，均为 `com.ayangweb.eco-paste.dev`）。`nsgo test -env ECOPASTE_HOME=/tmp/ecopaste-1446-validation/nsgo-runtime cmd/ecopaste` 执行成功但为 0 个场景；原生回归覆盖来自上面的 Go 测试。

IDEA 内的真实复制/回贴、Intel 硬件运行仍待人工验收。原生测试使用合成内容、独立窗口与命名 pasteboard，应用构建使用开发身份。

## 18. Issue #1413：多格式保留（2026-12-26）

Issue 希望剪贴板同时包含多种格式时，不再只按固定优先级保留最具体的一种，而是可开启配置同时保存全部格式内容。实现采用“同一快照按格式拆分为多条独立历史记录”，不改数据库 schema，每条记录都能按原有方式单独搜索、预览、复制和粘贴。

约定与实现：

- **配置**：`clipboard.capture.keepAllFormats`（默认 `false`，设置路径 `capture.keepAllFormats`）；关闭时 `buildItems` 继续调用原有单条 `buildRepresentation`，行为与之前一致。首次安装、旧 `settings.json` 缺字段、备份合并、数据目录迁移与 1.x 导入均保持 `false`。
- **采集**：`internal/clipboard/ingest.go` 的 `buildAllRepresentations` 依次生成 files、image、HTML、RTF、纯文本条目，并按反序 Upsert，使最具体格式拿最新时间并排在列表最前；返回第一项 ID，`deduplicated=true` 仅当本次所有写入行都命中已有记录，`changed=true` 表示至少写入一行。同一快照内 `Kind+ContentHash` 相同项去重（纯文本与 HTML 内容相同时保留 HTML 子类型）。HTML/RTF 仍要求非空纯文本且来源应用非“复制为纯文本”；敏感内容整快照阻断与“跳过敏感内容”策略不变，脱敏覆盖三个文本表示。超限文本格式单独跳过；坏图在其他格式可用时跳过并记录延迟错误，只有图片且失败时仍返回错误；文件图标缓存只在存在文件引用且所有行持久化后调用一次。
- **UI 与诊断**：macOS、Windows/Linux 共享设置页的“剪贴板 → 采集”卡片新增“保留多种格式”开关和问号说明，中英文文案为“保留多种格式”/“Keep Multiple Formats”；诊断报告 `settings` 增加 `keepAllFormats`。
- **macOS**：`ReadPasteboard` 本来就一次读取 Text/HTML/RTF/PNG/Files，无需改读取层；设置页控件与开关路径测试覆盖新行。
- **Windows**：`ReadPasteboard` 同样一次读取全部格式，共享 `clipboard.Service` 负责拆分；新增原生 `TestRichTextClipboardRoundTripWhenClipboardIsTextOnly` 验证文本/HTML/RTF 同时读写往返。
- **Linux**：默认路径保持原优先级；开启后 X11 用 `ReadRichClipboardAll` 同时读取 HTML 与 RTF，GDK 回调不再遇到文件/图片提前返回；Wayland `waylandPayloadFromSelection` 与 Xwayland `x11ClipboardPayload` 收集同一选区的全部可用格式，单个可选 target 失败跳过，选区变化中止；自写抑制指纹仍按基础表示计算，富文本不参与。

测试与验证：

- `internal/clipboard/multiformat_test.go`（10 个专项测试）：默认关闭只存 files；开启保存 5 行并校验图片存储与搜索文本；全量重复 `deduplicated=true` 且复用计数增加；部分重复新增缺失行且 `deduplicated=false`；同内容文本/HTML 去重；来源应用复制为纯文本只保留 image+plain；敏感跳过整快照无写入；脱敏覆盖三种文本表示；超限跳过保留其他格式；坏 PNG 跳过继续保存、仅坏图返回错误；文件图标缓存只调用一次且调用时 5 行已持久化。设置层、应用层、桌面装配层、共享 UI 布局与 macOS 原生设置控件测试同步更新。
- Linux：`internal/desktopapp/linux_clipboard_test.go` 覆盖 KeepAll 多格式读取、失败图片/远程文件跳过、可选 target 失败跳过与唯一 target 失败返回、选区变化中止、指纹忽略额外格式；`linux_xwayland_clipboard_test.go` 覆盖多格式 payload；`internal/native/linux/richclipboard_test.go` 在 Xvfb 下验证默认只读 HTML、开启后同时读 HTML+RTF。
- Windows：`internal/native/windows/clipboard_test.go` 新增文本/HTML/RTF round-trip 测试，仅在剪贴板为空或纯文本时运行以免覆盖用户内容。
- 自动检查：macOS `CGO_ENABLED=0 task verify`、`task check`、`task build-dev` 通过；Linux（Go 1.27.5）全包 `go vet`/`go test` 与 Xvfb 下 `TestRichClipboard*` 通过；Windows（Go 1.27.5）全包 `go vet`/`go test` 与富文本 round-trip 测试通过。macOS 真机使用开发版（隔离 `ECOPASTE_HOME`）验证设置开关持久化，并用同时包含 HTML/RTF/纯文本的剪贴板确认数据库生成 `html`、`rtf` 与纯文本三条记录；Windows/Linux 视觉截图与真机 GUI 交互未在本次自动验证中覆盖。
- 截图（macOS，浅色）：[默认关闭](../assets/nsgo-migration/issue-1413-keep-all-formats-off.png)、[开启后](../assets/nsgo-migration/issue-1413-keep-all-formats-on.png)。

## 19. 剪贴板历史多选（2026-12-30）

社区高频需求集中在批量删除、收藏、分组、合并粘贴及按选择顺序操作（#260、#304、#1079、#1085、#1341、#1373、#1429），同时需要保护收藏/置顶记录并支持纯键盘操作（#720、#1265、#149）。实现采用显式多选模式和共享选择模型，macOS 原生面板与 Windows/Linux 共享界面保持一致交互。

约定与实现：

- **选择模型与入口**：`internal/presentation/multiselect.go` 的 `MultiSelection` 独立保存点击顺序、位置索引与范围选择锚点；序号表示点击顺序和合并粘贴顺序。多选入口位于搜索框右侧、其它工具栏按钮左侧，选择模式下同位置切换为强调色的退出按钮；清除历史按钮保持可见并保留原位，避免进入/退出多选时搜索框和工具栏跳动。Esc 或退出按钮结束；Cmd/Ctrl+A 全选当前搜索/筛选结果，可跨页。多选态下单击切换勾选，Shift 连续范围，Cmd/Ctrl+Shift 追加范围；右键未勾选行会将其加入选择并保持多选态。搜索词、集合或内容筛选变化时结束多选。
- **键盘与焦点**：勾选集合与键盘焦点分离，方向键、Home/End、Page Up/Down 只移动焦点，Shift+↑/↓ 扩展范围，Space 切换焦点行勾选；复制、粘贴、删除、收藏、置顶等快捷键（含自定义绑定）在多选态路由到批量操作，数字快捷粘贴被屏蔽。搜索框为空时按空格切换焦点行勾选，Shift+↑/↓ 仍以搜索框为空为条件避免干扰文本编辑。固定窗口失去焦点但面板仍可见时保留当前多选与临时浮层，只在面板隐藏时清理，与 macOS 一致；Windows/Linux 共享同一逻辑。
- **批量操作与存储**：`internal/clipboard/selection.go` 与 `internal/database/selection.go` 实现合并复制/粘贴（文本按换行拼接，上限 64MB；图片和文件按选择顺序暂存为文件列表，上限 512MB；文本与非文本混选报错）、批量收藏/取消收藏、置顶/取消置顶、移动分组和删除；批量菜单按当前顺序或反序复制/粘贴（`BatchRequest.Reverse`，不改变界面中的编号顺序）。使用 SQLite `json_each` 保持顺序并避开变量参数上限，事务内二次校验受影响行数，记录变化时回滚并提示重新选择。收藏和置顶记录批量删除时受保护，确认框显示保留数量，全部受保护时直接提示。
- **操作区与提示**：底部不再摆放批量操作按钮，只保留多选计数（使用主文字色强调）与快捷键帮助按钮；批量复制/粘贴（含反序）、收藏、置顶、移动分组和删除统一通过右键菜单与快捷键完成，菜单动作两端保持一致，反序复制/反序粘贴仅在选中多条可传输内容时出现。多选入口提供“操作名称：用途”tooltip（中英文同步），入口使用清单勾选图标。多选态下头部清除历史按钮切换为删除所选：未选择记录时禁用，选择后启用并只删除选中且可删除的记录，仍走批量删除确认与收藏/置顶保护，不再触发清除全部历史。
- **刷新与边界**：后台新增/刷新时保留仍有效的勾选并重新编号；仅在全量结果加载完成时清理已消失记录，部分分页时保留跨页选中；焦点记录消失后回退到相邻行；失败后重新加载列表。空选择时右键菜单不展示批量动作，批量移动分组前校验分组存在。
- **视觉**：macOS 新增 `EcoPasteSelectionBadge` 自绘 18pt 序号圆盘（未选空心圆，已选蓝底白字），按 100/1000/10000 阈值缩小字号；选中卡片统一使用系统选中填充与白字且不绘制焦点描边，键盘焦点落在未选中行时复用悬浮卡片提亮，鼠标取消勾选立即恢复默认卡片与文字颜色，并主动清理 AppKit 单元格强调背景样式残留；Windows/Linux 共享界面同步徽标、字号、选中填充和键盘焦点提亮，移除列表行系统焦点描边，深浅色模式保持一致。
- **多选入口与操作区更新**：macOS 头部工具栏新增多选槽位（位于搜索框与清除历史之间，间距 10pt/2pt 与既有头部栅格一致），Windows/Linux 共享头部同步调整；清除历史在多选态保持原位并切换为删除所选，未选择时禁用；底部仅保留计数与快捷键帮助，计数强调和右键菜单动作两端保持一致，反序复制/粘贴共享 `BatchRequest.Reverse` 写入顺序逻辑。

测试与验证：

- 新增 `TestSelectionIndex`、`TestNextRowIndex`、`TestMultiSelectionRetainRenumbersClickOrder`、`TestMultiSelectionRequestReverseKeepsClickOrder`、`TestMultiSelectionOptionsAndBadgeSizing`；`TestSelectionTransferWritesOnceInClickOrder`、`TestSelectionReverseTransferReversesPayload`、`TestSelectionFilesAndImageCleanup`、`TestSelectionBatchMoveRequiresExistingGroup`；`TestMatchingItemsAndAtomicSelection`、`TestLargeSelectionExceedsLegacyParameterLimit`（1200 条全选查询、受保护删除与删除）；macOS `TestPanelBatchNativeSelectionAndDispatch`、`TestPanelBatchKeyboardFocusAndBackgroundPrune`、`TestPanelBatchAddSelectionRowKeepsSelectionMode`、`TestPanelBatchCustomShortcutsRouteToBatch`、`TestHistoryMultiSelectionUncheckRestoresRowAppearance`、`TestPanelSearchWidthLeavesRoomForToolbar`、`TestPanelHeaderToolbarOrder`、`TestContextMenuAccelerators`；共享界面 `TestPanelBatchClicksAndKeyboard`、`TestPanelBatchSelectAllAndProtectedDelete`、`TestPanelBatchMenuAndEscape`、`TestPanelBatchHeaderEntryWithoutFooterActions`、`TestPanelBatchReverseTransferAndRightClick`、`TestPanelBatchSearchOwnsEditing`、`TestPanelBatchArrowFocusPreservesSelection`、`TestPanelPinnedFocusLossKeepsMultiSelection`、`TestPanelBatchBackgroundRefreshPrunesAndKeepsFocusFallback`、`TestPanelBatchCustomizedShortcutsRouteToBatch`、`TestPanelMultiSelectionStatesKeepCleanCards`。
- 自动检查：`gofmt`、`go vet ./...`、`go test ./...`、`task verify`、`task check`、`task build-dev` 通过；多选相关包与用例 `go test -race` 通过。全量 `task race` 在无关设置页测试 `TestSettingsSourceAppsRulesPopoverCombinesRules` 触发数据竞争（单独重跑复现，见 `settings_apps.go` 与 `settings_apps_test.go`），本次未修改该路径。
- 平台验证：macOS 原生深浅色视觉通过截图检查；Windows/Linux 仅通过共享界面无头测试，未做真机截图交互验证。
- 截图（macOS，初版多选布局）：[浅色](../assets/nsgo-migration/history-multiselect-light.png)、[深色](../assets/nsgo-migration/history-multiselect-dark.png)。后续调整已将多选入口移至搜索框右侧、移除底部批量操作按钮（统一改由右键菜单与快捷键完成）、让头部清除历史在多选态作为删除所选按钮并增加反序复制/粘贴，截图待 macOS 真机验收时同步更新。

## 20. 剪贴板内容编辑（2027-01-01）

社区 Issue 持续要求直接编辑已保存的剪贴板文本（#324、#1125、#1133、#1145、#1214、#1239、#1374、#1392、#1425、#1429；#1086 的选区诉求由预览选区复制覆盖）。实现提供右键“编辑文本…”与默认 ⌘E / Ctrl+E 的快捷键，macOS 使用面板旁侧 popover，Windows/Linux 使用共享模态编辑对话框，支持显式保存/取消、未改动直接关闭、保存失败保留草稿、点击外部防止丢失脏数据；富文本条目以纯文本编辑并提示保存后仅保留纯文本。

数据层只更新文本内容及其派生字段（哈希、搜索文本、摘要、大小、子类型、敏感标记），不刷新 `updated_at`，不改收藏、置顶、分组、备注与创建时间；空串拒绝、纯空白允许、大小沿用采集上限、重复内容保留行身份、编辑不回写系统剪贴板。完整需求、竞品调研、设计与验证见 [剪贴板内容编辑](./28-clipboard-text-editing.md)。

验证：新增 `internal/clipboard/edit_test.go`、`internal/database/items_test.go`（`UpdateText`）、`internal/app/history_edit_test.go`、`internal/ui/history_edit_test.go`、`internal/desktopui/panel_edit_test.go`、`internal/native/macos/panel_edit_popover_test.go` 及 Linux/Windows 装配测试；`gofmt`、`go vet ./...`、`go test ./...`、Linux/Windows `go vet ./internal/desktopapp` 通过。macOS 真机人工交互及 Windows/Linux 真机界面尚未验收。

## 21. 快捷键与组件交互归属（2027-01-01）

状态：统一机制已实现，自动回归覆盖共享策略、NSGo 组件与 macOS 原生事件；目标平台人工交互验收仍待补齐。

复制、粘贴、删除、导航等窗口快捷键先验证当前窗口、焦点、IME、选区与交互范围，再执行条目动作。Popover、Dialog、输入、选择器和菜单保有自己的编辑与操作键；搜索只保留明确的列表桥接键。普通工具栏按钮保留 Enter/Space，列表焦点、非编辑组合键及原有批选体验继续可用。预览选区复制并入同一决策，普通/纯文本复制、自定义绑定、禁用整条 Copy、复制失败、焦点切换均使用当前选区契约。

macOS 通过公共 Popover/菜单生命周期与原生 responder 事实保护所有窗口分发入口；Windows/Linux 复用 NSGo 模态隔离，非模态弹层使用可嵌套的统一交互范围，可变快捷键由可销毁的绑定代持有。面板隐藏、失活、组件卸载及搜索/列表原生 Enter 回调也验证所有权，避免旁路和陈旧绑定。没有新增依赖或改变快捷键存储格式。

验证范围、成熟项目依据、实现文件与真实命令结果见 [快捷键与组件交互的统一路由](./29-shortcut-interaction-routing.md)。macOS 原生测试使用真实 AppKit 控件与事件、私有 pasteboard；共享界面使用 headless 组件交互，Windows/Linux amd64/arm64 通过交叉静态检查。这些检查不等同于目标系统人工验收，真实应用 Edit 菜单鼠标操作与通知时序仍需手工验证。

2027-01-02，Issue #1623：全局与窗口快捷键支持 Shift 作为唯一修饰键，录制、保存、独立开关、动态改绑、帮助展示、冲突与注册失败回滚共用现有链路；全局无修饰普通键仍被拒绝，窗口作用域按 33 号文档允许单字母。窗口搜索和编辑器保留文本输入，Shift+上下与 Shift+点击保留范围多选。macOS 的默认 Enter/Space/Escape 旁路和 Windows 非激活面板字符转发已同步处理，设计与验证边界见 [29 号文档的 Shift 单修饰键小节](./29-shortcut-interaction-routing.md#shift-单修饰键issue-16232027-01-02)。macOS Carbon 实际注册/释放已验证，Windows/Linux 真实桌面、不同输入布局与 IME 仍需验收；不据此提升其他平台人工验收状态。

## 22. Issue #1618：默认固定剪贴板窗口（2027-01-02）

设置新增 `clipboard.window.defaultPinned` 布尔值（默认 `false`，设置路径 `window.defaultPinned`）。macOS、Windows 与 Linux 均放在既有“交互 → 打开剪贴板窗口时”分组，位于“窗口位置”之后；使用原生开关及标题旁问号，说明收在问号帮助中，中英文层级与顺序保持一致。

行为与范围：

- 开启配置后，每次从逻辑隐藏状态打开窗口时自动固定，覆盖快捷键、托盘、中键和显式显示等入口；使用既有固定行为，保持置顶且失焦不隐藏。主动关闭、隐藏快捷键与取消固定继续可用。
- 工具栏按钮或窗口快捷键手动切换固定状态不写入默认设置；配置开启时，下次从隐藏状态打开会重新固定。配置关闭时沿用原有运行时状态，手动固定可跨隐藏/打开保留，新进程初始为未固定。
- 窗口仍可见时的重新聚焦、设置刷新及固定窗口粘贴后的焦点恢复保留当前手动状态，不再次固定或取消固定。默认固定与筛选清空、滚动到顶部相互独立。
- 本项实现 Issue 的默认固定开关；Issue 提及可进一步考虑的普通窗口模式属于另一项行为设计，本次没有增加第三种模式。

验证与边界：

- 已通过 `go test ./internal/settings ./internal/presentation ./internal/i18n ./internal/app`。`TestWindowDefaultPinnedDefaultsAndPersists` 覆盖默认关闭、开启/关闭后重新读取、JSON 字段名称及其他窗口设置保留；`TestWindowDefaultPinnedRejectsInvalidTypes` 覆盖无效输入不改变内存或文件；`TestSettingsModelAppliesPaths`、`TestSettingsModelAcceptsEveryVisiblePath` 覆盖设置模型写入、投影及重新读取，中英文目录完整性与窗口指代检查同时通过。
- macOS 27.3 arm64、Go 1.27.5、NSGo v0.8.0：`CGO_ENABLED=0 task verify`、`task race`、`task check`、`task build-dev` 通过；开发包使用独立身份并完成 macOS arm64/x64 构建。`nsgo check -target windows_arm64,windows_x64,linux_x64,linux_arm64 cmd/ecopaste` 交叉静态检查通过。`nsgo test cmd/ecopaste` 返回 0 个用例，不计作交互验收。
- `TestHistoryDefaultPinFollowsWindowOpening`、`TestHistoryDefaultPinCommandReachesNativeOnColdOpen` 覆盖冷启动命令、打开/重新聚焦、临时取消固定、下次打开、默认关闭时保留手动状态与显式隐藏；`TestPanelDefaultPinCommandAndManualToggleStayInSync` 使用真实 AppKit 面板校验 pin 命令、工具栏标签和失焦策略；共享桌面打开策略和中英文设置布局、帮助悬停/聚焦亦有自动回归。
- 真实 AppKit 设置截图已在中文浅色及英文深色下复核，无标题/问号重叠或裁切；使用合成设置值，未读取剪贴板或用户配置。截图夹具不包含 NSGo 外层导航栏，使用系统非活动窗口开关样式。
- Windows/Linux 桌面、Intel 硬件和真实跨应用粘贴仍未人工验收。无头交互、原生夹具或交叉构建均不等同于目标桌面人工验收。

| macOS 中文浅色 | macOS 英文深色 |
| --- | --- |
| ![默认固定窗口设置，中文浅色](../assets/nsgo-migration/default-pin-zh-light.png) | ![默认固定窗口设置，英文深色](../assets/nsgo-migration/default-pin-en-dark.png) |
