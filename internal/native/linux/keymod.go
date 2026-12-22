//go:build linux

package linux

import (
	"sync"

	"github.com/ebitengine/purego"
)

// gdkControlMask is GDK_CONTROL_MASK from gdktypes.h.
const gdkControlMask = 1 << 2

var (
	keymodOnce sync.Once
	keymodOK   bool
	keymod     struct {
		displayDefault         func() uintptr
		displayGetDefaultSeat  func(display uintptr) uintptr
		seatGetKeyboard        func(seat uintptr) uintptr
		deviceGetModifierState func(device uintptr) uint32
	}
)

func loadKeymod() {
	var (
		lib uintptr
		err error
	)
	for _, name := range []string{"libgtk-4.so.1", "libgtk-4.so"} {
		if lib, err = purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_LOCAL); err == nil && lib != 0 {
			break
		}
	}
	if err != nil || lib == 0 {
		return
	}
	symbols := []struct {
		name string
		dst  any
	}{
		{"gdk_display_get_default", &keymod.displayDefault},
		{"gdk_display_get_default_seat", &keymod.displayGetDefaultSeat},
		{"gdk_seat_get_keyboard", &keymod.seatGetKeyboard},
		{"gdk_device_get_modifier_state", &keymod.deviceGetModifierState},
	}
	for _, symbol := range symbols {
		if address, err := purego.Dlsym(lib, symbol.name); err != nil || address == 0 {
			return
		}
		purego.RegisterLibFunc(symbol.dst, lib, symbol.name)
	}
	keymodOK = true
}

// ModifierHeldSupported reports whether the GDK modifier query is available.
func ModifierHeldSupported() bool {
	keymodOnce.Do(loadKeymod)
	return keymodOK
}

// ControlHeld reports whether either Control key is down. It asks GDK for the
// seat keyboard's modifier state so the panel's shortcut hints keep following
// the modifier while the search field owns focus, where NSGo's held-key
// tracking pauses. Call it from the GTK main thread only.
func ControlHeld() bool {
	keymodOnce.Do(loadKeymod)
	if !keymodOK {
		return false
	}
	display := keymod.displayDefault()
	if display == 0 {
		return false
	}
	seat := keymod.displayGetDefaultSeat(display)
	if seat == 0 {
		return false
	}
	keyboard := keymod.seatGetKeyboard(seat)
	if keyboard == 0 {
		return false
	}
	return keymod.deviceGetModifierState(keyboard)&gdkControlMask != 0
}
