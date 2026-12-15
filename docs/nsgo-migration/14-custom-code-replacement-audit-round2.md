# 14. 自定义代码替换审计（第二轮）

本轮从 `4b4fb78c` 出发，对当前 Go 代码做第二遍逐模块复核：先确认每个功能的实际实现方式，再对照当时 NSGo v0.5.0（审计基线；当前版本见 07 升级记录）的公开 API、`go.mod` 中已有的依赖和 Go 1.27 标准库，只替换能够**完整覆盖现有行为**的自定义实现。判断标准包括同步/异步语义、数据格式、错误信息、UI 表现和 `internal/native/macos` 叶子层边界。

## 1. 现有功能与实现方式

| 功能 | 当前实现方式 | 本轮处理 |
| --- | --- | --- |
| 剪贴板监听与采集 | `internal/clipboard` 轮询 `NSPasteboard.changeCount`，按 files/image/html/rtf/text 顺序读取，去重、敏感内容检查和大小限制在业务层 | 保留。NSGo 剪贴板 API 是异步单向读取，且有 48 MiB 上限，无法同步取得全部 UTI、文件列表和来源应用 |
| 历史记录 | `database/sql` + `modernc.org/sqlite`，`schema.sql` 建 FTS5 索引，单写 worker 和仓储方法 | 保留。数据契约和写入串行化是业务核心，不替换 |
| 历史面板 | NSGo `desktop.OpenPanel` 提供窗口壳，`internal/ui` 用 NSGo 视图渲染，`internal/native/macos` 提供 AppKit 表格、拖拽、预览和固定面板 | 保留。固定面板、失焦策略、三种打开位置和过渡动画是 NSGo 面板选项未覆盖的原生交互 |
| 设置窗口 | NSGo `desktop.OpenWindow` + `core.View` 外壳，内容区是 AppKit 原生控件，按页面测量高度调整窗口 | 保留。窗口尺寸需要同步测量和即时布局，NSGo `SetWindowFrame` 是异步命令，语义不同 |
| 托盘与应用菜单 | NSGo `desktop.Tray`、`desktop.Menu`、`desktop.SetApplicationMenu` | 已全部使用 NSGo，无自定义替代项 |
| 全局快捷键 | Carbon `RegisterEventHotKey` 封装，逐项注册并返回错误，可暂停/恢复 | 保留。NSGo `RegisterHotKey` 绑定 scope 生命周期且异步，无法同步汇报单个按键冲突 |
| 权限状态 | NSGo `core.PermissionStatus` 负责观察和引导；粘贴前用 `AXIsProcessTrusted` 同步复核；重置用 `tccutil` | 保留。NSGo 没有同步 AX 查询和 TCC 重置 |
| 开机自启 | `SMAppService` 直接调用，读取 status 并返回可读错误 | 保留。NSGo `SetLaunchAtLogin` 不返回失败原因，设置页需要展示具体错误 |
| 备份 | 自定义 `.ecopastebak` v2 容器：ZIP + ChaCha20-Poly1305，Argon2id 派生密钥 | 保留。容器格式是跨版本契约，不能换成通用归档库 |
| 应用更新 | NSGo updater / Sparkle 集成 | 已全部使用 NSGo，无自定义替代项 |
| 数据目录 | 自定义 bootstrap manifest、环境分离、身份文件和迁移逻辑；写入用 `renameio` | 保留。NSGo 标准目录不包含多环境和可迁移数据根的设计 |
| 图片与图标存储 | `internal/storage` 用 BLAKE3 命名，PNG 规范化，AppKit 负责应用/文件图标 | 保留。哈希命名和图标缓存是业务契约 |
| 日志 | `log/slog` + `lumberjack` 轮转 + `debug.SetCrashOutput` | 保留。固定 `error` 级别，崩溃文件位置是排障约定 |
| 本地化 | `internal/i18n` 嵌套 JSON 文案目录 + NSGo locale/catalog 匹配 | 保留。NSGo i18n 负责区域匹配和数字/日期格式，应用文案由本地目录解析 |
| 来源应用策略 | `NSWorkspace` 前台应用 + 运行中应用通知 + 自定义权限策略 | 保留。采集瞬间的前台应用必须同步读取，NSGo 的 tracked 值可能滞后 |
| 粘贴注入 | `internal/keystroke` 用 CGEvent 发送 Cmd+V | 保留。NSGo 没有同步按键注入能力 |

## 2. 本轮完成的替换

| 模块 | 原实现 | 采用方案 | 提交 | 验证 |
| --- | --- | --- | --- | --- |
| 数据库 ID | `crypto/rand` 手写 16 字节 UUID v4，失败时退回时间戳 | `github.com/google/uuid` 的 `uuid.NewString()`；该模块本就在依赖图中，提升为直接依赖 | `85912587` | `go test ./internal/database ./internal/app` |
| 数值钳制 | `clampInt` / `clampFloat` 两个手写函数 | Go 1.21+ 内建 `min` / `max`，删除两个函数及对应测试 | `4051af2a` | `go test ./internal/app ./internal/native/macos` |
| 图片导出写入 | `writeAtomic` 单行包装 `renameio.WriteFile` | 调用点直接使用 `renameio.WriteFile`，删除包装 | `470252b8` | `go test ./internal/app` |
| 开机自启入口 | `SyncAutostart` 与 `SetAutostart` 两个完全相同的函数 | 只保留 `SetAutostart`，启动和备份恢复调用同一入口 | `bce17c56` | `go test ./internal/native/macos ./internal/app` |

