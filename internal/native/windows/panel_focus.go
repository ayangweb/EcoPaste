//go:build windows

package windows

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	panelRegisterWindowMessage = user32.NewProc("RegisterWindowMessageW")
	getWindowLongPtrPanel      = user32.NewProc("GetWindowLongPtrW")
	setWindowLongPtrPanel      = user32.NewProc("SetWindowLongPtrW")
	callWindowProcPanel        = user32.NewProc("CallWindowProcW")
	defWindowProcPanel         = user32.NewProc("DefWindowProcW")
	postMessagePanel           = user32.NewProc("PostMessageW")
	getMessagePanel            = user32.NewProc("GetMessageW")
	translateMessagePanel      = user32.NewProc("TranslateMessage")
	dispatchMessagePanel       = user32.NewProc("DispatchMessageW")
	peekMessagePanel           = user32.NewProc("PeekMessageW")
	setWindowsHookExPanel      = user32.NewProc("SetWindowsHookExW")
	unhookWindowsHookExPanel   = user32.NewProc("UnhookWindowsHookEx")
	callNextHookExPanel        = user32.NewProc("CallNextHookEx")
	getKeyboardStatePanel      = user32.NewProc("GetKeyboardState")
	setKeyboardStatePanel      = user32.NewProc("SetKeyboardState")
	getKeyboardLayoutPanel     = user32.NewProc("GetKeyboardLayout")
	toUnicodeExPanel           = user32.NewProc("ToUnicodeEx")
	sendMessageTimeoutPanel    = user32.NewProc("SendMessageTimeoutW")
	getWindowRectPanel         = user32.NewProc("GetWindowRect")
	isWindowVisiblePanel       = user32.NewProc("IsWindowVisible")
	isWindowPanel              = user32.NewProc("IsWindow")
	windowFromPointPanel       = user32.NewProc("WindowFromPoint")
	getAncestorPanel           = user32.NewProc("GetAncestor")
	attachThreadInputPanel     = user32.NewProc("AttachThreadInput")
	setForegroundWindowPanel   = user32.NewProc("SetForegroundWindow")
	setFocusPanel              = user32.NewProc("SetFocus")
	getCurrentThreadIdPanel    = kernel32.NewProc("GetCurrentThreadId")
	getModuleHandlePanel       = kernel32.NewProc("GetModuleHandleW")
	postThreadMessagePanel     = user32.NewProc("PostThreadMessageW")
	sendInputPanel             = user32.NewProc("SendInput")
	mapVirtualKeyPanel         = user32.NewProc("MapVirtualKeyW")
	immGetDefaultIMEWndPanel   = syscall.NewLazyDLL("imm32.dll").NewProc("ImmGetDefaultIMEWnd")
	panelFocusWindowProc       = syscall.NewCallback(panelWindowProc)
	panelKeyboardHookProc      = syscall.NewCallback(keyboardHookProc)
	panelMouseHookProc         = syscall.NewCallback(mouseHookProc)
	panelSyncMessageOnce       sync.Once
	panelSyncMessageIDValue    uint32
	activePanelFocus           atomic.Pointer[PanelFocus]
)

const (
	wmSetFocus    = 0x0007
	wmKeyDown     = 0x0100
	wmKeyUp       = 0x0101
	wmChar        = 0x0102
	wmSysKeyDown  = 0x0104
	wmSysKeyUp    = 0x0105
	wmQuit        = 0x0012
	wmImeControl  = 0x0283
	imcGetOpen    = 0x0005
	smtoAbortHung = 0x0002
	gwlpWndProc   = ^uintptr(3)
	gaRoot        = 2
)

// PanelFocusCallbacks notify the host when the non-activating panel loses or
// regains simulated keyboard ownership. They may run on any goroutine.
type PanelFocusCallbacks struct {
	OnFocusLost func()
	OnEngage    func()
	// PassThroughHotKeys are active global shortcuts that must reach the
	// system RegisterHotKey handler instead of being forwarded to the panel.
	PassThroughHotKeys []PanelHotKey
	// CommandKeys are eligible window shortcuts whose printable keys must
	// reach the keymap instead of being decoded as text for the active editor.
	CommandKeys []PanelHotKey
}

