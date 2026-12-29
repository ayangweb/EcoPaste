package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var (
	releaseVersionPattern = regexp.MustCompile(`^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$`)
	releaseDatePattern    = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	compareHeadPattern    = regexp.MustCompile(`compare/[^)]*\.\.\.HEAD`)
	githubComparePattern  = regexp.MustCompile(`^https://github\.com/([^/]+)/([^/]+)/compare/`)
)

var releaseSectionOrder = []string{
	"✨ Features",
	"🐛 Bug Fixes",
	"⚡️ Performance",
	"⏪ Reverts",
	"⚠️ Upgrade Notice",
}

type releaseGit interface {
	addedCommit(relPath string) (string, error)
	commitTime(commit string) (int64, error)
	isAncestor(commit string) bool
}

type gitReleaseRepo struct {
	root string
}

func (g gitReleaseRepo) run(args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", g.root}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail != "" {
			return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), detail)
		}
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out)), nil
}

func (g gitReleaseRepo) addedCommit(relPath string) (string, error) {
	out, err := g.run("log", "--diff-filter=A", "--format=%H", "--", relPath)
	if err != nil {
		return "", err
	}
	if out == "" {
		return "", fmt.Errorf("fragment %s has no commit on the current branch; commit it before releasing", relPath)
	}
	return strings.Split(out, "\n")[0], nil
}

func (g gitReleaseRepo) commitTime(commit string) (int64, error) {
	out, err := g.run("show", "-s", "--format=%ct", commit)
	if err != nil {
		return 0, err
	}
	seconds, err := strconv.ParseInt(out, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse commit time for %s: %w", commit, err)
	}
	return seconds, nil
}

func (g gitReleaseRepo) isAncestor(commit string) bool {
	cmd := exec.Command("git", "-C", g.root, "merge-base", "--is-ancestor", commit, "HEAD")
	return cmd.Run() == nil
}

type attributionResolver func(commit string) (string, error)

func scriptAttributionResolver(root string) attributionResolver {
	script := filepath.Join(root, "scripts", "changelog-attribution.sh")
	return func(commit string) (string, error) {
		cmd := exec.Command("bash", script, commit)
		cmd.Dir = root
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("resolve attribution for %s: %v: %s", commit, err, strings.TrimSpace(stderr.String()))
		}
		suffix := strings.TrimSpace(string(out))
		if suffix == "" {
			return "", fmt.Errorf("resolve attribution for %s: empty result", commit)
		}
		return suffix, nil
	}
}

type releaseEntry struct {
	fragment    changelogFragment
	commit      string
	commitTime  int64
	attribution string
}

func runRelease(root string, opts cliOptions) error {
	return foldRelease(root, opts, gitReleaseRepo{root: root}, scriptAttributionResolver(root), time.Now())
}

