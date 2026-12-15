//go:build darwin

package macos

import "github.com/ebitengine/purego/objc"

const activationPolicyRegular = 0

// Activate brings the app forward before a native updater presents its window.
func Activate() {
	onMain(func() {
		app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
		app.Send(sel("activateIgnoringOtherApps:"), true)
	})
}
