//go:build windows

package windows

import "unsafe"

const wmMouseWheel = 0x020A

// Win32 virtual-key codes mapped to WM_MOUSEWHEEL MK_* modifier flags.
var wheelKeyStates = [...]struct {
	vk   uintptr
	mask uintptr
}{
	{1, 1},
	{2, 2},
	{16, 4},
	{17, 8},
	{4, 16},
	{5, 32},
	{6, 64},
}

// routeInactiveWheel forwards mouse wheel input when the cursor is directly
// over the non-activating clipboard panel, so scrolling works even when
// Windows' inactive-window scrolling setting is disabled.
func (p *PanelFocus) routeInactiveWheel(mouse *mouseLLHookStruct) bool {
	if p.realActive.Load() {
		return false
	}
	hit := windowAtPoint(mouse.pt.x, mouse.pt.y)
	if hit == 0 || hit != p.hwnd {
		return false
	}
	var keys uintptr
	for _, key := range wheelKeyStates {
		if down, _, _ := getAsyncKeyStatePanel.Call(key.vk); down&0x8000 != 0 {
			keys |= key.mask
		}
	}
	wp, lp := panelWheelParams(mouse.pt.x, mouse.pt.y, mouse.mouseData, keys)
	sent, _, _ := postMessagePanel.Call(hit, wmMouseWheel, wp, lp)
	return sent != 0
}

func windowAtPoint(x, y int32) uintptr {
	var argument uintptr
	if unsafe.Sizeof(uintptr(0)) == 8 {
		argument = uintptr(uint64(uint32(x))) | uintptr(uint64(uint32(y)))<<32
	} else {
		pt := panelFocusPoint{x: x, y: y}
		argument = uintptr(unsafe.Pointer(&pt))
	}
	window, _, _ := windowFromPointPanel.Call(argument)
	return window
}