// PanelFocus gives a visible NSGo panel keyboard ownership without making it
// the foreground window. The OS foreground target stays untouched so paste
// lands in the original app; text entry falls back to real activation only
// when the active IME or a dead key requires a genuine focus context.
type PanelFocus struct {
	hwnd        uintptr
	target      atomic.Uintptr
	targetFocus atomic.Uintptr
	callbacks   PanelFocusCallbacks
	oldWndProc  atomic.Uintptr
	passThrough atomic.Pointer[[]PanelHotKey]
	commandKeys atomic.Pointer[[]PanelHotKey]

	engaged       atomic.Bool
	realActive    atomic.Bool
	ended         atomic.Bool
	lost          atomic.Bool
	restoreTarget atomic.Bool
	hookThreadID  atomic.Uint32
	swallowUpVK   atomic.Uint32
	hookDone      chan struct{}
	stopWatch     chan struct{}
	stopWatchOnce sync.Once
	stopHookOnce  sync.Once

	// Access below is confined to the hook thread.
	modBits   uint32
	mods      uint32
	forwarded map[uint32]panelForward
}

// ForegroundWindow returns the current foreground window handle.
func ForegroundWindow() uintptr {
	hwnd, _, _ := getForegroundWindow.Call()
	return hwnd
}

// BeginPanelFocus starts intercepting input for hwnd while preserving target
// as the foreground window. Call it after the panel is shown and before the
// panel's activation state is published to the shared UI.
func BeginPanelFocus(hwnd, target uintptr, callbacks PanelFocusCallbacks) (*PanelFocus, error) {
	if hwnd == 0 {
		return nil, errors.New("non-activating panel has no window handle")
	}
	if target == 0 || target == hwnd {
		target = ForegroundWindow()
		if target == hwnd {
			target = 0
		}
	}
	p := &PanelFocus{
		hwnd:      hwnd,
		callbacks: callbacks,
		hookDone:  make(chan struct{}),
		stopWatch: make(chan struct{}),
		forwarded: make(map[uint32]panelForward),
	}
	p.target.Store(target)
	p.SetPassThroughHotKeys(callbacks.PassThroughHotKeys)
	p.SetCommandKeys(callbacks.CommandKeys)
	p.captureTargetFocus()
	if err := p.installWindowProc(); err != nil {
		return nil, err
	}
	activePanelFocus.Store(p)
	if err := p.startHookThread(); err != nil {
		activePanelFocus.CompareAndSwap(p, nil)
		p.uninstallWindowProc()
		return nil, err
	}
	p.engaged.Store(true)
	// Give NSGo's own focus bookkeeping a focused window without changing the
	// OS foreground window; this is what lets its text input and shortcuts run.
	postMessagePanel.Call(hwnd, wmSetFocus, 0, 0)
	go p.watchForeground()
	return p, nil
}

// SetPassThroughHotKeys updates the global shortcuts that the keyboard hook
// must leave with the system while the panel owns simulated keyboard input.
func (p *PanelFocus) SetPassThroughHotKeys(hotkeys []PanelHotKey) {
	if p == nil {
		return
	}
	copied := append([]PanelHotKey(nil), hotkeys...)
	p.passThrough.Store(&copied)
}

// SetCommandKeys replaces the currently eligible printable panel shortcuts.
// The UI withdraws these while a text editor or another component owns the key.
func (p *PanelFocus) SetCommandKeys(keys []PanelHotKey) {
	if p == nil {
		return
	}
	copied := append([]PanelHotKey(nil), keys...)
	p.commandKeys.Store(&copied)
}

// Engage re-enters non-activating keyboard ownership after a pinned panel
// loses simulated focus without hiding, for example when the user clicks it.
func (p *PanelFocus) Engage() {
	if p == nil || p.ended.Load() {
		return
	}
	if current := ForegroundWindow(); current != 0 && current != p.hwnd {
		// A pinned panel can be clicked after the user moved to another app;
		// pasting must go to the app that is now in front.
		p.target.Store(current)
		p.captureTargetFocus()
	}
	p.lost.Store(false)
	p.realActive.Store(false)
	p.engaged.Store(true)
	postMessagePanel.Call(p.hwnd, wmSetFocus, 0, 0)
}

