package windows

// panelWheelParams packs a WM_MOUSEWHEEL message's wParam and lParam with
// signed screen coordinates (including monitors left of the primary display)
// while preserving fractional wheel deltas for precision touchpads.
func panelWheelParams(x, y int32, data uint32, keys uintptr) (uintptr, uintptr) {
	return uintptr(data&0xffff0000) | keys, uintptr(uint16(x)) | uintptr(uint16(y))<<16
}
