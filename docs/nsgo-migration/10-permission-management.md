# macOS 权限管理调研与集成

日期：2026-12-07。范围：辅助功能（自动粘贴）与完全磁盘访问（受保护文件预览）。

## 选型结论

复用项目当前固定依赖 **NSGo v0.7.0**（本文权限方案与源码链接以 v0.5.0 为审计基线）：`Scope.PermissionStatus` 无提示检测、`Scope.OpenPermissionSettings` 跳转，以及 `desktop.GuidePermission` 原生授权引导。不新增 Go 或 Swift 依赖，不替换 AppKit 设置页和历史面板。从应用内前往授权时，先通过无提示 `Scope.PermissionStatus` 检测，仅在 `denied` 状态用 macOS 自带的 `tccutil` 重置当前应用的对应权限，再进入上述 NSGo 跳转与引导流程；其他状态不重置。辅助功能和完全磁盘访问均不调用 `Scope.RequestPermission`；授权由用户在系统设置中完成，避免辅助功能请求接口先弹出多余的系统提示。保留 `tccutil reset` 用于清理旧 ad-hoc 构建、证书更换或用户拒绝后残留的陈旧 TCC 记录，这是 NSGo v0.7.0 未提供的系统能力。

NSGo 的引导已有 PermissionFlow 的 Go 实现来源：其 [NOTICE](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/NOTICE) 说明 macOS 引导移植自 MyGo permissionflow，遵循 PermissionFlow 的面板、拖拽和布局行为，且未复制 Swift 源码。项目直接复用这套实现，比再维护一份 Swift 桥接更合适。

## Go 生态评估

按系统隐私权限、辅助功能、完全磁盘访问、输入监控、权限引导等方向检索，核对以下项目的官方 README、许可证和实现。这里讨论操作系统权限，不采用服务端 RBAC/ACL 库。下表反映调研时源码，不对未集成候选作完整兼容性承诺。

