//go:build windows

package desktopapp

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
)

// Open launches a URL, email draft or path item with the system default app.
func (h *windowsHistory) Open(ctx context.Context, id string) error {
	entry, err := h.findEntry(ctx, id)
	if err != nil {
		return err
	}
	if entry.Kind == database.KindText && entry.SubKind != nil {
		value := strings.TrimSpace(entry.Content)
		switch *entry.SubKind {
		case database.SubURL:
			if hasLeadingWww(value) {
				value = "https://" + value
			}
			if h.openURL == nil {
				return i18n.Error(i18n.ErrorOpenUnsupported)
			}
			return h.openURL(value)
		case database.SubEmail:
			if h.openURL == nil {
				return i18n.Error(i18n.ErrorOpenUnsupported)
			}
			return h.openURL("mailto:" + value)
		case database.SubPath:
			if h.openPath == nil {
				return i18n.Error(i18n.ErrorOpenFile)
			}
			return h.openPath(presentation.PathValue(entry.Content))
		}
	}
	return i18n.Error(i18n.ErrorOpenUnsupported)
}

// Reveal selects file items or a path item in Explorer. Explorer can select
// one item through NSGo's RevealFile, so multi-file entries reveal the first
// existing path.
func (h *windowsHistory) Reveal(ctx context.Context, id string) error {
	entry, err := h.findEntry(ctx, id)
	if err != nil {
		return err
	}
	var path string
	switch {
	case entry.Kind == database.KindFiles:
		path = firstExistingPath(clipboard.DecodeFiles(entry.Content))
	case entry.Kind == database.KindText && entry.SubKind != nil && *entry.SubKind == database.SubPath:
		path = presentation.PathValue(entry.Content)
	default:
		return i18n.Error(i18n.ErrorRevealUnsupportedWindows)
	}
	if h.revealPath == nil || path == "" {
		return i18n.Error(i18n.ErrorRevealUnsupportedWindows)
	}
	return h.revealPath(path)
}

func hasLeadingWww(value string) bool {
	return len(value) >= 4 && strings.EqualFold(value[:4], "www.")
}

func firstExistingPath(paths []string) string {
	var first string
	for _, raw := range paths {
		path := strings.TrimSpace(raw)
		if path == "" {
			continue
		}
		if first == "" {
			first = path
		}
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return first
}

// SaveImage writes an image item to a user-chosen PNG file.
func (h *windowsHistory) SaveImage(ctx context.Context, id string) error {
	entry, err := h.findEntry(ctx, id)
	if err != nil {
		return err
	}
	if entry.Kind != database.KindImage {
		return i18n.Error(i18n.ErrorNotImage)
	}
	if h.images == nil || h.saveFile == nil {
		return i18n.Error(i18n.NoticeImageSaveFailed)
	}
	data, err := h.images.Read(entry.Content)
	if err != nil {
		return fmt.Errorf(i18n.T(i18n.ErrorReadImage), err)
	}
	defaultName := fmt.Sprintf("EcoPaste-%s.png", entry.CreatedAt.Local().Format("20060102-150405"))
	if _, err := h.saveFile(ctx, core.SaveOptions{Name: defaultName, MIME: "image/png", Data: data}); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf(i18n.T(i18n.ErrorSaveImage), err)
	}
	return nil
}

func (h *windowsHistory) findEntry(ctx context.Context, id string) (*database.Item, error) {
	entry, err := h.db.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if entry == nil {
		return nil, i18n.Error(i18n.HistoryItemMissing)
	}
	return entry, nil
}
