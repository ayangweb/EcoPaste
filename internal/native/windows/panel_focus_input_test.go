//go:build windows

package windows

import "testing"

func TestSpaceForwardsAsKeyNotChar(t *testing.T) {
	if forwardsKeyAsChar(0x20) {
		t.Fatal("space must be forwarded as a key so NSGo's keymap can toggle the preview")
	}
	if isTextCandidateKey(0x20) {
		t.Fatal("space must not trigger the IME real-activation path")
	}
	for _, vk := range []uint32{'A', '1', 0xBA, 0xDC} {
		if !forwardsKeyAsChar(vk) {
			t.Fatalf("text key 0x%X stopped using direct WM_CHAR forwarding", vk)
		}
	}
}
