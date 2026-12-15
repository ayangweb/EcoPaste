# 22 · 历史记录存储空间上限

> 日期：2026-12-15
> 范围：`clipboard.history.maxStorageMb` 设置、历史存储统计、按空间清理与设置窗口“历史记录”卡片。

## 1. 背景

历史记录原先只有两项限制：保留时长 `clipboard.history.retention` 和最大记录数 `clipboard.history.maxCount`。
两者都约束不了单条记录很大、总量仍然持续上涨的情况，例如持续复制大段文本或图片。
新增按存储空间占用的上限，超过时自动清理较早的记录，直到回落到上限以内。

## 2. 容量统计口径

不能用 `clipboard_items.size` 求和代替实际占用：该列只记录一份原始表示的字节数，
不包含 `search_text` 副本、`summary`、`note`、SQLite 索引与 FTS5 影子表，也不包含图片缩略图；
文件记录的 `size` 还是空值。

容量统计按“可归属到历史记录的实际占用”计算，分两部分：

1. SQLite 页占用：用 `dbstat` 汇总 `clipboard_items` 表、它的全部索引和 FTS5 影子表
   （`clipboard_items_fts_*`）的 `pgsize`。`dbstat` 按整页统计，页内空隙和 overflow page
   都包含在内，删除后释放的页也会随之从统计中消失。
2. 图片文件：`resources/clipboard-images` 下 `origin` 与 `thumbnails` 的文件大小总和
   （`ImageStore.Usage`）；逐条估算时用 `ImageStore.FileSize` 同时计入原图和缩略图。

不统计与历史无关或共享的数据：`settings.json`、日志、窗口状态、应用图标/文件图标缓存和备份。
这些不是某条历史记录的占用，计入会把配额与无关数据绑定。

## 3. 清理策略

- 每次 `Service.Cleanup` 仍先按现有规则执行保留时长和最大记录数清理，然后执行存储空间清理。
- 存储空间清理先量当前占用；未超过 `maxStorageMb` 时不做任何事。
- 超过时，`database.CleanupCandidates` 返回全部未受保护记录并按 `created_at ASC, id ASC`
  排序（最旧在前）；候选的估算字节数来自
  `COALESCE(size, LENGTH(content)) + LENGTH(search_text) + LENGTH(summary) + LENGTH(note)`，
  图片记录改用 `ImageStore.FileSize` 的实际文件大小。
- 累加最旧候选直到覆盖 `当前占用 - 上限`，用一次带 `RETURNING` 的
  `DeleteOldestUnprotected` 删除，并沿用现有 `removeImages` 删除图片原图和缩略图。
- 删除后重新量占用，仍超限就继续；直到不超过上限，或没有可删的未受保护记录为止。
  每次只删到“刚好低于上限”，不设额外低水位，尽可能保留较新的内容；单条记录不可拆分，
  所以最多超过一条记录的粒度。
- `is_pinned` / `is_favorite` 记录与现有清理一致地始终受保护。若仅受保护记录就超过上限，
  不删除它们并结束本轮（占用保持超过），不牺牲用户明确保留的内容。

## 4. 与现有规则的协同

- 三项规则共用 `settings.History` 和同一个 `startCleanupLoop`：`historyCleanupEnabled` 在
  `maxCount > 0`、`maxStorageMb > 0` 或保留时长有效时都会启用。任何一项修改都会使整个
  `settings.History` 比较不相等，从而立即执行一次清理并重设定时器；默认全部关闭时仍然
  不创建定时器、不访问数据库。
- 一轮清理按 保留时长 → 最大记录数 → 存储空间 的顺序执行。后面规则看到的是前面规则删除后的
  集合，只会再减少不会恢复；三条都只删 `is_pinned = 0 AND is_favorite = 0` 的记录，最终集合
  同时满足三种限制，不冲突。启动时立即执行、每 15 分钟执行、删除后 `runtime.Signal()`
  刷新面板的机制不变，无需用户手动触发。

## 5. 配置与交互

- 设置字段：`clipboard.history.maxStorageMb`（uint32，单位 MB），默认 `0` 表示不限，不改变
  现有用户的行为。
- 设置页“剪贴板 → 历史记录”卡片在“最大记录数”后增加一行“存储空间上限”下拉，选项为
  `不限 / 1 GB / 2 GB / 4 GB / 8 GB / 16 GB`（值 `0 / 1024 / 2048 / 4096 / 8192 / 16384`），
  沿用既有 `addPopup` 样式，不引入数字输入等新控件。
- `SettingsValues.MaxStorageMB` 回读当前值；`history.maxStorageMb` 命令解析字符串并写
  `clipboard.history.maxStorageMb`；诊断报告的 settings 段增加 `maxStorageMB`。

## 6. 验证

- 存储口径：`TestHistoryStorageBytesCountsHistoryIndexesAndFTS`、`TestImageStoreUsageCountsOriginalsAndThumbnails`。
- 清理：`TestCleanupCandidatesAreOldestUnprotectedFirst`、`TestDeleteOldestUnprotected`、
  `TestCleanupByStorageKeepsNewest`、`TestCleanupByStoragePreservesProtectedItems`、
  `TestCleanupCombinesAllHistoryLimits`、`TestStorageLimitBytes`。
- 自动调度与设置：`TestHistoryCleanupEnabled`、`TestCleanupLoopFollowsEnabledLimits`、
  `TestMaxStorageSettingCleansHistoryImmediately`、`TestSettingsModelAppliesPaths`、
  `TestSettingsControlsEmitTheirOwnPath`、`TestSettingsControlsShowLoadedValues`。
- 运行 `gofmt -l`、`go vet ./...`、`go test ./...`、`go test -race ./...` 与 macOS 的
  `make check` / `nsgo build cmd/ecopaste`；真机视觉复核待完成。

## 7. 取舍记录

### 为什么不直接汇总 `size` 列

`size` 是内容列的字节数而不是磁盘占用：文本的 `search_text`（纯文本副本）、摘要、备注、
FTS5 trigram 索引都不在列内；图片的缩略图也是独立文件。用它作阈值会让真实的磁盘占用
持续高于用户设定值（常见是数倍）。改用 `dbstat` 页占用加图片文件可把误差压到
SQLite 页粒度，并直接反映删除后的可回收空间。

### 为什么不用整个 `clipboard.db` 的文件大小

整个数据库文件会把非历史表（分组、来源应用、权限、文件图标）也算进来，且 `DELETE` 后
SQLite 先保留 freelist 页，文件大小要 `VACUUM` 才会下降；按文件大小循环清理会反复
触发却不见下降。`dbstat` 可以把页归属到 `clipboard_items*` 对象，并在删除后立即缩小
统计（空闲页不属于任何对象）。

### 为什么不做实时拦截或设置“清理阈值 + 目标水位”

沿用现有清理调度（启动、规则变化、每 15 分钟），不改变用户已经习惯的自动清理模型。
不做低水位是避免一次删除过多：每轮只删到刚好低于上限，把保留较新内容放在第一位。
单条记录是否删除不可拆分，允许一条记录粒度的超过。
