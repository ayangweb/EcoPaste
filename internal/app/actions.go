package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/atomicfile"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

var (
	openExternal = macos.OpenURL
	openFile     = macos.OpenPath
	revealFiles  = macos.RevealPaths
	chooseSave   = macos.SavePanel
)

const noteMaxChars = presentation.NoteMaxChars

// Open opens a link, email or existing path.
func (m *historyModel) Open(ctx context.Context, id string) error {
	item, err := m.item(ctx, id)
	if err != nil {
		return err
	}
	if item.Kind == database.KindText && item.SubKind != nil {
		value := strings.TrimSpace(item.Content)
		switch *item.SubKind {
		case database.SubURL:
			if strings.HasPrefix(strings.ToLower(value), "www.") {
				value = "https://" + value
			}
			return openExternal(value)
		case database.SubEmail:
			return openExternal("mailto:" + value)
		case database.SubPath:
			return openFile(value)
		}
	}
	return i18n.Error(i18n.ErrorOpenUnsupported)
}

// Reveal shows files or a path item in Finder.
func (m *historyModel) Reveal(ctx context.Context, id string) error {
	item, err := m.item(ctx, id)
	if err != nil {
		return err
	}
	switch {
	case item.Kind == database.KindFiles:
		return revealFiles(clipboard.DecodeFiles(item.Content))
	case item.Kind == database.KindText && item.SubKind != nil && *item.SubKind == database.SubPath:
		return revealFiles([]string{strings.TrimSpace(item.Content)})
	default:
		return i18n.Error(i18n.ErrorRevealUnsupported)
	}
}

// SaveImage writes an image item to a user-chosen PNG file.
func (m *historyModel) SaveImage(ctx context.Context, id string) error {
	item, err := m.item(ctx, id)
	if err != nil {
		return err
	}
	if item.Kind != database.KindImage {
		return i18n.Error(i18n.ErrorNotImage)
	}
	defaultName := fmt.Sprintf("EcoPaste-%s.png", item.CreatedAt.Local().Format("20060102-150405"))
	path, ok := chooseSave(defaultName, i18n.T(i18n.SaveImagePanel))
	if !ok {
		return nil
	}
	data, err := m.runtime.images.Read(item.Content)
	if err != nil {
		return fmt.Errorf(i18n.T(i18n.ErrorReadImage), err)
	}
	if err := atomicfile.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf(i18n.T(i18n.ErrorSaveImage), err)
	}
	return nil
}

// OCR recognizes text in an image item through the enabled OCR plugin and
// copies the recognized text to the clipboard.
func (m *historyModel) OCR(ctx context.Context, id string) error {
	item, err := m.item(ctx, id)
	if err != nil {
		return err
	}
	if item.Kind != database.KindImage {
		return i18n.Error(i18n.ErrorNotImage)
	}
	if m.runtime == nil {
		return i18n.Error(i18n.ErrorOCRUnavailable)
	}
	data, err := m.runtime.images.Read(item.Content)
	if err != nil {
		return fmt.Errorf(i18n.T(i18n.ErrorReadImage), err)
	}
	service := m.runtime.pluginService()
	if service == nil {
		return i18n.Error(i18n.ErrorOCRUnavailable)
	}
	text, err := service.RecognizeImageText(ctx, data)
	if err != nil {
		return err
	}
	if text == "" {
		return i18n.Error(i18n.ErrorOCRNoText)
	}
	if !macos.CopyText(text) {
		return i18n.Error(i18n.ErrorOCRCopy)
	}
	return nil
}

// SaveNote persists a note typed in the panel's inline note popover,
// normalizes the value and applies auto-favorite when the setting is enabled.
func (m *historyModel) SaveNote(ctx context.Context, id, value string) error {
	if _, err := m.item(ctx, id); err != nil {
		return err
	}
	value = strings.TrimSpace(value)
	var note *string
	if value != "" {
		value = presentation.TruncateRunes(value, noteMaxChars)
		note = &value
	}
	if err := m.runtime.db.SetNote(ctx, id, note); err != nil {
		return err
	}
	if note != nil && m.clipboardConfig().Content.AutoFavorite {
		return m.runtime.db.MarkFavorite(ctx, id)
	}
	return nil
}
