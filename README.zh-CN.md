<div align="center">
  <img src="./cmd/ecopaste/assets/Icon.png" alt="EcoPaste" width="96" height="96" />

  # EcoPaste

  **本地优先的 macOS 剪贴板管理器，使用 Go + NSGo + AppKit 原生实现。**

  [English](./README.md) | 简体中文

  <br />

  <img alt="Go 1.27.5+" src="https://img.shields.io/badge/Go-1.27.5%2B-00ADD8?style=flat-square&logo=go&logoColor=white" />
  <img alt="NSGo v0.6.0" src="https://img.shields.io/badge/NSGo-v0.6.0-4B8BBE?style=flat-square" />
  <img alt="macOS 13+" src="https://img.shields.io/badge/macOS-13%2B-000000?style=flat-square&logo=apple&logoColor=white" />
  <img alt="License Apache 2.0" src="https://img.shields.io/badge/License-Apache%202.0-D22128?style=flat-square" />
  <img alt="版本 2.0.0" src="https://img.shields.io/badge/Version-2.0.0-2F6FEB?style=flat-square" />
</div>

## 简介

EcoPaste 常驻菜单栏，记住你复制过的内容——纯文本、富文本、图片、文件和文件夹。按 `⌥C` 唤起面板，搜索、用空格预览，回车即可粘贴回目标应用。所有数据都保存在本地 SQLite 数据库中，没有账号、没有云同步、没有遥测，也没有 WebView。

