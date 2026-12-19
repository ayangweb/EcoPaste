# 11 · 全项目逐模块检查与优化（2026-12-08）

## 范围与执行顺序

本轮以 `1c80859a` 为起点，保持功能、交互、数据格式与依赖边界不变。按问题影响与证据排序，每个模块完成验证后独立提交、推送，再进入下一个模块。测试只使用合成内容、临时目录和开发身份。

| 顺序 | 模块 | 依据与处理范围 | 状态 |
| --- | --- | --- | --- |
| 1 | 原生预览生命周期 | R-51：关闭动画期间 `isShown` 不能表示可以重用，旧回调可能清除重开的内容 | 已验证 |
| 2 | 剪贴板原生对象 | watcher 后台线程创建 autoreleased AppKit 对象，采用 NSGo 官方线程绑定与释放池 | 已验证 |
| 3 | 应用退出生命周期 | R-52：图退出 handler 同步等待正在等待图的 AppKit 主线程 | 已验证 |
| 4 | 存储扫描与清理 | 用量统计与资源遍历未接收调用方取消；现在遍历逐项检查上下文并返回部分统计 | 已验证 |
| 5 | 数据目录复制 | 每个文件重复分配 IO 缓冲；现在一次迁移共用 32 KiB 缓冲 | 已验证 |
| 6 | 设置刷新 | `model.Load()` 在图线程执行数据库、应用与文件读取，需保留异步操作的发布顺序 | 复核后保留 |
| 7 | 依赖能力 | 直接/间接依赖版本、官方 API 与漏洞检查；BLAKE3 升级到 v0.3.0 并锁定内容指纹 | 已验证 |
| 8 | 图标加载 | 表格与设置页每次填充都从磁盘创建 NSImage；改为进程级有界图标缓存 | 已验证 |

用户结束持续优化后，本轮收尾止于模块 3。模块 4 起沿用同一检查结果继续实施；模块 5～7 保留检查结果与候选范围，未进入实现，不计为已完成优化。

检查覆盖 `app`、`ui`、`native/macos`、`clipboard`、`database`、`backup`、`storage`、`logging`、`settings`、`i18n`、`update`、菜单/快捷键/粘贴入口与构建配置。基线 `CGO_ENABLED=0 go test -count=1 ./...` 通过；预览重开测试本机单独重复 15 次也通过，但历史 CI 失败与代码中的回调竞争仍需修复。

暂不改动的项目：备份已有流式 ZIP、共享复制缓冲与原地认证加解密；ZIP 全路径排序维护现有归档顺序。日志队列与定时任务已有 owner/退出路径，脱敏正则权衡已记录。设置快照复制用于隔离可变切片，不删除。纯常量文件不为行数拆分。数据库分页索引需先衡量写入与存储成本，不能仅凭缺少索引直接改初始 schema。

数据库排序索引已在隔离副本实测：5 万条历史增加 `(is_pinned DESC, updated_at DESC, created_at DESC)` 索引，默认首页从 26.358ms 降为 0.981ms、深页从 133.035ms 降为 35.150ms，但会改变 `created_at` 并列时的实际结果顺序；500 次复用写入从 6.055ms 增为 11.515ms，数据库增加约 3.13MB。本轮要求严格保持行为，故保留现有 schema 与查询，不通过强制忽略索引或另定并列排序规避这一取舍。

## 1. 预览关闭与重开仲裁

`NSPopover` 在关闭动画中仍可能报告 `isShown`。过去立即重开会只更新 `positioningRect`；随后旧 `popoverDidClose` 清空新内容并发送 `hidePreview`。

现在通过原生 `popoverWillClose` / `popoverDidClose` 记录关闭阶段，在关闭期间合并重开请求，完成后展示最新内容；如果期间再次关闭则取消重开。内容在动画结束前保留，离屏暂隐继续保留当前会话，真正关闭后按原有路径释放。没有增加 timer、轮询、依赖或另一套动画。

回归包含程序关闭后重开、原生关闭后连续替换内容、重开后再取消、自然动画结束释放，以及已有锚点、滚动、富文本和图片资源测试。真实运行循环回归与手动 delegate 边界测试分别保留，不把后者计作动画完成。

动画回归按 10ms 的运行循环片段等待关闭完成，最多 1 秒；原有单次 `runUntilDate(0.5)` 不能可靠地推进 AppKit 的完整动画事务，不能把其本机通过视为关闭已经完成。三类重开/取消回归与全部 `TestPreview*` 连续 5 轮通过。

模块验证：全部 Go 格式、`git diff --check`、全项目 vet / staticcheck / Go 测试 / race 通过；固定 NSGo v0.5.0 的 check / test / 开发构建通过。NSGo test 为 0 个独立场景。使用独立开发 Bundle ID、临时 `ECOPASTE_HOME` 和四条合成历史，界面操作验证短/长文本预览、Esc 关闭、重新打开、方向键切换 HTML / RTF，未操作真实历史或剪贴板。自动化输入不等同于物理键鼠、多屏或跨应用粘贴。退出该开发实例复现 R-52 的 OnQuit 超时，按后续生命周期模块处理。

## 2. 后台原生对象释放