// EngagePanelFocus gives the active non-activating panel simulated keyboard
// ownership, if one is installed. It is used when a drag ends on a window
// that cannot activate while keeping the foreground app unchanged.
func EngagePanelFocus() bool {
	p := activePanelFocus.Load()
	if p == nil || p.ended.Load() {
		return false
	}
	wasEngaged := p.engaged.Load() && !p.realActive.Load()
	p.Engage()
	if !wasEngaged {
		if callback := p.callbacks.OnEngage; callback != nil {
			callback()
		}
	}
	return true
}

// SuspendForPaste temporarily drops keyboard ownership so an injected Ctrl+V
// reaches the foreground app instead of being captured by the panel hook. When
// text input had activated the panel for real, the previous app also gets the
// foreground and caret back. The panel stays visible; EngagePanelFocus resumes
// it after the paste, mirroring macOS resignKey/makeKey on a pinned panel.
func (p *PanelFocus) SuspendForPaste() {
	if p == nil || p.ended.Load() {
		return
	}
	wasRealActive := p.realActive.Load()
	if wasRealActive {
		p.restoreTarget.Store(true)
	}
	p.loseFocus()
	if wasRealActive {
		p.RestoreForeground()
	}
}

// Stop ends input interception. It is safe to call more than once.
func (p *PanelFocus) Stop() {
	if p == nil || !p.ended.CompareAndSwap(false, true) {
		return
	}
	p.clearKeyboardStateSync()
	// Decide whether the panel took the real foreground so hiding should hand
	// it back to the original app before the paste keystroke.
	wasForeground := ForegroundWindow() == p.hwnd
	p.realActive.Store(false)
	if wasForeground {
		p.restoreTarget.Store(true)
	}
	p.engaged.Store(false)
	p.stopWatchOnce.Do(func() { close(p.stopWatch) })
	if tid := p.hookThreadID.Load(); tid != 0 {
		postThreadMessagePanel.Call(uintptr(tid), wmQuit, 0, 0)
	}
	p.stopHookOnce.Do(func() {
		timer := time.NewTimer(500 * time.Millisecond)
		select {
		case <-p.hookDone:
		case <-timer.C:
		}
		timer.Stop()
		p.uninstallWindowProc()
		activePanelFocus.CompareAndSwap(p, nil)
	})
}

// RestoreForeground returns focus to the pre-panel window after the panel was
// really activated (IME/dead-key entry) and then hidden by a panel action.
func (p *PanelFocus) RestoreForeground() {
	if p == nil || !p.restoreTarget.Swap(false) {
		return
	}
	target := p.target.Load()
	focus := p.targetFocus.Swap(0)
	if target == 0 || target == p.hwnd {
		return
	}
	if ok, _, _ := isWindowPanel.Call(target); ok == 0 {
		return
	}
	if ForegroundWindow() != target {
		bringWindowForeground(target, false)
		if ForegroundWindow() != target {
			return
		}
	}
	if focus != 0 {
		restoreWindowFocus(target, focus)
	}
}

// restoreWindowFocus places keyboard focus on the control that owned it before
// a real activation fallback, so the paste keystroke reaches the same field.
func restoreWindowFocus(target, focus uintptr) {
	if target == 0 || focus == 0 {
		return
	}
	if ok, _, _ := isWindowPanel.Call(focus); ok == 0 {
		return
	}
	if ancestor, _, _ := getAncestorPanel.Call(focus, gaRoot); ancestor != target {
		return
	}
	current, _, _ := getCurrentThreadIdPanel.Call()
	thread, _, _ := getWindowThreadProcessID.Call(target, 0)
	attached := thread != 0 && thread != current
	if attached {
		attachThreadInputPanel.Call(current, thread, 1)
		defer attachThreadInputPanel.Call(current, thread, 0)
	}
	setFocusPanel.Call(focus)
}

// ActivateWindow is the fallback when the non-activating path cannot start:
// let the panel take focus normally instead of leaving it unresponsive.
func ActivateWindow(hwnd uintptr) bool {
	return bringWindowForeground(hwnd, true)
}

