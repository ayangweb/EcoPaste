# SQLite 版本化迁移方案评估与落地

记录日期：2026-12-27。当前实现以 Go + NSGo + `modernc.org/sqlite` 为准。

## 背景

此前 2.0.0–2.4.0 的数据库维护方式是把完整建库脚本放在 `internal/database/schema.sql`，用 `PRAGMA user_version` 标记版本，在 `database.go` 的 `ensureSchema` 中手写 `switch` 和 Go 迁移函数。新增条目快捷键需要从 v2 升到 v3 时，要同时改 `schema.sql`、`schemaVersion` 常量、`schemaVersionItemShortcuts` 常量、`migrateItemShortcuts` 函数和对应测试夹具；后续每次结构变化都要在 Go 代码里重复这套流程，容易漏改，也不利于审计历史变更。

本次改造将 SQLite schema 改为嵌入应用的独立 SQL 迁移文件，由启动时的 runner 自动识别并执行尚未应用的迁移。

## 历史 Tauri 版本参考

- `pre-refactor-tauri-v1`：使用 `tauri-plugin-sql` + Kysely，`src-tauri/src/lib.rs` 只注册 `tauri_plugin_sql::Builder::default().build()`，没有版本化迁移机制。
- `pre-refactor-tauri-v2`：使用 `sqlx::migrate!("./migrations")`，迁移文件为 `src-tauri/migrations/0001_init.sql`；`src-tauri/src/db/init.rs` 在打开 SQLite 后执行迁移，`src-tauri/src/db/mod.rs` 的内存测试池也执行同一套 `migrations`。sqlx 会维护迁移版本、校验和与成功状态，本质上就是“嵌入式版本化 SQL 文件”模式。历史规范 `.trellis/spec/backend/database-and-storage.md` 也要求 schema 变更新增 migration 而不是回改。

## 主流 Go 方案评估

| 方案 | 优点 | 对当前项目的不足 | 结论 |
| --- | --- | --- | --- |
| `golang-migrate/migrate` | 生态成熟，支持 embed 和多种数据库，`up/down` 文件约定清晰 | 面向多数据库和 CLI 运维；`schema_migrations` 采用单版本 + dirty 标记，失败后通常需要 `force` 人工修复，不适合纯桌面应用自动启动；引入额外依赖和驱动适配层 | 不采用 |
| `pressly/goose` | SQL/Go 迁移、嵌入支持和版本表完整，默认事务 | 新增依赖；SQL 文件需要 `-- +goose Up/Down` 注解和语句解析，项目已有 FTS5 触发器等多语句脚本需要额外核对解析规则；down/rollback 对桌面端前向升级不是刚需 | 不采用 |
| Atlas / 声明式 schema diff | schema-as-code、diff 和治理能力强 | 面向服务端和重工具链，超出单 SQLite 桌面应用需求，引入成本和维护面更大 | 不采用 |
| 自研嵌入式 SQL runner | 零新增依赖，约两百行代码即可覆盖前向迁移、校验和、事务回滚和单连接启动；与现有 `PRAGMA user_version`、WAL、备份快照流程完全贴合 | 需要自己补齐迁移链测试和文档规范；不支持 down migration、CLI 等扩展能力 | **采用** |

## 落地方案

### 文件与版本

- 迁移目录：`internal/database/migrations/`，通过 `//go:embed migrations/*.sql` 嵌入。
- 文件名格式：`NNNN_<snake_case>.sql`，版本号连续递增，且等于迁移完成后的 `PRAGMA user_version`。
- `0002_baseline.sql`：已发布的 2.0.0 基线 schema（含全部表、索引、FTS5 触发器和默认数据契约）。
- `0003_item_shortcuts.sql`：为条目增加 `shortcut` 列和部分唯一索引。
- 基线从 `0002` 而不是 `0001` 开始，是为了直接承接已发布的 2.0.0–2.4.0 用户库的 `PRAGMA user_version = 2`，避免重编号带来的兼容判断。
- 后续每次 schema 变化只新增下一个编号的 SQL 文件；已发布迁移不可修改、改名或删除。`schema.sql` 与 Go 版 `switch`/迁移函数已移除。