> 2026-12-09 的 §12 已将 `AppVersion` 换为 `core.App().Version`、`PreferredLanguage` 换为 `core.Scope.Env().Locale()`，并删除后者的原生 bridge；本节保留当时的实现与验证记录。

剪贴板 watcher 的轮询、读取与采集反馈运行在后台 goroutine；NSGo 图线程和备份 worker 也会读取应用版本、系统语言。此前这些入口直接调用 Foundation / AppKit，`nsString`、剪贴板 NSData / NSArray、文件 NSURL 及转换图片产生的 autoreleased 对象没有明确的局部释放池。Go GC 不负责释放这类原生对象，后台 OS 线程也不具备 AppKit 主运行循环每轮排空释放池的保证。

直接采用审计基线 NSGo v0.5.0（当前依赖 v0.7.0，见 07 升级记录）的 [`apple.WithAutoreleasePool`](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/apple/apple_darwin.go)，不自建线程锁定或 pool push/pop。官方[实现](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/internal/platform/apple/system.go)在一次回调期间锁定 OS 线程，并在返回或 panic 退出时排空池、解锁线程。各同步公开入口分别包裹原生操作，不调度到主线程、不引入异步回调，维持 watcher 读取前后 `changeCount` 仲裁与来源应用读取的现有顺序。

| 入口 | 池内操作与返回值所有权 |
| --- | --- |
| `PasteboardChangeCount` | 取得通用 pasteboard 并复制计数值；没有原生对象返回调用方 |
| `ReadPasteboard` | 读取全部表示、TIFF 转 PNG、文件 URL 解析；文本由 `goString`、图片由 `dataBytes`、文件路径由 Go 字符串复制后返回 |
| `WritePasteboard` | 文本、富文本、PNG、文件数组及原生 item 的创建与同步写入；沿用 item 的明确 release 和现有错误路径 |
| `FrontmostApp` | 保持同步获取，bundle ID 与名称复制为 Go 字符串 |
| `PlayCopySound` | 保持停止后播放的顺序；局部临时对象排空，`soundNamed:` 缓存拥有的声音对象不随池释放 |
| `AppVersion` / `PreferredLanguage` | 保持 bundle/defaults 查询与语言回退顺序；只返回复制后的 Go 字符串 |

新增生命周期回归只使用唯一命名的私有 `NSPasteboard`、合成原生对象与进程内 getter 替换，并用 defer 还原；不读写真实剪贴板、用户默认设置或播放声音。getter 在生产入口的释放池内创建 autorelease 哨兵，真实 `dealloc` 回调验证该临时对象在入口返回前、创建它的同一线程上销毁。测试另设外层 fixture 池，能区分“入口及时释放”和“仅在测试收尾释放”。通过 `go test -overlay` 临时使用修改前源码时，剪贴板读 / 写 / 计数、应用元数据、无前台应用及声音入口均因临时对象仍存活而失败；工作区实现不受 overlay 影响。

私有 pasteboard 往返覆盖纯文本、HTML / RTF 与纯文本回退、PNG、文件路径、空内容清除、TIFF 转 PNG，以及 `writeObjects:` 失败；读取结果在原生内容清除后仍保持不变。合成缓存声音验证仍按 stop / play 顺序调用，且缓存拥有的对象保持存活。定向测试普通模式连续 10 轮通过，race 模式 1 轮通过。模块提交前，全部 Go 格式、`git diff --check`、全项目 vet / staticcheck / Go 测试 / race，以及固定 NSGo v0.5.0 的 check / test / 开发构建通过；NSGo test 为 0 个独立场景。本项没有人工跨应用粘贴或长期驻留内存曲线验收。

## 3. 退出阶段的原生资源清理

NSGo v0.5.0 的 [`OnQuit`](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/core/quit.go) 在图 goroutine 执行，整个 handler 阶段共用 200ms 的取消上下文。macOS 后端结束 AppKit 主事件循环后，由主线程调用 [`Engine.Close`](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/internal/platform/macos/macos.go) 等待图退出。既有首个 handler 的 `CloseNotices` 同步 `onMain`，于是图等待主线程、主线程等待图；后续权限观察和热键清理也有同样问题。单纯异步排队无法保证执行，因为此时主事件循环已经结束。

采用 [`nsgo.Run` 文档明确支持的返回后清理](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/nsgo.go)：入口持有 `app.Application`，在 main 中 defer `Application.Close`。图上的 `Run` 只记录原生清理函数；`CloseNotices`、权限通知观察停止与热键 manager 关闭仍按原先顺序执行，但现在在事件循环和图结束后由 main 直接调用，不再占用 OnQuit 的图退出预算。权限协调器的 `Close` 仍在图 OnQuit / owner Cleanup 上执行，保留待处理权限重置与引导取消；剪贴板 watcher、数据库、日志和单实例锁继续由原有 owner 清理。清理函数在调用前从 Application 取出，重复或重入 Close 不会重复释放。

热键 manager 另有同类锁顺序问题：此前 worker 持有 manager 锁再同步等待主线程，主线程退出清理又等待该锁。现在只在主线程回调内部持锁；最终 Close 解除自有注册、移除自有 Carbon callback 并清空错误状态，同时拒绝已经排队或之后到达的 Set。录制期间的 `Set(nil)` 仍是临时暂停，正常替换、增量保留和错误查询不变。没有更换 Carbon 方案或修改快捷键。

