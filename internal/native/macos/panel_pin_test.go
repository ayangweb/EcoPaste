//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
)

func TestPanelDefaultPinCommandAndManualToggleStayInSync(t *testing.T) {
	onMain(func() {
		panel := NewPanel(nil).(*Panel)
		var changes []bool
		panel.cx = previewTestEmitter(func(name string, value any) {
			if name == "pinChanged" {
				changes = append(changes, value.(bool))
			}
		})
		defer panel.Close()
		window := newPanelFixtureWindow(t, panel, CGRect{Size: CGSize{Width: 420, Height: 440}})
		defer window.Send(sel("release"))
		defer window.Send(sel("close"))
		showPanelFixtureWindow(window)
		assertPin := func(want bool) {
			t.Helper()
			if panel.pinned != want || panel.canBlurHide() == want {
				t.Errorf("pin=%v blur hide=%v, want pin=%v", panel.pinned, panel.canBlurHide(), want)
			}
			key := i18n.PanelPinWindow
			if want {
				key = i18n.PanelUnpinWindow
			}
			if label := goString(panel.pin.Send(sel("accessibilityLabel"))); label != i18n.T(key) {
				t.Errorf("pin label = %q, want %q", label, i18n.T(key))
			}
			if len(changes) == 0 || changes[len(changes)-1] != want {
				t.Errorf("pin changes = %v, want last %v", changes, want)
			}
			if level := send[int64](window, sel("level")); level != panelWindowLevel {
				t.Errorf("window level = %d, want %d", level, panelWindowLevel)
			}
		}
		panel.Command("setWindowPinned", true)
		assertPin(true)
		panel.Command("setWindowPinned", true)
		assertPin(true)
		panel.Command("toggleWindowPinned", nil)
		assertPin(false)
		panel.Command("setWindowPinned", "invalid")
		assertPin(false)
		panel.Command("setWindowPinned", true)
		assertPin(true)
		panel.Command("setWindowPinned", false)
		assertPin(false)
	})
}