净改动为 10 个文件、17 行新增、71 行删除，没有新增模块下载。

## 3. 复核后保留的自定义实现

这些实现看似可以替换，但替换后会改变行为、数据格式或架构边界，因此本轮不采用。

- **NSGo 剪贴板**：`core.ReadClipboardItems` 有 48 MiB 上限，结果经异步信号返回，且只提供通用 item 结构；EcoPaste 需要同步读取所有表示、保留来源应用和 TIFF 原始数据，并自己控制大小限制。
- **NSGo 热键**：`desktop.RegisterHotKey` 的注册结果是异步的，没有逐键错误返回；设置页需要即时告诉用户哪个组合被占用，还要在关闭设置页后暂停/恢复。
- **NSGo 开机自启**：`SetLaunchAtLogin` 只有成功/状态回调，没有 `SMAppService` 的失败原因；设置页需要把失败原因显示给用户。
- **NSGo 权限**：`PermissionStatus` 是异步观察值；粘贴前必须在同一线程同步确认 AX 权限仍然有效，TCC 重置也没有 NSGo 替代。
- **NSGo 窗口/面板**：`OpenPanel`/`OpenWindow` 已用于窗口壳；固定面板、非激活面板、失焦抑制、记住位置/居中/跟随指针三种模式和过渡动画需要直接操作 AppKit。`SetWindowFrame` 是异步命令，无法替代设置页的同步测量与即时布局。
- **NSGo 声音**：`audio` 包播放文件源，需要预加载且异步；现有提示音使用系统命名声音 `NSSound soundNamed:`，同步、无需资源文件。
- **NSGo `KeyLabel`**：修饰键顺序固定为 Ctrl/Alt/Shift/Cmd，且键与修饰键之间不加空格；现有界面保留用户录入顺序并显示为 `⌘⇧ A`，替换会改变可见文案。
- **NSGo Toast**：`base/toast.Manager` 已用于通知状态机；面板内通知卡片是自定义 AppKit 视图，替换会丢失现有布局和交互。
- **NSGo 数字/日期格式**：`i18n.FormatNumber` 只处理区域格式，不处理文件大小单位；现有 `formatBytes` 使用 1024 进制和 `KB/MB/GB` 大写单位。
- **AppKit TIFF 转 PNG**：`NSBitmapImageRep` 能处理 JPEG 压缩 TIFF、CMYK 和色彩配置；`golang.org/x/image/tiff` 对这些情况支持不完整，替换会丢失部分粘贴图片。
- **`humanize.Bytes`**：使用 SI 进制和小写 `kB`，与现有 1024 进制、大写 `KB` 不一致；`datasize` 可以匹配格式，但为 15 行函数新增依赖不划算。
- **JSON Merge Patch / mergo**：现有 `deepMerge` 只合并对象字段，语义简单且已被设置校验覆盖；引入 RFC 7386 库或 mergo 不会减少多少代码，反而增加依赖和数组/空值语义差异。
- **`gitleaks` 等密钥检测库**：规则集和误报策略与产品现有的敏感内容开关不一致，替换会改变采集结果。
- **外部剪贴板/热键库**：`golang.design/x/clipboard`、`golang.design/x/hotkey` 同样缺少同步错误、全部 UTI 或现有快捷键格式，替换只是把桥接代码搬到另一个包。

## 4. 架构边界

`AGENTS.md` 规定 `internal/native/macos` 是叶子层，不依赖设置、数据库或 UI。本轮曾尝试让原生设置页复用 `internal/settings.NormalizeCaptureOrder`，虽然能删除约 20 行重复逻辑，但会让 `native` 反向依赖 `settings`，已回退（`0d8aa8ae`）。原生层保留自己的顺序整理，设置层继续负责持久化规范化，两边按各自边界维护。

## 5. 验证

- `gofmt -l`：本轮修改文件无输出。
- `go vet ./internal/database ./internal/app ./internal/native/macos`：通过。
- `go test ./... -count=1`：全部通过（app、backup、boundedcache、clipboard、database、i18n、logging、menu、native/macos、settings、sourceapp、storage、ui、update）。
- 未做人工 UI 回归：本轮改动只涉及 ID 生成、数值钳制、原子写入和自启入口合并，均由现有单元测试覆盖；面板、设置窗口和权限流程没有行为变化。

## 6. 结论

当前剩余的自定义代码主要是 AppKit 桥接、产品数据契约和必须同步完成的系统交互，不是 NSGo 或成熟依赖已经完整提供的能力。本轮没有为了“少写代码”而引入新的抽象或包装层；后续在 NSGo 升级或新增依赖时，按同一标准重新评估 `core.Clipboard`、`desktop.RegisterHotKey`、`desktop.SetLaunchAtLogin`、`core.PermissionStatus` 和 `audio` 是否有能力补齐，再决定是否替换。

本轮提交已推送到 `origin/refactor/nsgo-migration`。
