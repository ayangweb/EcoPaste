<!--
感谢贡献！请用中文或英文填写实际内容；不适用的小节或条目可以直接删除，不要保留空标题或占位文字。
PR 标题请遵循 Conventional Commits，例如 `fix(clipboard): ...`、`feat(settings): ...`。
以下 HTML 注释仅用于填写提示，不会显示在渲染后的 PR 描述中。

Thanks for contributing! Fill in the sections with real content in Chinese or English, and delete anything that does not apply; do not leave empty headings or placeholders.
PR titles follow Conventional Commits, e.g. `fix(clipboard): ...` or `feat(settings): ...`.
The HTML comments below are prompts only and do not render in the pull request description.
-->

## 改动概述 / Summary

<!-- 用一两句话说明这个 PR 做了什么、解决了什么问题。 / Briefly describe what this PR changes and why. -->

## 修改动机 / Motivation

<!-- 为什么需要这项改动？说明使用场景、遇到的问题或 Bug 根因。 / Why is this change needed? Describe the use case, problem, or root cause. -->

## 具体变更 / Changes

<!-- 按模块列出主要改动及其影响，不必逐行复述 diff。 / List the main changes by area and their impact. -->

## 关联 Issue / Related Issues

<!-- 使用 `Closes #123` 或 `Fixes #123` 关联会被自动关闭的 Issue；相关但不关闭用 `Refs #123`。创建 PR 时只在这里关联，不要在 Issue 下回复或通知作者；是否回复由维护者在确认 PR 值得保留后单独触发。没有关联 Issue 可删除本节。 / Link issues with `Closes #123` / `Fixes #123`; use `Refs #123` for related issues. Linking at PR creation is enough — do not comment on or notify issue authors; the maintainer triggers replies separately after confirming the PR is worth keeping. Delete if none. -->

## 变更类型 / Type of Change

<!-- 至少勾选一项；破坏性变更请在“审查重点与风险”中说明影响与迁移方式。 / Select at least one; describe impact and migration for breaking changes under Review Notes. -->

- [ ] 新功能 / Feature
- [ ] Bug 修复 / Bug fix
- [ ] 重构 / Refactor
- [ ] 性能优化 / Performance
- [ ] 文档更新 / Documentation
- [ ] 测试、构建或 CI / Test, build or CI
- [ ] 破坏性变更 / Breaking change

## 涉及平台 / Affected Platforms

<!-- 勾选本 PR 改动涉及的平台，可多选；仅文档、CI 或不针对特定平台的改动可删除本节。 / Select every platform this PR affects; delete this section for docs, CI or platform-agnostic changes. -->

- [ ] macOS
- [ ] Windows
- [ ] Linux

## 截图与视频 / Screenshots & Recordings

<!--
涉及以下改动时请提供对应可视化证据：
- UI 或界面调整：必须提供修改后的截图（注明平台以及浅色/深色主题）。
- 交互逻辑或动态效果：尽量提供 GIF 或视频演示。
- Bug 修复：尽量提供修复前后的对比截图。
非 UI 改动请删除本节，在“测试与验证”中给出结果即可。图片、GIF 或视频可直接拖入此处；GIF/视频建议放在表格下方单独一行。没有“修改前”内容时可删除该列。

Provide visual evidence when it matters:
- UI or layout changes: after screenshots are required (note the platform and light/dark theme).
- Interaction or motion changes: include a GIF or video when possible.
- Bug fixes: before/after screenshots when possible.
Delete this section for non-UI changes and rely on Testing instead. Drag images, GIFs or videos here; put GIFs/videos on their own line below the table. Drop the Before column if there is no before state.
-->

| 修改前 / Before | 修改后 / After |
| --- | --- |
|  |  |

<!-- GIF / 视频演示 / Video demo -->

## 测试与验证 / Testing

<!--
写明测试环境（平台、系统版本与架构）、测试方式（自动化/手工）、执行过的命令与结果，以及未手工验证的路径。
常用检查：`task verify`（标准门禁，含 Changelog、fmt、vet、test）；按改动补充 `task race`、`task check`、`task build-dev` 或 `task changelog`。
新增功能和 Bug 修复请补充对应测试，无法补充时说明原因；Windows 上无法运行 `task race` 时也请说明。

State the test environment (platform, OS version and architecture), method (automated/manual), commands run with their results, and paths not verified manually.
Common checks: `task verify` (standard gate: changelog, fmt, vet, test); add `task race`, `task check`, `task build-dev` or `task changelog` as applicable.
Add tests for new features and bug fixes, or explain why none were added. Note when `task race` cannot run on Windows.
-->

- 测试环境 / Environment:
- 测试命令与结果 / Commands & results:
- 手工验证 / Manual verification:
- 新增或更新的测试 / Tests added or updated:

## 检查清单 / Checklist

<!-- 只勾选实际完成的项目；确实不适用的条目可以删除，不要勾选未完成项。 / Tick only what you actually did; delete items that do not apply. -->

- [ ] 已自查 diff，改动聚焦单一目的，未混入无关修改，并遵守受支持平台与原生 UI 边界 / Self-reviewed, single-purpose, within platform and native-UI boundaries
- [ ] 相关检查已通过：`task verify`；涉及并发、监听或数据库时补跑 `task race`；涉及视图、窗口或打包时 `task check` 与 `task build-dev` 通过 / Relevant checks pass
- [ ] 新增功能和 Bug 修复已补充对应测试（或已说明原因） / Tests added for new features and bug fixes, or reason given
- [ ] 受影响的文档已同步（`docs/`、平台规则、README、CONTRIBUTING 等） / Affected docs updated
- [ ] 用户可见改动已在 `changelog.d/` 新增双语片段并通过 `task changelog`（不要直接修改 Changelog；无需片段时已说明原因） / User-visible changes add a fragment under `changelog.d/` and pass `task changelog` (do not edit Changelogs directly), or say why none is needed
- [ ] 涉及界面文案或设置项时，已补齐 `zh-CN.json` / `en-US.json` 及设置模型、校验、UI、分类与测试（不适用可删除） / UI strings and settings wired end to end if affected
- [ ] 受影响路径已在目标平台真机手动验证，未验证的路径已说明 / Affected paths verified on real hardware; untested paths noted
- [ ] diff 中没有剪贴板正文、密钥、构建产物、日志或本地数据 / No clipboard contents, secrets, build artifacts, logs or local data in the diff
- [ ] 新依赖已完成许可证、平台、CGO 与体积评估，并在下方说明理由（无新依赖可删除） / New dependencies evaluated for license, platforms, CGO and size, and justified below

## 审查重点与风险 / Review Notes

<!-- 可选。标注需要维护者重点关注的内容、潜在风险、相关依赖或后续工作；没有时删除本节。 / Optional: call out review focus, risks, dependencies, or follow-up work. Delete if none. -->

- 重点关注 / Focus:
- 潜在风险 / Risks:
- 相关依赖或后续工作 / Dependencies & follow-ups: