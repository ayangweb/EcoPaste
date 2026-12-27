package desktopui

import "github.com/nsgo-dev/nsgo/core"

// UseEnglishKeyLabels shows shortcut key names as Enter, Space, Backspace and
// so on in every UI language, like the native macOS views, instead of NSGo's
// localized key words.
func UseEnglishKeyLabels() {
	core.SetKeyLabelLookup(nil)
}
