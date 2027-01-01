//go:build windows || linux

package desktopapp

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestShellPlainMiddleClickDoesNotInstallGlobalHook(t *testing.T) {
	cfg := settings.Default()
	cfg.Clipboard.Content.MiddleClickAction = settings.MiddleClickPastePlain
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		nsgo.SetMainView(cx, func(*core.Scope) core.Node { return core.View{} })
		newShell(cx, cfg, func(string) { t.Error("plain-paste-only configuration opened the panel") }, func() {})
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, CanWatchPointer: true}))
	if app.WatchingPointer() {
		t.Fatal("plain-paste-only configuration installed a global pointer hook")
	}
	app.PointerEvent(core.PointerEvent{Kind: core.PointerDown, Button: core.MouseButtonMiddle, Clicks: 1})
	app.Settle()
}
