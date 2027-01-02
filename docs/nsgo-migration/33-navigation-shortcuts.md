# 33. 可自定义条目与集合导航快捷键（2027-01-02）

## 需求来源

- Issue #1616：支持方向键或可选 WASD 导航，切换集合与列表条目。此前 #1622 已实现左右方向键切换集合，但 WASD 与自定义集合键未支持。
- Issue #1615：支持自定义切换「全部 / 收藏 / 自定义分组」等集合的快捷键（例如 Ctrl+PageUp / Ctrl+PageDown）。
- Issue #1097：支持自定义条目选择快捷键（例如 Vim 风格的单键 J/K）。

三个需求统一为四个窗口快捷键：选择上一项（`moveUp`）、选择下一项（`moveDown`）、选择上一个集合（`previousCollection`）、选择下一个集合（`nextCollection`）。默认键保持 ↑ / ↓ / ← / →，不内置第二套 WASD 或 J/K 默认值，用户按需改录即可。

## 设计与复用

- 复用现有 `shortcut.Definitions()`、`settings.ShortcutBinding`、`settings.BuildShortcutChange` / `shortcut.Validate` / `shortcut.ReservedKeys`、`presentation.PanelShortcuts`、设置页录制器与面板快捷键帮助，不新增存储字段、配置格式或独立快捷键体系。
- 四个动作在 `shortcut.Definitions()` 中标记为可自定义；`pasteNth`、`preview`、`close`、`jumpFirst`、`jumpLast`、`pageUp`、`pageDown` 继续保持固定键位与禁用录制控件。Home/End、PageUp/PageDown 及主修饰键+↑/↓ 的固定别名继续保留，仍不可被其他动作占用。
- `shortcut.IsWindowStandaloneKey` 扩展为允许窗口作用域的单个 `a–z` 字母键；全局快捷键仍要求修饰键。这样 WASD、J/K 等单字母习惯可直接用于任意窗口动作，同时搜索框聚焦时字母仍由文本编辑器优先接收。
- 复用原有冲突校验：仍固定或已被其他动作保留的键位（包括已禁用但未改录的绑定）不可重复绑定；把导航动作从默认箭头改录到其他键后，原箭头被释放，可再绑定给其他动作。固定多选手势 `Shift+↑/↓` 始终保留，不随导航键改录或禁用释放，也不能绑定给任何窗口动作（包括导航动作自身）。设置页继续显示本地化的冲突提示，录制失败不提交。
- 与 #1623 Shift 单修饰键的衔接：窗口作用域因此也允许 `Shift+<键>`；搜索框聚焦时仅 Shift 的组合仍由文本编辑器或范围选择接管，列表等非文本区域按自定义绑定执行。

## 交互路由

- `internal/shortcut/interaction.go` 保留水平方向键判定并导出 `IsHorizontalArrowKey`；新增 `navigationBridgesSearch`：搜索框聚焦且无 IME 时，单字母（如 WASD/J/K）、Alt+字母、仅 Shift 的组合以及方向键仍交给输入框；带 Ctrl/Alt/Command 且不属于文本编辑约定的命名键（如 Ctrl+PageUp、Ctrl+PageDown、Alt+PageDown）可以桥接到导航动作。Shift+方向键扩选、Home/End/PageUp/PageDown 与固定别名保持原路由。
- 默认左右方向键只在集合动作仍绑定左右箭头时，于空搜索框或预览无文本选区路径切换集合；改录到非箭头键的集合快捷键（如 Ctrl+PageUp / Ctrl+PageDown）在搜索框聚焦或预览无选区时可切换集合并关闭预览；预览中的左右箭头始终留给文本/滚动，不触发集合切换。
- 多选扩展选择继续使用固定手势 Shift+↑/↓，由选择上一项/下一项的启用开关门控，不随自定义键变为 Shift+自定义键。
- 被替换掉的默认方向键不再由平台匹配。macOS `historyTableKeyDown` 对未绑定的裸方向键显式吞掉，避免 NSTableView 内置行选中成为隐藏兜底；Windows/Linux 在 `bindWindowShortcuts` 开头注册低优先级消费绑定，避免 NSGo 列表控件的内置方向键选中泄漏，同时允许后续绑定到同一方向键的其他动作优先命中。

## 平台与界面

