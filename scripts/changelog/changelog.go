package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	releaseHeading = regexp.MustCompile(`^## \[([^\]]+)\]\(([^)]+)\)(?: \(([^)]+)\))?$`)
	sectionHeading = regexp.MustCompile(`^### (.+)$`)
	listItem       = regexp.MustCompile(`^(?:[-*+] |\d+\. )`)
	markdownLink   = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
	enStatus       = regexp.MustCompile(`^(?:Unreleased|\d{4}-\d{2}-\d{2})$`)
	zhStatus       = regexp.MustCompile(`^(?:未发布|\d{4}-\d{2}-\d{2})$`)
)

var headingTranslations = map[string]string{
	"✨ Features":        "✨ 新功能",
	"🐛 Bug Fixes":       "🐛 问题修复",
	"⚡️ Performance":    "⚡️ 性能优化",
	"⏪ Reverts":         "⏪ 回退",
	"⚠️ Upgrade Notice": "⚠️ 升级说明",
}

var statusTranslations = map[string]string{"Unreleased": "未发布"}

type changelogRelease struct {
	version string
	url     string
	status  string
	body    []string
}

type changelogSection struct {
	title   string
	content []string
}

type contentUnit struct {
	kind  string
	links []linkPair
}

type linkPair struct {
	text string
	url  string
}

func runChangelog(root, version string) error {
	sourceReleases, err := parseReleases(filepath.Join(root, "CHANGELOG.md"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return &exitError{code: 1}
	}
	targetReleases, err := parseReleases(filepath.Join(root, "CHANGELOG.zh-CN.md"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return &exitError{code: 1}
	}

	issues := validateReleaseOrder(sourceReleases, targetReleases)
	var versions []string
	if version != "" {
		versions = []string{version}
	} else {
		for _, item := range sourceReleases {
			versions = append(versions, item.version)
		}
	}
	for _, item := range versions {
		source, err := findRelease(sourceReleases, item)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			return &exitError{code: 1}
		}
		target, err := findRelease(targetReleases, item)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			return &exitError{code: 1}
		}
		for _, issue := range validateRelease(source, target) {
			issues = append(issues, item+": "+issue)
		}
	}

	if len(issues) > 0 {
		for _, issue := range issues {
			fmt.Fprintf(os.Stderr, "error: %s\n", issue)
		}
		return &exitError{code: 1}
	}
	fmt.Printf("CHANGELOG files are synchronized for %s.\n", strings.Join(versions, ", "))
	return nil
}

func parseReleases(path string) ([]changelogRelease, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("missing changelog: %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read changelog %s: %w", path, err)
	}

	var releases []changelogRelease
	var current *changelogRelease
	for _, line := range splitLines(string(data)) {
		if match := releaseHeading.FindStringSubmatch(line); match != nil {
			if current != nil {
				releases = append(releases, *current)
			}
			current = &changelogRelease{
				version: match[1],
				url:     match[2],
				status:  strings.TrimSpace(match[3]),
			}
			continue
		}
		if current != nil {
			current.body = append(current.body, line)
		}
	}
	if current != nil {
		releases = append(releases, *current)
	}
	if len(releases) == 0 {
		return nil, fmt.Errorf("no release sections found in %s", path)
	}
	return releases, nil
}

func splitLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.Split(text, "\n")
}

func findRelease(releases []changelogRelease, version string) (changelogRelease, error) {
	var matches []changelogRelease
	for _, item := range releases {
		if item.version == version {
			matches = append(matches, item)
		}
	}
	if len(matches) == 0 {
		return changelogRelease{}, fmt.Errorf("release %s is missing", version)
	}
	if len(matches) > 1 {
		return changelogRelease{}, fmt.Errorf("release %s appears %d times", version, len(matches))
	}
	return matches[0], nil
}

func parseSections(item changelogRelease) ([]string, []changelogSection) {
	var preamble []string
	var sections []changelogSection
	var title string
	var content []string
	hasTitle := false

	flush := func() {
		if hasTitle {
			sections = append(sections, changelogSection{title: title, content: content})
		}
	}
	for _, line := range item.body {
		if match := sectionHeading.FindStringSubmatch(line); match != nil {
			flush()
			title = match[1]
			content = nil
			hasTitle = true
			continue
		}
		if hasTitle {
			content = append(content, line)
		} else {
			preamble = append(preamble, line)
		}
	}
	flush()
	return preamble, sections
}

