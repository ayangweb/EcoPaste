# 19 · macOS 打包体积审计与优化

> 2026-12-18 注：本文的 2,713,099 B Sparkle.framework 等数字是当时的测量基线；NSGo v0.7.0 已移除 Sparkle，后续发布构建需重新测量，历史数据不追溯改写。`scripts/measure-package-size.py` 现在把缺失的 `Sparkle.framework` 记为 0 B，保持与历史基线可比较。签名与迁移结论见 [25](./25-updater-signing-migration.md)。

> 审计日期：2026-12-12
> 基线：`7c32f685`（`refactor/nsgo-migration`）
> 范围：Apple Silicon / Intel 可执行文件、`.app`、Sparkle、应用资源和 DMG；不改变功能、数据格式或依赖版本。

## 1. 结果与测量口径

移除仅用于普通文案查表的 `go-i18n` 运行时，使 Go 链接器可以再次删除被模板反射保留的未使用方法。Apple Silicon DMG 减少 **12.39%**，Intel DMG 减少 **12.70%**；安装后的应用分别减少 **3.530 MiB / 3.878 MiB**。

所有数字为同一 Go 1.27.5、NSGo v0.5.0（历史测量基线，当前依赖见 07 升级记录）、本机工具链构建的实际字节数。基线与优化均为独立架构产物，没有将两个架构合并进同一应用。优化构建在隔离工作区中只应用本轮依赖变更，与已合入的 `424feaab` 相同，避免混入原工作区同时发生的其它改动。后续 `36c34e0a` 的独立清理未计入这些收益；最新分支应重新测量，不能直接沿用样本的精确字节数。

`.app` 体积是普通文件逻辑字节之和，不重复计算 Sparkle 的符号链接，不使用可能受 APFS 克隆、压缩或目录块影响的 `du` 结果。DMG 直接读取文件长度。1 MiB = 1,048,576 字节；下表同时保留精确字节，便于重测。

| 架构 | 对象 | 优化前 B | 优化后 B | 减少 B | 减少比例 |
| --- | --- | ---: | ---: | ---: | ---: |
| arm64 | 可执行文件 | 22,886,784 | 19,186,144 | 3,700,640 | 16.17% |
| arm64 | `.app` | 25,996,227 | 22,294,411 | 3,701,816 | 14.24% |
| arm64 | DMG | 7,384,576 | 6,469,632 | 914,944 | 12.39% |
| x64 | 可执行文件 | 24,857,776 | 20,792,816 | 4,064,960 | 16.35% |
| x64 | `.app` | 27,967,217 | 23,901,081 | 4,066,136 | 14.54% |
| x64 | DMG | 8,705,024 | 7,599,616 | 1,105,408 | 12.70% |

换算为 MiB：Apple Silicon 安装包 **7.042 → 6.170 MiB**，应用 **24.792 → 21.262 MiB**；Intel 安装包 **8.302 → 7.248 MiB**，应用 **26.672 → 22.794 MiB**。压缩包收益小于安装后收益，原因是原来的机器码和元数据已由 DMG 压缩。

测量 JSON 和对照文案位于本地忽略目录 `build/package-size/`，不提交构建产物或本机绝对路径报告。

## 2. 主要占用与原因

### 2.1 可执行文件占据应用绝大部分体积

基线 arm64 可执行文件占应用约 88%，x64 约 89%。这是优先处理的部分，删除少量图片或文档不能解决主要占用。

对基线 arm64 的链接后函数机器码归属统计如下。这里只统计函数代码，不把字符串、类型、行号、内联等元数据归入对应包，因此不能直接与整个可执行文件相加比较。

