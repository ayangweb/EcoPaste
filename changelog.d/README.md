# Changelog Fragments

Every pull request with a user-visible change adds one bilingual Markdown file to this directory. Do not edit `CHANGELOG.md` or `CHANGELOG.zh-CN.md` directly in a pull request; the release maintainer folds the fragments into both changelogs with `task changelog-release -- <version>`.

每个包含用户可见变更的 PR 都要在此目录新增一个双语 Markdown 文件。不要在 PR 中直接修改 `CHANGELOG.md` 或 `CHANGELOG.zh-CN.md`；发布维护者通过 `task changelog-release -- <version>` 将片段聚合进两份 Changelog。

## Format / 格式

```markdown
---
type: feature
---

EN: Fix ... / Add ...
ZH: 修复…… / 新增……
```

- File name: lowercase kebab-case, such as `1578-windows-panel-dpi.md`. Use the PR number as the prefix when available.
- `type`: one of `feature`, `fix`, `perf`, `revert`, `upgrade`. `upgrade` maps to `⚠️ Upgrade Notice` and has no attribution.
- Descriptions start directly with user-visible results. Do not start with a list marker or a Conventional Commits prefix, and do not include attribution, PR links, or commit links; attribution is generated from GitHub metadata when the release is folded.
- Multi-line descriptions are joined with a single space. Markdown links must match between `EN` and `ZH`.
- Optional `commit: <40-character lowercase SHA>` selects the master commit used for attribution and ordering, for example when migrating an existing entry or a cherry-picked change.
- If a follow-up pull request adjusts the same unreleased change, edit the existing fragment instead of adding another one. If the fragment is not on the default branch yet, cherry-pick it onto the follow-up branch first.

- 文件名：小写 kebab-case，例如 `1578-windows-panel-dpi.md`，有 PR 编号时以编号开头。
- `type`：`feature`、`fix`、`perf`、`revert`、`upgrade` 之一；`upgrade` 对应 `⚠️ Upgrade Notice`，不生成署名。
- 描述直接从用户可感知的结果写起，不要以列表符号或 Conventional Commits 前缀开头，也不要写署名、PR 链接或 Commit 链接；署名会在发布聚合时从 GitHub 元数据生成。
- 多行描述用单个空格拼接；`EN` 与 `ZH` 中的 Markdown 链接必须一致。
- 可选 `commit: <40 位小写 SHA>` 指定署名与排序使用的主分支 Commit，用于迁移已有条目或 cherry-pick 场景。
- 同一未发布功能的后续调整直接修改已有片段，不要追加新片段；若片段尚未进入默认分支，请先 cherry-pick 到当前分支再改。