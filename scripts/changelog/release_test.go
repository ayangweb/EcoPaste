package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	releaseFixtureEN = `# Changelog

## [1.0.0](https://github.com/ayangweb/EcoPaste/releases/tag/v1.0.0) (2026-12-15)

### ✨ Features

* Previous - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1 ([abc1234](https://github.com/ayangweb/EcoPaste/commit/abc1234567890abcdef1234567890abcdef12345))
`
	releaseFixtureZH = `# Changelog

## [1.0.0](https://github.com/ayangweb/EcoPaste/releases/tag/v1.0.0) (2026-12-15)

### ✨ 新功能

* 上一个版本 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1 ([abc1234](https://github.com/ayangweb/EcoPaste/commit/abc1234567890abcdef1234567890abcdef12345))
`
	commitEarly   = "1111111111111111111111111111111111111111"
	commitFix     = "2222222222222222222222222222222222222222"
	commitLate    = "3333333333333333333333333333333333333333"
	commitUpgrade = "4444444444444444444444444444444444444444"
)

type stubReleaseGit struct {
	added     map[string]string
	times     map[string]int64
	ancestors map[string]bool
}

func (s stubReleaseGit) addedCommit(relPath string) (string, error) {
	commit, ok := s.added[relPath]
	if !ok {
		return "", fmt.Errorf("fragment %s has no commit on the current branch; commit it before releasing", relPath)
	}
	return commit, nil
}

func (s stubReleaseGit) commitTime(commit string) (int64, error) {
	seconds, ok := s.times[commit]
	if !ok {
		return 0, fmt.Errorf("missing commit time for %s", commit)
	}
	return seconds, nil
}

func (s stubReleaseGit) isAncestor(commit string) bool {
	return s.ancestors[commit]
}

func attributionFor(short, full, author string) string {
	return fmt.Sprintf(
		"- by @%s in https://github.com/ayangweb/EcoPaste/pull/12 ([%s](https://github.com/ayangweb/EcoPaste/commit/%s))",
		author, short, full,
	)
}

func setupReleaseDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeChangelogPair(t, dir, releaseFixtureEN, releaseFixtureZH)
	if err := os.MkdirAll(filepath.Join(dir, fragmentDirectory), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, fragmentDirectory, "README.md"), "guide\n")
	return dir
}

func writeFragmentFile(t *testing.T, dir, name, content string) {
	t.Helper()
	writeFile(t, filepath.Join(dir, fragmentDirectory, name), content)
}

