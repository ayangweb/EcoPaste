package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/ayangweb/EcoPaste/internal/ui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// panelHost owns the clipboard panel window and its persisted frame.
type panelHost struct {
	app         *core.Scope
	store       *settings.Store
	sourceApps  *sourceapp.Policy
	windowState *storage.WindowState
	content     func(*core.Scope) core.Node
	window      *desktop.Window
}

func newPanelHost(app *core.Scope, store *settings.Store, sourceApps *sourceapp.Policy,
	windowState *storage.WindowState, history ui.HistoryModel) *panelHost {
	host := &panelHost{
		app:         app,
		store:       store,
		sourceApps:  sourceApps,
		windowState: windowState,
	}
	host.content = ui.ClipboardPanel(history, host.Hide)
	host.open()
	// Seed the placement so the first show is positioned the same way
	// whichever path opens it, including a tray click that does not call
	// Show itself.
	host.place()
	return host
}

func (h *panelHost) open() {
	h.window = desktop.OpenPanel(h.app, desktop.PanelOptions{
		Width:    420,
		Height:   560,
		Material: desktop.WindowMaterialSidebar,
		// A transparent panel is borderless, so AppKit does not clamp it to
		// the visible frame when it is dragged near the menu bar; the native
		// layer draws its rounded card and shadow.
		Transparent: true,
	}, h.content)
}

// pasteItemShortcut handles a global per-item shortcut without opening the
// panel: it writes the item to the clipboard, moves the panel out of the way,
// and injects the paste into the frontmost application.
func (h *panelHost) pasteItemShortcut(model *historyModel, id string) {
	if h == nil || model == nil || model.runtime == nil {
		return
	}
	ctx := model.runtime.ctx
	go func() {
		if err := model.PasteShortcut(ctx, id); err != nil {
			slog.Error("paste item shortcut", "module", "app.panel", "error", err)
			h.app.Post(func() {
				if ctx.Err() == nil {
					h.notifyShortcutError(err)
				}
			})
			return
		}
		h.app.Post(func() { h.sendShortcutPaste(model) })
	}()
}

func (h *panelHost) sendShortcutPaste(model *historyModel) {
	visible := h.window != nil && h.window.Visible()
	pinned := model.panelPinned.Load()
	if visible {
		h.Hide()
	}
	h.app.AfterFunc(70*time.Millisecond, func() {
		if err := model.SendPaste(); err != nil {
			slog.Error("send shortcut paste", "module", "app.panel", "error", err)
			if visible && pinned {
				h.Show()
			}
			h.notifyShortcutError(err)
			return
		}
		if visible && pinned {
			h.app.AfterFunc(50*time.Millisecond, func() { h.Show() })
		}
	})
}

func (h *panelHost) notifyShortcutError(err error) {
	if err == nil || err == context.Canceled {
		return
	}
	if notifyErr := h.app.ShowNotification(core.Notification{
		ID:    "item-shortcut-error",
		Title: "EcoPaste",
		Body:  err.Error(),
	}, nil); notifyErr != nil {
		slog.Warn("show item shortcut warning", "module", "app.panel", "error", notifyErr)
	}
}

func (h *panelHost) Show() {
	h.place()
	h.window.Show()
}

func (h *panelHost) Hide() {
	h.saveFrame()
	// Refresh the remembered frame after saving so the next show, by any
	// path, opens where the panel was left.
	h.place()
	h.window.Hide()
}

func (h *panelHost) Toggle() {
	if h.window.Visible() {
		h.Hide()
		return
	}
	if h.wakeBlocked() {
		return
	}
	h.Show()
}

// wakeBlocked reports whether the app that is frontmost now has been
// configured to ignore the global shortcut. The check only guards opening the
// panel; closing an already visible panel still works.
func (h *panelHost) wakeBlocked() bool {
	front := macos.FrontmostApp()
	return h.sourceApps.BlocksWake(front.BundleID)
}

func (h *panelHost) Window() *desktop.Window {
	return h.window
}

func (h *panelHost) place() {
	mode := string(settings.Default().Clipboard.Window.Position)
	if h.store != nil {
		mode = string(h.store.Snapshot().Clipboard.Window.Position)
	}
	placement := presentation.PanelPlacement{Mode: mode}
	if h.windowState != nil {
		if frame, ok := h.windowState.Frame(); ok {
			placement.Frame = presentation.Rect{
				X: float64(frame.X), Y: float64(frame.Y),
				Width: float64(frame.Width), Height: float64(frame.Height),
			}
			placement.HasFrame = true
		}
	}
	macos.SetPanelPlacement(placement)
}

func (h *panelHost) saveFrame() {
	if h.windowState == nil {
		return
	}
	frame, ok := macos.PanelFrameOf()
	if !ok {
		return
	}
	err := h.windowState.SaveFrame(storage.WindowFrame{
		X: int64(frame.X), Y: int64(frame.Y),
		Width: int64(frame.Width), Height: int64(frame.Height),
	})
	if err != nil {
		slog.Error("save window state", "module", "app.panel", "error", err)
	}
}
