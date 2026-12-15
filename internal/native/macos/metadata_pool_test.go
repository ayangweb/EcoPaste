//go:build darwin

package macos

import (
	"testing"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"
)

func TestNativeMetadataPoolsCopyValuesBeforeDraining(t *testing.T) {
	for _, test := range []struct {
		name        string
		class       string
		getter      string
		classMethod bool
		read        func() string
		want        string
	}{
		{name: "frontmost application", class: "NSWorkspace", getter: "frontmostApplication",
			read: func() string {
				app := FrontmostApp()
				return app.BundleID + "/" + app.Name
			}, want: "com.example.ecopaste.pool-test/Pool Test 应用"},
	} {
		t.Run(test.name, func(t *testing.T) {
			apple.WithAutoreleasePool(func() {
				fixture := newAutoreleaseFixture(t, false)
				defer fixture.object.Send(sel("release"))
				var temporary *autoreleaseFixture
				withNativeGetter(t, class(test.class), test.getter, test.classMethod,
					func(objc.ID, objc.SEL) objc.ID {
						temporary = newAutoreleaseFixture(t, true)
						return fixture.object
					}, func() {
						got := test.read()
						assertAutoreleaseDrained(t, temporary)
						if got != test.want {
							t.Errorf("metadata = %q, want %q", got, test.want)
						}
					})
			})
		})
	}
}

func TestFrontmostAppPoolPreservesMissingApplication(t *testing.T) {
	apple.WithAutoreleasePool(func() {
		var temporary *autoreleaseFixture
		fixture := newAutoreleaseFixture(t, false)
		fixture.object.Send(sel("release"))
		withNativeGetter(t, class("NSWorkspace"), "frontmostApplication", false,
			func(objc.ID, objc.SEL) objc.ID {
				temporary = newAutoreleaseFixture(t, true)
				return 0
			}, func() {
				if got := FrontmostApp(); got != (AppInfo{}) {
					t.Errorf("missing application = %+v", got)
				}
				assertAutoreleaseDrained(t, temporary)
			})
	})
}
