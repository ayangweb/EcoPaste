package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	unreleasedHeading = "## [Unreleased](https://github.com/ayangweb/EcoPaste/compare/v1.0.0...HEAD)"
	releasedHeading   = "## [1.0.0](https://github.com/ayangweb/EcoPaste/releases/tag/v1.0.0) (2026-12-15)"
	attributionSuffix = ` - by @ayangweb in https://github.com/ayangweb/EcoPaste/pull/1234 ([abc1234](https://github.com/ayangweb/EcoPaste/commit/abc1234567890abcdef1234567890abcdef12345))`

	englishChangelog = "# Changelog\n\n" + unreleasedHeading + "\n\n" + releasedHeading + "\n\n### ✨ Features\n\n- Add cross-platform task runner" + attributionSuffix + "\n"
	chineseChangelog = "# Changelog\n\n" + unreleasedHeading + "\n\n" + "## [1.0.0](https://github.com/ayangweb/EcoPaste/releases/tag/v1.0.0) (2026-12-15)" + "\n\n### ✨ 新功能\n\n- 添加跨平台任务入口" + attributionSuffix + "\n"
)

func TestRepositoryChangelogsSynchronized(t *testing.T) {
	root := filepath.Join("..", "..")
	issues, err := collectChangelogIssues(root, "")
	if err != nil {
		t.Fatalf("collect changelog issues: %v", err)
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

func TestValidateUnreleasedMustStayEmpty(t *testing.T) {
	entry := unreleasedHeading + "\n\n### ✨ Features\n\n- Pending direct entry"
	dir := t.TempDir()
	writeChangelogPair(t,
		dir,
		strings.Replace(englishChangelog, unreleasedHeading, entry, 1),
		strings.Replace(chineseChangelog, unreleasedHeading, unreleasedHeading+"\n\n### ✨ 新功能\n\n- 待发布条目", 1),
	)

	issues := strings.Join(validateChangelogDir(t, dir), "\n")
	if !strings.Contains(issues, "Unreleased section must stay empty") {
		t.Fatalf("expected Unreleased emptiness issue, got:\n%s", issues)
	}
}

func TestValidateReleasedHeadingRequiresStatus(t *testing.T) {
	released := "## [1.0.0](https://github.com/ayangweb/EcoPaste/releases/tag/v1.0.0)"
	dir := t.TempDir()
	writeChangelogPair(t,
		dir,
		strings.Replace(englishChangelog, releasedHeading, released, 1),
		strings.Replace(chineseChangelog, releasedHeading, released, 1),
	)

	if issues := validateChangelogDir(t, dir); !strings.Contains(strings.Join(issues, "\n"), "release status is missing") {
		t.Fatalf("expected missing status issue, got:\n%s", strings.Join(issues, "\n"))
	}
}

func TestValidateReleasedHeadingRequiresDateStatus(t *testing.T) {
	released := "## [1.0.0](https://github.com/ayangweb/EcoPaste/releases/tag/v1.0.0) (Unreleased)"
	dir := t.TempDir()
	writeChangelogPair(t,
		dir,
		strings.Replace(englishChangelog, releasedHeading, released, 1),
		strings.Replace(chineseChangelog, releasedHeading, released, 1),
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
				unreleasedHeading,
				unreleasedHeading+" (未发布)",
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

func TestValidateReleasedRejectsChangeEntryWithoutAttribution(t *testing.T) {
	dir := t.TempDir()
	writeChangelogPair(t,
		dir,
		strings.Replace(englishChangelog, attributionSuffix, "", 1),
		strings.Replace(chineseChangelog, attributionSuffix, "", 1),
	)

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

func TestParseCLIOptions(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    cliOptions
		wantErr bool
	}{
		{name: "default", args: nil, want: cliOptions{}},
		{name: "version", args: []string{"--version", "2.0.0"}, want: cliOptions{version: "2.0.0"}},
		{name: "version equals", args: []string{"--version=2.0.0"}, want: cliOptions{version: "2.0.0"}},
		{name: "single dash version", args: []string{"-version=2.0.0"}, want: cliOptions{version: "2.0.0"}},
		{name: "release", args: []string{"--release", "2.5.0"}, want: cliOptions{release: "2.5.0"}},
		{name: "release with date and dry run", args: []string{"--release=2.5.0", "--date", "2026-12-29", "--dry-run"}, want: cliOptions{release: "2.5.0", date: "2026-12-29", dryRun: true}},
		{name: "missing version", args: []string{"--version"}, wantErr: true},
		{name: "empty version", args: []string{"--version="}, wantErr: true},
		{name: "missing release", args: []string{"--release"}, wantErr: true},
		{name: "empty release", args: []string{"--release="}, wantErr: true},
		{name: "date without release", args: []string{"--date", "2026-12-29"}, wantErr: true},
		{name: "dry run without release", args: []string{"--dry-run"}, wantErr: true},
		{name: "version and release", args: []string{"--version", "2.0.0", "--release", "2.5.0"}, wantErr: true},
		{name: "unexpected argument", args: []string{"unexpected"}, wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := parseCLIOptions(test.args)
			if test.wantErr {
				if err == nil {
					t.Fatalf("parseCLIOptions(%v) expected error", test.args)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseCLIOptions(%v): %v", test.args, err)
			}
			if got != test.want {
				t.Fatalf("parseCLIOptions(%v) = %+v, want %+v", test.args, got, test.want)
			}
		})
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