func TestFoldReleaseWritesBilingualChangelogs(t *testing.T) {
	dir := setupReleaseDir(t)
	writeFragmentFile(t, dir, "feature-early.md", "---\ntype: feature\n---\n\nEN: Add early feature\nZH: 新增早期功能\n")
	writeFragmentFile(t, dir, "feature-late.md", "---\ntype: feature\n---\n\nEN: Add late feature\nZH: 新增后期功能\n")
	writeFragmentFile(t, dir, "fix.md", "---\ntype: fix\n---\n\nEN: Fix crash\nZH: 修复崩溃\n")

	git := stubReleaseGit{
		added: map[string]string{
			"changelog.d/feature-early.md": commitEarly,
			"changelog.d/feature-late.md":  commitLate,
			"changelog.d/fix.md":           commitFix,
		},
		times:     map[string]int64{commitEarly: 100, commitFix: 200, commitLate: 300},
		ancestors: map[string]bool{commitEarly: true, commitFix: true, commitLate: true},
	}
	suffixes := map[string]string{
		commitEarly: attributionFor("1111111", commitEarly, "alice"),
		commitFix:   attributionFor("2222222", commitFix, "bob"),
		commitLate:  attributionFor("3333333", commitLate, "carol"),
	}
	resolve := func(commit string) (string, error) {
		return suffixes[commit], nil
	}
	opts := cliOptions{release: "v2.5.0", date: "2026-12-29"}
	if err := foldRelease(dir, opts, git, resolve, time.Unix(0, 0)); err != nil {
		t.Fatalf("fold release: %v", err)
	}

	english := readFile(t, filepath.Join(dir, "CHANGELOG.md"))
	chinese := readFile(t, filepath.Join(dir, "CHANGELOG.zh-CN.md"))
	if !strings.HasPrefix(english, "# Changelog\n\n## [2.5.0](https://github.com/ayangweb/EcoPaste/releases/tag/v2.5.0) (2026-12-29)") {
		t.Fatalf("expected the new release directly after the changelog title:\n%s", english)
	}
	if strings.Contains(english, "Unreleased") || strings.Contains(chinese, "Unreleased") {
		t.Fatalf("changelogs must not contain an Unreleased heading:\n%s\n%s", english, chinese)
	}
	for _, want := range []string{
		"## [2.5.0](https://github.com/ayangweb/EcoPaste/releases/tag/v2.5.0) (2026-12-29)",
		"### ✨ Features",
		"* Add early feature " + suffixes[commitEarly],
		"* Add late feature " + suffixes[commitLate],
		"### 🐛 Bug Fixes",
		"* Fix crash " + suffixes[commitFix],
		"## [1.0.0](https://github.com/ayangweb/EcoPaste/releases/tag/v1.0.0) (2026-12-15)",
	} {
		if !strings.Contains(english, want) {
			t.Fatalf("English changelog missing %q:\n%s", want, english)
		}
	}
	for _, want := range []string{
		"### ✨ 新功能",
		"* 新增早期功能 " + suffixes[commitEarly],
		"* 新增后期功能 " + suffixes[commitLate],
		"### 🐛 问题修复",
		"* 修复崩溃 " + suffixes[commitFix],
	} {
		if !strings.Contains(chinese, want) {
			t.Fatalf("Chinese changelog missing %q:\n%s", want, chinese)
		}
	}
	if strings.Index(english, "Add early feature") > strings.Index(english, "Add late feature") {
		t.Fatalf("expected earlier fragment to appear first:\n%s", english)
	}
	if strings.Index(english, "### ✨ Features") > strings.Index(english, "### 🐛 Bug Fixes") {
		t.Fatalf("expected Features before Bug Fixes:\n%s", english)
	}
	if issues := validateChangelogDir(t, dir); len(issues) > 0 {
		t.Fatalf("folded changelogs invalid:\n%s", strings.Join(issues, "\n"))
	}
	for _, name := range []string{"feature-early.md", "feature-late.md", "fix.md"} {
		if _, err := os.Stat(filepath.Join(dir, fragmentDirectory, name)); !os.IsNotExist(err) {
			t.Fatalf("expected consumed fragment %s to be removed", name)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, fragmentDirectory, "README.md")); err != nil {
		t.Fatalf("expected README.md to remain: %v", err)
	}
}

func TestFoldReleaseUpgradeNoticeSkipsAttribution(t *testing.T) {
	dir := setupReleaseDir(t)
	writeFragmentFile(t, dir, "upgrade.md", "---\ntype: upgrade\n---\n\nEN: Requires GTK 4.14\nZH: 需要 GTK 4.14\n")
	git := stubReleaseGit{
		added:     map[string]string{"changelog.d/upgrade.md": commitUpgrade},
		times:     map[string]int64{commitUpgrade: 100},
		ancestors: map[string]bool{commitUpgrade: true},
	}
	called := false
	resolve := func(commit string) (string, error) {
		called = true
		return "", fmt.Errorf("must not resolve attribution for upgrade notice")
	}
	opts := cliOptions{release: "2.5.0", date: "2026-12-29"}
	if err := foldRelease(dir, opts, git, resolve, time.Unix(0, 0)); err != nil {
		t.Fatalf("fold release: %v", err)
	}
	if called {
		t.Fatal("attribution resolver must not be called for upgrade notices")
	}
	english := readFile(t, filepath.Join(dir, "CHANGELOG.md"))
	if !strings.Contains(english, "### ⚠️ Upgrade Notice\n\n* Requires GTK 4.14\n") {
		t.Fatalf("unexpected upgrade notice section:\n%s", english)
	}
	if strings.Contains(english, "* Requires GTK 4.14 - by") {
		t.Fatalf("upgrade notice must not have attribution:\n%s", english)
	}
	if issues := validateChangelogDir(t, dir); len(issues) > 0 {
		t.Fatalf("folded changelogs invalid:\n%s", strings.Join(issues, "\n"))
	}
}

