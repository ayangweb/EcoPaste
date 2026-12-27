package app

import "github.com/ayangweb/EcoPaste/internal/presentation"

const filePreviewEntryLimit = presentation.FilePreviewEntryLimit

type fileEntry = presentation.FileEntry

// describeFileEntries reads the metadata the list and preview need. When a
// path is gone, the file_types hint preserved at capture time still lets
// the UI distinguish a folder from a file.
func describeFileEntries(paths []string, types *string, limit int) []fileEntry {
	return presentation.DescribeFileEntries(paths, types, limit)
}

func fileEntryLabel(entry fileEntry) string {
	return presentation.FileEntryLabel(entry)
}

// fileEntryDetail is the type label plus the size for existing files.
func fileEntryDetail(entry fileEntry) string {
	return presentation.FileEntryDetail(entry)
}

// fileSummary is the compact metadata shown below a file row.
func fileSummary(entries []fileEntry, total int) string {
	return presentation.FileSummary(entries, total)
}

// filePreviewText lays out file metadata in the native text preview. It
// keeps every path visible while marking missing files explicitly.
func filePreviewText(entries []fileEntry, total int) string {
	return presentation.FilePreviewText(entries, total)
}

func isImageFile(path string) bool {
	return presentation.IsImageFile(path)
}
