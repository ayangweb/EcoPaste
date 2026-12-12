//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
)

func BenchmarkPanelNavLayout(b *testing.B) {
	previous := i18n.Current()
	defer i18n.SetLanguage(string(previous))
	for _, language := range []i18n.Language{i18n.LanguageZhCN, i18n.LanguageEnUS} {
		b.Run(string(language), func(b *testing.B) {
			i18n.SetLanguage(string(language))
			b.ReportAllocs()
			onMain(func() {
				pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
				defer pool.Send(sel("drain"))
				nav, close := newPanelNavLayoutFixture()
				defer close()
				for b.Loop() {
					iteration := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
					nav.width = 420
					nav.layout()
					iteration.Send(sel("drain"))
				}
			})
		})
	}
}

func BenchmarkPanelNavDraw(b *testing.B) {
	previous := i18n.Current()
	defer i18n.SetLanguage(string(previous))
	for _, language := range []i18n.Language{i18n.LanguageZhCN, i18n.LanguageEnUS} {
		b.Run(string(language), func(b *testing.B) {
			i18n.SetLanguage(string(language))
			b.ReportAllocs()
			onMain(func() {
				pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
				defer pool.Send(sel("drain"))
				nav, close := newPanelNavLayoutFixture()
				defer close()
				nav.width = 420
				nav.layout()
				for index, capsule := range nav.capsules {
					capsule.Send(sel("setTag:"), int64(index))
					navsByCapsule[capsule] = nav
					defer delete(navsByCapsule, capsule)
				}
				capsule := nav.capsules[1]
				navCapsuleHovers[capsule] = &transition{value: 0.5}
				defer delete(navCapsuleHovers, capsule)
				image := objc.ID(class("NSImage")).Send(sel("alloc")).Send(sel("initWithSize:"), CGSize{Width: 420, Height: panelNavHeight})
				defer image.Send(sel("release"))
				image.Send(sel("lockFocus"))
				defer image.Send(sel("unlockFocus"))
				for b.Loop() {
					iteration := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
					drawNavCapsule(capsule, sel("drawRect:"), bounds(capsule))
					iteration.Send(sel("drain"))
				}
			})
		})
	}
}
