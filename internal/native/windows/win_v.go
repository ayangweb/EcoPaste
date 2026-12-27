//go:build windows

package windows

import (
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	winVMu     sync.Mutex
	activeWinV atomic.Pointer[winVHook]
	winVProc   = syscall.NewCallback(winVKeyboardProc)
)

const (
	winVIdle uint32 = iota
	winVForwarded
	winVCaptured
)

type winVHook struct {
	thread atomic.Uint32
	done   chan struct{}
	post   func()
	press  atomic.Uint32
}

// SetWinV installs or removes the system-wide Win+V override. RegisterHotKey
// cannot claim the reserved shortcut, so the hook lives on its own message-loop
// thread for as long as the setting is enabled. post must only enqueue work,
// never wait for the UI.
func SetWinV(enabled bool, post func()) error {
	winVMu.Lock()
	defer winVMu.Unlock()
	current := activeWinV.Load()
	if !enabled {
		if current == nil {
			return nil
		}
		if ok, _, err := postThreadMessagePanel.Call(uintptr(current.thread.Load()), wmQuit, 0, 0); ok == 0 {
			select {
			case <-current.done:
				// The hook thread exited on its own, which already removed the
				// hook; clearing the stale pointer lets a later enable retry.
				activeWinV.CompareAndSwap(current, nil)
				return nil
			default:
				return fmt.Errorf("stop Win+V hook: %w", err)
			}
		}
		current.detach(500 * time.Millisecond)
		return nil
	}
	if current != nil {
		if current.thread.Load() != 0 {
			return nil
		}
		current.detach(0)
	}
	hook := &winVHook{post: post, done: make(chan struct{})}
	ready := make(chan error, 1)
	activeWinV.Store(hook)
	go hook.run(ready)
	if err := hook.waitReady(ready, 2*time.Second); err != nil {
		return err
	}
	return nil
}

func (h *winVHook) waitReady(ready <-chan error, timeout time.Duration) error {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err := <-ready:
		if err != nil {
			activeWinV.CompareAndSwap(h, nil)
			return err
		}
		if activeWinV.Load() != h {
			return errors.New("Win+V hook was detached before it started")
		}
		return nil
	case <-timer.C:
		// Either the thread sees the cancellation before pumping messages
		// or its queue already exists and can receive WM_QUIT.
		activeWinV.CompareAndSwap(h, nil)
		if id := h.thread.Load(); id != 0 {
			postThreadMessagePanel.Call(uintptr(id), wmQuit, 0, 0)
		}
		return errors.New("Win+V hook thread did not start")
	}
}

func (h *winVHook) detach(timeout time.Duration) {
	// A queued quit cannot be undone. Stop handling keys immediately even
	// if another hook in the chain delays the thread's exit.
	activeWinV.CompareAndSwap(h, nil)
	if timeout <= 0 {
		select {
		case <-h.done:
		default:
		}
		return
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-h.done:
	case <-timer.C:
		slog.Warn("Win+V hook thread still stopping", "module", "windows.shortcut")
	}
}

func (h *winVHook) run(ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer func() {
		h.thread.Store(0)
		activeWinV.CompareAndSwap(h, nil)
		close(h.done)
	}()
	// Create the message queue before reporting success so an immediate
	// disable can always post WM_QUIT.
	var msg [16]uintptr
	peekMessagePanel.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0, 0)
	if activeWinV.Load() != h {
		ready <- errors.New("Win+V hook canceled before start")
		return
	}
	instance, _, _ := getModuleHandlePanel.Call(0)
	handle, _, err := setWindowsHookExPanel.Call(whKeyboardLL, winVProc, instance, 0)
	if handle == 0 {
		ready <- fmt.Errorf("install Win+V hook: %w", err)
		return
	}
	defer unhookWindowsHookExPanel.Call(handle)
	tid, _, _ := getCurrentThreadIdPanel.Call()
	h.thread.Store(uint32(tid))
	if activeWinV.Load() != h {
		ready <- errors.New("Win+V hook canceled during install")
		return
	}
	ready <- nil
	for {
		result, _, _ := getMessagePanel.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0)
		if int32(result) <= 0 {
			return
		}
	}
}

// WinVActive reports the live binding rather than a saved preference
// that Windows may have rejected during startup or a backup restore.
func WinVActive() bool {
	h := activeWinV.Load()
	return h != nil && h.thread.Load() != 0
}

// The panel hook may run first and swallow V for text input. Remember
// that press even if only its repeats reach the global hook. A captured V
// always goes back to the global hook, including after Win was released.
func trackPanelV(down bool, mods uint32) bool {
	h := activeWinV.Load()
	if h == nil {
		return false
	}
	if !down {
		h.press.CompareAndSwap(winVForwarded, winVIdle)
	} else if mods&panelModWin == 0 {
		h.press.CompareAndSwap(winVIdle, winVForwarded)
	}
	return h.press.Load() == winVCaptured
}

func winVKeyboardProc(code, message, data uintptr) uintptr {
	if int32(code) == 0 && data != 0 {
		h := activeWinV.Load()
		key := (*kbdLLHookStruct)(hookPointer(data))
		if h != nil && key != nil && key.vkCode == vkV {
			// A retiring thread must never dispatch into a newer hook.
			tid, _, _ := getCurrentThreadIdPanel.Call()
			if thread := h.thread.Load(); thread != 0 && uint32(tid) == thread &&
				h.handle(message, key, asyncModifierBits, maskStartMenu) {
				return 1
			}
		}
	}
	return nextHook(code, message, data)
}

func (h *winVHook) handle(message uintptr, key *kbdLLHookStruct, modifiers func() uint32, mask func() bool) bool {
	if key == nil || key.vkCode != vkV || key.flags&llkhfInjected != 0 {
		return false
	}
	switch message {
	case wmKeyUp, wmSysKeyUp:
		return h.press.Swap(winVIdle) == winVCaptured
	case wmKeyDown, wmSysKeyDown:
		// The first physical down owns every repeat and the matching up,
		// even when Win is pressed or released halfway through.
		if press := h.press.Load(); press != winVIdle {
			return press == winVCaptured
		}
		if h.post == nil || modifierMask(modifiers()) != panelModWin {
			h.press.Store(winVForwarded)
			return false
		}
		if !mask() {
			h.press.Store(winVForwarded)
			return false
		}
		h.press.Store(winVCaptured)
		h.post()
		return true
	}
	return false
}

func maskStartMenu() bool {
	// With V swallowed, the shell would see a lone Win press. Pair an
	// unassigned virtual key (the same menu-mask key AutoHotkey uses)
	// instead of releasing Win or changing Ctrl.
	const vkMask = 0xE8
	// If Windows rejects injection, leave the entire chord to the shell.
	return sendKeyPair(vkMask, 0, false)
}
