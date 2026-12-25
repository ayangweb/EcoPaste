# 12 · 自定义代码与成熟能力替换审计（2026-12-09）

## 范围与方法

本轮以 `34ed386a` 为基线，在 `refactor/nsgo-migration` 分支逐模块检查仓库中的自定义实现，对照当时的固定依赖 **NSGo v0.5.0**（审计基线；当前版本见 07 升级记录）、Go 标准库和 `go.mod` 里已有的成熟依赖，判断是否存在语义完整、行为不变的替代方案。

判断标准：

1. **完整替代**：官方能力覆盖现有全部输入、输出、线程与错误语义，替换后不改变可见行为、数据契约或资源所有权。
2. **收益明确**：删除的自研代码、维护面和平台细节显著大于接入成本；不为“用新 API”增加一层无意义封装。
3. **不完整则不换**：同步/异步、错误返回、线程模型、UI 原生行为、文件格式契约任一项不匹配，就保留现有实现，并在本文记录原因。
4. 每个替换项单独验证、单独提交并推送；不把无关格式化、依赖升级或重构混入同一提交。

检查覆盖 `cmd`、`internal/app`、`internal/ui`、`internal/native/macos`、`internal/clipboard`、`internal/database`、`internal/storage`、`internal/settings`、`internal/backup`、`internal/logging`、`internal/i18n`、`internal/update`、`internal/menu`、`internal/keystroke`、`internal/sourceapp` 与构建配置。

## 已替换项

| 提交 | 模块 | 原实现 | 采用的成熟能力 | 验证 |
| --- | --- | --- | --- | --- |
| `cba4dc80` | 应用版本 | `internal/native/macos/appinfo.go` 的 Objective-C `AppVersion()`，读 `NSBundle.mainBundle` 的 `CFBundleShortVersionString` | `core.App().Version`（NSGo `core.AppInfo`） | `go test ./internal/native/macos ./internal/app ./internal/update`、`go vet` |
| `95a62c01` | 外观主题 | `internal/native/macos/appearance.go` 的 `SetAppearance` / `namedAppearance` AppKit 桥接 | `core.Scope.SetAppearance` + `core.AppearanceSystem/Light/Dark` | `go test ./internal/app ./internal/native/macos`、`nsgo check cmd/ecopaste` |
| `eea074fc` | PNG 尺寸 | `internal/storage/images.go` 手写 PNG signature / IHDR 字节解析 | 标准库 `image/png.DecodeConfig` | `go test ./internal/storage ./internal/app` |
| `1cb2ea99` | Dock 图标 | `internal/native/macos/application.go` 的 `SetDockIconVisible`、`syncSettingsDockIcon` 与 `activationPolicyAccessory` | `desktop.SetDockVisible`（`desktop.Window` 的 `OnClosing` 关闭时恢复） | `go test ./internal/i18n ./internal/native/macos ./internal/app`、`nsgo check cmd/ecopaste` |
| `adba70b8` | 语言匹配 | `internal/i18n` 的 `language.Parse` + 手写 `zh` / `en` 前缀与下划线回退 | `nsgo/i18n.Catalog.Match`（CLDR 匹配） | `go test ./internal/i18n ./internal/app` |
| `cc00cfd0` | 系统语言 | `internal/native/macos/locale.go` 的 `PreferredLanguage()`，手动读取 `NSGlobalDomain` / `AppleLanguages` | `core.Scope.Env().Locale()`（NSGo 已按用户语言解析 BCP 47 tag） | `go test ./internal/native/macos ./internal/app` |

### 替换细节