### 版本记录与执行机制

`internal/database/migrate.go` 在 `Open` 和备份快照 `Migrate` 时调用 `migrateDatabase`：

1. 使用 `schema_migrations(version INTEGER PRIMARY KEY, name TEXT, checksum TEXT, applied_at TEXT)` 记录已应用迁移；`checksum` 为规范化 LF 换行后的文件内容 SHA-256。
2. 打开数据库的 DSN 带 `_txlock=immediate`，runner 在单个 `BEGIN IMMEDIATE` 事务内完成状态检查、待应用迁移执行、迁移记录写入和 `PRAGMA user_version` 更新；任一语句失败或进程中断都会整体回滚，数据库保持迁移前版本并把错误返回给启动流程，下次启动可重试。
3. 启动时按顺序校验已应用迁移的版本、文件名和 SHA-256 校验和，并校验 `PRAGMA user_version` 与最后一条记录一致；发现已应用迁移被改动、记录缺失、未知版本或数据库比当前程序更新时拒绝打开。
4. 新库（无表且 `user_version = 0`）创建版本表后按顺序执行全部迁移。
5. 已发布 2.x 库（无版本表、`user_version = 2` 且存在 `clipboard_items`）只登记 `0002_baseline.sql` 为已应用，不重复执行基线 SQL，然后执行待应用迁移；迁移失败时基线登记也随之回滚，用户库保持原状。
6. `user_version = 0` 但有表的 1.x/未知旧库、其他未知 `user_version` 继续拒绝；1.x 仍由独立导入器构建新库后走上这条迁移链，不增加其他历史格式入口。

### 三条平台一致性

迁移逻辑全部位于平台无关的 Go 包，使用 `modernc.org/sqlite`（`CGO_ENABLED=0`），不涉及各平台原生代码。`internal/backup/import.go` 的解压副本升级和 `OpenSnapshot` 的版本校验沿用同一套 runner 与 `user_version` 语义。

## 兼容性、风险与边界

- 兼容范围：已发布 2.0.0–2.4.0 数据库（`user_version = 2`）和新建数据库；不兼容 2.0.0 内部开发库、其他未发布 schema 或 1.x SQLx 数据库直接打开。
- 迁移 SQL 必须是事务内可执行的 DDL/DML，不写 `BEGIN`/`COMMIT`/`ROLLBACK`、`PRAGMA journal_mode` 等事务或连接级语句。
- 只支持前向迁移，不提供 down migration 和 CLI；数据恢复依赖事务回滚和 `.ecopastebak` 备份。
- 启动时会对每个迁移文件做校验；修改已发布迁移内容、改名或漏打包文件都会被拒绝，防止不同版本程序对同一版本号产生不同 schema。
- `schema_migrations` 表随数据库文件进入备份快照，`OpenSnapshot` 保持只读，不修改备份内容。

## 验证

- 新增 `internal/database/migrate_test.go`：非法迁移文件名/版本间隔/空文件拒绝、线尾规范化校验和稳定、新库全量迁移且重复 `Open` 不改变历史、已发布 v2 基线登记后升级并保留数据、失败迁移原子回滚后可重试、校验和被篡改与更新版本被拒绝、并发启动通过 `BEGIN IMMEDIATE` 串行执行。
- 既有备份与旧库测试同步调整：`TestImportUpgradesBackupCreatedBeforeItemShortcuts` 验证 v2 备份解压升级；`TestOpenUpgradesItemShortcutsSchema` 验证已有 v2 库升级保留条目；1.x 导入测试验证新库生成完整迁移链。
- 规范已写入 `AGENTS.md` §5.1–5.2。