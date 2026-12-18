//go:build windows

package desktopapp

import (
	"context"
	"time"

	"github.com/ayangweb/EcoPaste/internal/desktopui"
	"github.com/nsgo-dev/nsgo/core"
)

// windowsUpdateCheckTimeout bounds a manual check so a stalled updater feed
// cannot leave the settings window showing its progress toast forever.
const windowsUpdateCheckTimeout = 30 * time.Second

type windowsUpdateAnswer struct {
	development bool
	check       core.UpdateCheck
}

// checkWindowsUpdates runs NSGo's updater check for the About page, tray menu
// and application menu. WinSparkle owns its own window when available;
// otherwise the outcome is returned so the settings window reports it with its
// own toasts and update dialog rather than a separate native alert window.
func checkWindowsUpdates(app *core.Scope) (desktopui.UpdateCheck, error) {
	done := make(chan windowsUpdateAnswer, 1)
	app.Post(func() {
		if core.UpdaterStatus(app).Managed == core.UpdaterDevelopment {
			done <- windowsUpdateAnswer{development: true}
			return
		}
		app.CheckForUpdates(core.UpdateRequest{Background: false}, func(result core.UpdateCheck) {
			done <- windowsUpdateAnswer{check: result}
		})
	})
	ctx, cancel := context.WithTimeout(app.Context(), windowsUpdateCheckTimeout)
	defer cancel()
	select {
	case answer := <-done:
		if answer.development {
			return desktopui.UpdateCheck{Development: true}, nil
		}
		result := answer.check
		if result.Shown {
			return desktopui.UpdateCheck{Handled: true}, nil
		}
		if result.Err != nil {
			return desktopui.UpdateCheck{}, result.Err
		}
		current := result.Current
		if current == "" {
			current = core.App().Version
		}
		return desktopui.UpdateCheck{Current: current, Version: result.Version, URL: result.URL}, nil
	case <-ctx.Done():
		return desktopui.UpdateCheck{}, ctx.Err()
	}
}