| 候选 | 许可证与能力 | 对当前项目的判断 |
| --- | --- | --- |
| [NSGo v0.5.0](https://github.com/nsgo-dev/nsgo/tree/v0.5.0) | Apache-2.0；purego 调用 AppKit、AX/CoreGraphics；统一状态、请求、设置跳转及原生引导 | 已有固定依赖，覆盖本轮需求，采用。状态与生命周期仍需由应用统一编排。 |
| [tmc/macgo](https://github.com/tmc/macgo) | MIT；macOS Go 程序的应用包装、entitlements、签名/重启及权限辅助 | 更偏独立程序的 bundle 与运行流程；引入会与 NSGo 打包、身份和生命周期重复。已核对的权限枚举未覆盖本轮所需的完全磁盘访问和输入监控完整流程。 |
| [go-vgo/robotgo](https://github.com/go-vgo/robotgo) | Apache-2.0；成熟的桌面自动化库，macOS 源码使用 CGO | 自动化范围远大于权限管理；与普通构建 `CGO_ENABLED=0` 约束不符，也不值得为 AX 检测替换现有输入能力。 |
| [progrium/darwinkit](https://github.com/progrium/darwinkit) | MIT；广泛的 Apple 框架 Go 绑定，官方说明依赖 CGO 与 libffi | 可用来调用原生 API，但不是现成权限流程；与现有 purego/AppKit 桥接重叠，并增加工具链要求。 |
| [aiwaki/makc](https://github.com/aiwaki/makc) | MIT；purego 实现 macOS 输入监听、模拟及 AX 信任检查 | 能力集中于键鼠，未提供本轮所需的完整磁盘权限状态与引导；增加另一套输入实现没有收益。 |
| [Wails](https://github.com/wailsapp/wails) | MIT；v3 存在 macOS 权限实现及 purego 路径 | 检查到的实现主要处理 WebKit 摄像头/麦克风媒体权限；引入完整 WebView 应用框架不符合当前架构。不能据此断言 Wails 所有权限能力均依赖 CGO。 |
| [golang-design/hotkey](https://github.com/golang-design/hotkey) | MIT；全局快捷键，当前 macOS 实现使用 CGO、CGEventTap 并检查 AX | 解决快捷键注册，不是权限状态/请求/引导管理器；当前项目不因本轮权限需求替换快捷键后端。 |

源码依据：macgo 的 [`permissions/permissions.go`](https://github.com/tmc/macgo/blob/main/permissions/permissions.go)、robotgo 的 [`robotgo_mac.go`](https://github.com/go-vgo/robotgo/blob/master/robotgo_mac.go)、DarwinKit 的 [README](https://github.com/progrium/darwinkit/blob/main/README.md)、makc 的 [`backend_darwin.go`](https://github.com/aiwaki/makc/blob/master/backend_darwin.go)、Wails 的 [`permissions_darwin_purego.go`](https://github.com/wailsapp/wails/blob/master/v3/pkg/application/permissions_darwin_purego.go)、hotkey 的 [`hotkey_darwin.go`](https://github.com/golang-design/hotkey/blob/main/hotkey_darwin.go)。许可证以各仓库 `LICENSE` 为准；候选未被加入依赖。

## Swift 参考与桥接实验

参考 [veecore/permission-flow](https://github.com/veecore/permission-flow)，固定检查提交 [`04c8d836a76629d5a9e9c2a91de9f88093eab13e`](https://github.com/veecore/permission-flow/tree/04c8d836a76629d5a9e9c2a91de9f88093eab13e)（2026-05-06）。许可证 MIT，Swift Package 要求 Swift 6.0、macOS 13+；核心包含 AppKit、SwiftUI、Combine。其现有 `PermissionFlowShimFFI` 是依赖 swift-rs 的静态 Rust 接口，不是 Go 包。

在仓库外临时目录完成实际实验，未改变项目构建链路：

1. checkout 上述提交，使用 `swift build --package-path <参考目录>/crates/flow/PermissionFlow -c release` 构建整个参考 Package，成功。
2. 创建依赖该 Package 的 SwiftPM 动态库，添加以下 C ABI 包装；调用的是参考项目原有的 provider：

   ```swift
   import PermissionFlow

   @_cdecl("ecopaste_probe_accessibility")
   public func ecopaste_probe_accessibility() -> Int32 {
       AccessibilityPermissionStatusProvider().authorizationState() == .granted ? 1 : 0
   }
   ```

3. `swift build --package-path <桥接目录> -c release`；Go 用 `purego.Dlopen` 加载生成的 `libPermissionProbe.dylib`，以 `purego.RegisterLibFunc` 绑定导出函数，并与直接绑定 `AXIsProcessTrusted` 的结果比较。
4. `CGO_ENABLED=0 go run <桥接目录>/probe.go <桥接目录>/.build/release/libPermissionProbe.dylib` 输出 `SwiftReference=true NativeAX=true Match=true`。

实验环境是本机 arm64、Swift 6.4.2；动态库约 580 KB，链接 SwiftUI、Combine、AppKit 与 Swift runtime。桥接技术上可行，但会新增 Swift 编译、动态库装配、签名和资源部署，且没有比已有 NSGo API 更准确的检测。因此不将实验引入产品；这也不是开发版或正式版 Bundle 已获授权的证明。

参考项目的 [`FullDiskAccessPermissionStatusProvider.swift`](https://github.com/veecore/permission-flow/blob/04c8d836a76629d5a9e9c2a91de9f88093eab13e/crates/flow/PermissionFlow/Sources/PermissionFlow/PermissionStatusProviders/FullDiskAccessPermissionStatusProvider.swift) 把 `/var/root`、sudoers、其它用户目录等的可读性也当作授权依据。这些结果受普通文件权限影响，不能可靠证明完全磁盘访问，故不复制其探测逻辑。

## API 语义与准确性边界

- NSGo [`core/permissions.go`](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/core/permissions.go) 定义 `prompt/granted/limited/denied/unknown/not-gated/unavailable`。保留完整状态；`unknown` 不等于明确拒绝，后端不可用也不等于用户拒绝。`Allowed()` 只接受 granted、limited、not-gated。
- [`privacy_macos.go`](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/internal/platform/privacy/privacy_macos.go) 的状态检测使用 `AXIsProcessTrusted`，不弹出系统请求提示；`Scope.RequestPermission` 则以 `AXTrustedCheckOptionPrompt=true` 调用 `AXIsProcessTrustedWithOptions`，会触发用户反馈的辅助功能系统弹框。当前设置页和 Toast 授权入口只使用无提示检测及设置跳转，不调用该请求接口。Apple [官方说明](https://developer.apple.com/documentation/applicationservices/1459186-axisprocesstrustedwithoptions)明确：该提示异步发生，不改变本次返回值；不能将发起请求当作已授权。
- NSGo 对完全磁盘访问使用用户 TCC 数据库和 Safari 目录的读取探测；成功、权限拒绝、其它失败分别可能得到 granted、denied、unknown。这是能力探测，不是读取系统设置中的权威授权记录；目录不存在或其它 IO 异常不能被应用强制转换成 denied。单个图片可读也不能据此宣布具有完全磁盘访问。
- [`desktop.GuidePermission`](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/desktop/permissions.go) 在 macOS 用不夺焦点的 NSPanel 引导用户拖入应用，并返回停止函数；授权、关闭引导/系统设置、替换引导、owner 销毁均可结束流程。其 [macOS 实现](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/internal/platform/macos/permissionguide.go) 通过窗口服务器跟随系统设置，不为定位窗口额外申请录屏权限。引导只检测状态并打开设置，不调用系统权限请求接口，保留它不会再次触发辅助功能请求弹框。
- 输入监控的官方接口是 [CGPreflightListenEventAccess](https://developer.apple.com/documentation/coregraphics/cgpreflightlisteneventaccess()) / [CGRequestListenEventAccess](https://developer.apple.com/documentation/coregraphics/cgrequestlisteneventaccess())。本轮不采集全局键鼠，不增加输入监控、录屏、相机或麦克风申请。

## 集成边界

`internal/app` 的权限协调器持有根 Scope，统一编排异步检测、权限重置、设置跳转和引导。`internal/native/macos` 保存连贯的共享 `PermissionState`，更新原生状态标签、转发用户动作和系统事件，并提供窄的 `ResetPermission` 系统命令能力；不让 UI 分别检测或维护另一份授权结果。

- 启动与被动刷新只检测。每次点击设置页或 Toast 的前往授权入口，先执行无提示 `PermissionStatus` 检测：`unavailable` 直接反馈不可用；`denied` 时执行 `reset → OpenPermissionSettings → GuidePermission`，重置失败立即反馈并停止；其他状态不重置，直接执行 `OpenPermissionSettings → GuidePermission`。重置成功或失败后都刷新权限快照，不再重复检测。
- 辅助功能和完全磁盘访问一轮检测完成后统一更新快照，保留 unknown/unavailable；异步回调与重试必须服从 owner/当前操作生命周期，避免旧结果覆盖新状态。
- 原生观察应用/窗口恢复焦点、系统设置往返、唤醒及会话恢复；应用合并密集刷新请求。普通焦点返回也刷新，以覆盖用户在外部更改权限、非激活历史面板重获 key 等情况。
- 引导和重置任务归应用持有。每次点击均开始新流程，包括直接对已授权权限发起或同一权限仍在引导时；替换、关闭和退出取消旧任务并释放回调。仅 `denied` 流程会创建重置任务，重置串行执行，避免旧进程晚完成后撤销新流程；过期完成回调不得启动后续检测或打开设置。设置无法打开时反馈失败，不能把“已尝试打开”显示成授权成功。
- 自动粘贴前仍做一次即时 AX 原生布尔检查，覆盖异步 Scope 状态尚未刷新时撤销权限的窗口。该窄检查只保护实际输入注入，不形成第二套请求或 UI 状态管理。
- 保留本轮开始前工作区已有的文件图片预览权限门槛：完全磁盘访问 unknown 时保守地不放行该分支。它是现有产品门槛，不把“文件可读取”提升为 FDA 已授权；后续若调整门槛应单独作产品决策。
- `ResetPermission(ctx, permission, bundleID)` 在后台执行固定的 `/usr/bin/tccutil reset <service> <bundleID>`，仅允许辅助功能 `Accessibility` 和完全磁盘访问 `SystemPolicyAllFiles`；不经 shell、不提权，最多等待 10 秒并尊重取消。空白或非法 Bundle ID 直接报错，绝不执行全局重置。
- 重置目标取当前应用身份：开发版 `com.ayangweb.eco-paste.dev`，正式版 `com.ayangweb.eco-paste`，不写死成另一构建的身份。保持独立开发数据目录，不直接读写 TCC 数据库文件，不以终端继承的权限替代签名应用的验收。
- 重置只针对当前应用的 `denied` 状态，不撤销已授权状态，也不做全局重置。设置页已授权权限为只读徽章，不触发授权动作。固定自签名证书上线后，同一证书签名的正式版连续升级保留 TCC 授权；以下场景仍依赖该重置清理陈旧记录：2.4.1 及更早 ad-hoc 版本首次升级到证书签名版本、本地 ad-hoc 开发构建重建、证书丢失或更换、用户拒绝后再次授权。

## 验证

以下是 2026-12-07 初次 NSGo 集成、尚未加入自动重置步骤时的验证记录：

- 全仓格式检查、`CGO_ENABLED=0 go vet ./...`、`CGO_ENABLED=0 go test ./...`、`CGO_ENABLED=1 go test -race ./...`。
- 11 项 `internal/app/permissions_test.go` 回归覆盖无窗口 application Scope、被动检测、合并与原子发布、Unknown/Unavailable、授权及取消、重复与替换、设置打开失败、过期结果、线程与 owner 销毁。`nsgotest` 模拟系统授权，不改变真实 TCC。
- 原生测试使用真实 AppKit 按钮、两个通知中心与状态标签，覆盖动作转发/owner 清理、焦点及唤醒刷新、完整状态显示和快照并发；既有粘贴门控及图片文件降级/Toast 测试继续通过。Toast 动作在创建时捕获 requester，避免 AppKit 与 graph 并发读写接口字段。
- 使用固定版本 CLI：`CGO_ENABLED=0 go run github.com/nsgo-dev/nsgo/cmd/nsgo@v0.5.0 check cmd/ecopaste`、`test cmd/ecopaste`、`build -id com.ayangweb.eco-paste.dev -output build/dev cmd/ecopaste`。`nsgo test` 返回 0 个独立场景，不能作为 UI 验收。本机 PATH 中旧 v0.3.4 CLI 未用于本轮检查。
- 上述 Swift Package 构建与纯 Go 桥接对照实验通过，用于选型可行性验证。
- 独立开发 Bundle、临时 `ECOPASTE_HOME`，真实界面显示两项未授权；点击完全磁盘访问打开对应系统页，点击辅助功能打开 macOS 27 的「设备控制和数据访问」页。未切换授权、未操作生产数据；结束后测试实例和本轮打开的系统设置均退出。

前序验证边界：未实际拖入应用或更改系统授权，因此真实首次申请/拒绝/授予/撤销、重启后状态、跨应用粘贴、受保护文件预览、引导位置/拖拽、深浅色、键盘和 VoiceOver 仍待人工验收。引导的生命周期已用官方测试后端覆盖，不能据此声称浮窗与拖拽已真机通过。

初次集成退出冒烟发现既有 `OnQuit` 主线程等待超时，已记录 `05-risk-register.md` 的 R-52：首个 Toast 清理同步等待 AppKit，但平台主线程正在等待 graph 退出。该问题在基线已有，未扩展本轮范围修改全应用退出路径；不把真机退出日志标记为完全通过。

追加“每次前往授权先重置”后的验证（当时仍调用 `RequestPermission`，尚未移除系统弹框）：

- 格式检查、`CGO_ENABLED=0 go vet ./...`、`CGO_ENABLED=0 go test ./...` 通过；`CGO_ENABLED=1 go test -race ./...` 复验通过。
- 20 项应用权限测试（17 项协调器、3 项真实异步 worker）及 4 项原生重置测试覆盖顺序、重置成功前等待、失败短路、已授权/重复点击、被动刷新不重置、当前身份透传、串行等待、取消和过期回调。单测注入 runner，不执行真实 TCC 重置；worker 另用非空 linker Bundle ID 验证身份透传。
- 固定 NSGo v0.5.0 的 `check cmd/ecopaste`、`test cmd/ecopaste`、独立开发身份 `build` 通过；`nsgo test` 仍为 0 个独立场景，不计作界面验收。
- 独立开发 Bundle 与临时数据目录下，在应用内点击完全磁盘访问两次、辅助功能一次，均完成重置后进入对应系统设置页；运行日志没有重置失败。本次未用终端手工重置代替应用流程，未切换授权开关或操作生产数据。实际重新授予、从已授权状态真实撤销、跨应用粘贴仍待人工验收；退出仍出现既有 R-52 日志。
- 首次全仓 race 中，既有 `TestNoticePanelTimerRenewsUpdatesAndIgnoresSupersededHandles` 的真实时间断言失败一次。该项设置 400ms 寿命后等待 250ms，原生布局与调度也计入寿命；本轮未改其 Toast 实现或测试。随后该项单独、整个原生包以及全仓 race 复验通过，保留该波动记录，不认定首次检查全绿。

移除辅助功能系统请求弹框的追加变更：

- 重置成功后改用无提示的 `Scope.PermissionStatus`，然后打开对应系统设置页；保留原有状态完整性、不可用错误、取消和原生引导。两类权限共享此流程，不新增系统桥接或依赖。
- 本轮格式检查、`CGO_ENABLED=0 go vet ./...`、`CGO_ENABLED=0 go test ./...`、`CGO_ENABLED=1 go test -race ./...` 通过；固定 NSGo v0.5.0 的 `check cmd/ecopaste`、`test cmd/ecopaste` 及独立开发身份构建通过。`nsgo test` 仍为 0 个独立场景。
- 调整顺序与过期状态回调测试；两类权限在 NotAsked/Denied/Granted/Unknown 状态下重复操作仍执行重置和设置跳转，同时保持模拟权限状态不变。NotAsked 配置一个会授予权限的模拟系统回答，以捕获误调用 `RequestPermission` 的回归。
- macOS 27.2 上，用独立开发 Bundle 和临时 `ECOPASTE_HOME` 从应用内连续点击辅助功能授权两次，均直接进入「设备控制和数据访问」，未出现系统请求弹框；完全磁盘访问入口仍直接进入对应页面。没有切换系统授权开关或使用生产数据；日志未见重置错误。测试实例与本轮打开的系统设置已退出，退出日志仍有既有 R-52 超时；真实重新授予、从已授权状态撤销和跨应用粘贴不计入本次验收。

## 2026-12-30 重置条件收敛

固定自签名证书方案（[`27-macos-code-signing.md`](./27-macos-code-signing.md)）使正式版连续升级保持同一 designated requirement 与 TCC 授权；NSGo v0.7.0 仍只提供无提示状态检测、设置跳转与原生引导，没有等价 TCC 重置 API，因此不能全部移除 `tccutil reset`。

本次保留重置能力并把触发条件收敛为仅 `PermissionStatusDenied`：

- `NotAsked` / `Unknown` / `Granted` 不再调用 `tccutil reset`，避免错误探测状态或直接调用时撤销有效授权；`Unavailable` 直接返回不可用错误，不打开设置。
- `Denied` 时依次执行 `Check → Reset → OpenPermissionSettings → GuidePermission`；重置成功或失败都刷新权限快照，失败立即反馈并停止；取消、替换和晚到回调语义保持不变。
- 移除 `checkAndOpenSettings` 二次检测路径；设置页可点击胶囊的无障碍帮助文案改为「打开%s系统设置」/「Open %s system settings」。
- 验证：`go test ./internal/app -run TestPermission`、全量 `task verify`、`task check` 与 `go test -race ./internal/app ./internal/native/macos` 通过；自动测试注入模拟 backend/runner，不执行真实 `tccutil reset`。真机授权行为未在本轮重新切换系统开关验证，沿用前述验证边界。