- **应用版本**：`core.App()` 的 `Version` 与 `nsgo build`/`nsgo dev` 注入的 `nsgo.yaml` 版本一致；`go test` 下两者都为空，不改变测试行为。同步删除测试中的 bundle version fixture。
- **外观**：NSGo `SetAppearance` 是图命令，统一作用于应用窗口。`applyAppearance` 只保留主题到 NSGo 枚举的映射；设置写入后的调用通过 `app.Post` 进入图线程，备份导入的 Finish 回调也在 worker 中改用 `app.Post`。
- **Dock**：设置窗口首次打开时显示 Dock 图标，用户关闭设置窗口时隐藏；用 `settingsWindow *desktop.Window` 避免重复注册 `OnClosing`。删除 `managesDock` 字段、`NewSettings` 内的 Dock 副作用和 `error.dockIcon` 文案。
- **PNG 尺寸**：`png.DecodeConfig` 覆盖签名、块长度、IHDR 边界和损坏输入；保留 `data[24]` / `data[25]` 的 bit depth / color type 检查，因为 `DecodeConfig` 不暴露这两个字段。
- **语言匹配**：`Catalog.Match("zh-CN", "en-US")` 对 `en-GB`、`zh-Hant-TW`、`fr-FR`、`en_US`、`en`、`zh`、`en-Latn-US` 的返回与旧实现一致；不再维护第二套 BCP 47 前缀解析。唯一差异是极端无效标签（如 `enwhatever`）现在回退到源语言 `zh-CN`，真实系统语言不会产生这种输入。
- **系统语言**：`Env().Locale()` 与旧 `PreferredLanguage()` 都按用户语言而不是 app 强制语言读取；启动时 `applyAppLanguage` 仍按存储设置决定是否 `SetLocale`。

## 逐模块结论

### 1. 剪贴板读写与前台应用

**保留。** `internal/native/macos/pasteboard.go` 同步读取指定格式、写回后立即发送 Cmd+V，并在 watcher 线程复制读取瞬间的前台应用。NSGo 的 `core.ReadClipboardItems` / `WriteClipboardItems` / `WriteClipboardFiles` 是异步命令，读取全部格式并带配额，写回完成时机不与现有 `SendPaste` 对齐，会产生 Cmd+V 与写入的竞态；`desktop.FrontmostApp` 由 Env 信号驱动，可能晚于粘贴板变化。两者都不能完整替代当前同步管线。

**保留。** `internal/clipboard` 的去重、敏感内容识别、回环 guard、采集策略是业务规则；NSGo 不提供剪贴板历史语义。`internal/keystroke` 使用 purego 调 CGEvent 注入按键，NSGo 没有全局按键注入 API。

### 2. 全局快捷键与录制

**保留。** `internal/native/macos/hotkey.go` 是基于 Carbon 的全局热键管理器，要求逐键同步返回注册错误、支持单键解绑/暂停、owner 生命周期和关闭顺序。NSGo `core.RegisterHotKey` 只能随 owner scope 清理，`HotKey.State()` 为异步状态，无法表达现有错误返回和临时暂停语义。

**保留。** `settings_shortcut_recorder.go` / `shortcut_session.go` 用 NSEvent 本地监听录制组合键，录制期间暂停全局热键、失焦取消、支持单键和多修饰键展示。NSGo 没有快捷键录制组件；`core.KeyLabel` 的键名顺序、空格和命名与现有 UI 不一致，替换会改变可见样式。

**保留。** `shortcut_keys.go`、`panel_shortcuts.go`、`panel_shortcut_keys.go` 及设置页快捷键录制控件负责 AppKit key code 映射、窗口快捷键动态分派与快捷键帮助弹层，属于原生交互，NSGo 无对应 UI 能力；原按住 Command 的 `key_hint.go` 已随 Hints 在 2026-12-25 移除，不再保留。

### 3. 面板、Popover、表格与通知

**保留。** `panel.go`、`panel_nav.go`、`panel_placement.go`、`preview.go`、`popover.go`、`table*.go`、`notice_*` 构建非激活 `NSPanel`、自定义 NSPopover、`NSTableView` 行绘制、键盘导航和通知卡片。项目已有统一的 `popover.go`、`transition.go` 与 `base/toast.Manager`；NSGo 通用组件无法在保持非激活面板、失焦隐藏、行高测量、拖出和原生动画的前提下完整替换。

