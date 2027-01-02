//go:build windows

package desktopapp

import (
	"log/slog"
	"sync"
	"time"

	"github.com/ayangweb/EcoPaste/internal/desktopui"
	nativewindows "github.com/ayangweb/EcoPaste/internal/native/windows"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

func panelFallbackHeight() float64 { return float64(panelHeight) }

// fillClipboardPanel opens the main card window and its capsule child as
// non-activating NSGo panels so showing them keeps the foreground app and its
// caret untouched. The capsule is bound to the main window natively (owned
// popup), since PanelOptions has no parent option.
func fillClipboardPanel(app *core.Scope, model desktopui.Model, handles *panelHandles) {
	mainView, capsuleView, blankListDrag, prepareShow, fadeOut := desktopui.ClipboardPanelWindows(model)
	handles.prepareShow = prepareShow
	handles.fadeOut = fadeOut
	binder := &panelWindowBinding{blankDrag: blankListDrag}
	options := func(width, height core.Points) desktop.PanelOptions {
		return desktop.PanelOptions{
			Width:       width,
			Height:      height,
			Transparent: true,
			NoAnimation: true,
			NoActivate:  true,
		}
	}
	handles.main = desktop.OpenPanel(app, options(core.Points(desktopui.PanelMainWidth), core.Points(desktopui.PanelMainHeight)), func(cx *core.Scope) core.Node {
		handles.mainScope = cx
		binder.watch(cx, false)
		return mainView(cx)
	})
	if handles.main == nil {
		return
	}
	handles.capsule = desktop.OpenPanel(app, options(core.Points(desktopui.PanelCapsuleWidth), core.Points(desktopui.PanelCapsuleHeight)), func(cx *core.Scope) core.Node {
		handles.capsuleScope = cx
		binder.watch(cx, true)
		return capsuleView(cx)
	})
	handles.deferReveal = deferPanelReveal(handles)
}

// deferPanelReveal clears both panel windows to a transparent frame before
// they are shown again. NSGo keeps a hidden window's last presented frame, so
// showing first and fading in afterwards flashes the previous opaque frame.
// The fade reset reaches the window threads in one batch; posting WM_PAINT on
// the next engine pass queues the paint of that transparent frame behind the
// batch and ahead of the show commands, so the windows are already empty the
// moment they become visible.
func deferPanelReveal(handles *panelHandles) func(app *core.Scope, show func()) {
	return func(app *core.Scope, show func()) {
		if handles.prepareShow != nil {
			handles.prepareShow()
		}
		owner := panelNativeHandle(handles.main)
		capsule := panelNativeHandle(handles.capsule)
		app.Post(func() {
			nativewindows.PaintHiddenPanelWindow(owner)
			nativewindows.PaintHiddenPanelWindow(capsule)
			show()
		})
	}
}

func preparePanelShow(handles *panelHandles) {
	if handles == nil {
		return
	}
	if handles.mainScope != nil {
		desktop.SetWindowLevel(handles.mainScope, desktop.WindowLevelFloating)
	}
	if handles.capsuleScope != nil {
		desktop.SetWindowLevel(handles.capsuleScope, desktop.WindowLevelFloating)
	}
}

type panelWindowBinding struct {
	mu        sync.Mutex
	owner     uintptr
	capsule   uintptr
	blankDrag func(x, y float64) bool
	bound     bool
}

func (b *panelWindowBinding) watch(cx *core.Scope, capsule bool) {
	cx.Effect(func() {
		handle, ok := desktop.NativeWindow(cx)
		if !ok || handle.Kind != desktop.NativeHandleWin32 || handle.Handle == 0 {
			return
		}
		b.attach(uintptr(handle.Handle), capsule)
	})
}

func (b *panelWindowBinding) attach(hwnd uintptr, capsule bool) {
	b.mu.Lock()
	if capsule {
		b.capsule = hwnd
	} else {
		b.owner = hwnd
	}
	ready := b.owner != 0 && b.capsule != 0 && !b.bound
	owner, child := b.owner, b.capsule
	if ready {
		b.bound = true
	}
	b.mu.Unlock()
	if !ready {
		return
	}
	if err := nativewindows.BindPanelWindows(owner, child, b.blankDrag); err != nil {
		slog.Error("bind panel windows", "module", "desktopapp.panel", "error", err)
	}
}

// panelFrames gives the capsule and main panel windows their fixed sizes.
// NSGo keeps a panel's current pixel size when SetWindowFrame leaves width and
// height out, so an inflated frame left by a monitor or DPI change would
// persist; sending the fixed size on every placement restores the capsule to
// 420x42 and the main card to 420x560.
func panelFrames(frame core.WindowFrame, capsule bool) (main, capsuleFrame core.WindowFrame) {
	main = frame
	main.Width = core.Points(desktopui.PanelMainWidth)
	main.Height = core.Points(desktopui.PanelMainHeight)
	if !capsule {
		return main, core.WindowFrame{}
	}
	main.Y += core.Points(desktopui.PanelCapsuleHeight + desktopui.PanelCapsuleGap)
	capsuleFrame = frame
	capsuleFrame.Width = core.Points(desktopui.PanelCapsuleWidth)
	capsuleFrame.Height = core.Points(desktopui.PanelCapsuleHeight)
	return main, capsuleFrame
}

// windowsPanelFocusHost bridges the shared panel reveal/hide flow to the
// Win32 non-activating focus controller. The OS foreground app is recorded
// before showing and restored only when IME/dead-key entry had to activate the
// panel for real.
type windowsPanelFocusHost struct {
	mu             sync.Mutex
	target         uintptr
	active         *nativewindows.PanelFocus
	stopping       *nativewindows.PanelFocus
	hotKeys        []nativewindows.PanelHotKey
	commandKeys    []nativewindows.PanelHotKey
	fallback       bool
	fallbackTarget uintptr
	// hideEpoch advances on every hide; a focus start that was scheduled
	// before a hide sees the change and does not resurrect focus while the
	// panel is fading out.
	hideEpoch uint64
}

func panelPassThroughHotKeys(bindings settings.Shortcuts) []nativewindows.PanelHotKey {
	keys := []string{bindings.OpenClipboard.ActiveKey(), bindings.OpenPreference.ActiveKey()}
	hotKeys := make([]nativewindows.PanelHotKey, 0, len(keys))
	for _, key := range keys {
		if key == "" {
			continue
		}
		if hotKey, ok := nativewindows.ParsePanelHotKey(shortcut.NSGoKey(key)); ok {
			hotKeys = append(hotKeys, hotKey)
		}
	}
	return hotKeys
}

// setGlobalShortcuts keeps the panel keyboard hook aware of the active global
// shortcuts so pressing one while the panel is open reaches RegisterHotKey and
// toggles the panel instead of being forwarded as a panel key.
func (h *windowsPanelFocusHost) setGlobalShortcuts(bindings settings.Shortcuts) {
	hotKeys := panelPassThroughHotKeys(bindings)
	h.mu.Lock()
	h.hotKeys = hotKeys
	focus := h.active
	h.mu.Unlock()
	if focus != nil {
		focus.SetPassThroughHotKeys(hotKeys)
	}
}

// setPanelCommandKeys receives only window shortcuts that currently own their
// printable key, preserving foreground-layout text forwarding everywhere else.
func (h *windowsPanelFocusHost) setPanelCommandKeys(keys []string) {
	commands := make([]nativewindows.PanelHotKey, 0, len(keys))
	for _, key := range keys {
		if command, ok := nativewindows.ParsePanelHotKey(shortcut.NSGoKey(key)); ok {
			commands = append(commands, command)
		}
	}
	h.mu.Lock()
	h.commandKeys = commands
	if h.active != nil {
		h.active.SetCommandKeys(commands)
	}
	h.mu.Unlock()
}

func newWindowsPanelFocusHost() *windowsPanelFocusHost {
	return &windowsPanelFocusHost{}
}

func panelNativeHandle(panel *desktop.Window) uintptr {
	if panel == nil {
		return 0
	}
	handle, ok := panel.NativeHandle()
	if !ok || handle.Kind != desktop.NativeHandleWin32 || handle.Handle == 0 {
		return 0
	}
	return uintptr(handle.Handle)
}

func (h *windowsPanelFocusHost) beforeReveal(panel *desktop.Window) {
	hwnd := panelNativeHandle(panel)
	foreground := nativewindows.ForegroundWindow()
	if foreground == 0 || foreground == hwnd {
		return
	}
	h.mu.Lock()
	h.target = foreground
	h.mu.Unlock()
}

func (h *windowsPanelFocusHost) shown(app *core.Scope, panel *desktop.Window, active *core.Signal[bool]) {
	h.start(app, panel, active, 20)
}

func (h *windowsPanelFocusHost) start(app *core.Scope, panel *desktop.Window, active *core.Signal[bool], retries int) {
	if !panel.Visible() {
		return
	}
	h.mu.Lock()
	epoch := h.hideEpoch
	h.mu.Unlock()
	hwnd := panelNativeHandle(panel)
	if hwnd == 0 {
		if retries > 0 {
			app.AfterFunc(15*time.Millisecond, func() {
				app.Post(func() {
					h.mu.Lock()
					stale := h.hideEpoch != epoch
					h.mu.Unlock()
					if stale {
						return
					}
					h.start(app, panel, active, retries-1)
				})
			})
			return
		}
		// Without a native handle the non-activating path cannot start; let
		// the panel take focus normally so it stays usable.
		panel.Focus()
		app.Post(func() { active.Set(true) })
		return
	}
	h.mu.Lock()
	target := h.target
	hotKeys := append([]nativewindows.PanelHotKey(nil), h.hotKeys...)
	commandKeys := append([]nativewindows.PanelHotKey(nil), h.commandKeys...)
	stale := h.hideEpoch != epoch
	h.mu.Unlock()
	if stale {
		return
	}
	focus, err := nativewindows.BeginPanelFocus(hwnd, target, nativewindows.PanelFocusCallbacks{
		OnFocusLost: func() {
			app.Post(func() { active.Set(false) })
		},
		OnEngage: func() {
			app.Post(func() { active.Set(true) })
		},
		PassThroughHotKeys: hotKeys,
		CommandKeys:        commandKeys,
	})
	if err != nil {
		slog.Error("start non-activating panel focus", "module", "desktopapp.panel", "error", err)
		if nativewindows.ActivateWindow(hwnd) {
			h.mu.Lock()
			stale = h.hideEpoch != epoch
			if !stale {
				h.fallback = true
				h.fallbackTarget = target
			}
			h.mu.Unlock()
			if stale {
				return
			}
			panel.Focus()
			app.Post(func() { active.Set(true) })
		}
		return
	}
	h.mu.Lock()
	if h.hideEpoch != epoch {
		h.mu.Unlock()
		focus.Stop()
		return
	}
	h.active = focus
	hotKeys = append([]nativewindows.PanelHotKey(nil), h.hotKeys...)
	focus.SetCommandKeys(h.commandKeys)
	h.mu.Unlock()
	focus.SetPassThroughHotKeys(hotKeys)
	app.Post(func() {
		h.mu.Lock()
		stale := h.hideEpoch != epoch
		h.mu.Unlock()
		if !stale {
			active.Set(true)
		}
	})
}

func (h *windowsPanelFocusHost) reshown(app *core.Scope, panel *desktop.Window, active *core.Signal[bool]) {
	h.mu.Lock()
	focus := h.active
	h.mu.Unlock()
	if focus != nil && nativewindows.EngagePanelFocus() {
		return
	}
	h.start(app, panel, active, 20)
}

func (h *windowsPanelFocusHost) beforeHide(_ *desktop.Window) {
	h.mu.Lock()
	h.hideEpoch++
	focus := h.active
	h.active = nil
	h.stopping = focus
	h.mu.Unlock()
	if focus != nil {
		focus.Stop()
	}
}

func (h *windowsPanelFocusHost) afterHide() {
	h.mu.Lock()
	stopping := h.stopping
	h.stopping = nil
	fallback := h.fallback
	fallbackTarget := h.fallbackTarget
	h.fallback = false
	h.fallbackTarget = 0
	h.mu.Unlock()
	if stopping != nil {
		stopping.RestoreForeground()
	}
	if fallback && fallbackTarget != 0 {
		nativewindows.ActivateWindow(fallbackTarget)
	}
}

// releaseForPaste steps the pinned panel out of the keystroke's way without
// hiding it: simulated keyboard ownership is suspended (and a real-activated
// panel returns the foreground) so Ctrl+V lands in the previous app. It
// reports whether resumeAfterPaste should re-engage the panel.
func (h *windowsPanelFocusHost) releaseForPaste() bool {
	h.mu.Lock()
	focus := h.active
	fallback := h.fallback
	fallbackTarget := h.fallbackTarget
	h.mu.Unlock()
	if focus != nil {
		focus.SuspendForPaste()
		return true
	}
	if fallback && fallbackTarget != 0 {
		return nativewindows.ActivateWindow(fallbackTarget)
	}
	return false
}

// resumeAfterPaste gives a pinned panel its non-activating keyboard ownership
// back once the paste has been injected, matching macOS makeKey after SendPaste.
func (h *windowsPanelFocusHost) resumeAfterPaste(app *core.Scope, panel *desktop.Window, active *core.Signal[bool]) {
	h.mu.Lock()
	focus := h.active
	fallback := h.fallback
	h.mu.Unlock()
	if focus != nil {
		nativewindows.EngagePanelFocus()
		return
	}
	if !fallback || panel == nil || !panel.Visible() {
		return
	}
	hwnd := panelNativeHandle(panel)
	if hwnd == 0 || !nativewindows.ActivateWindow(hwnd) {
		return
	}
	panel.Focus()
	if app != nil && active != nil {
		app.Post(func() { active.Set(true) })
	}
}
