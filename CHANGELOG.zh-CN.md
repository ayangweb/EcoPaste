# 更新日志

## [2.0.1](https://github.com/ayangweb/EcoPaste/releases/tag/v2.0.1) (未发布)

### ✨ 新功能

* feat(plugin): 增加进程外插件运行时与插件 SDK ([f23f3ce7](https://github.com/ayangweb/EcoPaste/commit/f23f3ce79de45baff4059947dfdd963a8e6531b5))
* feat(plugin): 将插件运行时接入应用生命周期 ([690b72f9](https://github.com/ayangweb/EcoPaste/commit/690b72f9620f449c5493baa78e6e579bf4e7e587))
* feat(plugin): 增加微信输入法同步插件 ([53fedfd3](https://github.com/ayangweb/EcoPaste/commit/53fedfd3bedbf625321be4bf2f0805f458d2b291))
* feat(plugin): 增加图片文字识别插件 ([8b790c09](https://github.com/ayangweb/EcoPaste/commit/8b790c0933425e0af81d5c3b1c5b2409365eb72e))
* feat(plugin): 增加插件管理设置页 ([321a99c9](https://github.com/ayangweb/EcoPaste/commit/321a99c970b7d8b7f42de3281a8cae5fca7f47f1))
* feat(history): 为历史图片项增加 OCR 动作 ([7d4987e5](https://github.com/ayangweb/EcoPaste/commit/7d4987e5d12932e707b146d7c9eae31265269ca5))
* feat(plugin): 在剪贴板事件中附带图片存储路径 ([4e54e967](https://github.com/ayangweb/EcoPaste/commit/4e54e967b2a832cf407159b8e1bee510d1b5a080))
* feat(ocr): 后台识别复制图片并写入搜索索引 ([160902ac](https://github.com/ayangweb/EcoPaste/commit/160902ac12b9be9de67c7068d8c0def136f2b99c))
* feat(ocr): 为已有历史图片回填 OCR 搜索索引 ([51b9865e](https://github.com/ayangweb/EcoPaste/commit/51b9865ed8ae0f3636714bc06f991e5a627ce42e))
* feat(plugin): 在插件设置页渲染配置表单 ([f30a0692](https://github.com/ayangweb/EcoPaste/commit/f30a0692668605c4f2029c169d9ad8a898b274a7))
* feat(plugin): 在插件设置页增加插件命令按钮 ([ac4eda34](https://github.com/ayangweb/EcoPaste/commit/ac4eda34fec6ab4bb7ad4ab25defd2353e10a23e))
* feat(plugin): 启用插件前确认权限 ([a3cd342d](https://github.com/ayangweb/EcoPaste/commit/a3cd342d5ba015cfe0dd6f83ad29dc612b130e0d))

### 🐛 问题修复

* fix(ocr): 跳过空识别结果图片的重复 OCR ([2922cdf2](https://github.com/ayangweb/EcoPaste/commit/2922cdf20b8f4a9c3de5a3c31f09be84b3e54848))
* fix(plugin): 完善宿主插件集成与更新状态判断 ([8f061eff](https://github.com/ayangweb/EcoPaste/commit/8f061eff63d25fb0f886ba6601c4504ff06956b5))
* fix(plugin): 加固微信输入法收据确认重试与生命周期处理 ([06d16513](https://github.com/ayangweb/EcoPaste/commit/06d16513e388614410c92f187f3e801c1aae54b5))
* fix(ocr): 加固 OCR 远程请求与上下文处理 ([0418a377](https://github.com/ayangweb/EcoPaste/commit/0418a3775d536e42c05a607052fe6aa182d77169))
* fix(plugin): 卸载插件时清理持久化配置与数据 ([e4af75b3](https://github.com/ayangweb/EcoPaste/commit/e4af75b38dc248e501623748dd86098dd9d93902))
* fix(plugin): 尊重调用上下文并在初始化前拦截宿主请求 ([79cc4b40](https://github.com/ayangweb/EcoPaste/commit/79cc4b40418dc1a2b554126bb855b5d67a897459))
* fix(plugin): 加固插件发现与本地包安装校验 ([017d7a73](https://github.com/ayangweb/EcoPaste/commit/017d7a73ea6d9a580b4f4ed979f67856a863f3a5))
* fix(clipboard): 保留纯空白剪贴板内容 ([e13f4629](https://github.com/ayangweb/EcoPaste/commit/e13f4629183427b7d7dd87e764300035913d1a94))
* fix(plugin): 修复插件发布构建输出目录解析 ([d02c5486](https://github.com/ayangweb/EcoPaste/commit/d02c5486d9d460e07d84ca41bc694e0dd145ee61))
* fix(plugin): 开发构建中自动发现本地插件包 ([7fd63bc6](https://github.com/ayangweb/EcoPaste/commit/7fd63bc69408758c6cc6a95bb9abce4fa7231b7a))
* fix(plugin): 修复插件配置表单渲染崩溃 ([1f1fcd6e](https://github.com/ayangweb/EcoPaste/commit/1f1fcd6e23265541aca61412eb11f416650806da))
* fix(plugin): 插件设置页改用拼图图标 ([c80d82e9](https://github.com/ayangweb/EcoPaste/commit/c80d82e933f00f7c25fbdc2a39be945860827bf8))

## [2.0.0](https://github.com/ayangweb/EcoPaste/releases/tag/v2.0.0) (2026-12-15)

EcoPaste 2.0.0 是一次彻底重写：应用现在是使用 Go、NSGo 与 AppKit 开发的原生 macOS 程序。采集、搜索、预览与粘贴的主流程保持不变，变化集中在界面呈现、渲染方式与系统集成。

### ✨ 新功能

* 使用 Go、NSGo 与 AppKit 重写应用，不再依赖 WebView 与 Web 前端技术栈 ([d7e3113](https://github.com/ayangweb/EcoPaste/commit/d7e3113d1502419919e6e8bcb567dd59e2c8e3a9))
* 以原生面板取代 Web 界面：半透明材质、卡片式历史列表、独立分类栏展示「全部」「收藏」与分组，内容类型则收进筛选菜单 ([ef10a84](https://github.com/ayangweb/EcoPaste/commit/ef10a844a2cd1d396432dc73e265ad564a9a6bf5))
* 新增锚定所选行的原生预览浮层，纯文本、富文本、图片与文件都能在面板内直接预览，无需离开当前界面 ([753010c](https://github.com/ayangweb/EcoPaste/commit/753010c1545379c900328c070875c675aac80d4f))
* 新增原生设置窗口，以侧栏组织通用、外观、剪贴板、交互、数据与关于六个页面 ([ff500ab](https://github.com/ayangweb/EcoPaste/commit/ff500ab9de93593dd7fbb4744760493735adc622))
* 将成功、警告、错误与加载反馈统一为原生提示卡片，可堆叠并在悬停时展开 ([b9506ebc](https://github.com/ayangweb/EcoPaste/commit/b9506ebc019cdf2bb4c70c845529698d954c2fa7))
* 为每个应用分别设置剪贴板规则，可组合「不记录」「复制为纯文本」「粘贴为纯文本」「跳过敏感内容」与「禁用面板快捷键」等选项 ([c51a163](https://github.com/ayangweb/EcoPaste/commit/c51a163372485f0cb1c4f2a64939bea6dc56e5a2))
* 将更新检查交给 Sparkle，使用 EdDSA 签名的 appcast 与 macOS 标准更新流程 ([f7b96ad](https://github.com/ayangweb/EcoPaste/commit/f7b96ad1db04ce0802d115138d8fc47a738d9bf0))

### ⚠️ 升级说明

* EcoPaste 2.0.0 需要 macOS 13 Ventura 或更高版本，分别提供 Apple Silicon（arm64）与 Intel（x86_64）构建。
* Windows 与 Linux 不属于 2.0.0 的支持范围；两个平台计划在后续版本中基于同一套原生架构适配。
* 首次启动会自动导入已发布 1.x 版本的历史（含分组）、设置与应用排除规则，旧数据库归档在数据目录中；旧版 `.ecopastebak` 备份与窗口状态不会导入。
* 1.x 中的部分设置与操作已移除或改为固定行为：按类型采集的开关与采集顺序、悬停工具栏、中键动作、强制纯文本粘贴，以及设置搜索与恢复默认。
* 当前构建使用 ad-hoc 签名，未经过 Apple 公证。首次打开如被 macOS 拦截，请前往「系统设置 → 隐私与安全性 → 仍要打开」允许运行。
* 粘贴需要辅助功能权限；完全磁盘访问仅用于预览磁盘上的图片文件。
