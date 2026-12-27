package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	englishChangelog = `# Changelog

## [Unreleased](https://github.com/ayangweb/EcoPaste/compare/v1.0.0...HEAD)

### ✨ Features

- Add cross-platform task runner - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1234 ([abc1234](https://github.com/ayangweb/EcoPaste/commit/abc1234567890abcdef1234567890abcdef12345))
`

	chineseChangelog = `# Changelog

## [Unreleased](https://github.com/ayangweb/EcoPaste/compare/v1.0.0...HEAD)

### ✨ 新功能

- 添加跨平台任务入口 - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1234 ([abc1234](https://github.com/ayangweb/EcoPaste/commit/abc1234567890abcdef1234567890abcdef12345))
`
)

func TestRepositoryChangelogsSynchronized(t *testing.T) {
	root := filepath.Join("..", "..")
	source, err := parseReleases(filepath.Join(root, "CHANGELOG.md"))
	if err != nil {
		t.Fatalf("parse English changelog: %v", err)
	}
	target, err := parseReleases(filepath.Join(root, "CHANGELOG.zh-CN.md"))
	if err != nil {
		t.Fatalf("parse Chinese changelog: %v", err)
	}

	issues := validateReleaseOrder(source, target)
	for _, item := range source {
		sourceRelease, err := findRelease(source, item.version)
		if err != nil {
			t.Fatalf("find English release %s: %v", item.version, err)
		}
		targetRelease, err := findRelease(target, item.version)
		if err != nil {
			t.Fatalf("find Chinese release %s: %v", item.version, err)
		}
		issues = append(issues, validateRelease(sourceRelease, targetRelease)...)
	}
	if len(issues) > 0 {
		t.Fatalf("changelog issues:\n%s", strings.Join(issues, "\n"))
	}
}

func TestValidateReleaseAcceptsSynchronizedPair(t *testing.T) {
	dir := t.TempDir()
	writeChangelogPair(t, dir, englishChangelog, chineseChangelog)

	if issues := validateChangelogDir(t, dir); len(issues) > 0 {
		t.Fatalf("unexpected issues:\n%s", strings.Join(issues, "\n"))
	}
}

func TestValidateReleasedHeadingRequiresStatus(t *testing.T) {
	heading := "## [Unreleased](https://github.com/ayangweb/EcoPaste/compare/v1.0.0...HEAD)"
	released := "## [2.0.0](https://github.com/ayangweb/EcoPaste/releases/tag/v2.0.0)"
	dir := t.TempDir()
	writeChangelogPair(t,
		dir,
		strings.Replace(englishChangelog, heading, released, 1),
		strings.Replace(chineseChangelog, heading, released, 1),
	)

	if issues := validateChangelogDir(t, dir); !strings.Contains(strings.Join(issues, "\n"), "release status is missing") {
		t.Fatalf("expected missing status issue, got:\n%s", strings.Join(issues, "\n"))
	}
}

func TestValidateReleasedHeadingRequiresDateStatus(t *testing.T) {
	heading := "## [Unreleased](https://github.com/ayangweb/EcoPaste/compare/v1.0.0...HEAD)"
	released := "## [2.0.0](https://github.com/ayangweb/EcoPaste/releases/tag/v2.0.0) (Unreleased)"
	dir := t.TempDir()
	writeChangelogPair(t,
		dir,
		strings.Replace(englishChangelog, heading, released, 1),
		strings.Replace(chineseChangelog, heading, released, 1),
	)

	if issues := validateChangelogDir(t, dir); !strings.Contains(strings.Join(issues, "\n"), "release status must be YYYY-MM-DD") {
		t.Fatalf("expected date status issue, got:\n%s", strings.Join(issues, "\n"))
	}
}

