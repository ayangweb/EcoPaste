# 28. 剪贴板内容编辑（2027-01-01）

## 需求梳理

围绕 GitHub Issues 中“编辑已保存的剪贴板文本”这一需求，整理了以下 Issue：

| Issue | 标题 | 核心诉求与场景 |
| --- | --- | --- |
| #324 | 添加一个在剪贴板里再次编辑的功能 | 最早期需求：希望已采集的记录可以再次编辑，而不必粘贴到外部再复制回来 |
| #1125 | Ability to edit existing clipboard entry | 粘贴前就地修改长命令，文本条目需要明确的编辑入口 |
| #1133 | 添加剪贴板文本鼠标右键的文件编辑功能 | 右键文本条目进入编辑；需要撤销/重做等基础编辑能力 |
| #1145 | 添加在剪切板中直接修改所复制的功能 | 复制内容需要小改时，当前必须粘贴到别处、修改后再复制，流程割裂 |
| #1214 | 希望可以编辑已经复制的内容 | 长文本只需要其中一段，希望编辑后截取使用 |
| #1239 | 增加编辑功能 | 明确要求：已保存文本的右键菜单增加“编辑”，直接编辑并点击保存 |
| #1374 | 建议增加剪贴板编辑功能 | 把 EcoPaste 当收藏夹高频使用，保存的内容经常需要改动 |
| #1392 | 请求增加对复制文本的编辑功能 | 右键文本弹窗进入编辑，期望接近用记事本编辑的体验 |
| #1425 | 希望增加多选、文字编辑、图片贴屏支持 | 已在记录中的文字可以编辑（多选部分已由 #1592 覆盖） |
| #1429 | 请求增加剪贴板文本编辑功能和批量删除多条记录 | 编辑后直接复制修改好的文本，避免外部中转（批量删除已由 #1592 覆盖） |
| #1086 | 剪切板文本编辑功能或者选择文本功能 | 只需要长文本中的片段，希望有窗口展示原文并可自由复制/编辑；已在预览中支持选区复制，维护者说明暂不支持直接编辑原文 |
| #1490 | Allow selecting part of the text in Preview and copying only the selection | 预览中选区复制；已随预览文本选择能力关闭，不等同于原地编辑记录 |

汇总出的共性场景：

- **改完再贴**：长命令、SQL、路径、模板文本需要在粘贴前做少量修改。
- **截取片段**：长文本中只保留有用的一段，删掉其余部分。
- **当收藏夹维护**：保存的提示词、常用回复、账号备注等会持续更新。
- **统一入口期望**：用户一致提到右键菜单、编辑窗口、保存按钮，不需要外部应用中转。

关键边界：图片、文件等非文本条目没有可编辑的文本载体；富文本条目（HTML/RTF）编辑后无法保留原有富文本结构。

## 同类产品调研

| 产品 | 编辑能力与交互 | 优点 | 局限 |
| --- | --- | --- | --- |
| CopyQ | 独立窗口编辑条目，支持纯文本/富文本与脚本命令 | 编辑能力强、灵活 | 界面与交互偏工具化，学习成本高，与轻量剪贴板面板割裂 |
| Ditto | Windows 经典列表，聚焦粘贴选项、分组与快捷键，文本编辑不是主路径 | 粘贴选项丰富、稳定 | 就地编辑体验弱 |
| ClipClip | 带分类收藏，支持编辑文本并保存为片段 | 收藏维护路径清晰 | 偏重片段库管理，界面信息密度高 |
| Paste（macOS） | 卡片/钉板式管理，强调视觉预览与组织 | 展示与分类优秀 | 偏向管理与展示，快速小改文本不是核心路径 |
| Raycast | 命令面板式剪贴板历史，核心是搜索、固定与快速粘贴，编辑偏向片段 | 键盘流顺畅 | 不对历史文本提供完整的原地编辑体验 |
| Maccy | 轻量 macOS 菜单栏工具，聚焦搜索与快速粘贴 | 轻量、快 | 没有完整文本编辑器 |
| Win+V | 系统剪贴板历史，仅粘贴/固定/删除/清空 | 零配置 | 不支持编辑 |