**保留。** `panel_placement.go` 在 show 时同步读取 `NSScreen` 几何与鼠标位置；`desktop.Monitors` / `CursorPoint` 是信号或异步回调，不能在同一帧内完成定位。`sound.go` 的 `NSSound` 复制提示音没有 NSGo 对应 API。

### 4. 弹窗、文件面板与密码输入

**保留。** `dialogs.go`、`backup.go`、`group.go` 使用 `NSAlert` 同步 `runModal`、`accessoryView`、`NSSecureTextField`，并把面板层级压过非激活剪贴板面板。NSGo `core.ShowAlert` 只有 2–3 个按钮和 cancel/destructive 角色，没有 accessory view 或安全输入框；`PromptPassword`、`ConfirmDeleteGroup`、`ConfirmClearHistory` 的返回值被调用方同步使用，改成回调会重写整条业务流程。分组重命名已复用面板内 `NSPopover`，不再走 `NSAlert`。

**保留。** `file_panels.go` 的 `SavePanel` / `SaveBackupPanel` / `OpenBackupPanel` / `OpenDataDirectoryPanel` 复用 `NSSavePanel` 与 `NSOpenPanel` 实例，以 sheet 附着到触发窗口（偏好设置或剪贴板面板），无可附着窗口时回退 app-modal；使用 `UTType` 过滤扩展名、`suppressPanelBlur` 暂停面板隐藏，工作线程通过主线程桥接同步等待结果，主线程调用使用异步 completion。NSGo `SaveFile` 由框架自己写文件且异步，`PickFiles` / `PickDirectories` 异步并带安全书签语义，且每次调用都新建面板，不能在不改变备份导出/导入流程或触发窗口关系的情况下替换。`OpenURL` / `OpenPath` / `RevealPaths` 需要同步错误和多路径选择，NSGo 对应 API 为异步布尔/单文件语义。

### 5. 自动启动与权限

**保留。** `autostart.go` 用 SMAppService 读取状态，区分 `NotFound` 与失败，避免误 `unregister`；NSGo 的封装会忽略这类失败细节。`permission.go` / `permission_reset.go` 需要 `AXIsProcessTrusted` 同步状态、观察者回调与 TCC 重置；NSGo 权限 API 不提供等价的同步状态和重置路径。

### 6. Objective-C 桥接

**保留。** `objc.go` 的 `send` / `sel` / `sendSuper` / `nsString` / `goString` / CFString 转换带 SEL 缓存与 `objc_msgSendSuper2`，是 `internal/native/macos` 全部 AppKit 调用的叶子层。NSGo 公共 `apple` 包只导出 `NewBlock`、`NewBlockWithCleanup`、`OnMain`、`WithAutoreleasePool`，没有通用消息发送与类型转换 API；替换等于重写整个原生层。

### 7. 存储、图标与文件

**保留。** `internal/storage` 的图片/图标内容哈希命名、分片目录、原子写入、引用清理属于 2.0.0 数据契约；标准库已用于 PNG 解码、`golang.org/x/image/draw` 已用于缩放，没有重复的图像处理。`appicon.go` / `fileicon.go` / `trayicon.go` 依赖 `NSWorkspace` 图标、模板图与 AppKit 栅格化，NSGo 无图标 API。`windowstate.go` 是 JSON 文件状态，NSGo `Storage` 需要 Scope，不能直接替换。

### 8. 备份格式与加密

**保留。** `internal/backup` 的 `.ecopastebak` 明文 ZIP / 加密容器是 2.0.0 格式契约；ZIP 使用标准库，Argon2id 与 XChaCha20-Poly1305 使用 `golang.org/x/crypto`，流式写入、原地加密和认证标签布局已按格式固定。没有成熟库能在不改变归档字节布局的前提下替换。

### 9. 数据库、设置、日志

**保留。** `internal/database` 的 schema、FTS5 trigram、触发器、单写 worker 与合并事务是数据契约；`modernc.org/sqlite` 已是成熟驱动。`internal/settings/store.go` 的 `deepMerge` 只有十余行，语义是“只覆盖出现的字段、数组整体替换”；`mergo` 的零值与数组合并规则不同，替换会改变 patch 行为。`internal/logging` 已使用 `lumberjack` 做轮转，额外的 14 天保留和 20 个备份清理是按 mtime 的业务策略，不是重复的轮转实现。`writer_async.go` 为 slog 提供异步队列与退出路径，标准库没有等价物。

