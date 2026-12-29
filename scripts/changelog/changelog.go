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
	releaseHeading   = regexp.MustCompile(`^## \[([^\]]+)\]\(([^)]+)\)(?: \(([^)]+)\))?$`)
	sectionHeading   = regexp.MustCompile(`^### (.+)$`)
	listItem         = regexp.MustCompile(`^(?:[-*+] |\d+\. )`)
	commitPrefix     = regexp.MustCompile(`^(?:[-*+] |\d+\. )\s*(?:feat|fix|docs|chore|test|refactor|perf|build|ci|style|revert)(?:\([^)]*\))?!?:`)
	markdownLink     = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
	releaseStatus    = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	githubUsername   = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,37}[A-Za-z0-9])?$`)
	entryAttribution = regexp.MustCompile(
		`^(.*?)(?: - by @([A-Za-z0-9-]+))?` +
			`(?: in (https://github\.com/([A-Za-z0-9-]+)/([A-Za-z0-9._-]+)/pull/(\d+)))?` +
			` \(\[([0-9a-f]{5,40})\]\((https://github\.com/([A-Za-z0-9-]+)/([A-Za-z0-9._-]+)/commit/([0-9a-f]{40}))\)\)$`)
	attributionAttempt = regexp.MustCompile(
		`(?:\s-\sby\s@|\sin\shttps://github\.com/|\]\(https://github\.com/|https://github\.com/[^)\s]+/(?:pull|commit)/)`)
)

var changeSections = map[string]bool{
	"✨ Features":     true,
	"🐛 Bug Fixes":    true,
	"⚡️ Performance": true,
	"⏪ Reverts":      true,
}

var headingTranslations = map[string]string{
	"✨ Features":        "✨ 新功能",
	"🐛 Bug Fixes":       "🐛 问题修复",
	"⚡️ Performance":    "⚡️ 性能优化",
	"⏪ Reverts":         "⏪ 回退",
	"⚠️ Upgrade Notice": "⚠️ 升级说明",
}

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
	kind        string
	links       []linkPair
	attribution string
}

type linkPair struct {
	text string
	url  string
}

func runChangelog(root, version string) error {
	issues, err := collectChangelogIssues(root, version)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return &exitError{code: 1}
	}
	if len(issues) > 0 {
		for _, issue := range issues {
			fmt.Fprintf(os.Stderr, "error: %s\n", issue)
		}
		return &exitError{code: 1}
	}
	if version == "" {
		fmt.Println("CHANGELOG files and changelog.d fragments are valid.")
		return nil
	}
	fmt.Printf("CHANGELOG files are synchronized for %s.\n", version)
	return nil
}

func collectChangelogIssues(root, version string) ([]string, error) {
	sourceReleases, err := parseReleases(filepath.Join(root, "CHANGELOG.md"))
	if err != nil {
		return nil, err
	}
	targetReleases, err := parseReleases(filepath.Join(root, "CHANGELOG.zh-CN.md"))
	if err != nil {
		return nil, err
	}

	issues := validateReleaseOrder(sourceReleases, targetReleases)
	issues = append(issues, validateChangelogReleases(sourceReleases, targetReleases, version)...)
	if version == "" {
		issues = append(issues, validateFragments(root)...)
	}
	return issues, nil
}

func validateChangelogReleases(sourceReleases, targetReleases []changelogRelease, version string) []string {
	var issues []string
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
			issues = append(issues, err.Error())
			continue
		}
		target, err := findRelease(targetReleases, item)
		if err != nil {
			issues = append(issues, err.Error())
			continue
		}
		for _, issue := range validateRelease(source, target) {
			issues = append(issues, item+": "+issue)
		}
	}
	return issues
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
	return parseChangelog(path, string(data))
}

func parseChangelog(path, text string) ([]changelogRelease, error) {
	var releases []changelogRelease
	var current *changelogRelease
	for _, line := range splitLines(text) {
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

func hasChangelogContent(lines []string) bool {
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			return true
		}
	}
	return false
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
			units = append(units, contentUnit{kind: "list", links: findLinks(line), attribution: attributionSignature(line)})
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
		if sourceUnit.attribution != targetUnit.attribution {
			issues = append(issues, fmt.Sprintf("%s item %d: attribution differs", label, index+1))
		}
	}
	return issues
}