- macOS：`panelNavigationBindings` 按 `PanelShortcuts` 解析配置键（空值回退默认键），`historyKeyActionWith` / `previewKeyActionWith` 按配置匹配并在禁用时返回 `suppress`；`navigationKeyAction` 只保留 Home/End/PageUp/PageDown/主修饰键别名等固定动作；快捷键帮助弹层与设置页显示配置后的键位。
- Windows/Linux：共享 `internal/desktopui` 的 `bindNavigationShortcut` 绑定四个可配置动作并在禁用时消费配置键；预览只对左右箭头跳过集合快捷键绑定；快捷键帮助使用配置键位。
- 文案：中英文 `settings.shortcuts.ruleWindow` / `ruleWindowWindows` 说明方向键默认用于选择条目与切换分组、可分别启用/自定义、支持 WASD 与 J/K 单字母，并说明搜索框聚焦时字母仍用于输入；设置标题保持原有本地化文案，快捷键帮助随当前配置实时显示。

## 实现位置

- `internal/shortcut/scope.go`、`internal/shortcut/interaction.go`
- `internal/presentation/shortcuts.go`
- `internal/desktopui/panel_shortcut_actions.go`、`panel_keys.go`、`panel_shortcut_help.go`
- `internal/native/macos/table_keys.go`、`panel_shortcut_keys.go`、`panel_interaction.go`、`panel_shortcuts.go`、`table.go`、`table_clicks.go`
- `internal/i18n/locales/zh-CN.json`、`internal/i18n/locales/en-US.json`
- 测试：`internal/shortcut/*_test.go`、`internal/settings/collection_shortcuts_test.go`、`internal/presentation/shortcuts_test.go`、`internal/desktopui/settings_shortcut_test.go`、`internal/desktopui/panel_navigation_shortcuts_test.go`、`internal/native/macos/keyboard_test.go`、`preview_keys_test.go`、`panel_shortcuts_test.go`、`panel_navigation_shortcuts_test.go`

## 验证记录

验证环境：macOS arm64 本机；以下均为自动测试/静态检查，未进行 Windows/Linux 真机或 macOS 物理键盘人工验收。

| 检查 | 结果 |
| --- | --- |
| `task verify`（changelog + fmt + vet + 全量 `go test`，合并 `origin/master` 后） | 通过（`internal/desktopui` 30.2s、`internal/native/macos` 71.4s） |
| `task check`（`nsgo check -target macos_arm64,macos_x64`） | 通过 |
| `task build-dev`（macOS arm64/x64） | 通过 |
| `CGO_ENABLED=0 GOOS=windows/linux GOARCH=amd64/arm64 go vet ./internal/desktopapp ./internal/desktopui ./internal/native/<os>` | 四组通过 |
| `CGO_ENABLED=1 go test -race ./internal/shortcut ./internal/settings ./internal/presentation` | 通过 |
| `CGO_ENABLED=1 go test -race ./internal/desktopui -run 'TestSettingsShortcutNavigationRowsAreCustomizable\|TestPanelNavigationShortcuts\|TestPanelCustomCollectionShortcut\|TestPanelReleasedDefaultArrow\|TestPanelCustomNavigationKeepsShiftRangeSelection\|TestPanelShortcutHelpShowsCustomNavigationKeys\|TestPanelSearchDefaultFocusNavigatesCollectionsThroughNativeEvents\|TestPanelCollectionArrowsCycle\|TestResolveInteraction'` | 通过 |
| `git diff --check` | 通过 |

新增/调整测试覆盖：窗口单字母录制与校验、设置页录制 W/S/A/D 与冲突提示、默认箭头释放后绑定其他动作、配置键位同步到帮助弹层、搜索框字母输入与 Ctrl+PageUp/Down 切集合、预览无选区切集合、禁用时消费配置键、macOS 配置匹配/固定别名/旧箭头释放、macOS 原生 NSEvent 分发与未绑定箭头消费；合并 Shift 单修饰键后补充导航改录仍保留固定 `Shift+↑/↓` 扩选与冲突校验、精确匹配自定义导航键避免误吞 Shift 扩选的回归覆盖。

未验证与限制：

- Windows/Linux 真机未验收（跨平台仅完成编译级 vet 与共享 headless 测试），macOS 未做物理键盘人工验收。
- 默认方向键下的既有行为由完整回归覆盖；真机仍需确认不同键盘布局下 Ctrl/Alt+PageUp/PageDown 等改录键位以及输入法组合场景。