`TestHotKeyManagerCloseDoesNotWaitForQueuedSet` 人为暂停 worker 的主线程派发，验证 main 能立即 Close，迟到请求不能恢复错误或绑定。通过临时 `go test -overlay` 使用修改前 hotkey 源码，该回归的 500ms watchdog 实际复现主线程等待 worker，以及关闭后旧请求和新请求继续执行的失败。测试只使用无效 binding，不注册实际快捷键。`TestHotKeyManagerCloseReleasesOnlyOwnedRegistrations` 使用合成注册及替换的 unregister 函数验证只释放自有引用一次，保留其他 callback；Application 回归覆盖图清理与原生清理的阶段、顺序、重复和重入。权限取消沿用既有 `TestPermissionClose*` 覆盖。

NSGo 的重启辅助进程在 Run 返回前启动，其 [macOS/Unix 实现](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/internal/restart/restart_unix.go) 最多等待旧 PID 退出 10 秒，因此正常退出时返回后的 main 清理先于新实例开始使用资源；不能将这一等待视为任意慢清理下的无限保证。没有自行实现退出通知、主循环轮询或重启协议。现有 watcher 等待、历史清理和日志 IO 仍可能受慢存储影响，本项不承诺所有退出都具有固定耗时上限。

定向普通模式连续 5 轮、race 模式连续 3 轮通过；模块提交前，全部 Go 格式、`git diff --check`、全项目 vet / staticcheck / Go 测试 / race，以及固定 NSGo v0.5.0 的 check / test / 开发构建通过。NSGo test 为 0 个独立场景。收尾只读复核确认 NSGo macOS 后端在 init 锁定 main 所在线程，返回后的 defer 仍运行于 AppKit 主线程；Application 阶段单元测试与替换派发测试不代替真实应用验证。

使用开发 Bundle ID `com.ayangweb.eco-paste.dev` 与临时 `ECOPASTE_HOME`，界面操作完成菜单退出，原进程结束且捕获输出没有此前的 `an OnQuit handler outlasted its time`。另一隔离实例在设置页确认临时数据根后，通过“迁移并重启”迁至同一临时目录内的新根：旧 PID 结束、新 PID 启动，数据目录显示与锚点一致，四条合成历史保留，随后再次菜单退出。捕获输出与实例日志未记录 OnQuit 超时，重启后的日志未记录快捷键注册错误；最后核对测试实例均已结束。

本项没有确认物理快捷键唤起、托盘重启、多屏、跨应用粘贴或慢网络卷退出；自动化按键未形成可靠的全局快捷键验收证据。既有完整人工验收项继续保留，不据此标记全部通过。

## 4. 存储扫描与清理的取消

`MeasureUsage`、`ImageStore.RemoveUnreferenced` 与 `pngIconStore.RemoveUnreferenced` 此前只做同步遍历，设置“数据”页的“存储占用”与“清理缓存”虽然运行在独立 goroutine 上，但退出或取消时仍会把整个数据根扫完；图标清理还会在数据库查询完成后继续遍历全部文件。

三个入口现在都接收 `context.Context`，在目录层级和每个待处理条目处检查取消，并返回已经完成的文件数/字节数。调用链按原顺序传递上下文：设置页用量统计传 runtime 上下文，清理缓存传带一分钟超时的上下文，应用退出/后台修剪传各自 owner 的上下文。没有新增 goroutine、缓存或并行遍历，命中取消时只提前返回，不改变正常路径的统计结果和删除顺序。

回归覆盖已有统计与清理用例，并新增“已取消上下文立即返回 `context.Canceled` 且不删除文件”的用例。验证：`gofmt`、`go vet ./...`、`go test ./...`（storage/app 定向先行）通过。真实大目录下的物理取消与设置页交互未做界面验收。

## 5. 数据目录复制的共享缓冲

`copyTree` 对每个文件调用 `io.Copy`，每次都会分配并丢弃自己的 32 KiB 缓冲；迁移一个包含大量图标与剪贴板图片的数据目录时，分配次数与文件数同阶。数据根迁移本来就是单线程顺序复制，没有并发写入同一目标的需求。

`copyLiveData` 现在创建一块 `copyBufferSize`（32 KiB）缓冲，沿 resources / config / state 三棵树和递归目录传给 `copyFileContents`，改用 `io.CopyBuffer`。取消检查、跳过规则、目标目录创建顺序、文件权限和错误包装保持不变；缓冲只是一次迁移内复用，不进入包级状态或跨任务共享。

新增嵌套目录复制用例验证共享缓冲下内容完整且跳过规则仍生效，原取消用例改为传入同一尺寸缓冲。验证：`gofmt`、`go vet ./...`、`go test ./...`（app/storage 定向先行）通过。没有在真实大目录上做分配或耗时基准对比。

## 6. i18n 完整性、无用键与死代码

先把全部 `Key(...)` 常量与 `zh-CN`/`en-US` 目录逐项比对，发现 `i18n.ErrorDockIcon`（`error.dockIcon`）在两套目录中都不存在，Dock 图标失败路径会直接把键名展示给用户；同时有 22 个常量在全部生产代码和测试中都没有引用。