func foldRelease(root string, opts cliOptions, git releaseGit, resolve attributionResolver, now time.Time) error {
	version := strings.TrimPrefix(strings.TrimSpace(opts.release), "v")
	if !releaseVersionPattern.MatchString(version) {
		return fmt.Errorf("invalid release version %q", opts.release)
	}
	date := strings.TrimSpace(opts.date)
	if date == "" {
		date = now.Format("2006-01-02")
	}
	if !releaseDatePattern.MatchString(date) {
		return fmt.Errorf("invalid release date %q: expected YYYY-MM-DD", date)
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return fmt.Errorf("invalid release date %q: %w", date, err)
	}

	issues, err := collectChangelogIssues(root, "")
	if err != nil {
		return err
	}
	if len(issues) > 0 {
		return fmt.Errorf("changelog validation failed:\n%s", strings.Join(issues, "\n"))
	}

	fragments, fragmentIssues, err := loadFragments(root)
	if err != nil {
		return err
	}
	if len(fragmentIssues) > 0 {
		return fmt.Errorf("invalid changelog fragments:\n%s", strings.Join(fragmentIssues, "\n"))
	}
	if len(fragments) == 0 {
		return errors.New("no changelog fragments found in changelog.d")
	}

	sourcePath := filepath.Join(root, "CHANGELOG.md")
	targetPath := filepath.Join(root, "CHANGELOG.zh-CN.md")
	sourceData, err := os.ReadFile(sourcePath)
	if err != nil {
		return fmt.Errorf("read CHANGELOG.md: %w", err)
	}
	targetData, err := os.ReadFile(targetPath)
	if err != nil {
		return fmt.Errorf("read CHANGELOG.zh-CN.md: %w", err)
	}
	sourceReleases, err := parseChangelog(sourcePath, string(sourceData))
	if err != nil {
		return err
	}
	targetReleases, err := parseChangelog(targetPath, string(targetData))
	if err != nil {
		return err
	}
	if _, err := findRelease(sourceReleases, version); err == nil {
		return fmt.Errorf("CHANGELOG.md already contains release %s", version)
	}
	if _, err := findRelease(targetReleases, version); err == nil {
		return fmt.Errorf("CHANGELOG.zh-CN.md already contains release %s", version)
	}
	unreleased, err := findRelease(sourceReleases, "Unreleased")
	if err != nil {
		return fmt.Errorf("CHANGELOG.md is missing the Unreleased section: %w", err)
	}
	repo, err := repositoryFromCompareURL(unreleased.url)
	if err != nil {
		return err
	}

	entries, err := resolveReleaseEntries(fragments, git, resolve)
	if err != nil {
		return err
	}
	releaseURL := fmt.Sprintf("https://github.com/%s/releases/tag/v%s", repo, version)
	enSection, zhSection := renderReleaseSections(version, date, releaseURL, entries)
	if strings.TrimSpace(enSection) == "" {
		return errors.New("no changelog entries to release")
	}

	newSource, err := insertReleaseSection(string(sourceData), version, enSection)
	if err != nil {
		return fmt.Errorf("update CHANGELOG.md: %w", err)
	}
	newTarget, err := insertReleaseSection(string(targetData), version, zhSection)
	if err != nil {
		return fmt.Errorf("update CHANGELOG.zh-CN.md: %w", err)
	}
	newSourceReleases, err := parseChangelog(sourcePath, newSource)
	if err != nil {
		return err
	}
	newTargetReleases, err := parseChangelog(targetPath, newTarget)
	if err != nil {
		return err
	}
	if issues := validateReleaseOrder(newSourceReleases, newTargetReleases); len(issues) > 0 {
		return fmt.Errorf("generated changelogs are inconsistent:\n%s", strings.Join(issues, "\n"))
	}
	if issues := validateChangelogReleases(newSourceReleases, newTargetReleases, version); len(issues) > 0 {
		return fmt.Errorf("generated release is invalid:\n%s", strings.Join(issues, "\n"))
	}

	if opts.dryRun {
		fmt.Printf("Preview for %s (%s):\n\n--- CHANGELOG.md ---\n%s\n\n--- CHANGELOG.zh-CN.md ---\n%s\n", version, date, enSection, zhSection)
		return nil
	}
	if err := os.WriteFile(sourcePath, []byte(newSource), 0o644); err != nil {
		return fmt.Errorf("write CHANGELOG.md: %w", err)
	}
	if err := os.WriteFile(targetPath, []byte(newTarget), 0o644); err != nil {
		return fmt.Errorf("write CHANGELOG.zh-CN.md: %w", err)
	}
	for _, fragment := range fragments {
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(fragment.path))); err != nil {
			return fmt.Errorf("remove consumed fragment %s: %w", fragment.path, err)
		}
	}
	fmt.Printf("Folded %d changelog fragment(s) into release %s (%s).\n", len(fragments), version, date)
	return nil
}

func repositoryFromCompareURL(url string) (string, error) {
	match := githubComparePattern.FindStringSubmatch(url)
	if match == nil {
		return "", fmt.Errorf("cannot resolve repository from Unreleased compare URL %q", url)
	}
	return match[1] + "/" + match[2], nil
}

