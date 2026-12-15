//go:build darwin

package macos

import (
	"fmt"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func BenchmarkSettingsAppsUnchanged(b *testing.B) {
	for _, count := range []int{1, 128, 512} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			b.ReportAllocs()
			onMain(func() {
				pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
				defer pool.Send(sel("drain"))
				view := newSettings(settingsEmitterFunc(func(string, any) {}))
				defer view.Close()
				apps := make([]presentation.SettingsApp, count)
				for index := range apps {
					apps[index] = presentation.SettingsApp{
						ID: fmt.Sprintf("com.example.app%d", index), Name: fmt.Sprintf("App %d", index),
						Mode: sourceapp.ModeAllowed,
					}
				}
				values := presentation.SettingsValues{Apps: apps}
				view.applyApps(values)
				for b.Loop() {
					view.applyApps(values)
				}
			})
		})
	}
}
