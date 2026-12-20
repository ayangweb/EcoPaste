# 微信输入法同步插件

通过 [wx-ime-sdk](https://github.com/mkdir700/wx-ime-sdk)（Go 模块 `github.com/mkdir700/wx-ime-sdk/go`，固定到提交 `48f55c99a8fa`）在 EcoPaste 中收发微信输入法的跨设备剪贴板内容。

## 构建

需要 cgo、C 编译器、pkg-config 和带 secp128r1 的 OpenSSL：

```sh
# macOS（宿主机开发构建到 build/plugins/wechat-ime）
brew install openssl@4 pkg-config
scripts/build-plugin-target.sh wechat-ime darwin arm64 1 build/plugins/wechat-ime
cp plugin.json build/plugins/wechat-ime/plugin.json
```

或在仓库根目录执行 `task plugins` 同时构建两个插件。开发调试时设置 `ECOPASTE_PLUGINS_DIR=build/plugins` 作为插件发现目录；正式使用时在 EcoPaste「设置 → 插件」中点击「安装」，应用会从 GitHub Release `plugins/wechat-ime/vX.Y.Z` 下载、校验并安装到用户插件目录。

## 发布

```sh
git tag plugins/wechat-ime/v0.1.0
git push origin plugins/wechat-ime/v0.1.0
```

推送后 `.github/workflows/plugin-release.yml` 会构建 macOS arm64/amd64 产物，生成 `plugin-wechat-ime-<version>.zip` 与 `.sha256`，并创建独立于应用本体的 GitHub Release。版本号必须与 `plugin.json` 的 `version` 一致。

## 行为

- 插件身份（私钥、设备 Uin）保存在宿主注入的插件数据目录下的 `wetype/`，设备名仅在首次创建身份时生效。
- 配对通过 `pair` 命令提交 6 位配对码，后台等待对方确认；`status` 查看配对状态与设备，`cancel-pairing` 取消等待。
- 已配对后：宿主剪贴板出现新的文本（以及带 `imagePath` 的图片事件）时通过 SDK 发送；插件轮询到远端内容后通过宿主 `host.clipboard.write` 写入 EcoPaste 历史与系统剪贴板，成功后再 `Acknowledge`，失败时保留待确认收据并按轮询间隔重试。
- 忽略来源为 `plugin:wechat-ime` 的剪贴板事件，避免自己写入的内容再次发回形成循环；`ErrOutcomeUnknown` 明确不自动重试，避免重复发送。
- 所有 SDK 调用、配对和重试均在插件进程内完成；配置项与权限声明见 `plugin.json`。

## 验证边界

已覆盖：配置解析、错误映射、事件过滤与合并、配对参数校验、状态输出、manifest 契约、cgo 编译与 `go test`、`go vet`。未覆盖：与真实微信输入法账号的配对/收发及跨设备同步（依赖待完善的 Windows 端代码，留到第四阶段联调）。