| 包 | 机器码 B | 函数数 | 处理 |
| --- | ---: | ---: | --- |
| `modernc.org/sqlite/lib` | 1,701,024 | 3,785 | 当前 SQLite/FTS5 能力与纯 Go 构建所需，保留 |
| `nsgo/core` | 1,399,200 | 3,885 | 应用结构、状态及视图能力，保留；本轮消除反射导致的额外保留 |
| `nsgo/internal/platform/apple` | 741,680 | 1,380 | Apple 原生后端，保留 |
| `nsgo/internal/platform/macos` | 641,296 | 1,258 | macOS 原生后端，保留 |
| 本项目 `internal/native/macos` | 519,648 | 980 | 实际 AppKit 桥接，保留 |
| Go runtime | 477,264 | 1,510 | 运行时能力，保留 |
| `nsgo/internal/driver` | 444,128 | 993 | 原生驱动契约，保留 |
| Kubai | 27,168 | 56 | 只保留实际使用的图标与绘制能力 |
| Tabler | 2,000 | 24 | 只保留实际使用的访问器 |
| Lets Icons | 400 | 4 | 只保留 Pin 访问器 |

图标模块的源码目录很大，但访问器能被 Go 链接器按使用情况裁剪，应用没有嵌入整套图标集合。移除模块缓存、缩小仓库或下载包不会直接缩小当前安装包。

### 2.2 文案模板引入动态方法反射，扩大了链接保留范围

当前两份 JSON 只有嵌套命名空间和普通字符串，格式化使用 `fmt.Sprintf`，没有使用 `go-i18n` 的模板、复数选择或运行时目录扩展能力。之前仍通过 `Bundle` / `Localizer` 取文案，因此链接了 `text/template`。

Go 1.27.5 的 `text/template/exec.go` 在按字段求值时调用 `ptr.MethodByName(fieldName)`，方法名来自运行时输入。Go 官方 `reflect.Value.MethodByName` 文档说明：链接器不能确定方法名时，会保留所有导出方法；`cmd/link/internal/ld/deadcode.go` 进一步说明，这作用于本已可达的类型。这个限制使许多没有实际调用的 NSGo 和其它依赖方法一并进入应用，收益不只来自模板库本身。

移除这条反射路径后，arm64 的链接函数数 **24,821 → 18,997**，机器码段 `__text` **9,975,828 → 8,345,460 B**，Go 函数及行号元数据段 `__gopclntab` **8,511,617 → 6,972,088 B**。这与完整可执行文件减少 3.53 MiB 的测量相符。

`__gopclntab` 属于 Go 运行时查找函数、堆栈与行号使用的数据。默认 `-s -w` 已剥离符号与 DWARF，不能继续把这段运行时元数据作为无用调试文件删除。

### 2.3 Sparkle 与资源体积

两种架构的基线包都包含相同的 **2,713,099 B** Sparkle.framework。主要文件为 Sparkle 主库 941,872 B、Autoupdate 673,344 B、Updater 305,008 B、Installer XPC 172,336 B、Downloader XPC 137,936 B，其余包含原生界面、语言资源、头文件及签名数据。

基线应用自身 Resources 总计 **391,277 B**，主要是 `THIRD_PARTY_NOTICES.txt` 237,085 B 与 `AppIcon.icns` 153,141 B。依赖精简后自动生成的声明减少 1,176 B；图标、语言及许可证仍完整保留。仓库的原始 PNG、迁移文档、测试代码、日志和本地 build 目录没有被整目录复制进应用。

## 3. 已实施的优化

### 3.1 精简普通文案查表依赖

`internal/i18n` 保留现有嵌套 JSON 和全部 Key；使用标准库 `encoding/json` 加载当前语言目录，初始化后只读。NSGo 官方 `i18n.Catalog.Match` 继续负责语言匹配，`T` / `Tf`、中文默认语言、缺失/空译文回退、未知 Key 回显和响应式语言切换接口保留。

删除了 `go-i18n` 的 Bundle、Localizer、模板与复数路径，以及重复的锁和翻译缓存。`go mod tidy` 移除直接依赖和不再需要的校验和。`golang.org/x/text` 仍由 NSGo 更新模块使用，改为间接依赖，没有假定它已从应用删除。

