package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseFragmentAcceptsBilingualFields(t *testing.T) {
	data := `---
type: feature
commit: bfb116e6f8778eb4b1067de7ca3aa9917cb297ae
---

EN: Add a portable executable
ZH: 新增便携版可执行文件
`
	fragment, issues := parseFragment("changelog.d/portable.md", "portable.md", data)
	if len(issues) > 0 {
		t.Fatalf("unexpected issues:\n%s", strings.Join(issues, "\n"))
	}
	if fragment.kind != "feature" || fragment.section != "✨ Features" {
		t.Fatalf("unexpected type/section: %q/%q", fragment.kind, fragment.section)
	}
	if fragment.en != "Add a portable executable" || fragment.zh != "新增便携版可执行文件" {
		t.Fatalf("unexpected descriptions: %q / %q", fragment.en, fragment.zh)
	}
	if fragment.commit != "bfb116e6f8778eb4b1067de7ca3aa9917cb297ae" {
		t.Fatalf("unexpected commit: %q", fragment.commit)
	}
}

func TestParseFragmentJoinsContinuationLines(t *testing.T) {
	data := `---
type: fix
---

EN: First sentence.
Second sentence.
ZH: 第一句。
第二句。
`
	fragment, issues := parseFragment("changelog.d/multi.md", "multi.md", data)
	if len(issues) > 0 {
		t.Fatalf("unexpected issues:\n%s", strings.Join(issues, "\n"))
	}
	if fragment.en != "First sentence. Second sentence." {
		t.Fatalf("unexpected English description: %q", fragment.en)
	}
	if fragment.zh != "第一句。 第二句。" {
		t.Fatalf("unexpected Chinese description: %q", fragment.zh)
	}
}

func TestParseFragmentRejectsInvalidContent(t *testing.T) {
	tests := []struct {
		name  string
		data  string
		wants string
	}{
		{
			name:  "missing front matter",
			data:  "EN: Add a thing\nZH: 新增功能\n",
			wants: "must start with a --- front matter block",
		},
		{
			name:  "unclosed front matter",
			data:  "---\ntype: feature\n\nEN: Add a thing\nZH: 新增功能\n",
			wants: "front matter block is not closed",
		},
		{
			name:  "missing type",
			data:  "---\n---\n\nEN: Add a thing\nZH: 新增功能\n",
			wants: "front matter must set type",
		},
		{
			name:  "unknown type",
			data:  "---\ntype: epic\n---\n\nEN: Add a thing\nZH: 新增功能\n",
			wants: "unknown fragment type",
		},
		{
			name:  "unknown front matter key",
			data:  "---\ntype: feature\nowner: someone\n---\n\nEN: Add a thing\nZH: 新增功能\n",
			wants: "unknown front matter key",
		},
		{
			name:  "invalid commit",
			data:  "---\ntype: feature\ncommit: abc123\n---\n\nEN: Add a thing\nZH: 新增功能\n",
			wants: "commit must be a full 40-character lowercase SHA",
		},
		{
			name:  "missing English description",
			data:  "---\ntype: feature\n---\n\nZH: 新增功能\n",
			wants: "EN description is missing",
		},
		{
			name:  "missing Chinese description",
			data:  "---\ntype: feature\n---\n\nEN: Add a thing\n",
			wants: "ZH description is missing",
		},
		{
			name:  "empty English description",
			data:  "---\ntype: feature\n---\n\nEN:\nZH: 新增功能\n",
			wants: "EN description is missing",
		},
		{
			name:  "conventional prefix",
			data:  "---\ntype: feature\n---\n\nEN: feat(clipboard): add a thing\nZH: 新增功能\n",
			wants: "must not use a Conventional Commits prefix",
		},
		{
			name:  "attribution attempt",
			data:  "---\ntype: feature\n---\n\nEN: Add a thing - by @ayangweb\nZH: 新增功能\n",
			wants: "must not include attribution",
		},
		{
			name:  "GitHub link attempt",
			data:  "---\ntype: feature\n---\n\nEN: Add a thing https://github.com/ayangweb/EcoPaste/pull/1\nZH: 新增功能\n",
			wants: "must not include attribution",
		},
		{
			name:  "links differ",
			data:  "---\ntype: feature\n---\n\nEN: Add [docs](https://example.com) link\nZH: 新增链接\n",
			wants: "Markdown links differ between EN and ZH",
		},
		{
			name:  "list marker",
			data:  "---\ntype: feature\n---\n\nEN: - Add a thing\nZH: 新增功能\n",
			wants: "must not start with a list marker",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, issues := parseFragment("changelog.d/sample.md", "sample.md", test.data)
			if !strings.Contains(strings.Join(issues, "\n"), test.wants) {
				t.Fatalf("expected %q, got:\n%s", test.wants, strings.Join(issues, "\n"))
			}
		})
	}
}

