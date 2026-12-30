//go:build darwin

package macos

import "testing"

func TestPanelSearchFieldHidesNativeFocusRing(t *testing.T) {
	onMain(func() {
		panel := NewPanel(nil).(*Panel)
		defer panel.Close()
		if got := send[int64](panel.search, sel("focusRingType")); got != 1 {
			t.Fatalf("search field focus ring = %d, want NSFocusRingTypeNone", got)
		}
	})
}