**保留。** `internal/boundedcache` 是带 evict 回调的 FIFO 有界缓存；`golang-lru` 等库的淘汰策略不同，替换会改变图标/缩略图缓存的生命周期。`internal/app/instance.go` 的 `flock` + `SIGUSR1` 单实例唤醒、`internal/app/formatBytes` 的 1024 进制单位格式，NSGo 均无对应 API；`humanize` 的输出单位与现有 UI 不一致。

### 10. i18n 目录、更新、菜单与托盘

**保留。** `internal/i18n` 直接解析本地嵌套 JSON 文案目录，语言标签匹配使用 NSGo CLDR；`go-i18n` 依赖已移除，不需要额外翻译库。`internal/update` 已使用 `core.CheckForUpdates` / `UpdaterStatus`，`internal/menu` 已使用 `desktop.MenuItem` / `locales.In`，`internal/app/tray_setup.go` 已使用 `desktop.TrayOptions`（含 `Template` 模板图）；这些没有重复实现。

### 11. 应用编排与 UI 视图

**保留。** `internal/app` 的启动、单实例、数据目录、备份编排、通知进度、窗口生命周期是产品业务；`internal/ui` 是 NSGo 视图状态与事件转发。它们不是平台能力重复，替换会破坏现有依赖方向（`cmd → app → 业务模块`，`native` 叶子层）。

## 验证与边界

本轮每个提交都先跑对应包的定向测试，再提交推送。最终工作区已执行以下完整检查并全部通过：

```bash
export PATH="$HOME/go/bin:/opt/homebrew/bin:$PATH"
gofmt -l $(git ls-files --cached --others --exclude-standard '*.go')
go vet ./...
go test ./...
CGO_ENABLED=1 go test -race ./...
nsgo check cmd/ecopaste
nsgo test cmd/ecopaste
nsgo build cmd/ecopaste
```

结果：`gofmt -l` 无输出；`go vet ./...` 通过；`go test ./...` 全部包通过；`go test -race ./...` 全部包通过；`nsgo check cmd/ecopaste` 通过（无 tsconfig，TSX 类型检查不适用）；`nsgo test cmd/ecopaste` 为 0 个场景、0 失败；`nsgo build cmd/ecopaste` 成功生成 `EcoPaste-2.0.0-macos_arm64` 与 DMG，只有未提供 `NSGO_UPDATES_KEY` 的 appcast 签名警告。`git diff --check` 通过，工作区无构建产物或临时文件残留。

已确认的边界：

- `go test` 下 `core.App().Version`、`core.App().Name` 为空；版本替换只影响运行时展示，不影响备份清单的 `AppVersion` 字段来源。
- `Env().Locale()` 依赖应用根已构建；`syncStoredSettings` 在 `Application.Run` 内、图已挂载后调用。
- Dock 的 `OnClosing` 只覆盖用户关闭设置窗口；程序化关闭和退出路径仍由 NSGo 窗口生命周期处理，需要真机回归确认图标恢复。
- `Catalog.Match` 对无效语言标签的回退与旧前缀实现不同，已在上文记录；真实系统语言和设置页可选值不受影响。
- 未做真实剪贴板跨应用粘贴、物理快捷键、VoiceOver、多屏/Spaces、真实网络卷和发布签名验收；这些仍按功能清单跟踪。

## 结论

本轮确认可完整替换且有明确收益的自定义实现共 6 项，均已单独提交并推送。其余自研代码集中在 NSGo 尚未覆盖的原生交互（同步粘贴、Carbon 热键、NSPanel/NSPopover、NSAlert accessory、文件面板层级）、2.0.0 数据契约（SQLite、备份格式、内容哈希）和产品业务编排，保留这些实现比增加适配层更简单、更可靠。
