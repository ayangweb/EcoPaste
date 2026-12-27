//go:build darwin

package main

import (
	"github.com/ayangweb/EcoPaste/internal/app"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/nsgo-dev/nsgo"
)

func main() {
	application := new(app.Application)
	defer application.Close()
	nsgo.Run(application.Run,
		nsgo.HideDock(),
		nsgo.LaunchData(app.LegacyLoginLaunchData),
		nsgo.Component(macos.PanelComponent, macos.NewPanel),
		nsgo.Component(macos.SettingsComponent, macos.NewSettings),
	)
}
