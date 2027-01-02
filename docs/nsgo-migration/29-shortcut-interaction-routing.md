# 29. 快捷键与组件交互的统一路由（2027-01-01）

## 范围与审计基线

本次从 PR #1603 的 `faf09295e1245e43c76a7a5b310499f1d4da2e32` 开始，先审计注册、分发、组件与焦点生命周期，再实现统一策略。覆盖 macOS AppKit 与 Windows/Linux 共享桌面界面，不调整快捷键持久化格式或系统热键注册方式。

系统全局快捷键仅负责打开剪贴板面板、打开设置，以及 Windows 的 Win+V；复制、粘贴、删除、编辑、导航等是面板窗口快捷键。普通组件交互不需要反复注销、重新注册系统热键；快捷键录制继续沿用原有暂停/恢复机制。

## 根因

1. macOS 在 `Panel` 创建时安装应用级 `NSEvent` local monitor，先执行预览、多选、搜索、窗口动作。原先预览路径只判断 `previewing`，没有验证事件窗口、当前 first responder、菜单或模态状态，因此另一窗口或更高层 Popover 的按键也可能命中历史条目。主面板 `isKeyWindow` 也不足以保护弹出层切换焦点时的短暂过渡。
2. 搜索框的保留键、多选快捷键、预览选区复制各自判断。搜索 IME 路径让行后，后续窗口处理仍可能认领同一事件；自定义快捷键可以覆盖粘贴、剪切、撤销和字词删除。
3. Windows/Linux 使用 `KeyAlways` / `KeyNotEditing` 认领按键，再在动作回调内用 `shortcutBlocked()` 枚举八种弹层。菜单、右键菜单和后续新增组件容易遗漏；而 NSGo 回调为 `func()`，进入回调再返回已经吞掉按键，组件仍然收不到事件。
4. 原有预览复制补丁只保护特定 Copy 路径，没有共同处理自定义复制、纯文本复制、其他窗口、输入与选择。

## 场景清单

| 交互 | macOS | Windows/Linux | 归属 |
| --- | --- | --- | --- |
| 历史列表与多选 | `NSTableView` | `ui.List` 与共享多选模型 | 面板动作 |
| 专用搜索栏 | `NSSearchField` / field editor | `ui.Input` | 原生编辑优先，明确的列表桥接键除外 |
| 文本与富文本预览 | 可选择的只读 `NSTextView` | selectable text area | 当前选区优先，未选择时保留预览与列表联动 |
| 图片与文件预览 | `NSPopover` 中的原生视图 | 预览 Overlay | 预览导航与关闭 |
| 文本编辑与备注 | Popover + 共享 `textArea` | `ui.Dialog` + Textarea | 当前编辑器，含其保存/取消按钮 |
| 新建与重命名分组 | Popover + 共享 `textInput` | 分组命名 Overlay | 当前输入与提交/取消 |
| 筛选、分组、溢出与右键菜单 | `NSMenu`，含下拉和子菜单 | Menu / ContextMenu | 最内层菜单 |
| 快捷键帮助与其他 Popover | 公共 `showPopover` | 公共弹层交互作用域 | 当前弹层 |
| 删除、清空、删除分组确认 | `NSAlert` | `core.Modal` | 当前模态交互 |
| 文件、目录、备份与密码选择 | 系统 file panel / sheet / alert | 独立系统对话框 / Modal | 当前对话框 |
| 设置页输入、选择器、规则、问号帮助 | 设置窗口与其原生组件 | 设置独立 surface 与其组件 | 设置窗口，面板不参与 |
| 快捷键录制 | 原生 recorder 与事件监视器 | 共享 recorder | 录制会话 |
| 工具栏、通知按钮与其他控件 | 原生 first responder | NSGo 控件键盘规则 | 控件使用的按键优先，其他面板组合键保持可用 |

## 参考与取舍

