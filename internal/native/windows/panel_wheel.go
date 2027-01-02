package windows

// panelWheelTarget limits manual wheel forwarding to the panel's two exact
// surfaces. The capsule remains non-activating even when IME input activates
// the main window, while an active main window receives its own native wheel.
func panelWheelTarget(owner, capsule, hit uintptr, mainActive bool) uintptr {
	if owner == 0 || hit == 0 {
		return 0
	}
	if hit == owner {
		if mainActive {
			return 0
		}
		return owner
	}
	if hit == capsule {
		return capsule
	}
	return 0
}

// panelWheelParams packs a WM_MOUSEWHEEL message's wParam and lParam with
// signed screen coordinates (including monitors left of the primary display)
// while preserving fractional wheel deltas for precision touchpads.
func panelWheelParams(x, y int32, data uint32, keys uintptr) (uintptr, uintptr) {
	return uintptr(data&0xffff0000) | keys, uintptr(uint16(x)) | uintptr(uint16(y))<<16
}