func TestValidateReleaseDetectsDifferences(t *testing.T) {
	tests := []struct {
		name  string
		zh    string
		wants string
	}{
		{
			name: "markdown link differs",
			zh: strings.Replace(
				chineseChangelog,
				"commit/abc1234",
				"commit/def5678",
				1,
			),
			wants: "Markdown links differ",
		},
		{
			name: "section heading differs",
			zh: strings.Replace(
				chineseChangelog,
				"### ✨ 新功能",
				"### ✨ 功能",
				1,
			),
			wants: "expected heading",
		},
		{
			name:  "section count differs",
			zh:    chineseChangelog + "\n### ⏪ 回退\n\n- 回退某项改动\n",
			wants: "section count differs",
		},
		{
			name: "status differs",
			zh: strings.Replace(
				chineseChangelog,
				"compare/v1.0.0...HEAD)\n",
				"compare/v1.0.0...HEAD) (未发布)\n",
				1,
			),
			wants: "Unreleased heading must not include a status",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			writeChangelogPair(t, dir, englishChangelog, test.zh)

			issues := validateChangelogDir(t, dir)
			if !strings.Contains(strings.Join(issues, "\n"), test.wants) {
				t.Fatalf("expected %q in issues, got:\n%s", test.wants, strings.Join(issues, "\n"))
			}
		})
	}
}

func TestValidateUnreleasedAllowsMissingAttribution(t *testing.T) {
	suffix := ` - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1234 ([abc1234](https://github.com/ayangweb/EcoPaste/commit/abc1234567890abcdef1234567890abcdef12345))`
	dir := t.TempDir()
	writeChangelogPair(t,
		dir,
		strings.Replace(englishChangelog, suffix, "", 1),
		strings.Replace(chineseChangelog, suffix, "", 1),
	)

	if issues := validateChangelogDir(t, dir); len(issues) > 0 {
		t.Fatalf("unexpected issues:\n%s", strings.Join(issues, "\n"))
	}
}

func TestValidateUnreleasedRejectsPartialAttribution(t *testing.T) {
	suffix := ` - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1234 ([abc1234](https://github.com/ayangweb/EcoPaste/commit/abc1234567890abcdef1234567890abcdef12345))`
	dir := t.TempDir()
	writeChangelogPair(t,
		dir,
		strings.Replace(englishChangelog, suffix, " - by @ayangweb", 1),
		strings.Replace(chineseChangelog, suffix, " - by @ayangweb", 1),
	)

	issues := validateChangelogDir(t, dir)
	if !strings.Contains(strings.Join(issues, "\n"), "change entries must end with") {
		t.Fatalf("expected attribution format issue, got:\n%s", strings.Join(issues, "\n"))
	}
}

func TestValidateReleasedRejectsChangeEntryWithoutAttribution(t *testing.T) {
	heading := "## [Unreleased](https://github.com/ayangweb/EcoPaste/compare/v1.0.0...HEAD)"
	released := "## [2.0.0](https://github.com/ayangweb/EcoPaste/releases/tag/v2.0.0) (2026-12-15)"
	suffix := ` - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1234 ([abc1234](https://github.com/ayangweb/EcoPaste/commit/abc1234567890abcdef1234567890abcdef12345))`
	english := strings.Replace(strings.Replace(englishChangelog, suffix, "", 1), heading, released, 1)
	chinese := strings.Replace(strings.Replace(chineseChangelog, suffix, "", 1), heading, released, 1)
	dir := t.TempDir()
	writeChangelogPair(t, dir, english, chinese)

	issues := validateChangelogDir(t, dir)
	if !strings.Contains(strings.Join(issues, "\n"), "change entries must end with") {
		t.Fatalf("expected attribution format issue, got:\n%s", strings.Join(issues, "\n"))
	}
}

func TestValidateRejectsInconsistentAttribution(t *testing.T) {
	tests := []struct {
		name  string
		zh    string
		wants string
	}{
		{
			name: "invalid GitHub username",
			zh: strings.Replace(
				chineseChangelog,
				"by @ayangweb",
				"by @-ayangweb",
				1,
			),
			wants: "not a valid GitHub username",
		},
		{
			name: "short commit hash is not a prefix",
			zh: strings.Replace(
				chineseChangelog,
				"([abc1234](",
				"([deadbee](",
				1,
			),
			wants: "short commit hash",
		},
		{
			name: "PR URL repo differs from commit link",
			zh: strings.Replace(
				chineseChangelog,
				"https://github.com/ayangweb/EcoPaste/pull/1234",
				"https://github.com/other/EcoPaste/pull/1234",
				1,
			),
			wants: "PR URL must reference the same repository",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			writeChangelogPair(t, dir, englishChangelog, test.zh)

			issues := validateChangelogDir(t, dir)
			if !strings.Contains(strings.Join(issues, "\n"), test.wants) {
				t.Fatalf("expected %q in issues, got:\n%s", test.wants, strings.Join(issues, "\n"))
			}
		})
	}
}