- [VS Code 的上下文条件](https://code.visualstudio.com/api/references/when-clause-contexts) 区分 `inputFocus`、`editorHasSelection`、`listFocus`；其 [resolver 源码](https://github.com/microsoft/vscode/blob/main/src/vs/platform/keybinding/common/keybindingResolver.ts) 在命令执行前验证上下文。采用“先判归属、再执行动作”，不在执行回调中假装归还事件。
- [Qt ShortcutContext](https://doc.qt.io/qt-6/qt.html#ShortcutContext-enum) 区分 widget、子树、window 与 application。采用焦点与交互域边界，不给每个弹层维护复制/删除特例。
- [AppKit 键盘事件与 responder chain](https://developer.apple.com/library/archive/documentation/Cocoa/Conceptual/EventOverview/HandlingKeyEvents/HandlingKeyEvents.html) 将文本输入交给当前 first responder。面板监视器只认领自己明确拥有的事件，其余保留系统分发。
- NSGo 固定版本 v0.8.0 已有 `KeyAuto`、`FocusWithin`、`core.Modal` 与 `core.EditsText`，直接复用。`OnKey` 的回调不能返回 handled，因此组件归属必须影响绑定资格。`Keymap.Bind` / `View.KeyContext` 虽可表达条件，但当前 Keymap 没有移除/替换接口，不适合把可动态重绑的设置直接改成不断追加的全局 keymap。

共享层只保存交互事实和纯决策，不引入新的事件框架或上下文表达式语言。平台层继续负责真实窗口、焦点、原生编辑能力、输入法状态和选区写入。

## 统一策略

`internal/shortcut/interaction.go` 的 `ResolveInteraction` 返回三种结果：当前组件处理、面板处理、当前选区复制。默认/未知交互归组件，只有明确的列表、搜索、预览或普通控件才允许面板处理。

优先级是：更高层交互或输入法组字 → 当前控件编辑与选择 → 活跃选区复制 → 搜索/预览明确允许的列表桥接 → 面板动作。

| 状态 | 行为 |
| --- | --- |
| 普通输入、编辑器、Popover、Dialog、菜单、录制 | 不执行底层条目动作；复制、剪切、粘贴、撤销、删除、选择、提交与取消由当前组件处理 |
| 搜索有查询或局部选区 | 标准编辑快捷键、字词删除、光标与选字键留给输入框；Enter、Esc、普通上下、翻页及既有主修饰键上下导航按明确桥接处理 |
| 搜索为空且无选区 | 保留 Backspace/Delete 删除条目、主修饰键+A 批选、Shift+上下扩选、Space 预览；该约定只适用于专用搜索栏 |
| 搜索 IME 组字 | 所有按键先交输入法，包括 Enter、Esc、Space、方向键；不得在后续路由重新认领 |
| 自定义快捷键与输入编辑键冲突 | 输入组件优先；自定义为标准复制/粘贴/剪切/撤销或字词删除不会绕过保护 |
| 搜索已有局部选区时复制 | Copy/CopyPlain 的自定义绑定也交还输入组件，不复制底层条目；标准复制继续由输入框处理，非原生组合键不会被翻译成另一套输入命令 |
| 预览有选区 | 标准主修饰键+C 与自定义 Copy/CopyPlain 复制当前片段；禁用或改绑整条 Copy 不影响标准文本复制；选区复制失败不降级为复制整条 |
| 预览选字 | 全选、Shift+导航及有选区时的编辑键归预览文本；纯 Enter、Esc、Space 保留预览激活/关闭行为 |
| 预览无选区 | 保留列表联动导航、复制整条、粘贴及其他既有条目动作 |
| 普通按钮/选择器焦点 | Enter、Space、方向等控件使用的按键留给控件；不冲突的窗口组合键继续可用 |
| 关闭最上层交互 | 当前组件处理关闭，按键不继续操作下一层；后续按键恢复下面的交互域 |
| 面板隐藏、失活或事件来自另一窗口 | 不认领面板窗口动作，不使用陈旧预览选区 |

原先“Tab 到工具栏后 Enter/Space 仍操作历史条目”和“搜索中自定义字词删除键可删除整条”与此次组件优先契约冲突，相应测试应改为验证原生控件与文本操作。快捷键启用、自定义、重复键防护和普通列表多选行为继续保留。

编辑键分类沿用 NSGo `core.EditsText`。包含 Alt/Option 的字母键可能用于字符输入或当前控件交互，搜索时按输入优先处理；同一自定义绑定在列表中仍正常工作。避免再维护一份随键盘布局变化的平台键表。

### 2027-01-02 导航快捷键自定义后的调整

选择上一项/下一项与上一个/下一个集合可自定义后，共享路由增加两点约束，详见 [33-navigation-shortcuts.md](./33-navigation-shortcuts.md)：

- 搜索框聚焦时，单字母（如 WASD/J/K）、Alt+字母与方向键仍归文本编辑器；带 Ctrl/Alt/Command 且不是文本编辑约定的命名导航键（如 Ctrl+PageUp、Ctrl+PageDown、Alt+PageDown）通过 `navigationBridgesSearch` 交还面板。Shift+方向键扩选、Home/End/PageUp/PageDown 与固定别名保持原路由。
- 左右方向键的集合切换只在其动作仍为 PreviousCollection/NextCollection 时于空搜索框或预览无选区路径生效；改录为非箭头键的集合快捷键在预览无选区时按面板动作执行。被替换掉的默认方向键不再由平台匹配，列表侧显式消费未绑定的裸方向键，避免 NSTableView 内置选中或 NSGo 列表控件成为隐藏兜底；若释放后的方向键被其他动作接管，则仍由该动作执行。

## 平台适配与生命周期

- macOS 在唯一事件入口采集事件窗口、可见性、key window、first responder、输入法、原生菜单跟踪、模态窗口与 sheet 状态。公共 `showPopover` 统一登记和释放弹出层；只有当前面板与明确允许的预览范围可继续分发。搜索焦点先于预览会话判定，预览仍显示时点回搜索不会继续使用预览的快捷键归属。
- Windows/Linux 复用 NSGo 模态屏障；非模态菜单、右键菜单、Popover 与分组命名通过公共交互作用域登记。嵌套交互各自持有并释放自己的范围，关闭内层不会提前解锁底层；显式点击菜单项、保存和取消照常执行。新面板弹层使用同一封装，不向各动作增加组件名判断。
- 组件归属在按键认领之前生效。NSGo 普通控件使用 `KeyAuto` 保留激活与导航；任意文本输入默认保有自己的键，只有专用搜索栏显式注册策略允许的桥接键。输入选择、IME、预览选区变化会更新绑定资格。
- 动态绑定有独立生命周期。NSGo 的事件注册归当前运行 owner，不能仅凭捕获了面板 `Scope` 就假定绑定属于面板；重绑必须切换到明确的 owner。每轮绑定由可销毁的子作用域持有，替换时完整释放旧轮，避免临时组件卸载丢失快捷键，或长期 scope 随每次输入不断积累 cleanup。
- 面板失去键盘所有权或隐藏时撤销窗口绑定；搜索提交与列表原生激活复用相同的可见、活跃检查，避免 Enter 从控件回调绕过绑定资格。
- 预览选区同时验证当前条目、可见性和焦点归属；关闭、切换、失去所属焦点或隐藏时不再用于快捷键。平台选区写入适配只负责复制本次片段，纯文本复制保留 Unicode、换行和空白，不重复决定快捷键优先级。

## 实现与验证记录

实现位置：

- `internal/shortcut/interaction.go` 与 `interaction_test.go`：无 UI 依赖的共享所有权策略及 Ctrl/Command 决策矩阵。
- `internal/native/macos/interaction.go`、`panel_interaction.go`：公共 Popover/菜单生命周期、窗口与 responder 事实采集，以及 monitor、table/menu/cancel 入口路由；`text_selection.go` 负责原生富文本与纯文本片段复制。删除旧 `panel_search_keys.go`、`preview_copy.go` 的独立决策。
- `internal/desktopui/panel_interaction.go`、`panel_keys.go`、`panel_shortcut_actions.go`：公共交互范围、按资格重绑、稳定 owner 与统一动作；`panel_preview_selection.go` 只采集选区和写入片段，搜索回调只报告 IME/选区。

新增和调整的回归覆盖编辑、备注、分组命名、筛选/行/分组/溢出菜单、快捷键帮助、未知弹层/输入、Modal/sheet、嵌套交互、关闭恢复、重复键、禁用与改绑、搜索空值/查询/局部选区/IME、预览原生选字与普通/纯文本复制、Unicode/空白、复制失败不回落、跨焦点陈旧选区、后台/隐藏的原生 Enter 旁路、面板卸载与 100 次重绑释放。

macOS 用例使用真实 AppKit 窗口、NSEvent、first responder 与临时 Edit 菜单验证编辑器 Cmd+A/Delete/Paste/Undo；剪贴板写入使用唯一命名的私有 pasteboard。全量测试暴露旧权限测试向系统广播来源为 nil 的窗口通知，已将夹具改为真实隐藏窗口和 NSApplication 来源，业务权限逻辑未改。

验证环境为 macOS 27.3（26C62）、arm64、Go 1.27.5、NSGo v0.8.0。

| 检查 | 结果 |
| --- | --- |
| `CGO_ENABLED=0 task verify` | 通过；包含 Changelog、全部 Go 文件格式、当前平台可构建包的 vet 与全量测试；共享桌面完整测试约 15 秒，原生完整复跑约 76 秒 |
| `CGO_ENABLED=0 task check` | macOS arm64/x64 均通过 |
| `CGO_ENABLED=0 task build-dev` | 独立开发身份、ad hoc 签名的 macOS arm64/x64 应用与 DMG 构建通过；更新源未使用发布私钥签名 |
| `CGO_ENABLED=0 nsgo test cmd/ecopaste` | 正常结束，但当前入口注册 0 个场景；不计为界面交互覆盖 |
| Windows/Linux × amd64/arm64 的 `CGO_ENABLED=0 GOOS=<os> GOARCH=<arch> go vet ./internal/desktopapp ./internal/desktopui ./internal/native/<os>` | 四组通过 |
| 共享策略与桌面快捷键定向 `go test -race` | `CGO_ENABLED=1`，覆盖本节交互矩阵、绑定重建、嵌套释放、隐藏/失活和卸载；通过 |
| `TestPreviewKeepsReopenedContentAfterAnimatedClose` 与 `TestPreviewCanCancelReopenDuringAnimatedClose`，`CGO_ENABLED=0`、`-count=3 -timeout=45s` | 串行连续三轮通过 |
| `git diff --check` | 通过 |

定向 race 命令为：

```sh
CGO_ENABLED=1 go test -race ./internal/shortcut ./internal/desktopui \
  -run 'TestResolveInteraction|TestPanel(Editors|NonModal|SearchIME|AltBindings|ListActivation|ShortcutRebinding|NestedInteractions|KeysFollow|UnmountReleases|PreviewPlain|PreviewStandard|PreviewSelection|CopyShortcut|NoticesUseOneToast|FocusedToolbar|EnterAfterTab)' \
  -count=1 -timeout=3m
```

未完成与限制：

- 完整桌面 race 尝试 `CGO_ENABLED=1 go test -race ./internal/shortcut ./internal/desktopui -count=1 -timeout=3m` 在 `TestPanelLoadsMoreHistoryPagesOnScroll` 达到三分钟超时，未得到全包 race 通过结论；本轮共享路由与组件回归已单独通过 race。
- 首次将完整测试、构建与 race 并行运行时，两项预览动画时序断言失败；随后原生完整包、全量门禁及上述动画用例连续三轮串行运行通过。不将这次结果表述为高负载并行压力验收通过。
- 未执行 Windows/Linux 真机交互、macOS Intel 真机运行，也未完成面板全部组件的人工逐项交互验收。AppKit 事件测试包含真实 Edit 菜单键盘分发；真实应用菜单鼠标点击、菜单结束跟踪通知与 AX 直接调用时序尚需手工核对。
- 本次没有布局或文案调整；既有内容编辑界面的最终深浅色截图仍随原功能的人工验收补齐。

## Shift 单修饰键（Issue #1623，2027-01-02）

全局和窗口快捷键共用 `Canonical` 校验和录制状态机，允许 `Shift+<键>`，例如 `Shift+Space`、`Shift+Enter`、`Shift+A`。全局无修饰普通键仍被拒绝，F1–F12 和窗口功能键的独立使用范围不变；窗口作用域额外允许单个字母（见 [33-navigation-shortcuts.md](./33-navigation-shortcuts.md)）；废弃的“必须包含主修饰键”错误分支与文案已删除，缺少修饰键时的提示明确列出 Shift。

全局 Shift+字符键按用户选择原样注册，不再限定为非文本按键。现有设置分组的问号帮助同步说明它会占用其他应用的对应输入；没有增加确认框、内联说明或新的设置项。窗口快捷键继续按当前组件归属处理：搜索与编辑器保留大写、标点、空格、选区和 IME 输入，`Shift+Enter` 不再经单行搜索框的提交回调误触普通 Enter 粘贴；`Shift+↑/↓` 作为固定范围选择键保留，不随选择上一项/下一项改录变化，冲突检测与录制预检均禁止把它们分配给任何窗口动作（包括导航动作自身，即使导航已禁用或改录），Shift+点击保持原有范围选择行为。

macOS 显式自定义动作先于默认粘贴的宽泛修饰 Enter 别名，预览关闭和多选退出只认普通 Escape/Space，带 Shift 的组合交由自定义绑定匹配；录制时普通 Escape 取消，带修饰键 Escape 可以保存。AppKit 把 Shift+Escape 翻译为 `cancelOperation:` 时也保留原组合的归属，避免搜索输入让行后关闭面板。

Windows 非激活面板由共享界面发布当前有资格执行的 Shift 字符组合，桌面装配转换为原生键码后更新不可变的原子快照。仅精确命中的窗口命令绕过字符解码进入 NSGo 按键路由；搜索、编辑器、菜单、弹层、失活与隐藏时撤回快照。其余输入保持原前台应用的键盘布局、IME 和 dead key 路径，避免把所有 Shift 字符交给面板线程再次解码。原生叶子层不读取设置或访问 UI。Windows 全局 `RegisterHotKey`、macOS Carbon、Linux X11 和 GlobalShortcuts portal 的既有 Shift 修饰位映射可复用，注册失败继续按原机制回滚。

本节验证结果与尚未验收的目标平台范围在对应 PR 的“测试与验证”中记录；设置页截图来自只加载合成数据的原生 AppKit fixture，不能替代 Windows/Linux 真实桌面验收。

| macOS 中文浅色：Shift 组合与独立开关 | macOS 英文深色：全局快捷键帮助 |
| --- | --- |
| ![Shift 快捷键设置](../assets/nsgo-migration/shift-shortcuts-zh-CN-light.png) | ![全局 Shift 字符快捷键帮助](../assets/nsgo-migration/shift-shortcuts-help-en-US-dark.png) |
