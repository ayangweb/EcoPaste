# 备份导入与数据目录切换的进程内热切换

2026-12-15。备份导入的覆盖模式和存储目录切换此前都通过 `desktop.Restart` 或直接退出进程来让新数据生效；本次改为在当前进程中完成数据切换、连接重建和缓存刷新。

## 数据切换的共享机制

- `database.DB` 保存可替换的 SQLite 连接（带锁的 `sql` 字段）。`Reopen(path)` 先完整打开并校验新数据库，再原子替换连接并关闭旧连接，失败时原连接保持可用。
- `storage.ImageStore` / `AppIconStore` / `FileIconStore` 的根目录通过 `Rebase(resources)` 原地改写；`storage.WindowState.Rebase(stateDir)`、`logging.Logger.Rebase(dir)` 同步跟随新数据根。
- `settings.Store.Rebase(path)` / `Reload()` 重新读取目标 settings.json 并通知订阅者。`appRegistry.ReloadPermissions(ctx)` 从新数据库重建来源应用策略。
- `clipboardRuntime.reloadDataState(ctx, paths)` 按同一顺序完成以上步骤，并清空 `appIconCache`、`fileIconCache` 与 AppKit 解码图片缓存（`macos.ClearImageCaches`），最后 `Signal()` 与 `apps.signalChanged()` 刷新面板和设置窗口。所有组件持有的都是同一批对象指针，因此不需要重建运行图。

## 存储目录切换

- `changeDataDir`：校验目标后完整复制当前数据根（含 logs 等全部文件和子目录；跳过 `storage.json`、`.ecopaste-storage.json` 与运行时锁/暂存目录），数据库用 `VACUUM INTO` 生成快照；`storage.CommitRoot` 写目标身份并更新锚点，随后 `reloadDataState` 热切换，成功后删除旧根及其容器目录。
- 旧根是默认目录时只清空数据负载，保留 `storage.json`（及存在的 `.ecopaste-storage.json`）这两个存储位置锚点。
- `restoreDefaultDataDir` 保持原来的时间戳备份流程，但切换后同样走 `reloadDataState`，并删除旧的自定义目录。
- 热切换失败时尝试 `reloadDataState(oldPaths)` 并恢复锚点，再返回错误；复制阶段失败仍清理未提交的目标目录。

## 备份覆盖导入

- `runBackupOverwrite` 不再在 `StageImport` 后调用 `desktop.Restart`：`applyBackupOverwrite` 先暂停监听并关闭当前数据库，再调用 `backup.ApplyPendingImport` 做原子目录/设置交换，成功后 `reloadDataState` 重建连接与缓存并显示成功提示。
- 失败路径恢复原数据库连接；`ApplyPendingImport` 自身保留原有回滚。
- 合并导入的合并逻辑不变，只在完成后清空内存缓存以读取备份引入的图标/资源。

## 验证

自动化覆盖：`TestBackupOverwriteAppliesInProcess`（覆盖导入无重启、数据库与设置立即生效）、`TestChangeDataDirCopiesLiveData` / `TestChangeDataDirFromCustomRemovesOldRootAndReloadsState` / `TestRestoreDefaultDataDir`（全量迁移、默认锚点保留、旧目录删除、连接与 store 路径切换）、`TestChangeDataDirRemovesTargetOnFailure`（失败清理）。真机手工验收（数据目录切换、备份覆盖导入全程应用不退出）尚未执行。
