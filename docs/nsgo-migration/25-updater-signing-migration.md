# 25 · NSGo v0.7.0 内置更新器、签名与迁移

> 核实日期：2026-12-18。依据 NSGo v0.7.0 官方文档、源码与项目当前实现；未生成、替换或读取任何真实私钥（本地未设置 `NSGO_UPDATES_KEY`，`cmd/ecopaste/nsgo.yaml` 的 `updates.key` 保持原值）。
> 相关记录：[07-nsgo-upgrade-log.md](./07-nsgo-upgrade-log.md)、[platforms/macos.md](../platforms/macos.md)、[05-risk-register.md](./05-risk-register.md)。

## 1. 结论摘要

| 问题 | 结论 |
| --- | --- |
| 旧公钥/私钥与签名配置是否仍有效 | **有效，可原样沿用。** v0.7.0 的 `updatekey` 仍以 Ed25519 32 字节公钥（base64）和 32 字节 seed 私钥（base64）为基础。现有 `updates.key`（`ubRh/ZdLbV8yDhAmBvjrH82ZJRpliuUs3zDQ2TPzQz0=`）和 GitHub Secret `NSGO_UPDATES_KEY` 都无需改动。 |
| 是否需要换密钥 | **不需要。** v0.7.0 新增了 `nsgo-update.yaml` 签名清单与可选的 `mldsa65-ed25519` 混合算法，默认仍接受原有 Ed25519 密钥；签名格式升级不要求重新生成密钥。只有主动迁移到混合算法时才需要新密钥对，不能把旧 Ed25519 密钥直接变成混合密钥。 |
| 已发布的 v2.0.0 macOS 用户能否升级 | **可以，但必须保持旧公钥、旧私钥和 `legacy_appcasts: true`。** v2.0.0 用 Sparkle 读取 `appcast-macos_<arch>.xml`；v0.7.0 发布时会在同路径继续写该 appcast 和新版 `SUPublicEDKey`，Sparkle 验证通过后安装首个 v0.7.0 版本，此后由内置更新器读取 `nsgo-update.yaml`。 |
| Windows 与 macOS 是否相同 | 更新清单与历史 appcast 的**密钥体系统一**：同一 `updates.key`/`NSGO_UPDATES_KEY` 为 `nsgo-update.yaml` 和旧 appcast 签名。平台安装信任另算：macOS 还校验 `codesign --verify --deep --strict`、Bundle ID、Team ID（有团队签名时）与更高 build；Windows 的 Authenticode 证书（`.pfx` 或 `sign_command`）用于应用/安装程序发布者签名，不是更新清单密钥。项目当前仅配置 macOS，不配置 Windows 证书。 |
| 将来需要换密钥时如何平滑升级 | 先发过渡版本，让新版同时信任新旧公钥（`updater.Configure` 的 `Keys` 同时列出新旧公钥，或在清单上同时附带新旧密钥签名）；旧版 Sparkle 只信任 Info.plist 中的旧 Ed25519 公钥，因此过渡期必须继续用旧密钥签 legacy appcast 并保留 `SUPublicEDKey`。现有密钥能满足当前需求，**现阶段不执行轮换**。 |

## 2. 新旧机制对比与证据

### 2.1 v0.6.0（v2.0.0 已发布实现）

