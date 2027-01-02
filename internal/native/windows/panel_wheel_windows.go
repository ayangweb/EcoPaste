//go:build windows

package windows

import "unsafe"

const (
	wmMouseWheel  = 0x020A
	wmMouseHWheel = 0x020E
)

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
// over either non-activating clipboard surface, so scrolling works even when
// Windows' inactive-window scrolling setting is disabled.
func (p *PanelFocus) routeInactiveWheel(mouse *mouseLLHookStruct, message uintptr) bool {
	target := p.wheelTarget(windowAtPoint(mouse.pt.x, mouse.pt.y))
	if target == 0 {
		return false
	}
	var keys uintptr
	for _, key := range wheelKeyStates {
		if down, _, _ := getAsyncKeyStatePanel.Call(key.vk); down&0x8000 != 0 {
			keys |= key.mask
		}
	}
	wp, lp := panelWheelParams(mouse.pt.x, mouse.pt.y, mouse.mouseData, keys)
	sent, _, _ := postMessagePanel.Call(target, message, wp, lp)
	return sent != 0
}

func (p *PanelFocus) wheelTarget(hit uintptr) uintptr {
	var capsule uintptr
	panelSubclassesMu.RLock()
	if sub := panelSubclasses[p.hwnd]; sub != nil && sub.binding != nil && sub.binding.owner == p.hwnd {
		capsule = sub.binding.capsule
	}
	panelSubclassesMu.RUnlock()
	return panelWheelTarget(p.hwnd, capsule, hit, p.realActive.Load())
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
