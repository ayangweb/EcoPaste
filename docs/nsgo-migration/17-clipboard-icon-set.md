# 剪贴板面板功能性图标集

## 1. 选择

剪贴板面板的功能性图标以 [nsgo-iconify](https://github.com/ayangweb/nsgo-iconify) 的 **Tabler** 图标集为主，窗口 Pin 单独使用 **Lets Icons**：

```text
github.com/ayangweb/nsgo-iconify/icons/tabler v0.1.0
github.com/ayangweb/nsgo-iconify/icons/lets-icons v0.1.0
```

选择理由：

- **Pin 优先**：Tabler 的斜置 Pin 在当前 16pt 尺寸下辨识度和造型不理想；Lets Icons 的 `Pin` 是更接近经典图钉的圆润轮廓，`PinFill` 提供同造型的固定态。
- **粗细一致**：两套图标都是 24×24 网格、2px 描边；Lets Icons Pin 在 16pt 下的实际墨迹覆盖与 Tabler 线条图标接近，工具栏不会出现明显粗细断层。
- **其余功能图标统一**：筛选、设置、清空、快捷键、新建分组、粘贴、复制、备注、链接、邮件、Finder、保存图片、删除等继续使用 Tabler，避免为单个 Pin 替换整套图标。
- **状态完整**：Pin、Star 都有 outline/filled 成对图标，可表达窗口置顶、条目置顶和收藏状态。
- **来源可追溯**：图标由 Iconify 数据生成，包内保留 `LICENSE`；Lets Icons 的作者署名写入仓库根目录 `NOTICE`，并随打包进入 `THIRD_PARTY_NOTICES.txt`。

这是有意接受的混合图标集方案：当前没有一套同时满足“Pin 造型、线条粗细、功能覆盖”的集合，因此只在 Pin 上跨集，其他图标仍保持 Tabler 的统一线条。

该策略已固化到 [`docs/platforms/macos.md`](../platforms/macos.md) §3.2：后续新增或替换剪贴板功能图标时，先查当前已使用的集合，缺失时再到 nsgo-iconify 的其他集合中找，并要求 24×24 viewBox、2px 描边、16pt 下视觉重量一致。

## 2. 替换范围

只替换剪贴板面板中由代码设置的 SF Symbols 功能性图标：

| 位置 | 原 SF Symbol | 图标 |
| --- | --- | --- |
| 窗口置顶（未固定） | `pin` | Lets Icons `Pin` |
| 窗口置顶（已固定） | `pin.fill` | Lets Icons `PinFill` + accent tint |
| 筛选 | `line.3.horizontal.decrease.circle` | Tabler `Filter` |
| 打开设置 | `gearshape` | Tabler `Settings` |
| 清空历史 | `trash` | Tabler `Trash` |
| 快捷键帮助 | `keyboard` | Tabler `Keyboard` |
| 新建分组 | `plus` | Tabler `Plus` |
| 粘贴 | `arrow.down.doc` | Tabler `Clipboard` |
| 复制 | `doc.on.doc` | Tabler `Copy` |
| 复制纯文本 | `doc.plaintext` | Tabler `FileText` |
| 打开链接 | `arrow.up.right.square` | Tabler `ExternalLink` |
| 发送邮件 | `envelope` | Tabler `Mail` |
| 在 Finder 中显示 | `folder` | Tabler `FolderOpen` |
| 保存图片 | `square.and.arrow.down` | Tabler `PhotoDown` |
| 添加/编辑备注 | `note.text` | Tabler `Note` |
| 收藏/取消收藏 | `star` | Tabler `Star` / `StarFilled` |
| 条目置顶/取消置顶 | `pin` | Tabler `Pin` / `PinFilled` |
| 移动到分组 | `folder` | Tabler `Folder` |
| 删除条目 | `trash` | Tabler `Trash` |
| 面板通知关闭 | `xmark` | Tabler `X` |
| 面板通知操作 | `arrow.right` | Tabler `ArrowRight` |

`PinFill` 自带填充和 2px 外描边，固定态会比普通描边 Pin 略重；这是有意保留的状态强调，并由 accent tint 进一步区分。

筛选菜单新增的链接、邮箱、颜色、路径分类沿用 Tabler `ExternalLink`、`Mail`、`Palette`、`FolderOpen`，与同一菜单中的文本/图片/文件图标保持 24×24 网格、2px 描边和 16pt 视觉重量一致。颜色不使用 Tabler `ColorSwatch`：三张叠放的色卡在 16pt 下描边相互贴合，缩小后糊成一团、读不出语义；`Palette` 轮廓开放、中心留白，16pt 下仍能看出调色盘，并且与颜色分类空状态插图使用的 Kubai `Palette` 造型对应。路径不使用 Tabler `Route`：那个图标表达的是两个节点之间的路线，文件路径的语义是目录位置，打开状态的文件夹更贴切；对应空状态插图使用 Kubai `FolderOpen`，与文件分类的 `Folder` 形成清楚区分。

以下内容**保持不变**：

- Kubai 图标：空状态插图、通知状态图标、设置窗口导航与展示图标。
- 展示性图标：应用来源图标、文件类型图标，以及历史行缺少来源图标时按内容类型使用的 Kubai `FileText` / `Image` / `Folder` 回退。
- 系统控件自带的图标：`NSSearchField` 放大镜与清除按钮、菜单勾选标记、窗口交通灯、滚动条。
- 设置窗口的功能性图标：信息按钮、数字步进器等仍使用系统符号，避免扩大替换范围。

## 3. 渲染与适配

`internal/native/macos/clipboard_icons.go` 把 `nsgo-iconify` 返回的 `*core.SVG` 记录为 `core.Drawing`，再用 `NSBezierPath` 播放其中的路径操作，生成 1x/2x 两档 `NSBitmapImageRep`，最后标记为 template image：

- `NSButton.contentTintColor` 和 `NSMenuItem` 自动按浅色/深色主题着色，不需要维护两套图标资源。
- 工具栏、导航栏和右键菜单分别使用 16pt；通知关闭/操作使用 13/14pt。
- 图标按 `(icon, size)` 缓存，菜单反复弹出不会重复栅格化。
- 渲染器只覆盖当前图标集实际记录的 path-only 操作；测试会枚举全部图标并拒绝未支持的 draw op，避免后续换图标时静默丢失形状。

## 4. 依赖与许可证

Tabler 包内包含名为 `license.go`、`license-off.go` 的**图标**文件，NSGo 打包时的许可证分类器会把它们误读为许可证文本。因此在 `cmd/ecopaste/nsgo.yaml` 中只对该模块做精确豁免：

```yaml
licenses:
  allow:
    - github.com/ayangweb/nsgo-iconify/icons/tabler
```

两套图标的许可证不同：

- **Tabler Icons**：MIT，版权归 Paweł Kuna；包内 `LICENSE` 进入 `THIRD_PARTY_NOTICES.txt`。
- **Lets Icons**：CC BY 4.0，作者 Leonid Tsvetkov；除 `LICENSE` 外，仓库根目录 `NOTICE` 补充作者、来源、使用范围与修改说明，并随打包进入 `THIRD_PARTY_NOTICES.txt`。

移除条件：不再使用对应图标集，或 NSGo 许可证分类器能正确忽略 Tabler 包内名为 license 的图标文件。

## 5. 验证

- `gofmt -l $(git ls-files --cached --others --exclude-standard '*.go')`
- `go vet ./...`
- `go test ./... -count=1`
- `go test -race ./internal/native/macos -count=1`
- `nsgo check cmd/ecopaste`
- `nsgo build -id com.ayangweb.eco-paste.dev -output build/dev cmd/ecopaste`
- 真机截图核对：浅色/深色工具栏、导航栏、右键菜单、窗口置顶 filled + accent 状态。

未在自动截图中触发面板通知；通知图标与菜单/工具栏共用同一渲染和 tint 路径，并由 `TestNoticeHostIconsFollowOwner` 验证面板与设置窗口选择不同图标集。