func TestFoldReleaseDryRunKeepsFiles(t *testing.T) {
	dir := setupReleaseDir(t)
	writeFragmentFile(t, dir, "feature.md", "---\ntype: feature\n---\n\nEN: Add feature\nZH: 新增功能\n")
	beforeEN := readFile(t, filepath.Join(dir, "CHANGELOG.md"))
	beforeZH := readFile(t, filepath.Join(dir, "CHANGELOG.zh-CN.md"))
	git := stubReleaseGit{
		added:     map[string]string{"changelog.d/feature.md": commitEarly},
		times:     map[string]int64{commitEarly: 100},
		ancestors: map[string]bool{commitEarly: true},
	}
	resolve := func(commit string) (string, error) {
		return attributionFor("1111111", commitEarly, "alice"), nil
	}
	opts := cliOptions{release: "2.5.0", date: "2026-12-29", dryRun: true}
	if err := foldRelease(dir, opts, git, resolve, time.Unix(0, 0)); err != nil {
		t.Fatalf("fold release dry run: %v", err)
	}
	if readFile(t, filepath.Join(dir, "CHANGELOG.md")) != beforeEN || readFile(t, filepath.Join(dir, "CHANGELOG.zh-CN.md")) != beforeZH {
		t.Fatal("dry run must not modify changelogs")
	}
	if _, err := os.Stat(filepath.Join(dir, fragmentDirectory, "feature.md")); err != nil {
		t.Fatalf("dry run must keep fragments: %v", err)
	}
}

func TestFoldReleaseErrors(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(t *testing.T, dir string)
		git     stubReleaseGit
		resolve attributionResolver
		opts    cliOptions
		wants   string
	}{
		{
			name:  "no fragments",
			opts:  cliOptions{release: "2.5.0", date: "2026-12-29"},
			wants: "no changelog fragments found",
		},
		{
			name: "version already exists",
			setup: func(t *testing.T, dir string) {
				writeFragmentFile(t, dir, "feature.md", "---\ntype: feature\n---\n\nEN: Add feature\nZH: 新增功能\n")
			},
			opts:  cliOptions{release: "1.0.0", date: "2026-12-29"},
			wants: "already contains release 1.0.0",
		},
		{
			name: "fragment has no commit",
			setup: func(t *testing.T, dir string) {
				writeFragmentFile(t, dir, "feature.md", "---\ntype: feature\n---\n\nEN: Add feature\nZH: 新增功能\n")
			},
			opts:  cliOptions{release: "2.5.0", date: "2026-12-29"},
			wants: "has no commit on the current branch",
		},
		{
			name: "commit not in branch history",
			setup: func(t *testing.T, dir string) {
				writeFragmentFile(t, dir, "feature.md", "---\ntype: feature\n---\n\nEN: Add feature\nZH: 新增功能\n")
			},
			git: stubReleaseGit{
				added:     map[string]string{"changelog.d/feature.md": commitEarly},
				times:     map[string]int64{commitEarly: 100},
				ancestors: map[string]bool{commitEarly: false},
			},
			opts:  cliOptions{release: "2.5.0", date: "2026-12-29"},
			wants: "not in the current branch history",
		},
		{
			name: "attribution resolution fails",
			setup: func(t *testing.T, dir string) {
				writeFragmentFile(t, dir, "feature.md", "---\ntype: feature\n---\n\nEN: Add feature\nZH: 新增功能\n")
			},
			git: stubReleaseGit{
				added:     map[string]string{"changelog.d/feature.md": commitEarly},
				times:     map[string]int64{commitEarly: 100},
				ancestors: map[string]bool{commitEarly: true},
			},
			resolve: func(commit string) (string, error) {
				return "", fmt.Errorf("resolve failed")
			},
			opts:  cliOptions{release: "2.5.0", date: "2026-12-29"},
			wants: "resolve failed",
		},
		{
			name:  "invalid version",
			opts:  cliOptions{release: "next", date: "2026-12-29"},
			wants: "invalid release version",
		},
		{
			name:  "invalid date",
			opts:  cliOptions{release: "2.5.0", date: "2026-02-30"},
			wants: "invalid release date",
		},
	}

	defaultResolve := func(commit string) (string, error) {
		return attributionFor("1111111", commit, "alice"), nil
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := setupReleaseDir(t)
			if test.setup != nil {
				test.setup(t, dir)
			}
			resolve := test.resolve
			if resolve == nil {
				resolve = defaultResolve
			}
			err := foldRelease(dir, test.opts, test.git, resolve, time.Unix(0, 0))
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", test.wants)
			}
			if !strings.Contains(err.Error(), test.wants) {
				t.Fatalf("expected error containing %q, got %v", test.wants, err)
			}
		})
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}
