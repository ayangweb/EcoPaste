package app

import (
	"context"
	"os"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func (m *historyModel) historyItem(ctx context.Context, item database.Item, cfg settings.Clipboard) presentation.HistoryItem {
	row := m.historyItemBase(item)
	row.TimeFormat = cfg.Display.TimeFormat
	switch item.Kind {
	case database.KindText:
		fillTextRow(&row, item, cfg)
	case database.KindImage:
		m.fillImageRow(&row, item)
	case database.KindFiles:
		m.fillFilesRow(ctx, &row, item, cfg)
	}
	return row
}

func (m *historyModel) historyItemBase(item database.Item) presentation.HistoryItem {
	row := presentation.HistoryItem{
		ID:        item.ID,
		Kind:      string(item.Kind),
		CreatedAt: item.CreatedAt,
		Favorite:  item.IsFavorite,
		Pinned:    item.IsPinned,
	}
	if item.GroupID != nil {
		row.GroupID = *item.GroupID
	}
	if item.SubKind != nil {
		row.SubKind = string(*item.SubKind)
	}
	if item.SourceAppName != nil {
		row.SourceApp = *item.SourceAppName
	}
	if item.SourceAppIcon != nil && m.runtime.appIcons != nil {
		if path := m.runtime.appIcons.Path(*item.SourceAppIcon); path != "" {
			row.SourceAppIcon = path
		}
	}
	if item.Note != nil {
		row.Note = *item.Note
	}
	return row
}

func fillTextRow(row *presentation.HistoryItem, item database.Item, cfg settings.Clipboard) {
	if item.Summary != nil {
		row.Title = *item.Summary
	}
	if item.IsSensitive && cfg.Sensitive.RedactsSecrets() {
		row.Title = clipboard.MaskSecret(row.Title)
	}
}

func (m *historyModel) fillImageRow(row *presentation.HistoryItem, item database.Item) {
	if item.Width != nil && item.Height != nil {
		row.Title = i18n.Tf(i18n.ImageSizeTitle, *item.Width, *item.Height)
		row.ImageWidth = int(*item.Width)
		row.ImageHeight = int(*item.Height)
	} else {
		row.Title = i18n.T(i18n.KindImage)
	}
	row.ImagePath = m.runtime.images.ThumbPath(item.Content)
	if _, err := os.Stat(row.ImagePath); err != nil {
		row.ImagePath = m.runtime.images.OriginPath(item.Content)
	}
}

func (m *historyModel) fillFilesRow(ctx context.Context, row *presentation.HistoryItem, item database.Item, cfg settings.Clipboard) {
	files := clipboard.DecodeFiles(item.Content)
	display := displayOf(cfg)
	row.Title = presentation.FileTitle(files, display.FileMaxCount)
	entries := describeFileEntries(files, item.FileTypes, display.FileMaxCount)
	row.FileSummary = fileSummary(entries, len(files))
	// Keep the fallback metadata even for image previews: the source can
	// disappear between this worker and the native row's image load.
	row.Files = make([]presentation.HistoryFile, 0, len(entries))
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
		row.Files = append(row.Files, file)
	}
	// TCC can deny metadata too, so a single image path needs permission recovery
	// even when Stat failed. Authorization still does not guarantee readability.
	if len(files) == 1 && len(entries) == 1 && entries[0].IsImage {
		row.NeedsFullDiskAccess = !fullDiskAccessGranted()
		if entries[0].Exists && !row.NeedsFullDiskAccess {
			if width, height, ok := storage.ImagePixelSize(entries[0].Path); ok {
				row.ImageWidth = width
				row.ImageHeight = height
				row.ImagePath = entries[0].Path
				return
			}
		}
	}
}
