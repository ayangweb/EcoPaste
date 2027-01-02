//go:build darwin

package macos

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"
)

// This opt-in fixture draws the real settings page using synthetic values;
// it does not open the clipboard service, user settings or history.
func TestSettingsDefaultPinSnapshots(t *testing.T) {
	directory := os.Getenv("ECOPASTE_DEFAULT_PIN_SNAPSHOTS")
	if directory == "" {
		t.Skip("set ECOPASTE_DEFAULT_PIN_SNAPSHOTS to inspect native default pin settings")
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		language := i18n.Current()
		defer i18n.SetLanguage(string(language))
		for _, locale := range []struct{ name, language string }{{"zh", "zh-CN"}, {"en", "en-US"}} {
			i18n.SetLanguage(locale.language)
			view := newSettings(settingsEmitterFunc(func(string, any) {}))
			view.SetProp("tab", "interaction")
			view.SetProp("values", presentation.SettingsValues{
				DefaultPinned: true, WindowPosition: string(settings.PositionFollowCursor),
				AutoPaste: string(settings.AutoPasteDoubleClickPaste), MiddleClickAction: string(settings.MiddleClickDisabled),
				NoteDisplay: string(settings.NoteDisplayHover),
				CopySound:   presentation.SoundSettings{Effect: string(settings.SoundTap)},
				PasteSound:  presentation.SoundSettings{Effect: string(settings.SoundDrop)},
			})
			window := objc.ID(class("NSWindow")).Send(sel("alloc")).Send(
				sel("initWithContentRect:styleMask:backing:defer:"),
				CGRect{Origin: CGPoint{X: 100, Y: 100}, Size: CGSize{Width: settingsWidth, Height: settingsMaximumContentHeight}},
				uint64(1), uint64(2), false)
			window.Send(sel("setReleasedWhenClosed:"), false)
			window.Send(sel("setContentView:"), view.view)
			window.Send(sel("orderFront:"), objc.ID(0))
			for _, theme := range []struct{ name, appearance string }{
				{"light", "NSAppearanceNameAqua"}, {"dark", "NSAppearanceNameDarkAqua"},
			} {
				appearance := namedAppearance(theme.appearance)
				window.Send(sel("setAppearance:"), appearance)
				path := filepath.Join(directory, "default-pin-"+locale.name+"-"+theme.name+".png")
				block := apple.NewBlock(func(_ objc.Block) {
					view.view.Send(sel("setWantsLayer:"), true)
					view.view.Send(sel("layer")).Send(sel("setBackgroundColor:"),
						objc.ID(classNSColor).Send(sel("windowBackgroundColor")).Send(sel("CGColor")))
					until := objc.ID(class("NSDate")).Send(sel("dateWithTimeIntervalSinceNow:"), 0.2)
					objc.ID(class("NSRunLoop")).Send(sel("currentRunLoop")).Send(sel("runUntilDate:"), until)
					view.view.Send(sel("displayIfNeeded"))
					rect := bounds(view.view)
					bitmap := view.view.Send(sel("bitmapImageRepForCachingDisplayInRect:"), rect)
					view.view.Send(sel("cacheDisplayInRect:toBitmapImageRep:"), rect, bitmap)
					data := bitmap.Send(sel("representationUsingType:properties:"), uint64(4),
						objc.ID(class("NSDictionary")).Send(sel("dictionary")))
					if data == 0 || !send[bool](data, sel("writeToFile:atomically:"), nsString(path), true) {
						t.Errorf("could not save settings snapshot to %s", path)
					}
				})
				appearance.Send(sel("performAsCurrentDrawingAppearance:"), objc.ID(block))
				block.Release()
			}
			view.Close()
			window.Send(sel("close"))
			window.Send(sel("release"))
		}
	})
}
