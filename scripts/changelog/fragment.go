package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const fragmentDirectory = "changelog.d"

var (
	fragmentFileName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*\.md$`)
	fragmentCommit   = regexp.MustCompile(`^[0-9a-f]{40}$`)
	fragmentTypes    = map[string]string{
		"feature": "✨ Features",
		"fix":     "🐛 Bug Fixes",
		"perf":    "⚡️ Performance",
		"revert":  "⏪ Reverts",
		"upgrade": "⚠️ Upgrade Notice",
	}
	fragmentTypeOrder = []string{"feature", "fix", "perf", "revert", "upgrade"}
)

type changelogFragment struct {
	path     string
	fileName string
	kind     string
	section  string
	en       string
	zh       string
	commit   string
}

func validateFragments(root string) []string {
	_, issues, err := loadFragments(root)
	if err != nil {
		return []string{err.Error()}
	}
	return issues
}

func loadFragments(root string) ([]changelogFragment, []string, error) {
	dir := filepath.Join(root, fragmentDirectory)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, fmt.Errorf("missing changelog fragment directory: %s", fragmentDirectory)
		}
		return nil, nil, fmt.Errorf("read changelog fragment directory: %w", err)
	}

	var fragments []changelogFragment
	var issues []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasPrefix(name, ".") || name == "README.md" {
			continue
		}
		rel := filepath.ToSlash(filepath.Join(fragmentDirectory, name))
		if !fragmentFileName.MatchString(name) {
			issues = append(issues, fmt.Sprintf("%s: fragment filename must be lowercase kebab-case ending in .md (e.g. windows-panel-dpi.md)", rel))
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			issues = append(issues, fmt.Sprintf("%s: read fragment: %v", rel, err))
			continue
		}
		fragment, fileIssues := parseFragment(rel, name, string(data))
		if len(fileIssues) > 0 {
			issues = append(issues, fileIssues...)
			continue
		}
		fragments = append(fragments, fragment)
	}
	slices.SortFunc(fragments, func(a, b changelogFragment) int {
		return strings.Compare(a.fileName, b.fileName)
	})
	return fragments, issues, nil
}

func parseFragment(rel, name, data string) (changelogFragment, []string) {
	fragment := changelogFragment{path: rel, fileName: name}
	lines := splitLines(data)
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return fragment, []string{rel + ": fragment must start with a --- front matter block"}
	}
	closing := -1
	for index := 1; index < len(lines); index++ {
		if strings.TrimSpace(lines[index]) == "---" {
			closing = index
			break
		}
	}
	if closing == -1 {
		return fragment, []string{rel + ": front matter block is not closed with ---"}
	}

	var issues []string
	seenKeys := map[string]bool{}
	for _, raw := range lines[1:closing] {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			issues = append(issues, fmt.Sprintf("%s: invalid front matter line %q", rel, line))
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if seenKeys[key] {
			issues = append(issues, fmt.Sprintf("%s: duplicate front matter key %q", rel, key))
			continue
		}
		seenKeys[key] = true
		switch key {
		case "type":
			section, ok := fragmentTypes[value]
			if !ok {
				issues = append(issues, fmt.Sprintf(
					"%s: unknown fragment type %q (expected %s)",
					rel, value, strings.Join(fragmentTypeOrder, ", "),
				))
				continue
			}
			fragment.kind = value
			fragment.section = section
		case "commit":
			if !fragmentCommit.MatchString(value) {
				issues = append(issues, fmt.Sprintf("%s: commit must be a full 40-character lowercase SHA", rel))
				continue
			}
			fragment.commit = value
		default:
			issues = append(issues, fmt.Sprintf("%s: unknown front matter key %q", rel, key))
		}
	}
	if !seenKeys["type"] {
		issues = append(issues, fmt.Sprintf("%s: front matter must set type", rel))
	}

	body := lines[closing+1:]
	field := ""
	seenFields := map[string]bool{}
	var enParts, zhParts []string
	for _, raw := range body {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "EN:") {
			if seenFields["en"] {
				issues = append(issues, fmt.Sprintf("%s: duplicate EN field", rel))
				continue
			}
			seenFields["en"] = true
			field = "en"
			enParts = append(enParts, strings.TrimSpace(strings.TrimPrefix(line, "EN:")))
			continue
		}
		if strings.HasPrefix(line, "ZH:") {
			if seenFields["zh"] {
				issues = append(issues, fmt.Sprintf("%s: duplicate ZH field", rel))
				continue
			}
			seenFields["zh"] = true
			field = "zh"
			zhParts = append(zhParts, strings.TrimSpace(strings.TrimPrefix(line, "ZH:")))
			continue
		}
		if line == "" {
			continue
		}
		switch field {
		case "en":
			enParts = append(enParts, line)
		case "zh":
			zhParts = append(zhParts, line)
		default:
			issues = append(issues, fmt.Sprintf("%s: unexpected content before EN and ZH fields", rel))
		}
	}
	fragment.en = joinFragmentParts(enParts)
	fragment.zh = joinFragmentParts(zhParts)
	if !seenFields["en"] || fragment.en == "" {
		issues = append(issues, fmt.Sprintf("%s: EN description is missing", rel))
	}
	if !seenFields["zh"] || fragment.zh == "" {
		issues = append(issues, fmt.Sprintf("%s: ZH description is missing", rel))
	}
	if fragment.en != "" {
		issues = append(issues, validateFragmentDescription(rel+" EN", fragment.en)...)
	}
	if fragment.zh != "" {
		issues = append(issues, validateFragmentDescription(rel+" ZH", fragment.zh)...)
	}
	if fragment.en != "" && fragment.zh != "" && !slices.Equal(findLinks(fragment.en), findLinks(fragment.zh)) {
		issues = append(issues, fmt.Sprintf("%s: Markdown links differ between EN and ZH", rel))
	}
	return fragment, issues
}

func joinFragmentParts(parts []string) string {
	var kept []string
	for _, part := range parts {
		if part != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, " ")
}

func validateFragmentDescription(label, text string) []string {
	var issues []string
	if listItem.MatchString(text) {
		issues = append(issues, fmt.Sprintf("%s: description must not start with a list marker", label))
	}
	if commitPrefix.MatchString("- " + text) {
		issues = append(issues, fmt.Sprintf("%s: description must not use a Conventional Commits prefix", label))
	}
	if attributionAttempt.MatchString(text) {
		issues = append(issues, fmt.Sprintf("%s: description must not include attribution or GitHub PR/commit links", label))
	}
	return issues
}
