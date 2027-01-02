//go:build windows

package windows

import (
	"os"
	"unsafe"
)

func mouseHookProc(nCode, wParam, lParam uintptr) uintptr {
	if int32(nCode) < 0 {
		return nextHook(nCode, wParam, lParam)
	}
	p := activePanelFocus.Load()
	if p == nil || p.ended.Load() {
		return nextHook(nCode, wParam, lParam)
	}
	mouse := (*mouseLLHookStruct)(hookPointer(lParam))
	if mouse == nil {
		return nextHook(nCode, wParam, lParam)
	}
	if wParam != wmLButtonDown && wParam != wmRButtonDown && wParam != wmMButtonDown && wParam != wmMouseWheel && wParam != wmMouseHWheel {
		return nextHook(nCode, wParam, lParam)
	}
	if visible, _, _ := isWindowVisiblePanel.Call(p.hwnd); visible == 0 {
		return nextHook(nCode, wParam, lParam)
	}
	if wParam == wmMouseWheel || wParam == wmMouseHWheel {
		if p.routeInactiveWheel(mouse, wParam) {
			return 1
		}
		return nextHook(nCode, wParam, lParam)
	}
	inside := p.pointInsidePanel(mouse.pt.x, mouse.pt.y)
	if p.realActive.Load() {
		return nextHook(nCode, wParam, lParam)
	}
	if p.engaged.Load() {
		if !inside {
			p.loseFocus()
		}
		return nextHook(nCode, wParam, lParam)
	}
	if inside {
		p.Engage()
		if callback := p.callbacks.OnEngage; callback != nil {
			callback()
		}
	}
	return nextHook(nCode, wParam, lParam)
}

func (p *PanelFocus) pointInsidePanel(x, y int32) bool {
	if visible, _, _ := isWindowVisiblePanel.Call(p.hwnd); visible == 0 {
		return false
	}
	var bounds panelRect
	if ok, _, _ := getWindowRectPanel.Call(p.hwnd, uintptr(unsafe.Pointer(&bounds))); ok != 0 {
		if x >= bounds.left && x < bounds.right && y >= bounds.top && y < bounds.bottom {
			return true
		}
	}
	window := windowAtPoint(x, y)
	if window == 0 {
		return false
	}
	var pid uint32
	getWindowThreadProcessID.Call(window, uintptr(unsafe.Pointer(&pid)))
	if pid == uint32(os.Getpid()) {
		return true
	}
	root, _, _ := getAncestorPanel.Call(window, gaRoot)
	return root == p.hwnd
}
