package app

import (
	"context"
	"log/slog"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/keystroke"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
)

// Keep the pasteboard read replaceable in tests without touching the real
// system pasteboard.
var (
	readClipboardText     = macos.ReadPasteboardText
	waitModifiersReleased = keystroke.WaitForModifiersReleased
)

// PastePlainText writes the current clipboard text back as plain text and
// pastes it into the frontmost application. The clipboard write keeps rich
// representations out of the paste and is excluded from history capture.
func (m *historyModel) PastePlainText(ctx context.Context) error {
	if m.runtime == nil || m.runtime.service == nil {
		return clipboardServiceDown()
	}
	if !inputTrusted() {
		return keystroke.ErrPermission
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Capture a just-copied plain text before overwriting the pasteboard as
	// plain text, otherwise the self-write would hide it from history.
	if m.runtime.watcher != nil {
		if _, err := m.runtime.watcher.Poll(ctx); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			slog.Warn("poll clipboard before plain-text paste", "module", "app.clipboard", "error", err)
		}
	}
	text := readClipboardText()
	if text == "" {
		return i18n.Error(i18n.NoticeNoText)
	}
	if err := m.runtime.service.WriteText(ctx, text); err != nil {
		return err
	}
	// The shortcut itself holds modifiers; release them before sending the
	// paste chord so target apps do not receive an altered shortcut.
	if err := waitModifiersReleased(ctx); err != nil {
		return err
	}
	return m.SendPaste()
}
