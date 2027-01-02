# 1.x 数据静默迁移

> 状态：已实现并完成真实 1.1.0 数据副本与面板显示验证。2.0.0 发布前仍属一次性发布链路，不属于日常数据契约。

## 1. 问题与结论

2.0.0 首次打开已安装 1.x 的数据目录时，面板显示「加载历史记录失败 / 无法打开剪贴板数据库」，历史为空。根因不是剪贴板内容无法读取，而是两代数据库的版本标记不同：

- 1.x 使用 `sqlx` 管理 schema，迁移记录在 `_sqlx_migrations`，`PRAGMA user_version` 始终为 `0`；
- 2.0.0 的 `database.Open` 只接受空库（`user_version=0` 且无表）或 `user_version=2`；
- 旧库同时满足 `user_version=0` 且已有表，`ensureSchema` 因此返回 `database schema has no version`；
- `startClipboard` 失败，历史模型为空，`history_panel.load` 命中 `p.model == nil`，弹出上述红色提示。

最终方案：**保留同一 Bundle ID 与同一数据根，启动时一次性静默导入旧数据**。不切换 Bundle ID，因为数据目录由 `storage.DefaultBase()` 固定为 `~/Library/Application Support/com.ayangweb.eco-paste`，换 ID 不会改变数据位置；反而会断开 1.x 的 Tauri 更新、Sparkle 接续、辅助功能/完全磁盘访问/登录项/文件关联，并留下两个菜单栏应用。

## 2. 迁移范围

### 2.1 数据库

`internal/database/legacy.go` 只读取 1.x 库，向一个全新的 v2 库导入：

- `clipboard_apps`：保留 `id`、`name`、`icon_file`、时间戳；
- `clipboard_groups`：保留 `id`、`name`、时间戳；
- `clipboard_items`：保留 `id`、`kind`、`sub_kind`、`group_id`、`source_app_id`、`content`、`content_hash`、`search_text`、`summary`、`file_types`、`size`、`width`、`height`、`use_count`、收藏/置顶/敏感标记、`note`、时间戳；
- `file_type_icons`：按 `cache_key` 去重后导入，忽略旧 `platform`；
- 旧 `excludedAppIds` 由设置迁移器写入 `clipboard_app_permissions`（`blockCapture` + `user`）。

导入后重建 `clipboard_items_fts`，使旧 `search_text` 和 `note` 在新库中可搜索。旧库的 `platform`、分组 `icon`/`is_hidden`/`sort_order` 不进入新库；图片、应用图标、文件图标沿用原资源目录，不复制、不删除。

### 2.2 设置

`internal/settings/legacy.go` 在启动阶段把 1.x `settings.json` 显式映射到 2.0 结构；数据库导入会先读取同一文件的排除应用，因此设置写回与数据库迁移之间崩溃也不会丢失应用权限。旧文件通过 `clipboard.filters`，或旧 `capture` 布尔字段、`sensitive.collectSecrets/redactSecrets`、`content.deleteConfirm` 的字段形状识别；已迁移的 2.0 设置不含这些字段，不会重复迁移。

| 1.x | 2.0 |
| --- | --- |
| `capture.text/html/rtf/image/files` 布尔 | 2.0 固定采集全部类型，不再映射；曾关闭任一类型时记一条 warning |
| `capture.maxTextMb` / `maxImageMb` | 同名映射；`0` 保持不限，超过 `1024` 夹到上限 |
| `content.autoPaste`、`copyThenHideWindow`、`autoFavorite`、`deleteConfirm`、`sort` | 同名语义映射；`deleteConfirm` 对应 2.0 `confirmDelete` |
| `content.showOriginalPreview` | 一次性转换为当前 `noteDisplay`：关闭为 `only`，开启或缺省为 `hover`；日常设置只维护三模式枚举，见 [31-note-content-display.md](./31-note-content-display.md) |
| `content.copyPlain` | 2.0 已移除全局开关；启用时记一条 warning，改用「复制为纯文本」动作或来源应用规则 |
| `sensitive.collectSecrets` / `redactSecrets` | `collectSecrets=false` → `skip`；`collectSecrets=true` 且 `redactSecrets=true` → `mask`；`collectSecrets=true` 且 `redactSecrets=false` → `show` |
| `history.retention` / `maxCount` | 同名映射；`history.maxStorageMb` 为 2.0 新增，1.x 无对应字段，保持默认 `0`（不限） |
| `display.textMaxLines` / `imageMaxHeight` / `fileMaxCount` | 近似映射为 `density`：偏小 `compact`、默认 `standard`、偏大 `comfortable` |
| `window.position` / `scrollToTopOnOpen` / `selectRangeOnOpen` | `position`、`scrollToTopOnOpen` 同名映射；`selectRangeOnOpen=preserve` → `clearFiltersOnOpen=false`，其他取值 → `true` |
| `search.clearOnHide` | 不单独映射：2.0 的 `clearFiltersOnOpen` 会在打开时同时清空筛选与搜索，1.x 的“只清空搜索、保留筛选”组合无法保留，按 `selectRangeOnOpen` 优先 |
| `filters.excludedAppIds` | `clipboard_app_permissions` 的 `blockCapture` 用户记录 |

