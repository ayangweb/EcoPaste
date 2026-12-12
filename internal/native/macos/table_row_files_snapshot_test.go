//go:build darwin

package macos

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

// This fixture uses temporary files and the real panel without reading the
// pasteboard, user settings or history. Set ECOPASTE_FILE_ROW_SNAPSHOTS to save it.
func TestHistoryFileRowSnapshots(t *testing.T) {
	directory := os.Getenv("ECOPASTE_FILE_ROW_SNAPSHOTS")
	if directory == "" {
		t.Skip("set ECOPASTE_FILE_ROW_SNAPSHOTS to inspect native file rows")
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	var rows []presentation.HistoryRow
	for index, name := range []string{
		"报告-notes.txt",
		"报告📎-a-very-long-file-name-that-keeps-the-available-space.md",
	} {
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
		icon := filepath.Join(root, name+".png")
		if err := os.WriteFile(icon, FileIconPNG(path), 0o600); err != nil {
			t.Fatal(err)
		}
		missing := index == 1
		if missing {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		}
		rows = append(rows, presentation.HistoryRow{ID: name, Kind: "files", Detail: "文件 · 刚刚", Files: []presentation.HistoryFile{
			{Name: name, IconPath: icon, Missing: missing},
		}})
	}
	rows = append(rows,
		presentation.HistoryRow{ID: "fallbacks", Kind: "files", Detail: "文件 · 2 分钟前", Files: []presentation.HistoryFile{
			{Name: "archived-report.pdf", Missing: true},
			{Name: "HapiGo_2026-12-07_12.51.15.png", IsImage: true, Missing: true},
			{Name: "Project Assets", IsDir: true, Missing: true},
		}},
		presentation.HistoryRow{ID: "highlighted", Kind: "files", Detail: "文件 · 16 小时前", Files: []presentation.HistoryFile{
			{Name: "报告📎-selected-file-with-search-highlight.txt", IconPath: rows[0].Files[0].IconPath, Missing: true},
		}},
	)
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		panel := NewPanel(nil).(*Panel)
		panel.cx = selectionTestEmitter(func(string, any) {})
		panel.pinned = true
		window := objc.ID(class("NSWindow")).Send(sel("alloc")).Send(
			sel("initWithContentRect:styleMask:backing:defer:"),
			CGRect{Origin: CGPoint{X: 80, Y: 100}, Size: CGSize{Width: 420, Height: 440}}, uint64(1), uint64(2), false)
		window.Send(sel("setReleasedWhenClosed:"), false)
		window.Send(sel("setTitle:"), nsString("EcoPaste File Row Check"))
		window.Send(sel("setContentView:"), panel.view)
		defer func() {
			panel.Close()
			window.Send(sel("close"))
			window.Send(sel("release"))
		}()
		panel.SetProp("rows", rows)
		panel.SetProp("total", int64(len(rows)))
		window.Send(sel("orderFront:"), objc.ID(0))
		for _, theme := range []struct{ name, appearance string }{
			{"light", "NSAppearanceNameAqua"}, {"dark", "NSAppearanceNameDarkAqua"},
		} {
			window.Send(sel("setAppearance:"), namedAppearance(theme.appearance))
			for _, query := range []string{"", "报告"} {
				panel.SetProp("query", query)
				panel.selectRow(1)
				down := objc.ID(class("NSEvent")).Send(
					sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"),
					uint64(10), CGPoint{}, functionModifier|numericPadModifier, 0.0,
					objc.Send[int64](window, sel("windowNumber")), objc.ID(0), nsString("\uf701"), nsString("\uf701"), false, keyDownArrow)
				panel.table.Send(sel("keyDown:"), down)
				panel.table.Send(sel("keyDown:"), down)
				if panel.selection != "highlighted" {
					t.Error("file-row keyboard selection did not reach the last row")
				}
				until := objc.ID(class("NSDate")).Send(sel("dateWithTimeIntervalSinceNow:"), 0.2)
				objc.ID(class("NSRunLoop")).Send(sel("currentRunLoop")).Send(sel("runUntilDate:"), until)
				panel.view.Send(sel("displayIfNeeded"))
				rect := bounds(panel.view)
				bitmap := panel.view.Send(sel("bitmapImageRepForCachingDisplayInRect:"), rect)
				panel.view.Send(sel("cacheDisplayInRect:toBitmapImageRep:"), rect, bitmap)
				data := bitmap.Send(sel("representationUsingType:properties:"), uint64(4),
					objc.ID(class("NSDictionary")).Send(sel("dictionary")))
				name := "files-" + theme.name
				if query != "" {
					name += "-search"
				}
				path := filepath.Join(directory, name+".png")
				if data == 0 || !objc.Send[bool](data, sel("writeToFile:atomically:"), nsString(path), true) {
					t.Errorf("could not save native file rows to %s", path)
				}
			}
		}
	})
}
