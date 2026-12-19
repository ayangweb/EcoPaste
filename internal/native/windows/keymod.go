//go:build windows

package windows

var getAsyncKeyState = user32.NewProc("GetAsyncKeyState")

const keyDownMask = 0x8000

// ControlHeld reports whether either Control key is down. It reads the
// system state directly so hint overlays still follow the modifier while a
// text field owns keyboard focus, where NSGo's held-key tracking pauses.
func ControlHeld() bool {
	state, _, _ := getAsyncKeyState.Call(vkControl)
	return state&keyDownMask != 0
}