- macOS 由 Sparkle.framework 更新，Windows 由 WinSparkle 更新，读取 `appcast-<target>.xml`。
- `nsgo.yaml` 的 `updates.key` 放 Ed25519 公钥，`NSGO_UPDATES_KEY` 放 Ed25519 私钥；`nsgo build` 用私钥给 appcast 中每个安装包写 `sparkle:edSignature`，并把公钥写入新应用 Info.plist 的 `SUPublicEDKey`。
- v2.0.0 线上资产包含 `appcast-macos_arm64.xml`、`appcast-macos_x64.xml`、DMG 和 SHA-256；更新 Feed 固定指向 `releases/latest/download/appcast-macos_<arch>.xml`（[v0.6.0 发布文档](https://github.com/nsgo-dev/nsgo/blob/v0.6.0/docs/public/zh/building/publishing.md)）。

### 2.2 v0.7.0（当前实现）

依据 NSGo v0.7.0 [更新架构文档](https://github.com/nsgo-dev/nsgo/blob/v0.7.0/docs/architecture/updates.md)、[发布文档](https://github.com/nsgo-dev/nsgo/blob/v0.7.0/docs/public/zh/building/publishing.md)、[updatekey 源码](https://github.com/nsgo-dev/nsgo/blob/v0.7.0/updater/updatekey/updatekey.go)与 [updates.go](https://github.com/nsgo-dev/nsgo/blob/v0.7.0/cmd/nsgo/updates.go)：

- 移除 Sparkle.framework 与 WinSparkle，桌面端改为 NSGo 内置 Go 更新器，通过应用自己的 HTTP 传输读取更新。
- 每个直接发布版本写出并整体签名的 `nsgo-update.yaml`：列出各平台安装包相对路径、大小、SHA-256、安装类型 `dmg`/`zip`/`setup`/`exe`/`deb`/`pacman`/`appimage`/`apk`，以及版本、build、说明与渠道。签名覆盖清单正文，包完整性由清单中的 SHA-256 与大小锁定。
- 密钥算法由 `updater/updatekey` 定义：
  - `ed25519`：公共 key 是 32 字节 Ed25519 公钥的 base64，私钥是 32 字节 seed 的 base64。**与 v0.6.0/Sparkle 相同**。
  - `mldsa65-ed25519`：可选的 ML-DSA-65 + Ed25519 混合密钥，文本前缀 `mldsa65-ed25519:`，两种签名都必须验证通过；由 `nsgo keygen -hybrid` 生成，并非默认强制。
- 清单 `signatures` 按密钥 ID（公钥 SHA-256 前 8 字节）列出签名；验证方要求**自己信任的每个密钥都有有效签名且至少有一个签名**，跳过不认识的密钥/算法，因此同一清单可同时服务信任旧密钥、新密钥或混合密钥的客户端。
- 更新运行时汇总：读取清单并验证清单签名；下载流式写盘并校验大小与 SHA-256；macOS 挂载 DMG、清理 quarantine、校验 `codesign --verify --deep --strict`、Bundle ID、Team ID（运行版本有 Team ID 时必须一致）、更高 `CFBundleVersion`，退出时由 helper 替换并重启；无法替换的只读/被 translocate 副本会打开下载页。
- 历史兼容：`updates.legacy_appcasts` 默认为 `true`，继续按原路径写出 Sparkle 格式 appcast（含 `sparkle:edSignature`），并在新版 Info.plist 中保留 `SUPublicEDKey`；该值缺失时 Sparkle 会拒绝安装。首次启动还会把 Sparkle 的 `SUEnableAutomaticChecks`、`SUAutomaticallyUpdate`、`NSGoReleaseChannel` 迁移到 `nsgo.pdater` 偏好；即使不迁移，也不影响首个版本的更新安装。

### 2.3 项目接入

- 依赖升级到 NSGo v0.7.0（`go.mod`），本地 CLI 同步 v0.7.0。
- `internal/update/update.go` 改为调用 `updater.Check(cx)`；其余下载、验证、安装、重启和自动检查均由 NSGo 负责。删除不再使用的 macOS `Activate` 调用与旧 Sparkle 更新文案；`internal/i18n` 通过 `nsgoi18n.SetApp(catalog)` 把应用语言目录注册给 NSGo，使内置更新提示跟随中英文切换。
- `cmd/ecopaste/nsgo.yaml` 保留原 `updates.key`，显式写入 `legacy_appcasts: true`，并在注释中标明不可在 v2.0.0 用户迁移前轮换密钥。
- `.github/workflows/check.yml`、`release.yml` 升级为安装 `nsgo@v0.7.0`；发布构建后校验两架构 `Info.plist` 的 `SUPublicEDKey` 等于 `updates.key`、`nsgo-update.yaml` 存在、legacy appcast 含 `sparkle:edSignature`，再运行 `nsgo publish preflight updates cmd/ecopaste` 核对清单签名、包摘要/大小及 appcast；上传资产补充 `nsgo-update.yaml` 与 `nsgo-update-notes-*.md`（当说明超过内联 4 KiB 限制时由 build 写出旁文件）。

## 3. 自定义更新界面（v0.7 “Your own update UI”）

NSGo v0.7.0 把更新界面与更新核心拆开：界面可以自绘，但**验证、下载、安装和重启仍走同一核心**，因此更换界面不改变签名机制、不需要新密钥。

- 默认路径：`updater.Check(cx)` 显示 NSGo 内置提示（标题/正文/按钮跟随语言目录；长说明以纯文本列出当前版本之后的各版本说明），用户选择更新后调用 `Download` 与 `Install`。
- 自定义 UI 无头 API（[publishing.md “自己的更新界面”](https://github.com/nsgo-dev/nsgo/blob/v0.7.0/docs/public/zh/building/publishing.md)）：
  1. `updater.Find(cx, background, func(u updater.Update) { ... })`：检查更新；`u.Found()`、`Version`、`Releases`（含各版本 `Notes`）、`Size`、`Page`。`Size == 0` 表示当前副本不自行安装（例如只读位置），应用应 `cx.OpenURL(u.Page, nil)`。
  2. 说明读取：内联说明直接可用；外部文件说明在 `updater.LoadNotes(cx, r.Notes, func(markdown, err))` 按需读取并校验摘要，可交给 `ui.TextView{Markdown: markdown}`（或 AppKit 原生渲染）。
  3. 下载：`updater.Download(cx, u, func(err error))`，进度通过 `updater.Status(cx)` 的 `Phase`（idle/downloading/ready/installing）、`Loaded`、`Total` 做响应式显示；核心同时更新任务进度。
  4. 安装：`updater.Install(cx, nil)` 立即安装并重启；`updater.InstallOnQuit(cx)` 在 `OnQuitRequest` 批准退出时安装（macOS 先暂存新 bundle，退出后交换）。`updater.Status` 跟踪状态，`updater.CapabilityOf(cx)` 查询副本更新能力，`SetAutomaticChecks`/`SetAutomaticDownloads`/`SetChannel`/`SetMirrors` 管理偏好。
  5. 运行时配置：在 `nsgo.Run` 前调用 `updater.Configure(updater.Config{...})`，可覆盖 build 注入的 `Feed`、`Feeds`、`Keys`（替换 build 公钥列表，因此轮换时要把新旧公钥都列入）、`Channels`、`Mirrors`、`Target`、`Schedule`、`Policy`。
- 安全边界：自定义界面不得绕过 `Download` 的大小/SHA-256 校验或自行解压/替换应用；所有包来源都在 `Find` 前通过清单签名验证，被篡改或未知密钥签名的清单不会给出可安装目标。
- 项目选择：EcoPaste 当前采用默认 `updater.Check` 提示，替代原来 Sparkle 原生窗口与自建 loading Toast 流程；不恢复独立 WebView/更新窗口。若产品以后要求完全自绘 AppKit 更新窗口，可按上述无头 API 接入，签名和密钥配置无需变化。

## 4. 密钥兼容性核实

1. **公钥**：`updater/updatekey.ParsePublic` 对无前缀文本按 Ed25519 解析，要求恰好 32 字节；项目现有 `updates.key` 是 32 字节 Ed25519 公钥（Sparkle `SUPublicEDKey` 格式），v0.7 可直接解析。
2. **私钥**：`ParseSecret` 对无前缀文本按 Ed25519 解析，要求恰好 32 字节 seed；v0.6 的 `NSGO_UPDATES_KEY` 保持原 secret 即可签 `nsgo-update.yaml` 与 legacy appcast，无需重新导格式。
3. **签名配置**：`nsgo.yaml` 的 `updates.key`、CI 的 `NSGO_UPDATES_KEY` 注入方式及 `nsgo build` 工作流不变；v0.7 签名清单与 appcast 都由同一把密钥完成。新增的实际要求是发布流程要上传新清单/说明并运行 `nsgo publish preflight updates`。
4. **混合密钥是可选升级**：`nsgo keygen -hybrid` 产生新的 ML-DSA-65 + Ed25519 密钥对，输出文本带 `mldsa65-ed25519:` 前缀；无法从旧 Ed25519 密钥派生，也不影响继续使用旧密钥。采用它属于密钥轮换决策，不是使用 v0.7 的前置条件。

## 5. 历史版本升级路径

已发布基线：`v2.0.0`（tag 指向 `9f10241e`，2026-12-15 发布），使用 NSGo v0.6.0 + Sparkle，线上有 `appcast-macos_arm64.xml` / `appcast-macos_x64.xml`。`v2.0.0` 之后 `master` 上的后续提交（含未发布的剪贴板修复与文档/CI 调整）尚未打新 tag，同样由 v0.6.0 构建的已发布客户端仍指 v2.0.0。

升级链路（首个包含 v0.7.0 的发布，例如 v2.0.1）：

1. `nsgo build` 使用未变的 `updates.key` 与 `NSGO_UPDATES_KEY`，在 `build/releases` 同时写出 `appcast-macos_<arch>.xml` 与 `nsgo-update.yaml`。
2. 新版 EcoPaste.app 的 Info.plist 继续写入 `SUPublicEDKey = updates.key`；Sparkle 会拒绝安装删掉或改动该 key 的新 bundle，因此 CI 增加逐架构校验。
3. 已安装 v2.0.0 的用户由 Sparkle 从 `releases/latest/download/appcast-macos_<arch>.xml` 检查更新，校验 `sparkle:edSignature` 通过后下载 DMG，校验新 bundle 的 EdDSA key 一致，并安装重启。
4. 新版本首次启动后，后续检查改由内置更新器读取 `releases/latest/download/nsgo-update.yaml`，验证清单签名、按 SHA-256/大小下载 DMG、codesign/Bundle ID/Team ID/build 校验后替换；Sparkle 的自动检查与下载偏好由 NSGo 迁移到自己的存储。
5. 需要保持：`updates.key` 不变、`NSGO_UPDATES_KEY` 不变、`legacy_appcasts: true`、发布资产同时含 DMG/SHA-256（两个架构）、两个 legacy appcast、`nsgo-update.yaml` 和 `nsgo-update-notes-*.md`。任何一项缺失都会让旧客户端无法发现或验证更新。
6. 失败情形：若轮换公钥或关闭 legacy appcasts，v2.0.0 Sparkle 会因 appcast 签名不匹配或新 bundle 缺少旧 `SUPublicEDKey` 而拒绝升级，旧用户停在原地，只能手动下载。因此**在 v2.0.0 用户全部迁移到内置更新器之前不能切换密钥或关闭 legacy appcasts**。
7. 上游 v0.7.0 的验证记录（[updates.md “Upgrade paths on real installs”](https://github.com/nsgo-dev/nsgo/blob/v0.7.0/docs/architecture/updates.md)）已用本地 feed 实测 v0.6.0 Sparkle 1.0.0 经 legacy appcast 升级到 v0.7 1.1.0，再由 1.2.0 的 `nsgo-update.yaml` 升级并保留 Sparkle 偏好。EcoPaste 侧仍需在真实 GitHub Release 上完成一次带 `NSGO_UPDATES_KEY` 的发布验收（本地无 secret，未执行）。

## 6. 跨平台更新与证书

| 层面 | macOS | Windows | Linux / Android |
| --- | --- | --- | --- |
| 清单与旧 appcast 签名密钥 | `updates.key` 公钥 / `NSGO_UPDATES_KEY` 私钥（Ed25519，或可选混合） | 同一套密钥与格式（v0.7 文档明确同一 `nsgo-update.yaml` 服务全桌面端） | 同上 |
| 包完整性 | 清单签名 + 大小/SHA-256 + `codesign --verify --deep --strict` + 同 Bundle ID + 同 Team ID（有 Team ID 时）+ 更高 build | 清单签名 + 大小/SHA-256；setup 版以 `/S /RELAUNCH` 静默升级，便携版原子替换 exe | 清单签名 + 大小/SHA-256；经 `pkexec dpkg`/`pacman` 或包安装器 |
| 发布者身份签名 | `sign.identity`（Developer ID Application，可选 `notarize`）；当前 v2.0.0 为临时签名，无 Team ID，更新校验按 Bundle ID 匹配 | `sign.certificate`（`.pfx`，Go 内签名）或 `sign_command`（如 `signtool`）；可选，用于 SmartScreen/发布者身份，不是更新验证密钥 | Linux 包签名/仓库策略另属发行通道 |
| 适配包 | `EcoPaste-<ver>-macos_arm64.dmg`、`EcoPaste-<ver>-macos_x64.dmg` | `setup` 或 `exe` 目标（当前项目未构建 Windows） | 对应 deb/pacman/appimage/apk（当前未构建） |

对 EcoPaste 的直接影响：

- 当前 `cmd/ecopaste/nsgo.yaml` 未设置 `sign.identity`/`notarize`，所以 macOS 发布是 ad hoc 签名，更新器校验 Bundle ID 与更高 build（没有 Team ID 可比较）。如果以后改为 Developer ID + 公证，新旧版本必须使用同一 Team ID 的证书签名；签名证书与更新清单密钥是两套独立凭据，都需要妥善保管但互不替代。
- 未来新增 Windows 目标时，不需要新的“更新密钥”；继续使用同一 `updates.key` 与 `NSGO_UPDATES_KEY` 签 manifest/legacy appcast，另按需配置 Authenticode 证书和 CI secret（`NSGO_CERTIFICATE_PASSWORD` 或 `sign_command` 所需凭据）。不要复用 macOS 更新私钥作为 Windows 代码签名证书。

## 7. 如果将来必须轮换密钥

当前无轮换必要。若未来因泄露、合规或采用 ML-DSA-65 混合密钥需要轮换，按以下顺序，避免旧版客户端失联：

1. **不直接把 `updates.key` 换成新钥。** 先发一个过渡版本，其 Info.plist 的 `SUPublicEDKey` 仍为旧公钥，所以旧版 Sparkle 能安装它；同时该过渡版本的内置更新器要能信任旧、新两把公钥。v0.7 的 `nsgo.yaml` 只接受单公钥，可用 `updater.Configure(updater.Config{Keys: []string{old, new}})` 在 `nsgo.Run` 前替换信任列表（或构建时在 manifest 同时携带新旧签名并由新钥签名后续版本，但旧客户端的 `SUPublicEDKey` 只认旧钥）。
2. **清单双签**：`NSGO_UPDATES_KEY` 支持空格分隔多个私钥，`nsgo build`/`nsgo sign updates` 会用其中每个密钥给 `nsgo-update.yaml` 签名（其中一个必须是当前 `updates.key` 对应的私钥），`signatures` 会累加；旧 appcast 仍由旧 Ed25519 私钥签。
3. **保留 legacy 过渡期**：在过渡版本发布后至少再发布一个由新钥签名 `nsgo-update.yaml`、旧钥继续签 legacy appcast 的版本，让老客户端先经旧 appcast 升到信任双公钥的过渡版，再升到新钥版本；随后切 `updates.key` 为新公钥并保持 `legacy_appcasts: true` 直到 Sparkle 用户清零。
4. **最后才关闭 legacy appcasts** 并停止使用旧钥；切勿生成、轮换或替换密钥作为普通依赖升级的一部分（本次已禁止）。
## 8. NSGo v0.7.0 macOS 清单读取缺少 HTTP 客户端与临时传输（2026-12-26）

- **现象**：macOS 版 2.1.0–2.3.0（均依赖 NSGo v0.7.0）点击“检查更新”立即弹出“无法检查更新 / 检查更新时出错，请稍后再试。”，日志固定为 `updater: updates: https://github.com/ayangweb/EcoPaste/releases/latest/download/nsgo-update.yaml: updater: no HTTP client`；同一版本 Windows 不受影响。
- **根因（NSGo v0.7.0 源码）**：
  - `internal/platform/updatedownload/http.go` 的 `Get` 读取清单时要求 `driver.UpdateHTTP()`、`imageload.HTTPNoRedirect` 或 `imageload.HTTP` 至少有一个非空，否则返回 `updater: no HTTP client`。
  - `internal/platform/macos/updates.go` 的 `startUpdater` 在可检查更新时只调用 `apple.EnableHTTPToFile()`，它只设置下载包用的 `imageload.HTTPToFile*`，不设置读清单用的 `imageload.HTTP`/`HTTPNoRedirect`；后者只由 `apple.EnableHTTP` 安装，而 `EnableHTTP` 仅在启用 NSGo 图像、音频、通知、画布等媒体服务时被调用（`internal/platform/macos/services_enabled.go`）。
  - EcoPaste macOS 使用纯 AppKit 工具栏/托盘与自建剪贴板，没有启用上述任何 NSGo 媒体服务，因此 `imageload.HTTP` 始终为 nil，检查更新必然失败。
- **上游状态**：NSGo 已将 `EnableHTTPToFile` 替换为 `EnableUpdateHTTP`（内部调用 `enableHTTP()` 一并安装两种客户端），在 v0.7.1-nightly.20261223 及之后可用；截至 2026-12-26 最新正式版仍为 v0.7.0。`AGENTS.md` §4 与平台规则禁止依赖 nightly/伪版本，因此不升级依赖。
- **EcoPaste 临时方案**（仅 darwin，Windows/Linux 不变）：
  - `internal/native/macos/updater_http.go`：用 NSURLSession 实现 `core.SetUpdaterHTTP` 要求的 GET 契约——发 `header`、不跟随重定向（3xx 返回状态与 `Location`，由 NSGo 的 `FollowHTTPSRedirects` 校验并逐跳重试）、200/206 写 body 并按块回报 progress，其他状态只返回状态/头；响应完成或失败后释放任务，`ctx` 取消时 `cancel` 任务并等回调结束后返回 `ctx.Err()`。使用 ephemeral 会话（禁缓存、禁 Cookie、请求超时 30s、走系统代理），`NSURLSessionDataDelegate` 方法通过 `purego` 注册并在 `willPerformHTTPRedirection` 中取消重定向。
  - `internal/update/updater_http_darwin.go` 的 `ConfigureUpdaterHTTP()` 调用 `core.SetUpdaterHTTP(macos.UpdaterHTTP)`；`cmd/ecopaste/main_darwin.go` 在 `nsgo.Run` 之前调用，确保早于 `nsgo.Run` 启动的自动检查。
- **验证**：`internal/native/macos/updater_http_test.go` 覆盖 200 状态/头/body/进度、302 不跟随、404 不写 body、`ctx` 超时取消；另以真实 GitHub 清单实测 `releases/latest/download/nsgo-update.yaml` 的 302→302→200 链路并经系统代理读回完整清单。用 `nsgo build -id com.ayangweb.eco-paste.dev` 构建的开发版点击托盘“检查更新…”返回“已是最新版本（EcoPaste 2.3.0）”，日志无 `updater:` 报错，`nsgo.updater` 的 `checked`/`last-check`/`accepted` 同步更新。
- **移除条件**：`go.mod` 升级到包含 `EnableUpdateHTTP` 的 NSGo 正式版（≥ v0.7.1）后，删除 `internal/native/macos/updater_http.go`、`updater_http_test.go`、`internal/update/updater_http_darwin.go` 及 `main_darwin.go` 中的调用与 `docs/platforms/macos.md` 对应说明，并回归检查更新。
- **用户影响**：已发布的 macOS 2.1.0–2.3.0 自带旧更新器，无法通过自动更新拿到本修复；需手动下载安装首个包含修复的版本一次，之后内置更新恢复正常（已写入 Changelog 升级说明）。