func resolveReleaseEntries(fragments []changelogFragment, git releaseGit, resolve attributionResolver) ([]releaseEntry, error) {
	entries := make([]releaseEntry, 0, len(fragments))
	for _, fragment := range fragments {
		commit := fragment.commit
		if commit == "" {
			found, err := git.addedCommit(fragment.path)
			if err != nil {
				return nil, err
			}
			commit = found
		}
		if !git.isAncestor(commit) {
			return nil, fmt.Errorf("fragment %s references commit %s that is not in the current branch history", fragment.path, commit)
		}
		seconds, err := git.commitTime(commit)
		if err != nil {
			return nil, fmt.Errorf("fragment %s: %w", fragment.path, err)
		}
		attribution := ""
		if changeSections[fragment.section] {
			attribution, err = resolve(commit)
			if err != nil {
				return nil, fmt.Errorf("fragment %s: %w", fragment.path, err)
			}
			if strings.TrimSpace(attribution) == "" {
				return nil, fmt.Errorf("fragment %s: empty attribution for commit %s", fragment.path, commit)
			}
		}
		entries = append(entries, releaseEntry{
			fragment:    fragment,
			commit:      commit,
			commitTime:  seconds,
			attribution: strings.TrimSpace(attribution),
		})
	}
	slices.SortStableFunc(entries, func(a, b releaseEntry) int {
		if a.commitTime != b.commitTime {
			if a.commitTime < b.commitTime {
				return -1
			}
			return 1
		}
		return strings.Compare(a.fragment.fileName, b.fragment.fileName)
	})
	return entries, nil
}

func renderReleaseSections(version, date, releaseURL string, entries []releaseEntry) (string, string) {
	groups := map[string][]releaseEntry{}
	for _, entry := range entries {
		groups[entry.fragment.section] = append(groups[entry.fragment.section], entry)
	}
	heading := fmt.Sprintf("## [%s](%s) (%s)", version, releaseURL, date)
	enBody := renderReleaseBody(groups, "en")
	zhBody := renderReleaseBody(groups, "zh")
	if enBody == "" {
		return "", ""
	}
	return heading + "\n\n" + enBody, heading + "\n\n" + zhBody
}

func renderReleaseBody(groups map[string][]releaseEntry, language string) string {
	var blocks []string
	for _, section := range releaseSectionOrder {
		entries := groups[section]
		if len(entries) == 0 {
			continue
		}
		heading := section
		if language == "zh" {
			heading = headingTranslations[section]
		}
		lines := []string{"### " + heading}
		for _, entry := range entries {
			text := entry.fragment.en
			if language == "zh" {
				text = entry.fragment.zh
			}
			item := "* " + text
			if entry.attribution != "" {
				item += " " + entry.attribution
			}
			lines = append(lines, "", item)
		}
		blocks = append(blocks, strings.Join(lines, "\n"))
	}
	return strings.Join(blocks, "\n\n")
}

func insertReleaseSection(original, version, releaseSection string) (string, error) {
	lines := splitLines(original)
	unreleasedIndex := -1
	for index, line := range lines {
		match := releaseHeading.FindStringSubmatch(line)
		if match != nil && match[1] == "Unreleased" {
			unreleasedIndex = index
			break
		}
	}
	if unreleasedIndex == -1 {
		return "", errors.New("Unreleased heading is missing")
	}
	unreleasedMatch := releaseHeading.FindStringSubmatch(lines[unreleasedIndex])
	newCompareURL := compareHeadPattern.ReplaceAllString(unreleasedMatch[2], "compare/v"+version+"...HEAD")
	if newCompareURL == unreleasedMatch[2] {
		return "", fmt.Errorf("Unreleased compare URL %q must end with ...HEAD", unreleasedMatch[2])
	}
	updatedUnreleased := strings.Replace(lines[unreleasedIndex], unreleasedMatch[2], newCompareURL, 1)

	nextIndex := len(lines)
	for index := unreleasedIndex + 1; index < len(lines); index++ {
		if releaseHeading.MatchString(lines[index]) {
			nextIndex = index
			break
		}
		if strings.TrimSpace(lines[index]) != "" {
			return "", errors.New("Unreleased section must be empty before folding fragments")
		}
	}

	prefix := append(append([]string{}, lines[:unreleasedIndex]...), updatedUnreleased)
	var builder strings.Builder
	builder.WriteString(strings.Join(prefix, "\n"))
	builder.WriteString("\n\n")
	builder.WriteString(releaseSection)
	builder.WriteString("\n\n")
	if nextIndex < len(lines) {
		builder.WriteString(strings.Join(lines[nextIndex:], "\n"))
	}
	result := builder.String()
	if !strings.HasSuffix(result, "\n") {
		result += "\n"
	}
	return result, nil
}
