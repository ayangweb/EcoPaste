package presentation

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
)

// FilePreviewEntryLimit bounds how many file entries a row or preview expands.
const FilePreviewEntryLimit = 64

// FileEntry is the filesystem metadata shown for one captured file path.
type FileEntry struct {
	Path    string
	Name    string
	IsDir   bool
	IsImage bool
	Exists  bool
	Size    int64
}

// DescribeFileEntries reads the metadata the list and preview need. When a
// path is gone, the file_types hint preserved at capture time still lets
// the UI distinguish a folder from a file.
func DescribeFileEntries(paths []string, types *string, limit int) []FileEntry {
	count := len(paths)
	if limit > 0 && count > limit {
		count = limit
	}
	entries := make([]FileEntry, 0, count)
	var typeHints []string
	typeHintsLoaded := false
	for index, path := range paths[:count] {
		entry := FileEntry{Path: path, Name: filepath.Base(path)}
		info, err := os.Stat(path)
		if err == nil {
			entry.Exists = true
			entry.IsDir = info.IsDir()
			if !entry.IsDir {
				entry.Size = info.Size()
			}
		} else {
			if !typeHintsLoaded {
				if types != nil {
					if count < len(paths) {
						// Keep the undisplayed tail separate from the last visible hint.
						typeHints = strings.SplitN(*types, ",", count+1)
					} else {
						typeHints = strings.Split(*types, ",")
					}
				}
				typeHintsLoaded = true
			}
			entry.IsDir = index < len(typeHints) && typeHints[index] == "d"
		}
		entry.IsImage = !entry.IsDir && IsImageFile(path)
		entries = append(entries, entry)
	}
	return entries
}

// FileEntryLabel names an entry's type or missing state.
func FileEntryLabel(entry FileEntry) string {
	switch {
	case !entry.Exists:
		return i18n.T(i18n.FileMissing)
	case entry.IsDir:
		return i18n.T(i18n.FileFolder)
	case entry.IsImage:
		return i18n.T(i18n.KindImage)
	default:
		ext := strings.TrimPrefix(filepath.Ext(entry.Name), ".")
		if ext == "" {
			return i18n.T(i18n.KindFiles)
		}
		return strings.ToUpper(ext)
	}
}

// FileEntryDetail is the type label plus the size for existing files.
func FileEntryDetail(entry FileEntry) string {
	label := FileEntryLabel(entry)
	if !entry.Exists || entry.IsDir {
		return label
	}
	var detail strings.Builder
	detail.Grow(len(label) + 16)
	detail.WriteString(label)
	detail.WriteString(" · ")
	detail.WriteString(FormatBytes(entry.Size))
	return detail.String()
}

// FileSummary is the compact metadata shown below a file row.
func FileSummary(entries []FileEntry, total int) string {
	if total <= 0 {
		return ""
	}
	if total == 1 && len(entries) == 1 {
		return FileEntryDetail(entries[0])
	}
	summary := i18n.Tf(i18n.FileSummaryCount, total)
	if total == len(entries) {
		missing := 0
		for _, entry := range entries {
			if !entry.Exists {
				missing++
			}
		}
		if missing > 0 {
			summary += i18n.Tf(i18n.FileSummaryMissing, missing)
		}
	}
	return summary
}

// FilePreviewText lays out file metadata in the native text preview. It
// keeps every path visible while marking missing files explicitly.
func FilePreviewText(entries []FileEntry, total int) string {
	var preview strings.Builder
	estimated := 0
	for _, entry := range entries {
		estimated += len(entry.Name) + len(entry.Path) + 34
	}
	if total > len(entries) {
		estimated += 64
	}
	preview.Grow(estimated)
	for _, entry := range entries {
		preview.WriteString(entry.Name)
		preview.WriteString(" · ")
		preview.WriteString(FileEntryDetail(entry))
		preview.WriteString("\n")
		preview.WriteString(entry.Path)
		preview.WriteString("\n\n")
	}
	if total > len(entries) {
		preview.WriteString(i18n.Tf(i18n.FilePreviewTruncated, len(entries), total))
	}
	return strings.TrimRight(preview.String(), "\n")
}

// IsImageFile reports whether path has a previewable image extension.
func IsImageFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".png", ".gif", ".bmp", ".ico", ".svg", ".tif",
		".jpeg", ".webp", ".avif", ".tiff", ".heic", ".apng":
		return true
	default:
		return false
	}
}
