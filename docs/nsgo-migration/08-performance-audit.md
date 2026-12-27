# 08 · 性能与生命周期排查（2026-11-21）

## 范围与原则

排查当前 Go / NSGo v0.2.0 / AppKit 应用的定时器、goroutine、窗口通知、鼠标监听、历史查询、图像处理及原生对象所有权。旧栈 JavaScript 定时器不在本次运行排查范围内（旧源码现统一从 [pre-refactor-tauri-v2](https://github.com/ayangweb/EcoPaste/tree/pre-refactor-tauri-v2) 查阅）；当前运行代码没有 `setInterval` / `setTimeout`。

只处理代码路径或回归测试能确认的重复工作和资源滞留。不引入额外调度框架，不升级依赖，不改变数据格式。收益应按具体路径理解，不能把局部基准等同于整个应用的速度提升。

## 已处理的问题

| 路径 | 确认的问题 | 调整与边界 |
| --- | --- | --- |
| 隐藏历史面板 | 启动及隐藏期间的剪贴板通知仍查询数据库、转换行、更新原生表格；显示/隐藏还人为发送数据变更通知 | 用 `desktop.CurrentWindow(cx).Visible()` 的响应式事件驱动加载；隐藏不刷新，重新打开读取最新页；删除开关窗口的人工数据通知。仍保留低成本的分组初始化 |
| 历史搜索 | 旧查询继续读库与转换内容，仅在提交结果时丢弃；搜索等待期间切换筛选会重复查询；分页可能混用新关键词与旧结果 | 每次加载使用可取消上下文；新查询、隐藏、销毁取消旧查询；立即保存最新输入；筛选/刷新消费已有 debounce；搜索等待期间不追加旧列表；相同关键词、分类或分组不重复触发 |
| 变更通知 | 多个通知可向图 goroutine 排队多个相同刷新；通知通道关闭后可能空转 | 排队中的刷新合并为一个，读取关闭通道立即退出；后续真实变更仍可刷新 |
| 行数据计算 | loading、预览等无关 props 更新也重新生成所有 `HistoryRow` | 使用 NSGo `Memo`，只在条目或语言变化时重新转换；不增加第二套缓存失效协议 |
| 暂停采集 | 120ms ticker 仍持续唤醒，只在 Poll 中跳过采集 | watcher 自己持有暂停状态，以容量 1 的事件通道通知配置变化；暂停停止 ticker，恢复重新创建；手动读取仍可用；已取消的 Poll 不读剪贴板 |
| Hover 监听 | 9 类自定义控件每次 `updateTrackingAreas` 都新增相同 `NSTrackingArea`，监听对象随布局次数累积 | 复用相同 owner / options 的 visible-rect tracking area，由 AppKit 更新几何；保留系统和其它用途的区域，生命周期仍由视图管理 |
| 原生所有权 | 设置 tabs、开关/下拉/快捷键、历史 table、hover bar、预览子视图与 footer divider 存在未配对创建引用；已释放 cell 的 Go layout 仍在全局映射 | 将所有权交给父视图后释放创建引用，或在 Close 配对释放；cell `dealloc` 清理 layout 与 hover 映射。保留动画期间的视图 retain 保护，避免为了释放而重新引入 use-after-free |
| 图片重复采集 | 已有按内容 hash 命名的缩略图，仍完整解码、缩放并编码一次，最后才检查文件已存在 | 先检查目标缩略图；命中直接返回，缺失仍重建；首次写入和未缓存的无效图片仍执行验证 |
| 点击延时 | 默认双击模式每次单击也安排单击延时任务，最终执行无效动作/刷新 | native props 明确传入启用的点击模式；只在启用单击动作时安排仲裁任务；隐藏、关闭、开始拖拽或禁用单击时取消等待；双击行为沿用原设置 |
| 拖拽结束 | 原生结束回调已收到后，兜底 delayed selector 仍可能再唤醒一次 | `finishDrag` 统一走 `endPanelDrag`，立即移除 monitor 并取消兜底任务；隐藏/关闭也清理。保留既有拖拽期间兜底，见下文验证边界 |
| 异步操作退出 | 备份、托盘手动读取、设置中的数据库/数据目录操作从 `context.Background()` 派生，应用销毁后仍可能等到自身超时 | runtime 在图 goroutine 初始化时捕获应用 Scope 上下文，后台操作统一从该上下文派生，保留各操作的上限；后端已有取消检查继续负责中断 IO |

修改数字输入控件的 tracking 时，将超过 600 行文件内的 target 注册部分等量移到 `settings_number_targets.go`；没有改变数值行为。复核时按同一文件长度规范，将面板既有的选择/导航逻辑等量移到 `panel_selection.go`，没有修改选择规则。

### 窗口可见状态的依据

实际冷启动回归发现，既有 `_NSWindowDidBecomeVisible` 通知不能可靠承担“首次加载数据”的职责。数据加载因此改用 NSGo v0.2.0 的公开 `CurrentWindow().Visible()` 信号，覆盖程序 Show/Hide、托盘 Toggle 等路径；不再通过原生 `opened` 通知重复刷新。原生显示通知继续只承担既有定位、动画与导航同步。

可见状态转为隐藏时同时向 native view 投递 `cancelInteractions`，取消点击/拖拽等待并关闭 hover 状态；资源清理不依赖私有窗口通知是否送达。

`Window.Show/Hide` 自身写入可见信号并排队窗口命令，热键通过既有 `Scope.Post` 回到图 goroutine，引擎处理 posted work 后提交各 surface；不需要靠剪贴板数据通知来刷新窗口命令。回归测试直接创建 NSGo panel，验证无原生通知时首次显示仍加载、隐藏取消、再次显示重查。

## 保留的定时任务

| 任务 | 调度 | 保留原因 / 释放方式 |
| --- | --- | --- |
| 剪贴板变化计数 | 活跃时 120ms | 仅检测 changeCount，未变化不读内容；暂停停止 ticker，退出停止循环 |
| 历史自动清理 | 启用限制时每 15 分钟 | 时间过期本身没有用户事件；无有效限制不创建 timer；规则变化事件驱动，退出取消并等待结束 |
| 日志保留清理 | 每小时 | 长时间运行时清除过期归档；logger Close 停止 ticker 并等待 worker |
| 统一交互过渡 | 动画期间 60Hz | 全应用共享单个 NSTimer；所有过渡收敛/停止后 invalidate，不为空闲控件持续重绘 |
| 搜索 debounce | 120ms 单次 | 合并连续输入；替换、主动刷新、隐藏、销毁均取消 |
| 粘贴焦点交接 | 70ms；固定窗口恢复 key 为 50ms | 给目标 App 接收焦点和粘贴事件的时间；Scope 持有单次任务，销毁取消 |
| 单击/双击仲裁 | 系统 doubleClickInterval + 50ms | 只有单击与双击动作同时启用时才创建，避免一次双击触发两次动作；单击模式直接执行，相关生命周期及时取消 |
| 拖拽兜底 | 开始后 200ms，鼠标仍按下时 100ms | 只在真实拖拽期间运行；原生结束回调、隐藏、关闭立即取消。此次自动输入未能确认真实拖放，暂不删除曾参与失焦隐藏修复的保障逻辑 |
| 模态弹窗层级恢复 | 无（已移除） | 模态会话启动时 AppKit 会把弹窗 level 重置为 modal panel；通过 KVO 观察弹框窗口 `level`，在重置发生的同一调用内同步恢复锚定层级与位置，并保留 `NSAlert.runModal` 原生模态循环；不再需要 50ms 定时器或手动 `runModalSession` 循环 |
| watcher 退出等待 | 最多 150ms | 限制退出等待，不是后台轮询 |
| 单实例 PID 读取重试 | 最多 5 次 × 50ms | 锁已获取但 PID 尚未写入的启动竞争窗口；有明确次数上限 |
| context deadlines | 5s–10min，按操作 | 限定数据库/手动采集/备份等单次操作，不是周期任务；均在函数返回时 cancel |

没有为降低唤醒频率而延长活跃剪贴板采样间隔、改动粘贴时序或移除交互动画。系统 Sparkle / AppKit 自行管理的内部调度不复制实现。

## 可复现基准

Apple M1 Pro，重复存储相同的 1600×1000 PNG，预先写入原图与缩略图，3 轮、每轮 5 次操作：

```sh
go test ./internal/storage -run '^$' -bench BenchmarkImageStoreRepeatedPNG -benchmem -benchtime=5x -count=3
```

| | 修改前 | 修改后 |
| --- | --- | --- |
| 每次耗时 | 29.25–30.24ms | 78.2–84.8µs |
| 每次分配 | 约 17.64MB | 1,440–1,456B |
| 每次分配次数 | 72–73 | 10 |

这衡量的是缩略图缓存命中的重复采集路径；未证明首次解码、更大历史库、整应用 CPU 或总内存具有相同比例的改进。

文件历史行转换的缺失路径回退曾对每个缺失项重复拆分一次完整的 `file_types` 字符串。现在只在首次需要回退时解析一次。Apple M1 Pro、64 个缺失路径、2 秒基准、3 轮：

```sh
go test ./internal/app -run '^$' -bench '^BenchmarkDescribeFileEntriesMissing$' -benchmem -benchtime=2s -count=3
```

| | 修改前 | 修改后 |
| --- | --- | --- |
| 每次耗时 | 150.7–156.0µs | 95.5–101.8µs |
| 每次分配 | 102,784B | 30,080–30,144B |
| 每次分配次数 | 257 | 194 |

此基准只衡量 64 个路径均缺失且需使用文件类型提示的转换，不代表实际每页的平均收益。

托盘存储用量原先分别遍历数据库、资源、配置和整个数据根目录，因此这些子目录被重复枚举。现在由一次根目录遍历累加分项与总量。Apple M1 Pro、资源目录内 1,000 个 1KiB 文件、2 秒基准、3 轮：

```sh
go test ./internal/storage -run '^$' -bench '^BenchmarkMeasureUsage$' -benchmem -benchtime=2s -count=3
```

| | 修改前 | 修改后 |
| --- | --- | --- |
| 每次耗时 | 6.61–6.69ms | 3.30–3.42ms |
| 每次分配 | 1,519,476–1,519,478B | 762,605–762,613B |
| 每次分配次数 | 12,174 | 6,108 |

此基准反映资源目录文件较多时手动请求存储统计的路径，不代表启动时或日常剪贴板路径。

备份合并原先为每条历史记录单独执行一次存在性查询，再执行插入。现在在事务内复用预编译语句，由同一条 `INSERT ... SELECT ... WHERE NOT EXISTS` 语句检查 `(kind, content_hash)` 并插入。Apple M1 Pro、1,000 条文本记录、5 次操作、3 轮：

```sh
go test ./internal/database -run '^$' -bench '^BenchmarkMergeBackupItems$' -benchmem -benchtime=5x -count=3
```

| | 修改前 | 修改后 |
| --- | --- | --- |
| 每次耗时 | 97.1–99.7ms | 77.2–80.0ms |
| 每次分配 | 5,057,891–5,073,651B | 4,143,852–4,144,089B |
| 每次分配次数 | 108,165–108,196 | 87,962–87,963 |

合并语义保持不变：已有相同 kind/hash 的记录计入 `Skipped`，其余记录保留备份顺序插入。

## 验证

- `history_loading_test.go`：隐藏不查询、窗口信号驱动加载、取消旧请求、隐藏保留最新搜索、销毁取消、筛选消费 debounce、禁止混合分页、行 memo。
- `watcher_lifecycle_test.go`：暂停不再读取 changeCount、恢复继续采集、暂停时手动读取、取消后不读源。
- `tracking_test.go`：9 类控件各更新 100 次只保留一个匹配区域，并保留无关区域。
- `lifecycle_test.go`：关闭设置/面板后代表性原生子控件没有遗留创建引用；连续创建释放 100 个 cell 不遗留 Go layout。
- `clipboard_runtime_lifecycle_test.go`：操作类和返回值类的超时包装都服从 owner 取消。
- 图片测试：已有缩略图不重算、缺失时重建、首次无效数据仍拒绝；既有 Go / race / NSGo 检查覆盖相关模块。
- 真机开发包使用 `com.ayangweb.eco-paste.dev`；在独立 `ECOPASTE_HOME` 的 150 条临时夹具上验证首次加载、快速替换搜索最终结果、Space/Esc 预览、打开设置、数字控件 3→4→3，以及关闭后重新打开设置。

自动检查：`git diff --check`、`gofmt -l .`、`go vet ./...`、`go test ./...`、`go test -race ./...`、`nsgo check cmd/ecopaste`、`nsgo test cmd/ecopaste`、`make build-dev`。其中 `nsgo test` 没有独立应用测试用例（0 passed / 0 failed / 0 skipped），不能算作额外 UI 覆盖。

`internal/ui`、`internal/clipboard`、`internal/native/macos`、`internal/app` 另以 `-count=10` 连续通过。复核时清理了此前记录的 4 个原生包静态检查项：合并 hover transition 声明，并移除未使用的 associated-object key、搜索框 class 缓存和 settings reset 字段；这些字段均无运行时引用。

验证边界：自动键盘事件未能确认 Carbon 全局热键，自动 drag 未能确认真实的接受/取消拖放；未进行物理键鼠、目标应用实际粘贴、长时间 Instruments CPU / Allocations / 能耗剖析或完整发布验收。上述入口应做人工主路径回归，当前不宣称所有性能与稳定性风险已消除。

## 中断后的复核与补充（2026-11-21）

逐项核对未提交 diff、上述修复路径及回归测试，补齐两处遗漏：

- `Scope.Context()` 返回当前执行 owner 的上下文，并非固定返回接收者 Scope 的上下文。设置操作由 worker 调用时不能读取它，否则会访问图的可变状态，并可能绑定到临时 computation。现在 runtime 初始化时捕获上下文；设置、备份和托盘手动读取复用它。单实例信号与激活请求循环也在启动 goroutine 前捕获上下文。`TestSettingsWorkerUsesCapturedRuntimeContext` 验证设置 worker 无需访问图，并服从 runtime 取消；原有操作/返回值两类超时取消测试继续通过。
- 改为可见状态加载后，model 不可用的首次显示会提前返回，导致一直显示 loading。现在仍通过统一加载入口显示数据库不可用错误；`TestOpeningHistoryWithoutServiceShowsError` 覆盖此分支。

补充 `TestNativeDragEndCancelsFallback` 与 `TestPanelCancelsQueuedClickActions`，实际安排原生 delayed selector，验证原生拖拽结束、隐藏、禁用单击动作后延时任务立即释放其 table 引用；不将此测试等同于真实拖放成功。

本轮复核通过 `staticcheck ./...`，此前记录的 4 个原生包告警已清除。完整测试及打包结果以本次清理后的验证为准；`nsgo test` 没有独立应用测试用例，不能算作额外 UI 覆盖。

同一重复 PNG 基准复测为 77.3–82.8µs/op、1,424–1,456B/op、10 allocs/op。以新建的独立 `ECOPASTE_HOME` 和 `EcoPaste-2.0.0-macos_arm64/EcoPaste.app` 验证 150 条临时历史的冷启动加载，alpha 替换为 beta 后仅有 75 条匹配结果，Space/Esc 打开/关闭对应预览，数字控件 3→4→3，以及设置关闭后重开。只使用临时夹具，未操作正式数据；真实拖放、物理全局热键及目标应用粘贴仍保留上述验证边界。

## 全项目复查（2026-11-21）

从 `b555fe89` 开始复查当前 macOS 构建目标的采集、写回、历史查询与清理、备份、原生面板与偏好设置、应用编排、存储、日志、国际化、菜单、快捷键、粘贴注入、更新和构建配置。重新核对周期任务的启动和停止条件、原生状态更新的触发点、Go 静态检查和依赖清单。

| 模块 | 改动 | 提交 |
| --- | --- | --- |
| 剪贴板 | 生成 256 字符摘要时只扫描到截断点，保留多字节字符边界和无效 UTF-8 的原有处理。同次采集的来源过滤和内容转换共用一份设置，删除无调用方的条目构建入口 | `fb421137` |
| 备份 | 明文导入直接从 ZIP 文件读取索引及各条目，明文导出直接写入最终原子替换用的临时文件。加密导入在校验头部和密码后读取密文，并原地解密。ZIP、清单和加密容器格式保持一致 | `e8a2df12` |
| 数据库 | 去重查询只读 ID，保留原有的最新记录选择和使用次数更新规则。批量清理时只返回图片文件名，仍统计所有删除项 | `9a4e7092` |
| 偏好设置 | 页面搭建时记录高度，切换时直接使用。开关、下拉和数字控件跳过重复写入和布局，语言更新仍刷新本地化控件。删除未使用的菜单标题缓存和旧标签图标元数据 | `e2e65a9a` |
| 历史面板 | 结果计数和加载提示只更新页脚。筛选、查询和预览的空状态更新独立处理，避免重排表格。删除两条始终隐藏的分隔线和无调用方的重载命令 | `94ba2b76` |
| 存储 | 面板坐标不变时跳过原子写入。清理图片缓存时复用已经读到的分片目录信息，只尝试移除空目录 | `abd3db50` |
| 应用层 | 预览数据组装从历史模型主文件拆出，文件预览只生成一次元数据，通用字节数格式化放回存储编排文件 | `00be887f` |

在 Apple M1 Pro 上对比 3 轮微基准。耗时包含各自的操作范围，分配量为 `go test -benchmem` 记录的 Go 堆分配。

| 基准 | 修改前 | 修改后 |
| --- | --- | --- |
| `BenchmarkSummarizeLargeText`，768 KiB 多字节文本生成摘要 | 2.09–2.15 ms，约 1 MiB/次 | 1.28–1.29 µs，784 B/次 |
| `BenchmarkExtractPlainBackup`，含 32 MiB 资源的明文 ZIP 解包 | 32.6–42.5 ms，约 32 MiB/次 | 19.1–21.8 ms，约 170–180 KiB/次 |
| `BenchmarkUpsertRepeatedRichText`，重复写入 240 KiB 富文本 | 255–288 µs，约 259 KiB/次 | 127–133 µs，880 B/次 |

复现命令：

```sh
go test ./internal/clipboard -run '^$' -bench '^BenchmarkSummarizeLargeText$' -benchmem -benchtime=300ms -count=3
go test ./internal/backup -run '^$' -bench '^BenchmarkExtractPlainBackup$' -benchmem -benchtime=5x -count=3
go test ./internal/database -run '^$' -bench '^BenchmarkUpsertRepeatedRichText$' -benchmem -benchtime=300ms -count=3
```

去重试过合并为一条 `UPDATE … RETURNING`，同一富文本夹具上的耗时约为 333–341 µs。最终保留 ID 查询加更新的两步写法。加密备份保留整段认证的容器契约，因此密文读取仍需与备份大小成比例的内存。Go 依赖清单与 `go mod tidy -diff` 的输出一致。

验证通过 `git diff --check`、`gofmt`、`go vet`、`staticcheck`、`go test -count=1 ./...`、`go test -race -count=1 ./...`、`nsgo check` 和开发包构建。`nsgo test` 未发现独立用例。使用独立 `ECOPASTE_HOME` 的开发包验证设置七个分类、窗口自适应、数字设置保存及重开，以及历史面板首次加载、分类空状态和搜索从零条到一条的切换。预览数据、页脚错误态和备份往返由自动化测试覆盖。本轮未完成物理全局热键、实际拖放与跨应用粘贴的真机回归，也没有测量整应用长期 CPU 或能耗。

## 全项目复查补充（2026-11-29）

在上述复查后新增的来源应用设置、快捷键徽标、预览定位与设置控件路径上继续检查，并运行静态分析与生命周期相关测试。只修改能够由当前代码路径和自动化用例确认的重复工作或死代码：

| 模块 | 调整 | 提交 |
| --- | --- | --- |
| 设置列表 | 删除 `staticcheck` 报告且无调用方的 `reloadSettingsTableRows`；现有排序、选择和列表重排逻辑不变 | `d92c207e` |
| 预览 | HTML/RTF 富文本只解析一次，将同一 attributed string 用于高度测量与文本视图，并让 RTF 对象进入自动释放池；新增 HTML/RTF 预览集成测试 | `fad5b546` |
| 历史快捷键徽标 | Command 按住滚动时，仅在数字、徽标显隐或图标透明度变化时更新对应原生视图，避免重复触发重绘 | `3101af13` |

验证通过 `make verify`、`staticcheck ./...`、`go test -race -count=1 ./...`、`go mod verify`、`go mod tidy -diff`、NSGo v0.4.0 的 `check` 和开发构建。`nsgo test` 返回 0 个测试用例，不能作为额外 UI 覆盖；原生包测试覆盖 HTML/RTF 预览和快捷键徽标状态。执行检查时使用 `go run github.com/nsgo-dev/nsgo/cmd/nsgo@v0.4.0`，没有依赖本机较旧的全局 CLI。此次没有做物理键盘/鼠标、全局快捷键、跨应用粘贴或长期 Instruments 性能测量，仍按上文的真机验证边界跟踪。

## 分模块续查（2026-11-29）

### 剪贴板脱敏

`MaskSecret` 原先拆分全部行，再把每行完整转换为 rune 切片。现在逐行写入同一个 builder，每行只解码决定掩码长度所需的前 16 个字符和最后 4 个字符，按输出上限预分配。每行前后各 4 个字符、最多 8 个星号、空行、末尾换行及无效 UTF-8 替换规则保持不变。

Apple M1 Pro，`BenchmarkMaskSecret`，200ms × 3：

| 输入 | 修改前 | 修改后 |
| --- | --- | --- |
| `敏感text` 重复 128K 次的长行 | 2.03–2.11ms，约 3MiB，4 次分配 | 48.0–49.9µs，48B，1 次分配 |
| 4096 行、每行 24 个 ASCII 字符 | 565–566µs，245761B，8194 次分配 | 225–247µs，106496–106502B，1 次分配 |

新增中文、emoji、无效 UTF-8、长行、空行测试及与旧规则对比的 fuzz 测试。通过 `make verify`、`go build ./...`、全项目 race 检查、fuzz（最终版本 3s）、格式与 diff 检查。该变更不涉及原生视图；未进行跨应用粘贴或长期 CPU/能耗测量。上述基准只表示脱敏路径的局部收益。

### 数据库行扫描

`scanItemRow` 原先创建 20 列扫描参数后，再追加历史页需要的 2 列来源应用信息，导致每行参数切片扩容。改用 22 列固定数组，单项读取仍只扫描前 20 列，不改变 SQL、排序或数据契约。`BenchmarkPageTextItems`（80 条文本，300ms × 3）从 319–322µs、234665–234676B、3279 次分配降到 295–300µs、180904–180909B、3199 次分配，每页约减少 52.5KiB 和 80 次分配。

同时对比了哈希函数的字符串接口与现有字节接口：Go 1.27.4 已消除旧写法的大文本转换分配，成对基准吞吐接近，未保留这项收益不足的重构。通过 `make verify`、`go test -race ./...`、`go build ./...` 和 diff 检查；现有数据库/应用层测试覆盖完整单项、历史页、来源字段与备份扫描。

### 原生搜索高亮

原先每个候选位置都从头比较完整 token，命中时还逐个标记 token 内的字符；重复前缀和大量重叠命中会导致近似 `文本长度 × token 长度` 的主线程工作。改为 KMP 前缀复用，重叠命中只标记新覆盖的后缀；生成 UTF-16 范围时直接累计偏移，移除整段偏移数组。大小写规则仍使用 `unicode.ToLower`，保留多 token 合并、相邻/重叠命中、emoji 和无效 UTF-8 的原有处理。

Apple M1 Pro，`BenchmarkHighlightRanges`，200ms × 3：

| 输入 | 修改前 | 修改后 |
| --- | --- | --- |
| 240 字符普通摘要 | 2.36–2.38µs，4784B | 1.98–2.00µs，2736B |
| 32K 个 `a`，查询为 1024 个 `a` 加 `b` | 16.4–16.5ms，570112B | 238–241µs，309249–309250B |
| 32K 个 `a`，查询为 1024 个 `a`（重叠命中） | 27.7ms，约 569–570KB | 270–271µs，307216B |

新增长度变化的 Unicode 大小写映射、补充平面字符、重叠/空 token 回归用例，并与旧匹配规则进行 fuzz 对比（5s）。通过 `make verify`、全项目 race、NSGo v0.4.0 `check` / `test` 与开发包构建；`nsgo test` 仍为 0 个独立用例。原生测试实际检查 attributed string 的高亮属性。另用独立 `ECOPASTE_HOME` 与 3 条临时历史冷启动开发包，设置窗口可展示；自动快捷键未能确认历史面板的显示，因此本轮不宣称完成物理键盘、真实搜索输入与深浅色人工验收。临时开发进程已结束。

### 备份任务取消

备份入口已有 context，但目录遍历、ZIP 压缩/解包、资源复制与加密文件读写没有持续检查取消，退出或取消后仍可能处理整个文件。现在将同一上下文传入这些步骤，通过最多 32KiB 的读取片段检查取消，并在最终替换目标前再次检查。取消时沿用临时文件/目录清理，不改变 ZIP、加密容器或数据库格式。

新增复制途中取消、压缩途中取消、取消后不生成解包条目，以及已取消的导出/暂存/合并不改动目标的回归测试。通过 `make verify`、全项目 race、`go build ./...`、`staticcheck ./...`、`go mod tidy -diff`、`go mod verify` 和 diff 检查。此项改进限制取消后的无效工作，不作为吞吐优化；Argon2、AEAD 和正在执行的系统调用不能被中途打断，加密格式仍需整段认证及与文件大小成比例的内存。本轮没有操作真实用户备份。

### 预览模块边界与测试布局

将 HTML/RTF 解析、颜色适配和富文本规范化集中到 `preview_rich_text.go`，预览主文件从 618 行减至 438 行；将多个控件使用的 `NSRange` 移到公共 Objective-C 类型文件。只移动实现，保留既有解析、布局及展示行为。

macOS 15 CI 中原有预览测试的锚点断言通过，但弹窗与所选行的中心相差约 88pt，实际 frame 确认 AppKit 改为上下展示。进一步发现 `TestPanelPlacementStaysForEveryShow` 遗留的全局“居中”状态覆盖了夹具指定的位置，在 CI 的较小屏幕上没有足够的侧边空间。该测试现在恢复原有状态；预览夹具放在屏幕左侧，并断言实际窗口位置，防止同类泄漏再次被本机较大屏幕掩盖。保留原来的精确锚点和中心对齐断言；生产弹窗继续由 AppKit 选择有空间的边缘。

本地预览测试连续 3 轮、`make verify`、全项目 race、NSGo v0.4.0 `check` / `test` / 开发构建和 diff 检查通过；`nsgo test` 为 0 个独立用例。远端 CI 结果另行核对，不能用本机通过推断 macOS 15 通过。

### 设置采集顺序

保留此前工作区中的 `settings_bench_test.go`，将单一默认输入扩展为默认、空、自定义和重复/无效输入四种基准，并改用 `b.Loop`。这个文件只在显式运行基准时测量采集顺序规范化，不进入应用运行路径。

`NormalizeCaptureOrder` 只处理五个有效类型，使用短切片去重替代 map，复用同一份默认顺序。Apple M1 Pro，300ms × 3，默认顺序从 156.7–157.9ns 降至 75.6–76.8ns，自定义顺序从约 155ns 降至 76.6–77.3ns；256 项重复/无效输入从 1682–1696ns 降至 987–988ns。空输入从约 40ns 变为约 44ns，所有情况仍为 80B、1 次分配；此项只说明局部函数收益。

补齐部分顺序、重复/无效项、缺失默认项补全、幂等性以及结果不共享输入数组的回归测试。通过 `make verify`、`go build ./...` 和 diff 检查；既有剪贴板采集顺序与应用设置测试继续通过。

### 覆盖导入编排

覆盖导入原先在托盘/文件打开回调中同步解包并验证数据库，大备份会阻塞后续界面事件。现在确认操作后启动后台任务，复用 runtime 所属的上下文和 10 分钟超时；完成验证与暂存后，回到图线程报告失败或请求重启。原子状态防止重复覆盖任务同时替换同一个 pending 目录，退出后不再展示结果或重启。选择文件、密码确认、导入格式及启动时应用备份的流程不变。

新增真实临时数据库和设置的导出/覆盖暂存集成测试，确认请求重启前已存在校验通过的 pending 数据库，并执行“暂存完成后退出”的回调，验证不会触发原生界面或重启。通过 `make verify`、全项目 race、NSGo v0.4.0 `check` / `test` / 开发构建和 diff 检查；`nsgo test` 仍无独立用例。没有对真实用户数据执行覆盖或应用重启验收。

预览测试隔离修复与整数坐标修正已在 macOS 15 远端 CI 的 `bcc52f69` 上通过：运行 `46273704258`、`46273709583` 均完成测试、NSGo 检查和开发包构建。

## 分模块续查（2026-11-30）

### 历史行测量

`historyRowHeight` 仅在有非空备注且启用悬停显示原文时测量两种内容并取最大值，普通文本、图片、文件和关闭悬停原文的备注不再重复测量。单次 cell 布局将整体高度、标题高度和预览高度一起计算并复用，避免居中和 label frame 各自调用 AppKit 测量换行；不增加跨布局缓存。

新增原生回归覆盖备注与原文的高低组合、图片和文件、空白备注、行数上限，以及标题/预览/图片/文件的实际控件 frame。Apple M1 Pro，`BenchmarkHistoryRowHeight/text` 的 Go 分配从约 12094B、505 次降至约 6291B、265 次；`BenchmarkLayoutHistoryRowText` 从约 14666B、626 次降至约 8862B、386 次。悬停备注仍保留两次测量，预热后约 9221B、387 次分配。启动和并行任务会影响 AppKit 基准耗时，此处只记录稳定的分配结果，不据此推算整应用 CPU 或能耗。

复现命令：

```sh
go test ./internal/native/macos -run '^$' -bench '^(BenchmarkHistoryRowHeight|BenchmarkLayoutHistoryRowText)$' -benchmem -benchtime=300ms -count=3
```

通过 `CGO_ENABLED=0 make verify`、全项目 race、NSGo v0.4.0 `check` / `test` 和开发包构建；`nsgo test` 仍为 0 个独立用例。高度与布局行为由真实 AppKit 回归测试验证，本轮未重跑物理键鼠、跨应用粘贴、多屏或长期 Instruments 测量。

### 图标存储

AppKit 已将来源应用和文件图标渲染为 128×128 PNG，`DownscalePNG` 仍对尺寸不变的图片执行 CatmullRom 重采样。现在目标尺寸等于原尺寸时只复制像素，需要缩小时继续使用原来的滤镜；仍转换为 RGBA 并重新编码为 8 位 PNG，不直接保存未经规范化的输入。

54 组夹具覆盖 RGBA、NRGBA、RGBA64、NRGBA64、Gray、Gray16、Alpha、Alpha16、Paletted，以及 1×1、3×2、64×47、128×128、129×80、256×128 尺寸和透明度边界，输出与原实现逐字节相同，内容寻址文件名保持不变。另覆盖空、损坏、截断输入和非正上限。Apple M1 Pro，300ms × 3，128×128 图标从约 1879971B、55 次分配降至约 1332993–1332999B、49 次分配，每次约减少 534KiB；64×47 约减少 106KiB 和 6 次分配；真正缩小的 256×128 路径分配保持不变。耗时波动较大，不记录为稳定的速度收益。

```sh
go test ./internal/storage -run '^TestDownscalePNG' -bench '^BenchmarkDownscalePNG$' -benchmem -benchtime=300ms -count=3
```

通过存储包完整测试、`CGO_ENABLED=0 make verify`、`CGO_ENABLED=0 go build ./...`、`staticcheck ./...` 和 diff 检查。此项只减少规范化时的临时缓冲，不修改原生图标获取、缓存或界面行为；未测量整应用长期内存或能耗。

### 来源应用列表

`appRegistry.List` 原先为每个必显应用先查询 bundle 路径，再判断已有记录是否已带图标；这类查询的结果会被丢弃。现在先复用 ID 索引检查图标，仅缺图标或新增应用沿用路径查询和回退流程，不增加缓存或改变持久化策略。

计数桩回归中，已有图标的历史/运行中应用及重复 ID 从 4 次路径查询降为 0 次；新增且成功获取图标的重复 ID 从 2 次降为 1 次。缺失图标、无法解析路径的重复 ID 仍走原有回退，应用名称、大小写无关排序、去重和数据库内容保持不变。本项只断言取消了无效原生调用，不将调用次数换算为界面耗时。

通过 `TestAppRegistry*`、`CGO_ENABLED=0 make verify`、`CGO_ENABLED=0 go build ./...`、应用包 race、`staticcheck ./...` 和 diff 检查。没有更改设置界面结构或应用处理规则，未操作真实应用配置。

### 历史列表选择刷新

选择回调原先为每个可见 cell 重建文字和搜索高亮，即使其选中状态没有变化。现在只刷新状态变化的 cell，仍遍历同一可见范围并保留原有 `select` 事件与预览处理；内容、查询、备注/原文和 cell 复用仍由 `fillHistoryRow` 无条件刷新，不增加内容缓存。外观变化回调显式按当前选中状态重建文字与高亮，避免固定 sRGB 高亮颜色依赖后续选择回调才能更新。

新增 `TestHistorySelectionOnlyUpdatesChangedCells`，在真实原生表格中切换选择并重复发送通知，验证未变行的 attributed-string 标记保留、旧/新选中行颜色与高亮正确、选中 ID 和事件序列不变。`TestHistoryRowRefillRefreshesUnchangedSelection` 覆盖 query reload、内容更新、备注/原文切换及 cell 复用；`TestHistoryRowAppearanceRefreshesHighlight` 在 cell 局部 Aqua / DarkAqua 往返并调用外观回调，验证选中和未选中状态的高亮前景/背景，不修改应用全局主题。基线标记和深色高亮断言均能暴露原有问题；修改后三项定向回归连续 5 轮通过。不将消除的富文本重建次数推算为整应用速度或能耗收益。

通过 `CGO_ENABLED=0 make verify`、`CGO_ENABLED=0 go build ./...`、`go test -race -count=1 ./...`、staticcheck v0.8.2、NSGo v0.4.0 `check` / `test` / 独立开发身份构建、`go mod tidy -diff`、`go mod verify` 和 diff 检查。`nsgo test` 仍为 0 个独立用例。原生测试实际操作了 AppKit 控件，但未替代物理键鼠、跨应用粘贴、多屏、完整主题切换流程或长期 Instruments 验收。

### 本轮其余排查与保留项

并行复核数据库/存储/备份、应用编排/剪贴板/设置/日志/更新/菜单/快捷键以及原生 UI 的重复计算、定时任务 owner、退出路径和模块边界。依赖清单与 tidy 输出一致，静态分析未发现需要清理的未使用代码；未发现超过 600 行且不属于纯数据等例外的生产 Go 文件。本轮不为形式拆分已清晰的模块，也不调整采样、清理和交互过渡的既有时序。

试验后未保留的改动包括：日志正则前置匹配会让含敏感信息的输入重复扫描，通用索引替换又会增加密集匹配时的分配；备份合并元数据语句预编译在本机夹具上更慢；图片摘要改用一次性哈希仅减少很小分配且无稳定耗时收益；资源流式导出会改变 ZIP 条目顺序。没有把这些局部或不确定收益带入生产实现。

前三个模块的 macOS 15 CI 均已通过：历史行测量 `46348059186` / `46348066134`，图标存储 `46348744765` / `46348750338`，来源应用列表 `46349410356` / `46349415256`；均执行格式、vet、Go 测试、NSGo 检查和开发包构建。

### 全文索引的元数据更新

`clipboard_items_au` 原先在每次 UPDATE 后删除并重建该行的 FTS5 trigram 索引，重复复制、收藏、置顶、分组和保存相同备注也会重新分词完整搜索文本。现在仅当 `rowid`、`search_text` 或 `note` 实际变化时同步索引，保留 NULL 与空字符串的区别，以及 `rowid` / `oid` / `_rowid_` 更新的原有行为。

UPDATE 触发器的唯一来源为 `internal/database/migrations/0002_baseline.sql` 基线迁移；打开数据库时不再比较或替换触发器定义，也不为旧开发库补建或更新 schema。`OpenSnapshot` 保持只读，不修改备份中的触发器。

Apple M1 Pro，真实文件数据库、256KiB 搜索文本，`BenchmarkMetadataUpdateLargeText`，300ms × 3：

| 操作 | 修改前 | 修改后 |
| --- | --- | --- |
| 重复采集 `Upsert` | 13.34–13.56ms | 0.839–1.123ms |
| 收藏切换 | 13.12–13.20ms | 0.769–0.945ms |
| 保存相同备注 | 13.20–13.27ms | 102.5–103.0µs |

Go 分配保持不变，收益来自跳过 SQLite 分词及 FTS 影子表写入，不推算整应用 CPU 或能耗。复现命令：

```sh
go test ./internal/database -run '^$' -bench '^BenchmarkMetadataUpdateLargeText$' -benchmem -benchtime=300ms -count=3
```

`search_update_test.go` 以 SQLite `total_changes()` 确认元数据和同值更新只写历史行，覆盖备注/搜索文本更新与清空、行号别名、FTS 与外部内容的完整性检查。通过 `CGO_ENABLED=0 make verify`、`CGO_ENABLED=0 go build ./...`、全项目 race 与 diff 检查。仅使用临时数据库，没有操作真实用户数据；本模块未做物理复制/粘贴或长期 Instruments 测量。

### 日志队列饱和

`asyncWriter.Write` 原先在尝试入队前复制完整记录；队列已满而丢弃 INFO / DEBUG 时，还将同一记录两次转换为字符串判断级别。现在利用既有生产者锁，在缓冲队列有空位时才复制，饱和分支直接用 `bytes.Contains` 判断 WARN / ERROR。成功入队后若无空间发送丢弃计数警告，也不再构造必丢的警告字符串，计数继续保留到后续入队或关闭时报告。

保留零容量通道原有的非阻塞 select、记录副本隔离、高级别同步脱敏回退和 Close 排空，不增加队列、worker 或调度协议。Apple M1 Pro，`BenchmarkAsyncWriter`，300ms × 3：

| 场景 | 修改前 Go 分配 | 修改后 Go 分配 |
| --- | --- | --- |
| 满队列，256 字符 INFO 消息 | 864B，3 次 | 0B，0 次 |
| 满队列，64KiB INFO 消息 | 221184B，3 次 | 0B，0 次 |
| 待重报警告，256 字符消息占满最后空位 | 592B，5 次 | 288B，1 次 |
| 待重报警告，64KiB 消息占满最后空位 | 74073–74074B，5 次 | 73728B，1 次 |

正常入队分配不变；256 字符消息约 69–71ns 变为 72–74ns，增加一次容量判断，大消息约 5.1–5.8µs，前后接近。此项减少拥塞期间的无效分配，不声称正常日志吞吐或整应用内存有相同比例的收益。

```sh
go test ./internal/logging -run '^$' -bench '^BenchmarkAsyncWriter$' -benchmem -benchtime=300ms -count=3
```

`async_writer_test.go` 覆盖队列副本、满队列丢弃、WARN / ERROR 同步脱敏、计数警告重报与无槽保留、零容量通道、关闭排空及重复关闭。定向测试 10 轮、日志包 race 3 轮、`CGO_ENABLED=0 make verify`、`CGO_ENABLED=0 go build ./...`、全项目 race 与 diff 检查通过；没有进行真实崩溃或长时间日志压力验收。

### 文件列表预览

文件预览原先为每一行创建样式字典和 attributed string，再逐段追加到结果。现在一次创建完整正文，共用正文和路径两组属性，逐行按 UTF-16 范围覆盖路径样式，避免每行重复创建 Objective-C 对象及 Go 桥接参数。保留换行的路径属性、正文内容、颜色与字体，以及原有 text storage 更新和滚动复位，不增加缓存。

Apple M1 Pro，`BenchmarkFilePreviewText` 测量实际 setter，包含 NSTextView storage 更新和滚动复位，300ms × 3：

| 输入 | 修改前 | 修改后 |
| --- | --- | --- |
| 1 个文件 | 72.8–86.2µs，11744B，565 次分配 | 62.9–63.2µs，8742B，417 次分配 |
| 64 个文件 | 2.620–2.646ms，820013–820072B，38744 次分配 | 237.6–238.5µs，31686–31687B，1299 次分配 |

```sh
go test ./internal/native/macos -run '^$' -bench '^BenchmarkFilePreviewText$' -benchmem -benchtime=300ms -count=3
```

12 组回归对照旧实现的完整富文本与逐 UTF-16 属性，覆盖空文本/空行、单/多文件、中文与 emoji、路径末尾换行、CRLF、NUL 和 Unicode 空白。真实 Panel 的 NSTextView 测试先确认滚离起点，再比较更新后的 selection 与滚动复位。定向测试 3 轮、预览包 race、`CGO_ENABLED=0 make verify`、全项目 race、NSGo v0.4.0 `check` / `test` / 独立开发包构建与 diff 检查通过；`nsgo test` 为 0 个独立用例。

另以独立 `ECOPASTE_HOME` 和 64 个临时文件冷启动开发包，确认两条夹具历史加载及中文/emoji 文件名展示。自动按键未能确认 Popover 的打开，因此不将该过程计为完整预览手工验收；预览样式和滚动由上述真实 AppKit 测试覆盖。临时开发进程已结束，未操作正式数据、跨应用粘贴或测量长期 CPU/能耗。

### 历史行高度缓存失效

完整替换列表时，原生表格原先只根据相同 ID 判断是否复用行高。同一条历史的备注变长或变短后，可能继续沿用旧高度；NSGo 会省略未变的 `display` 属性，不能依赖它稍后重算高度。现在仅在列表严格追加、已有 ID 前缀和宽度不变时复用，完整替换重新测量，保留加载下一页的复用和原有选择规则，不增加逐字段内容缓存。

`TestHistoryRowReplacementRemeasuresNote` 在真实 Panel 中单独更新 `rows`，覆盖相同 ID 的备注增长/缩短、悬停显示原文开/关，以及更短列表的更新边界，同时核对缓存高度、NSTableView 行槽高度和选择。旧代码的四个等长替换分支均失败：短→长保留 52pt / 行槽 58pt，但应为 84pt / 90pt；长→短则相反。严格追加、宽度变化、前缀变化和缓存数量不匹配继续由原有单测覆盖。

修复后 8 个原生回归分支及相关布局、选择、追加测试连续 3 轮通过，定向 race、`CGO_ENABLED=0 make verify`、全项目 race、staticcheck v0.8.2、NSGo v0.4.0 `check` / `test` / 独立开发构建和 diff 检查通过；`nsgo test` 为 0 个独立用例。此项修正缓存失效条件，不声称减少完整替换的测量开销，未重跑物理键鼠、多屏或用户真实历史的人工验收。

### 备份导出复制缓冲

`writePayload` 原先为数据库、每个资源及设置文件各分配一次 `io.Copy` 缓冲。现在一次导出创建一个 32KiB 缓冲，沿既有 `addFile` / `addDir` 调用传递并复用。仍通过 `contextReader` 在最多 32KiB 的读取片段间检查取消，保留 ZIP 条目顺序、压缩方法、mtime、过滤和错误路径；导入、解包和加密实现不变。

Apple M1 Pro，`BenchmarkWritePayloadResources`，每个资源 1KiB。预热压缩器后关闭 GC，以固定 10 次操作、3 轮对比分配，避免 ZIP 压缩器的池被 GC 清空而混入额外分配：

| 资源文件数 | 修改前 | 修改后 |
| --- | --- | --- |
| 1 个 | 约 109248B，101 次分配 | 约 43700B，99 次分配 |
| 128 个 | 约 4449434B，3168 次分配 | 约 222363B，3039 次分配 |

128 个资源每次减少 129 个复制缓冲，约 4.03MiB。默认 GC 的基准也确认分配下降，但耗时与压缩器缓存波动较大，不记录为稳定速度收益；基准只测 ZIP 写入，不含数据库快照与最终 fsync。

```sh
GOGC=off go test ./internal/backup -run '^$' -bench '^BenchmarkWritePayloadResources$' -benchmem -benchtime=10x -count=3
go test ./internal/backup -run '^$' -bench '^BenchmarkWritePayloadResources$' -benchmem -benchtime=300ms -count=3
```

`TestWritePayloadPreservesEntries` 验证数据库、按完整路径排序的嵌套资源、设置与 manifest 的顺序、临时文件过滤、mtime、空文件和跨 32KiB 内容，并逐条对照旧复制方式的 Deflate 字节。新测试在基线和修改后都通过；备份完整测试 3 轮、备份 race、`CGO_ENABLED=0 make verify`、`CGO_ENABLED=0 go build ./...`、全项目 race 和 diff 检查通过，既有压缩中取消和明文/加密往返测试继续通过。没有操作真实用户备份或更改数据契约。

备份提交 `d52d4276` 的 macOS 15 CI 运行 `46359068888` / `46359061786` 均通过，包含 Go 检查、NSGo 检查和开发包构建。

### 敏感内容检测的必要条件

`ContainsSecret` 原先对普通文本依次执行全部正则，长文本会重复扫描多次。现在给厂商 token、AWS ID、JWT 和带标签的凭据分别增加必要字符检查：`_` / `-`、区分大小写的 `AKIA` / `ASIA`、区分大小写的 `eyJ`、`:` / `=`。私钥规则仍直接匹配，五条正则文本、顺序、首尾空白处理和检测结果不变；不引入通用规则框架、缓存或新的凭据格式。

字符检查只使用正则必需的字面量，不折叠整个输入的大小写。厂商和标签规则的 Unicode 忽略大小写行为继续由正则处理，因此长 s、Kelvin 符号等不会因 ASCII 前缀检查而漏检。

Apple M1 Pro，`GOMAXPROCS=1`、300ms × 3，对照无前置检查的原实现：

| 输入 | 修改前 | 修改后 |
| --- | --- | --- |
| 204800B 普通英文文本 | 26.10–26.27ms | 240.0–240.4µs |
| 249856B 包含全部标记的非凭据文本 | 33.59–34.05ms | 33.75–33.96ms |
| 57B 包含全部标记的非凭据文本 | 8.489–8.507µs | 8.537–8.620µs |
| 20B 独立 AWS ID | 169.5–171.9ns | 190.3–190.8ns |

短凭据增加约 20ns 的字符检查；标记密集内容依然需要执行原正则，不声称这类输入有速度收益。该基准只衡量检测函数，不代表完整剪贴板采集或整应用 CPU/能耗。

```sh
GOMAXPROCS=1 go test ./internal/clipboard -run '^$' -bench '^BenchmarkContainsSecret$/(short|long|token)/(markers|prose|aws-akia)/' -benchmem -benchtime=300ms -count=3
go test ./internal/clipboard -run '^$' -fuzz '^FuzzContainsSecret$' -fuzztime=30s -parallel=4
```

`TestContainsSecretMatchesPatterns` 对照原正则循环，覆盖普通/中文/代码/标记密集长文本、11 类合成凭据独立及位于长文本首尾、大小写变体、Unicode 折叠、全角标点和损坏 UTF-8。`FuzzContainsSecret` 同时比较任意输入与随机位置插入合成凭据后的结果；30 秒运行 98496 次、发现 132 个新增覆盖输入，无差异。所有数据均为测试生成，失败消息不打印完整输入。

通过 `CGO_ENABLED=0 make verify`、`CGO_ENABLED=0 go build ./...`、全项目 race、staticcheck v0.8.2、`go mod tidy -diff`、`go mod verify` 和 diff 检查。NSGo v0.4.0 `check` / `test` / 独立开发身份构建通过，`nsgo test` 为 0 个独立用例。没有改变剪贴板采集时序或操作正式用户数据。

### 导航栏标签与布局测量

导航胶囊每次重绘原先翻译全部五个标签，再选出当前标签；现在只翻译当前标签。布局原先先测量五个标签判断间距，再测量同样的标签设置 frame；现在每个标签只测量一次，复用宽度决定间距及布局。删除四个不再需要的宽度/适配辅助函数，不增加跨布局缓存或改变共享 Transition。

Apple M1 Pro，`BenchmarkPanelNavLayout` / `BenchmarkPanelNavDraw`，300ms × 3：

| 场景 | 修改前 Go 分配 | 修改后 Go 分配 |
| --- | --- | --- |
| 中文布局 | 约 20630B，932 次 | 约 12064B，531 次 |
| 英文布局 | 约 20487B，927 次 | 约 11913B，526 次 |
| 中文 Hover 绘制 | 约 9614B，408 次 | 约 8702B，399 次 |
| 英文 Hover 绘制 | 约 9454B，403 次 | 约 8670B，398 次 |

耗时受并行负载影响较大，只记录稳定的分配下降，不换算为整应用 CPU 或能耗。

```sh
go test ./internal/native/macos -run '^$' -bench '^BenchmarkPanelNav(Layout|Draw)$' -benchmem -benchtime=300ms -count=3
```

`TestPanelNavLayoutMatchesReference` 在中→英→中切换下对照原布局公式，覆盖 320/420/600pt、收紧阈值及其两侧，另显式确认 420pt 下中英文的间距和新增按钮不被遮挡，并核对原生无障碍标签。`TestPanelNavDrawingMatchesReference` 用真实 NSImage 对照原绘制的 TIFF 字节，覆盖五个标签的 idle / hover / selected，共 45 组。定向 Go 与 race 各 3 轮、`CGO_ENABLED=0 make verify`、全项目 race、Go 构建、staticcheck、NSGo v0.4.0 `check` / `test` / 独立开发身份构建与 diff 检查通过；`nsgo test` 为 0 个独立用例。未重跑物理键鼠、多屏及完整主题切换的人工验收。

导航提交 `b7e4cd5f` 的 macOS 15 CI 运行 `46362327347` / `46362320720` 均通过，包含 Go 检查、NSGo 检查和开发包构建。

### 备份导入复制缓冲

解包和资源合并原先逐文件由 `io.Copy` 分配 32KiB 缓冲，现在各自复用单次任务的缓冲。目标文件实现了 `ReaderFrom`，仅调用 `io.CopyBuffer` 仍会绕过传入缓冲，因此使用只暴露 `io.Writer` 的窄包装；源端继续使用 `contextReader`，保留每个读取片段的取消检查。资源全部已存在时，合并路径不分配复制缓冲。ZIP 校验、过滤、创建权限、错误包装和原子替换顺序不变。

Apple M1 Pro，每个资源 1KiB，固定 10 次操作 × 3 轮；目录清理不计入基准：

| 场景 | 修改前 Go 分配 | 修改后 Go 分配 |
| --- | --- | --- |
| 解包 1 个文件 | 约 34760B，23 次 | 约 34776B，24 次 |
| 解包 128 个文件 | 约 4325360B，1928 次 | 约 165872B，1929 次 |
| 合并 128 个文件 | 约 4566752–4570800B，3993 次 | 约 411264–411293B，3994 次 |

128 文件的每条路径约减少 3.97MiB 临时分配；逐文件小包装替代大缓冲，分配次数并未减少，单文件解包增加约 16B 包装。合并包含逐文件 fsync，耗时受文件系统影响较大，不记录为稳定吞吐提升。

```sh
go test ./internal/backup -run '^$' -bench '^(BenchmarkExtractPayloadResources|BenchmarkMergeResources)$' -benchmem -benchtime=10x -count=3
```

新增回归覆盖 Store / Deflate、跨缓冲内容、空文件与嵌套目录、忽略条目、已有资源不覆盖、文件权限、CRC 错误、复制首缓冲后取消与临时文件清理。解包权限与相同创建模式的控制文件比较，另在 `umask 077` 下通过，避免把进程 umask 误判为行为变化。备份完整测试 3 轮、备份 race、`CGO_ENABLED=0 make verify`、Go 构建、全项目 race、staticcheck 与 diff 检查通过。未操作真实用户备份，不改变备份格式或导入功能状态。

备份导入提交 `98c6e912` 的 macOS 15 CI 运行 `46363399479` / `46363390840` 均通过，包含 Go 检查、NSGo 检查和开发包构建。

### 过期预览请求的取消

预览原先共用面板 owner 的上下文，仅用序号丢弃过期结果；快速切换或关闭后，旧请求仍继续工作。现在每次预览建立独立子上下文，新请求、关闭、隐藏和 Scope 清理均取消当前请求，worker 完成后释放该上下文。继续保留序号校验，避免不响应取消的模型或已经排队的旧回调覆盖当前结果；只有序号匹配的回调才能清空当前取消句柄。取消句柄由图线程维护，不新增锁、定时器或 worker。

隐藏面板还存在独立边界：尚未显示的 Popover 不会发出关闭通知，在不重置浏览状态的配置下（当时的 `ClearOnHide=false`）旧结果可能在隐藏后把预览重新设为 active。隐藏分支现在直接清理预览，不依赖原生关闭通知；正常的内容、导航和布局保持不变。

`history_preview_test.go` 的八个用例覆盖替换、关闭、隐藏、Scope 销毁、忽略取消的旧模型、旧回调不得解除新请求的取消，以及成功 worker 已执行 `defer cancel()` 后仍发布结果。基线实际复现了未取消和隐藏后迟到激活的问题；原有 Scope 销毁及序号保护的有效行为也保留回归。测试使用显式 post 队列在同一图线程驱动状态，不依赖睡眠推测返回顺序。

UI 完整测试与 UI race 各 3 轮、`CGO_ENABLED=0 make verify`、Go 构建、全项目 race、staticcheck、NSGo v0.4.0 `check` / `test` / 独立开发身份构建与 diff 检查通过；`nsgo test` 为 0 个独立用例。取消收益限于响应 context 的工作，不能中断已进入的同步文件元数据或原生图像调用；未测量整应用 CPU/能耗，也未重跑连续物理按键、多屏及跨应用粘贴验收。

### 文件条目类型提示的有界解析

`describeFileEntries` 已按展示上限读取文件元数据，但首次遇到缺失路径时仍会拆分完整 `file_types` 字符串。现在仅在路径列表被截断时使用 `strings.SplitN`，最多拆出可见条目数加一段；额外一段隔离未展示的尾串，避免最后一个可见的目录提示与尾串合并。未截断输入沿用原 `strings.Split`，保持普通场景的分配；所有文件均存在时仍不解析提示。真实文件元数据优先、原始索引、缺失文件标记与展示上限不变。

Apple M1 Pro，300ms × 3，1 万个类型提示：

| 场景 | 修改前 Go 分配 | 修改后 Go 分配 |
| --- | --- | --- |
| 缺失路径，仅展示 5 条 | 约 165920B，17 次 | 约 2176B，17 次 |
| 缺失路径，仅展示 64 条 | 约 190592B，194 次 | 约 27904B，194 次 |
| 已存在路径，仅展示 5 条 | 约 1840B，11 次 | 约 1840B，11 次 |
| 已存在路径，仅展示 64 条 | 约 23680B，129 次 | 约 23680B，129 次 |

另用原有 `BenchmarkDescribeFileEntriesMissing` 核对未截断的 64 条普通输入：前后均约 30208B、194 次分配。上述两条截断缺失路径分别减少约 160KiB / 159KiB 临时分配；文件系统耗时波动较大，不记录为稳定延迟或整应用 CPU/能耗收益。

```sh
CGO_ENABLED=0 go test ./internal/app -run '^TestDescribeFileEntries' -count=3
CGO_ENABLED=0 go test ./internal/app -run '^$' -bench '^BenchmarkDescribeFileEntries(Limited|Missing)$' -benchmem -benchtime=300ms -count=3
```

新增回归覆盖 1 / 5 / 64 条上限、可见范围末尾目录、nil / 空串 / 短提示 / 空段 / 非法 UTF-8、零或负上限、超大上限、空路径列表，以及真实文件与缺失条目混排时的元数据优先和原始索引。修改前后定向测试各 3 轮通过，`CGO_ENABLED=0 make verify`、`CGO_ENABLED=0 go build ./...`、全项目 race、staticcheck 与 diff 检查通过。未重跑物理键鼠、多屏及跨应用粘贴，文件展示功能与既有人工验收状态不变。

### 文件路径列表解码

`clipboard.DecodeFiles` 原先先拆分全部路径，再通过 `append` 建立第二份切片，多文件输入还会反复扩容。现在仅去掉首尾换行分隔符，在 `strings.Split` 的结果中原地压紧非空条目；普通输入直接复用拆分切片，存在内部空段时复制紧凑结果，避免保留废弃槽位。空内容仍返回 nil；路径顺序、重复路径、空白、回车及非法 UTF-8 字节保持原样。历史行、预览、写回与 Finder 操作继续共用该实现，没有引入另一套缓存或解析规则。

Apple M1 Pro，300ms × 3，文件路径解码的局部分配：

| 路径数 | 修改前 | 修改后 |
| --- | --- | --- |
| 1 | 32B，2 次 | 16B，1 次 |
| 3 | 112B，2 次 | 48B，1 次 |
| 100 | 6208B，7 次 | 1792B，1 次 |
| 1000 | 51520B，10 次 | 16384B，1 次 |

```sh
CGO_ENABLED=0 go test ./internal/clipboard -run '^TestDecodeFiles' -count=3
CGO_ENABLED=0 go test ./internal/clipboard -run '^$' -bench '^BenchmarkDecodeFiles$' -benchmem -benchtime=300ms -count=3
```

新增显式边界用例及 162 组与旧实现的对照，覆盖 nil 结果、空段、首尾分隔符、重复路径、Unicode、回车、空白与非法 UTF-8。全项目格式、vet、Go 测试、race、构建、staticcheck 与 diff 检查通过。这里只确认解码分配减少，不代表文件系统或整应用耗时；未重跑物理复制、Finder 拖放与跨应用粘贴，功能状态不变。

### 设置来源应用列表的相同值更新

`SettingsView.applyApps` 在判断来源应用是否相同时，原先已复制整份切片，导致无关设置更新也分配全部应用记录。现在有原生容器时先比较，只在数据变化后复制；尚未创建容器的路径仍保持原来的快照复制。更改模式与重建列表仍持有独立切片，原生回调不会修改传入数据。

真实 AppKit 容器的 `BenchmarkSettingsAppsUnchanged`，Apple M1 Pro，300ms × 3：1 / 128 / 512 条应用的每次更新原先分别分配 64 / 9472 / 32768B、均为 1 次，修改后均为 0B、0 次。这里只统计 `applyApps` 的相同值路径，不包含整个设置窗口的渲染或应用枚举，也未统计 Objective-C 分配。

```sh
CGO_ENABLED=0 go test ./internal/native/macos -run '^TestSettingsSourceApp' -count=3
CGO_ENABLED=0 go test ./internal/native/macos -run '^$' -bench '^BenchmarkSettingsAppsUnchanged$' -benchmem -benchtime=300ms -count=3
```

原生回归覆盖无关设置更新时行与下拉控件身份不变、无容器与有容器的输入隔离、原生模式回调、单行模式更新，以及应用增删/重排后的控件重建和映射清理。全项目 Go/race、格式、vet、staticcheck、NSGo v0.4.0 check/test 和独立开发包构建通过；`nsgo test` 未发现独立用例。没有修改布局、绘制与事件规则；未重跑物理键鼠、主题或多屏人工验收。

### 加密备份导出的整份缓冲

加密导出原先先用 `os.ReadFile` 读取完整 ZIP，再以 `aead.Seal(nil, ...)` 分配完整密文，峰值路径同时持有两份备份大小的缓冲。现在读取时为认证标签预留 16B，使用 `aead.Seal(payload[:0], ...)` 复用该缓冲。该 ZIP 位于导出私有临时目录，已写完并关闭，之后没有写入 owner，因此可以按文件最终尺寸精确分配；大小转换检查地址空间溢出，读取沿用 `contextReader` 的 32KiB 分片取消检查。短容量输入仍由 AEAD 自动分配，预先取消的调用在修改明文前返回。

容器标识、JSON 头、盐/nonce 生成、Argon2id 参数、XChaCha20-Poly1305 和导入代码均未变化。测试按返回的盐与 nonce 重新推导密钥，逐字节对照原先的独立缓冲 AEAD 结果，并验证空/小/跨缓冲/2MiB 输入、原地复用、容量不足回退、盐与 nonce 更新、篡改拒绝、文件错误和取消；原有明文/加密往返、错误密码与取消不覆盖目标测试继续通过。

Apple M1 Pro，整个 `writeEncrypted` 写入 `io.Discard`，合成临时文件，1 次 × 3 轮：

| ZIP 大小 | 修改前 Go 分配 | 修改后 Go 分配 | 每次减少 |
| --- | --- | --- | --- |
| 8MiB | 约 80.03MiB | 约 72.02MiB | 约 8.01MiB |
| 64MiB | 约 192.03MiB | 约 128.02MiB | 约 64.01MiB |

```sh
CGO_ENABLED=0 go test ./internal/backup -run '^Test(EncryptPayload|ReadPayloadForEncryption|EncryptedPayloadRejectsTampering)' -count=1
CGO_ENABLED=0 go test ./internal/backup -run '^$' -bench '^BenchmarkWriteEncrypted$' -benchmem -benchtime=1x -count=3
```

基准包含不变的 Argon2 内存成本，衡量每次累计 Go 分配，不是进程 RSS、稳定延迟或整应用内存。全项目 Go/race、格式、vet、构建、staticcheck 与 diff 检查通过；未操作真实用户数据或备份，格式与功能状态不变。

### 数据库连接的未使用接口

全仓库调用复核确认 `DB.Path()` 没有调用方，保存的路径字段也只服务于该访问器；`DB.SQL()` 仅被同包合并测试调用，分组与来源应用仓储本身已在数据库包内。删除路径字段和两个访问器，同包测试直接使用私有连接，与其他仓储测试一致。数据库路径仍在打开时用于连接串，schema、SQL、连接数量、备份与取消规则均未改变；不为这项接口收紧声称可测的整应用性能收益。

全项目格式、vet、Go 测试、构建、staticcheck、数据库包 race 和 diff 检查通过。现有主库、只读快照、合并与备份测试继续覆盖实际调用方，没有为低风险删除新增仅复述实现的测试；未操作真实用户数据库。

### 设置下拉控件的同帧文字测量

折叠状态的下拉控件原先在每次绘制中重复读取标题、创建 NSString，并分别测量宽度和高度。现在同次绘制复用标题、NSString、属性字典与一次文字尺寸测量，绘制前补入原有颜色和段落属性。宽度仍包含原来的 0.5pt 补偿，最小/最大宽度、±0.5pt 调整阈值、右边缘锚定、24pt 高度、原生菜单与共享 Transition 均保持不变；没有增加跨帧缓存。

Apple M1 Pro，相同二进制对照冻结的原绘制函数，300ms × 3，中英文结果一致：原实现每次约 22340B、1062 次 Go 分配，现在约 19691B、940 次，每次减少约 2.6KiB、122 次。基准包含真实 NSImage 绘制上下文及逐轮 autorelease pool，不统计 Objective-C 分配；并行负载下耗时波动明显，不推断整应用延迟或能耗。

```sh
CGO_ENABLED=0 go test ./internal/native/macos -run '^TestSettingsPopup(Drawing|Width)' -count=3
CGO_ENABLED=0 go test ./internal/native/macos -run '^$' -bench '^BenchmarkSettingsPopupDraw$' -benchmem -benchtime=300ms -count=3
```

原生图像回归对照 144 组语言切换、Unicode、空/长标题、局部外观和 hover 状态的 TIFF 字节与实际 frame，另有 7 组宽度阈值及右锚定边界。全项目格式、vet、Go/race、构建、staticcheck、NSGo v0.4.0 check/test 和独立开发包构建通过；`nsgo test` 为 0 个独立用例。

使用独立 bundle ID、临时 ECOPASTE_HOME 的开发实例，通过实际界面验证来源应用长/短模式选择、原生菜单展开与 Esc 取消、浅色→深色→跟随系统、英文→跟随系统，以及关闭后用全局快捷键重开设置；AX 值和截图确认控件文字、菜单和主题同步更新。结束后停止该实例并清理临时数据，没有操作正式用户目录。人工检查另发现既有英文导航标签 Appearance 在当前宽度换行，本模块没有调整导航布局；真实拖放、跨应用粘贴和多屏流程未重跑。

### 文件路径解码的空段容量回归

收尾复核发现，直接返回压紧后的拆分切片仍会保留原来的大数组，仅清空尾部引用不能释放槽位。两个有效路径间夹有 65536 个换行时，原优化会为两条结果保留 65537 个槽位。现在只在确实丢弃内部空行时复制紧凑结果，使原槽位数组可被回收；没有内部空行时继续返回拆分切片。路径字符串仍共享原始输入，与最初实现一致，不声称释放整份输入字符串。

新增 `TestDecodeFilesDiscardsEmptySlots` 对照两条路径内容，并为返回切片设置与有效路径数成比例的容量预算，覆盖 2 / 64 / 65536 个分隔符；修改前两种较大输入实际失败，修正后与原有边界/162 组对照各 3 轮通过。普通 1 / 3 / 100 / 1000 条路径的基准各 3 轮仍为 16 / 48 / 1792 / 16384B、均 1 次分配；内部空行路径接受一次小结果复制，以免长期保留大槽位数组。

全项目格式、vet、Go/race、构建、staticcheck 与 diff 检查通过，另经只读代码复核；未增加缓存、解析规则或不必要的测试抽象。真实文件复制、Finder 拖放及跨应用粘贴未重跑。

### 数据库内容哈希与可空字段扫描

内容哈希使用当前 BLAKE3 依赖的 `WriteString`，摘要与十六进制编码写入栈上固定数组，只为最终字符串分配内存。输入仍逐字节为 `<kind>:<content>`，没有修改去重规则。原实现的字符串转字节已被 Go 优化，本项不声称减少整份内容复制。

行扫描的 `sql.NullString` / `sql.NullInt64` 已因 `Scan` 持有地址；可空字段现在直接引用各自行扫描容器中的值，避免辅助函数再次按值复制并分配。容器随返回字段存活，每行相互独立；NULL 和列表省略规则不变。

Apple M1 Pro，300ms × 3：

| 场景 | 修改前 | 修改后 |
| --- | --- | --- |
| 内容哈希，0 / 32 / 1024B | 120B，3 次分配 | 64B，1 次分配 |
| 80 条文本分页 | 约 180904B，3199 次分配 | 约 161706B，2319 次分配 |
| 完整可空字段的预准备行扫描 | 3640B，116 次分配 | 3400B，105 次分配 |

分页每次约减少 18.75KiB、880 次分配；1MiB 内容哈希也仅需最终字符串的一次分配。并行负载下耗时波动明显，以上只衡量局部累计 Go 分配，不推断整应用 CPU、延迟或 RSS。

```sh
CGO_ENABLED=0 go test ./internal/database -count=3
CGO_ENABLED=0 go test ./internal/database -run '^$' -bench '^(BenchmarkHash|BenchmarkScanItemRow|BenchmarkPageTextItems)$' -benchmem -benchtime=300ms -count=3
```

哈希对照一次性 BLAKE3，覆盖全部业务种类、空/自定义种类、中文、NUL、非法 UTF-8、分块边界与大文本。真实数据库回归覆盖 NULL、完整字段、跨行指针隔离以及后续扫描不覆盖既有结果。全项目格式、vet、Go/race、构建、staticcheck 与 diff 检查通过，并经独立只读复核；未操作真实用户数据库，未重跑物理复制与跨应用粘贴，功能状态不变。

### 历史行隐藏图片的引用释放

历史 cell 从图片复用为文字、文件或备注时，原先只隐藏图片视图，仍由 `NSImageView.image` 持有旧图片；缩短或清空文件列表时，闲置的文件图标槽也保留旧图。现在隐藏时同步清空这些图片引用，活动图片、来源应用图标、快贴徽标与布局分支不变。备注揭示原文及 cell 再次显示图片时仍按原路径加载。另删除只赋值、没有读取的 `rowLayout.textMode` 字段，保留控制显隐的局部变量。

真实 PNG / AppKit 回归先在原实现复现 5 处失败，再验证图片→文字→图片→备注→揭示原文，以及两个文件图标→一个→清空→恢复；检查隐藏视图的图片指针为空、活动图片尺寸、文件名与布局分支。定向测试连续 3 轮通过，全项目格式、vet、Go/race、构建、staticcheck、NSGo v0.4.0 check/test 和独立开发包构建通过；`nsgo test` 为 0 个独立用例。

独立 bundle ID、临时 `ECOPASTE_HOME` 和 120 条合成记录的实际界面回归覆盖混合图片/文字/文件行、滚动至末页及追加分页、单条文本搜索和 Esc 隐藏，截图与无障碍树确认内容正常。结束后停止该实例，没有操作正式用户数据。备注揭示的资源恢复由上述原生自动化验证，未重跑物理悬停、跨应用粘贴、拖放或多屏验收；只确认隐藏视图不再持有图片，不保证 AppKit 立即释放全部底层解码缓存，也不推断整应用 RSS。

### 采集表示选择前的敏感扫描

`buildItem` 原先先对全部纯文本执行敏感检测，再选择文件、图片或文本表示。允许采集敏感内容时，文件和图片不会使用这个检测结果，超限文本也会直接丢弃。现在仅对最终选中且通过大小限制的文本检测一次；禁止采集敏感内容时，仍在表示选择、图片解码和资源写入前检查整个快照。HTML / RTF 仍按富文本本身限制大小，并用纯文本回退判断敏感标记；优先表示超限后仍直接返回，不向后回落。

Apple M1 Pro，5 次操作 × 3 轮，约 236KiB 的合成代码纯文本回退：文件路径从 20.8–21.1ms 降至 4.6–37.2µs；缩略图已命中的图片路径从 21.0–21.3ms 降至 15.0–32.9µs。超过 1MiB 限制的合成代码文本从 198–432ms 降至 0.44–1.66µs。结果只衡量无需检测的选择路径；并行负载下耗时存在波动，不推断首次图片解码、正常文本吞吐或整应用 CPU / 能耗。正常接受的文本和启用过滤的普通文本仍各检测一次。

```sh
CGO_ENABLED=0 go test ./internal/clipboard -run '^TestBuildItem' -count=3
CGO_ENABLED=0 go test ./internal/clipboard -run '^$' -bench '^BenchmarkBuildItemCaptureSelection$' -benchmem -benchtime=5x -count=3
```

35 个子场景先在原实现通过，再覆盖混合表示、自定义优先级、两种敏感策略、来源字段、敏感标记、拒绝时不写图片、禁采先于 PNG 错误，以及富文本大小与回退边界。定向测试与独立代码复核通过；全项目格式、vet、Go 测试、race、构建、staticcheck 和 diff 检查通过。没有修改 UI、数据契约或采集规则，未操作真实剪贴板与用户数据，物理复制与跨应用粘贴未重跑。

### 有效存储锚点的重复写入

`storage.Resolve` 原先每次解析默认数据目录都重新编码并原子替换 `storage.json`，即使其版本、环境和目标均有效。设置每次重新加载还会经 `canRestoreDataDir` 在图线程调用这条路径。现在有效的默认锚点与自定义锚点都直接复用，只有缺失或验证失败时才写回默认值；子目录仍逐项确保存在。`updatedAt` 继续用于锚点写入，没有新增缓存或修改文件格式。

Apple M1 Pro，已初始化目录、300ms × 3：默认目录解析从 7.73–10.79ms、约 8.1–8.5KiB / 73 次 Go 分配，降至 37.5–39.2µs、约 4.3KiB / 30 次。自定义目录对照的分配维持约 5.4KiB / 37 次，耗时前后分别为 54.9–57.0µs 和 58.4–59.7µs，视为本机波动；本项只确认默认路径消除了无效 fsync / rename，不推断整应用响应速度。

```sh
CGO_ENABLED=0 go test ./internal/storage -run '^TestResolve' -count=3
CGO_ENABLED=0 go test ./internal/storage -run '^$' -bench '^BenchmarkResolvePaths$' -benchmem -benchtime=300ms -count=3
```

回归先在原实现复现默认锚点的字节、文件身份、mtime 与 `updatedAt` 被改写，再验证 dev / prod 的有效默认和自定义锚点两次读取均不变，缺失的五个子目录仍重建。另覆盖缺失或损坏 manifest、错误版本 / 环境、空 / 丢失 / 非目录目标，以及缺失、损坏、外来或错误版本 identity，共 11 类回落修复。存储完整测试连续三轮及独立复核通过；全项目格式、vet、Go 测试、构建、staticcheck、存储与应用包 race 和 diff 检查通过。没有操作真实用户目录或更改功能验收状态。

### 日志脱敏的无命中分配（2026-12-07 复核）

复核此前留在工作区的日志优化：四条正则及执行顺序不变，仅在规则匹配时执行替换，避免无命中时重复构建字符串。没有自行解析凭据、放宽脱敏规则或增加依赖。采用这一权衡以减少不含凭据的常规日志分配；命中时需要额外匹配，并非所有输入都会更快。

Apple M1 Pro，同一二进制对照原实现，250ms × 3，中位数及分配范围：

| 合成输入 | 原实现 | 当前实现 |
| --- | --- | --- |
| 普通 JSON | 10.62µs，834–836B，12 次分配 | 9.92µs，约 1B，0 次分配 |
| 64KiB 普通文本 | 6.24ms，约 527–529KB，15–18 次分配 | 6.29ms，约 0.8–1.2KB，1 次分配 |
| 单个标签凭据 | 1.35µs，305–306B，13 次分配 | 1.85µs，96B，4 次分配 |
| 多次混合命中 | 42.10µs，约 5.8KB，31 次分配 | 47.61µs，约 5.8KB，31 次分配 |

64KiB 文本的耗时在本轮负载下波动，不能据此声称稳定加速；确定的收益是无命中路径减少字符串分配。标签和混合命中的耗时增加分别约 0.50µs、5.52µs，保留这一代价而不引入另一套正则替换实现。不推断整应用 CPU、RSS 或能耗收益。

```sh
CGO_ENABLED=0 go test ./internal/logging -run '^$' -bench '^BenchmarkRedact$' -benchmem -benchtime=250ms -count=3
CGO_ENABLED=0 go test ./internal/logging -run '^$' -fuzz '^FuzzRedactMatchesReference$' -fuzztime=5s
```

`redact_test.go` 保留原规则作为测试参照，覆盖四条规则、混合/重复命中、Unicode 大小写、无效 UTF-8、长文本及近似但不匹配的输入；5 秒 fuzz 完成 242888 次执行无差异。日志包常规及 race 测试通过，所有测试和基准均使用合成内容，没有读取实际日志或用户凭据。真实崩溃验收仍未完成。

提交前全部 Go 文件格式、diff、全项目 vet / Go 测试 / race / 构建、staticcheck 均通过；固定 v0.4.0 CLI 的 NSGo check/test 与独立开发身份构建通过。NSGo test 为 0 个独立用例，不计作额外 UI 覆盖。

### 预览会话结束后的资源释放（2026-12-07 复核）

复核此前留在工作区的预览资源清理：结束会话后清空 `NSImageView` 图片、图片尺寸、`NSTextView` 正文、标题和元数据，避免仍由 Panel 持有的内容视图继续保留上一份大图或长文本。可见 Popover 等待 `popoverDidClose` 再释放内容，保留原生关闭动画；从未显示或锚点已经离屏的预览没有新的关闭回调，结束时直接清理。原生自行关闭同样释放内容，程序关闭不重复发出 `hidePreview`。

离屏只是临时隐藏时，继续保留正在进行的预览会话和图片，滚回原行正常恢复；只有真正结束会话才清空。没有改变预览布局、窗口定位、数据加载或打开/关闭交互，没有引入缓存、计时器或依赖。

`preview_resources_test.go` 覆盖图片、纯文本、RTF、重复关闭、原生与程序关闭、关闭后重开、离屏恢复及离屏结束。补充两条真实运行循环回归：开启原生动画后等待 `NSPopoverDidCloseNotification`，验证自然关闭时清理；关闭后立即重新打开，再推进事件循环，确认新内容和会话不会被旧关闭过程清掉。两条新增用例重复 10 次、全部 `TestPreview*` 回归通过；手动调用 delegate 的边界测试仅验证回调职责，不计作实际动画完成。

本轮全部 Go 文件格式、diff、全项目 vet / Go 测试 / race / 构建、staticcheck，以及固定 v0.4.0 CLI 的 NSGo check/test 与独立开发身份构建通过；NSGo test 仍无独立场景。测试使用合成图片、文本与独立原生窗口，没有访问用户历史或剪贴板。本轮没有进行物理键鼠、真实窗口动画视觉、多屏或跨应用粘贴的人工验收，不改变既有功能验收状态，也不将释放视图引用等同于测得进程 RSS 下降。

### 文件面板定位与响应（2026-12-15）

原实现每次打开都新建并释放 `NSSavePanel` / `NSOpenPanel`，用 `makeKeyAndOrderFront:`、`setLevel(1000)` 和 `runModal` 以 app-modal 独立窗口展示。Apple M1 Pro、macOS 27.2 上实测，新建面板实例本身需要约 110–160ms，首次约 590–680ms，全部发生在主线程显示面板之前；`runModal` 期间主线程停在模态循环，设置页的目录和音效选择还在主线程直接调用。独立面板在 1728×1117 屏幕上出现在屏幕左下方的默认位置（实测 frame origin 218,162），与偏好设置窗口没有父子关系；旧实现每次 retain/release 配对，没有发现面板资源滞留，慢在重复初始化而不是未释放。

现在 `file_panels.go` 统一所有文件选择路径（备份导入导出、图片另存、数据目录、音效文件），各复用一个保存面板和打开面板，每次展示前重置标题、默认文件名、内容类型、标签、文件/目录选择标志和包处理方式，并在两种面板之间传递上次目录，保持新实例从用户默认值继承最近目录的行为。所有面板以 `beginSheetModalForWindow:completionHandler:` 附着到触发窗口：备份、数据目录和音效附着偏好设置窗口，图片另存附着剪贴板面板；没有可附着窗口时才激活 app 并用 `beginWithCompletionHandler:`。设置页原本在主线程的调用改为异步 completion，工作线程的备份与图片另存仍同步等待结果但不再阻塞主线程；完成回调先 `orderOut:` 再触发后续弹窗或面板复用，并用活动面板状态防止重入。扩展名过滤改用 `UTType` 与 `allowedContentTypes`，不再使用废弃的 `allowedFileTypes`。

同一台机器上的对照：复用的保存面板通过 `beginWithCompletionHandler:` 展示，调用后面板可见约 1.3–12.8ms（新建面板时需先等待上述创建耗时）；复用面板以 sheet 附着时，从调用到窗口附着约 270–300ms，属于系统 sheet 动画，期间不再有实例创建开销。sheet 实测以父窗口为中心（父窗口 480×452、origin 400,400，sheet 370×182、origin 455,535）。首次使用每个进程仍支付系统面板服务启动，无法由应用侧消除。

`file_panels_test.go` 覆盖保存/打开面板实例复用、连续切换文件过滤/目录选择/音效扩展名时的配置重置、标签清理、偏好设置与剪贴板面板的父窗口选择，以及主线程同步调用不会自锁；`settings_sounds_test.go` 覆盖异步音效选择完成前不发出变更，`settings_storage_test.go` 覆盖取消目录选择不发出变更。以上通过 `CGO_ENABLED=0 make verify`、`go test -race ./...`、`make check`（macos_arm64 与 macos_x64）、`nsgo test cmd/ecopaste`（0 个独立用例）与 `make build-dev`；sheet 附着、居中位置与二次复用另以临时 AppKit 夹具验证，未保留为自动化用例。未在真实偏好设置窗口中手动点击每个文件选择入口，也未测量长期内存，首次进程冷启动的面板服务耗时仍按系统行为保留。
