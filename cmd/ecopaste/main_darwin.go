//go:build darwin

package main

import (
	"github.com/ayangweb/EcoPaste/internal/app"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/update"
	"github.com/nsgo-dev/nsgo"
)

func main() {
	update.ConfigureUpdaterHTTP()
	application := new(app.Application)
	defer application.Close()
	nsgo.Run(application.Run,
		nsgo.HideDock(),
		nsgo.Component(macos.PanelComponent, macos.NewPanel),
		nsgo.Component(macos.SettingsComponent, macos.NewSettings),
	)
}
