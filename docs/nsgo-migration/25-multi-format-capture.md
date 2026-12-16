# 25 · 多格式同时保留

> 日期：2026-12-16
> 关联 Issue：[#1413](https://github.com/ayangweb/EcoPaste/issues/1413)

## 背景

系统剪贴板经常同时提供文件、图片、HTML、RTF 和纯文本表示。2.0.0 按固定优先级只保留其中一种主表示，部分场景下会丢掉目标应用真正需要的格式：例如从浏览器或办公软件复制图文时，只留下图片或 HTML，丢失纯文本/RTF；复制路径与图片时也只保留文件列表。

## 配置与行为

新增开关 `clipboard.capture.keepAllFormats`（设置页「剪贴板 → 格式保留 → 多格式同时保留」），默认关闭，关闭时行为与 2.0.0 完全一致。

开启后：

- 一次采集按当前固定优先级（files → image → html → rtf → text）选出主表示，列表分类、预览、摘要、去重哈希和排序保持不变。
- 其余可用表示存入 `clipboard_item_formats` 附加表：`text` / `html` / `rtf` / `image`（仅保存图片文件名）/ `files`（换行连接的路径）。
- 来源应用「复制为纯文本」仍跳过 HTML/RTF；超过文本/图片大小上限的表示单独跳过，不再拖累其他可用表示；损坏的图片数据在有其他表示时跳过，只有图片时仍返回错误。
- 敏感内容检查在写入图片前执行；开启「记录并遮盖/显示」时，文件、图片等非文本主表示也会因附带文本包含敏感内容而标记为敏感。
- 写回剪贴板时一次写入全部表示：第一个文件项同时携带文本、HTML、RTF、PNG，其余文件各自提供 `public.file-url`；没有文件时，文本、富文本和图片放在同一 `NSPasteboardItem`。拖拽同样保留多表示。显式「复制为纯文本」及目标应用「粘贴为纯文本」只丢弃 HTML/RTF，保留纯文本、文件、图片。
- 同一主内容再次复制时，新表示合并进已有条目，不会用较少的表示覆盖已保存的附加格式。
- 删除条目、历史清理、缓存清理均会把附加图片文件纳入引用与删除范围；存储空间统计包含附加表页占用；备份快照与合并复制附加格式。

## 数据迁移与兼容

- `schema.sql` 保持 2.0.0 的 `user_version=2` 基线不变，`internal/database/migrations.go` 新增 v3 迁移：创建 `clipboard_item_formats(item_id, format, content)`（`ON DELETE CASCADE`）及格式索引。
- `database.Open` 对已有 v2 库在事务内执行迁移并更新为 `user_version=3`；空库按 v2 基线创建后继续执行 v3 迁移。
- 2.0.0 导出的 `formatVersion=2` 备份仍可导入：备份解压出的临时快照在导入校验/合并前通过 `database.Open` 迁移到 v3；覆盖导入落到磁盘后的下一次启动同样兼容。
- 旧条目没有附加表记录，读取时等价于仅主表示；无需回填。

## 验证

- `internal/clipboard/multi_format_test.go`：默认关闭、全格式采集/写回、HTML+RTF 与图片组合、来源应用复制纯文本、超限/损坏表示跳过、敏感内容策略、去重合并。
- `internal/database/multi_format_test.go`：v2→v3 迁移保留旧数据、附加格式持久化/合并/级联删除、图片引用、清理、存储统计与备份合并。
- `internal/database/backup_test.go`、`internal/backup/import_test.go`：快照保留附加格式、2.0.0 备份覆盖与合并导入迁移。
- `internal/native/macos/*_test.go`：私有剪贴板多表示写入/读取、文件+媒体组合与拖拽多表示。
- `internal/app/history_test.go`、`internal/app/cache_cleanup_test.go`：删除与缓存清理处理附加图片文件。
- 设置与诊断测试覆盖默认值、路径写入、控件回显和诊断报告字段。
