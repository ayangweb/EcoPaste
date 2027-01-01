//go:build windows || linux

package desktopapp

import (
	"fmt"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/desktopui"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestShellMiddleClickHookOnlyFollowsGlobalOpenSetting(t *testing.T) {
	for _, open := range []bool{false, true} {
		for _, action := range []settings.MiddleClickAction{settings.MiddleClickDisabled, settings.MiddleClickCopy, settings.MiddleClickPaste, settings.MiddleClickPastePlain} {
			t.Run(fmt.Sprintf("open=%v/action=%s", open, action), func(t *testing.T) {
				cfg := settings.Default()
				cfg.Clipboard.Content.MiddleClickAction = action
				cfg.Clipboard.Window.MiddleClick = open
				pages := make(chan string, 2)
				var desktopShell *shell
				app := nsgotest.StartApp(t, func(cx *core.Scope) {
					nsgo.SetMainView(cx, func(*core.Scope) core.Node { return core.View{} })
					desktopShell = newShell(cx, cfg, func(page string) { pages <- page }, func() {})
				}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, CanWatchPointer: true}))
				check := func(want bool) {
					t.Helper()
					app.Settle()
					if got := app.WatchingPointer(); got != want {
						t.Fatalf("global pointer hook=%v, want %v for local action=%s", got, want, action)
					}
					app.PointerEvent(core.PointerEvent{Kind: core.PointerDown, Button: core.MouseButtonMiddle, Clicks: 1})
					app.Settle()
					select {
					case page := <-pages:
						if !want || page != desktopui.PageHistory {
							t.Fatalf("global middle click opened %q with enabled=%v", page, want)
						}
					default:
						if want {
							t.Fatal("enabled global middle click did not open history")
						}
					}
				}
				check(open)
				desktopShell.syncMiddleClick(!open)
				check(!open)
			})
		}
	}
}
