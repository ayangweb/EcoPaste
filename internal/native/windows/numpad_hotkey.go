//go:build windows

package windows

import (
	"log/slog"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	registerHotKeyProc   = user32.NewProc("RegisterHotKey")
	unregisterHotKeyProc = user32.NewProc("UnregisterHotKey")
)

const (
	wmHotKey = 0x0312

	modAlt      = 0x0001
	modControl  = 0x0002
	modShift    = 0x0004
	modWin      = 0x0008
	modNoRepeat = 0x4000

	// errHotKeyAlreadyRegistered is ERROR_HOTKEY_ALREADY_REGISTERED: another
	// registration on this desktop already owns the combination.
	errHotKeyAlreadyRegistered = 1409

	numpadHotKeyID = 1
)

// NumpadHotKeyState reports the result of a native numpad hotkey registration.
type NumpadHotKeyState uint8

const (
	NumpadHotKeyUnsupported NumpadHotKeyState = iota
	NumpadHotKeyRegistered
	NumpadHotKeyTaken
)

var numpadVirtualKeys = map[string]uint32{
	"numpad0":        0x60,
	"numpad1":        0x61,
	"numpad2":        0x62,
	"numpad3":        0x63,
	"numpad4":        0x64,
	"numpad5":        0x65,
	"numpad6":        0x66,
	"numpad7":        0x67,
	"numpad8":        0x68,
	"numpad9":        0x69,
	"numpadmultiply": 0x6A,
	"numpadadd":      0x6B,
	"numpadsubtract": 0x6D,
	"numpaddecimal":  0x6E,
	"numpaddivide":   0x6F,
}

// NumpadHotKey owns one global shortcut registered through Win32 RegisterHotKey
// on a dedicated message-loop thread. NSGo v0.7.0 maps keypad digits to main-row
// digits and has no keypad virtual keys, so the platform layer registers keypad
// combinations directly while ordinary shortcuts continue through NSGo.
type NumpadHotKey struct {
	thread      atomic.Uint32
	done        chan struct{}
	stopped     atomic.Bool
	onPress     func()
	releaseOnce sync.Once
	state       NumpadHotKeyState
}

// RegisterNumpadHotKey registers key, a normalized shortcut whose key is a
// numeric keypad key, without requiring a window. onPress runs on the hotkey
// message-loop thread and should only enqueue work.
func RegisterNumpadHotKey(key string, onPress func()) (*NumpadHotKey, NumpadHotKeyState) {
	mods, vk, ok := parseNumpadHotKey(key)
	if !ok {
		return &NumpadHotKey{state: NumpadHotKeyUnsupported}, NumpadHotKeyUnsupported
	}
	h := &NumpadHotKey{onPress: onPress, done: make(chan struct{})}
	ready := make(chan NumpadHotKeyState, 1)
	go h.run(mods, vk, ready)
	h.state = <-ready
	return h, h.state
}

// State reports the final registration result.
func (h *NumpadHotKey) State() NumpadHotKeyState {
	if h == nil {
		return NumpadHotKeyUnsupported
	}
	return h.state
}

// Release unregisters the shortcut and stops its message-loop thread.
func (h *NumpadHotKey) Release() {
	if h == nil {
		return
	}
	h.releaseOnce.Do(func() {
		h.stopped.Store(true)
		if tid := h.thread.Load(); tid != 0 {
			postThreadMessagePanel.Call(uintptr(tid), wmQuit, 0, 0)
		}
		if h.done == nil {
			return
		}
		select {
		case <-h.done:
		case <-time.After(500 * time.Millisecond):
			slog.Warn("numpad hotkey thread still stopping", "module", "windows.hotkey")
		}
	})
}

func (h *NumpadHotKey) run(mods, vk uint32, ready chan<- NumpadHotKeyState) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer func() {
		h.thread.Store(0)
		close(h.done)
	}()
	// Create the thread message queue before registering so WM_HOTKEY and
	// WM_QUIT are delivered to this thread.
	var queue [16]uintptr
	peekMessagePanel.Call(uintptr(unsafe.Pointer(&queue[0])), 0, 0, 0, 0)
	if result, _, err := registerHotKeyProc.Call(0, numpadHotKeyID, uintptr(mods|modNoRepeat), uintptr(vk)); result == 0 {
		if err == syscall.Errno(errHotKeyAlreadyRegistered) {
			ready <- NumpadHotKeyTaken
		} else {
			ready <- NumpadHotKeyUnsupported
		}
		return
	}
	defer unregisterHotKeyProc.Call(0, numpadHotKeyID)
	tid, _, _ := getCurrentThreadIdPanel.Call()
	h.thread.Store(uint32(tid))
	ready <- NumpadHotKeyRegistered
	var msg hotKeyMessage
	for {
		result, _, _ := getMessagePanel.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(result) <= 0 {
			return
		}
		if msg.message != wmHotKey || h.stopped.Load() {
			continue
		}
		if h.onPress != nil {
			h.onPress()
		}
	}
}

type hotKeyMessage struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct{ x, y int32 }
}

func parseNumpadHotKey(key string) (mods, vk uint32, ok bool) {
	parts := strings.Split(strings.ToLower(strings.ReplaceAll(strings.TrimSpace(key), " ", "")), "+")
	if len(parts) < 2 {
		return 0, 0, false
	}
	vk, ok = numpadVirtualKeys[parts[len(parts)-1]]
	if !ok {
		return 0, 0, false
	}
	for _, modifier := range parts[:len(parts)-1] {
		switch modifier {
		case "mod", "ctrl", "control":
			mods |= modControl
		case "alt", "option":
			mods |= modAlt
		case "shift":
			mods |= modShift
		case "meta", "cmd", "command":
			mods |= modWin
		default:
			return 0, 0, false
		}
	}
	return mods, vk, true
}