改动前用旧实现导出 **549 个 Key × 2 种语言 = 1,098 条**实际 `T` 输出；改动后逐条对照，**零差异**。另外验证缺失、空译文、非法目录值、并发读取和语言切换。测试不依赖本地 oracle 文件。

### 3.2 固定体积统计方式

新增 `scripts/measure-package-size.py`、`make size`，并在两个 macOS CI 构建完成后记录体积。脚本要求 arm64/x64 应用和 DMG 各存在一个，从 Info.plist 读取可执行文件名，输出应用、可执行文件、Sparkle、资源、DMG 的精确字节与最大文件列表。读取文件时不跟随符号链接，防止把 Sparkle 的 Versions/Current 重复计算。

`--output` 写出 JSON，`--baseline` 比较每项字节差与比例；报告记录测量口径及格式版本。CI 仅记录结果，没有因尚未积累历史数据而设置任意失败阈值。统计工具本身不改变分发内容。

## 4. 已实测但未采用的方案

以下实验分别从基线构建，不与 i18n 优化叠加计算。

| 方案 | arm64 结果 | x64 结果 | 结论 |
| --- | --- | --- | --- |
| 只对 `modernc.org/sqlite/lib` 设置 `-gcflags=modernc.org/sqlite/lib=-l` | 可执行文件减少 147,728 B；DMG 减少 109,568 B | 可执行文件增加 132,480 B；DMG 减少 68,608 B | 跨架构结果不一致，压缩包收益小，不引入特殊编译配置；未声称测得性能回退 |
| NSGo 官方 `nsgo_noshader` build tag | 可执行文件减少 304 B；DMG 减少 2,048 B | 可执行文件减少 12,688 B；DMG 减少 3,584 B | 项目未使用 shader 编译能力，编译器主体已被链接器删除；收益不足，不改变默认后端能力 |

没有全局关闭 Go 内联、优化或边界检查，也没有使用可执行文件自解压工具。它们可能影响运行性能、启动、签名或调试，不属于当前已验证的无功能损失优化。

## 5. 其它候选与保留理由

| 候选 | 评估 | 本轮决定 |
| --- | --- | --- |
| Sparkle 按架构裁剪，以及移除开发用头文件/模块元数据 | 理论上约可减少 1.16 MB 未压缩体积；必须在签名之前处理，且所有主库、Helper/XPC 保持一致 | NSGo v0.5.0 直接复制 framework 后签名，未提供合适的预签名处理入口；不在应用签名之后修改，不为此分叉框架或重写发布流程。等待官方能力后单独验收真实更新 |
| 删除 Sparkle 语言资源、Updater 或 XPC | 直接影响本地化、授权或更新流程 | 保留完整自动更新能力 |
| 更换或自行裁剪 SQLite | 需要验证 FTS5 trigram、事务、只读快照、备份互通及两架构稳定性；系统 SQLite 能力也不能直接当作当前完整契约 | 保留固定版本的成熟纯 Go 驱动，不在体积任务中重写数据库层 |
| 压缩原始图标/内嵌 JSON | 安装包内实际图标仅约 150 KiB，JSON 较小且 DMG 已压缩；引入运行时解压会增加路径与验证成本 | 保留图标清晰度和简单加载；没有通过降低尺寸、删语言或更换视觉资源换体积 |
| 再次添加 `-trimpath` / `-s -w` 或改 DMG 算法 | NSGo v0.5.0 release 构建已经启用；DMG 已使用 ULMO/LZMA | 不重复配置，不把已有默认项算作新增优化 |
| 移除 THIRD_PARTY_NOTICES 或 NOTICE | 当前分发所需许可证与署名 | 保留；由真实依赖集合自动更新声明 |

Sparkle 的候选体积只是基于文件/架构清单的估算，未作为已获得收益，也未通过删除正式包内容来实测。

## 6. 构建、验证与复现

