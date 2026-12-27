//go:build linux

package linux

import (
	"testing"

	"github.com/jezek/xgb/xproto"
)

func TestFindKeycode(t *testing.T) {
	mapping := &xproto.GetKeyboardMappingReply{
		KeysymsPerKeycode: 2,
		Keysyms: []xproto.Keysym{
			0x0061, 0x0041,
			keysymV, 0x0056,
			0x0063, 0x0043,
		},
	}
	keycode, ok := findKeycode(mapping, 38, keysymV)
	if !ok || keycode != 39 {
		t.Fatalf("findKeycode(v) = %d, %v; want 39, true", keycode, ok)
	}
	if _, ok := findKeycode(mapping, 38, keysymControlLeft); ok {
		t.Fatal("found a keysym missing from the mapping")
	}
}
