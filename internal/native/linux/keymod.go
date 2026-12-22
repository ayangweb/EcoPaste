//go:build linux

package linux

import (
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego"
)

// gdkControlMask is GDK_CONTROL_MASK from gdktypes.h.
const gdkControlMask = 1 << 2

// keymodPollIntervalMs matches the panel's key hint polling interval. GDK
// belongs to the GTK main thread, so a GLib timeout samples the modifier state
// there and ControlHeld reads the cached result from any goroutine.
const keymodPollIntervalMs = 16

var (
	keymodOnce sync.Once
	keymodOK   bool
	keymodAPI  struct {
		displayDefault         func() uintptr
		displayGetDefaultSeat  func(display uintptr) uintptr
		seatGetKeyboard        func(seat uintptr) uintptr
		deviceGetModifierState func(device uintptr) uint32
		timeoutAdd             func(interval uint32, fn uintptr, data uintptr) uint32
	}

	keymodPollCallbackOnce sync.Once
	keymodPollCallback     uintptr
	keymodPollStarted      atomic.Bool
	keymodControlHeld      atomic.Bool
)

func loadKeymod() {
	var (
		gtk  uintptr
		glib uintptr
		err  error
	)
	for _, name := range []string{"libgtk-4.so.1", "libgtk-4.so"} {
		if gtk, err = purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil && gtk != 0 {
			break
		}
	}
	if err != nil || gtk == 0 {
		return
	}
	for _, name := range []string{"libglib-2.0.so.0", "libglib-2.0.so"} {
		if glib, err = purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil && glib != 0 {
			break
		}
	}
	if err != nil || glib == 0 {
		return
	}
	purego.RegisterLibFunc(&keymodAPI.timeoutAdd, glib, "g_timeout_add")
	gtkSymbols := []struct {
		name string
		dst  any
	}{
		{"gdk_display_get_default", &keymodAPI.displayDefault},
		{"gdk_display_get_default_seat", &keymodAPI.displayGetDefaultSeat},
		{"gdk_seat_get_keyboard", &keymodAPI.seatGetKeyboard},
		{"gdk_device_get_modifier_state", &keymodAPI.deviceGetModifierState},
	}
	for _, symbol := range gtkSymbols {
		if address, err := purego.Dlsym(gtk, symbol.name); err != nil || address == 0 {
			return
		}
		purego.RegisterLibFunc(symbol.dst, gtk, symbol.name)
	}
	keymodPollCallbackOnce.Do(func() {
		keymodPollCallback = purego.NewCallback(pollControlHeld)
	})
	keymodOK = true
}

// ModifierHeldSupported reports whether the GDK modifier query is available.
func ModifierHeldSupported() bool {
	keymodOnce.Do(loadKeymod)
	return keymodOK
}

// pollControlHeld runs on the GTK main thread from the GLib timeout. Returning
// 1 keeps the source scheduled.
func pollControlHeld(uintptr) int32 {
	if !keymodOK {
		return 0
	}
	keymodControlHeld.Store(queryControlHeld())
	return 1
}

func queryControlHeld() bool {
	display := keymodAPI.displayDefault()
	if display == 0 {
		return false
	}
	seat := keymodAPI.displayGetDefaultSeat(display)
	if seat == 0 {
		return false
	}
	keyboard := keymodAPI.seatGetKeyboard(seat)
	if keyboard == 0 {
		return false
	}
	return keymodAPI.deviceGetModifierState(keyboard)&gdkControlMask != 0
}

func startControlHeldPolling() {
	if !keymodPollStarted.CompareAndSwap(false, true) {
		return
	}
	queued := runOnGTKThread(func() {
		if keymodAPI.timeoutAdd(keymodPollIntervalMs, keymodPollCallback, 0) == 0 {
			keymodPollStarted.Store(false)
			return
		}
		keymodControlHeld.Store(queryControlHeld())
	})
	if !queued {
		keymodPollStarted.Store(false)
	}
}

// ControlHeld reports whether either Control key is down. It reads the GDK
// modifier state cached by a GLib timeout on the GTK main thread, so it may be
// called from any goroutine. NSGo's held-key tracking pauses while the search
// field owns focus, which is why the panel needs this platform query.
func ControlHeld() bool {
	keymodOnce.Do(loadKeymod)
	if !keymodOK {
		return false
	}
	startControlHeldPolling()
	return keymodControlHeld.Load()
}