func contentUnits(lines []string) []contentUnit {
	var units []contentUnit
	var paragraph []string

	flushParagraph := func() {
		if len(paragraph) == 0 {
			return
		}
		parts := make([]string, len(paragraph))
		for index, part := range paragraph {
			parts[index] = strings.TrimSpace(part)
		}
		units = append(units, contentUnit{kind: "paragraph", links: findLinks(strings.Join(parts, " "))})
		paragraph = nil
	}
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			flushParagraph()
			continue
		}
		if listItem.MatchString(line) {
			flushParagraph()
			units = append(units, contentUnit{kind: "list", links: findLinks(line)})
			continue
		}
		paragraph = append(paragraph, line)
	}
	flushParagraph()
	return units
}

func findLinks(text string) []linkPair {
	matches := markdownLink.FindAllStringSubmatch(text, -1)
	links := make([]linkPair, 0, len(matches))
	for _, match := range matches {
		links = append(links, linkPair{text: match[1], url: match[2]})
	}
	return links
}

func compareUnits(label string, source, target []string) []string {
	sourceUnits := contentUnits(source)
	targetUnits := contentUnits(target)
	if len(sourceUnits) != len(targetUnits) {
		return []string{fmt.Sprintf(
			"%s: content unit count differs (%d != %d)",
			label, len(sourceUnits), len(targetUnits),
		)}
	}

	var issues []string
	for index := range sourceUnits {
		sourceUnit := sourceUnits[index]
		targetUnit := targetUnits[index]
		if sourceUnit.kind != targetUnit.kind {
			issues = append(issues, fmt.Sprintf(
				"%s item %d: content kind differs (%s != %s)",
				label, index+1, sourceUnit.kind, targetUnit.kind,
			))
		}
		if !slices.Equal(sourceUnit.links, targetUnit.links) {
			issues = append(issues, fmt.Sprintf("%s item %d: Markdown links differ", label, index+1))
		}
	}
	return issues
}

func validateStatus(source, target changelogRelease) []string {
	if source.status == "" && target.status == "" {
		if source.version != "Unreleased" || target.version != "Unreleased" {
			return []string{"release status is missing"}
		}
		return nil
	}
	if source.version == "Unreleased" || target.version == "Unreleased" {
		return []string{"Unreleased heading must not include a status"}
	}
	var issues []string
	if !enStatus.MatchString(source.status) {
		issues = append(issues, fmt.Sprintf(
			"release status must be Unreleased or YYYY-MM-DD, found %s", pyQuote(source.status),
		))
	}
	if !zhStatus.MatchString(target.status) {
		issues = append(issues, fmt.Sprintf(
			"Chinese release status must be 未发布 or YYYY-MM-DD, found %s", pyQuote(target.status),
		))
	}

	expected, ok := statusTranslations[source.status]
	if !ok {
		expected = source.status
	}
	if target.status != expected {
		issues = append(issues, fmt.Sprintf(
			"release status differs (%s != %s, expected %s)",
			source.status, target.status, expected,
		))
	}
	return issues
}

func validateRelease(source, target changelogRelease) []string {
	var issues []string
	if source.url != target.url {
		issues = append(issues, fmt.Sprintf("compare URL differs (%s != %s)", source.url, target.url))
	}
	issues = append(issues, validateStatus(source, target)...)

	sourcePreamble, sourceSections := parseSections(source)
	targetPreamble, targetSections := parseSections(target)
	issues = append(issues, compareUnits("release preamble", sourcePreamble, targetPreamble)...)

	if len(sourceSections) != len(targetSections) {
		issues = append(issues, fmt.Sprintf(
			"section count differs (%d != %d)", len(sourceSections), len(targetSections),
		))
		return issues
	}
	for index := range sourceSections {
		sourceSection := sourceSections[index]
		targetSection := targetSections[index]
		if expected, ok := headingTranslations[sourceSection.title]; ok && targetSection.title != expected {
			issues = append(issues, fmt.Sprintf(
				"section %d: expected heading %s, found %s",
				index+1, pyQuote(expected), pyQuote(targetSection.title),
			))
		}
		label := fmt.Sprintf("section %d (%s)", index+1, sourceSection.title)
		issues = append(issues, compareUnits(label, sourceSection.content, targetSection.content)...)
	}
	return issues
}

func validateReleaseOrder(source, target []changelogRelease) []string {
	sourceVersions := make([]string, len(source))
	for index, item := range source {
		sourceVersions[index] = item.version
	}
	targetVersions := make([]string, len(target))
	for index, item := range target {
		targetVersions[index] = item.version
	}
	if slices.Equal(sourceVersions, targetVersions) {
		return nil
	}
	return []string{fmt.Sprintf(
		"release order differs (%s != %s)",
		strings.Join(sourceVersions, ", "), strings.Join(targetVersions, ", "),
	)}
}

func pyQuote(value string) string {
	if strings.Contains(value, "'") && !strings.Contains(value, `"`) {
		return `"` + value + `"`
	}
	return "'" + strings.ReplaceAll(value, "'", `\'`) + "'"
}
