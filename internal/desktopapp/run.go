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

type runner struct {
	model     desktopui.Model
	theme     string
	language  string
	onReady   func(*core.Scope)
	closeFunc func() error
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
	nsgo.Run(func(cx *core.Scope) core.Node {
		i18n.Bind(cx)
		if current.onReady != nil {
			current.onReady(cx)
		}
		applyTheme(cx, current.theme)
		i18n.Publish(i18n.ResolveLanguage(current.language, ""))
		return desktopui.App{Model: current.model}.Render(cx)
	}, nsgo.WindowSize(960, 640))
	return nil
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
