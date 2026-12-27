# 微信输入法同步插件

通过 [wx-ime-sdk](https://github.com/mkdir700/wx-ime-sdk)（Go 模块 `github.com/mkdir700/wx-ime-sdk/go`，固定到提交 `48f55c99a8fa`）在 EcoPaste 中收发微信输入法的跨设备剪贴板内容，支持 macOS、Windows 和 Linux。

仓库在 `third_party/wx-ime-sdk/` 保存该版本 SDK 的本地补丁副本：上游唯一依赖 cgo/OpenSSL 的 `internal/protocol/identity.go`（secp128r1 身份生成、公钥读取和 ECDH）替换为纯 Go 实现，密钥仍为相同的 PKCS#8 PEM 格式，ECDH 输出也与 OpenSSL / Rust SDK 一致。因此插件不再需要 C 编译器、pkg-config 或 OpenSSL，三端都可用 `CGO_ENABLED=0` 构建；补丁说明见 `third_party/wx-ime-sdk/PATCHES.md`。

## 构建与本地安装

Windows、Linux、macOS 均使用 Go 1.24+，无需额外原生依赖：

```sh
# 在仓库根目录构建宿主平台本地插件包（输出到 build/plugins/packages/）
task plugins

# 或直接运行构建脚本（Windows 也可用 go run）
go run ./scripts/pluginbuild build
```

`task plugins` 会按宿主 `GOOS/GOARCH` 构建到 `build/plugins/.stage/wechat-ime/`，并打包为 `build/plugins/packages/plugin-wechat-ime-<version>.zip` 与 `.sha256`。随后在开发版 EcoPaste「设置 → 插件」的插件目录中点击「安装」，手动启用并确认权限即可使用。开发环境只读取本地插件包，不依赖线上资源；正式版的线上插件分发尚未开放。

如需只构建指定平台入口到指定目录：

```sh
scripts/build-plugin-target.sh wechat-ime windows amd64 0 build/plugins/wechat-ime
scripts/package-plugin.sh wechat-ime 0.1.0 build/plugins/wechat-ime build/plugins/packages windows/amd64
```

当前阶段不包含 Release 发布流程。

## 行为

- 插件身份（私钥、设备 Uin）保存在宿主注入的插件数据目录下的 `wetype/`，设备名仅在首次创建身份时生效。
- 配对通过 `pair` 命令提交 6 位配对码，后台等待对方确认；`status` 查看配对状态与设备，`cancel-pairing` 取消等待。
- 已配对后：宿主剪贴板出现新的文本（以及带 `imagePath` 的图片事件）时通过 SDK 发送；`send` 命令在未配对时返回冲突错误，不会入队。
- 插件轮询到远端内容后通过宿主 `host.clipboard.write` 写入 EcoPaste 历史与系统剪贴板，成功后再 `Acknowledge`；`Acknowledge` 失败时保留已投递标记并按轮询间隔只重试确认，不会重复写剪贴板。
- 忽略来源为 `plugin:wechat-ime` 的剪贴板事件，避免自己写入的内容再次发回形成循环；`ErrOutcomeUnknown` 明确不自动重试，避免重复发送。
- 所有 SDK 调用、配对和重试均在插件进程内完成；配置项与权限声明见 `plugin.json`，入口声明覆盖 macOS、Windows、Linux 的 amd64 与 arm64。

## 验证边界

已覆盖：配置解析、错误映射、事件过滤与合并、配对参数校验、状态输出、收据确认重试、未配对发送拒绝、关闭时等待配对协程、manifest 契约、纯 Go secp128r1 与 OpenSSL 生成向量的公钥/ECDH 兼容测试、OpenSSL 对纯 Go 生成私钥的 `pkey -check` 验证、`go test`、`go vet` 与 Windows/Linux/macOS 目标构建。未覆盖：与真实微信输入法账号的配对/收发及跨设备同步，需要在真实客户端环境中手工联调。