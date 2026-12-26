# 05 · 迁移风险登记

> 评级：影响 / 概率使用 高、中、低。`触发条件` 是必须停下来复盘的信号，不是普通待办。
> 本文只登记与本次迁移直接相关的风险；产品功能风险在 parity 清单中跟踪。

## 1. 最高优先级风险

| 排名 | 风险 | 为什么先处理 |
| --- | --- | --- |
| 1 | 数据契约被破坏 | 会直接丢用户历史，且不可逆 |
| 2 | NSGo API 漂移 | 可能导致整层 UI 返工 |
| 3 | AppKit 主线程/内存错误 | 表现为随机崩溃，最难排查 |
| 4 | 剪贴板回环/粘贴时序 | 直接破坏主路径可信度 |
| 5 | 备份与更新链路失效 | 用户无法恢复或升级 |

## 2. 风险登记表

| ID | 类别 | 风险 | 影响 | 概率 | 缓解措施 | 触发条件 |
| --- | --- | --- | --- | --- | --- | --- |
| R-01 | 框架 | NSGo 0.x API 仍可能变动（已发布 v0.1.0–v0.7.0 稳定版本） | 高 | 中 | 固定稳定 tag；升级先评估官方新 API/特性；`internal/native` 与 `internal/ui` 做适配层；升级单独提交并跑完整矩阵 | NSGo 升级导致编译失败或行为变化 |
| R-02 | 框架 | NSGo 内部实现变更影响 `core.Native`、`desktop`、`Scope` | 高 | 高 | 业务层不直接依赖 NSGo 细节；adapter 收口；保留替换能力 | 需要改业务代码才能适配 NSGo 升级 |
| R-03 | 工具链 | NSGo 要求 Go 1.27.5+，本机/CI 版本不一致 | 中 | 中 | `go.mod` 固定最低版本；CI 固定 Go 版本；记录验证版本 | 本机能构建、CI 失败或反之 |
| R-04 | 原生桥 | `purego` + Objective-C runtime 调用复杂，签名/内存管理易错 | 高 | 高 | 每个桥接函数小步验证；统一封装；开启 race/崩溃日志；优先使用 NSGo 已有封装 | 随机 crash、selector 不存在、对象提前释放 |
| R-05 | 线程 | 从后台 goroutine 直接操作 AppKit | 高 | 高 | 所有 UI 操作 dispatch 到 main queue；托盘菜单回调统一走 `onMain`；DB/剪贴板回调只发消息 | 非主线程断言、界面卡死、崩溃 |
| R-06 | 线程 | SQLite 写入阻塞主线程 | 中 | 中 | 单写 worker + WAL；读写分离；批量事务 | 搜索/滚动时卡顿 |
| R-07 | 数据 | 非当前版本数据库被当作新库写入，或 1.x 导入失败丢失历史 | 高 | 中 | 只识别 `user_version=0` + `clipboard_items.platform` 的 1.x 库；先复制 `db` 到 `state/legacy-backup`，导入全新 v2 库并校验计数，再原子改名切换；失败保留 `db-original`/`db-failed` 并以空 v2 库启动；其他未知版本仍拒绝 | 旧数据被覆盖或启动被阻断 |
| R-07a | 数据 | 1.x 应用与新应用同时运行，迁移读取到活动 WAL 的不一致快照 | 中 | 低 | 新应用单实例锁；发布流程要求旧进程退出后再启动；迁移先复制 `db` 目录并只读导入，失败保留原库 | 旧应用未退出时启动 2.0 |
| R-08 | 数据 | schema/列顺序/类型漂移 | 高 | 中 | 用 2.0.0 夹具测试；SELECT/INSERT 显式列名 | 查询失败、字段错位 |
| R-09 | 数据 | `updated_at` 被错误刷新 | 高 | 高 | 仓储层区分“内容复用”和“元数据更新”；测试逐项断言 | 收藏/备注后排序变化 |
| R-10 | 数据 | `content_hash` 算法或输入拼接不一致 | 高 | 中 | 固定样本与去重回归 | 重复内容新增记录或错误合并 |
| R-11 | 数据 | 图片文件名/分片路径不一致 | 中 | 中 | 验证入库、文件写入、备份恢复后可定位图片 | 图片无法显示 |
| R-12 | 搜索 | FTS5 trigram 对 1–2 字符无效 | 中 | 高 | 保留 `LIKE` 兜底；中文按字符计数 | 短关键词搜索为空 |
| R-13 | 搜索 | FTS 查询语法/转义不一致 | 中 | 高 | 统一 query builder；特殊字符测试集 | 引号/星号/括号导致报错 |
| R-14 | 搜索/依赖 | SQLite 依赖升级影响查询行为，libc 生成代码存在精确版本约束 | 中 | 中 | 固定版本；验证查询、触发器、扫描与锁文件。2026-12-07 为保留 macOS Xfsctl 修复使用 libc v1.83.0（2026-12-12 已随依赖升级至 v1.83.2），仍偏离 SQLite v1.64.0 要求的 v1.80.1；源码、全量/race 与上游 Fsctl 测试通过，真实网络卷待验收，依据见 07 升级记录 | 查询/锁回归，或后续 SQLite/libc 修改生成 ABI 或固定值 |
| R-15 | 剪贴板 | NSGo 内置剪贴板不支持 HTML/RTF/文件写入/监听 | 高 | 高 | 自建 `NSPasteboard` 服务；不依赖 `Scope` 基础能力 | 富文本粘贴丢失格式 |
| R-16 | 剪贴板 | 多格式写入被拆成多次 clear/write | 高 | 中 | 单个 `NSPasteboardItem` 一次写多表示 | 目标 App 只拿到纯文本 |
| R-17 | 剪贴板 | changeCount 轮询漏采/重采 | 高 | 中 | 120ms 轮询；记录 last changeCount；入库前去重 | 快速连续复制丢内容 |
| R-18 | 剪贴板 | 回环抑制失效导致自增记录 | 高 | 高 | 写回前登记记录内容及 plain/HTML/RTF 等所有实际表示 hash；TTL 2 秒；粘贴与复制共用 guard | 点击粘贴/复制后列表多一条 |
| R-19 | 剪贴板 | 来源应用抓取过晚 | 中 | 高 | 监听回调同步抓 frontmost app，再异步入库 | 来源显示为 EcoPaste/错误 App |
| R-20 | 剪贴板 | 图片解码/重编码改变像素或体积 | 中 | 中 | PNG 直通优先；非 PNG 明确转换规则；记录尺寸/字节 | 图片模糊、体积异常 |
| R-21 | 权限 | 辅助功能权限缺失导致粘贴失败 | 高 | 高 | 复用 NSGo 无提示检测/设置跳转/原生引导与完整状态；焦点、设置、唤醒时合并刷新，粘贴写回及发送事件前即时 AX 检查；被动刷新不重置/请求；按用户要求每次前往授权先重置当前应用对应权限，成功才打开设置/引导，不发起系统请求弹框 | 点击粘贴无反应 |
| R-22 | 权限 | 完全磁盘访问缺失导致受保护路径读取失败 | 中 | 中 | 复用 NSGo 文件能力探测，明确其非权威 TCC 查询；保留 unknown/unavailable，文件单图片在未允许时保守降级普通文件行/文本预览，沿用 Toast 并进入官方引导；实际文件失败不得反向制造授权，真实授予/撤销待验 | 文件图标空白、读取失败 |
| R-23 | 时序 | 面板未让出 key 就发 ⌘V | 高 | 高 | hide/resign key 后延迟约 50ms；固定窗口粘贴后 restore key | 粘贴到错误 App 或无响应 |
| R-24 | 时序 | 失焦隐藏与编辑/菜单/文件面板冲突 | 中 | 高 | 已为系统保存面板接入原生隐藏暂停；继续统一“交互锁”，覆盖编辑、菜单、拖拽、固定窗口 | 备注编辑到一半窗口消失 |
| R-25 | UI | `NSTableView` 数据源/复用实现错误 | 高 | 中 | 小数据先行；固定行高/自适应行高分别验证；Instruments 检查 | 滚动错行、崩溃、内存涨 |
| R-26 | UI | 10k 条列表/缩略图导致卡顿 | 中 | 高 | 原生虚拟化；选择态仅刷新可视行（`rowsInRect:`）；追加分页复用已测量行高并用 `insertRowsAtIndexes` 增量插入（不整表 reload）；缩略图懒加载；图片缓存上限；分页 | 首屏 >300ms 或滚动掉帧 |
| R-27 | UI | 预览面板抢焦点或越界 | 中 | 中 | 非激活 panel；多屏坐标换算；边缘翻转 | 预览打开后无法继续输入 |
| R-28 | 拖拽 | 拖拽写入时机与多格式契约错误 | 中 | 中 | 2026-12-15 已定位并修复：① 图片只写 `public.png`，以文件 URL 解析落点的目标（Finder、聊天类应用、部分编辑器）拿不到内容；改为图片 item 同时提供 PNG 与暂存文件的 `public.file-url`，TIFF 由系统写入时派生。② 多文件依赖 `draggingSession:willBeginAtPoint:` 里二次改写拖拽剪贴板，中间态脆弱且与目标读取时序竞争；改为 `tableView:writeRowsWithIndexes:toPasteboard:` 在会话开始前一次写完所有 item。③ 文本条目整条为链接时补 `public.url`，让浏览器与支持 URL 的目标走链接落点。数据契约由 pasteboard 级测试锁定（`TestDrag*`），暂存文件落 `os.TempDir()/EcoPaste/drag` 并在每次拖拽前清理超 1 小时的文件；真机跨应用拖放仍需回归。`writeRowsWithIndexes:toPasteboard:` 在 SDK 头自 10.15 标记废弃，但当前 macOS 实测仍由 `NSTableView` 调用并正常起拖；若未来失效，退化路径是自建 `NSDraggingSource` 调 `beginDraggingSessionWithItems:event:source:`（旧 Tauri 实现同路径） | 拖到 Finder/浏览器失败、图片拖出无反应 |
| R-29 | 图标 | `NSWorkspace` 图标提取慢或返回多表示 | 中 | 中 | 应用与文件图标均仅在首次提取，统一降采样到 128px 8-bit PNG，按文件类型/内容去重，启动与手动清理无引用文件 | 首次复制新来源应用或新扩展名文件时卡顿，或图标目录异常增长 |
| R-30 | 富文本 | HTML 导入触发远程资源加载或样式污染 | 中 | 中 | 不自动加载远程资源；限制 baseURL；只做展示/写回，不执行脚本 | 预览时发起网络请求 |
| R-31 | 备份 | 加密和解密使用的参数不一致 | 高 | 中 | 参数按格式固定；加密备份往返测试 | 当前加密备份无法导入 |
| R-32 | 备份 | 不支持的容器或数据库版本进入恢复流程 | 高 | 中 | 先检查格式，再只读检查数据库版本 | 现有数据被不支持的备份替换 |
| R-33 | 备份 | 大备份整包进内存导致 OOM | 中 | 中 | 流式 zip/加密；限制并发；进度回调 | 数 GB 资源导入崩溃 |
| R-34 | 备份 | merge 导入覆盖收藏/置顶/敏感标记 | 高 | 中 | 复用既定 merge 规则；字段级测试；先备份 | 导入后元数据丢失 |
| R-35 | 更新 | `nsgo-update.yaml` 或 legacy appcast 配置不正确，发布资产遗漏清单/说明 | 高 | 中 | v0.7.0 保留 `legacy_appcasts: true`；CI 校验 `SUPublicEDKey`、清单与 appcast 并运行 `nsgo publish preflight updates`；发布前用测试源验证检查、下载与安装 | 新版本检测不到、旧版 Sparkle 无法升级或安装失败 |
| R-36 | 更新 | 更新签名密钥/公钥配置错误或提前轮换 | 高 | 中 | `updates.key` 与 `NSGO_UPDATES_KEY` 保持 Ed25519 原值，不在依赖升级中生成/替换；v2.0.0 Sparkle 用户迁移完成前不关 legacy appcasts；轮换按 25 的过渡版本与双签流程 | 清单或 appcast 签名校验失败、历史版本无法升级 |
| R-37 | 发布 | Developer ID/公证/权限描述缺失 | 高 | 中 | 提前在测试机跑签名+公证；旧流水线仅在历史分支作参考 | Gatekeeper 拦截、TCC 弹窗异常 |
| R-38 | 发布 | Bundle ID 与旧版冲突导致数据串用 | 高 | 中 | 正式版同 ID；开发版独立 ID；启动校验数据根；`make dev`/`make build-dev` 已使用 `com.ayangweb.eco-paste.dev`，开发构建误用正式 ID 时退出；开发 bundle ID 优先映射 `dev` 数据根，`ECOPASTE_MODE=prod` 不能覆盖；曾因 `nsgo build` 无 `nsgodev` tag 误用正式数据根，已修复并用 `lsof` 验证；正式包登录项与升级路径待签名环境验收 | 开发版写进正式数据或改写正式 App 的登录项 |
| R-39 | 基线 | 旧工程归档后与迁移文档/夹具漂移 | 中 | 高 | 旧源码统一查阅 [pre-refactor-tauri-v2](https://github.com/ayangweb/EcoPaste/tree/pre-refactor-tauri-v2)；2026-11-29 确认该分支指向 `5139d30b0f4c1309356a9b308c05092f1038bc9b`；数据夹具独立保存 | 归档找不到或与文档不一致 |
| R-40 | 安全 | 日志记录完整剪贴板内容/密钥 | 高 | 中 | 统一脱敏 logger；禁止 debug 打印 content；日志审查 | 日志出现 token/私钥 |
| R-41 | 安全 | 备份密码/密钥进入仓库或 CI 日志 | 高 | 中 | 不提交样本密码；CI secret 注入；日志 mask | 仓库/日志出现密码 |
| R-42 | 窗口 | NSGo 面板每次显示都会自行定位，重定位依赖 `NSWindowDidOrderOnScreenNotification` 的私有名称 `_NSWindowDidBecomeVisible` | 中 | 低 | `viewDidMoveToWindow` 兜底；升级 macOS/NSGo 后回归三种打开位置 | 面板打开位置不再生效或闪跳 |
| R-42 | 设置 | JSON patch 合并语义错误 | 中 | 高 | 验证对象深合并、数组替换、跨字段校验 | 保存后丢字段/数组被合并 |
| R-43 | 设置 | 2.0.0 后默认值变化影响已有配置 | 中 | 中 | 按实际影响评估向后兼容与变更说明 | 升级后行为突变 |
| R-45 | i18n | 托盘/菜单/命令文案遗漏 | 低 | 高 | 文案 key 清单；中英文逐项对比 | 切换语言后混排 |
| R-46 | 可访问性 | 自定义卡片/列表缺少 AX 信息 | 中 | 中 | 设置 label/role/help；VoiceOver 验收 | 读屏无法识别条目 |
| R-47 | 性能 | 启动时清理/图标扫描阻塞 | 中 | 中 | 清理和图标扫描放后台；首屏先可用；数据目录迁移单独提示 | 冷启动 >2s |
| R-48 | 存储 | 多实例同时访问同一数据目录 | 高 | 中 | 按数据根加实例锁；开发和正式环境隔离 | 出现 `database is locked` |
| R-49 | 许可 | 新依赖许可证/维护状态不合适 | 中 | 低 | 引入前评估 license、维护活跃度、跨平台；记录 ADR | 无法再分发或无人维护 |
| R-50 | 范围 | 提前做 Windows/Linux 抽象拖慢 macOS | 中 | 中 | 保持 macOS 基线不被改变；接口按现有需求最小化，Windows 适配按 [25-cross-platform-adaptation.md](./25-cross-platform-adaptation.md) 推进 | 出现无使用方的平台接口 |
| R-51 | 预览生命周期 | 动画关闭后立即重开，旧 `popoverDidClose` 清除新内容并发出 `hidePreview` | 中 | 中 | 2026-12-08：通过 `popoverWillClose` / `popoverDidClose` 仲裁关闭阶段，延后重开并合并为最新请求，期间再次关闭则取消重开；保留原生动画与离屏会话。回归与验证见 11 全项目优化记录；历史升级前 521fc86c / 076c7ba9 / e8fe4334 的 CI 失败保留为依据 | 运行循环或 CI 回归失败，或真实快速关闭/重开仍丢失内容 |
| R-52 | 退出生命周期 | 既有 OnQuit 同步等待 AppKit 主线程导致退出清理超时 | 中 | 中 | 2026-12-08：原生消息、权限观察与热键按原顺序移至 `nsgo.Run` 返回后的 main 清理；权限协调器仍由图 OnQuit / owner 取消。热键只在主线程内部持锁，最终 Close 阻止迟到 Set 恢复注册。合成回归、全项目 Go / race、静态检查及 NSGo 检查 / 开发构建通过；独立开发实例完成菜单退出、临时数据目录迁移后重启及再次退出，未记录 OnQuit 超时。详见 11 全项目优化记录；历史超时日志保留为依据，慢 IO 与完整人工验收仍按原清单跟踪 | 退出日志仍出现超时，或迟到请求恢复已关闭资源 |
| R-53 | 权限重置 | 重置目标过宽、失败后继续或旧任务晚完成影响新授权 | 中 | 高 | 仅允许 `Accessibility` / `SystemPolicyAllFiles`，使用当前 Bundle ID 并拒绝空白/非法身份；固定 `/usr/bin/tccutil`、10 秒与 context 取消、串行执行。每次前往授权重置已有授权是用户明确行为；失败停止，替换/退出取消旧任务且忽略晚回调。自动测试不改真实 TCC，开发版真机验证另记权限文档 | 影响其它应用权限、重置失败仍打开设置，或新授权被旧任务撤销 |
| R-54 | 更新 | NSGo v0.7.0 macOS 更新器只装入包下载用的 URLSession，不装读清单用的 imageload.HTTP | 高 | 中 | 已在 `internal/native/macos/updater_http.go` 用 NSURLSession 实现 `core.SetUpdaterHTTP` GET 契约，`main_darwin.go` 在 `nsgo.Run` 前调用 `update.ConfigureUpdaterHTTP()`；单测覆盖 200/302/404/取消，真实 GitHub 清单 302→302→200 验证通过；详见 25 文档 §8 | macOS 检查更新报 “updater: no HTTP client”；升级到含 `EnableUpdateHTTP` 的 NSGo 正式版（≥ v0.7.1）后删除临时传输并回归 |

## 3. 重点风险的处理方案

### 3.1 NSGo 版本固定

- `go.mod` 固定到已验证的正式稳定 tag，不使用 floating branch 或 `latest`。
- 升级 NSGo 时单独开 PR，且先按 `AGENTS.md` §4.1 阅读官方 CHANGELOG/API，评估新能力能否替代现有自研实现，必须通过：
  - `go test ./...`
  - `go test -race ./...`
  - `nsgo check`
  - 主面板/托盘/快捷键/粘贴人工回归
- 升级说明记录在 `docs/nsgo-migration/`，包括 API 变更和行为差异。

### 3.2 数据基线

- 数据测试使用临时目录和 2.0.0 夹具，不操作生产目录。
- 新库独立初始化，旧 schema 不作识别、迁移或清理；从 2.0.0 开始按影响评估后续版本的数据迁移与回滚。

### 3.3 剪贴板主路径

- 建立固定格式矩阵：text / html / rtf / png / jpeg / tiff / heic / files / 多格式并存 / 空内容 / 超大内容。
- 每次改动 `pasteboard`、`write`、`guard`、`keystroke` 都跑矩阵。
- 记录 macOS 版本与目标 App，因为不同 App 对 pasteboard 类型支持不同。

### 3.4 备份与更新

- 备份：验证 2.0.0 生成的明文与加密包能恢复，且不支持的格式在写入当前数据前被拒绝。
- 更新：测试 feed 独立于生产；验证 `nsgo-update.yaml` 清单签名、包摘要、macOS codesign/Team ID/bundle/build 校验及 v2.0.0 Sparkle 经 legacy appcast 的升级路径，再切 stable；密钥兼容结论见 [25-updater-signing-migration.md](./25-updater-signing-migration.md)。
- 发布：签名/公证在真实测试机验证，不以本地 `codesign -dv` 代替 Gatekeeper 验收。

## 4. 风险复盘节奏

| 时点 | 动作 |
| --- | --- |
| 每个 Phase 结束 | 更新本表状态，新增实际遇到的问题 |
| 每次数据层变更 | 复查 R-07 ~ R-14、R-31 ~ R-34 |
| 每次 UI/窗口变更 | 复查 R-05、R-23 ~ R-28 |
| 每次发布配置变更 | 复查 R-35 ~ R-39 |
| Cutover 前 | 全表逐项确认，未缓解项必须有明确接受人 |

## 5. 风险接受规则

- 高影响风险不允许“默认接受”，必须有缓解措施或明确延期理由。
- 接受风险时记录：接受人、接受范围、到期时间、回滚方案。
- 一旦触发条件出现，停止叠加新功能，先修复或回退。

## 6. 稳定性专项（2026-11）

针对置顶、搜索、点击条目、开关窗口等偶发闪退做的一次集中排查。R-04（purego/ObjC 内存）、R-05（后台 goroutine 操作 AppKit）与 R-25（NSTableView 复用）是实际命中的风险。

### 6.1 已确认的崩溃根因

| # | 现象 | 根因 | 归类 |
| --- | --- | --- | --- |
| 1 | 全局快捷键打开/隐藏面板时 `panic: core: the reactive graph belongs to another goroutine` | Carbon 热键回调在 AppKit 主线程直接调用 `Window.Show/Hide`（会 `Signal.Set`），不是 NSGo 反应式图的 goroutine；由 `Scope.Post` 投递即可（提交 `3602ef47`） | R-05 |
| 2 | 置顶、搜索、点击条目、开关面板等触发列表刷新时偶发 `SIGSEGV`，栈顶为 `setHistoryRowHovered.func1 ← transition.redrawView ← advanceTransitionFrames ← transitionTick` | 行悬停淡入淡出用 `rowHoverStates` 以 `objc.ID` 为键保存 `NSTableCellView` 裸指针。`reloadData`/`reloadDataForRowIndexes` 回收并释放 cell 后，共享 `NSTimer` 下一帧仍对已释放视图调用 `setNeedsDisplay:`，构成 use-after-free | R-04 / R-25 |
| 3 | macOS 13（含 13.7.6 Intel x86_64）点击菜单栏「设置」后整个进程退出，崩溃报告只有 `kind: "go"` header | 设置页卡片填充 `settingsCardFillColor()` 无条件发送 macOS 14 才新增的 `+[NSColor quaternarySystemFillColor]`，在 macOS 13 抛出 `NSInvalidArgumentException: unrecognized selector` 终止进程；经 SDK 可用性核对与模拟缺失 selector 实测确认调用链。修复为 `respondsToSelector:` 检测，macOS 14+ 保持原语义色，旧系统回退到按 `NSAppearance` 动态解析的黑/白 7/255 透明色 | R-04 / 平台版本兼容 |

### 6.2 排查中发现的潜在崩溃隐患（同类问题）

| # | 隐患 | 根因 | 处理 |
| --- | --- | --- | --- |
| 3 | 已打开设置窗口时，从面板齿轮切换设置标签 | 图 goroutine 直接调用 `NSTabView` 的 `selectTabViewItemWithIdentifier:` 操作 AppKit | `SelectSettingsTab` 切标签改走 `onMain`，并跳过已关闭的窗口 |
| 4 | 设置页开关托盘图标 | `tray.SetIcon` 在设置保存的后台 goroutine 直接追加 NSGo 树的 mount item，与引擎 goroutine 竞争 | `settingsWiring.setTrayIcon` 改用 `app.Post` 回到图 goroutine |
| 5 | 反复开关设置窗口 | `settingsCaptureByTable` 与 apps/actions 不同，`SettingsView.Close` 未清理，重开窗口可能命中已释放视图 | `SettingsView.Close` 一并删除 capture 表映射 |
| 6 | 拖拽结束后关闭面板 | `checkDragFinished:` 延时选择器只取消 `activatePendingClick:`，未取消自身，可能投递到已释放的 `NSTableView` | `endPanelDrag` 取消 `checkDragFinished:` |

### 6.3 修复要点

- `transition` 增加被重绘视图字段 `view`：动画期间由共享驱动 `retain`，settle/`stop`/`snap` 时 `release`；新增 `newViewTransition(view)` 统一构造，所有视图型过渡（行悬停、图标按钮、导航胶囊、设置下拉/步进、信息按钮、输入框 chrome）均绑定视图。这样即使表视图在动画中途回收 cell，对象也不会被释放，最坏只是短暂多持有约 120ms。
- 列表 `reloadData` 前（`setPanelRows`/`setPanelQuery`/`setPanelDisplay`/`reloadPanelTable`）先 `clearRowHoverStates()`，避免对即将销毁的 cell 继续做淡出。
- 其余为上面 6.2 的线程与生命周期修正。

### 6.4 验证

- 自动：`gofmt -l .`、`go vet ./...`、`go test ./...`、`go test -race ./...`、`nsgo check cmd/ecopaste` 全部通过。
- 新增回归测试（`internal/native/macos/transition_test.go`）：
  - `TestTransitionRetainsViewWhileAnimating`：动画期间驱动持有视图引用。
  - `TestAdvanceTransitionAfterOwnerRelease`：复现“列表先释放 cell、帧驱动再 tick”的崩溃序列，验证不再访问已释放视图且能收敛。
  - `TestClearRowHoverStatesReleasesViews`：刷新时清理悬停过渡并释放视图。
- 真机回归（人工，需覆盖高频/连续/快速切换）：置顶/取消置顶、长短词搜索、单击/双击/中键粘贴、收藏/删除/移动分组、反复开关面板、拖拽到 Finder、反复开关设置窗口并切换标签与托盘图标、深浅色。

### 6.5 性能与生命周期复核（2026-11-21）

- 发现并修正原生创建引用未释放及历史 cell 的 Go layout 映射滞留；9 类自定义控件不再随布局重复追加 tracking area。新增原生引用与映射生命周期测试；继续保留 §6.3 的动画 retain 保护。
- 历史查询增加取消上下文，隐藏不刷新，搜索切换取消旧查询；行展示计算由 NSGo Memo 管理。避免反复开关窗口、复制和快速搜索把无效 IO/转换排在有效请求之前。
- 首次显示的原生私有通知在回归中未可靠触发数据加载，因此用 NSGo 公开窗口可见信号驱动数据加载与取消；原生通知仅保留既有窗口视觉职责，窗口定位风险仍按 R-42 跟踪。
- §6.2 第 6 项的 `checkDragFinished:` 兜底保留：自动 drag 未能验证真实拖放，不在缺乏证据时删除既有保障。原生结束回调现在也经由 `endPanelDrag` 立即取消延迟任务，隐藏/关闭同步清理。
- 完整变更、保留定时器理由、基准、自动检查及未验证交互见 [08-performance-audit.md](./08-performance-audit.md)。
- 中断后复核进一步修正后台读取 `Scope.Context()` 的 owner/线程风险：runtime 在图上捕获上下文，后台设置、备份与手动采集不再访问 Scope 的当前 owner；信号循环同样在启动前捕获。另补回服务不可用时的面板错误状态，并以原生 delayed selector 引用测试确认拖拽结束与取消单击会释放排队任务。

### 6.6 输入框聚焦样式与真实焦点不同步（2026-11-22）

- 现象：编辑备注 Popover 打开时，输入框显示聚焦边框但没有插入光标（仍可输入），需手动点击后才出现光标；手动聚焦一次后，后续重开又恢复正常。
- 根因（实测结论）：
  1. `inputChrome` 的聚焦状态此前同时来自「编辑通知缓存」和「绘制时读取真实编辑器」两条路径，二者会漂移；绘制回落只强制点亮、不熄灭，上一次 Popover 会话遗留的焦点值会一直保留。
  2. 以代码方式让 `NSTextView` 成为 first responder 不会发送 `NSTextDidBeginEditingNotification`（swift 实测），所以备注文本域自动聚焦后没有通知把边框点亮。
  3. 首次打开时 `NSPopover` 在 `viewDidAppear` 阶段就把文本域设为 first responder，但此时窗口/文本布局尚未稳定，`NSTextInsertionIndicator` 的几何为零（`frame=(0,0,0,0)`）：窗口随后成为 key，`firstResponder == field` 成立，于是边框被点亮，但插入点尺寸为零所以看不到光标。`[textView.window makeFirstResponder:textView]` 对已是 first responder 的文本域是空操作，只有真正「resign 再 refocus」才能重建编辑会话并给出非零插入点几何（实测 refocus 后 `frame` 变为 `(44,0,0,14)`）。
  4. 首次唤起时应用从非激活转为激活，`panelWindowBecameKey` 会把 first responder 抢回搜索框/列表；Popover 窗口不发送 `NSWindowDidBecomeKey/ResignKey` 通知，边框不会被及时代谢，形成「亮边框无光标」。
- 处理：
  - `inputChrome.syncFocus`/`drawInputChrome` 以真实编辑器状态为唯一真源（key window + first responder + `currentEditor`），窗口 key 变化时重新推导；Popover 复用输入前 `resetFocus` 清陈旧值。无绑定字段的快捷键录入框保留手动焦点，仅在窗口失 key 时熄灭。
  - Popover 焦点改在 `popoverDidShow:`（动画结束、窗口 key）执行 `focusOnShow`：先 `makeKeyWindow`，若文本域已是 first responder 则先 `makeFirstResponder:nil` 再重新聚焦（并 `moveToEndOfDocument:`），确保重建编辑会话、插入点几何非零。不再在 `viewDidAppear` 提前聚焦（首次即在此阶段产生零几何）。每次打开用 `noteFocusDone`/`groupFocusDone` 守卫，只执行一次，不使用延时或轮询。
  - `panelWindowBecameKey` 在备注/分组/预览/快捷键 Popover 打开时不再抢 first responder，避免首次激活时把光标从 Popover 抢走。
- 验证：`gofmt`、`go vet ./...`、`go test ./...`、`go test -race ./internal/native/macos/`、`nsgo check cmd/ecopaste`、`nsgo build -id com.ayangweb.eco-paste.dev` 通过；swift 对照实验确认：`viewDidAppear` 阶段插入点几何为 0（无光标），`popoverDidShow` 后 resign+refocus 使其变为非零（有光标）。真机 Popover 首次打开光标显示待人工回归。

### 6.7 AppKit 文本对齐数值随 CPU 架构不同（2026-12-12）

- 现象：空状态在 Apple silicon 上图标、标题和副标题居中；同一宽度在 Intel Mac 上图标仍在中间，标题与副标题贴到面板右侧。
- 根因：AppKit 的 `NSTextAlignment` 不是跨架构固定数值。SDK 的 `TargetConditionals.h` 用 `TARGET_ABI_USES_IOS_VALUES` 按目标 CPU 切换：arm64 采用 UIKit 数值（Center=1、Right=2），x86_64 沿用旧 AppKit 数值（Right=1、Center=2）。原生桥原先直接传裸数字给 `setAlignment:`，于是 `1` 在 arm64 表示居中、在 x86_64 表示右对齐。
- 处理：新增 `text_alignment_arm64.go`、`text_alignment_amd64.go`，按 GOARCH 提供 `textAlignmentCenter` / `textAlignmentRight`；空状态标题与副标题改用居中常量，快捷键面板按键列和设置权限状态改用右对齐常量。`NSImageAlignment` 等其余枚举没有架构分支，不在此列。
- 测试：`TestTextAlignmentConstantsMatchAppKit` 把标签渲染成位图，用墨迹位置校验居中/右对齐的真实语义，两种架构会各自加载对应常量；`TestPanelLabelsUseNamedAlignment` 断言空状态与快捷键列使用预期常量。
- 验证：`gofmt -l`、`go vet ./...`、`go test ./...`、`GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build ./...`、`nsgo check -target macos_arm64,macos_x64 cmd/ecopaste`、`nsgo build cmd/ecopaste`（arm64 与 x64 均产出）通过；Intel 真机视觉未人工复验。

### 6.8 原生视觉夹具窗口与正式面板不一致（2026-12-13）

- 现象：`TestPreviewPosition*` 等视觉夹具用裸 `NSWindow` 直接承载 `Panel.view`，窗口保持 AppKit 默认的不透明白底；`stylePanelWindow` 只给内容视图加圆角，窗口仍绘制直角白底与直角阴影。正式面板由 `desktop.OpenPanel` 以透明无边框面板 + `WindowMaterialSidebar` 打开，再经 `stylePanelWindow` 圆角、裁剪与阴影，二者视觉不一致。
- 处理：`stylePanelWindow` 统一负责面板窗口的表面契约（`setOpaque:false`、clear 背景、`NSStatusWindowLevel`、16pt 内容圆角与裁剪、窗口阴影），可直接复用于任何承载面板的窗口。新增测试夹具 `newPanelCardFixtureWindow` / `newPanelFixtureWindow`，按 `panel_host.go` 的 `desktop.WindowMaterialSidebar`（`NSVisualEffectMaterial.sidebar`、behind-window、active）在圆角卡片下铺磨砂材质，并以非激活面板的 `orderFrontRegardless` 显示；`preview_position`、`table_selection_render`、`table_row_files_snapshot` 与 `TestNoticeSnapshots` 接入该夹具。纯测量（文本对齐、分类胶囊取色）和窗口行为（通知定时/键盘）夹具保持原窗口，避免改变测试语义。
- 测试：`TestPanelFixtureWindowMatchesProductChrome` 断言窗口非不透明、clear 背景、有阴影、level 25、无标题栏样式位、内容 layer 为 16pt 圆角并裁剪、首个子视图为 sidebar 材质，且生产导航胶囊随窗口显示。
- 验证：`gofmt -l`、`go vet ./...`、`go test ./internal/native/macos`、`go test ./...` 通过；本环境截图进程不进入用户 WindowServer，真实测试窗口的视觉效果仍待用户本地运行复核。
