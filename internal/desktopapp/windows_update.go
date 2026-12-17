//go:build windows

package desktopapp

import (
	"log/slog"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/core"
)

// checkWindowsUpdates runs NSGo's updater check from the about page. WinSparkle
// owns its own window when available; otherwise the result is shown with a
// native alert so the button always gives feedback.
func checkWindowsUpdates(app *core.Scope) {
	app.Post(func() { showWindowsUpdateCheck(app) })
}

func showWindowsUpdateCheck(app *core.Scope) {
	if core.UpdaterStatus(app).Managed == core.UpdaterDevelopment {
		showWindowsAlert(app, i18n.T(i18n.UpdateDevelopmentTitle), i18n.T(i18n.UpdateDevelopmentBody))
		return
	}
	app.CheckForUpdates(core.UpdateRequest{Background: false}, func(result core.UpdateCheck) {
		if result.Shown {
			return
		}
		if result.Err != nil {
			slog.Error("check for updates", "module", "desktopapp.update", "error", result.Err)
			showWindowsAlert(app, i18n.T(i18n.UpdateCheckFailedTitle), i18n.T(i18n.UpdateCheckFailedBody))
			return
		}
		current := result.Current
		if current == "" {
			current = core.App().Version
		}
		if result.Version != "" && result.URL != "" {
			app.ShowAlert(core.AlertConfig{
				Title:   i18n.T(i18n.UpdateAvailableTitle),
				Message: i18n.Tf(i18n.UpdateAvailableBody, result.Version, current),
				Actions: []core.AlertAction{
					{Label: i18n.T(i18n.UpdateOpenDownload)},
					{Label: i18n.T(i18n.CommonCancel), Role: core.AlertCancel},
				},
			}, func(index int) {
				if index != 0 {
					return
				}
				app.OpenURL(result.URL, func(opened bool) {
					if !opened {
						showWindowsAlert(app, i18n.T(i18n.ErrorOpenLink), result.URL)
					}
				})
			})
			return
		}
		showWindowsAlert(app, i18n.T(i18n.UpdateUpToDateTitle), i18n.Tf(i18n.UpdateUpToDateBody, current))
	})
}

func showWindowsAlert(app *core.Scope, title, message string) {
	app.ShowAlert(core.AlertConfig{
		Title:   title,
		Message: message,
		Actions: []core.AlertAction{{Label: i18n.T(i18n.CommonConfirm), Role: core.AlertCancel}},
	}, nil)
}
