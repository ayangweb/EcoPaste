# 更新日志

## [2.0.1](https://github.com/ayangweb/EcoPaste/releases/tag/v2.0.1) (未发布)

### ✨ 新功能

* 将 Windows 剪贴板预览改为与 macOS 一致的 NSGo 锚定 Popover：锚定选中历史行右侧并垂直居中，限制在当前显示器工作区内，点击外部关闭，选中行滚出视口时隐藏并在回到视口后恢复 ([c37e5a1b](https://github.com/ayangweb/EcoPaste/commit/c37e5a1bb413c415d3aeb5b58c682e34b9c06854))
* 为 Windows 设置窗口新增 macOS 风格问号说明按钮并统一使用 NSGo 官方控件：将分区分组与设置行的补充说明收进悬停问号卡片，长说明在气泡宽度内自动换行，操作按钮改为官方胶囊按钮、备份密码改用官方对话框，设置失败提示统一显示本地化标题与具体原因 ([47cfc4bf](https://github.com/ayangweb/EcoPaste/commit/47cfc4bf6cd39afe159f9c084aea52e74c164221))
* 将 Windows 与 Linux 的独立悬浮胶囊栏改为单一面板结构：42pt 胶囊栏区域收进同一个圆角面板内，并通过 1pt 分割线与搜索、列表和底栏内容区分隔，不再使用 10pt 透明间隙拼接两个独立元素 ([289d0aca](https://github.com/ayangweb/EcoPaste/commit/289d0aca1f2ee3ef274103e7f0b5dc3b9fdfd6a6))
* 将 Windows 与 Linux 桌面界面与 macOS 双窗口布局对齐：包含六个 Kubai 图标标签页的设置窗口，以及独立的无边框剪贴板面板，支持分类胶囊、搜索、筛选菜单、富历史列表、预览浮层与窗口置顶行为 ([193e75de](https://github.com/ayangweb/EcoPaste/commit/193e75deef294938905c35e90575a63a0d7e177a))
* 为 Windows 与 Linux 剪贴板面板新增键盘快捷键与 Kubai 图标快捷键帮助弹层：搜索框自动聚焦、方向键选择、Enter 与序号粘贴、复制、收藏、置顶、固定窗口、聚焦搜索、预览、删除与 Esc 逐级关闭 ([a07d2d3c](https://github.com/ayangweb/EcoPaste/commit/a07d2d3c19370bad6efc78a618fcec1ac465fd21))
* 让 Windows 剪贴板面板按跟随光标、屏幕居中或记住的位置打开，支持拖拽移动并在重启后保留面板位置 ([9831cd34](https://github.com/ayangweb/EcoPaste/commit/9831cd3425f77de6d40e8352fe833cb484216436))
* 为 Windows 新增分组管理与行右键菜单：可在胶囊栏新建、重命名和删除分组，放不下的分组收进溢出菜单，按分组筛选历史，并通过右键菜单粘贴、复制、收藏、置顶、移动到分组或删除记录；菜单与对话框保持浮层或居中显示，不再降级为底部面板 ([6300d7ee](https://github.com/ayangweb/EcoPaste/commit/6300d7ee0b9a5d3fc02961c2d8aaeeae360dd40c))
* 将 Windows 剪贴板面板的功能性图标与 macOS 统一为同一套 nsgo-iconify 图标（Tabler 与 Lets Icons 的 Pin/PinFill）：胶囊、搜索框、工具栏、筛选菜单、分组与行右键菜单（含移动到分组子菜单）、预览动作以及收藏/置顶标记改为一致线型图标，Kubai 展示类图标保持不变 ([2506fef0](https://github.com/ayangweb/EcoPaste/commit/2506fef075217413538ec9f12642d7bf94cd9b1a))
* 在 Windows 剪贴板面板显示来源应用图标：按前景应用可执行路径提取一次 64×64 PNG 图标并随应用记录保存，在历史行与预览头部展示，缺失时回退为 Kubai 类型图标 ([2752dfdd](https://github.com/ayangweb/EcoPaste/commit/2752dfdd56c764587766f51cb52affac6e379c30))
* 为 Windows 设置窗口新增快捷键录制与动态重绑：点击字段可录制或清除打开剪贴板与打开设置的快捷键，拒绝重复组合键，录制期间暂停全局热键，并在保存后立即应用新绑定 ([8984f784](https://github.com/ayangweb/EcoPaste/commit/8984f784e4a0ec9d384b38e5a6ebdc8febeeca35))
* 将 Windows 设置窗口的页面布局与 macOS 对齐：通用页分组为启动、菜单栏与快捷键；外观页为外观与显示密度；剪贴板页为历史排序；交互页为打开面板与内容处理；数据页为敏感内容、删除行为与存储 ([6199263b](https://github.com/ayangweb/EcoPaste/commit/6199263b7952c4f448ea15935bf799d571bd88be))
* 为 Windows 剪贴板设置页新增采集限制与历史记录选项：可配置文本与图片大小上限，以及历史保留时间、最大记录数与存储空间上限，选项与 macOS 一致并持久化保存 ([2265a09f](https://github.com/ayangweb/EcoPaste/commit/2265a09f075b078ac7de62b8107672ec02b7fec8))
* 在 Windows 启用历史清理循环：启动时、设置变更时与周期执行保留时间、最大记录数和存储空间限制，并在删除记录后刷新面板 ([dc1c552b](https://github.com/ayangweb/EcoPaste/commit/dc1c552b450f90637148b8e756b660cba1ddde9d))
* 为 Windows 剪贴板设置页新增与 macOS 一致的来源应用规则：列出运行中与已配置的应用，在应用浮层中自由组合采集、粘贴、敏感内容与快捷键规则，并实际作用于采集、纯文本粘贴和面板快捷键 ([b56c7e35](https://github.com/ayangweb/EcoPaste/commit/b56c7e35f600e3c5317239c5ea3e229d7886f933))
* 将 Windows 设置窗口的“关于”页与 macOS 对齐：顶部展示应用图标与标题，下方圆角信息卡提供版本与检查更新、GitHub 源代码与问题反馈链接、不含隐私内容的诊断报告复制以及打开日志目录操作 ([2fea26ec](https://github.com/ayangweb/EcoPaste/commit/2fea26ec189f93ec504969f429c45bfb96f7838d))
* 为 Windows 新增与 macOS 一致的音效设置与真实播放：可配置复制与粘贴音效，选择 Tap/水滴/轻铃内置音效，导入、替换或移除自定义音频文件并试听，复制与粘贴音效仅在剪贴板采集、复制或粘贴成功后触发 ([1ca4d9cc](https://github.com/ayangweb/EcoPaste/commit/1ca4d9ccf00dbe86840d3e2f7076bc6b354ea2c4))
* 为 Windows 新增与 macOS 一致的备份导出与恢复：可导出未加密或带密码的 `.ecopastebak` 备份，导入时选择合并或经确认后覆盖，并重载设置、来源应用规则、音效与运行状态，或替换数据库、资源与设置 ([db414d58](https://github.com/ayangweb/EcoPaste/commit/db414d5821964f6d49ccc12903c8a5da62ea1446))
* 在 Windows 再次启动 EcoPaste 时显示设置窗口，并将系统交给应用的 `.ecopastebak` 文件带入真实导入流程，按需输入密码并确认合并或覆盖 ([96335044](https://github.com/ayangweb/EcoPaste/commit/96335044fd535a6741fc13ae7e689e796c386da7))
* 为 Windows 新增与 macOS 一致的数据目录操作：打开、更改与恢复默认数据目录，迁移现有数据并重载存储、设置、音效与运行路径，提供确认对话框与进度通知 ([9fa27762](https://github.com/ayangweb/EcoPaste/commit/9fa27762fc9bad48eff3acada288e6259f57496d))
* 为 Windows 托盘菜单新增检查更新、版本号与重启项，顺序与行为与 macOS 保持一致 ([e7697136](https://github.com/ayangweb/EcoPaste/commit/e769713620bde3c955e1e09e625be44eab03a493))
* 将 Windows 文件历史行与文件预览与 macOS 对齐：历史行展开最多五个文件条目并显示类型图标与缺失文件样式，预览显示结构化文件列表、类型与大小详情、截断说明以及单张图片预览 ([5c9a17a2](https://github.com/ayangweb/EcoPaste/commit/5c9a17a22ee2f067f8ad1e6d2ff1365243c9b494))
* 在 Windows 文件历史行与预览中显示系统原生文件与文件夹图标：提取 32×32 图标并在采集时按文件类型缓存到数据库与资源目录，源文件删除后仍可显示，数据目录更改与备份恢复时同步重定位缓存 ([7fbe0377](https://github.com/ayangweb/EcoPaste/commit/7fbe03778ac81425fddb3f4245b61658de7d60c9))
* 为 Windows 补齐与 macOS 一致的历史备注功能：在历史行与预览中显示备注，可通过预览动作、Ctrl+M 或居中多行编辑框添加与编辑备注并给出保存反馈，自动去除首尾空白并限制 256 字符；开启“保存后收藏”时自动收藏，清空备注保留收藏状态 ([20d1cc96](https://github.com/ayangweb/EcoPaste/commit/20d1cc96ee3fcddcf945b9031fb722b7646dd75e))
* 为 Windows 启用未引用缓存清理：在启动时与每日定期清理超过 1 小时宽限期且未被历史记录引用的图片、来源应用图标与文件类型图标，并与历史清理、备份恢复及数据目录变更串行执行 ([b83595b4](https://github.com/ayangweb/EcoPaste/commit/b83595b444668e198b305c393330b7278edd0e35))
* 为 Windows 新增原生应用菜单：自动隐藏的菜单栏提供打开剪贴板、检查更新、设置、重启与退出等 EcoPaste 动作，以及本地化的编辑与窗口标准菜单角色，菜单快捷键与文案随界面语言及备份恢复同步刷新 ([3e643b63](https://github.com/ayangweb/EcoPaste/commit/3e643b633ee0862744fe2b7dedb88fe2ad64be81))
* 为 Windows 新增任务栏 Jump List 快速操作：提供“打开剪贴板”与“设置”任务，界面语言切换或备份恢复后同步重建 ([81eec562](https://github.com/ayangweb/EcoPaste/commit/81eec562b36b2f901c68cc9f897a35ea1dd74eb7))
* 将 Windows 剪贴板面板的选择与点击行为与 macOS 对齐：打开面板和切换筛选后自动选中首行，刷新时保留选中项，删除后选中邻近行，按设置执行清空筛选与滚动到顶部，支持用 Space 切换预览（包括在空搜索框中），延迟单击动作使双击只触发双击动作，并新增 Ctrl+N 新建分组与 Esc 逐级关闭 ([12863f20](https://github.com/ayangweb/EcoPaste/commit/12863f20b3ff47a9b872b75f005a7ef7e158afba))
* 将 Windows 历史行布局与 macOS 对齐：使用 30pt 图标列、13pt 标题并按显示密度分配标题与预览行数，图片按内容宽度与密度最大高度等比缩放，文件行按密度数量截断，收紧详情间距，备注行悬停时显示原始内容 ([fb4909ac](https://github.com/ayangweb/EcoPaste/commit/fb4909ac1c69a24036e33f6d2ecef88501c8dd0e))
* 将 Windows 历史行右键菜单与快捷动作与 macOS 对齐：按条目类型显示打开链接或邮箱、在文件夹中显示文件或路径、保存图片与编辑备注，并接入真实的 Windows 打开、定位与 PNG 保存动作及本地化失败提示，新增 Ctrl+O 快捷键 ([374bb92d](https://github.com/ayangweb/EcoPaste/commit/374bb92db87dafbd38e7df821f3f9a1393c95384))
* 将 Windows 剪贴板面板的键盘导航与预览态按键与 macOS 对齐：Home/End 与 Ctrl+↑/↓ 跳到首行或末行，PageUp/PageDown 按可视行翻页，Ctrl+Alt+C 将文本按纯文本复制，Ctrl+V 粘贴，预览打开时方向键与翻页键保持预览并刷新选中项，条目动作会先关闭预览 ([0ec7678e](https://github.com/ayangweb/EcoPaste/commit/0ec7678e5d82dd1d4aa6dbdd54706fd2e689b936))
* 让 Windows 设置窗口像 macOS 一样随当前页面动态调整高度：内容高度限制在 420 到 680 点之间并按当前显示器工作区封顶，保持窗口位置，必要时把窗口夹回工作区边距内 ([b1b4bdef](https://github.com/ayangweb/EcoPaste/commit/b1b4bdefaa75c2e8545f81d87a701afae6989057))
* 将 Windows 剪贴板预览浮层与 macOS 对齐：13pt 加粗单行标题与 11pt 单行元信息并保持 3pt 间距，正文去掉嵌套底色并支持拖选复制，文件预览改为透明列表并使用 44pt 行高、40pt 图标、12pt 图标间距与 10pt 行距 ([2b8a9f8d](https://github.com/ayangweb/EcoPaste/commit/2b8a9f8dad88826c3b80626ffba8b6bcb2dd5778))
* 让 Windows 历史列表像 macOS 一样按 80 条分页加载：滚动接近列表末尾时自动加载下一页，按条目去重追加并保持当前选中项与预览状态，到达末尾或加载失败后停止继续请求 ([e0dc0f7f](https://github.com/ayangweb/EcoPaste/commit/e0dc0f7f9daee9a57370be004dc2b8a465e2f710))
* 在 Windows 按住 Ctrl 时显示与 macOS 一致的快捷键提示：工具栏的置顶、设置、快捷键帮助与新建分组图标换成 P、逗号、K 与 N 徽标，历史列表前十个可见行隐藏来源图标并显示 1..9,0 徽标，滚动时重新编号，松开修饰键或失去焦点后恢复原图标，同时 Ctrl+1..0 粘贴改为以首个可见行为起点 ([148eed89](https://github.com/ayangweb/EcoPaste/commit/148eed896babcb072af9c607328ae9ee75d73daa))
* 在 Windows 与 Linux 上像 macOS 预览浮层一样按原始像素比例显示预览图片：保持宽高比，小图不放大，大图缩小到可用预览区域并居中显示 ([26708b93](https://github.com/ayangweb/EcoPaste/commit/26708b936860af4abea9cb19311cd65e27a04fff))
* 将 Windows 剪贴板面板顶部与底部与 macOS 对齐：搜索区改为无底框无图标 14pt 文本，工具栏改为清空、筛选、设置、置顶顺序的 26pt 图标并保持 2pt 间距，新建分组按钮缩为 24pt，底部改为 30pt 无分隔线栏并显示 11pt 计数与 26pt 快捷键按钮 ([6bfab054](https://github.com/ayangweb/EcoPaste/commit/6bfab05431b7f96f1b4c6b0f0aaeb02b07472c98))
* 像 macOS 一样在 Windows 与 Linux 历史行中显示行内颜色色块：颜色条目渲染 20pt 圆形标记（半透明外环、实心内圆，半透明颜色与渐变带棋盘格底纹），复用 NSGo 官方 CSS 颜色与渐变解析，标题在色块旁自动让位 ([dc7a0c29](https://github.com/ayangweb/EcoPaste/commit/dc7a0c29c18c36e39d2da9a1cb7ea18d5823238e))
* 将 Windows 与 Linux 胶囊栏间距与 macOS 对齐：左侧保留 12pt、右侧留白 8pt，胶囊与分组胶囊间距改为 5pt（图标与文字间距独立保持 6pt），并将分组圆点增大到 10pt ([ce681df6](https://github.com/ayangweb/EcoPaste/commit/ce681df6447be4838adfca52a50bf824671514ef))
* 让 Windows 与 Linux 历史行卡片外观与 macOS 一致：每行带轻微卡片底色并在悬停时抬亮，选中行改用强调色选区填充与对应的选中文字色（标题、预览、详情与文件名），选中项变化时原地更新颜色而不重建行卡片 ([99d19494](https://github.com/ayangweb/EcoPaste/commit/99d1949410de287b8a765f7cd4414f72be39e5a0))
* 让 Windows 与 Linux 面板空状态与 macOS 一致：使用无底纹 44pt Kubai 插图，标题改为 13pt 次要色、说明改为 11pt 弱化色，图标与标题间距 8pt、标题与说明间距 4pt，并统一分组与文件空状态图标 ([a1e9f3ae](https://github.com/ayangweb/EcoPaste/commit/a1e9f3ae0686ceb5f9c66e9eabdcd3d66a51afa0))
* 将 Windows 与 Linux 面板工具栏图标按钮与 macOS 对齐：常态图标使用次要文字色且不显示常驻底色（包括清空历史按钮），筛选、置顶与快捷键处于激活态时仅以强调色着色，圆角改为 6pt，悬停与按下底色分别改为 6% / 12% 文字色 ([222a23a7](https://github.com/ayangweb/EcoPaste/commit/222a23a7a768f2ce84f43fd3503c523586c4dd5d))
* 将 Windows 与 Linux 胶囊栏外观与 macOS 对齐：未选中胶囊使用淡中性底色与 66% 透明度文字，选中胶囊改为更深的底色与全浓度文字（不再使用强调色着色），并同步浅色/深色下的悬停底色 ([e19b1abb](https://github.com/ayangweb/EcoPaste/commit/e19b1abbce3994b1d20cb35c6167794923a50859))
* 将 Windows 与 Linux 胶囊栏前导标记与填充与 macOS 对齐：全部、收藏与分组标签前分别使用灰、系统粉与靛紫圆点，未选中胶囊常态透明仅悬停显示底色，深色选中态使用稳定的 18% 白色填充，浅色因 NSGo 纯白表面保留文字色透明填充 ([6d52bb44](https://github.com/ayangweb/EcoPaste/commit/6d52bb441190ae3ae4268fa127b3b23186e386a7))
* 将 Windows 与 Linux 历史列表间距节奏与 macOS 对齐：历史卡片间距由 2pt 增至 10pt，对应 macOS 表格的单元间距与行卡片内缩留白 ([881f298e](https://github.com/ayangweb/EcoPaste/commit/881f298ef7504bb567defe4703e2d44656a57114))
* 将 Windows 与 Linux 胶囊栏改为浮在主面板卡片上方的独立 42pt 圆角浮条，保留 10pt 间距与轻微浮层阴影，面板窗口高度随之调整为 436×628 以保持主卡片 420×560 高度 ([55131203](https://github.com/ayangweb/EcoPaste/commit/551312033b947c16b9953e2f496020fa1e2ce9d6))
* 将 Windows 与 Linux 滚动条改为 macOS 风格的覆盖式滚动条：面板列表、设置页与多行输入框只在滚动时淡入显示柔和胶囊滑块，不再常驻高亮滚动条 ([ce568a5a](https://github.com/ayangweb/EcoPaste/commit/ce568a5ab9f68fe22484b9252089071d5f43cbbd))
* 将 Windows 与 Linux 历史行选中底色改为 macOS 选区底色（浅色 `#0064E1` / 深色 `#0059D1`），替代更亮更饱和的强调色填充 ([ca43f201](https://github.com/ayangweb/EcoPaste/commit/ca43f201ff2048bdbb21ba6c8b776516a025d1f7))
* 将 Windows 与 Linux 设置窗口标签栏颜色改为跟随应用主题：选中标签底色、激活与未激活的图标和文字颜色以及底部分隔线均取自 NSGo 主题色板，替换原先写死的蓝色与灰色值 ([6b4bae4f](https://github.com/ayangweb/EcoPaste/commit/6b4bae4f74b3c9da7505d1842dc8fdbbe2a69fe7))
* 抬亮 Windows 与 Linux 深色面板及胶囊浮条表面以接近 macOS 磨砂玻璃明度（浅色保持白色表面），使卡片、胶囊填充、搜索与底部文字层级与 macOS 截图一致 ([3f43bd6e](https://github.com/ayangweb/EcoPaste/commit/3f43bd6edf809e434471ac043ed4926ba76ff092))
* 像 macOS 一样在 Windows 与 Linux 历史列表中高亮搜索关键词：在行标题、预览、元信息、备注与文件名中用不透明米黄/金色高亮底与近黑文字标出命中词，选中行依然清晰可读，查询变化时同步清除标记 ([7cd79d11](https://github.com/ayangweb/EcoPaste/commit/7cd79d110375f0806d60c71c144a6cb0584b40dc))
* 像 macOS 一样在 Windows 与 Linux 预览卡片中渲染剪贴板 HTML 与 RTF 富文本：支持加粗、斜体、下划线、删除线、标题、列表、链接、等宽代码与行内颜色/背景色，在浅色与深色下自动保持文字可读，解析为空时回退纯文本；敏感内容脱敏预览不再暴露富文本标记，仅显示脱敏纯文本 ([cad90f46](https://github.com/ayangweb/EcoPaste/commit/cad90f4663230be2fd8e4b1c3ebd0622ce158e86))
* 让 Windows 与 Linux 剪贴板面板在每次激活显示时像 macOS 一样用 0.14 秒 ease-out 曲线淡入，隐藏重开后重新淡入，系统开启减少动态效果时跳过动画直接显示 ([7e736419](https://github.com/ayangweb/EcoPaste/commit/7e736419aa2d8703facff52505ea03d6c798970e))
* 像 macOS 预览一样在 Windows 支持 Ctrl+C 复制预览选区文字：只复制选中片段并保持预览打开，经自写保护写入剪贴板不新增历史记录，无选区或选区失效时回退为复制整条并关闭预览 ([00cabbda](https://github.com/ayangweb/EcoPaste/commit/00cabbdaeb687ec891c5f91e7dc4d79429f5975c))
* 支持把 Windows 面板中的历史行拖出为文件：文件条目携带原文件、图片条目携带原始 PNG、文本条目暂存为 `.txt` 文件；拖拽被其他应用接受后未置顶面板自动隐藏，取消拖拽或已置顶时保持打开 ([62c781b6](https://github.com/ayangweb/EcoPaste/commit/62c781b63606d44c12dd940d9ecd37654a9979e0))
* 在 Windows 与 Linux 剪贴板面板中用原生 Toast 栈显示成功与失败提示：提示悬浮于底部栏上方而不挤压布局，成功约 4 秒、失败约 8 秒后自动消失，新提示原位替换旧提示，并在面板隐藏时清除 ([0b33cee2](https://github.com/ayangweb/EcoPaste/commit/0b33cee295c1af187d721bd110b96283d07c71b4))
* 在 Windows 与 Linux 设置窗口中用原生 Toast 栈显示加载、成功、警告与失败提示：将内联通知卡与错误页脚替换为底部悬浮 Toast，加载转结果原位更新，成功约 4 秒、警告与失败约 8 秒后自动消失，加载提示保留至操作结束 ([9d60231d](https://github.com/ayangweb/EcoPaste/commit/9d60231d801d06ae04ece48d863fd26e97f844fd))

### 🐛 问题修复

* 移除 Windows 来源应用 Logo 与文件图标的圆角底块，并改用 Shell 的 256px 巨幅图标列表提取文件图标，让历史行与预览图标保持清晰 ([b1335bf7](https://github.com/ayangweb/EcoPaste/commit/b1335bf745e1f58699b433d97cab4b488eed3aa9))
* 将 Windows 设置“关于”页的操作按钮改为无底色的强调色文字链接，悬停与按下不再出现灰色胶囊背景，并像 macOS 一样在悬停时提亮、按下时压暗文字 ([fb138b28](https://github.com/ayangweb/EcoPaste/commit/fb138b28fe9bae725c4235b389e14ba7ba9e9af2))
* 将 Windows 预览 Popover 的箭头与卡片边框合并为一条连续轮廓绘制，边框绕过箭头外缘而不再从箭根穿过 ([01378e8a](https://github.com/ayangweb/EcoPaste/commit/01378e8a988cb70fb23c5b526646be455d82eb30))
* 修复 Windows 选中历史行在悬停时切换明暗外观后选区底色不随主题更新的问题 ([488fd98d](https://github.com/ayangweb/EcoPaste/commit/488fd98d3f25fef6adf1f3be383de079eee0fa64))

* 修复 Windows 历史行选中后被鼠标悬停底色覆盖的问题，选中行在悬停时仍保持选区底色 ([16b35df7](https://github.com/ayangweb/EcoPaste/commit/16b35df70d2a44e7b98b2d86191a6fb5f16bcf89))
* Windows 预览 Popover 内容与 macOS 保持一致：仅保留标题、meta 与正文/文件/图片，移除来源应用图标、关闭按钮与动作胶囊，条目动作继续由右键菜单与快捷键承担 ([16b35df7](https://github.com/ayangweb/EcoPaste/commit/16b35df70d2a44e7b98b2d86191a6fb5f16bcf89))
* Windows 预览 Popover 增加 macOS 风格箭头，卡片与面板保持一个箭头长度的距离，箭头尖端贴合面板边缘，不再将卡片贴在窗口上 ([16b35df7](https://github.com/ayangweb/EcoPaste/commit/16b35df70d2a44e7b98b2d86191a6fb5f16bcf89))

* 在 Windows 与 Linux 面板中选中已可见的历史行时保持滚动位置，仅在选中项不可见时像 macOS 一样将其完整滚动到视口边缘，不再把选中行跳到列表顶部 ([a13237da](https://github.com/ayangweb/EcoPaste/commit/a13237da59de4952dfe25a140c992c38e278ee1e))
* 恢复 Windows 剪贴板条目图标与内容之间的 11pt 间距，解决条目内容与图标贴在一起显得拥挤的问题 ([940d47ff](https://github.com/ayangweb/EcoPaste/commit/940d47ff54b3a81839a18f84afac7b568ced783d))
* 将 Windows 面板图标按钮的图标在工具栏槽位内水平与垂直居中，使搜索框旁的清空、筛选、设置与固定按钮整齐对齐 ([2da2ba48](https://github.com/ayangweb/EcoPaste/commit/2da2ba4857eee2e34cc6696a242cbee9ffc2e507))
* Windows 面板清空历史按钮在空历史时保持可用并可打开清空确认框，与 macOS 保持一致 ([e62bab1b](https://github.com/ayangweb/EcoPaste/commit/e62bab1b0d7899ec19e8bce6bbc60572590d188f))
* Windows 工具栏筛选图标空闲态改用次级弱色、筛选激活时使用系统强调色，并随明暗主题切换实时刷新，与 macOS 保持一致 ([16b2da25](https://github.com/ayangweb/EcoPaste/commit/16b2da25d4c74022eb22d91d1eda32d75365ceb9))
* Windows 面板底栏在加载历史时以三级弱色显示加载文案，空历史时显示本地化 0 计数，与 macOS 保持一致 ([66d7cc20](https://github.com/ayangweb/EcoPaste/commit/66d7cc20b5a3535c13f625a0e559abf9a1ffe103))
* 为 Windows 托盘与应用菜单的“退出”项补齐 `mod+q` 快捷键提示与绑定，与 macOS 保持一致 ([93c3e303](https://github.com/ayangweb/EcoPaste/commit/93c3e303649f16c32298bb45ba78e59bfce3119a))
* Windows 图片预览元信息在条目带像素尺寸时以本地化尺寸开头，缺失时回退为类型名，与 macOS 保持一致 ([6bfa8f45](https://github.com/ayangweb/EcoPaste/commit/6bfa8f45c620777df05765fa33b506b1c6e192ce))
* 在 Windows 深色外观下让富文本预览的 `<mark>` 使用深色金色高亮背景，同时保留显式 CSS 背景色 ([1db4b3be](https://github.com/ayangweb/EcoPaste/commit/1db4b3beb06725fb552281afdb93979257a3f4bb))
* 在 Windows 于亮色与深色外观之间切换时，实时刷新面板与设置页已捕获的配色，包括胶囊按钮、快捷键弹层、分组浮层、备注操作按钮、设置页 tab 与备份密码弹窗 ([11bf7e25](https://github.com/ayangweb/EcoPaste/commit/11bf7e25d5f379f5e256ceb94ae91b7b2b7c28d9))
* 让 Windows 胶囊收藏/分组圆点与选中填充随亮色或深色外观取色，采用与 macOS 一致的系统粉与靛蓝亮暗色值，并在主题切换时同步更新 ([7c8cd790](https://github.com/ayangweb/EcoPaste/commit/7c8cd7904d5f714909798e6ac7b8355055bf9f3c))
* 为 Windows 历史行右键菜单“移动到分组”子菜单的“未分组”与自定义分组之间添加分隔线，与 macOS 菜单保持一致 ([a4ad0663](https://github.com/ayangweb/EcoPaste/commit/a4ad06630ed442d5e8be7fe7a1ddf61f0196005f))
* 修复 Windows 在预览态按 Delete 删除受保护条目或取消删除确认时预览被提前关闭的问题：现在受保护条目或取消确认会保留预览，仅在确认并实际执行删除后关闭预览，与 macOS 保持一致 ([8628f047](https://github.com/ayangweb/EcoPaste/commit/8628f047767e64f80fc58b77eadaedf441f8f4d3))
* 为 Windows 历史行右键菜单的粘贴与复制为纯文本项显示 Enter 与 Ctrl+Alt+C 快捷键提示，与面板实际生效的快捷键及 macOS 菜单保持一致 ([d55a8e57](https://github.com/ayangweb/EcoPaste/commit/d55a8e57d0d7e1887f34f74b85bb31802101e9de))
* 修复 Windows 面板搜索框为空时按 Delete 或退格无法删除当前条目的问题：空查询下两键均可删除选中条目，输入查询后仍用于编辑文本，列表聚焦时退格也可删除，与 macOS 保持一致 ([c28b5bf3](https://github.com/ayangweb/EcoPaste/commit/c28b5bf3c15dffca015785037825ff247fb4ff6c))
* 修复 Windows 关闭面板浮层与确认对话框后焦点悬空的问题：分组命名、备注编辑、筛选菜单、快捷键帮助、清空与删除确认及预览失败关闭后都会把焦点交还搜索框，并补齐筛选菜单按 Esc 关闭且恢复焦点，关闭后可以直接继续输入查询并使用面板快捷键 ([275d8e6d](https://github.com/ayangweb/EcoPaste/commit/275d8e6dced13c4494d0198d4e5fb938cd209a5a))
* 修复 Windows 通过 Space、Esc 或关闭按钮关闭预览后焦点悬空的问题：现在会把焦点交还搜索框，预览卡片卸载后可以直接继续输入查询并使用面板快捷键 ([dc808b8f](https://github.com/ayangweb/EcoPaste/commit/dc808b8f4d960188497037071b481ec7098f8fc6))
* 修复 Windows 预览加载失败或打开失败条目预览时停留在加载态且无提示的问题：现在会关闭预览并显示本地化预览失败标题与后端原因；拖拽历史条目解析文件失败时也会显示本地化拖拽失败标题与原因，不再静默失败 ([d3a57037](https://github.com/ayangweb/EcoPaste/commit/d3a57037d6fcc192a16bfa5aec0ac1fcf0a691f5))
* 修复 Windows 粘贴注入 Ctrl+V 失败时静默隐藏面板的问题：现在会重新打开面板并显示本地化粘贴失败标题与系统原因，且不播放粘贴音效 ([d1401c48](https://github.com/ayangweb/EcoPaste/commit/d1401c4897a1ef91d97287bad3e7b87464b3c5d6))
* 保留 Windows 与 Linux 面板失败 Toast 的本地化操作标题并在其下显示后端错误原因，使复制、粘贴、删除、收藏、备注与分组失败不再丢失操作上下文或具体原因 ([9adfa476](https://github.com/ayangweb/EcoPaste/commit/9adfa47640e9b7ec0467cc3d8cfd29e9648cdf0a))
* 将 Windows 与 Linux 设置窗口精简为 macOS 风格：移除各行前无意义的 Kubai 图标与按钮图标，卡片行直接以标题开头、操作按钮只显示文字，仅保留标签栏、关于页与来源应用行图标 ([388d9dc2](https://github.com/ayangweb/EcoPaste/commit/388d9dc28f0f1eac212c09d7c0765dd6fc904a4d))
* 去掉 Windows 与 Linux 设置“关于”页应用图标后面的深色底块，让图标像 macOS 关于页一样直接显示 ([71b7f857](https://github.com/ayangweb/EcoPaste/commit/71b7f8577539fd5663c2fece185835baa02ac7f7))
* 将 Windows 与 Linux 预览卡片改为像 macOS 预览浮层一样按内容高度在 92 到 460 点之间自适应，不再拉伸铺满整个历史列表 ([f87c569d](https://github.com/ayangweb/EcoPaste/commit/f87c569d01258c781062c55ec4339083c26aee67))
* 通过当前页面所属的窗口作用域调整 Windows 设置窗口高度，使其像 macOS 一样随各标签页内容高度缩放，而非停留在初始高度 ([7a9f243d](https://github.com/ayangweb/EcoPaste/commit/7a9f243d0b3785319a86c1605ae0fd5956518d50))
* 将 Windows 与 Linux 面板确认对话框的取消按钮改为次要中性底色，使保留、危险与主要操作保持清晰的 macOS 风格层级 ([ac1d7f45](https://github.com/ayangweb/EcoPaste/commit/ac1d7f45b0518ae3ac9cb693f2ec9494346ffdea))
* 修复 Windows 设置下拉框显示空白或选中项不更新的问题：选项值改为使用设置存储中的真实常量，修改后立即刷新并在保存失败时回滚 ([a1516dfb](https://github.com/ayangweb/EcoPaste/commit/a1516dfbaf9460e97fc66ac3f3f7c731357694b2))
* 按 macOS 截图采样色微调 Windows 与 Linux 深色面板与胶囊浮条的表面抬亮比例，使浮条亮于主卡片、行卡片略高于主卡片 ([ed5125d1](https://github.com/ayangweb/EcoPaste/commit/ed5125d15d84ab2975bfbfe6ae70201cd45324bd))
* 为 Windows 与 Linux 深色面板及胶囊浮条表面加入轻微冷灰蓝调，使色彩贴近 macOS 磨砂玻璃而非纯中性灰 ([43c2c595](https://github.com/ayangweb/EcoPaste/commit/43c2c5955464fc7d436f257ba04786fbce2f8b83))
* 将 Windows 历史清理与备份恢复、数据目录迁移串行化，避免清理循环访问已被替换的数据库或资源目录 ([fd0758a9](https://github.com/ayangweb/EcoPaste/commit/fd0758a9541b672f08060e5419edf4a7fb6fbd13))
* 处理 Windows 全局快捷键被占用或无法注册的问题：保存设置时显示本地化的占用或注册失败原因，回滚存储的快捷键并恢复原绑定，忽略未变更快捷键的占用冲突，并在录制暂停期间仍校验新的快捷键 ([3bd9783f](https://github.com/ayangweb/EcoPaste/commit/3bd9783f8f83d12f901a4e973204300b92d678a9))
* 修复 Windows 与 Linux 历史列表滚动复用行时仍显示上一条内容的问题：复用后的行现在显示当前条目的标题、图标与条目标识 ([e79a22e3](https://github.com/ayangweb/EcoPaste/commit/e79a22e3ff60bd932586316c1039d04d6e53932f))
* fix(clipboard): 保留纯空白剪贴板内容 ([e13f4629](https://github.com/ayangweb/EcoPaste/commit/e13f4629183427b7d7dd87e764300035913d1a94))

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
