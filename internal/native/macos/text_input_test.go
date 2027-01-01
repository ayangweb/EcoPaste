//go:build darwin

package macos

import "testing"

func TestSharedTextInputsHideNativeFocusRing(t *testing.T) {
	onMain(func() {
		input := newTextInput(settingsControlHeight)
		defer input.close()
		if got := send[int64](input.field, sel("focusRingType")); got != nativeFocusRingNone {
			t.Fatalf("text input focus ring = %d, want NSFocusRingTypeNone", got)
		}
		if got := send[int64](input.control, sel("focusRingType")); got != nativeFocusRingNone {
			t.Fatalf("text input chrome focus ring = %d, want NSFocusRingTypeNone", got)
		}

		area := newTextArea(132)
		defer area.close()
		if got := send[int64](area.text, sel("focusRingType")); got != nativeFocusRingNone {
			t.Fatalf("text area focus ring = %d, want NSFocusRingTypeNone", got)
		}
		if got := send[int64](area.scroll, sel("focusRingType")); got != nativeFocusRingNone {
			t.Fatalf("text area scroll focus ring = %d, want NSFocusRingTypeNone", got)
		}
		if got := send[int64](area.control, sel("focusRingType")); got != nativeFocusRingNone {
			t.Fatalf("text area chrome focus ring = %d, want NSFocusRingTypeNone", got)
		}
	})
}