基线和优化包均使用 `go.mod` 固定的 NSGo v0.5.0 CLI，避免本机 PATH 上其它版本影响结果。两组样本均使用独立开发标识 `com.ayangweb.eco-paste.size-audit.dev` 和本地临时签名构建；运行验证使用临时 `ECOPASTE_HOME` 与 `ECOPASTE_MODE=dev`，不访问正式用户数据。

复现当前构建与统计：

```bash
mkdir -p build/package-size
GOBIN="$PWD/build/package-size" CGO_ENABLED=0 go install github.com/nsgo-dev/nsgo/cmd/nsgo@v0.5.0
build/package-size/nsgo build -id com.ayangweb.eco-paste.size-audit.dev -output build/package-size/i18n cmd/ecopaste
python3 scripts/measure-package-size.py cmd/ecopaste/build/package-size/i18n \
  --output build/package-size/i18n.json \
  --baseline build/package-size/baseline.json
```

`baseline.json` 应来自应用改动前、同一工具链及签名条件的构建。本地测量报告不随仓库分发；如无基线，可省略 `--baseline`。常规构建后可使用：

```bash
make size
make size PACKAGE_OUTPUT=cmd/ecopaste/build/dev
```

已完成：

- 全仓 `gofmt` 检查、`CGO_ENABLED=0 go vet ./...`、`CGO_ENABLED=0 go test ./...`。
- 全仓 `CGO_ENABLED=1 go test -race ./...`，包括原生、数据库和备份相关测试。
- `go mod verify`、`go mod tidy` 一致性检查；未升级依赖版本。
- NSGo 双架构 `check`、`nsgo test`，以及完整 arm64/x64 应用和 DMG 构建。`nsgo test` 执行为 **0 个场景**，不据此宣称真机交互通过。
- 1,098 条文案与旧实现完全一致，缺失/空译文回退、未知 Key、非法值、并发读取与语言切换测试通过。

Apple Silicon 隔离应用已完成实际窗口操作：冷启动、退出与重新启动；中文/英文往返切换；浅色/深色切换与重启后的设置保留；关于页版本展示；存储统计通知及格式化容量；主面板历史、搜索高亮、无匹配空状态、窗口固定、图片预览和右键菜单文案。

HTML 预览可打开，标题和时间文案正常；未声明字符集的合成 HTML 样本在预览中出现中文乱码，尚未与基线对照，不归因于本次文案依赖替换，也不据此宣称该路径完整通过。物理全局快捷键、跨应用粘贴、拖出、多屏、VoiceOver、权限变更、自启、Intel 真机和真实 Sparkle 更新仍未完成本轮人工验收。

本次是本地构建测量，未提供 Developer ID/公证和正式 appcast 签名条件。最终签名、staple、工具链及压缩文件系统时间信息可能改变包的精确长度；正式发布仍应重跑同一统计工具，并完成既有发布与功能验收。

## 7. 官方实现依据

以下按本轮固定版本核对，不使用浮动主分支作为构建结论：

- Go 1.27.5：[`reflect/value.go` 的 Method / MethodByName](https://github.com/golang/go/blob/go1.27.5/src/reflect/value.go)、[`text/template/exec.go` 的 evalField](https://github.com/golang/go/blob/go1.27.5/src/text/template/exec.go)、[`cmd/link/internal/ld/deadcode.go` 的反射方法保留规则](https://github.com/golang/go/blob/go1.27.5/src/cmd/link/internal/ld/deadcode.go)。
- NSGo v0.5.0：[`i18n/i18n.go` 的 Catalog.Match](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/i18n/i18n.go)、[`core/shader_nocompile.go`](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/core/shader_nocompile.go)。
- NSGo v0.5.0：[`cmd/nsgo/build.go` 的 trimpath](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/cmd/nsgo/build.go)、[`cmd/nsgo/project.go` 的 -s -w](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/cmd/nsgo/project.go)、[`cmd/nsgo/dmg.go` 的 ULMO](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/cmd/nsgo/dmg.go)、[`cmd/nsgo/updates.go` 的 Sparkle 复制与签名顺序](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/cmd/nsgo/updates.go)。
