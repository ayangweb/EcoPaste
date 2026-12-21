# EcoPaste Plugin SDK (`pkg/pluginapi`)

此模块是 EcoPaste 插件系统的独立 Go SDK，供插件作者在自己的仓库中引用：

```go
module example.com/my-plugin

require github.com/ayangweb/EcoPaste/pkg/pluginapi v0.0.0
```

开发阶段可使用 `replace github.com/ayangweb/EcoPaste/pkg/pluginapi => ../EcoPaste/pkg/pluginapi`，正式发布后使用对应 tag 版本。

## 最小插件

```go
package main

import (
	"context"
	"log"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

func main() {
	server := pluginapi.NewServer("My Plugin", "1.0.0", pluginapi.Handlers{
		Initialize: func(ctx context.Context, p pluginapi.InitializeParams) (pluginapi.InitializeResult, error) {
			// p.Plugin.DataDir 可用于存放插件私有数据
			return pluginapi.InitializeResult{}, nil
		},
		Command: func(ctx context.Context, name string, input map[string]any) (pluginapi.CommandResult, error) {
			if err := server.Notify(ctx, pluginapi.NotifyParams{Title: "Hello", Message: "from plugin"}); err != nil {
				return pluginapi.CommandResult{}, err
			}
			return pluginapi.CommandResult{Message: "done"}, nil
		},
		OnClipboardChanged: func(ctx context.Context, e pluginapi.ClipboardChangedParams) {
			log.Printf("clipboard: %s", e.Kind)
		},
	})
	if err := server.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
}
```

插件目录需要 `plugin.json`（字段见 EcoPaste 仓库 `docs/nsgo-migration/26-plugin-system.md`），`entry` 指向编译出的可执行文件。宿主通过环境变量告知：

| 环境变量 | 含义 |
| --- | --- |
| `ECOPASTE_PLUGIN_ID` | 插件 ID |
| `ECOPASTE_PLUGIN_VERSION` | 插件版本 |
| `ECOPASTE_PLUGIN_DIR` | 插件目录（manifest 所在目录） |
| `ECOPASTE_PLUGIN_DATA_DIR` | 插件可写数据目录（与 `InitializeParams.Plugin.DataDir` 一致） |
| `ECOPASTE_PLUGIN_PROTOCOL` | 宿主实现的协议版本 |
| `ECOPASTE_HOST_VERSION` | 宿主应用版本 |
| `ECOPASTE_HOST_LOCALE` | 宿主界面语言 |

## 通信约定

- 宿主与插件通过 stdin/stdout 交换 **NDJSON 格式的 JSON-RPC 2.0** 消息，每行一条；单条消息不超过 32 MiB（`MaxMessageBytes`）。
- **不要向 stdout 打印日志**，日志写 stderr（宿主会重定向到 `<LogDir>/<id>.log`）。
- 宿主发起的方法：请求 `plugin.initialize`、`plugin.ping`、`plugin.shutdown`、`plugin.command`、`ocr.recognize`；通知 `plugin.exit`、`config.changed`、`clipboard.changed`。
- 插件通过 `Server` 提供的方法调用宿主：
  - `WriteClipboard(ctx, ClipboardWriteParams{Text?, ImageBase64?, ImagePath?})` — 需要 `clipboard.write`
  - `Notify(ctx, NotifyParams{Kind, Title, Message})` — 需要 `notifications`
  - `GetConfig(ctx)` — 读取当前配置
  - `StorageGet/StorageSet/StorageDelete` — 需要 `storage`
  - `OnClipboardChanged` 回调 — 需要 `clipboard.read`
- 未授权调用会返回 `*pluginapi.RPCError`，`Code == CodePermissionDenied (-32001)`。宿主在 `plugin.initialize` 成功完成前会拒绝插件发起的所有宿主请求（`CodeUnavailable`）。

## Handlers

| 字段 | 说明 |
| --- | --- |
| `Initialize` | 握手（宿主默认 10s 超时）；可读取 `Permissions`、`Config`、`Plugin`、`Host`、`Locale`。可省略；返回零值即可使用默认名称/版本与当前协议版本。 |
| `Shutdown` | 退出前清理（宿主默认 2s 优雅关闭超时，超时会被强杀）。 |
| `Command` | 执行 manifest `commands` 中声明的命令；`input` 已按 `inputs` schema 规范化。 |
| `OCRRecognize` | 提供 `ocr` 能力时响应 `ocr.recognize`；入参 `{imagePath, languages?}`，返回 `{text, blocks?, provider?}`。 |
| `OnClipboardChanged` | 剪贴板变化通知（仅当 manifest 声明 `clipboard.read`）。 |
| `OnConfigChanged` | 配置更新后推送的新配置。 |
| `Methods` | 自定义方法表：`map[string]Handler`，`Handler` 签名 `func(ctx context.Context, params json.RawMessage) (any, error)`。 |

## 错误处理

返回 `pluginapi.NewError(code, message)` 或 `pluginapi.Errorf(code, format, args...)`，宿主会原样得到错误码与消息。未捕获的 panic 会被 SDK 恢复并返回 `CodeInternalError`，但插件进程退出后仍会被宿主重启，请避免依赖 panic 控制流程。

## 协议版本

`ProtocolVersion` 当前为 `1`。宿主在 `plugin.initialize` 中协商版本，插件返回的 `ProtocolVersion` 必须与宿主兼容（同一主版本）；否则握手失败。请勿省略协议校验，新协议版本会提升主版本号。