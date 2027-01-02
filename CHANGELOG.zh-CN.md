# 更新日志

## [2.5.0](https://github.com/ayangweb/EcoPaste/releases/tag/v2.5.0) (2027-01-02)

### ✨ 新功能

* 新增剪贴板历史多选模式，支持从搜索框旁开启多选，通过右键菜单批量复制与粘贴（含反序复制、反序粘贴）、收藏、置顶、移动分组和删除，工具栏删除按钮同样只删除选中记录（未选择时禁用），并提供按点击顺序编号、键盘操作、跨页全选、收藏和置顶记录保护，以及多选入口的用途提示。 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1592 ([1dcae88](https://github.com/ayangweb/EcoPaste/commit/1dcae887a1af218d1eec836f2a16bf28fa8434f3))

* 新增剪贴板历史文本编辑功能，可通过右键菜单或可自定义快捷键（⌘E / Ctrl+E）打开编辑框，支持显式保存与取消、防止误丢未保存内容，修改后搜索、预览与粘贴同步使用新文本，富文本条目保存时提示仅保留纯文本。 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1603 ([54b91a8](https://github.com/ayangweb/EcoPaste/commit/54b91a831b555620857d6bffe38534c2405c4879))

* 支持将中键点击条目设为复制、粘贴或纯文本粘贴，并可独立开启中键打开剪贴板窗口。 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1606 ([7114db2](https://github.com/ayangweb/EcoPaste/commit/7114db2e4efbc2acfdec8223eac5fd1a332995f3))

* 在“列表显示”中新增“时间显示”选项，可将剪贴板历史的时间在相对时间与完整日期时间（`YYYY-MM-DD HH:mm:ss`）之间切换。 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1605 ([1edef22](https://github.com/ayangweb/EcoPaste/commit/1edef22cc7863ba80a0fda49e68bdecaed0e40c9))

* 为剪贴板分组按创建顺序分配不同的标识点颜色，方便区分相邻分组。 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1619 ([cb32898](https://github.com/ayangweb/EcoPaste/commit/cb328980656b9752a5f020bf05cc294258f81e8d))

* 新增三种备注显示模式，以独立备注区、多行摘要和全文提示清晰展示备注；可同时显示原内容与备注、悬停显示原内容或仅显示备注，悬停切换时保持条目宽度并平滑过渡。 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1610 ([23ce617](https://github.com/ayangweb/EcoPaste/commit/23ce61790a97f5dfd74eaf360034d70d9d83db2f))

* 支持通过自定义快捷键将选中的剪贴板记录移动到分组。 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1608 ([8180ac4](https://github.com/ayangweb/EcoPaste/commit/8180ac4c21b4c6546bccea833c5e0d6bbda10b9a))

* 分组标签栏支持横向滚动，切换时保留相邻分组的可见空间，并可在历史列表或空搜索框中使用左右方向键切换集合。 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1622 ([f58c052](https://github.com/ayangweb/EcoPaste/commit/f58c0528b00281a2ca590569d743af3048769a85))

* 支持默认固定剪贴板窗口，切换应用时仍置顶并保持显示。 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1627 ([7456725](https://github.com/ayangweb/EcoPaste/commit/7456725a3d410a9f333041b60121f23cd9f89660))

* 全局与窗口快捷键支持仅搭配 Shift，面板内仍优先保留文本输入与范围多选。 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1628 ([0a22a4c](https://github.com/ayangweb/EcoPaste/commit/0a22a4c1101232e4208c0f06ff8bb088481f95c4))

* 支持分别自定义选择上一项、下一项以及上一个、下一个集合的快捷键，可使用 WASD、J/K 等单字母窗口快捷键，并提供冲突校验、同步更新的快捷键设置与面板快捷键帮助，搜索框聚焦时字母键仍优先用于输入。 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1629 ([975ef5a](https://github.com/ayangweb/EcoPaste/commit/975ef5a8ab1d6fff232235a95fb70aa95fc3c0fe))

### 🐛 问题修复

* 修复 macOS 上部分应用复制链接时仅写入 URL 剪贴板表示、未附带纯文本导致无法记录的问题 - by @dyyxs-2007 in https://github.com/ayangweb/EcoPaste/pull/1594 ([76a25e6](https://github.com/ayangweb/EcoPaste/commit/76a25e6672cb5e481c58734314eb3758f9476cf0))

* 修复未固定的 macOS 剪贴板面板在点击或右键其他应用时不会自动隐藏的问题 - by @dyyxs-2007 in https://github.com/ayangweb/EcoPaste/pull/1593 ([faab9ec](https://github.com/ayangweb/EcoPaste/commit/faab9ec7b8e4d5361aec13aaaa5aaf458665bc36))

* 修复将回车键绑定为窗口快捷键后，剪贴板搜索框聚焦时快捷键不生效的问题 - by @jay23606 in https://github.com/ayangweb/EcoPaste/pull/1602 ([ebcc2f0](https://github.com/ayangweb/EcoPaste/commit/ebcc2f03530c9a0ad9cb5c1aed73834e5773f5b9))

* 移除 macOS 输入框的系统蓝色焦点边框，统一使用应用内焦点样式 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1611 ([d057f81](https://github.com/ayangweb/EcoPaste/commit/d057f81f0d9f2f73847b618b81b57ff859815671))

## [2.4.2](https://github.com/ayangweb/EcoPaste/releases/tag/v2.4.2) (2026-12-31)

### ✨ 新功能

* 使用同一张固定的自签名证书为每个 macOS 版本签名，替代临时签名，使辅助功能与完全磁盘访问权限在应用更新后继续有效 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1587 ([9d44a06](https://github.com/ayangweb/EcoPaste/commit/9d44a06358354a57221689491bec44044163dbfd))

### 🐛 问题修复

* 修复 Windows 剪贴板面板在显示或 DPI 变化后异常放大并铺满整屏浅白色、无法正常使用的问题 - by @CommonerOfWestWall in https://github.com/ayangweb/EcoPaste/pull/1578 ([bfb116e](https://github.com/ayangweb/EcoPaste/commit/bfb116e6f8778eb4b1067de7ca3aa9917cb297ae))

* 修复 macOS 设置窗口顶部页签栏在浅色与深色外观之间切换后配色未及时更新的问题 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1585 ([2d9cc7b](https://github.com/ayangweb/EcoPaste/commit/2d9cc7b3b09c68e47687094564a229d1802c1a1e))

* 移除 macOS 剪贴板面板搜索框的蓝色焦点边框 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1591 ([93ea338](https://github.com/ayangweb/EcoPaste/commit/93ea338b56d45a4419edbbe94bcafac01e3cf70b))

* 修复覆盖导入回滚失败时误删原始数据备份以及导入包含目录项的 ZIP 备份失败的问题 - by @lose-sea in https://github.com/ayangweb/EcoPaste/pull/1596 ([613d448](https://github.com/ayangweb/EcoPaste/commit/613d448fb0e38ec92c1e7aff7d6109d43cc358eb))

### ⚠️ 升级说明

* 在 macOS 上从临时签名的正式版本（2.4.1 及更早版本）升级到首个证书签名版本后，需要重新授予一次辅助功能与完全磁盘访问权限；后续更新会保留这些权限

* 修复 macOS 检查更新失败并提示错误的问题；macOS 2.1.0–2.4.1 无法自动收到本版本，需手动下载并安装一次，之后检查更新将恢复正常

## [2.4.1](https://github.com/ayangweb/EcoPaste/releases/tag/v2.4.1) (2026-12-28)

### ✨ 新功能

* Windows 发布新增单文件便携版可执行文件，并支持通过 ayangweb/Scoop-EcoPaste 桶使用 Scoop 安装与更新 EcoPaste - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1577 ([adf4bec](https://github.com/ayangweb/EcoPaste/commit/adf4bec7570c5cc137224df00b513e0f5d4b3691))

* Windows 支持将小键盘数字键和运算符键录制为全局快捷键，例如 Ctrl+Alt+小键盘 0 或 Alt+小键盘加号 可正常唤醒剪贴板面板 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1568 ([622df5d](https://github.com/ayangweb/EcoPaste/commit/622df5df6d9268c8bcee57ce4640e040a2f2fa6c))

### 🐛 问题修复

* 修复 Windows 上使用单独功能键（如 F1–F12）或自定义组合键作为全局快捷键时，剪贴板面板打开后再次按下无法隐藏面板的问题 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1569 ([8c0799d](https://github.com/ayangweb/EcoPaste/commit/8c0799d27f4019c1d51e245c1fc1e8fe80145bc1))

* 修复 Windows 上关闭“将鼠标悬停在非活动窗口上时滚动”选项或焦点仍留在原前台应用时，鼠标悬停在未激活的剪贴板面板上无法通过滚轮滚动历史列表的问题 - by @stdinin in https://github.com/ayangweb/EcoPaste/pull/1573 ([7a0c7c0](https://github.com/ayangweb/EcoPaste/commit/7a0c7c0aece9941f8a258d5bf43c5616deb54403))

## [2.4.0](https://github.com/ayangweb/EcoPaste/releases/tag/v2.4.0) (2026-12-26)

### ✨ 新功能

* 在 Windows 上新增管理员权限启动选项：开启后应用以管理员权限运行，登录启动通过每用户计划任务完成且不会弹出 UAC 权限确认，关闭后恢复标准权限运行 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1561 ([459c537](https://github.com/ayangweb/EcoPaste/commit/459c53725bdf042c22897ff20dcc53f4cb442e39))

* 新增“保留多种格式”设置（默认关闭）：开启后，同一份剪贴板内容同时包含文件和文件夹、图片、HTML、RTF 与纯文本时，会分别保存为独立的历史记录 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1559 ([24704f7](https://github.com/ayangweb/EcoPaste/commit/24704f71760a87e243fcaf54a930482c0c57a605))

* Windows 新增“接管 Win+V”设置，默认开启：按 Win+V 可唤起 EcoPaste 剪贴板面板，替代 Windows 系统剪贴板历史；可在快捷键设置中关闭以恢复系统快捷键 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1562 ([93c411d](https://github.com/ayangweb/EcoPaste/commit/93c411dc3665e4e47e78be1cf4d312d4976f4c85))

### 🐛 问题修复

* 修复 macOS 13 上打开设置窗口时应用直接退出的问题，在不支持较新系统填充色的系统上恢复设置卡片背景色 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1560 ([a32ce6f](https://github.com/ayangweb/EcoPaste/commit/a32ce6f4ac24fdeca740977f8d42fd1f29489231))

* 修复 macOS 上删除条目、清空历史和备份相关确认框：现从首次显示起即居中显示在剪贴板面板或设置窗口上方，来源窗口保持可见，关闭后恢复焦点 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1564 ([f5b5818](https://github.com/ayangweb/EcoPaste/commit/f5b5818fe41ffc87291b4a98052dd82fe060f54c))

* 修复权限提示、错误提示与设置文案中指代 EcoPaste 自身时不够明确的问题：相关文案现直接写明 EcoPaste，“此应用”仅用于来源应用规则中配置的第三方应用 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1565 ([c177063](https://github.com/ayangweb/EcoPaste/commit/c177063db1a6d19cc859d3f3aaa62e93c371af3e))

## [2.3.0](https://github.com/ayangweb/EcoPaste/releases/tag/v2.3.0) (2026-12-26)

### ✨ 新功能

* 新增独立的快捷键设置页，分为“全局快捷键”与“窗口快捷键”两区：每条快捷键可独立启用或禁用，可自定义的快捷键支持录制与冲突提示，序号粘贴、预览、关闭、列表导航等固定快捷键以只读形式展示；删除快捷键现可单独禁用或改键，搜索框为空时按 Backspace 不再必须删除选中条目 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1554 ([3b9b4c4](https://github.com/ayangweb/EcoPaste/commit/3b9b4c4331923faf3488f744d786b70d8eb44c36))

* 移除剪贴板面板中按住修饰键显示的快捷键提示；快捷键帮助弹层现随当前快捷键设置动态更新，隐藏已禁用的动作并显示自定义键位 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1554 ([3b9b4c4](https://github.com/ayangweb/EcoPaste/commit/3b9b4c4331923faf3488f744d786b70d8eb44c36))

* 新增复用时更新记录选项，开启后从 EcoPaste 复制或粘贴历史记录会刷新其使用时间和使用次数，默认关闭 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1553 ([3b783d9](https://github.com/ayangweb/EcoPaste/commit/3b783d9acd7f7c0f5ed941e17a60ce0bb5ba9f0c))

### 🐛 问题修复

* 修复 Windows 剪贴板面板在搜索框失焦后键盘快捷键失效的问题，搜索框失焦、工具栏按钮或列表获得焦点时按 Enter 仍可粘贴选中条目，Escape 可稳定关闭预览、快捷键帮助与面板 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1554 ([3b9b4c4](https://github.com/ayangweb/EcoPaste/commit/3b9b4c4331923faf3488f744d786b70d8eb44c36))

* 修复 Windows 剪贴板面板的确认框、备注编辑框和弹出菜单在覆盖历史列表空白区域时点击无响应的问题 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1541 ([9975cf4](https://github.com/ayangweb/EcoPaste/commit/9975cf483a6dd76a2b321383f046c1d703e31669))

* 修复 Windows 上复制图片或文件后剪贴板被占用、复制粘贴失效且需要重启应用的问题 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1542 ([5fdbc6b](https://github.com/ayangweb/EcoPaste/commit/5fdbc6b88407491d2f1b8edd58a7e33cc536311f))

* 修复剪贴板面板在单击复制或粘贴模式下需要等待双击间隔才执行动作的问题 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1549 ([6a9d24d](https://github.com/ayangweb/EcoPaste/commit/6a9d24d0a6f17ec0c58fe09d33682adf92421409))

## [2.2.0](https://github.com/ayangweb/EcoPaste/releases/tag/v2.2.0) (2026-12-24)

### ✨ 新功能

* 新增 Linux 平台支持：EcoPaste 现已在 Linux 上原生运行，提供剪贴板面板、设置、历史分组与搜索、富文本预览、备注、来源应用规则、音效、备份恢复、更新检查，以及 DEB、Arch 与 AppImage 安装包 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1521 ([9334eec](https://github.com/ayangweb/EcoPaste/commit/9334eec7b79b83b9de0fb7b43093099a026d320a))

### ⚠️ 升级说明

* Linux 版本提供 x64 与 ARM64 架构的 DEB、Arch 安装包与 AppImage，要求 GTK 4.14 或更高版本（例如 Ubuntu 24.04 LTS+、Debian 13+ 或 Arch Linux；Ubuntu 22.04 与 Debian 12 版本过低）。AppImage 需要 FUSE，或使用 `--appimage-extract-and-run` 运行。音效需要 GStreamer（Debian/Ubuntu 为 `gstreamer1.0-plugins-base` 与 `gstreamer1.0-plugins-good`，Arch 为 `gst-plugins-base` 与 `gst-plugins-good`）。
* 在 Wayland 下，全局快捷键通过 XDG GlobalShortcuts portal 注册，首次设置或修改时可能会弹出确认框；可选安装 GTK 4 layer-shell 包（Ubuntu 25.04+ 或 Debian 13+ 为 `libgtk4-layer-shell0`，Arch 为 `gtk4-layer-shell`）可让面板停靠在主屏顶部。合成器提供 data-control 协议时直接后台捕获剪贴板；GNOME 无 data-control 时改用 Xwayland 剪贴板桥（需要 Xwayland 与 XAUTHORITY）；两者都不可用时，其他应用中新复制的内容不会被记录，富文本写回退回纯文本。Wayland 下也无法识别前台应用或注入粘贴按键，来源应用规则仅在可识别应用时生效，按 Return 或双击会复制条目并隐藏面板。

## [2.1.0](https://github.com/ayangweb/EcoPaste/releases/tag/v2.1.0) (2026-12-21)

### ✨ 新功能

* 新增 Windows 平台支持：EcoPaste 现已在 Windows 上原生运行，提供剪贴板面板、设置、历史分组与搜索、富文本预览、备注、来源应用规则、音效、备份恢复与更新检查 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1497 ([bc42e06](https://github.com/ayangweb/EcoPaste/commit/bc42e06289ba2ea40c21c88213a524b1c660952c))

### 🐛 问题修复

* 保留纯空白剪贴板内容 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1510 ([e13f462](https://github.com/ayangweb/EcoPaste/commit/e13f4629183427b7d7dd87e764300035913d1a94))

### ⚠️ 升级说明

* 本次更新在继续支持 macOS 13 Ventura 或更高版本的同时，新增对 Windows 10/11 的支持，分别提供 x64 与 ARM64 构建。
* Windows 安装包尚未进行代码签名。打开安装包时如果出现 Microsoft Defender SmartScreen 提示，请选择**更多信息 → 仍要运行**。

## [2.0.0](https://github.com/ayangweb/EcoPaste/releases/tag/v2.0.0) (2026-12-15)

EcoPaste 2.0.0 是一次彻底重写：应用现在是使用 Go、NSGo 与 AppKit 开发的原生 macOS 程序。采集、搜索、预览与粘贴的主流程保持不变，变化集中在界面呈现、渲染方式与系统集成。

### ✨ 新功能

* 使用 Go、NSGo 与 AppKit 重写应用，不再依赖 WebView 与 Web 前端技术栈 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1478 ([d7e3113](https://github.com/ayangweb/EcoPaste/commit/d7e3113d1502419919e6e8bcb567dd59e2c8e3a9))
* 以原生面板取代 Web 界面：半透明材质、卡片式历史列表、独立分类栏展示「全部」「收藏」与分组，内容类型则收进筛选菜单 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1478 ([ef10a84](https://github.com/ayangweb/EcoPaste/commit/ef10a844a2cd1d396432dc73e265ad564a9a6bf5))
* 新增锚定所选行的原生预览浮层，纯文本、富文本、图片与文件都能在面板内直接预览，无需离开当前界面 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1478 ([753010c](https://github.com/ayangweb/EcoPaste/commit/753010c1545379c900328c070875c675aac80d4f))
* 新增原生设置窗口，以侧栏组织通用、外观、剪贴板、交互、数据与关于六个页面 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1478 ([ff500ab](https://github.com/ayangweb/EcoPaste/commit/ff500ab9de93593dd7fbb4744760493735adc622))
* 将成功、警告、错误与加载反馈统一为原生提示卡片，可堆叠并在悬停时展开 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1478 ([b9506eb](https://github.com/ayangweb/EcoPaste/commit/b9506ebc019cdf2bb4c70c845529698d954c2fa7))
* 为每个应用分别设置剪贴板规则，可组合「不记录」「复制为纯文本」「粘贴为纯文本」「跳过敏感内容」与「禁用面板快捷键」等选项 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1478 ([c51a163](https://github.com/ayangweb/EcoPaste/commit/c51a163372485f0cb1c4f2a64939bea6dc56e5a2))
* 将更新检查交给 Sparkle，使用 EdDSA 签名的 appcast 与 macOS 标准更新流程 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1478 ([f7b96ad](https://github.com/ayangweb/EcoPaste/commit/f7b96ad1db04ce0802d115138d8fc47a738d9bf0))

### ⚠️ 升级说明

* EcoPaste 2.0.0 需要 macOS 13 Ventura 或更高版本，分别提供 Apple Silicon（arm64）与 Intel（x86_64）构建。
* Windows 与 Linux 不属于 2.0.0 的支持范围；两个平台计划在后续版本中基于同一套原生架构适配。
* 首次启动会自动导入已发布 1.x 版本的历史（含分组）、设置与应用排除规则，旧数据库归档在数据目录中；旧版 `.ecopastebak` 备份与窗口状态不会导入。
* 1.x 中的部分设置与操作已移除或改为固定行为：按类型采集的开关与采集顺序、悬停工具栏、中键动作、强制纯文本粘贴，以及设置搜索与恢复默认。
* 当前构建使用 ad-hoc 签名，未经过 Apple 公证。首次打开如被 macOS 拦截，请前往「系统设置 → 隐私与安全性 → 仍要打开」允许运行。
* 粘贴需要辅助功能权限；完全磁盘访问仅用于预览磁盘上的图片文件。
