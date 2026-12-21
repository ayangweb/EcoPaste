# 微信输入法同步插件

通过 [wx-ime-sdk](https://github.com/mkdir700/wx-ime-sdk)（Go 模块 `github.com/mkdir700/wx-ime-sdk/go`，固定到提交 `48f55c99a8fa`）在 EcoPaste 中收发微信输入法的跨设备剪贴板内容。

## 构建与本地安装

需要 cgo、C 编译器、pkg-config 和带 secp128r1 的 OpenSSL：

```sh
# macOS 依赖
brew install openssl@4 pkg-config

# 在仓库根目录构建宿主平台本地插件包（输出到 build/plugins/packages/）
task plugins
```

`task plugins` 会按宿主 `GOOS/GOARCH` 构建到 `build/plugins/.stage/wechat-ime/`，并打包为 `build/plugins/packages/plugin-wechat-ime-<version>.zip` 与 `.sha256`。随后在开发版 EcoPaste「设置 → 插件」的插件目录中点击「安装」，手动启用并确认权限即可使用。开发环境只读取本地插件包，不依赖线上资源；正式版的线上插件分发尚未开放。

如需只构建宿主平台入口到指定目录：

```sh
scripts/build-plugin-target.sh wechat-ime darwin arm64 1 build/plugins/wechat-ime
scripts/package-plugin.sh wechat-ime 0.1.0 build/plugins/wechat-ime build/plugins/packages darwin/arm64
```

当前阶段不包含 Release 发布流程。

## 行为

- 插件身份（私钥、设备 Uin）保存在宿主注入的插件数据目录下的 `wetype/`，设备名仅在首次创建身份时生效。
- 配对通过 `pair` 命令提交 6 位配对码，后台等待对方确认；`status` 查看配对状态与设备，`cancel-pairing` 取消等待。
- 已配对后：宿主剪贴板出现新的文本（以及带 `imagePath` 的图片事件）时通过 SDK 发送；`send` 命令在未配对时返回冲突错误，不会入队。
- 插件轮询到远端内容后通过宿主 `host.clipboard.write` 写入 EcoPaste 历史与系统剪贴板，成功后再 `Acknowledge`；`Acknowledge` 失败时保留已投递标记并按轮询间隔只重试确认，不会重复写剪贴板。
- 忽略来源为 `plugin:wechat-ime` 的剪贴板事件，避免自己写入的内容再次发回形成循环；`ErrOutcomeUnknown` 明确不自动重试，避免重复发送。
- 所有 SDK 调用、配对和重试均在插件进程内完成；配置项与权限声明见 `plugin.json`。

## 验证边界

已覆盖：配置解析、错误映射、事件过滤与合并、配对参数校验、状态输出、收据确认重试、未配对发送拒绝、关闭时等待配对协程、manifest 契约、cgo 编译与 `go test`、`go vet`。未覆盖：与真实微信输入法账号的配对/收发及跨设备同步（依赖待完善的 Windows 端代码，留到第四阶段联调）。
