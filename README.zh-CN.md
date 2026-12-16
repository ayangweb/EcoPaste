<div align="center">
  <img src="https://socialify.git.ci/ayangweb/EcoPaste/image?font=Inter&forks=1&issues=1&language=1&logo=https%3A%2F%2Fgithub.com%2Fayangweb%2FEcoPaste%2Fblob%2Fmaster%2Fcmd%2Fecopaste%2Fassets%2FIcon.png%3Fraw%3Dtrue&name=1&owner=1&pulls=1&stargazers=1&theme=Auto" alt="EcoPaste" />
</div>

<div align="center">

**本地优先的 macOS 剪贴板管理器，使用 Go + NSGo + AppKit 原生实现。**

[English](./README.md) | 简体中文

<br />

<a href="https://github.com/ayangweb/EcoPaste/releases"><img alt="最新版本" src="https://img.shields.io/github/v/release/ayangweb/EcoPaste?style=flat-square&color=2F6FEB&label=%E7%89%88%E6%9C%AC" /></a>
<img alt="macOS 13+" src="https://img.shields.io/badge/macOS-13%2B-000000?style=flat-square&logo=apple&logoColor=white" />
<img alt="License Apache 2.0" src="https://img.shields.io/badge/License-Apache%202.0-D22128?style=flat-square" />

</div>

## 简介

EcoPaste 常驻菜单栏，记住你复制过的内容——文本、图片、文件和文件夹。按 `⌥C` 唤起面板，搜索、用空格预览，回车即可粘贴回目标应用。所有数据都保存在你 Mac 本地的 SQLite 数据库中：没有账号、没有云同步，也没有遥测。

## 功能

- **采集** — 从任意应用采集纯文本、富文本、图片、文件和文件夹；重复复制合并为一条记录，并可在菜单栏暂停或继续采集。
- **查找** — 支持中文词和短关键词的全文搜索，内置分类、自定义分组、收藏、置顶和备注。
- **复用** — 回车直接粘贴到最前台应用，`⌘1`–`⌘0` 粘贴前十条记录，还可复制、拖出、在 Finder 中显示或另存为文件。
- **预览** — 空格打开原生预览浮层，查看富文本、图片和文件，同时用方向键继续切换条目。
- **隐私** — 可跳过或脱敏私钥、Token 和密码；支持按应用设置采集规则，macOS 密码类应用默认不收录。
- **清理** — 支持按保留时长、条数或存储上限自动清理，收藏和置顶记录始终受保护。
- **设置** — 主题、语言、复制与粘贴音效、自定义数据目录、登录启动、全局快捷键以及 Sparkle 自动更新。
- **备份** — 通过 `.ecopastebak` 导出明文 ZIP 或密码加密备份，可按合并或覆盖方式恢复。

## 系统要求

- macOS 13 Ventura 或更高版本。
- Apple Silicon 或 Intel 芯片的 Mac。
- 向其他应用粘贴需要辅助功能权限。
- 只有需要预览磁盘上的图片文件时才需要完全磁盘访问权限。

## 安装

1. 从 [Releases](https://github.com/ayangweb/EcoPaste/releases) 下载对应架构的 DMG。
2. 将 EcoPaste 拖入「应用程序」并启动，它会常驻菜单栏运行。
3. 首次粘贴时 macOS 会请求辅助功能权限，请在「系统设置 → 隐私与安全性 → 辅助功能」中允许 EcoPaste。

正式版使用临时签名，未经过公证。如果首次启动被 macOS 拦截，请在「系统设置 → 隐私与安全性 → 仍要打开」中放行。

从 1.x 升级？首次启动会自动导入历史记录（含分组）、设置和应用排除规则。旧版 `.ecopastebak` 备份和窗口状态不会导入。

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

```text
~/Library/Application Support/com.ayangweb.eco-paste/
└── prod/                  # 数据目录
    ├── db/                # SQLite 数据库
    ├── resources/         # 图片、应用图标与文件图标缓存
    ├── config/
    │   └── settings.json  # 偏好设置
    ├── state/             # 面板与窗口状态
    └── logs/              # 日志
```

可在「设置 → 数据」中移动数据目录。

## 参与贡献

遇到问题或有想法？欢迎[提交 issue](https://github.com/ayangweb/EcoPaste/issues)。发现安全问题时，请通过 GitHub 的私密安全公告提交，不要开公开 issue。

想从源码构建或提交 PR？请阅读 [CONTRIBUTING.zh-CN.md](./CONTRIBUTING.zh-CN.md)，其中包含工具链、项目结构、检查命令和提交规范。

## 许可证

[Apache License 2.0](./LICENSE)。第三方图标署名见 [NOTICE](./NOTICE)。