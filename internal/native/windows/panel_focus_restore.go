//go:build windows

package windows

import (
	"unsafe"
)

var getGUIThreadInfoPanel = user32.NewProc("GetGUIThreadInfo")

type panelGuiThreadInfo struct {
	cbSize        uint32
	flags         uint32
	hwndActive    uintptr
	hwndFocus     uintptr
	hwndCapture   uintptr
	hwndMenuOwner uintptr
	hwndMoveSize  uintptr
	hwndCaret     uintptr
	rcCaret       panelRect
}

// focusedWindowOf returns the control that owns keyboard input in root's
// thread. Restoring it after the panel had real focus is what lets paste land
// back in the same edit field instead of the window that reacquires the
// foreground.
func focusedWindowOf(root uintptr) uintptr {
	if root == 0 {
		return 0
	}
	thread, _, _ := getWindowThreadProcessID.Call(root, 0)
	if thread == 0 {
		return 0
	}
	var info panelGuiThreadInfo
	info.cbSize = uint32(unsafe.Sizeof(info))
	ok, _, _ := getGUIThreadInfoPanel.Call(thread, uintptr(unsafe.Pointer(&info)))
	if ok == 0 || info.hwndFocus == 0 || info.hwndFocus == root {
		return 0
	}
	if ancestor, _, _ := getAncestorPanel.Call(info.hwndFocus, gaRoot); ancestor != root {
		return 0
	}
	return info.hwndFocus
}

func (p *PanelFocus) captureTargetFocus() {
	target := p.target.Load()
	if target == 0 || target == p.hwnd {
		return
	}
	if focus := focusedWindowOf(target); focus != 0 {
		p.targetFocus.Store(focus)
	}
}
