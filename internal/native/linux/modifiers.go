//go:build linux

package linux

import (
	"context"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

const (
	modifierPollInterval   = 10 * time.Millisecond
	modifierReleaseTimeout = 600 * time.Millisecond
)

var pasteModifierKeysyms = [...]uint32{
	0xffe1, // Shift_L
	0xffe2, // Shift_R
	0xffe3, // Control_L
	0xffe4, // Control_R
	0xffe7, // Meta_L
	0xffe8, // Meta_R
	0xffe9, // Alt_L
	0xffea, // Alt_R
	0xffeb, // Super_L
	0xffec, // Super_R
}

// WaitForModifiersReleased waits for the shortcut's modifier keys to be
// released before injecting Ctrl+V through XTEST. It degrades to an immediate
// return when key state cannot be inspected, so a display quirk never blocks
// the paste.
func WaitForModifiersReleased(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	conn, err := xgb.NewConn()
	if err != nil {
		return nil
	}
	defer conn.Close()
	setup := xproto.Setup(conn)
	if len(setup.Roots) == 0 {
		return nil
	}
	count := byte(setup.MaxKeycode - setup.MinKeycode + 1)
	mapping, err := xproto.GetKeyboardMapping(conn, setup.MinKeycode, count).Reply()
	if err != nil {
		return nil
	}
	keycodes := make([]byte, 0, len(pasteModifierKeysyms))
	seen := make(map[byte]bool, len(pasteModifierKeysyms))
	for _, sym := range pasteModifierKeysyms {
		keycode, ok := findKeycode(mapping, setup.MinKeycode, sym)
		if !ok || seen[keycode] {
			continue
		}
		seen[keycode] = true
		keycodes = append(keycodes, keycode)
	}
	if len(keycodes) == 0 {
		return nil
	}
	deadline := time.NewTimer(modifierReleaseTimeout)
	defer deadline.Stop()
	ticker := time.NewTicker(modifierPollInterval)
	defer ticker.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		reply, err := xproto.QueryKeymap(conn).Reply()
		if err != nil || reply == nil {
			return nil
		}
		pressed := false
		for _, keycode := range keycodes {
			if int(keycode/8) < len(reply.Keys) && reply.Keys[keycode/8]&(1<<(keycode%8)) != 0 {
				pressed = true
				break
			}
		}
		if !pressed {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return nil
		case <-ticker.C:
		}
	}
}