现在补齐 `error.dockIcon` 的中英翻译；删除 22 个无用常量及两套目录中的对应节点；`deadcode -test ./...` 报告的唯一不可达函数 `OpenApplicationPanel` 也一并移除。新增 `TestCatalogCoversEveryDeclaredKey`，直接解析 `keys.go` 校验“每个声明都有翻译、每个翻译都有声明”，避免再次出现缺失或孤儿键。后续 §12 将 Dock 图标切换为 NSGo `desktop.SetDockVisible` 后，`error.dockIcon` 随自研 Dock 失败路径一并删除。

没有改动任何可见文案的触发路径，也没有调整语言回退逻辑。验证：`gofmt`、`go vet ./...`、`staticcheck ./...`、`go test ./...` 通过，`deadcode -test ./...` 无输出。Dock 图标失败提示的真机触发未做人工验收。

## 7. 依赖能力与 BLAKE3 升级

`go list -m -u all` 确认直接依赖只有 BLAKE3 可更新，其余（NSGo、Kubai 图标、purego、renameio、go-i18n、x/*）均为当前稳定版；项目没有可由新依赖 API 替换的自研哈希、压缩或缩放实现，因此不做“为换而换”的重构。

BLAKE3 v0.2.4 → v0.3.0 的导出 API 完全一致，新增 NEON/SVE2 加速并移除 `klauspost/cpuid/v2` 间接依赖。升级前用 v0.2.4 记录小文本、空内容、64/65 字节边界、含 NUL / 非 UTF-8 字节和 1 MiB 输入的真实摘要，升级后逐项一致；新增 `TestHashKeepsPublishedDigest` 把 `content_hash` 契约固定下来。本机 arm64 基准：1 KiB 约快 8%，1 MiB 约快 2.6 倍（1.58 ms → 0.60 ms），小输入多约 16 ns，可忽略。

评估、基准和取舍详见 `07-nsgo-upgrade-log.md` §5。验证：`gofmt`、`go vet ./...`、`staticcheck ./...`、`go test ./...`、`go mod tidy -diff`、`nsgo build` 通过。未在 Intel Mac 上验证纯 Go 回退路径，未做真机剪贴板采集耗时对比。

## 8. 图标加载缓冲

历史行与设置页每次填充来源应用图标或文件类型图标时，都会 `alloc/initWithContentsOfFile:` 一个 NSImage；表格复用 cell 或滚动后，同一张图标会被反复从磁盘创建。图标文件名本身是内容哈希，内容不会变化，适合进程内复用。

新增 `icon_image_cache.go`：`loadIconImage` 以路径为键缓存 NSImage，缓存持有一次 retain，超过 256 项时按插入顺序释放最旧项；`resetIconImageCache` 仅供测试清理。历史行来源图标、文件行图标和设置页应用图标改用该入口；预览大图仍走原 `loadImage`。列表缩略图另由 `thumbnail_cache.go` 做有界缓存（见 §10），原始用户图片不会长期留在内存。

缓存只在 AppKit 主线程的现有调用路径内使用，`sync.Mutex` 保护映射；没有新增 goroutine、后台预取或磁盘监听。图标被清理后已缓存的旧项可能继续显示到本轮视图释放，不改变数据与清理逻辑。

新增单元测试验证同一路径返回同一 NSImage、空路径返回 0。验证：`gofmt`、`go vet ./...`、`staticcheck ./...`、`go test ./...`、`nsgo check`、`nsgo build` 通过。没有做滚动帧率或 Instruments 内存曲线对比。

## 9. 设置刷新复核结论

`settingsModel.Load()` 在打开设置窗口与每次设置变更后同步执行，包含 `store.Snapshot`、分组查询、应用列表查询、AppKit 运行应用枚举与图标路径组装；应用图标解析由进程内缓存承担，重复 Load 只剩内存命中。单次成本主要是两次轻量查询和已缓存图标查找，按代码路径判断为毫秒级；本轮没有做 CPU profile 或 Instruments 采样。

异步化需要先给原生视图一个默认值再发布真实值，会改变首帧显示并引入“先发布旧值、后到达新值”的顺序问题；把应用/分组列表改为模型内缓存又会让设置窗口打开期间新建的分组或新捕获的应用停留在旧列表，直到重开窗口或再次触发完整刷新。权衡后保留现有同步实现，不引入状态标志或双份列表缓存；如果未来设置页出现可测量的卡顿，再用实际 profile 决定拆分点。

## 10. 分模块续查（2026-12-08）

本轮按模块推进，每个模块单独验证、提交并推送；没有一次性重写，也没有改变可见交互。直接依赖已通过 `go list -m -u` 核对，均为当前稳定版本，本轮没有升级或替换依赖。

### 10.1 历史行高测量缓存

`setRows` 每次刷新都会对整页最多 80 行逐行调用 AppKit 的文本测量接口；本机基准单行约 250–300 µs，一次刷新主线程约 20 ms。列表刷新通常只是在顶部插入一条新记录，其余行的渲染输入并未变化。

新增 `table_height_cache.go`：`rowHeightKey` 覆盖宽度、标题、预览、备注、图片路径与尺寸、文件数、文本行数、图片高度上限、原文开关和当前语言；`measureRowHeights` 在一次列表内复用相同 key 的测量结果，并只保留当前已挂载行的缓存。`setRows` 与 `recomputeRowHeights` 统一走该入口，删除了旧的 `reusedRowHeights` 前缀复用逻辑。

新增 `BenchmarkPanelSetRowsNewItem`：80 行列表每次插入一条新记录并丢弃末尾一条，约 0.58 ms/op，相当于只测量真正变化的那一行；如果所有行的渲染输入都变化（例如搜索或切换分组），仍需整页重测，最坏情况与优化前一致。单行重内容直接测量约 300–550 µs。`TestRowHeightCacheMatchesDirectMeasurement` 用 8 种行形态、反序列表、密度切换和中英文切换逐行对比直接测量结果。

### 10.2 列表缩略图缓存

历史行每次填充可见 cell 都会 `initWithContentsOfFile:` 读取缩略图；缩略图文件名是内容哈希且最长边 300 px，内容不会变化，适合进程内复用。此前只缓存了应用/文件类型图标，内容缩略图仍逐行读盘。

新增 `thumbnail_cache.go`：按绝对路径缓存 NSImage，缓存持有一次 retain，超过 128 项按插入顺序释放最旧项；单文件超过 512 KiB 时不缓存，避免缩略图缺失回退到原图时占用过多内存。缓存命中仍会 `os.Stat` 校验文件存在，删除图片后仍按原逻辑回退为缺失文件行，不会显示陈旧像素。

新增测试覆盖同一路径返回同一对象、空路径/缺失路径、淘汰顺序和容量上限；基准同一缩略图约 122 µs/op 降到约 1.8 µs/op。预览大图仍不缓存。

### 10.3 日志脱敏扫描范围

`Redact` 原先对四组正则先 `MatchString` 再 `ReplaceAllString`，同一条日志被扫描两遍；64 KiB 普通日志约 6.2 ms。现在直接替换，并在正则前增加保守的字面量检查：私钥必须同时出现 `-----BEGIN ` 与 `PRIVATE KEY-----`，URL 凭据必须出现 `://` 与 `@`，token 必须出现对应前缀；标签密钥仍要求 `:` 或 `=`。

token 前缀检查改为单遍扫描首字节，不再对 9 个前缀各做一次 `strings.Contains`。64 KiB 普通日志降到约 146 µs，带标签密钥用例约 1.0 µs；普通 JSON 约 6.8 µs。`FuzzRedactMatchesReference` 以 5–8 秒、数十万次输入验证与逐条替换的参考实现完全等价。

没有为标签密钥增加更激进的前置过滤：`(?i)` 的 Unicode 简单折叠会让 `ſ`/`K` 等字符参与匹配，ASCII 小写前置检查可能漏检，安全语义优先，保留完整正则。

### 10.4 翻译结果缓存

`i18n.T` 每次调用都新建 `LocalizeConfig` 与 `DefaultMessage` 并走一次 localizer 查找；行渲染中每行会调用多次。现在按 `(语言, key)` 用 `sync.Map` 缓存已解析结果；语言切换自然落到不同键，缺失翻译的回退结果也一并缓存。

基准：`T` 约 425 ns/op、208 B/op 降到约 26 ns/op、0 B/op；`Tf` 约 474 ns/op 降到约 111 ns/op。缓存键只来自静态 `i18n.Key` 常量，条目数量由文案目录规模约束，不随用户数据增长。

### 10.5 历史行变更的异步样板

删除、保存备注、创建/重命名/删除分组、清空历史此前各自复制“goroutine + `cx.Post` + `ctx.Err` + 日志 + 失败提示”样板。新增 `historyPanel.runTask` 统一取消、失败提示和成功回调，调用方只保留各自成功分支；净减约 27 行，错误路径和提示文案不变。UI 定向测试与 `-race` 通过。

### 10.6 历史页共用时间戳

`historyRows` 逐行调用 `time.Now()`，同一页的相对时间在分钟边界附近可能不一致。现在每页取一次时间传给 `historyRowAt`，元数据行由切片拼接改为直接字符串拼接。80 行基准约 23.4 µs 降到 22.1 µs，收益有限，主要消除重复取时钟和页内不一致。

### 10.7 已评估但保留的实现

数据库 `Upsert` 的重复内容路径原本是 `SELECT id` + `UPDATE`，尝试合并为单条 `UPDATE ... WHERE id = (SELECT ...) RETURNING id`：功能正确，但同一基准从约 123 µs 升到约 270 µs，`RETURNING` 在本项目的 modernc SQLite 驱动下明显更慢；已还原，保留两次往返。仅 `UPDATE` 不返回 id 的方案约 125 µs，也没有收益。

启动时 `pruneIcons` 的同步扫描仍可能延后首屏；改为异步会与剪贴板监听写入未入库图标产生竞态，可能误删新文件，本轮不动。密钥检测的 vendor 正则前置过滤、图片行 `os.Stat`、文件图标全局锁、设置页同步加载等点均已复核，收益不足或兼容风险较高，保留现状。

### 10.8 本轮验证

`gofmt -l`（全部跟踪与未跟踪 Go 文件）、`go vet ./...`、`go test ./...`、`go test -race ./...`、`staticcheck ./...`、`nsgo check`、`nsgo build -id com.ayangweb.eco-paste.dev -output build/dev cmd/ecopaste` 通过。新增基准均在本机 arm64 上运行，未做 Instruments 采样或滚动帧率对比；深色/浅色、VoiceOver、真实滚动与图片删除后的界面表现未做人工验收。

## 12. 图标缓存统一与锁范围（第二轮）

四个有界缓存此前各自维护 `order []string` + `map` + `limit` 的淘汰逻辑：`app.appIconCache`、`app.fileIconCache`、`macos.iconImageCache`、`macos.thumbnailImageCache`。两份应用侧缓存还在持有自身互斥锁期间执行数据库查询、`os.Stat`、AppKit 图标渲染与 PNG 编码写盘；采集 goroutine 与历史列表 goroutine 会同时访问同一份缓存，一次慢解析会把另一条毫不相关的键一起挡住。

新增 `internal/boundedcache`：泛型 `Cache[K, V]` 用 `container/list` 维护插入顺序，`Get`/`Put`/`Remove`/`Len`/`Clear` 只在锁内做映射与链表操作，淘汰、替换、删除和清空统一走可选 `evict` 回调，由持有资源的调用方释放（原生缓存在此释放 NSImage）。四份实现改为使用该包，`limit <= 0` 表示不淘汰，与过去 `limit > 0 &&` 的判断一致。

`appIconCache.File`/`FileAtPath` 与 `fileIconCache.Path` 现在在锁外完成解析，再把结果写回缓存。图标文件以内容哈希命名且 `StorePNG` 为幂等写入，重复解析只会写同一份文件；`File` 的“缺失图标缓存为 nil”语义保持不变。

回归：新增 `TestFileIconCacheResolvesOtherKeysWhileLoading` 与 `TestAppIconCacheResolvesOtherBundlesWhileLoading`，在一个键的加载被人为阻塞时要求另一个键仍能完成。两个用例在 `5d0823da`（修改前）的独立 worktree 中均以超时失败，工作区实现均通过，证明旧实现的锁确实横跨解析过程。`boundedcache` 另覆盖淘汰顺序、替换不改变位置、`Remove`/`Clear` 回调、无上限和缓存 nil 值。

验证：`gofmt`、`go vet ./...`、`staticcheck ./...`、`go test ./...`、`go test -race ./internal/app ./internal/boundedcache`、`nsgo check`、`nsgo build -id com.ayangweb.eco-paste.dev` 通过。未做滚动帧率或 Instruments 采样，未做真机跨应用粘贴回归。

## 13. 测试专用生产代码与冗余封装

`deadcode ./...`（不包含测试）列出 6 个只被测试触达的函数。其中 5 个迁到实际使用它们的测试文件，生产代码不再暴露这些入口：

| 函数 | 生产侧真正的入口 | 现在的位置 |
| --- | --- | --- |
| `macos.previewSize` | `previewSizeWithAttributedText` | `preview_test.go` |
| `macos.historyRowHeight` | `historyRowMeasurement` | `table_row_layout_test.go` |
| `macos.resetIconImageCache` | — | `icon_image_cache_test.go` |
| `macos.resetThumbnailCache` | — | `thumbnail_cache_test.go` |
| `ui.historyRow` | `historyRows`（整页共用一个时钟） | `history_test.go` |

`settings_list.go` 里两个直接转调标准库的封装 `stringSlicesEqual` / `stringIndex` 一并删除，`settings_capture.go` 改为直接调用 `slices.Equal` / `slices.Index`；只验证这两个封装的 `TestStringHelpers` 随之移除。

`storage.SetRoot` 复核后保留：它被 `app` 与 `storage` 两个包的测试共同使用，是跨包把测试指向自定义数据根的唯入口，不属于可删除的遗留代码。

验证：`gofmt`、`go vet ./...`、`staticcheck ./...`、`go test ./...`、`nsgo check`、`nsgo build -id com.ayangweb.eco-paste.dev` 通过；`deadcode ./...` 现在只剩 `storage.SetRoot`。

## 14. 历史模型的行呈现拆分与预览元信息去重

`internal/app/history.go` 同时承载模型方法与纯行呈现逻辑：`historyItem`、`historyItemBase`、`fillTextRow`、`fillImageRow`、`fillFilesRow` 只把数据库条目映射成 `ui.HistoryItem`，与查询、复制、粘贴、删除策略没有耦合。把这些函数连同其注释整体迁到 `internal/app/history_rows.go`，`history.go` 从 444 行降到 342 行，只保留列表查询、复制/激活、删除与清理策略、打开行为映射。函数签名与调用点未变，两个文件同属 `app` 包，`List` 的调用路径不受影响。

图像预览此前有三处重复计算：`Preview` 先写一次 `preview.Meta = previewMeta(item, "")`，`fillImagePreview` 再写一次，尺寸存在时又写第三次。现在 `Preview` 的图像分支直接交给 `fillImagePreview`，函数内部只在计算一次元信息时决定前导标签：有宽高用 `history.imageSize`，否则回退到通用类型名。文本与文件分支原本就各自设置元信息，三个分支的行为保持一致。

`TestImagePreviewUsesFixedTitle` 加强为要求元信息以 `i18n.Tf(i18n.ImageSizeTitle, 2, 2) + " · "` 开头，避免前导标签在后续改动中悄悄退回通用类型名。

验证：`gofmt -l`（全部跟踪与未跟踪 Go 文件）、`go vet ./...`、`staticcheck ./...`、`go test ./...`、`CGO_ENABLED=0 go build ./...` 通过；本次未改 NSGo 视图，未重跑 `nsgo check`/`nsgo build`，未做真机界面验收。

## 15. 依赖能力复核（第二轮）

按 `go list -m -u -f '{{if not .Indirect}}{{.Path}} {{.Version}} -> {{with .Update}}{{.Version}}{{end}}{{end}}' all` 与 `go mod tidy -diff` 复核直接依赖：

| 依赖 | 当前版本 | 可升级 |
| --- | --- | --- |
| `github.com/ebitengine/purego` | v0.11.3 | 无 |
| `github.com/google/renameio/v2` | v2.0.2 | 无 |
| `github.com/nsgo-dev/nsgo` | v0.7.0 | 无 |
| `github.com/nsgo-dev/nsgo-icons-kubai` | v0.1.0 | 无 |
| `github.com/zeebo/blake3` | v0.3.0 | 无 |
| `golang.org/x/crypto` | v0.61.0 | 无 |
| `golang.org/x/image` | v0.49.0 | 无 |
| `gopkg.in/natefinch/lumberjack.v2` | v2.2.1 | 无 |
| `modernc.org/sqlite` | v1.64.0 | 无 |

2026-12-12 清理移除 `go-i18n` 直接依赖，文案目录改由 `internal/i18n` 解析本地 JSON；`golang.org/x/text` 随之变为间接依赖。

`go list -m -u all` 里出现的 `moego`、`moejs`、`goja`、`esbuild`、`modelcontextprotocol` 等更新项都是 nsgo 的传递依赖，本项目不直接使用，不单独升级。本轮不新增、不移除依赖。

平台能力复核：tray（`desktop.NewTray`）、应用菜单（`desktop.SetApplicationMenu` + `desktop.MenuItem` 角色）、窗口与面板（`desktop.OpenWindow`/`OpenPanel`）、更新（v0.7.0 起 `internal/update` 直接调用 `updater.Check`，清单签名、下载、校验、安装与重启由 NSGo 内置更新器负责，见 07 与 25）、权限（`cx.PermissionStatus`、`cx.OpenPermissionSettings`、`desktop.GuidePermission`）、主线程调度与自动释放池（`apple.OnMain`/`apple.WithAutoreleasePool`）已经在用 nsgo 官方实现，本轮无重复实现可删。

以下能力对照后保留现有实现：

- 全局快捷键：nsgo 的 `Scope.RegisterHotKey` 每次注册都会重挂整套快捷键，而本项目需要按单个键上报错误（`ErrorFor`/`HasErrors`）、运行时原地改绑、解析 `mod+alt+p` 形式的键位文本；改用 nsgo 会改变错误回传与重新注册的时机。
- 权限同步快照：粘贴前用 `AccessibilityGranted`、图片预览用 `FullDiskAccessGranted` 同步判定；nsgo 的 `PermissionStatus` 是异步回调，同步探针保留。
- 开机自启：现有 SMAppService 封装把注册状态码映射为本地化错误，设置页和还原逻辑依赖这些文案；nsgo 的 `SetLaunchAtLogin` 是异步且不回传状态码。
- 前台应用：采集需要 bundle id、名称与图标路径（`AppIconPNG`/`AppIconForPath` 落盘），nsgo 的 `desktop.FrontmostApp` 只给 ID/名称/PID/全屏状态。
- Finder 中显示：`RevealPaths` 一次选中多个文件；nsgo 的 `RevealFile` 是单路径异步回调。
- i18n、日志、SQLite、键击注入：分别依赖编译期 Key 目录、slog + lumberjack、纯 Go 驱动与 CGEvent，nsgo 无对应能力或替换会改变既有行为。

结论：本轮无升级、无替换；后续只有在 nsgo 提供单键注册/注销语义、同步权限查询或前台应用图标能力时再评估。

## 16. 文案格式串一致性校验

文案目录同时承担两种职责：界面文本（`Tf` 走 `fmt.Sprintf`）和错误前缀（`fmt.Errorf(i18n.T(...), err)` 把整条翻译当作格式串）。只要某个语种的译文漏掉、增加或改动动词，就会在运行时输出 `%!d(MISSING)` 一类残片，而 `go vet` 看不到变量格式串。

新增 `TestCatalogFormatVerbsMatchAcrossLocales`：逐键解析两个语种的转换动词（支持参数索引、标志、宽度、精度与 `%%`），要求顺序完全一致，并拒绝动词之外的裸 `%`。`TestScanFormatClassifiesVerbsAndStrays` 用真实文案形态（`已复制 %d 项`、`版本 %s（%d）`、`完成 100%%`、裸 `%`）固定扫描器的判定。`Tf` 的注释同时写明目录值即格式串，指向这两个用例。

当前 539 个键全部通过，无需改动任何译文；校验只拦截后续误改。

验证：`gofmt -l`（全部跟踪与未跟踪 Go 文件）、`go vet ./...`、`staticcheck ./...`、`go test ./...` 通过；本次未改 NSGo 视图，未重跑 `nsgo check`/`nsgo build`。

## 17. 日志模块按职责拆分

`internal/logging/logging.go` 原有 513 行，同时包含公开 API（`Open`/`Configure`/`SetLevel`/`Close`）、轮转与保留、异步队列、脱敏规则和崩溃输出。按职责拆成四个文件：

| 文件 | 职责 | 行数 |
| --- | --- | --- |
| `logging.go` | `Level`/`Logger`、打开与关闭、`slog` 与标准库桥接、崩溃输出 | 242 |
| `writer_rotation.go` | `rotatingWriter`、小时级清理、`lumberjack` 配置与保留常量 | 144 |
| `writer_async.go` | `asyncWriter` 有界队列与丢弃计数 | 84 |
| `redact.go` | `redactingWriter`、脱敏正则、`Redact` 与前缀预筛 | 72 |

拆分只移动代码与常量，未改任何逻辑；`dropWarning` 提取为共享构造函数，写入路径与关闭路径的丢弃告警不再各写一遍 JSON。关闭路径的告警补上 `"module":"logging"`，与写入路径一致，便于按模块过滤；字段变化只影响日志内容，不影响功能。

验证：`gofmt -l`（全部跟踪与未跟踪 Go 文件）、`go vet ./...`、`staticcheck ./...`、`go test ./...` 通过；`go test ./internal/logging -count=1` 覆盖异步丢弃、保留清理与脱敏；本次未改 NSGo 视图。

## 18. 面板行测量的桥接开销

打开或筛选面板时，`Panel.measureRowHeights` 会在主线程为每一行包裹一次文本。行高缓存只在下一次列表仍然命中同样的卡片时生效，首次填充与每次筛选后的新结果都要重新测量，因此这条路径的每次分配都会被放大。

先测基线：80 行各不相同（缓存全部未命中）时，一次 `setRows` 约 **8.2–8.7 ms**、**466 KB**、**19 286 次分配**（Apple M1 Pro）。用 `pprof -alloc_objects` 定位到四类反复发生的开销：

- `objc.RegisterName` 占 31%：每次 `sel("…")` 都走一遍 Objective-C 运行时的反射注册。
- `objc.Send[CGRect]`：purego 的泛型 `Send` 在**每次调用**都重新 `RegisterFunc` 注册一个 C 绑定，结构体返回值尤其贵（`reflect.unsafe_New` 占 43%）。
- `wrappedLines` 每次重新构造 `{NSFont: font}` 属性字典，并向字体查询三次数值（ascender/descender/leading）。
- 标题在 `TextMaxLines>1` 时被限制为 1 行，却仍完整测量一次换行。

对应改动：

1. `objc.go`：`sel` 改为 `sync.Map` 缓存的选择器注册，选择器名在进程内不变，缓存项上界即字面量数量；新增泛型 `send[T]`，按结果类型各注册一次 `objc_msgSend` 绑定（amd64 下大于 16 字节的结构体走 `objc_msgSend_stret`），并把包内 237 处 `objc.Send[...]` 调用点全部改用它；`sendSuper` 改为按泛型实例缓存绑定，AppKit 每次悬停与焦点变化回调不再重新注册。
2. `table_row.go`：新增 `rowTextStyle`，按 `(size, weight)` 保留一次字体、`{NSFont: font}` 属性字典与行高；`historyRowFont`/`historyRowFontWeight` 改为取缓存。字体与属性字典 retain 后随进程存活（当前 3 种样式）。
3. `table_row_layout.go`：`wrappedLines` 接收 `rowTextStyle`，不再每次构造属性字典或查询字体；`maxLines == 1` 时直接返回 1 —— 高度已被限制为一行，换行结果不可能改变它。

效果（同一基准，80 行、缓存全未命中）：**8.4 ms → 5.7 ms（-31%）**、**466 KB → 76 KB（-84%）**、**19 286 → 1 766 次分配（-91%）**。热路径（行高缓存命中）不受影响。

`send[T]` 的收益集中在往返频繁的消息上：单元格填充基准（`BenchmarkFillAndLayoutRow`）从约 217 µs 降到约 215 µs/次，差异接近噪声，因为该路径多数消息本来就返回 `objc.ID`、不走泛型 `Send`；真正的减负在 237 个调用点不再每次反射注册，且删除了 `sendRect`/`sendSize` 两个临时封装。

新增 `BenchmarkMeasureEightyTextRows`（80 行冷测量）与 `BenchmarkFillAndLayoutRow`（单行填充 + 布局）固定这两条主线程路径，防止后续回退。

验证：`gofmt -l`、`go build ./...`、`go vet ./internal/native/macos`、`staticcheck ./internal/native/macos`、`go test ./internal/native/macos`（含行高、布局、绘制与资源用例）、`go test ./internal/ui`、`nsgo check`、`nsgo build`（开发 bundle id）通过。仓库工作区另有他人未提交的 source apps 模式改动，`internal/app`、`internal/settings` 的测试在其改完前无法编译，与本模块无关；本模块只改了 `internal/native/macos` 与本文件。
