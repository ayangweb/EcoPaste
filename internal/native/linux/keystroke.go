//go:build linux

package linux

import (
	"fmt"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
)

const (
	keysymControlLeft = 0xffe3
	keysymV           = 0x0076
	pasteFocusDelay   = 80 * time.Millisecond
)

// SendPaste focuses the previous application window and injects Ctrl+V into
// it through XTEST, independent of the keyboard layout's keymap for the v key.
func SendPaste() error {
	if err := FocusPreviousApp(); err != nil {
		return fmt.Errorf("focus previous window: %w", err)
	}
	time.Sleep(pasteFocusDelay)
	conn, err := xgb.NewConn()
	if err != nil {
		return fmt.Errorf("connect X display: %w", err)
	}
	defer conn.Close()
	if err := xtest.Init(conn); err != nil {
		return fmt.Errorf("init XTEST: %w", err)
	}
	setup := xproto.Setup(conn)
	count := byte(setup.MaxKeycode - setup.MinKeycode + 1)
	mapping, err := xproto.GetKeyboardMapping(conn, setup.MinKeycode, count).Reply()
	if err != nil {
		return fmt.Errorf("read keyboard mapping: %w", err)
	}
	control, ok := findKeycode(mapping, setup.MinKeycode, keysymControlLeft)
	if !ok {
		return fmt.Errorf("keymap has no Control_L key")
	}
	v, ok := findKeycode(mapping, setup.MinKeycode, keysymV)
	if !ok {
		return fmt.Errorf("keymap has no v key")
	}
	sequence := []struct {
		eventType byte
		keycode   byte
	}{
		{xproto.KeyPress, control},
		{xproto.KeyPress, v},
		{xproto.KeyRelease, v},
		{xproto.KeyRelease, control},
	}
	for _, step := range sequence {
		if err := xtest.FakeInputChecked(conn, step.eventType, step.keycode, 0, 0, 0, 0, 0).Check(); err != nil {
			return fmt.Errorf("inject paste keystroke: %w", err)
		}
		time.Sleep(8 * time.Millisecond)
	}
	return nil
}

func findKeycode(mapping *xproto.GetKeyboardMappingReply, firstKeycode xproto.Keycode, keysym uint32) (byte, bool) {
	width := int(mapping.KeysymsPerKeycode)
	if width == 0 {
		return 0, false
	}
	for index, sym := range mapping.Keysyms {
		if uint32(sym) != keysym {
			continue
		}
		return byte(firstKeycode) + byte(index/width), true
	}
	return 0, false
}
