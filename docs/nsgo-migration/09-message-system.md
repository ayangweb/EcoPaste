# 原生消息提示系统

## 调研与设计（2026-12-07，编码前）

目标：以一套 AppKit 消息组件取代历史面板/设置页底部的错误占位和被动结果弹窗，覆盖成功、错误、警告、信息、加载。需要决策的确认、密码与文件选择继续使用原生对话框；可直接前往系统设置的权限恢复使用可选 Toast 操作入口。

### 官方参考

| 参考 | 已核实的能力与取舍 |
| --- | --- |
| [Raycast Toast API](https://developers.raycast.com/api-reference/feedback/toast) / [HUD](https://developers.raycast.com/api-reference/feedback/hud) | 可变 Toast 支持 Animated 原地转 Success/Failure；HUD 提供隐藏窗口时的反馈。采用操作句柄与无焦点 HUD，不复制其私有界面实现。 |
| [Sonner 源码](https://github.com/emilkowalski/sonner/blob/main/src/index.tsx) / [文档](https://sonner.emilkowal.ski/) | 稳定 ID 更新、加载常驻、有限可见数、暂停倒计时、退出后再移除。采用这些生命周期规则，折叠堆叠参考下述 NSGo 实现；不引入 Web 渲染或拖拽交互。 |
| [shadcn Sonner](https://ui.shadcn.com/docs/components/radix/sonner) / [源码](https://github.com/shadcn-ui/ui/blob/main/apps/v4/registry/new-york-v4/ui/sonner.tsx) | 主题适配集中处理图标与表面 tokens，生命周期复用 Sonner。采用语义内容与单一原生视觉实现分离。 |
| [Linear](https://linear.app/now) | 产品视觉参考：辅助反馈克制、柔和边框、一致的间距和层级。不推断其未公开的 Toast 状态或动画实现。 |
| [Hapigo](https://www.hapigo.com/) | 菜单栏应用的轻量悬浮反馈可作为视觉参考；未找到可验证的公开 Toast 实现。 |
| [NSGo v0.4.0 Manager](https://github.com/nsgo-dev/nsgo/blob/v0.4.0/base/toast/manager.go) / [官方 Toaster](https://github.com/nsgo-dev/nsgo/blob/v0.4.0/ui/toast.go) | 首次实现时的依赖已提供无渲染、无定时器的 `base/toast.Manager`，覆盖队列、优先级、合并、暂停与进入/显示/退出。复用 Manager，AppKit 自己渲染；不引入第三方依赖，不使用通用 `ui.Toasts` 替代原生控件。 |
| [NSGo Gallery](https://nsgo.dev/gallery/) / [v0.5.0 Stack](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/base/toast/toast.go) / [v0.5.0 Toaster](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/ui/toast.go) | 折叠改动对照固定版本的 Go 源码：最新卡片位于前景、默认三层、层距 14pt、每层缩窄 5%，悬停展开且暂停寿命；`ui.Toasts` 的展开间距为 8pt。采用布局和交互逻辑，继续用 AppKit、既有 Manager 与共享 Transition 实现。 |
| [NSVisualEffectView](https://developer.apple.com/documentation/appkit/nsvisualeffectview) / [NSProgressIndicator](https://developer.apple.com/documentation/appkit/nsprogressindicator) / [辅助功能显示设置](https://developer.apple.com/documentation/appkit/nsworkspace/accessibilitydisplayshouldreducemotion) | 材质视图不覆写绘制；边框由独立视图绘制。加载用原生 spinner；尊重减少动态效果、减少透明度与 VoiceOver。 |

Raycast、Hapigo 和 Linear 在本次仅作为官方 API/产品设计参考，不能把它们的产品实现称为开源；源码层面的实现依据来自 Sonner、shadcn 和 NSGo。

### 视觉与交互方案

- 中性系统材质卡片，12pt 圆角、14pt 内边距；13pt 主文案、12pt 辅助说明，状态图标只做局部语义强调；设置窗口展示图标沿用 Kubai，关闭按钮使用系统符号，加载使用 `NSProgressIndicator`。
- 历史面板底部居中，位于条数 footer 上方；设置窗口底部居中，避免遮挡顶部导航与搜索。每个窗口拥有独立消息队列，默认三张折叠堆叠，最新卡片在前，悬停展开、离开收起；短窗口可降为一张，其余排队，不显示排队计数文案。
- 托盘操作或触发窗口已经隐藏时，用当前屏幕安全区域内的非激活 HUD，不唤起剪贴板、不改变 key window。消息句柄保持原操作归属，结果不能由其他窗口的后续操作覆盖。
- success/info 默认约 4 秒，warning/error 更长，loading 常驻直到业务更新或代码清理；堆叠悬停、Toast 关闭/操作按钮的活动键盘焦点、不可见窗口暂停倒计时，排队阶段不计时。活动按钮焦点保持展开，可见窗口失去 key 焦点后仍计时。终态提供手动关闭；loading 不显示关闭按钮，也不接受用户关闭操作。
- 稳定 ID 表示操作身份，展示内容独立比较；相同提示再次触发只重置寿命，不刷新内容或显示重复次数。无 ID 的相同非 Loading 提示仍合并；异步操作保留自己的调用句柄，Loading 与终态循环复用同一卡片，旧调用及已关闭调用的迟到结果不使消息复活。
- 出现/退出使用短距离位移和透明度变化；原地状态更新轻量淡入。统一复用 `transition.go` 帧驱动，不新增独立动画计时器；生命周期检查只在需要时运行。减少动态效果时立即完成过渡。
- 文案自动换行并限制卡片高度，完整说明可通过原生 tooltip 与辅助功能读取；禁止使用剪贴板原文作为提示标题或去重键。

### 组件与迁移边界

- 统一原生 API：`ShowNotice(Notice) *NoticeHandle`、`handle.Update(Notice)`、`handle.Dismiss()`；`Notice` 包含 ID、语义状态、标题、说明、可选显示时长和可选 `Action`。
- 视图内调用使用同一 `notice` native command，显式绑定历史面板/设置窗口 host；业务服务调用共享入口并选择当前可见窗口或 HUD。
- 所有 Manager/视图/句柄变更集中到 AppKit 主线程；窗口销毁时清理 manager、卡片、spinner、tracking 与 transition；共享观察器和 HUD 在应用退出时释放。
- 迁移：历史加载/行操作/分组/备注错误，设置保存与快捷键错误，诊断复制，备份导出/合并/覆盖导入，托盘目录/日志/空间/清理/读取操作，更新检查。保留列表本身的分页 loading 与条数，避免每次搜索都显示 Toast。
- 数据目录变更提供进行中反馈；2026-12-15 起完成后进程内热切换，不重启（见 [21-hot-data-reload.md](./21-hot-data-reload.md)）。

## 实现与验证

### 实际实现

- `internal/native/macos/notice*.go` 按公共 API、队列、布局、原生事件和卡片视图拆分。当前固定依赖为 NSGo v0.7.0（折叠设计审计基于 v0.5.0）；沿用 `base/toast.Manager`，本轮改动没有新增依赖或修改版本。
- 队列上限 16 条，默认最多三张卡片折叠，展开后分离；短窗口自动降为一张。队列仍按优先级、同优先级先进先出调度，多余消息不显示计数标签。退出中的卡片也占用物理展示槽，避免连续关闭时遮挡搜索区域。超限时淘汰等待项，不挤走用户正在阅读的卡片。
- 同 ID 复用现有记录与卡片，并使旧调用句柄失效；无 ID 的相同非 Loading 消息合并且仅续时。展示不变时不重新同步原生内容、布局、图标、内容淡入或辅助公告；Action 的当前回调仍随调用归属更新。已显示消息更新时保留至少原有优先级，避免加载完成后被等待任务挤回队列。手动关闭、窗口销毁和应用关闭分别处理，退出前创建的句柄不能在新生命周期中复活。窗口隐藏或关闭后仍有效的异步结果转入 HUD。
- 只有需要推进生命周期时才启用共享 20Hz `NSTimer`；堆叠悬停、窗口隐藏或 Toast 关闭/操作按钮持有活动键盘焦点时暂停寿命，交互结束后恢复。可见固定面板与 HUD 均不依赖窗口是否为 key 或应用是否 active。卡片动画与按钮复用现有 Transition，销毁时停止 spinner、tracking 与过渡并释放原生引用。
- HUD 使用非激活、不能成为 key/main 的原生 `NSPanel`，首次显示时选定鼠标所在屏幕，连续操作期间不随鼠标跨屏跳动；顶部锚点在展开和收起时保持前景卡片的屏幕位置。减少透明度实时切换为不透明系统背景，减少动态效果立即完成过渡；辅助功能提供完整文案与公告。
- 设置页检查更新先通过 `Scope.Post` 回到图线程，再读取 Scope 上下文并请求更新，避免 worker 直接访问动态图状态。

### 迁移结果

| 场景 | 当前反馈 |
| --- | --- |
| 历史加载、复制/粘贴、拖出、备注、分组和清理 | 错误统一消息；显式复制且面板保留、备注及分组完成提供成功反馈；分页 loading 仍归列表管理 |
| 设置保存、快捷键与重置 | 原生消息；失败回滚原生控件，取消或视图销毁不再发布迟到结果 |
| 诊断复制、项目链接 | 成功/错误使用同一窗口 host，不再保留独立页脚提示 |
| 备份导出、合并与覆盖导入 | loading 句柄转成功/警告/错误；取消关闭提示；覆盖导入完成后进程内热切换，不重启 |
| 托盘目录、日志、空间统计、手动读取、缓存清理 | 同一 API 选择可见窗口或 HUD；耗时统计/清理移至 worker |
| 数据目录迁移与恢复 | 进行中反馈；完成后进程内热切换，不重启 |
| 检查更新 | v0.7.0 起交给 NSGo 内置 `updater.Check` 原生提示（中英文由注册给 NSGo 的 i18n 目录提供）；旧 loading Toast/Sparkle 关闭分支已删除，仅在请求失败时显示状态消息 |

旧的 `ShowMessage` 被动结果弹窗入口、面板错误 footer 和设置错误/诊断 footer 已移除。确认、密码、文件选择等需要用户决策的原生交互保留；辅助功能授权失败不再自动弹出 Modal，改为下述操作入口。

### 自动检查与原生测试（2026-12-07）

- 全部 Go 文件 `gofmt -l` 无输出，`git diff --check`、`CGO_ENABLED=0 go vet ./...`、`CGO_ENABLED=0 go test ./... -count=1 -timeout=90s`、`go test -race ./... -count=1 -timeout=120s` 通过。
- 使用与依赖一致的 CLI：`CGO_ENABLED=0 go run github.com/nsgo-dev/nsgo/cmd/nsgo@v0.4.0 check cmd/ecopaste` 与 `test cmd/ecopaste` 通过；后者没有独立 NSGo 测试场景（0 passed/failed/skipped），不作为 UI 交互通过依据。
- 独立开发身份构建通过：`CGO_ENABLED=0 go run github.com/nsgo-dev/nsgo/cmd/nsgo@v0.4.0 build -id com.ayangweb.eco-paste.dev -output build/dev cmd/ecopaste`。
- 原生测试覆盖五种状态、重复合并、同 ID 更新、加载完成、手动关闭、迟到结果、队列上限和计时暂停；实际 AppKit frame 覆盖窄/短窗口、长中文/英文、设置窗口非 flipped 根视图与快速退出堆叠。
- 生命周期测试检查卡片引用、spinner、共享按钮 target、Transition、计时器、观察器、HUD 清理和关闭周期隔离；减少动态效果/透明度通过测试进程内注入验证，不修改系统设置。UI/app 测试覆盖取消、销毁、设置回滚与备份重启回调边界。
- 用合成数据生成并检查五种状态的深浅色 AppKit 位图，核对图标、文字、按钮和布局；位图缓存不能验证窗口合成后的真实毛玻璃效果。

### 自动关闭调度修正（2026-12-07）

首次实现虽然设置了显示时长，但把 `NSRunLoopCommonModes` 的符号名称构造成字符串传给运行循环，计时器实际注册到了应用不会运行的模式。此前手动推进生命周期的测试无法发现调度失败。

改为在已加载的 Foundation 中解析导出的 `NSRunLoopCommonModes` 常量，使用系统提供的 sentinel 对象注册计时器，不使用字符串替代。默认时长保持：成功/信息 4 秒，警告/错误 8 秒；加载常驻直到更新或关闭。自定义正时长、负值常驻以及悬停/焦点/隐藏暂停策略保持不变。

新增 `notice_timer_test.go`：仅运行真实 AppKit 主事件循环，不直接调用 `Advance` 或触发 timer；覆盖四种普通状态排队后自动关闭、加载常驻及转成功后重新计时、事件跟踪模式、句柄/卡片/HUD/计时器清理，以及默认时长契约。三个真实调度用例在修正前均失败，修正后通过。全项目 Go/vet/race、NSGo check/test 与独立开发身份构建重新通过；NSGo test 仍无独立场景，不计作额外交互覆盖。

### Loading 生命周期复核（2026-12-07）

- 已符合的部分保持不变：Loading 忽略正 `Duration` 并使用常驻策略；进入稳定展示后无需过期计时，入场/退出动画所需的共享生命周期时钟与自动关闭倒计时分开。`PushPriority` 在更新时替换剩余时长并重置检查时间，因此 Loading 转任一终态获得完整的新展示时长，终态转 Loading 会撤掉原来的过期条件。
- 禁止 Loading 的用户关闭：隐藏并禁用原生关闭按钮，原生 action 再次检查当前状态，阻止状态切换前排入的旧点击。隐藏按钮时清理 hover 过渡并释放可能持有的键盘焦点；终态恢复关闭能力。中英文辅助功能说明同步按状态切换。
- 保留 `NoticeHandle.Dismiss()`：用于业务取消、系统界面接管和销毁清理，不等同于用户关闭按钮。复核备份、托盘、目录迁移和更新检查的 Loading 调用均存在终态更新或清理路径。
- 修复已显示 Loading 转成功/信息后降为普通优先级、被其它等待中的 Loading 挤回队列的问题。句柄更新和同 ID 更新都保留已显示条目的优先级下限；重复终态更新同样不会把结果重新排队。等待中的条目继续遵循队列优先级与暂停寿命规则。
- `notice_loading_test.go` 覆盖用户关闭拦截、迟到 action、终态关闭恢复、辅助文案、隐藏按钮过渡清理及程序取消；`notice_loading_clock_test.go` 覆盖实际事件循环下的原地完成与放行队列、撤销旧过期条件、重复 Loading 闲置时钟、旧句柄隔离及四种终态的完整新时长。关闭周期隔离、窗口销毁、观察器/HUD/transition 释放沿用既有生命周期测试。
- 修正前用户关闭与两个队列完成用例可复现失败，修正后全部通过。重新运行格式检查、`git diff --check`、全项目 Go/vet/race、NSGo check/test 和独立开发构建均通过；NSGo test 仍无独立场景。已检查深浅色合成 AppKit 位图，Loading 无关闭按钮，终态保留关闭按钮；真实材质与完整辅助功能人工验收边界不变。
- 提交前继续复核未发现额外 Toast 缺陷，并以隔离的暂存快照完成格式、Go/vet/race、NSGo check/test 与开发构建，排除无关 logging/preview 工作区改动。首次全量测试曾出现日志轮转用例的临时目录清理失败；源码检查发现既有 lumberjack 异步压缩与目录清理存在竞争，未混入本次修复。原 HEAD 单用例重复 50 次、暂存快照全量与 race 复测均通过。

### 可见固定面板的停钟修正（2026-12-07）

用户再次反馈主面板中的权限错误长期保留。代码中的可达路径为：错误提示后打开权限对话框或系统设置，或固定面板先让出 key 再发送粘贴失败；固定面板仍然可见，但已不是 key window。原 `noticeHost.paused()` 将普通窗口的非 key 状态视为暂停，入场完成后 `needsClock()` 停止共享 timer，导致终态长期不消失。之前的真实运行循环测试全部使用 HUD，恰好绕过了普通窗口的这一分支；detached owner 的手动时钟测试同样没有覆盖。

修正为可见性与实际 Toast 交互决定暂停：可见非 key 面板继续倒计时，仅隐藏/最小化、悬停或关闭按钮的活动键盘焦点暂停。键盘焦点复用 `closeButtonFocused()` 判断，避免失焦窗口保留的 `firstResponder` 再次错误暂停。未改成依赖应用 active 状态，因为非激活 NSPanel 本来就允许应用 inactive 时使用；未改变粘贴、权限引导、窗口焦点策略或默认时长，也未增加第二个计时器。

新增 `notice_panel_timer_test.go` 使用真实可见、非 key 的非激活 NSPanel；只运行原生主事件循环，验证四种终态、默认 8 秒错误、Loading 常驻后分别转成功/失败、同 ID/句柄更新续时、旧句柄隔离、唯一 timer 复用及隐藏后恢复。`notice_focus_timer_test.go` 验证真实窗口保留关闭按钮 `firstResponder` 时仍能关闭。测试同时断言条目、卡片、句柄、原生事件映射与计时器清理，以及所属面板保持可见。短时用例在修改前均复现 `Present / paused=true / timer=false`；修改后含默认 8 秒错误的完整新回归通过。测试使用合成内容，不读取剪贴板或用户配置，不改变鼠标位置、系统权限或前台应用焦点。

本轮全量验证：全部 Go 文件格式与 `git diff --check` 通过；`CGO_ENABLED=0 go vet ./...`、`CGO_ENABLED=0 go test ./... -count=1 -timeout=90s`、`CGO_ENABLED=1 go test -race ./... -count=1 -timeout=120s` 通过。固定 v0.4.0 CLI 的 NSGo check/test 与独立开发身份构建通过；NSGo test 仍为 0 个独立场景，真实交互覆盖来自上述 AppKit Go 测试。本轮没有操作实际系统权限对话框或用户跨应用粘贴流程，不将这些人工路径记为已验收。

### 可选操作入口（2026-12-07）

先检查现有 Notice/Manager、原生按钮和权限调用链，再扩展现有卡片。NSGo v0.4.0 的 `ui.ToastContent.Action/OnAction` 会在点击后关闭提示，且使用通用视图渲染；本需求要求原生按钮和点击不隐式改变生命周期，因此继续复用 `base/toast.Manager`，在 AppKit 桥接层增加最小操作模型，没有新增或升级依赖。

```go
macos.ShowNotice(macos.Notice{
    ID:      "accessibility-permission",
    Kind:    macos.NoticeError,
    Title:   i18n.T(i18n.NoticeOperationFailed),
    Message: err.Error(),
    Action: macos.NewNoticeAction(
        i18n.T(i18n.PermissionOpenSettings),
        macos.OpenAccessibilitySettings,
    ),
})
```

- `NoticeAction` 由构造器创建且不可变，必须同时提供非空无障碍名称与回调；无效动作被忽略。名称仅用于 VoiceOver 与原生 Tooltip，视觉上只有 SF Symbols 的 `arrow.right`。未提供动作的普通 Toast 保持既有布局；Loading 隐藏并禁用操作入口，进入终态后才显示。
- 无 ID 的重复消息还需动作身份相同才合并，避免同文案的不同目的地互相覆盖；重复创建动作时使用稳定 Notice ID 更新。旧句柄仍无法覆盖新操作，更新后的按钮只执行当前回调。隐藏、退出和销毁后的迟到点击被忽略，禁止同步嵌套触发同一卡片。
- 回调在 AppKit 主线程执行，须快速返回；耗时工作与取消由调用方管理。点击本身不关闭、不改变状态、不重新计时；调用方确实需要反馈结果时显式使用 `Update`/`Dismiss`。回调允许同步替换或关闭 Toast、关闭窗口及 `CloseNotices()`，组件不在回调后访问原生对象。
- 自动关闭仍使用原时长和唯一生命周期计时器，包括带动作的成功/信息 4 秒、错误/警告 8 秒。活动窗口中箭头或关闭按钮的键盘焦点暂停寿命，离开后恢复；非 key 窗口残留的第一响应者不暂停。移除动作或切换 Loading 会清理其焦点与 Hover 过渡。
- 动作使用现有 `newIconButton`，Hover 复用共享 Transition；为操作入口预留文案宽度。预估高度的临时标签同步实际卡片的最大行数，防止长文案和窄窗口下测量漂移。
- 箭头展示时使用持续的原生 `CABasicAnimation`，左右各 3pt、每程 0.36 秒、`easeInEaseOut` 往返，首程从中点开始。模型 frame 和点击区域保持不变，不增加 Go 帧计时器。减少动态效果时不播放；隐藏、折叠遮挡、Loading、退出或销毁时移除动画，重新可见后恢复；重复触发和动作回调更新不重置动画相位。相关原生能力见 [CABasicAnimation](https://developer.apple.com/documentation/quartzcore/cabasicanimation) 和 [CAMediaTiming](https://developer.apple.com/documentation/quartzcore/camediatiming)。
- 权限失败在历史面板只发一条稳定 ID 的 Error Toast，点击直接复用现有 `OpenAccessibilitySettings()`；删除无调用者的 `showAccessibilityAlert` 命令和阻塞对话框。设置页已有的权限按钮保持原流程。

验证：新增 16 个原生 Action 测试（含子用例），覆盖无效动作、身份去重、同 ID 替换、迟到/隐藏/Loading/退出点击、同步更新与销毁、嵌套调用、自动过期、Loading 转成功/失败、焦点清理、窄窗口长文案、有限动画、减少动态效果，以及设置窗口与非激活 HUD 的操作归属。实际 `NSButton.performClick:` 与原生事件循环验证点击不改变状态或续时、自动移除和资源释放；设置/HUD 入口额外重复三轮通过。键盘回归用实际第一响应者与 `selectNextKeyView:`，仅在测试进程模拟 key 状态，不抢用户前台焦点，不视为物理键盘验收。独立复核还观察到箭头 presentation 位移按期回到零；夹具读取 presentation layer 以同步空闲 Core Animation 事务，不把调度差异误判为持续动画。

全部 Go 文件格式、`git diff --check`、全项目 vet/test/race/build 与 staticcheck 通过；固定 v0.4.0 的 NSGo check/test 和独立开发身份构建通过，NSGo test 仍无独立场景。新操作测试另以 race 复测通过。已检查深浅色合成原生位图中的动作布局和 Loading 普通布局；位图不代表系统窗口合成材质。测试未打开系统设置或更改实际权限、剪贴板与用户配置；真实系统设置跳转及权限授予后粘贴、物理键盘与 VoiceOver 路径仍需人工验收。

### 操作入口按需创建（2026-12-07）

复核发现普通 Toast 和 Loading 会提前创建隐藏的操作按钮、图层、Hover 过渡与事件映射。改为首次存在可用 Action 时创建；未创建时跳过相关状态、动画和销毁调用。已创建的按钮在移除动作、Loading 与终态之间复用，保留原布局、焦点清理和自动关闭规则。

新增资源回归覆盖四种终态、Loading 和带未来 Action 的 Loading 初始不分配操作控件；验证首次终态创建、反复更新与复用、Ending 禁用及从未创建/已创建两条销毁路径。新用例重复五轮、全部 Action 用例通过；全项目格式、vet/test/race/build、staticcheck、固定 v0.4.0 的 NSGo check/test 和独立开发构建通过。NSGo test 仍无独立场景，不以此替代下述真实交互验收。

### 动态操作的原生键盘导航（2026-12-07）

复核 NSGo v0.4.0 的 `internal/platform/macos/app.go`：普通窗口启用自动 key view loop，而历史面板使用的 `newPanel` 没有启用。原测试手写 `setNextKeyView`，遗漏了真实面板在搜索框已初始化后，动态新增的箭头不在原生导航链中的问题。原生对照在修复前复现空键链以及无法从搜索进入箭头。

现在在 Toast 同步最终布局后，仅为未启用自动导航的所属窗口重算 key view loop；保持窗口原导航策略与第一响应者，HUD 不参与。新增测试覆盖首次显示、移除 Action、Loading 隐藏与终态恢复、销毁、延迟挂载、自动导航窗口和非激活 HUD；原焦点计时测试改用真正的搜索→箭头→关闭→搜索导航，不再手写控件链接。相关五个用例重复三轮通过，Action/Keyboard 定向测试普通与 race 通过。全项目格式、vet/test/race/build、staticcheck、固定 v0.4.0 的 NSGo check/test 和独立开发构建通过；NSGo test 仍无独立场景，物理键盘与 VoiceOver 人工验收边界不变。

### 跨宿主转移的提示身份（2026-12-07）

原生回归复现：Loading 所在面板隐藏、关闭或提示被队列驱逐后，`Update` 转移到 HUD 时会丢失最初的业务 ID；即使调用方重新传 ID，转移入口也不会合并目标已有的同 ID 提示，可能留下两个活动句柄和两个操作入口。

句柄现在保存初始业务 ID 与首次 Show 的调用代次，状态更新和宿主转移保持不变。目标已有同 ID 时，较新的调用接管原条目并使旧句柄失效；迟到的旧调用丢弃。冲突判断先于队列裁剪，不误驱逐其它提示。记录独立保留调用代次，使已清空句柄的退出条目仍可比较先后；源宿主退出时继续不持有已转移句柄，避免旧卡片清理误伤新提示。无 ID 的独立操作沿用原行为，不引入全局 ID 注册表。

新增原生回归在修复前复现五类身份缺陷，修复后连续三轮通过；全部 Notice 测试与转移用例 race 通过。覆盖隐藏/关闭/驱逐、Update 误传 ID、正常更新后的调用顺序、活动/退出/清空句柄的目标冲突、满队列复用不驱逐、源退出清理不影响新句柄，以及匿名操作和最新回调。补充真实 NSTimer 回归：两宿主均进入稳定状态且时钟停止后，Loading 接管已有同 ID 提示并转 Success/Error，重新启动唯一时钟，点击只执行新动作，最终自动清理两处卡片及动画、事件和回调；普通重复三轮及 race 通过。全项目格式、vet/test/race/build、staticcheck、固定 v0.4.0 的 NSGo check/test 和独立开发构建通过，NSGo test 仍无独立场景。

### 仍需人工验收

此前自动化和开发构建已通过，本轮折叠改动的最终结果见文末；未将以下项目记为已通过：真实多屏/Spaces、窗口合成材质、VoiceOver 实际播报与键盘遍历、跨应用粘贴和托盘/快捷键完整回归，以及真实文件选择、备份导入导出和重启流程。应使用独立开发身份与临时数据完成这些验收，不以合成 AppKit 测试替代真实操作。

### NSGo v0.5.0 复核（2026-12-07）

官方 Toast Manager 没有新增计时或生命周期 API，继续作为现有原生提示的状态核心；`ui.Toasts` 的长操作文字换行与点击后自动关闭不适用于当前箭头操作契约。本次实际采用新公开的 `apple.OnMain` 和安全 `apple.NewBlock`，减少自维护桥接并保留同步返回句柄语义。升级后普通与 race 全量测试、NSGo 检查和开发构建通过，详细依据与人工验收边界见 [依赖升级记录](07-nsgo-upgrade-log.md)。

### 原生系统偏好的测试覆盖（2026-12-07）

CI 暴露既有测试假定用户始终启用动画和按钮 Tab 导航。本次只修正测试前提：关闭回归分别运行普通动画和减少动态效果，严格区分退出动画中的 Ending 与立即移除，并验证迟到 Update/Action 不会恢复提示、事件和回调最终释放；不改变生产关闭行为或展示时长。

键盘链按原生 `canBecomeKeyView` 验证按钮是否应参与 Tab，符合条件时实际遍历箭头、关闭及搜索，不覆盖系统偏好或手写 key loop。焦点计时回归先检查 `acceptsFirstResponder`：可聚焦时要求真实第一响应者为箭头、暂停后移开恢复；不可聚焦时要求原生导航排除箭头且计时不暂停，两个分支均使用真实 NSTimer 检查自动移除。预览位置测试另覆盖局部 legacy/overlay 滚动条，保持按选中行实际可见范围定位的既有语义。真实系统偏好组合和远端 CI 的结果见升级记录；物理键盘与 VoiceOver 仍未人工验收。

### 折叠消息堆叠（2026-12-07）

对照 [NSGo Gallery](https://nsgo.dev/gallery/) 及固定 v0.5.0 的 [`base/toast/toast.go`](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/base/toast/toast.go)、[`ui/toast.go`](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/ui/toast.go)，将原先两张平铺卡片改为默认三层折叠，移除“等待中的消息”及对应排队数量文案。继续使用 AppKit 卡片、原生按钮与 spinner、既有 Manager 和统一 `transition.go`，不替换为通用 UI 组件，也不新增动画计时器。

- 最新卡片位于前景，后层每层露出 14pt、宽度缩小 5%；悬停后按 8pt 间距展开，离开收起，展开期间暂停寿命。卡片与堆叠视图的原生进入/离开事件统一按堆叠边界判断，包含卡片间隙，避免跨卡片移动时反复收起；堆叠区域外保留点击穿透。
- 仍保留上限 16 条的有限队列，同优先级先进先出，错误/警告/Loading 优先；短窗口可降为一张以保留搜索、导航与 footer 空间。退出卡片固定位置并继续占用受限物理槽位，后续消息在空间释放后展示。
- 折叠后层隐藏内容、关闭/操作按钮及辅助功能内容，同时拦截排入事件队列的迟到 action；不可见 Loading 停止 spinner，展开后恢复。活动原生按钮焦点保持展开，即使消息常驻且生命周期时钟已停止也能通过延迟焦点回调收起；销毁时取消待执行回调。
- HUD 从屏幕顶部向下展开，调整窗口高度时同步局部坐标，前景卡片保持在原屏幕锚点；不改变非激活窗口与消息归属策略。折叠、展开、内容显隐和位置变化复用共享 Transition，减少动态效果时立即完成。

#### 本轮验证

2026-12-07，已补充或适配折叠布局、卡片原生悬停事件、间隙跟踪区域、后层控件与迟到 action、键盘焦点、HUD 锚点、队列寿命、Loading 与资源清理的原生回归，最终代码通过以下检查：

- `git diff --check`、全部 Go 文件的 `gofmt -l` 与 `CGO_ENABLED=0 go vet ./...`。
- `CGO_ENABLED=0 go test ./... -count=1 -timeout=120s`，同时生成深浅色、折叠/展开的 16 张合成 AppKit 位图，抽查两种外观和展开状态的布局。
- `CGO_ENABLED=1 go test -race ./... -count=1 -timeout=180s`；CGO 仅用于 Go race 检测，普通构建保持关闭。
- 使用固定 v0.5.0 CLI 运行 `check cmd/ecopaste`、`test` 和 `build -id com.ayangweb.eco-paste.dev -output build/dev cmd/ecopaste`。NSGo test 为 569 passed、0 failed、2 skipped；开发构建成功。

用户于同日实际试用后确认本次 Toast 功能正常。临时独立窗口测试文件已删除，不进入交付代码。真实多屏/Spaces、VoiceOver 实际播报与物理键盘遍历、完整跨应用粘贴及备份/托盘/快捷键流程仍沿用上文人工验收边界，不因本次 Toast 验收而记为通过。

### 稳定实例复用与持续操作引导（2026-12-07）

复核原实现发现：重复 Show 虽沿用 Manager 的数值 ID 和卡片，却创建新的 `noticeRecord` 并累加重复次数，触发整张卡片的原生属性更新、图标重建和内容淡入；检查更新等 Loading 调用未传稳定 ID，因此上一轮终态仍可见时，再次操作会创建另一张卡片。箭头原来只往返两次，隐藏时移除动画后还残留“已经播放”的标记，无法可靠恢复。

- 操作身份与展示比较分开：稳定 ID 决定复用对象，状态、标题、说明及可见 Action 名称决定是否需要更新展示。重复 Show/Update 和仅调整 Duration 都原地更新原记录的生命周期；不重设文案、图标、布局、焦点、内容淡入或辅助公告，删除重复次数控件和无调用文案。相同名称的新 Action 只接管当前回调，不重建操作入口或重播动画；无 ID 的不同动作仍按回调实例区分，匿名 Loading 保持独立。
- 每次 Show 仍产生新的调用句柄，使旧调用失效；复用的 Toast 记录、原生卡片、spinner 和已创建的操作按钮不随调用重建。状态切换复用固定 v0.5.0 Manager 的 `PushPriority`：进入 Loading 撤销过期条件，进入任一终态重置完整显示时长。重复 Loading 不启动自动关闭时钟；若仍在入场或清理退出记录，共享生命周期时钟只负责完成这些阶段。
- 公共 `ShowNotice` 的显式 ID 增加应用级当前调用归属；原宿主仍可见时，从其它窗口或托盘重试也沿用原宿主和卡片。原宿主已隐藏时，先退出并停止展示旧卡片，再在当前宿主继续；即使立即重新打开旧窗口也不出现重复展示。公开句柄隐藏后完成并转入 HUD 时采用同样规则。窗口绑定的 `notice` command 继续保留各自独立的 ID 空间。
- 归属登记按句柄身份清理，旧记录退出不会误删新调用。最终移除、等待取消、终态队列驱逐和应用关闭清理登记；被驱逐或随窗口销毁而脱离宿主的运行中 Loading 保留结果能力，重试则使旧调用失效。重定位源只保留短暂的退出清理信息，不保留原生卡片；即使源窗口隐藏、目标 Loading 已稳定，也推进并清理源记录。等待项的直接移除立即消费 Manager 的 Removed 结果，避免没有活动时钟时残留句柄。
- 检查更新、剪贴板读取、历史清空、空间统计、缓存清理、备份导出/覆盖/合并及数据目录移动/恢复均提供稳定操作 ID。2026-12-15 起数据目录与覆盖导入完成后改为进程内热切换，不重启。
- 推送前复核补齐两处边界：隐藏或最小化窗口中的提示被程序取消后，仍短暂推进 Ending 并释放卡片、回调与归属登记，隐藏只暂停展示倒计时；更新检查用请求序号隔离旧结果，回调入口、原生确认返回后及打开下载失败反馈前均核对有效性，旧流程不能弹出过时确认或覆盖新 Loading。
- 箭头改为左右各 3pt、每程 0.36 秒的原生平滑往返，以 `animationForKey:` 作为真实动画状态，去掉单独的已播放标记。持续重复、从居中位置开始，Show/Update/普通布局同步不重置相位；Loading、隐藏、折叠遮挡、减少动态效果、关闭或销毁时移除，重新可见后恢复。沿用系统 `easeInEaseOut`、原生按钮 Hover 和现有 Transition，没有新增 Go 动画计时器。API 依据为 Apple 的 [repeatCount](https://developer.apple.com/documentation/quartzcore/camediatiming/repeatcount)、[autoreverses](https://developer.apple.com/documentation/quartzcore/camediatiming/autoreverses) 和 [timeOffset](https://developer.apple.com/documentation/quartzcore/camediatiming/timeoffset)。

新增 `notice_reuse_test.go`、`notice_operation_test.go`、`notice_action_motion_test.go`，以及更新检查的真实 NSGo headless 请求/结果回归。验证重复触发不改变 record、卡片、图标、布局和淡入状态；Success/Error → Loading → Error → Loading → Success；64 次快速状态切换、同文案不同 ID、排队、退出中重试、跨窗口与 HUD 转移、旧回调隔离、等待取消、64 条终态洪泛和关闭清理。补充真实事件循环下隐藏/最小化 × 公共/窗口/匿名 ID 的取消清理，以及更新结果乱序、确认或打开地址期间重试与取消的回归；最小化分支仅在测试进程模拟窗口属性。持续动画通过实际 CALayer presentation 在 2.5 秒内观测左右均超过 2.5pt，并检查重复触发沿用同一动画实例、隐藏后恢复及销毁停止。

最终验证：全部 Go 文件 `gofmt -l` 与 `git diff --check` 通过；补齐隐藏取消和更新检查乱序边界后，`CGO_ENABLED=0 go vet ./...`、`CGO_ENABLED=0 go test ./... -count=1 -timeout=180s` 和 `CGO_ENABLED=1 go test -race ./... -count=1 -timeout=180s` 全部复测通过。固定 v0.5.0 CLI 的 `test` 再次执行全部 Go 测试，结果为 **592 passed、0 failed、2 skipped**。固定版本 `check cmd/ecopaste` 与独立开发身份 `build -id com.ayangweb.eco-paste.dev -output build/dev cmd/ecopaste` 通过；最终 check 在构建完成后单独运行，避免扫描正在重建的产物目录。

已检查深浅色、折叠/展开的合成 AppKit 位图；原生测试实际操作按钮、窗口显隐及事件循环，不读取用户剪贴板、配置或生产数据。新箭头的实际使用节奏、系统辅助功能设置跳转及授权后的粘贴、物理键盘和 VoiceOver 未重新人工验收；本轮不扩大既有人工通过范围。