func validateStatus(source, target changelogRelease) []string {
	if source.version == "Unreleased" || target.version == "Unreleased" {
		if source.status != "" || target.status != "" {
			return []string{"Unreleased heading must not include a status"}
		}
		return nil
	}
	if source.status == "" || target.status == "" {
		return []string{"release status is missing"}
	}
	var issues []string
	if !releaseStatus.MatchString(source.status) {
		issues = append(issues, fmt.Sprintf(
			"release status must be YYYY-MM-DD, found %s", pyQuote(source.status),
		))
	}
	if !releaseStatus.MatchString(target.status) {
		issues = append(issues, fmt.Sprintf(
			"Chinese release status must be YYYY-MM-DD, found %s", pyQuote(target.status),
		))
	}
	if target.status != source.status {
		issues = append(issues, fmt.Sprintf(
			"release status differs (%s != %s)", source.status, target.status,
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
	if source.version == "Unreleased" {
		if hasChangelogContent(source.body) {
			issues = append(issues, "Unreleased section must stay empty; add a fragment under changelog.d instead")
		}
		if hasChangelogContent(target.body) {
			issues = append(issues, "Chinese Unreleased section must stay empty; add a fragment under changelog.d instead")
		}
	}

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
		issues = append(issues, validateEntryPrefixes(label, sourceSection.content, targetSection.content)...)
		if changeSections[sourceSection.title] {
			requireAttribution := source.version != "Unreleased"
			issues = append(issues, validateChangeEntries(label, sourceSection.content, requireAttribution)...)
			issues = append(issues, validateChangeEntries(label+" (zh-CN)", targetSection.content, requireAttribution)...)
		}
	}
	return issues
}

func validateEntryPrefixes(label string, contents ...[]string) []string {
	for _, content := range contents {
		for _, line := range content {
			if listItem.MatchString(line) && commitPrefix.MatchString(line) {
				return []string{fmt.Sprintf(
					"%s: changelog entries must not use a Conventional Commits prefix", label,
				)}
			}
		}
	}
	return nil
}

func validateChangeEntries(label string, content []string, requireAttribution bool) []string {
	var issues []string
	for _, line := range content {
		if !listItem.MatchString(line) {
			continue
		}
		body := listItem.ReplaceAllString(line, "")
		if issue := validateChangeEntry(body, requireAttribution); issue != "" {
			issues = append(issues, fmt.Sprintf("%s: %s", label, issue))
		}
	}
	return issues
}

func validateChangeEntry(body string, requireAttribution bool) string {
	match := entryAttribution.FindStringSubmatch(body)
	if match == nil {
		if !requireAttribution && !attributionAttempt.MatchString(body) {
			if strings.TrimSpace(body) == "" {
				return "change entry description is missing"
			}
			return ""
		}
		return "change entries must end with ` - by @username in https://github.com/<owner>/<repo>/pull/PR ([short](https://github.com/<owner>/<repo>/commit/<full>))`"
	}
	if strings.TrimSpace(match[1]) == "" {
		return "change entry description is missing"
	}

	author := match[2]
	prURL, prOwner, prRepo := match[3], match[4], match[5]
	shortHash, _, commitOwner, commitRepo, fullHash := match[7], match[8], match[9], match[10], match[11]

	if author != "" && !githubUsername.MatchString(author) {
		return fmt.Sprintf("contributor @%s is not a valid GitHub username", author)
	}
	if prURL != "" && (prOwner != commitOwner || prRepo != commitRepo) {
		return "PR URL must reference the same repository as the commit link"
	}
	if !strings.HasPrefix(fullHash, shortHash) {
		return fmt.Sprintf("short commit hash %s is not a prefix of %s", shortHash, fullHash)
	}
	return ""
}

func attributionSignature(line string) string {
	if !listItem.MatchString(line) {
		return ""
	}
	match := entryAttribution.FindStringSubmatch(listItem.ReplaceAllString(line, ""))
	if match == nil {
		return ""
	}
	return strings.Join([]string{match[2], match[3], match[7], match[11]}, "|")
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
