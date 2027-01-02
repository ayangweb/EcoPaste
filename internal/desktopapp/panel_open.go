package desktopapp

import "github.com/ayangweb/EcoPaste/internal/desktopui"

// applyPanelOpenDefaults runs before revealing a hidden panel. A visible
// panel keeps any temporary pin change when focus or keyboard ownership returns.
func applyPanelOpenDefaults(model desktopui.Model, wasVisible bool) {
	if wasVisible || model.Pinned == nil || model.History == nil {
		return
	}
	if model.History.OpenBehavior().DefaultPinned {
		model.Pinned.Set(true)
	}
}