对 EcoPaste 的启发：不做独立编辑器应用、不做富文本编辑；提供一个从列表上下文直达的轻量编辑框，显式保存/取消，把“改完再贴”和“截取片段”变成一步操作，同时不破坏列表顺序、收藏、置顶、分组和备注。

## 设计决策

| 维度 | 方案 | 理由 |
| --- | --- | --- |
| 入口 | 右键文本条目“编辑文本…”（⌘E / Ctrl+E）与可自定义快捷键 | 覆盖鼠标与键盘用户；非文本条目、右键菜单和快捷键都不提供入口 |
| 编辑器 | 面板旁侧 popover（macOS）/模态对话框（Windows/Linux），多行文本区域 | 不遮挡历史列表；多行内容有足够空间；两端交互语义一致 |
| 保存/取消 | 保存按钮、取消按钮、Esc 取消、⌘S 保存；未改动保存直接关闭不写库 | 显式提交，避免误触；不产生无意义写入与提示 |
| 脏数据保护 | 点击外部仅在内容未改动时关闭；Esc/取消始终丢弃 | 防止误点丢失草稿；明确取消路径仍然直接 |
| 富文本 | 编辑区显示纯文本；有富文本子类型时展示提示“保存后仅保留纯文本”；未改动不写库 | 避免实现高成本富文本编辑器；用户明确知情 |
| 失败处理 | 保存失败保留编辑器和草稿并提示错误；打开失败给出错误提示 | 不丢用户输入，错误可感知 |
| 数据语义 | 只更新 content/content_hash/search_text/summary/size/sub_kind/is_sensitive；不改 `updated_at`、使用次数、收藏、置顶、分组、备注、创建时间；FTS 随触发器重建 | 编辑不是“使用”，列表顺序与用户整理结果保持不变 |
| 校验 | 空字符串拒绝；纯空白允许；大小上限沿用 `capture.maxTextMb`；内容相同视为无变化保留原富文本 | 与采集规则一致；避免把富文本条目因未改动保存而降级 |
| 重复内容 | 允许与其他条目相同 `content_hash`，保留当前行身份 | 不合并/删除用户条目 |
| 敏感内容 | 编辑器展示原始文本；保存后按 `ContainsSecret` 重新计算敏感标记 | 用户需要编辑原文；脱敏只是展示/粘贴策略 |
| 系统剪贴板 | 编辑不回写系统剪贴板，后续粘贴仍走既有复用路径 | 不产生副作用，复用已有粘贴行为 |
| 历史快捷键 | 默认 ⌘E / Ctrl+E，可在设置中自定义；加入面板快捷键帮助与快捷键计数 | 与既有窗口快捷键体系保持一致 |

## 实现位置

编辑器及其他组件与面板快捷键的冲突治理另见 [快捷键与组件交互的统一路由](./29-shortcut-interaction-routing.md)。该方案统一输入、选区、Popover、菜单与模态交互的按键归属，取代预览复制等分散保护。

