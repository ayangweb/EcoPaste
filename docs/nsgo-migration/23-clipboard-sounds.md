# 23 · 复制与粘贴音效

2026-12-15 · macOS

## 设置和触发时机

“设置 → 交互 → 音效”提供复制和粘贴两个开关。`clipboard.sounds.copy.enabled` 和 `clipboard.sounds.paste.enabled` 默认均为 `false`。开启后，同一行显示下拉菜单和试听按钮。复制预选“轻触”，粘贴预选“水滴”。关闭时停止对应的播放，保留选择和已导入的文件。

| 动作 | 触发条件 |
| --- | --- |
| 外部复制 | 剪贴板变化且 `CaptureDetailed` 成功记录。重复复制相同内容也算一次新操作。忽略的内容、手动重读未变化的剪贴板和应用自身写回保持静音。 |
| 面板复制 | 复制、复制为纯文本或点击复制成功写入系统剪贴板。 |
| 面板粘贴 | 写回阶段保持静音。`SendPaste` 复核辅助功能权限并成功发送 ⌘V 后播放一次。反馈仅代表 EcoPaste 已发出粘贴操作，目标应用自行处理按键。 |

## 调研与资源授权

- Maccy 对新增记录和从历史写回使用不同声音，分别为 `Write.caf` 和 `Knock.caf`。[记录去重](https://github.com/p0deje/Maccy/blob/4f63376667ef8f104f3e211d615551b1983df0ef/Maccy/Observables/History.swift#L179-L195) · [写回剪贴板](https://github.com/p0deje/Maccy/blob/4f63376667ef8f104f3e211d615551b1983df0ef/Maccy/Clipboard.swift#L112-L123) · [音效名称](https://github.com/p0deje/Maccy/blob/4f63376667ef8f104f3e211d615551b1983df0ef/Maccy/Extensions/NSSound%2BNamed.swift#L3-L8)
- Ditto 通过 `PlaySoundOnCopy` 指定文件，默认为空，保存记录后异步播放。[选项](https://github.com/sabrogden/Ditto/blob/a80fd3536bc407cac8cce43b5682022282ace983/src/Options.cpp#L1648-L1658) · [播放时机](https://github.com/sabrogden/Ditto/blob/a80fd3536bc407cac8cce43b5682022282ace983/src/Clip.cpp#L830-L840)

EcoPaste 的三段音效均为本项目独立合成。正弦波、滑音、谐波与衰减包络控制音色，首尾淡入淡出，未使用第三方录音或采样。文件随项目按 Apache-2.0 分发，再分发时按第 4 节保留许可证和适用声明。[音频文件](../../internal/sound/assets/sounds) · [LICENSE](../../LICENSE) · [NOTICE](../../NOTICE)

| 名称 | 文件 | 时长 | 大小 |
| --- | --- | ---: | ---: |
| 轻触 | `tap.wav` | 78 ms | 3,788 字节 |
| 水滴 | `drop.wav` | 126 ms | 6,092 字节 |
| 轻铃 | `chime.wav` | 205 ms | 9,884 字节 |

三段均为 24 kHz 单声道、16 位 PCM，通过 `go:embed` 内置。复用 NSGo v0.6.0 的异步加载、解码缓冲和播放控制，避免额外的解码依赖。[NSGo 音频架构](https://github.com/nsgo-dev/nsgo/blob/v0.6.0/docs/architecture/audio.md)

## 播放与自定义文件

- 开启后预加载所选音效。剪贴板线程只投递播放请求。解码期间仅保留最后一次请求，同时最多播放一段，80 毫秒内的同一动作自动去重。切换或关闭选项时释放对应资源。
- 每项可保留一个自定义音效。文件选择器接受 WAV、AIFF（`.aif`、`.aiff`）、M4A、MP3 和 FLAC。文件须为非空普通文件，最多 2 MiB，解码时长大于零且不超过 3 秒。取消或导入失败时保留上一次选择。
- 导入时校验并解码同一份字节，原子保存到 `resources/sounds/<BLAKE3>`，权限 `0600`。设置只记录显示文件名和哈希，移动原文件后仍可播放。两项引用同一文件时共享副本，最后一个引用被替换或移除时清理。
- 备份和迁移数据目录包含音效副本。合并备份按哈希校验并修复缺失或损坏的文件。重新加载失败时自动播放保持静音，试听提示用户重新导入或选择内置音效。

## 验证记录

- `make verify`、`make race`、`make check`、`make build-dev` 通过，覆盖 Go 检查、竞态检测以及 Apple Silicon 和 Intel 开发包构建。`nsgo test cmd/ecopaste` 报告 0 个场景。
- Go 测试覆盖默认关闭、独立持久化、成功和失败路径、连续 100 次触发合并、试听与关闭并发、导入校验、共享引用、备份修复、迁移后重新加载和双语控件布局。播放次数由 NSGo 测试平台记录，粘贴按键由测试替身发送。
- Apple Silicon 开发包使用独立数据目录，已操作开关、音效菜单、试听按钮和文件选择器。导入 M4A 后移走原文件，重启仍能选择并调用试听。导入 4 秒 WAV 和损坏的 MP3 均提示失败，原选择保留。
- 待真机验收项目包括扬声器听感、跨应用粘贴、VoiceOver 和 Intel 设备运行。