func TestLoadFragmentsSkipsReadmeAndSorts(t *testing.T) {
	dir := t.TempDir()
	fragmentDir := filepath.Join(dir, fragmentDirectory)
	if err := os.MkdirAll(fragmentDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(fragmentDir, "README.md"), "guide\n")
	writeFile(t, filepath.Join(fragmentDir, "b-fix.md"), "---\ntype: fix\n---\n\nEN: Fix B\nZH: 修复 B\n")
	writeFile(t, filepath.Join(fragmentDir, "a-feature.md"), "---\ntype: feature\n---\n\nEN: Add A\nZH: 新增 A\n")

	fragments, issues, err := loadFragments(dir)
	if err != nil {
		t.Fatalf("load fragments: %v", err)
	}
	if len(issues) > 0 {
		t.Fatalf("unexpected issues:\n%s", strings.Join(issues, "\n"))
	}
	if len(fragments) != 2 || fragments[0].fileName != "a-feature.md" || fragments[1].fileName != "b-fix.md" {
		t.Fatalf("unexpected fragments: %+v", fragments)
	}
}

func TestLoadFragmentsAcceptsTopicAndNumberedFileNames(t *testing.T) {
	dir := t.TempDir()
	fragmentDir := filepath.Join(dir, fragmentDirectory)
	if err := os.MkdirAll(fragmentDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(fragmentDir, "windows-panel-dpi.md"), "---\ntype: fix\n---\n\nEN: Fix DPI\nZH: 修复 DPI\n")
	writeFile(t, filepath.Join(fragmentDir, "1594-macos-url-pasteboard-capture.md"), "---\ntype: fix\n---\n\nEN: Capture URLs\nZH: 捕获链接\n")

	fragments, issues, err := loadFragments(dir)
	if err != nil {
		t.Fatalf("load fragments: %v", err)
	}
	if len(issues) > 0 {
		t.Fatalf("unexpected issues:\n%s", strings.Join(issues, "\n"))
	}
	if len(fragments) != 2 {
		t.Fatalf("expected 2 fragments, got %d", len(fragments))
	}
}

func TestLoadFragmentsRejectsInvalidFileName(t *testing.T) {
	names := []string{
		"Bad_Name.md",
		"windows--panel.md",
		"windows-panel-.md",
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			fragmentDir := filepath.Join(dir, fragmentDirectory)
			if err := os.MkdirAll(fragmentDir, 0o755); err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(fragmentDir, name), "---\ntype: feature\n---\n\nEN: Add A\nZH: 新增 A\n")

			_, issues, err := loadFragments(dir)
			if err != nil {
				t.Fatalf("load fragments: %v", err)
			}
			if !strings.Contains(strings.Join(issues, "\n"), "filename must be lowercase kebab-case") {
				t.Fatalf("expected filename issue, got:\n%s", strings.Join(issues, "\n"))
			}
		})
	}
}

func TestLoadFragmentsRequiresDirectory(t *testing.T) {
	_, _, err := loadFragments(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "missing changelog fragment directory") {
		t.Fatalf("expected missing directory error, got %v", err)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
