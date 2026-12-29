# macOS 无付费证书代码签名与权限跨版本保留

## 背景

macOS 正式版此前一直使用 ad-hoc 签名（`codesign --sign -`）。ad-hoc 签名没有稳定的证书身份，系统为它生成的指定要求（designated requirement，简称 DR）是构建产物的 `cdhash`：任何代码或资源变化都会改变 `cdhash`，因此每次升级安装新版本后，系统都视为不同的代码身份，已经授予的辅助功能与完全磁盘访问权限全部失效，用户必须重新授权。

本轮目标是在**不购买 Apple Developer Program 会员、不使用 Developer ID 证书**的前提下，用固定签名身份让连续版本拥有同一个 DR，使 TCC 权限在升级后继续有效，同时不改变现有安装、启动、更新和发布流程。

## 调研结论

### macOS 如何识别应用与校验权限

- Apple [TN3127: Inside Code Signing: Requirements](https://developer.apple.com/documentation/technotes/tn3127-inside-code-signing-requirements) 说明，系统的代码身份由代码签名和 designated requirement 决定，而不是由应用路径或版本号决定。
- TCC（Transparency, Consent, and Control）在用户授权时保存该应用的 DR（`csreq`），之后每次访问受保护能力时校验当前运行代码是否满足这条要求。
- ad-hoc 签名的 DR 是 `cdhash H"..."`（`codesign -d -r-` 以注释形式显示 implicit requirement）。重新构建后 `cdhash` 变化，旧授权不再匹配。
- 使用固定证书（即使是自签名、未被系统信任的证书）签名后，macOS 生成的 DR 形如：
  ```text
  identifier "com.ayangweb.eco-paste" and certificate root = H"<证书哈希>"
  ```
  它只依赖 Bundle ID 与证书，不依赖构建产物内容或版本号，所以同一证书签名的后续版本具有完全相同的 DR，旧授权可以继续认可。
- 证书不需要被用户加入“钥匙串访问”的信任设置，`codesign` 也能用钥匙串中的代码签名证书签名；`security find-identity -v -p codesigning` 对未受信任的自签名证书会显示 `0 valid identities found`，这不影响 `codesign --sign "EcoPaste Code Signing"`。

### 参考项目 KwikPaste 的实现

[KwikPaste](https://github.com/ManSanDADADA/KwikPaste) 的 [`scripts/release/macos-signing-cert.sh`](https://github.com/ManSanDADADA/KwikPaste/blob/main/scripts/release/macos-signing-cert.sh) 在维护者机器上一次性生成自签名代码签名证书：

- OpenSSL 生成 RSA 2048、有效期 30 年的自签名证书，设置 `basicConstraints=critical,CA:FALSE`、`keyUsage=critical,digitalSignature`、`extendedKeyUsage=critical,codeSigning`、`subjectKeyIdentifier=hash`；
- 导出 PKCS#12 时固定使用 `-keypbe PBE-SHA1-3DES -certpbe PBE-SHA1-3DES -macalg sha1`，避免 OpenSSL 3 默认的 AES/PBKDF2 格式被 macOS `security import` 拒绝；
- 将 p12 的 base64 内容与随机密码分别存入 GitHub Actions secrets（`MACOS_SIGNING_CERTIFICATE`、`MACOS_SIGNING_CERTIFICATE_PASSWORD`）；
- release CI 在 `RUNNER_TEMP` 创建临时钥匙串，导入证书并授予 `/usr/bin/codesign` 访问权限（`-T /usr/bin/codesign`、`security set-key-partition-list`），再把临时钥匙串加入当前用户的 keychain 搜索列表；
- 构建后检查 `codesign -d -r-` 输出包含 `identifier "com.fastthree.kwikpaste" and certificate `。

本项目沿用这一套证书格式、secrets 命名和 CI 导入方式，证书主题改为 `CN=EcoPaste Code Signing`、`O=EcoPaste`，并针对 EcoPaste 的 NSGo 构建与双架构产物补充签名断言。

### 免费签名的能力边界

固定自签名证书能解决的是**代码身份与 TCC 授权连续性**，不能把自签名应用变成 Apple 信任的正式分发应用：

- 不能获得 Developer ID 身份，也不能公证（notarize）或 staple；`TeamIdentifier` 为 `not set`；
- 在默认 Gatekeeper 设置下，首次从网络下载仍会被拦截，需要用户在**系统设置 → 隐私与安全性 → 仍要打开**中放行（与原来 ad-hoc 版本相同）；
- 不会改变应用所需的权限，也不能绕过 macOS 对辅助功能、完全磁盘访问等权限本身的授权流程；
- 证书私钥是权限连续性的根：任何拿到私钥并能以相同 Bundle ID 签名的人都能获得同一代码身份，因此私钥只能保存在 GitHub Actions secrets（及维护者的离线安全备份）中，绝不能提交进仓库或输出到日志；
- 从旧 ad-hoc 版本首次升级，旧授权记录的 `csreq` 是旧 `cdhash`，必然无法匹配新证书版本，所有用户都需要重新授权一次；更换或丢失证书同理。只有从首个证书签名版本之后，同一证书的连续版本才能保持授权。

### NSGo v0.7.0 与更新链路核对

- `cmd/nsgo/sign.go` 的 `signMacApp` 在传入 `-sign <identity>` 时会先签嵌套组件，再执行 `codesign --force --sign <identity>` 签应用；未传 identity 则保持 ad-hoc。`cmd/nsgo/dmg.go` 在 identity 非空时对 DMG 执行 `codesign --force --timestamp --sign <identity>`，本地已验证自签名证书也能成功加时间戳。
- 不在 `cmd/ecopaste/nsgo.yaml` 写 `sign.identity`，本地 `task build` / `task build-dev` 仍然使用 ad-hoc，不要求开发机安装证书；只有 release workflow 通过 `-sign "$MACOS_SIGN_IDENTITY"` 使用固定证书。
- 运行期更新器 `internal/platform/updates/macinstall.go` 的 `MacIdentityOf` 读取 `codesign -dv` 的 `TeamIdentifier=`。自签名证书得到 `TeamIdentifier=not set`，按 NSGo 无 Team ID 的规则比较同一 Bundle ID 下更高的 build number，不会破坏更新安装。
- legacy Sparkle 2 appcast：`SUCodeSigningVerifier` 会比较旧应用 DR，但 `SUUpdateValidator` 在 EdDSA 更新签名有效或代码签名匹配任一通过时接受更新；EcoPaste 继续使用既有 `NSGO_UPDATES_KEY` / `updates.key` 做 EdDSA 签名，因此从 v2.0.0（ad-hoc）升级到首个证书签名版本仍可通过更新清单校验。
- 登录启动使用 `SMAppService` / LaunchAgent，不依赖签名证书的具体类型。

## 实现

### 1. 证书生成脚本

新增 [`scripts/macos-signing-cert.sh`](../../scripts/macos-signing-cert.sh)（可执行）：

- 用法：`scripts/macos-signing-cert.sh <out-dir>`；
- 生成 `cert.pem`、`ecopaste-macos.p12`、`ecopaste-macos.p12.base64`、`password.txt`，并删除临时私钥 `key.pem` 与配置 `cert.cnf`；
- 全程使用 `umask 077`，私钥文件权限不向其他用户开放；
- 脚本头注释保留 KwikPaste（Apache-2.0）来源与链接。

### 2. 发布工作流

修改 [`.github/workflows/release.yml`](../../.github/workflows/release.yml) 的 `macos` job：

- 新增 job 级环境变量 `MACOS_SIGN_IDENTITY: EcoPaste Code Signing`；
- 在 `Generate appcast notes` 之后、`Build release` 之前新增 `Import macOS signing certificate`：
  - 校验 `MACOS_SIGNING_CERTIFICATE` 与 `MACOS_SIGNING_CERTIFICATE_PASSWORD` 非空，缺失时直接失败并给出提示；
  - 将 secrets 解码为 `RUNNER_TEMP/macos-cert/ecopaste-macos.p12`，创建并解锁临时钥匙串 `RUNNER_TEMP/signing.keychain-db`；
  - 导入证书并设置 `-T /usr/bin/codesign` 与 key partition list，使其在无交互的 CI 中可被 `codesign` 使用；
  - 构建前清理解码出的临时证书目录；
- `Build release` 改为 `nsgo build -sign "$MACOS_SIGN_IDENTITY" -target macos_arm64,macos_x64 -release-notes build/appcast-notes.md cmd/ecopaste`；
- 在 `Verify app localization and legacy update key` 之后新增 `Verify macOS code signature`：
  - 对 arm64 与 x64 的 `EcoPaste.app` 执行 `codesign --verify --deep --strict --verbose=2`；
  - 断言 `codesign -d -r-` 的 designated requirement 包含 `identifier "com.ayangweb.eco-paste" and certificate `；
  - 断言两个架构的 requirement 完全一致；
  - 断言 `codesign -dv --verbose=2` 包含 `Authority=EcoPaste Code Signing`。

### 3. 文档与 Changelog 片段

- [`docs/platforms/macos.md`](../platforms/macos.md)：补充发布签名规则与手工验收项；
- [`CONTRIBUTING.md`](../../CONTRIBUTING.md) / [`CONTRIBUTING.zh-CN.md`](../../CONTRIBUTING.zh-CN.md)：发布流程与 secrets 说明；
- [`README.md`](../../README.md) / [`README.zh-CN.md`](../../README.zh-CN.md)：说明固定自签名证书、权限跨更新保留与首次从 ad-hoc 升级需重授一次；
- 新增双语片段 `changelog.d/macos-code-signing.md`（feature）与 `changelog.d/macos-code-signing-upgrade.md`（upgrade）。

没有新增 Go 依赖或运行时代码，签名完全复用 NSGo 现有 `-sign` 能力和系统 `codesign` / `security` / `openssl`。

## 维护者配置步骤

1. 在可信的本机生成一次证书：
   ```bash
   scripts/macos-signing-cert.sh /path/to/private/out-dir
   ```
2. 将 `out-dir/ecopaste-macos.p12.base64` 的完整内容保存为 GitHub Actions secret `MACOS_SIGNING_CERTIFICATE`，将 `out-dir/password.txt` 的完整内容保存为 `MACOS_SIGNING_CERTIFICATE_PASSWORD`（可在仓库 Settings → Secrets and variables → Actions 中配置，或使用 `gh secret set`）。
3. 在安全位置离线备份这对文件/密码，然后删除本地输出目录；不要把内容粘贴到 Issue、PR、聊天或提交里。
4. 此后打 tag 发布的 macOS 构建会自动使用该证书签名并校验；证书不应更换。

## 验证记录

验证环境：macOS 27.3（Build 26C62，arm64），Go 1.27.5，NSGo v0.7.0，2026-12-29。以下使用**测试用自签名证书**和临时钥匙串在本地完成，测试证书与临时钥匙串在验证后删除，没有影响 `~/Library/Keychains/login.keychain-db` 和正式应用。

### 签名产物

- 使用脚本生成测试证书，按 CI 方式导入临时钥匙串，分别构建：
  - v1：`-version 2.4.1 -build-number 20401 -target macos_arm64`，产出 `EcoPaste-2.4.1-macos_arm64/EcoPaste.app` 与 DMG；
  - v2：`-version 2.4.2 -build-number 20402 -target macos_arm64,macos_x64`，产出两个架构的 app 与 DMG。
- `codesign --verify --deep --strict --verbose=2` 对 v1/v2 的 arm64、x64 app 以及 DMG 内应用均通过；
- `codesign -dv --verbose=4` 显示：
  - `Identifier=com.ayangweb.eco-paste`
  - `Authority=EcoPaste Code Signing`
  - `TeamIdentifier=not set`
  - `Signature` 非 `adhoc`；
- DMG 自身 `Authority=EcoPaste Code Signing` 且带 `Timestamp`（本地验证 `codesign --force --timestamp --sign "EcoPaste Code Signing"` 成功）；
- v1、v2 arm64、v2 x64 的 designated requirement 完全一致：
  ```text
  designated => identifier "com.ayangweb.eco-paste" and certificate root = H"4209b3df1ea9d850a181884218d02c357d4c929a"
  ```
  （该哈希来自测试证书，仅用于验证记录；正式证书生成后哈希会不同。）
- 仓库既有 ad-hoc 构建（`cmd/ecopaste/build/EcoPaste-2.2.0-macos_arm64/EcoPaste.app`）的隐式 requirement 为 `cdhash H"..."`，`codesign --verify -R` 结果：
  - v2 应用满足 v1 的证书 requirement（exit 0）；
  - v2 应用不满足旧 ad-hoc 的 `cdhash` requirement（exit 3）；
  - 旧 ad-hoc 应用不满足新证书 requirement（exit 3）；
  - v2 应用不满足错误证书哈希 requirement（exit 3）。

### TCC 权限保留实测

为验证真实 TCC 行为，用同一测试证书签名一个独立测试 bundle（`com.ayangweb.eco-paste.signing-probe`）的小型辅助 App，在“系统设置 → 隐私与安全性 → 完全磁盘访问权限”中授予完全磁盘访问，确认它能读取受保护文件并记录结果；测试完成后已用 `tccutil reset All com.ayangweb.eco-paste.signing-probe` 清理并删除测试 App，未触碰正式 `com.ayangweb.eco-paste` 的授权。

结果：

- 同一证书签名的 v1 测试 App 授权后，替换为不同版本的 v2（同 bundle ID、同证书、不同构建内容）并重新启动：`fda=true`，权限保留；
- 同一路径、同一 bundle ID 但改为 **ad-hoc** 签名的 v3 替换后：`fda=false`，权限失效（验证了 ad-hoc `cdhash` requirement 的问题确实存在）；
- 再换回同一证书签名的 v2：`fda=true`；
- 将已授权的 v2 复制到另一路径运行：`fda=true`（同一证书下移动/复制路径不影响 TCC 匹配）。

辅助功能权限与完全磁盘访问共用 TCC 的 `csreq` 校验机制，上面的 `codesign --verify -R` 结果证明同一证书的 v1/v2 DR 相同；在 macOS 27.3 上通过界面为测试 App 授予“系统与App保护覆盖”时，系统要求 Touch ID 或账户密码确认，本地验证未完成该界面的最终授权（已取消，不输入用户凭据），因此**辅助功能权限的端到端界面授权保留未在本机验证**，其机制与已验证的完全磁盘访问相同。

### 安装与更新场景

- 挂载 v1 DMG 后，卷内 `EcoPaste.app` 的 `codesign --verify --deep --strict` 通过，requirement 与构建产物一致；
- 当前机器系统设置允许“任何来源”，因此 `spctl --assess` 返回 `accepted / override=security disabled`，这不能代表默认 Gatekeeper 行为；在默认设置下，自签名未公证应用首次启动仍会被 Gatekeeper 拦截并要求“仍要打开”，这一点与 ad-hoc 相同，未改变；
- 本地构建的 app/DMG 没有 `com.apple.quarantine` 属性；从网络下载后首次打开需按上述 Gatekeeper 流程放行；
- NSGo 运行期更新器的身份规则已按源码核对：`TeamIdentifier=not set` 时按同 Bundle ID + 更高 build number 比较，因此更新安装流程不受影响；legacy Sparkle appcast 的 EdDSA 更新校验在 `NSGO_UPDATES_KEY` 签名有效时接受新版本；
- GitHub Actions 远程发布未实际触发验证：仓库尚未配置 `MACOS_SIGNING_CERTIFICATE` / `MACOS_SIGNING_CERTIFICATE_PASSWORD` secrets；本地已完整模拟 CI 的证书解码、临时钥匙串导入、双架构签名与校验步骤。

## 仍然存在的限制

1. **首次从旧版本升级必须重新授权一次**：2.4.1 及更早版本是 ad-hoc 签名，旧 TCC 记录保存的是旧 `cdhash`，无法匹配新的证书 DR。这是 macOS 机制决定的，无法在不改变旧版本签名身份的前提下绕过；首个证书签名版本之后保持同一证书即可继续保留权限。
2. **首次下载仍需 Gatekeeper 放行**：免费自签名证书无法公证，默认 Gatekeeper 下首次启动仍可能提示“无法验证开发者”，需要用户在系统设置中放行；不能声称已实现“无提示安装”。
3. **Team ID 缺失**：`TeamIdentifier=not set`。当前 NSGo 更新器、Sparkle legacy 校验与登录启动均可用，但未来若引入依赖 Team ID 的能力需要重新评估。
4. **证书私钥是唯一信任根**：私钥泄露可被用来构造相同代码身份的恶意应用；私钥丢失或更换证书会使所有用户重新授权一次。必须离线备份并只存于 GitHub secrets。
5. **验证边界**：本轮没有在默认 Gatekeeper 设置下做首次启动拦截实测，也没有触发真实 GitHub Actions 发布；辅助功能界面授权保留未完成端到端操作（见上）。发布首个使用该证书的版本后，应按 [`docs/platforms/macos.md`](../platforms/macos.md) 的手工验收清单在真机确认安装、升级和权限保留。

## 参考

- [Apple TN3127: Inside Code Signing: Requirements](https://developer.apple.com/documentation/technotes/tn3127-inside-code-signing-requirements)
- [Apple TN3126: Inside Code Signing: Hashes](https://developer.apple.com/documentation/technotes/tn3126-inside-code-signing-hashes)
- [KwikPaste](https://github.com/ManSanDADADA/KwikPaste) 与 [`macos-signing-cert.sh`](https://github.com/ManSanDADADA/KwikPaste/blob/main/scripts/release/macos-signing-cert.sh)