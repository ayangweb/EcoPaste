package desktopui

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

func TestPanelClearButtonRemainsAvailableWithEmptyHistory(t *testing.T) {
	app := startPanel(t, Model{History: &fakeHistory{}})
	clear := app.WaitFor("id:history-clear", 2*time.Second)
	if clear.Props.Disabled {
		t.Fatal("clear history button is disabled on empty history, want macOS-enabled state")
	}

	app.Press("id:history-clear")
	app.WaitFor("id:clear-confirm", 2*time.Second)
	app.Press("id:clear-cancel")
	app.WaitFor("id:history-search", 2*time.Second)

	app.SetEnvironment(core.Environment{
		OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive, Dark: true,
	})
	app.WaitUntil(2*time.Second, func() bool {
		views := app.Query("id:history-clear")
		return len(views) == 1 && !views[0].Props.Disabled
	})
	app.Press("id:history-clear")
	app.WaitFor("id:clear-confirm", 2*time.Second)
}
