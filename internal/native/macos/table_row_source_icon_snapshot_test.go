//go:build darwin

package macos

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

// This fixture renders history rows without source application icons using the
// real panel, without reading the pasteboard, user settings or history. Set
// ECOPASTE_ROW_KIND_SNAPSHOTS to save the bitmaps.
func TestHistoryRowKindIconSnapshots(t *testing.T) {
	directory := os.Getenv("ECOPASTE_ROW_KIND_SNAPSHOTS")
	if directory == "" {
		t.Skip("set ECOPASTE_ROW_KIND_SNAPSHOTS to inspect native row kind icons")
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	image := writeHistoryRowTestImage(t, "image.png")
	rows := []presentation.HistoryRow{
		{ID: "text", Kind: "text", Title: "Copied value: draft-2027-01",
			Preview: "The first original content stays visible.", Detail: "Text · 2 minutes ago"},
		{ID: "image", Kind: "image", Title: "Screenshot annotation", ImagePath: image,
			ImageWidth: 8, ImageHeight: 6, Detail: "Image · 12 minutes ago"},
		{ID: "files", Kind: "files", Detail: "Files · 20 minutes ago", Files: []presentation.HistoryFile{
			{Name: "Meeting notes.md"}, {Name: "Roadmap.pdf"},
		}},
	}
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		panel := NewPanel(nil).(*Panel)
		panel.cx = selectionTestEmitter(func(string, any) {})
		panel.pinned = true
		window := newPanelFixtureWindow(t, panel, CGRect{Origin: CGPoint{X: 80, Y: 100}, Size: CGSize{Width: 420, Height: 320}})
		defer func() {
			panel.Close()
			window.Send(sel("close"))
			window.Send(sel("release"))
		}()
		panel.SetProp("rows", rows)
		panel.SetProp("total", int64(len(rows)))
		showPanelFixtureWindow(window)
		for _, theme := range []struct{ name, appearance string }{
			{"light", "NSAppearanceNameAqua"}, {"dark", "NSAppearanceNameDarkAqua"},
		} {
			window.Send(sel("setAppearance:"), namedAppearance(theme.appearance))
			panel.selectRow(0)
			until := objc.ID(class("NSDate")).Send(sel("dateWithTimeIntervalSinceNow:"), 0.2)
			objc.ID(class("NSRunLoop")).Send(sel("currentRunLoop")).Send(sel("runUntilDate:"), until)
			panel.view.Send(sel("displayIfNeeded"))
			rect := bounds(panel.view)
			bitmap := panel.view.Send(sel("bitmapImageRepForCachingDisplayInRect:"), rect)
			panel.view.Send(sel("cacheDisplayInRect:toBitmapImageRep:"), rect, bitmap)
			data := bitmap.Send(sel("representationUsingType:properties:"), uint64(4),
				objc.ID(class("NSDictionary")).Send(sel("dictionary")))
			path := filepath.Join(directory, "row-kind-icons-"+theme.name+".png")
			if data == 0 || !objc.Send[bool](data, sel("writeToFile:atomically:"), nsString(path), true) {
				t.Errorf("could not save native row kind icons to %s", path)
			}
		}
	})
}
