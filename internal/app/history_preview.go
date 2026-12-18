package app

import (
	"context"
	"strings"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

var fullDiskAccessGranted = macos.FullDiskAccessGranted

func (m *historyModel) Preview(ctx context.Context, id string) (presentation.HistoryPreview, error) {
	cfg := m.clipboardConfig()
	item, err := m.item(ctx, id)
	if err != nil {
		return presentation.HistoryPreview{}, err
	}
	redact := item.IsSensitive && cfg.Sensitive.RedactsSecrets()
	preview := presentation.HistoryPreview{Enabled: true, Kind: string(item.Kind)}
	switch item.Kind {
	case database.KindImage:
		m.fillImagePreview(&preview, item)
	case database.KindFiles:
		m.fillFilesPreview(ctx, &preview, item)
	default:
		preview.Meta = previewMeta(item, "")
		fillTextPreview(&preview, item, redact)
	}
	return preview, nil
}

func (m *historyModel) fillImagePreview(preview *presentation.HistoryPreview, item *database.Item) {
	preview.Title = i18n.T(i18n.PreviewTitleImage)
	leading := ""
	if item.Width != nil && item.Height != nil {
		leading = i18n.Tf(i18n.ImageSizeTitle, *item.Width, *item.Height)
	}
	preview.Meta = previewMeta(item, leading)
	preview.ImagePath = m.runtime.images.OriginPath(item.Content)
}

func (m *historyModel) fillFilesPreview(ctx context.Context, preview *presentation.HistoryPreview, item *database.Item) {
	files := clipboard.DecodeFiles(item.Content)
	entries := describeFileEntries(files, item.FileTypes, filePreviewEntryLimit)
	preview.Title = i18n.T(i18n.PreviewTitleFiles)
	preview.Meta = previewMeta(item, fileSummary(entries, len(files)))
	preview.Text = filePreviewText(entries, len(files))
	fileList := &presentation.FilePreviewList{Files: make([]presentation.HistoryFile, 0, len(entries))}
	for _, entry := range entries {
		file := presentation.HistoryFile{
			Name:    entry.Name,
			Path:    entry.Path,
			Detail:  fileEntryDetail(entry),
			IsDir:   entry.IsDir,
			IsImage: entry.IsImage,
			Missing: !entry.Exists,
		}
		if m.runtime.fileIconCache != nil {
			file.IconPath = m.runtime.fileIconCache.Path(ctx, entry.Path, entry.IsDir)
		}
		fileList.Files = append(fileList.Files, file)
	}
	if len(entries) < len(files) {
		fileList.Note = i18n.Tf(i18n.FilePreviewTruncated, len(entries), len(files))
	}
	preview.FileList = fileList
	if len(entries) != 1 || !entries[0].IsImage {
		return
	}
	preview.NeedsFullDiskAccess = !fullDiskAccessGranted()
	if preview.NeedsFullDiskAccess || !entries[0].Exists {
		return
	}
	if _, _, ok := storage.ImagePixelSize(entries[0].Path); ok {
		preview.ImagePath = entries[0].Path
	}
}

func fillTextPreview(preview *presentation.HistoryPreview, item *database.Item, redact bool) {
	preview.Title = i18n.T(i18n.PreviewTitleText)
	preview.Text = previewText(item)
	whitespace := presentation.IsWhitespaceOnly(preview.Text)
	if whitespace && item.Summary != nil {
		preview.Title = presentation.VisibleWhitespace(*item.Summary)
	}
	// Rich-text importers can collapse whitespace, so keep it selectable verbatim.
	if item.SubKind != nil && !redact && !whitespace {
		switch *item.SubKind {
		case database.SubHTML, database.SubRTF:
			preview.RichFormat = string(*item.SubKind)
			preview.RichText = item.Content
		}
	}
	if redact {
		preview.Text = clipboard.MaskSecret(preview.Text)
	}
}

func previewText(item *database.Item) string {
	if item.SubKind != nil && (*item.SubKind == database.SubHTML || *item.SubKind == database.SubRTF) && item.SearchText != nil {
		return *item.SearchText
	}
	return item.Content
}

func previewMeta(item *database.Item, leading string) string {
	subKind := ""
	if item.SubKind != nil {
		subKind = string(*item.SubKind)
	}
	label := leading
	if label == "" || subKind != "" {
		label = presentation.TypeName(string(item.Kind), subKind)
	}
	parts := []string{label}
	if item.Size != nil && item.Kind != database.KindImage {
		parts = append(parts, presentation.FormatBytes(*item.Size))
	}
	if item.SourceAppName != nil && *item.SourceAppName != "" {
		parts = append(parts, *item.SourceAppName)
	}
	parts = append(parts, item.CreatedAt.Local().Format(time.DateTime))
	return strings.Join(parts, " · ")
}