func TestValidateRejectsCommitPrefixes(t *testing.T) {
	dir := t.TempDir()
	english := strings.Replace(
		englishChangelog,
		"- Add cross-platform task runner",
		"- feat(task): add cross-platform task runner",
		1,
	)
	chinese := strings.Replace(
		chineseChangelog,
		"- 添加跨平台任务入口",
		"- feat(task): 添加跨平台任务入口",
		1,
	)
	writeChangelogPair(t, dir, english, chinese)

	issues := validateChangelogDir(t, dir)
	if !strings.Contains(strings.Join(issues, "\n"), "Conventional Commits prefix") {
		t.Fatalf("expected Conventional Commits prefix issue, got:\n%s", strings.Join(issues, "\n"))
	}
}

func TestParseReleasesMissingFile(t *testing.T) {
	_, err := parseReleases(filepath.Join(t.TempDir(), "CHANGELOG.md"))
	if err == nil || !strings.Contains(err.Error(), "missing changelog") {
		t.Fatalf("expected missing changelog error, got %v", err)
	}
}

func TestValidateReleaseOrder(t *testing.T) {
	source := []changelogRelease{{version: "2.0.0"}, {version: "1.0.0"}}
	target := []changelogRelease{{version: "1.0.0"}, {version: "2.0.0"}}

	issues := validateReleaseOrder(source, target)
	if len(issues) != 1 || !strings.Contains(issues[0], "release order differs") {
		t.Fatalf("unexpected issues: %v", issues)
	}
}

func TestParseVersionFlag(t *testing.T) {
	tests := []struct {
		args    []string
		version string
		wantErr bool
	}{
		{args: nil, version: ""},
		{args: []string{"--version", "2.0.0"}, version: "2.0.0"},
		{args: []string{"--version=2.0.0"}, version: "2.0.0"},
		{args: []string{"-version=2.0.0"}, version: "2.0.0"},
		{args: []string{"--version"}, wantErr: true},
		{args: []string{"--version="}, wantErr: true},
		{args: []string{"unexpected"}, wantErr: true},
	}

	for _, test := range tests {
		version, err := parseVersionFlag(test.args)
		if test.wantErr {
			if err == nil {
				t.Fatalf("parseVersionFlag(%v) expected error", test.args)
			}
			continue
		}
		if err != nil {
			t.Fatalf("parseVersionFlag(%v): %v", test.args, err)
		}
		if version != test.version {
			t.Fatalf("parseVersionFlag(%v) = %q, want %q", test.args, version, test.version)
		}
	}
}

func writeChangelogPair(t *testing.T, dir, english, chinese string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "CHANGELOG.md"), []byte(english), 0o644); err != nil {
		t.Fatalf("write English changelog: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "CHANGELOG.zh-CN.md"), []byte(chinese), 0o644); err != nil {
		t.Fatalf("write Chinese changelog: %v", err)
	}
}

func validateChangelogDir(t *testing.T, dir string) []string {
	t.Helper()
	source, err := parseReleases(filepath.Join(dir, "CHANGELOG.md"))
	if err != nil {
		t.Fatalf("parse English changelog: %v", err)
	}
	target, err := parseReleases(filepath.Join(dir, "CHANGELOG.zh-CN.md"))
	if err != nil {
		t.Fatalf("parse Chinese changelog: %v", err)
	}

	issues := validateReleaseOrder(source, target)
	if len(source) != len(target) {
		return issues
	}
	for index := range source {
		issues = append(issues, validateRelease(source[index], target[index])...)
	}
	return issues
}