func panelSyncMessage() uint32 {
	panelSyncMessageOnce.Do(func() {
		name, _ := syscall.UTF16PtrFromString("EcoPaste.PanelKeyboardState")
		if name != nil {
			id, _, _ := panelRegisterWindowMessage.Call(uintptr(unsafe.Pointer(name)))
			panelSyncMessageIDValue = uint32(id)
		}
	})
	return panelSyncMessageIDValue
}

func (p *PanelFocus) installWindowProc() error {
	old, _, errno := getWindowLongPtrPanel.Call(p.hwnd, gwlpWndProc)
	if old == 0 {
		return fmt.Errorf("read panel window procedure: %w", errno)
	}
	p.oldWndProc.Store(old)
	setWindowLongPtrPanel.Call(p.hwnd, gwlpWndProc, panelFocusWindowProc)
	if current, _, _ := getWindowLongPtrPanel.Call(p.hwnd, gwlpWndProc); current != panelFocusWindowProc {
		p.oldWndProc.Store(0)
		return errors.New("install panel window procedure subclass")
	}
	return nil
}

func (p *PanelFocus) uninstallWindowProc() {
	old := p.oldWndProc.Swap(0)
	if old == 0 {
		return
	}
	current, _, _ := getWindowLongPtrPanel.Call(p.hwnd, gwlpWndProc)
	if current == panelFocusWindowProc {
		setWindowLongPtrPanel.Call(p.hwnd, gwlpWndProc, old)
	}
}

func panelWindowProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	p := activePanelFocus.Load()
	if p != nil && p.hwnd == hwnd {
		if uint32(msg) == panelSyncMessage() {
			applyPanelKeyboardState(uint32(wParam))
			return 0
		}
		if old := p.oldWndProc.Load(); old != 0 {
			result, _, _ := callWindowProcPanel.Call(old, hwnd, msg, wParam, lParam)
			return result
		}
	}
	result, _, _ := defWindowProcPanel.Call(hwnd, msg, wParam, lParam)
	return result
}

// applyPanelKeyboardState runs on the NSGo UI thread so GetKeyState inside
// NSGo sees the modifiers of a key forwarded while the foreground never
// changed.
func applyPanelKeyboardState(mask uint32) {
	var state [256]byte
	getKeyboardStatePanel.Call(uintptr(unsafe.Pointer(&state[0])))
	for _, key := range []int{0x10, 0x11, 0x12, 0x5B, 0x5C, 0xA0, 0xA1, 0xA2, 0xA3, 0xA4, 0xA5} {
		state[key] &^= 0x80
	}
	if mask&panelModShift != 0 {
		state[0x10] |= 0x80
		state[0xA0] |= 0x80
		state[0xA1] |= 0x80
	}
	if mask&panelModCtrl != 0 {
		state[0x11] |= 0x80
		state[0xA2] |= 0x80
		state[0xA3] |= 0x80
	}
	if mask&panelModAlt != 0 {
		state[0x12] |= 0x80
		state[0xA4] |= 0x80
		state[0xA5] |= 0x80
	}
	if mask&panelModWin != 0 {
		state[0x5B] |= 0x80
		state[0x5C] |= 0x80
	}
	setKeyboardStatePanel.Call(uintptr(unsafe.Pointer(&state[0])))
}

