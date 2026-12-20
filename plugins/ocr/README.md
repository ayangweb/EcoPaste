# 图片文字识别（OCR）插件

实现 `ocr` 能力（`ocr.recognize`，参数 `{imagePath, languages?}`，返回 `{text, blocks?, provider?}`）。OCR 与微信输入法插件一样是**安装式官方插件**：在 EcoPaste「设置 → 插件」中安装并启用后，复制图片会在后台自动识别并写入搜索索引（历史图片会自动回填）；安装后仍需手动启用并确认权限。

## 构建与本地安装

- 在仓库根目录执行 `task plugins`：按宿主 `GOOS/GOARCH` 构建到 `build/plugins/.stage/ocr/`，并打包为 `build/plugins/packages/plugin-ocr-<version>.zip` 与 `.sha256`。打包脚本校验 manifest 的 id/version 与当前平台入口存在且非空，不要求本地同时产出其他平台。
- 开发版 EcoPaste 只读取本地插件包目录，在「设置 → 插件」插件目录点击「安装」即可；生产模式线上分发尚未开放。
- `plugin.json` 的 `entry` 是平台到二进制路径的映射；完整发布时可携带 macOS arm64/amd64（Vision 原生）、Linux amd64/arm64 与 Windows amd64/arm64（非 macOS 使用第三方 HTTP 服务）入口。当前阶段不包含 Release 发布流程。

## 两种识别方式

1. **系统原生 OCR（macOS）**：通过 cgo 调用 Apple Vision（`VNRecognizeTextRequest`，accurate 级别、语言纠正、按行返回文本），不引入第三方依赖。`provider=auto` 时 macOS 自动选它；`provider=native` 可强制使用。非 macOS 或 `CGO_ENABLED=0` 构建返回明确的不可用错误。
2. **第三方 OCR 服务**：声明式 HTTP 适配器，不绑定具体服务商。

## 第三方 OCR 配置

| 配置项 | 说明 |
| --- | --- |
| `provider` | `auto` / `native` / `remote` |
| `languages` | 逗号分隔的语言代码，默认 `zh-Hans,en-US`；请求参数 `languages` 可覆盖 |
| `endpoint` | 完整请求地址，支持占位符 |
| `method` | `POST`（默认）或 `PUT` |
| `bodyFormat` | `json`（默认）、`form`（x-www-form-urlencoded）或 `multipart` |
| `headers` | JSON 对象，如 `{"Authorization":"Bearer {{apiKey}}"}` |
| `query` | JSON 对象，追加为 URL 查询参数 |
| `bodyTemplate` | JSON 对象模板；字符串值中可放占位符。`json` 格式留空时默认 `{"imageBase64":"{{imageBase64}}","mimeType":"{{imageMIME}}","languages":"{{languages}}"}` |
| `responseTextPath` | 响应文本的点分路径，支持数组下标与 `*` 通配，如 `responses.0.fullTextAnnotation.text`、`blocks.*.text` |
| `responseErrorPath` | 可选；提取到非空值即作为服务端错误返回 |
| `apiKey` | 密码类型字段，通过 `{{apiKey}}` 注入 |
| `timeoutSec` | 请求超时，5–120 秒，默认 20 |

可用占位符：`{{imageBase64}}`（标准 Base64）、`{{imageDataURL}}`（`data:<mime>;base64,...`）、`{{imageMIME}}`、`{{imagePath}}`、`{{languages}}`（逗号连接）、`{{language}}`（首个语言）、`{{apiKey}}`。未知占位符会在发起请求前报错。

请求约束：图片不超过 32 MiB；响应不超过 4 MiB；仅允许 http/https；不跟随重定向（避免把认证头带到其他主机）；非 2xx 状态会截取响应前 400 字返回错误。

### 示例

**Google Cloud Vision（JSON，key 放在地址查询参数）**

```json
{
  "provider": "remote",
  "endpoint": "https://vision.googleapis.com/v1/images:annotate?key={{apiKey}}",
  "method": "POST",
  "bodyFormat": "json",
  "bodyTemplate": "{\"requests\":[{\"image\":{\"content\":\"{{imageBase64}}\"},\"features\":[{\"type\":\"TEXT_DETECTION\"}]}]}",
  "responseTextPath": "responses.0.fullTextAnnotation.text",
  "responseErrorPath": "error.message",
  "apiKey": "YOUR_KEY"
}
```

**OCR.space（multipart 表单）**

```json
{
  "provider": "remote",
  "endpoint": "https://api.ocr.space/parse/image",
  "bodyFormat": "multipart",
  "headers": "{\"apikey\":\"{{apiKey}}\"}",
  "bodyTemplate": "{\"base64Image\":\"{{imageDataURL}}\",\"language\":\"{{language}}\",\"OCREngine\":\"2\"}",
  "responseTextPath": "ParsedResults.*.ParsedText",
  "responseErrorPath": "ErrorMessage",
  "apiKey": "helloworld"
}
```

**百度 OCR 通用文字识别（form 表单，自动 URL 编码）**

```json
{
  "provider": "remote",
  "endpoint": "https://aip.baidubce.com/rest/2.0/ocr/v1/general_basic?access_token={{apiKey}}",
  "bodyFormat": "form",
  "bodyTemplate": "{\"image\":\"{{imageBase64}}\",\"language_type\":\"CHN_ENG\"}",
  "responseTextPath": "words_result.*.words",
  "responseErrorPath": "error_msg",
  "apiKey": "YOUR_ACCESS_TOKEN"
}
```

需要签名或异步轮询的服务（如 Azure Read、腾讯云签名接口）建议通过自建代理转成上述简单同步 JSON 接口，或后续扩展适配器。

## 历史图片后台 OCR 与搜索

启用 OCR 插件后，EcoPaste 每次复制图片会在后台队列中异步调用 `ocr.recognize`（单工作线程、45 秒超时、最多保留前 16000 个字符），把识别结果写入该历史图片的搜索文本，不修改更新时间；随后在剪贴板面板搜索关键字即可命中该图片。应用启动时或启用/配置 OCR 插件后，还会自动扫描此前没有搜索文本的历史图片并逐张回填索引（按新到旧分页处理，新复制的图片优先识别）。识别任务运行在常驻的 OCR 插件进程内，宿主不会为每张图片启动新进程，队列满或插件未启用时静默跳过，不影响剪贴板采集。

## 构建与测试

```sh
cd plugins/ocr
CGO_ENABLED=1 go test ./...      # 包含 macOS Vision 对空白图片的真实调用
CGO_ENABLED=1 go build -o ../../cmd/ecopaste/resources/plugins/ocr/ocr .
cp plugin.json ../../cmd/ecopaste/resources/plugins/ocr/plugin.json
```

或在仓库根目录执行 `task plugins` / `task plugins-test`。

## 验证边界

已覆盖：模板渲染与未知占位符报错、JSON/form/multipart 请求构造、认证头/查询/body 占位符替换、嵌套与通配响应提取、错误路径、HTTP 错误与重定向、配置校验、provider 选择、manifest 契约，以及 macOS Vision 原生调用链路。未覆盖：使用真实付费账号调用各家第三方服务（实现通过本地 httptest 服务验证协议形状），以及设置页插件配置表单与命令按钮（待后续接入）。