映射完成后先校验，再原子写回；原文件复制为 `config/settings.legacy-<UTC 时间>.json`，不覆盖、不删除。

未迁移内容：`.ecopastebak` v1、旧窗口状态、旧引导字段、分组图标/隐藏/排序、旧条目与应用的 `platform` 列、全局 `content.copyPlain`。已知近似：1.x 按类型关闭采集无法保留，2.0 始终采集全部表示，迁移只记 warning；`display` 的像素参数只能近似映射到 `density`。

## 3. 启动流程

`internal/app/startup.go` 在 `backup.ApplyPendingImport` 之后、`settings.Open` 之前调用 `prepareLegacyStorage`：

1. `settings.LegacyExcludedApps` 先从当前 `config/settings.json` 或最新的 `settings.legacy-*.json` 备份读取排除应用，保证设置文件已迁移后再次启动也能把权限补进数据库；
2. `database.InspectLegacyDatabase` 检测 `db/clipboard.db`：`user_version=0`、存在 `clipboard_items` 且含 `platform` 列；
3. 在 `state/legacy-backup/<UTC 时间>-<随机>/` 下复制整个 `db` 目录（含 `-wal`、`-shm`）到 `source/`；
4. 在数据根创建临时目录 `db-migrating-*`，用 `database.ImportLegacyDatabase` 构建全新 v2 库；导入只读取 `source/` 副本，事务写入新库并校验 items/apps/groups/file_type_icons 行数；
5. 写 `state/legacy-migration.json`，状态 `swapping`；
6. 把原 `db` 目录改名为 `<backup>/db-original`，把临时 v2 目录改名为 `db`；
7. 删除仅用于导入的 `source/`，保留 `db-original`；标记状态改为 `done`；
8. 迁移 1.x 设置：备份并显式映射写回，排除应用已在上一步导入；
9. 下次启动检测到 v2 后直接跳过，不重复备份或导入。

崩溃恢复只覆盖「原目录已改名、新目录尚未上位」这一个窗口：启动时若标记为 `swapping` 且当前库缺失，则把 `db-original` 放回并标记失败；若当前已是 v2，则补写 `done`。

## 4. 失败策略

迁移失败时不弹红色提示、不阻塞应用启动：

- 旧库仍在原位：移到 `<backup>/db-failed`，创建一个空 v2 库让应用正常启动；
- 旧库已移到 `db-original` 但新库未上位：先恢复原目录，再按上一条处理；
- 标记写为 `failed` 并记录错误，旧库和设置备份都保留。

这样用户会看到空历史而不是启动失败；日志保留完整错误，数据仍可人工恢复。该选择优先保证启动可用和旧数据不丢，不把「迁移失败」暴露成阻断式 UI。

## 5. 验证

自动测试：

```bash
/opt/homebrew/bin/go test ./internal/database -run 'TestInspectLegacy|TestImportLegacy|TestIsLegacy' -count=1
/opt/homebrew/bin/go test ./internal/settings -run 'TestMigrateLegacyFile' -count=1
/opt/homebrew/bin/go test ./internal/app -run 'TestPrepareLegacyStorage|TestMigrateLegacyDatabaseFailure|TestRecoverLegacySwap' -count=1
```

`internal/database/testdata/legacy-1.1.0.sql` 是 1.x schema 与样例数据；覆盖文本/URL/图片/文件、收藏/置顶/备注、分组、应用、双平台文件图标、旧时间格式、源库不被修改。`internal/app/legacy_real_test.go` 是可选真实数据入口，设置 `ECOPASTE_LEGACY_SOURCE` 指向 1.x 环境根目录后复制到临时目录验证。

真实数据验证结果（2026-12-12，1.1.0 生产数据复制到开发环境）：

- 旧库 `user_version=0`，16 条：13 text、2 image、1 files；1 条收藏、1 条置顶、7 个应用、3 个文件图标、0 个分组；
- 迁移后新库 `user_version=2`，行数、收藏、置顶、时间戳、来源应用和图片文件名一致；
- 两张图片的 `origin` 文件均存在，面板实际显示「16 条记录」，应用图标和文件图标正常；
- `db-original/clipboard.db` 仍为 `user_version=0` 且 16 条；验证用的生产数据副本未被修改；
- 本机安装的 release 应用随后启动，生产目录完成同一次迁移：新库仍为 16 条，逐条字段比对无差异，旧库归档在 `state/legacy-backup/`；
- `settings.json` 已转换为 2.0 字段，旧文件备份存在；排除应用写入两条权限记录。

## 6. 代码位置与移除条件

- 检测/导入：`internal/database/legacy.go`
- 设置映射：`internal/settings/legacy.go`
- 启动编排、备份、原子切换、失败兜底、标记与恢复：`internal/app/legacy_migration.go`
- 启动接入：`internal/app/startup.go`
- 旧库样例：`internal/database/testdata/legacy-1.1.0.sql`

这是发布链路的一次性边界，不是通用兼容层。待 1.x 用户升级窗口结束（不再有需要从已发布 1.x 升级到 2.x 的用户）后，可整体删除上述文件、测试和本文件；日常数据库、设置、备份路径不得依赖这些代码。
