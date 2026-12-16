//go:build windows || linux

// Package desktopapp assembles the NSGo desktop shell shared by Windows and
// Linux. Windows connects it to the real data and settings stores; Linux
// mounts the same interface with a placeholder model until its services exist.
package desktopapp

import (
	"github.com/ayangweb/EcoPaste/internal/desktopui"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
)

const navigationBuffer = 4

type runner struct {
	model      desktopui.Model
	theme      string
	language   string
	beforeView func(app *core.Scope)
	onApp      func(app *core.Scope, navigate func(page string))
	closeFunc  func() error
}

// Run starts the desktop application and blocks until it exits.
func Run() error {
	current, err := newPlatformRunner()
	if err != nil {
		return err
	}
	if current.closeFunc != nil {
		defer current.closeFunc()
	}
	navigate := make(chan string, navigationBuffer)
	current.model.Navigate = navigate
	sendPage := func(page string) {
		select {
		case navigate <- page:
		default:
		}
	}
	nsgo.Run(func(app *core.Scope) {
		i18n.Bind(app)
		applyTheme(app, current.theme)
		i18n.Publish(i18n.ResolveLanguage(current.language, ""))
		if current.beforeView != nil {
			current.beforeView(app)
		}
		nsgo.SetMainView(app, func(cx *core.Scope) core.Node {
			return desktopui.App{Model: current.model}.Render(cx)
		})
		if current.onApp != nil {
			current.onApp(app, sendPage)
		}
	}, nsgo.WindowSize(960, 640))
	return nil
}

// wireFocusLossHide hides the main window after it loses focus, matching the
// macOS clipboard panel. The UI reports focus loss from the shared lifecycle
// signal; the host owns the window command.
func wireFocusLossHide(app *core.Scope, model *desktopui.Model) {
	model.OnFocusLost = func() {
		app.Post(func() {
			if window := app.MainWindow(); window != nil && window.Visible() {
				window.Hide()
			}
		})
	}
}

func applyTheme(cx *core.Scope, theme string) {
	switch theme {
	case "light":
		cx.SetAppearance(core.AppearanceLight)
	case "dark":
		cx.SetAppearance(core.AppearanceDark)
	default:
		cx.SetAppearance(core.AppearanceSystem)
	}
}