- **共享层**：`internal/presentation/history.go`（`EditContent`、`EditSave`）、`internal/presentation/shortcuts.go`（`PanelShortcuts.EditEnabled`/`Edit`）；`internal/shortcut/scope.go`（`Edit` 动作，可自定义，默认 `Primary("E")`）；`internal/settings/shortcuts.go`。
- **数据与服务**：`internal/database/items.go`（`TextUpdate`、`UpdateText` 单条 UPDATE，`WHERE id=? AND kind='text'`）；`internal/clipboard/edit.go`（`EditContent`、`Service.EditText`，复用文本子类型、敏感识别、摘要与哈希计算）。
- **模型接口与装配**：`internal/ui/history_types.go`、`internal/desktopui/models.go`、`internal/app/history_edit.go`、`internal/desktopapp/history_edit.go` 及 `windows_history.go`/`linux_history.go`。
- **macOS**：`internal/ui` 的 `history_actions.go`/`history_panel.go`/`history_events.go`；`internal/native/macos/panel_edit_popover.go`（popover 构建、布局、保存/取消、脏数据拦截、语言刷新）、`panel_props.go`、`panel_observer.go`、`panel_i18n.go`、`panel_note_popover.go`（复用 popover 按钮与锚点）、`popover.go`、`text_input.go`（⌘S 保存）、`table.go`/`table_menu.go`/`table_datasource.go`、`panel_shortcut_keys.go`、`panel_shortcuts.go`、`settings_shortcuts.go`。
- **Windows/Linux**：`internal/desktopui` 的 `history.go`/`history_actions.go`/`history_selection.go`/`panel_dialogs.go`/`panel_row_menu.go`/`panel_keys.go`/`panel.go`/`settings_shortcut.go`。
- **文案**：`internal/i18n/keys.go`、`locales/zh-CN.json`、`locales/en-US.json` 新增菜单、编辑器标题、富文本提示、成功/失败提示、错误与快捷键文案。

## 测试与验证

新增/补充测试：

- 服务层 `internal/clipboard/edit_test.go`：编辑后元数据与 `updated_at` 不变、FTS 新旧搜索、文本子类型/空白、富文本退化与提示标记、非文本/缺失/空串/超限拒绝、无限大小设置、重复 hash、敏感标记重算、编辑后两种粘贴路径只写编辑后的纯文本。
- 仓储 `internal/database/items_test.go`：`UpdateText` 保留身份字段（创建/更新时间、使用次数、备注、收藏），拒绝改写图片行。
- 共享界面 `internal/desktopui/panel_edit_test.go`：右键编辑保存+通知+刷新、⌘E 打开与失败保留草稿、取消丢弃、富文本提示与未改动关闭、图片行无菜单项且快捷键无效、打开失败通知、多选态下快捷键不打开编辑器。
- 模型 `internal/app/history_edit_test.go`：敏感条目显示原文、富文本识别、非文本/缺失拒绝、保存更新子类型、空串拒绝、服务不可用错误。
- macOS 动作层 `internal/ui/history_edit_test.go`：打开成功清除预览并发布编辑态、打开失败提示、清除编辑态丢弃迟到的响应、保存成功/失败、取消与隐藏清理编辑态。
- macOS 原生 `internal/native/macos/panel_edit_popover_test.go`、`panel_outside_click_test.go`、`table_menu_test.go`：编辑快捷键仅对文本行生效、popover 打开/文本回填/脏数据阻止关闭/保存事件/未改动保存仅取消、富文本提示显隐与高度、右键菜单加速键、编辑 popover 存在时外部点击不隐藏面板。
- Windows/Linux 装配 `internal/desktopapp/linux_history_edit_test.go`、`windows_history_edit_test.go`：编辑内容读取（含富文本与非文本拒绝）、保存写入与 `updated_at` 保持、空串与服务不可用错误。
- 既有快捷键计数测试更新：`internal/ui` 快捷键帮助容量、`internal/desktopui/panel_keys_test.go` 自定义绑定补充 `Edit`。

自动检查：`gofmt`、`go vet ./...`、`go test ./...`、`GOOS=linux GOOS=windows go vet ./internal/desktopapp` 均通过；`task changelog` 校验片段。

未验证项：

- macOS 真机手动打开面板逐项点击/键入/⌘S 的视觉与焦点体验尚未人工验收（已由原生测试覆盖 popover 打开、文本回填、保存/取消事件与焦点保护逻辑）。
- Windows/Linux 仅通过共享界面无头测试与交叉 `go vet` 编译检查，未做真机界面交互验收。
- 富文本条目编辑后无法保留 HTML/RTF 格式，按设计仅保留纯文本。
