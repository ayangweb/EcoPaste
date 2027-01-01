package desktopapp

import (
	"os"
	"strings"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

// historyDisplay maps the stored density and preview settings to the row
// layout contract shared by every desktop panel.
func historyDisplay(cfg settings.Clipboard) presentation.PanelDisplay {
	textLines, imageHeight, fileCount := cfg.Display.Density.Metrics()
	return presentation.PanelDisplay{
		TextMaxLines:   int(textLines),
		ImageMaxHeight: int(imageHeight),
		FileMaxCount:   int(fileCount),
		ShowOriginal:   cfg.Content.ShowOriginalPreview,
	}
}

type historyFileIconKey struct {
	cacheKey string
	exists   bool
}

// historyIconCache shares icon existence lookups between rows of one page.
type historyIconCache struct {
	sourceApps map[string]string
	fileTypes  map[historyFileIconKey]string
}

func (c *historyIconCache) sourceApp(store *storage.AppIconStore, name string) string {
	if path, ok := c.sourceApps[name]; ok {
		return path
	}
	if c.sourceApps == nil {
		c.sourceApps = make(map[string]string)
	}
	path := store.ExistingPath(name)
	c.sourceApps[name] = path
	return path
}

func historyFile(entry presentation.FileEntry, iconPath string) presentation.HistoryFile {
	return presentation.HistoryFile{
		Name:     entry.Name,
		Path:     entry.Path,
		Detail:   presentation.FileEntryDetail(entry),
		IconPath: iconPath,
		IsDir:    entry.IsDir,
		IsImage:  entry.IsImage,
		Missing:  !entry.Exists,
	}
}

// historyRow converts one stored entry into the panel row contract. Only the
// file icon and image-size lookups differ between platforms.
func historyRow(
	entry database.Item,
	cfg settings.Clipboard,
	display presentation.PanelDisplay,
	images *storage.ImageStore,
	appIcons *storage.AppIconStore,
	icons *historyIconCache,
	fileIcon func(presentation.FileEntry) string,
	fileImageSize func(string) (int, int, bool),
) presentation.HistoryItem {
	row := presentation.HistoryItem{
		ID:            entry.ID,
		Kind:          string(entry.Kind),
		CreatedAt:     entry.CreatedAt,
		TimeFormat:    cfg.Display.TimeFormat,
		Favorite:      entry.IsFavorite,
		Pinned:        entry.IsPinned,
		CanDelete:     !entry.IsFavorite && !entry.IsPinned,
		DeleteConfirm: cfg.Content.ConfirmDelete,
	}
	if entry.GroupID != nil {
		row.GroupID = *entry.GroupID
	}
	if entry.SubKind != nil {
		row.SubKind = string(*entry.SubKind)
	}
	if entry.SourceAppName != nil {
		row.SourceApp = *entry.SourceAppName
	}
	if entry.SourceAppIcon != nil && appIcons != nil {
		row.SourceAppIcon = icons.sourceApp(appIcons, *entry.SourceAppIcon)
	}
	if entry.Note != nil {
		row.Note = *entry.Note
	}
	switch entry.Kind {
	case database.KindText:
		if entry.Summary != nil {
			row.Title = *entry.Summary
		}
		if entry.IsSensitive && cfg.Sensitive.RedactsSecrets() {
			row.Title = clipboard.MaskSecret(row.Title)
		}
	case database.KindImage:
		if entry.Width != nil && entry.Height != nil {
			row.Title = i18n.Tf(i18n.ImageSizeTitle, *entry.Width, *entry.Height)
			row.ImageWidth = int(*entry.Width)
			row.ImageHeight = int(*entry.Height)
		} else {
			row.Title = i18n.T(i18n.KindImage)
		}
		if images != nil {
			thumb := images.ThumbPath(entry.Content)
			if _, err := os.Stat(thumb); err == nil {
				row.ImagePath = thumb
			} else {
				row.ImagePath = images.OriginPath(entry.Content)
			}
		}
	case database.KindFiles:
		files := clipboard.DecodeFiles(entry.Content)
		row.Title = presentation.FileTitle(files, display.FileMaxCount)
		entries := presentation.DescribeFileEntries(files, entry.FileTypes, display.FileMaxCount)
		row.FileSummary = presentation.FileSummary(entries, len(files))
		row.Files = make([]presentation.HistoryFile, 0, len(entries))
		for _, fileEntry := range entries {
			iconPath := ""
			if fileIcon != nil {
				iconPath = fileIcon(fileEntry)
			}
			row.Files = append(row.Files, historyFile(fileEntry, iconPath))
		}
		if len(files) == 1 && len(entries) == 1 && entries[0].IsImage && entries[0].Exists && fileImageSize != nil {
			if width, height, ok := fileImageSize(entries[0].Path); ok {
				row.ImageWidth = width
				row.ImageHeight = height
				row.ImagePath = entries[0].Path
			}
		}
	}
	return row
}

// historyPreview builds the selected-item preview for the shared panel.
func historyPreview(
	entry *database.Item,
	cfg settings.Clipboard,
	images *storage.ImageStore,
	fileIcon func(presentation.FileEntry) string,
	fileImageSize func(string) (int, int, bool),
) presentation.HistoryPreview {
	redact := entry.IsSensitive && cfg.Sensitive.RedactsSecrets()
	preview := presentation.HistoryPreview{Enabled: true, Kind: string(entry.Kind)}
	switch entry.Kind {
	case database.KindImage:
		preview.Title = i18n.T(i18n.PreviewTitleImage)
		leading := ""
		if entry.Width != nil && entry.Height != nil {
			leading = i18n.Tf(i18n.ImageSizeTitle, *entry.Width, *entry.Height)
		}
		preview.Meta = previewMeta(entry, leading)
		if images != nil {
			preview.ImagePath = images.OriginPath(entry.Content)
		}
	case database.KindFiles:
		files := clipboard.DecodeFiles(entry.Content)
		entries := presentation.DescribeFileEntries(files, entry.FileTypes, presentation.FilePreviewEntryLimit)
		preview.Title = i18n.T(i18n.PreviewTitleFiles)
		preview.Meta = previewMeta(entry, presentation.FileSummary(entries, len(files)))
		preview.Text = presentation.FilePreviewText(entries, len(files))
		list := &presentation.FilePreviewList{Files: make([]presentation.HistoryFile, 0, len(entries))}
		for _, fileEntry := range entries {
			iconPath := ""
			if fileIcon != nil {
				iconPath = fileIcon(fileEntry)
			}
			list.Files = append(list.Files, historyFile(fileEntry, iconPath))
		}
		if len(entries) < len(files) {
			list.Note = i18n.Tf(i18n.FilePreviewTruncated, len(entries), len(files))
		}
		preview.FileList = list
		if len(entries) == 1 && entries[0].IsImage && entries[0].Exists && fileImageSize != nil {
			if _, _, ok := fileImageSize(entries[0].Path); ok {
				preview.ImagePath = entries[0].Path
			}
		}
	default:
		preview.Title = i18n.T(i18n.PreviewTitleText)
		preview.Meta = previewMeta(entry, "")
		preview.Text = entry.Content
		richSubKind := entry.SubKind != nil && (*entry.SubKind == database.SubHTML || *entry.SubKind == database.SubRTF)
		if richSubKind && entry.SearchText != nil {
			preview.Text = *entry.SearchText
		}
		whitespace := presentation.IsWhitespaceOnly(preview.Text)
		if whitespace && entry.Summary != nil {
			preview.Title = presentation.VisibleWhitespace(*entry.Summary)
		}
		if richSubKind && !redact && !whitespace {
			preview.RichFormat = string(*entry.SubKind)
			preview.RichText = entry.Content
		}
		if redact {
			preview.Text = clipboard.MaskSecret(preview.Text)
		}
	}
	return preview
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
	var meta strings.Builder
	meta.Grow(len(label) + 48)
	meta.WriteString(label)
	if item.Size != nil && item.Kind != database.KindImage {
		meta.WriteString(" · ")
		meta.WriteString(presentation.FormatBytes(*item.Size))
	}
	if item.SourceAppName != nil && *item.SourceAppName != "" {
		meta.WriteString(" · ")
		meta.WriteString(*item.SourceAppName)
	}
	meta.WriteString(" · ")
	meta.WriteString(item.CreatedAt.Local().Format(time.DateTime))
	return meta.String()
}
