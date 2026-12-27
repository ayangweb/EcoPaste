# 插件系统：架构、协议与分阶段实施

本文记录 EcoPaste 2.0 插件系统的调研结论、底层架构、通信协议、权限/配置/依赖模型与验证方式。插件系统按“先底层、再插件”的顺序推进：第一阶段（架构与核心实现）与第二阶段（自测）完成后，再依次接入微信输入法插件与图片 OCR 插件。

## 1. 调研与选型

在确定方案前对比了以下成熟项目的插件/扩展机制：

| 项目 | 关键设计 | 借鉴点 |
| --- | --- | --- |
| [VS Code](https://code.visualstudio.com/api) | 扩展宿主（Extension Host）独立进程；`contributes` 声明式贡献点；`engines.vscode` 兼容声明；`activationEvents` 按需激活 | 声明式 manifest、宿主与插件分离进程、版本兼容声明 |
| [Figma Plugins](https://www.figma.com/plugin-docs/) | `manifest.json` 的 `networkAccess.allowedDomains`（含原因说明）；插件运行在受限沙箱；API 版本号 | 显式权限声明与可审计理由、API 版本协商 |
| [HashiCorp go-plugin](https://github.com/hashicorp/go-plugin) | 子进程 + RPC/gRPC；握手 magic cookie、协议版本、TLS、日志重定向 | 子进程生命周期、握手校验、stdio 通信、日志隔离 |
| [Raycast Extensions](https://developers.raycast.com/) | `package.json` 声明 `commands`、`preferences`（配置 schema）、`platforms`；扩展间依赖 | 配置 schema 驱动 UI、命令声明、平台限定 |
| Chrome 扩展 | `permissions` 清单授权，安装/更新时提示新增权限 | 权限最小化、新增权限需重新确认 |
| [Obsidian](https://docs.obsidian.md/Plugins) | `manifest.json` 的 `minAppVersion`、版本与更新校验 | 最低宿主版本约束 |
| LSP / [MCP](https://modelcontextprotocol.io/) | JSON-RPC over stdio、能力协商 | 简单可靠的行分隔 JSON-RPC 通信、能力（capability）协商 |

结论：采用**进程外插件模型**——插件是独立可执行文件，宿主以子进程方式启动它，通过 **JSON-RPC 2.0 over stdio（NDJSON）** 通信。理由：

- 进程隔离天然满足“单个插件崩溃/卡死不影响主程序”，并可跨语言实现（插件不要求用 Go 编写）。
- stdio 通信在所有桌面平台行为一致，无需开放网络端口或处理防火墙；stderr 直接重定向到独立日志文件。
- Go 主程序保持 `CGO_ENABLED=0`，需要 cgo 或系统框架（如 macOS Vision）的插件各自独立构建；`wechat-ime` 使用本地纯 Go 补丁的 wx-ime-sdk 实现 secp128r1 身份与 ECDH，不再依赖 cgo/OpenSSL，三端共用同一纯 Go 实现（macOS 宿主插件构建仍因 `ocr` 原生 Vision 启用 cgo）。
- 相比 WASM/脚本嵌入，进程模型对依赖、语言、系统 API 的兼容面最广，架构复杂度可控。

## 2. 模块与边界

```text
pkg/pluginapi/         # 独立的插件 SDK 模块（github.com/ayangweb/EcoPaste/pkg/pluginapi）
plugins/<id>/          # 各插件独立模块与独立二进制
internal/plugin/       # 宿主侧插件运行时：发现、生命周期、RPC、权限、配置、依赖
internal/pluginservice/ # 跨平台插件服务：目录/安装/配置/命令/通知/写剪贴板/事件/OCR 索引
internal/app/          # macOS 宿主：经 pluginservice 接入剪贴板、通知、OCR 动作等
internal/desktopapp/   # Windows/Linux 宿主：经 pluginservice 接入剪贴板、通知、设置与 OCR
internal/desktopui/    # Windows/Linux 共享设置页：插件列表、详情、配置、命令与管理
```

- 插件 SDK 是独立 Go module，不依赖 EcoPaste 主模块；第三方插件可在自己的仓库引用。
- 插件相关逻辑全部收敛在 `internal/plugin`、`internal/pluginservice` 与 `plugins/*`，核心业务代码不感知具体插件（例如不出现 `if plugin == "wechat-ime"`）；平台宿主只提供剪贴板、通知、设置与目录注入。
- 宿主与插件之间只通过公开协议交互，插件 manifest 与二进制放在扫描根目录中。

## 3. 插件包与 Manifest

插件是包含 `plugin.json` 的目录：

```json
{
  "id": "acme.ocr",
  "name": "OCR",
  "version": "1.0.0",
  "apiVersion": "1",
  "minHostVersion": ">=2.0.0",
  "entry": { "darwin/arm64": "bin/ocr-darwin-arm64", "darwin": "bin/ocr-darwin", "default": "bin/ocr" },
  "permissions": ["clipboard.read"],
  "capabilities": ["ocr"],
  "dependencies": { "acme.base": "^1.0.0" },
  "conflicts": { "acme.legacy-ocr": "*" },
  "config": [ { "key": "endpoint", "type": "string", "title": "服务地址", "required": true } ],
  "commands": [ { "id": "recognize", "title": "识别", "inputs": [] } ],
  "author": "...", "license": "...", "homepage": "...", "description": "..."
}
```

- 必填字段：`id`（反向域名风格，`^[a-z0-9][a-z0-9._-]{1,63}$`）、`name`、`version`、`apiVersion`、`entry`。
- `entry` 支持字符串或按 `GOOS/GOARCH` → `GOOS` → `default` 的映射；路径必须为相对路径、正斜杠、不可越出插件目录。
- `apiVersion` 为插件协议主版本号（当前为 `1`）；`minHostVersion` 使用内建 semver 约束（支持 `*`、`>=`、`<=`、`>`、`<`、`=`、`^`、`~` 及 `||`，版本必须为三段式 `X.Y.Z` 且无 `v` 前缀）。
- 本地化文案 `LocalizedText` 支持纯字符串或按 locale 映射（如 `{"zh-CN": "...", "en-US": "..."}`），缺失时回退到 `zh-CN`/`en-US`/首项。

### 扫描根与发现规则

- 运行时支持 `bundled` 与 `user`（用户目录，位于数据根的 `plugins/`）两个扫描根；当前应用只注册 `user` 根，插件统一通过本地插件包安装进入用户目录，不再把插件二进制内置进应用资源。
- 无效 manifest（解析失败、校验失败、缺少当前平台入口、入口文件不存在）仍出现在 `List()` 中，状态为 `invalid`，附错误信息，不能启用。
- 扫描时跳过以 `.` 开头的隐藏目录。
- 发现阶段只读文件系统；状态、配置、KV 与日志分别存放在宿主注入的 `ConfigDir`/`StateDir`/`LogDir`，插件目录本身可只读。

## 4. 生命周期与隔离

状态机：`disabled → starting → running → stopping → disabled`，异常分支 `backoff`（崩溃重启退避）与 `failed`（超过重启上限或初始化失败）；加载期间不可用为 `invalid`。

1. **启动**：宿主创建 `initialize` 请求，携带 `protocolVersion`、`host{name,version,os,arch}`、`plugin{id,version,dir,dataDir,platform}`、已授权 `permissions`、解析后的 `config` 与 `locale`。插件必须返回兼容的 `protocolVersion`，否则宿主终止进程。
2. **健康检查**：运行期间按 `PingInterval` 发送 `plugin.ping`；超时按异常退出处理。
3. **崩溃恢复**：非主动退出的进程退出、初始化失败、健康检查失败都会按指数退避重启（`RestartBackoff` 起，最大 `MaxRestartBackoff`）；连续运行超过 `StableUptime` 后重启计数清零；累计超过 `MaxRestarts` 进入 `failed`，等待用户手动 `Restart`。
4. **关闭**：先发送 `plugin.shutdown` 请求（`ShutdownTimeout` 内等待），随后发送 `plugin.exit` 通知并关闭 stdin；超时后 Unix 上向整个进程组发送 SIGTERM，再超时 SIGKILL，其他平台使用 `Process.Kill`。插件派生的子进程随进程组一起回收。
5. **隔离**：每个插件实例有独立的 stdin/stdout/stderr 管道和日志文件（`<LogDir>/<id>.log`，自动滚动）；RPC 写入队列有界，慢插件会丢弃通知（如剪贴板事件）而不会阻塞宿主；宿主对插件调用设置 `CallTimeout`。

## 5. 通信协议

- 传输：NDJSON，每行一条 JSON-RPC 2.0 消息；单条消息上限 32 MiB（`MaxMessageBytes`）。stderr 仅作日志，不承载协议数据。
- 宿主 → 插件方法：
  - `plugin.initialize`（请求，必须首先完成）
  - `plugin.ping`（请求）
  - `plugin.shutdown`（请求）、`plugin.exit`（通知）
  - `plugin.command`（请求，执行 manifest 声明的命令，参数按 `inputs` schema 校验）
  - `ocr.recognize`（能力契约，见下）
  - `config.changed`（通知，配置更新后推送）
  - `clipboard.changed`（通知，仅在插件拥有 `clipboard.read` 时推送）
- 插件 → 宿主方法（宿主按权限校验）：
  - `host.clipboard.write`（`clipboard.write`）：写入文本/图片到剪贴板，返回 `itemId`；宿主写入标记来源为 `plugin:<id>`，避免插件捕获自己的回声。
  - `host.notify`（`notifications`）：显示通知（info/success/warning/error）。
  - `host.config.get`（无权限要求）：读取当前配置。
  - `host.storage.get` / `host.storage.set` / `host.storage.delete`（`storage`）：每插件独立 KV 存储。
- 错误码：标准 JSON-RPC 错误码外，定义 `-32001` 权限不足、`-32002` 不可用、`-32003` 冲突；SDK 提供 `NewError`/`Errorf`。
- 插件 SDK（`pkg/pluginapi`）：`NewServer(name, version, Handlers)` + `Run(ctx)`；`Handlers` 包含 `Initialize`、`Shutdown`、`Command`、`OCRRecognize`、`OnClipboardChanged`、`OnConfigChanged` 与 `Methods`（`map[string]Handler` 自定义方法表）。SDK 自动处理握手、权限前置检查、panic 恢复与并发请求。

### 能力扩展点

manifest 用 `capabilities` 声明扩展能力，宿主用 `Manager.HasCapability/ProviderID/CallCapability` 按能力名路由，不依赖具体插件 ID。当前定义 `ocr`：`ocr.recognize`，参数 `{imagePath, languages?}`，结果 `{text, blocks?, provider?}`。新增能力只需扩展协议与调用方，不需要修改插件运行时。

## 6. 权限与安全

- 权限清单：`clipboard.read`、`clipboard.write`、`storage`、`notifications`、`network`。`network` 为声明性权限（由插件实现/系统沙箱尊重，用于向用户明示）；其余由宿主在 RPC 入口强制校验，未授权返回 `-32001`。
- 授权在启用时冻结为快照并持久化到 `<ConfigDir>/state.json` 的 `grantedPermissions`；运行中 manifest 变更不影响当前进程。
- manifest 新增权限后，下次启动不会自动启用：状态置为 `failed` 并提示需要重新授权（错误包含 `requires approval` 与新增权限名）；用户再次 `SetEnabled(true)` 才更新授权并启动。
- 依赖插件被自动启用时，按同样规则授予其声明权限；若已启用依赖的授权不覆盖新 manifest，启用方会被拒绝（`needs approval`）。
- 配置中 `password` 类型字段持久化到权限 `0600` 的配置文件；日志不记录配置值、剪贴板内容或 RPC 参数。

## 7. 配置管理与持久化

- manifest `config` 字段声明配置 schema：`key`、`type`（`string`/`password`/`text`/`boolean`/`number`/`select`）、`title`、`description`、`placeholder`、`default`、`required`、`options`、`min`、`max`。UI 可按 schema 自动渲染设置表单（后续接入）。
- 宿主负责校验与默认值：缺 `required` 文本项时 `SetEnabled` 拒绝启用；数值检查 `min`/`max`。
- 配置存于 `<ConfigDir>/<id>.json`（目录 `0700`、文件 `0600`、临时文件 + rename 原子替换），更新时校验并推送 `config.changed` 给运行中的插件。
- 启用状态与授权记录在 `<ConfigDir>/state.json`（同一原子写策略）。
- 插件 KV 存于 `<StateDir>/<id>/storage.json`：key 必须匹配 `^[A-Za-z0-9._-]{1,128}$`，单值 ≤ 1 MiB，最多 1024 个 key。

## 8. 依赖与冲突

- `dependencies`：`{pluginId: semverConstraint}`；启用目标时 DFS 求依赖闭包，按依赖优先顺序依次启用。缺失、版本不满足、循环依赖、依赖本身无效时拒绝启用并返回明确原因。
- `conflicts`：`{pluginId: semverConstraint}`，双向检查——候选插件声明与已启用插件冲突，或已启用插件声明与候选插件冲突，均拒绝启用。
- 禁用被依赖的插件会被拒绝并列出依赖它的插件；禁用方不再依赖后可正常禁用。
- 启动时对持久化 `enabled` 的插件做一致性检查：若依赖被禁用、版本不符或冲突，插件进入 `failed` 并记录原因，不自动破坏用户状态；修复依赖后 `Restart` 或重新启用即可。
- 启动顺序：依赖先于被依赖方；同一批自动启用中任一失败则回滚本次新启动的插件并恢复原状态。

## 9. 平台兼容

- 进程创建、管道与信号处理分为 `process_unix.go`（`//go:build unix`，独立进程组 + 组信号）与 `process_windows.go`（Windows Job Object 管理器，插件进程隐藏窗口并随 Job 回收子进程树；`process_other.go` 为非 Windows 非 Unix 平台回退）。
- 路径统一 `filepath`，manifest 的 `entry` 使用正斜杠并在解析时 `filepath.FromSlash`。
- 日志、配置、状态目录由宿主注入，符合各平台数据目录约定。
- 插件按 `GOOS/GOARCH` 分发入口，内置官方插件均声明 macOS、Windows、Linux 入口；官方目录在三端均提供 `wechat-ime`（纯 Go 实现，不依赖 cgo/OpenSSL）与 `ocr`（原生 Vision 仅 macOS，Windows/Linux 使用第三方 HTTP OCR 服务）。
- macOS `internal/app`、Windows/Linux `internal/desktopapp` 通过共享 `internal/pluginservice` 接入插件目录、安装/卸载、启用/禁用、配置、命令执行、插件通知、剪贴板事件桥接、插件写剪贴板（自写入抑制）与 OCR 历史索引/回填；Windows/Linux 共享设置页 `internal/desktopui/settings_plugins*.go` 提供与 macOS 一致的插件列表、筛选搜索、详情、配置表单、命令运行与管理操作。

## 10. 验证（第二阶段）

`internal/plugin` 与 `pkg/pluginapi` 的自动测试覆盖：

- semver 约束解析/比较、manifest 校验与平台入口选择、配置默认值与校验/持久化。
- RPC：畸形行关闭连接、调用超时后忽略迟到响应且连接可继续使用、插件发起的宿主请求与通知分发。
- 生命周期：启用/禁用、优雅关闭（含 marker 文件校验）、进程崩溃后自动重启、持续崩溃达到上限后 `failed` 并可手动 `Restart`、初始化超时、初始化报错、协议版本不兼容、关闭卡死被强杀、命令执行期间崩溃恢复。
- 权限：无权限调用宿主 API 返回 `-32001`、`clipboard.read` 过滤剪贴板事件、manifest 新增权限后不自动启动、显式重新启用后权限生效、依赖自动启用授予权限且不静默授予新增权限。
- 依赖与冲突：自动启用依赖、禁用被依赖方被拒、缺失依赖、版本不匹配、循环依赖、无效依赖、双向冲突与版本范围判断、持久化状态不一致时加载为 `failed`。
- 配置与存储：默认值/更新推送 `config.changed`、持久化 KV 跨重启保留、非法 key 被拒、`host.config.get`。
- 隔离：一个插件 panic/崩溃不影响其他插件与宿主调用。
- 发现与安装：隐藏目录跳过；本地包归档限制 128 MiB、展开后 256 MiB、最多 2000 个条目，拒绝重复路径，SHA-256 流式计算；卸载后清理持久化配置目录与插件数据目录。
- RPC 与宿主 API：调用取消通过 `context.Context` 传递，初始化完成前插件发起的宿主请求返回 `CodeUnavailable`，插件配置读取使用初始化快照。
- OCR 插件：识别遵循调用取消；模板占位符单次替换（支持未知占位符报错、未闭合 `{{` 原样保留）；base64 只编码一次；远程请求不跟随重定向；图片文件限流读取；Vision 异常被捕获为错误返回。
- 微信输入法插件：确认失败时保留已投递标记，只重试确认而不重复写剪贴板；未配对时拒绝 `send` 命令；关闭时等待配对协程结束；本地 wx-ime-sdk 的纯 Go secp128r1 实现用 OpenSSL 生成的 PKCS#8 密钥与 ECDH 共享密钥向量校验兼容性（并验证 OpenSSL 能读取生成的私钥）。
- 宿主集成：插件目录以 semver 比较本地包与已安装版本，仅在本地版本更高时标记更新；OCR 回填轮询单飞；设置页重建时从字段列表移除插件字段。
- 跨平台适配：`internal/pluginservice` 服务与 OCR 索引/识别测试；`internal/desktopapp` 覆盖插件通知排队与投递、服务显式启动时序、设置插件路径（真实服务集成/无服务错误）与桌面 OCR 流程校验；`internal/desktopui/settings_plugins_test.go` 覆盖插件 tab、筛选与搜索、空态、详情配置/命令/管理、启用确认与取消复位、卸载确认、插件变化刷新、禁用运行提示与失败 Toast；`scripts/pluginbuild` 覆盖入口解析、打包校验与校验和；`plugins/ocr` 测试适配非 macOS 平台在 `auto` 下回退远程服务的预期。

测试采用“测试二进制自启动为插件”的方式（`TestMain` 中依据 `ECOPASTE_PLUGIN_DIR` 与 `testplugin.json` 进入插件服务端），无需额外编译测试插件二进制，同时真实覆盖进程启动、管道、崩溃与信号路径。验证命令：

```bash
go test -race ./internal/plugin/...
(cd pkg/pluginapi && go test -race ./...)
task plugins-test
go vet ./...
gofmt -l $(git ls-files --cached --others --exclude-standard '*.go')
```

## 11. 当前进度与后续阶段

- [x] 第一阶段：调研、`pkg/pluginapi` SDK、`internal/plugin` 运行时（发现、生命周期、RPC、权限、配置、依赖/冲突、能力扩展、跨平台进程处理）。
- [x] 第二阶段：核心与 SDK 自动测试（含 race）通过；待接入 app 层与设置 UI 后补充端到端验证。
- [x] 接入 `internal/app`：用户插件目录、剪贴板写入与事件发布（含图片存储路径 `imagePath`）、通知桥接、退出关闭（`internal/app/plugins.go`）；设置窗口新增「插件」页，提供插件列表、状态与权限展示及启用/停用开关（`internal/native/macos/settings_plugins.go`）。
- [x] 第三阶段：基于 [wx-ime-sdk](https://github.com/mkdir700/wx-ime-sdk) 的微信输入法插件（`plugins/wechat-ime` 独立模块，`third_party/wx-ime-sdk` 保存固定提交的本地补丁副本并将 cgo/OpenSSL 的 secp128r1 身份实现替换为纯 Go；配对/轮询/收发/重试/确认封装在插件内；通过本地插件包在开发环境安装后启用，manifest 声明 macOS、Windows、Linux 入口）。
- [ ] 第四阶段：与真实微信输入法账号的跨设备同步联调（Windows/Linux 插件适配与纯 Go 构建已完成，真实账号配对/收发仍待手工验证）。
- [x] 第五阶段（插件本体）：`plugins/ocr` 独立模块，macOS 原生 OCR 直接调用 Vision（`vision_darwin.m` + cgo，其他平台回退 stub），第三方 OCR 采用声明式 HTTP 适配器（`provider`/`endpoint`/`method`/`bodyFormat`/`headers`/`query`/`bodyTemplate`/`responseTextPath`/`responseErrorPath`/`apiKey`/`timeoutSec`，支持 json/form/multipart 与 `{{imageBase64}}` 等占位符、路径通配提取与错误路径）。
- [x] 历史记录图片项右键菜单新增「识别图片文字」，调用 `ocr` 能力（`ocr.recognize`）并将识别文字复制到剪贴板，带中英文 i18n 与失败提示。
- [x] 设置窗口新增「插件」页（列表、状态、权限展示、启用/停用开关、中英文文案）。
- [x] 复制图片后后台自动 OCR：`internal/app/ocr_index.go` 使用单工作线程异步调用 `ocr` 能力，识别结果写入图片的 `search_text`（不更新 `updated_at`），剪贴板搜索可直接命中图片；队列去重、超时与退出清理已覆盖，需先在设置中启用 OCR 插件。
- [x] 设置窗口插件配置表单：按 manifest 字段类型渲染文本/密码/数字/下拉/开关控件，修改后通过 `UpdateConfig` 持久化并推送 `config.changed`；输入控件支持回车与失焦提交。
- [x] 历史图片 OCR 回填：启动时或启用/修改 OCR 插件配置后，后台扫描尚未完成 OCR 的图片（`ocr_indexed = 0` 且无 `search_text`，按新到旧分页）并逐张识别索引；成功时写入 `ocr_indexed = 1`（空识别结果也标记完成，不再重复识别），失败保持 `0` 以便后续回填重试。
- [x] 插件命令按钮：按 manifest commands 渲染输入框与操作按钮（如微信输入法状态/配对/取消配对/发送文本、OCR 状态/识别图片），执行结果通过设置窗口通知展示（`internal/native/macos/settings_plugins.go`、`internal/app/settings_wiring.go`、`internal/ui/settings.go`）
- [x] 启用插件前弹出权限确认，展示插件名称与权限列表，取消后开关恢复关闭状态。
- [x] 插件安装（开发环境本地包）：`task plugins` 生成宿主平台本地插件包，`internal/plugin/install.go` 只做本地扫描/校验/解压/回滚/卸载，应用按开发/生产模式隔离目录与安装入口；设置页插件目录支持安装、同版本重装、更新与卸载，安装后由 `Manager.Refresh` 热重载。
- [ ] 线上插件分发与 Release 工作流：后续单独规划；当前生产模式只保留官方目录占位与“线上分发未开放”提示，不接入线上资源。
- [x] 插件系统巡检与维护：拆分 `internal/plugin/manager.go` 职责（发现、生命周期、`supervisor`、`api`）；加固隐藏目录发现、本地包安装校验、RPC 调用取消与初始化门禁、卸载持久化数据清理；加固 OCR 上下文与远程请求、微信输入法收据确认与关闭生命周期；收敛宿主 OCR 能力常量、更新标记与设置页字段清理；新增 schema v3 的 `ocr_indexed` 标记与 2.0.0 → 2.0.1 原地迁移，空 OCR 结果不再重复识别。
- [x] 跨平台完整适配：抽出共享 `internal/pluginservice`（macOS `internal/app` 与 Windows/Linux `internal/desktopapp` 共用）；Windows/Linux 接入插件服务、剪贴板事件与 OCR 入队/回填、插件写剪贴板、系统通知、设置页完整「插件」tab（列表、搜索、筛选、详情、配置表单、命令运行、更新/重装/卸载、启用与卸载确认）；Windows/Linux 图片右键菜单新增「识别文字」；`task plugins` / `task plugins-test` 通过 `scripts/pluginbuild` 跨平台构建、打包并测试宿主支持的官方插件；三端均提供官方 `wechat-ime` 与 `ocr`，`wechat-ime` 改用本地纯 Go secp128r1 实现并在 Windows/Linux 以 `CGO_ENABLED=0` 构建，`scripts/pluginbuild` 不再注入 OpenSSL 构建环境。

### 已知限制

- 插件配置 `text` 类型在设置页按单行文本输入渲染；当前官方插件用于 JSON 片段与短参数，后续有多行编辑需求时再切换为多行文本控件。
- `wechat-ime` 已支持 macOS、Windows、Linux（插件业务代码与本地 wx-ime-sdk 纯 Go secp128r1 实现三端共用）；与真实微信输入法账号的跨设备配对/收发尚未在自动测试中验证。`ocr` 的原生识别仅在 macOS 可用，Windows/Linux 通过第三方 HTTP OCR 服务配置使用。
- 生产模式尚未开放线上插件分发，目录中安装仍返回“线上分发未开放”；本地包安装仅开发环境可用。
- Windows/Linux 插件设置页、系统通知、OCR 动作与微信输入法插件的构建/自动测试已通过，真机 GUI 与真实微信输入法账号联调待补充。

## 12. 插件分发与安装：开发/生产隔离（本地包优先，线上分发预留）

当前阶段的目标是先把本地插件从构建、打包、安装、启用到卸载的完整链路跑通，并保证开发环境不依赖任何线上资源。**暂不实现 Release 工作流或完整线上插件分发**；生产模式只保留入口占位和清晰的扩展边界，等后续单独规划设计。

### 12.1 环境边界

- 环境判断统一基于 `storage.Mode()`（开发版与正式版本身使用不同应用身份和数据目录）。
- **开发环境（`storage.Dev`）**：插件目录只来自本机 `build/plugins/packages/` 的本地插件包；`ECOPASTE_LOCAL_PLUGIN_DIR` 可覆盖目录。应用按当前 `GOOS/GOARCH` 安装到 `<数据根>/plugins/<id>/`。完全不发起网络请求。
- **生产环境（`storage.Prod`）**：不读取本地包目录，也不提供本地包回退。插件目录只展示当前平台官方插件占位（三端均为 `wechat-ime`、`ocr`）；点击安装返回明确的“线上插件分发尚未开放”错误；卸载已存在的用户插件仍按用户目录工作。
- 后续线上分发只需在 `internal/plugin` 增加线上获取实现，并在 `internal/app/plugins.go` 的生产分支接入同一套 `SettingsPluginCatalogItem` → 安装 → `Manager.Refresh` 流程；设置页、权限、配置与启停逻辑不需要改。未确定下载源、签名清单或更新策略前，不提前写死 GitHub API 或 Release 命名。

### 12.2 本地构建与打包

- **平台入口与跨平台构建**：manifest 的 `entry` 是 `GOOS/GOARCH` 到二进制相对路径的映射；`scripts/pluginbuild` 统一实现入口解析、`go build -trimpath -buildvcs=false` 输出 `<outdir>/<entry>` 与打包校验。`scripts/build-plugin-target.sh <id> <goos> <goarch> <cgo> <outdir>` 与 `scripts/package-plugin.sh <id> <version> <stage> <dist> [platform]` 保留为薄封装，委托 `go run ./scripts/pluginbuild`；Windows 不依赖 bash/python3/zip 也可直接使用任务入口。
- **一键构建**：`task plugins`（`go run ./scripts/pluginbuild build`）遍历 `plugins/*/plugin.json`，读取宿主 `go env GOOS/GOARCH`，只构建并打包声明了宿主入口的平台插件到 `build/plugins/packages/`（暂存于 `build/plugins/.stage/<id>/`）：三端均构建 `wechat-ime` 与 `ocr`；macOS 因 `ocr` 原生 Vision 启用 cgo，Windows/Linux 以 `CGO_ENABLED=0` 构建（`wechat-ime` 已无 cgo/OpenSSL 依赖）；旧的内置目录 `cmd/ecopaste/resources/plugins/` 不再生成，也不参与打包或发现。
- **插件测试**：`task plugins-test`（`go run ./scripts/pluginbuild test`）遍历 `plugins/*/plugin.json` 并测试当前宿主有入口的全部内置插件（包括 `wechat-ime`）；macOS 以 `CGO_ENABLED=1` 运行插件测试（供 OCR Vision），Windows/Linux 以 `CGO_ENABLED=0` 运行，不再需要 OpenSSL `PKG_CONFIG_PATH`。
- **打包校验**：`scripts/pluginbuild package` 复制 `plugin.json`、校验 manifest 的 `id` 与 `version` 一致、校验当前平台对应入口存在且非空；允许 manifest 声明其他平台但不要求本地同时产出。产物为 `plugin-<id>-<version>.zip` 与同名 `.zip.sha256`；zip 根目录是 `plugin.json` 与按平台分目录的入口文件（Go `archive/zip` 生成，跨平台一致且保持可执行权限）。
- **开发启动**：`task dev` 会设置 `ECOPASTE_LOCAL_PLUGIN_DIR=<仓库绝对路径>/build/plugins/packages`。未设置时应用会从当前工作目录或可执行文件向上查找 `<祖先>/build/plugins/packages`，适配 `cmd/ecopaste/build/dev` 下启动的开发构建。

### 12.3 本地插件包安装器（`internal/plugin/install.go`）

- `ScanPackages(dir)` 扫描目录内 `*.zip`，只读取根目录 `plugin.json`（有大小上限），跳过损坏、非插件或缺少当前平台入口的包；同一 ID 存在多个兼容版本时按 semver 选最高版本。
- `InstallArchive(ctx, archivePath)` 要求同目录存在 `.sha256` 并校验 SHA-256（流式读取，归档上限 128 MiB）；解压限制最多 2000 个条目、展开后 256 MiB，拒绝绝对路径、`..`、符号链接与重复路径；校验 manifest 的 ID、当前平台入口及 `minHostVersion` 兼容性。先在插件根目录临时目录完整解压并赋可执行权限，再原子替换旧安装；失败回滚保留旧版本，支持同版本重装替换二进制。
- `Uninstall(id)` 删除 `<数据根>/plugins/<id>`。安装/卸载后调用 `Manager.Refresh` 停止运行中进程、重新发现并恢复已启用插件与授权状态；卸载已启用插件时先禁用（禁用失败则中止卸载），刷新后通过 `Manager.RemoveData` 清理 `<ConfigDir>/<id>.json` 与 `<StateDir>/<id>/`；安装本身不自动启用插件，仍需在设置页手动打开开关并确认权限。
- 安装器只依赖本地文件系统，不包含网络下载逻辑，便于在测试中直接构造 zip 包验证校验和、越界路径、重复条目与回滚。

### 12.4 设置页入口

- 插件页采用「列表 + 详情」两级结构。macOS 在 `internal/native/macos/settings_plugins_*.go` 用 AppKit 实现，Windows/Linux 在共享 `internal/desktopui/settings_plugins*.go` 用 NSGo UI 组件实现，信息架构、文案与交互对齐（平台差异：macOS 点击整行或箭头进入详情；桌面端行内保留详情箭头按钮，启用/卸载使用共享 `ui.AlertDialog` 确认框，卡片行使用 `ui.FormSection`）。列表顶部固定搜索框（按名称、简介、ID、作者过滤）与三段筛选（全部 / 已安装 / 可安装）；下方分区展示「已安装」与「插件目录」，已安装插件只出现在已安装区，不在目录重复。macOS 三段筛选使用自定义绘制的胶囊标签栏（柔和轨道 + 选中项滑动指示块）；Windows/Linux 复用共享分段按钮 `segmentedButton`。
- 已安装行展示图标、名称与版本、单行简介、状态点与状态文案、更新提示（本地包 semver 更高时）、启用开关和详情箭头；点击整行或箭头进入详情。目录行展示图标、名称与版本、两行简介和「安装」按钮。安装 / 更新 / 重装 / 卸载统一走 `pluginActionPressed:`（卸载前确认）；安装成功后插件从目录移入已安装区。
- 详情页由 `pluginBackPressed:` 返回列表，内容依次为图标头部（名称、作者 · 版本、简介）、状态卡（状态点与文案、失败时追加红色错误卡并完整展示错误信息、启用开关）、权限标签、配置表单（按 manifest 字段类型渲染，说明可换行）、命令区和管理区。命令区中无输入的命令行内显示「运行」，带输入的命令纵向排布输入框与「运行」按钮；插件未运行时按钮禁用并提示原因。管理区在本地有可用包时显示「更新」（semver 更高）或「重新安装」，并提供「卸载…」。
- 搜索与筛选只重建列表内容，保留搜索框焦点并在切换筛选时回到列表顶部；插件集合、运行状态、错误、作者、配置结构、命令或目录版本变化时重建插件页，配置输入值变化不触发重建以避免输入丢焦。返回列表或关闭设置窗口时释放插件页注册的按钮、输入框、行状态和图标视图。
- 开发环境下目录来自本地包扫描；若本地包已被删除但插件仍安装，插件保留在已安装区且可卸载。无插件、无本地包或搜索无匹配时展示对应空状态提示（无本地包时引导执行 `task plugins`）。
- OCR 同样采用安装式而非内置：开发环境通过本地包安装，生产环境后续随线上分发开放。这样应用升级不会被插件二进制或第三方 OCR 配置绑死，不关注 OCR 的用户也不承担体积。