这是一个原生的 macOS 应用：面板、浮层、菜单和设置窗口全部由 AppKit 绘制，应用结构、状态与事件编排由 Go 和 [NSGo](https://github.com/nsgo-dev/nsgo) 负责。当前支持 macOS 13 Ventura 及以上，同时提供 Apple Silicon 与 Intel 构建。

## 功能

**采集**

- 从任意应用采集纯文本、HTML、RTF、图片和文件/文件夹列表。
- 固定按文件 → 图片 → HTML → RTF → 纯文本的顺序选取主表示，并为文本和图片设置大小上限；上限设为 `0` 即不限制。
- 每条记录都会保存来源应用，并缓存应用图标。
- 重复复制会合并为一条记录，再次使用时累加使用次数并刷新最近使用时间。
- 可在菜单栏暂停或继续采集。

**查找与整理**

- 基于 SQLite FTS5 trigram 索引的全文搜索；一到两个字符的查询自动回退到 `LIKE`，中文词和短关键词同样能命中。
- 内置文本、图片、文件分类，并支持自定义分组。
- 收藏、置顶和备注；填写备注时可自动收藏。
- 原生虚拟化列表，支持分页、键盘导航和搜索命中高亮。
- 按保留时长和最大条数自动清理，收藏和置顶记录始终受保护。

**复用**

- 回车粘贴：完整写回剪贴板全部表示形式，并向最前台应用发送 `⌘V`。
- 复制、复制为纯文本、拖出文本/图片/文件、在 Finder 中显示、打开链接或邮件地址、将图片另存为文件。
- 用 `⌘1`–`⌘0` 直接粘贴当前可见的前十条记录。
- 面板可以固定常驻，也可以随失焦自动隐藏。

**预览**

- 空格打开锚定在选中行的原生浮层：富文本保留粗体、显式颜色和列表，图片与文件使用各自的排版。
- 预览打开时仍可用方向键切换条目，浮层保持显示。

**隐私**

- 识别私钥、Token、AWS Key、JWT 和带标签的密钥内容，可选择跳过或脱敏。
- 支持按应用设置采集规则：不收录、在该应用位于前台时忽略面板快捷键，或两者同时生效；macOS 密码类应用默认不收录。
- 剪贴板正文、密码和 Token 不会写入日志。

**数据与设置**

- 七类偏好设置：通用、外观、剪贴板、交互、数据、系统、关于。
- 主题支持 `auto` / 浅色 / 深色，语言支持 `auto` / 简体中文 / English。
- 自定义数据目录并热切换，自动清理未引用的缓存文件。
- 通过 `.ecopastebak` 备份与恢复：明文 ZIP 或密码加密（Argon2id + XChaCha20-Poly1305），支持合并导入或覆盖导入。
- 登录启动、全局快捷键录制、权限引导、日志目录与诊断信息，以及 EdDSA 签名的 Sparkle 更新。

## 系统要求

- macOS 13 Ventura 或更高版本。
- Apple Silicon 或 Intel 芯片的 Mac。
- 向其他应用粘贴需要辅助功能权限。
- 只有需要预览磁盘上的图片文件时才需要完全磁盘访问权限。

## 安装

1. 从 [Releases](https://github.com/ayangweb/EcoPaste/releases) 下载对应架构的 DMG。
2. 将 EcoPaste 拖入「应用程序」并启动。它以菜单栏应用身份运行，只有打开设置窗口时才会显示 Dock 图标。
3. 首次粘贴时 macOS 会请求辅助功能权限，请在「系统设置 → 隐私与安全性 → 辅助功能」中允许 EcoPaste。

## 默认快捷键

| 快捷键 | 动作 |
| --- | --- |
| `⌥C`（Alt+C） | 打开或隐藏剪贴板面板 |
| `⌥X`（Alt+X） | 打开偏好设置 |
| `↑` / `↓`、Page Up/Down、Home/End | 在历史中移动 |
| 回车 / `⌘V` | 粘贴选中条目 |
| `⌘1`–`⌘0` | 粘贴当前可见的前十条记录之一 |
| 空格 | 预览选中条目 |
| `⌘C` / `⌥⌘C` | 复制 / 复制为纯文本 |
| `⌘O` | 打开链接或邮件地址，或在 Finder 中显示 |
| `⌘D` / `⌘T` | 收藏 / 置顶 |
| `⌘M` | 编辑备注 |
| `⌘N` | 新建分组 |
| `⌘P` | 固定面板 |
| `⌘F` | 聚焦搜索框 |
| `⌘K` | 快捷键速查 |
| `⌫` | 删除选中条目 |
| Esc | 关闭面板或预览 |

两个全局快捷键都可以在设置中重新录制。

## 数据位置

| 路径 | 内容 |
| --- | --- |
| `~/Library/Application Support/com.ayangweb.eco-paste/prod` | 正式版数据根目录 |
| `~/Library/Application Support/com.ayangweb.eco-paste/dev` | 开发构建数据根目录 |
| `db/` | SQLite 数据库 |
| `resources/` | 图片、应用图标与文件图标缓存 |
| `config/settings.json` | 偏好设置 |
| `state/` | 面板 frame 与窗口状态 |
| `logs/` | 轮转日志 |

`storage.json` 记录当前数据根，因此在「设置 → 数据」中选择的自定义目录在重启后依然生效。开发时可用 `ECOPASTE_HOME` 指向一个隔离目录。

## 从源码构建

需要 macOS 13+、Xcode Command Line Tools、与 `go.mod` 一致的 Go（1.27.5 或更新）、锁定到同一版本的 NSGo CLI（`v0.6.0`），以及 Task（go-task）**v3.55.0**。项目不使用 CGO。

```bash
git clone https://github.com/ayangweb/EcoPaste.git
cd EcoPaste

CGO_ENABLED=0 go install github.com/nsgo-dev/nsgo/cmd/nsgo@v0.6.0
go install github.com/go-task/task/v3/cmd/task@v3.55.0

task help        # 查看全部任务
task verify      # Changelog + gofmt + vet + 测试
task dev         # 以开发身份运行
task build-dev   # 构建 build/dev/EcoPaste.app
task check       # 对 arm64 与 x64 运行 NSGo 视图、桥接与打包检查
```

项目任务定义在 `Taskfile.yml`，由 Task（go-task）执行，不需要安装 `make`，macOS、Linux 与 Windows 使用同一组 `task <任务名>` 命令；`task --list` 中标注 macOS 的任务仍需要 macOS 工具链与 NSGo CLI。如果 `go install` 后找不到 `task`，把 Go 的 bin 目录（`go env GOPATH` 下的 `bin`）加入 `PATH`；也可以使用 Homebrew（`brew install go-task`）或 winget（`winget install Task.Task`）。

开发构建使用 bundle ID `com.ayangweb.eco-paste.dev`，只读写 `.../dev`。如果开发二进制误用正式 bundle ID，会直接退出，因此本地检出不会影响已安装版本的 LaunchServices 记录、登录项或历史数据。

`task build` 构建使用正式身份的安装包，用于签名发布验收，不建议日常开发使用。

## 架构

| 路径 | 职责 |
| --- | --- |
| `cmd/ecopaste/` | 应用入口与 NSGo 打包配置 |
| `internal/app/` | 应用编排、窗口生命周期、服务组装 |
| `internal/ui/` | NSGo 视图：布局、状态、事件转发 |
| `internal/presentation/` | app、UI 与 AppKit 视图共享的纯数据契约 |
| `internal/native/macos/` | AppKit/CoreGraphics 桥接（叶子层） |
| `internal/clipboard/` | 监听、表示选取、写回、去重、敏感内容 |
| `internal/database/` | SQLite schema 初始化、版本校验与仓储 |
| `internal/settings/` | 设置模型、patch 合并与持久化 |
| `internal/backup/` | `.ecopastebak` 导出与导入 |
| `internal/storage/` | 数据根、图片与图标存储 |
| `internal/keystroke/` | 粘贴注入 |
| `internal/menu/`、`internal/tray/`、`internal/shortcut/` | 菜单、状态栏菜单项、全局快捷键 |
| `internal/update/` | Sparkle 更新接入 |
| `internal/i18n/` | 中英文文案目录 |
| `internal/logging/`、`internal/permission/` | 日志与隐私权限 |

依赖方向单向：`cmd` → `app` → 业务模块；`native` 是叶子层，不读数据库、不写设置、不驱动 UI。UI 代码不直接访问 SQLite、文件系统或 AppKit 原始指针。

## 安全

剪贴板数据本身就敏感。发现安全问题时，请通过 GitHub 的私密安全公告提交，不要开公开 issue，也不要在报告中附带真实的剪贴板内容、凭据或备份文件。

## 参与贡献

提交 PR 前请阅读 [CONTRIBUTING.zh-CN.md](./CONTRIBUTING.zh-CN.md)，其中说明了工具链、原生 UI 规范、测试矩阵、提交格式和双语 Changelog 流程。

## 许可证

[Apache License 2.0](./LICENSE)。第三方图标署名见 [NOTICE](./NOTICE)。