func (p *PanelFocus) startHookThread() error {
	ready := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		var msg [16]uintptr // MSG is 48 bytes on x64; keep a pointer-aligned buffer.
		peekMessagePanel.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0, 0)
		instance, _, _ := getModuleHandlePanel.Call(0)
		keyboardHook, _, keyboardErr := setWindowsHookExPanel.Call(whKeyboardLL, panelKeyboardHookProc, instance, 0)
		if keyboardHook == 0 {
			ready <- fmt.Errorf("install low-level keyboard hook: %w", keyboardErr)
			close(p.hookDone)
			return
		}
		mouseHook, _, mouseErr := setWindowsHookExPanel.Call(whMouseLL, panelMouseHookProc, instance, 0)
		if mouseHook == 0 {
			unhookWindowsHookExPanel.Call(keyboardHook)
			ready <- fmt.Errorf("install low-level mouse hook: %w", mouseErr)
			close(p.hookDone)
			return
		}
		tid, _, _ := getCurrentThreadIdPanel.Call()
		p.hookThreadID.Store(uint32(tid))
		p.modBits = asyncModifierBits()
		p.mods = modifierMask(p.modBits)
		if p.ended.Load() {
			unhookWindowsHookExPanel.Call(keyboardHook)
			unhookWindowsHookExPanel.Call(mouseHook)
			close(p.hookDone)
			ready <- errors.New("panel focus stopped before hook thread started")
			return
		}
		ready <- nil
		for {
			result, _, _ := getMessagePanel.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0)
			if int32(result) <= 0 {
				break
			}
			translateMessagePanel.Call(uintptr(unsafe.Pointer(&msg[0])))
			dispatchMessagePanel.Call(uintptr(unsafe.Pointer(&msg[0])))
		}
		unhookWindowsHookExPanel.Call(keyboardHook)
		unhookWindowsHookExPanel.Call(mouseHook)
		close(p.hookDone)
	}()
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	select {
	case err := <-ready:
		return err
	case <-timer.C:
		p.ended.Store(true)
		p.stopWatchOnce.Do(func() { close(p.stopWatch) })
		if tid := p.hookThreadID.Load(); tid != 0 {
			postThreadMessagePanel.Call(uintptr(tid), wmQuit, 0, 0)
		}
		return errors.New("panel input hook thread did not start")
	}
}

func (p *PanelFocus) watchForeground() {
	ticker := time.NewTicker(60 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-p.stopWatch:
			return
		case <-ticker.C:
		}
		if p.ended.Load() {
			return
		}
		foreground := ForegroundWindow()
		if foreground == 0 || foreground == p.hwnd {
			continue
		}
		if p.realActive.Load() {
			p.loseFocus()
			continue
		}
		if p.engaged.Load() && foreground != p.target.Load() {
			p.loseFocus()
		}
	}
}

func (p *PanelFocus) loseFocus() {
	wasEngaged := p.engaged.Swap(false)
	wasRealActive := p.realActive.Swap(false)
	if !wasEngaged && !wasRealActive {
		return
	}
	p.postClearKeyboardState()
	if p.lost.CompareAndSwap(false, true) {
		if callback := p.callbacks.OnFocusLost; callback != nil {
			callback()
		}
	}
}

func (p *PanelFocus) clearKeyboardStateSync() {
	if message := panelSyncMessage(); message != 0 {
		var result uintptr
		sendMessageTimeoutPanel.Call(
			p.hwnd, uintptr(message), 0, 0, smtoAbortHung, 100,
			uintptr(unsafe.Pointer(&result)),
		)
	}
}

func (p *PanelFocus) postClearKeyboardState() {
	if message := panelSyncMessage(); message != 0 {
		postMessagePanel.Call(p.hwnd, uintptr(message), 0, 0)
	}
}

func (p *PanelFocus) syncKeyboard() {
	if message := panelSyncMessage(); message != 0 {
		postMessagePanel.Call(p.hwnd, uintptr(message), uintptr(p.mods), 0)
	}
}

// bringWindowForeground crosses input queues so the call works after a global
// hook event and while the panel owns no foreground rights of its own.
func bringWindowForeground(hwnd uintptr, focusWindow bool) bool {
	if hwnd == 0 {
		return false
	}
	if ok, _, _ := isWindowPanel.Call(hwnd); ok == 0 {
		return false
	}
	if ForegroundWindow() == hwnd {
		return true
	}
	current, _, _ := getCurrentThreadIdPanel.Call()
	foreground := ForegroundWindow()
	foregroundThread, _, _ := getWindowThreadProcessID.Call(foreground, 0)
	windowThread, _, _ := getWindowThreadProcessID.Call(hwnd, 0)
	attachForeground := foregroundThread != 0 && foregroundThread != current
	if attachForeground {
		attachThreadInputPanel.Call(current, foregroundThread, 1)
		defer attachThreadInputPanel.Call(current, foregroundThread, 0)
	}
	attachWindow := windowThread != 0 && windowThread != current && (!attachForeground || windowThread != foregroundThread)
	if attachWindow {
		attachThreadInputPanel.Call(current, windowThread, 1)
		defer attachThreadInputPanel.Call(current, windowThread, 0)
	}
	setForegroundWindowPanel.Call(hwnd)
	if focusWindow {
		setFocusPanel.Call(hwnd)
	}
	return ForegroundWindow() == hwnd
}
