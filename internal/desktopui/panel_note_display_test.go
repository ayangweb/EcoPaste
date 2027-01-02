package desktopui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

type noteDisplayRowCase struct {
	name     string
	item     presentation.HistoryItem
	original string
}

func noteDisplayRowCases(t *testing.T) []noteDisplayRowCase {
	t.Helper()
	imagePath := writePanelImage(t)
	return []noteDisplayRowCase{
		{"text", presentation.HistoryItem{Kind: "text", Title: "Original content\nOriginal body"}, "text:Original content"},
		{"html", presentation.HistoryItem{Kind: "text", SubKind: "html", Title: "Original marked-up content"}, "text:Original marked-up content"},
		{"rtf", presentation.HistoryItem{Kind: "text", SubKind: "rtf", Title: "Original formatted content"}, "text:Original formatted content"},
		{"url", presentation.HistoryItem{Kind: "text", SubKind: "url", Title: "https://example.com"}, "text:https://example.com"},
		{"color", presentation.HistoryItem{Kind: "text", SubKind: "color", Title: "#f7788f"}, "id:history-color-swatch-one"},
		{"image", presentation.HistoryItem{Kind: "image", Title: "Image title", ImagePath: imagePath, ImageWidth: 100, ImageHeight: 50}, "id:history-row-image-one"},
		{"image file", presentation.HistoryItem{Kind: "files", Title: "Image file", ImagePath: imagePath, ImageWidth: 100, ImageHeight: 50, Files: []presentation.HistoryFile{{Name: "picture.png"}}}, "id:history-row-image-one"},
		{"files", presentation.HistoryItem{Kind: "files", Title: "File names", Files: []presentation.HistoryFile{{Name: "first.txt"}, {Name: "second.txt"}}}, "text:second.txt"},
	}
}

func TestPanelNoteDisplayForEveryKind(t *testing.T) {
	cases := noteDisplayRowCases(t)
	for _, os := range []core.OS{core.OSWindows, core.OSLinux} {
		for _, mode := range []settings.NoteDisplay{settings.NoteDisplayBoth, settings.NoteDisplayHover, settings.NoteDisplayOnly} {
			for _, tc := range cases {
				t.Run(fmt.Sprintf("%s/%s/%s", os, mode, tc.name), func(t *testing.T) {
					item := tc.item
					item.ID = "one"
					item.Note = "  My note\n" + strings.Repeat("long note ", 25)
					history := &fakeHistory{items: []presentation.HistoryItem{item}, panelOptions: presentation.HistoryPanelOptions{Display: presentation.PanelDisplay{
						TextMaxLines: 3, ImageMaxHeight: 64, FileMaxCount: 3, NoteDisplay: mode,
					}}}
					app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
						return ClipboardPanel(Model{History: history})(cx)
					}, nsgotest.Environment(core.Environment{OS: os, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive}), nsgotest.Size(420, 612))
					app.WaitUntil(time.Second, func() bool { return app.Animated("id:panel-root").Opacity == 1 })
					noteSelector := "id:history-row-content-one >> text:My note"
					note := app.WaitFor(noteSelector, time.Second)
					rowSize := app.Find("id:history-row-one").Frame.Size
					if mode == settings.NoteDisplayBoth {
						original := app.WaitFor(tc.original, time.Second)
						if note.TextStyle.Font.Size != 12 || note.TextStyle.LineHeight != 15 || note.Frame.Size.Height > 30.5 {
							t.Fatalf("secondary note should use at most two 12pt/15pt lines: style=%+v frame=%+v", note.TextStyle, note.Frame)
						}
						if note.MaxLines != 2 || int(note.Ellipsize) != int(core.EllipsizeTail) || strings.ContainsAny(note.Text, "\r\n\t") {
							t.Fatalf("long note should wrap within its line limit and truncate at its tail: lines=%d, ellipsize=%v", note.MaxLines, note.Ellipsize)
						}
						block := app.Find("id:history-row-note-one")
						meta := app.WaitFor("id:history-row-content-one >> text:"+presentation.TypeName(item.Kind, item.SubKind), time.Second)
						if absoluteOriginY(block) < absoluteOriginY(original)+float64(original.Frame.Size.Height)+5.5 || absoluteOriginY(meta) < absoluteOriginY(block)+float64(block.Frame.Size.Height)+5.5 {
							t.Fatal("note block should follow original content and precede metadata with 6pt spacing")
						}
						app.Hover(tc.original)
						app.Settle()
						if got := app.Find(tc.original); got == nil || got.ID != original.ID {
							t.Fatal("hover replaced the original content in both mode")
						}
					} else {
						if app.Exists(tc.original) || app.Exists("id:history-row-note-one") {
							t.Fatal("note replacement exposed original content or added a secondary note")
						}
						app.Hover(noteSelector)
						if mode == settings.NoteDisplayHover {
							app.WaitFor(tc.original, time.Second)
							app.WaitForGone(noteSelector, time.Second)
							app.Hover("id:history-search")
							app.WaitFor(noteSelector, time.Second)
							app.WaitForGone(tc.original, time.Second)
							return
						}
						app.Settle()
						if app.Exists(tc.original) {
							t.Fatal("hover exposed original content in note-only mode")
						}
					}
					if got := app.Find(noteSelector); got == nil || got.ID != note.ID || app.Find("id:history-row-one").Frame.Size != rowSize {
						t.Fatal("hover changed the note or row height in a fixed display mode")
					}
				})
			}
		}
	}
}

func TestPanelNoteDisplayOmitsBlankNotes(t *testing.T) {
	cases := noteDisplayRowCases(t)
	for _, mode := range []settings.NoteDisplay{settings.NoteDisplayBoth, settings.NoteDisplayHover, settings.NoteDisplayOnly} {
		for _, tc := range cases {
			t.Run(fmt.Sprintf("%s/%s", mode, tc.name), func(t *testing.T) {
				item := tc.item
				item.ID = "one"
				item.Note = " \n\t　"
				history := &fakeHistory{items: []presentation.HistoryItem{item}}
				app := startPanelWithDisplay(t, history, presentation.PanelDisplay{TextMaxLines: 3, ImageMaxHeight: 64, FileMaxCount: 3, NoteDisplay: mode})
				original := app.WaitFor(tc.original, time.Second)
				rowSize := app.Find("id:history-row-one").Frame.Size
				app.Hover(tc.original)
				app.Settle()
				if got := app.Find(tc.original); got == nil || got.ID != original.ID || app.Exists("id:history-row-note-one") || app.Exists("id:history-row-note-icon-one") || app.Find("id:history-row-one").Frame.Size != rowSize {
					t.Fatal("whitespace-only note changed original content or row height")
				}
			})
		}
	}
}

func TestPanelNoteDisplayRefreshKeepsScopeAndSelection(t *testing.T) {
	history := selectionHistoryFixture(3)
	history.updates = make(chan struct{}, 1)
	for i := range history.items {
		history.items[i].Note = "Note " + history.items[i].ID
	}
	history.panelOptions.Display = presentation.PanelDisplay{TextMaxLines: 3, NoteDisplay: settings.NoteDisplayOnly}
	var state *panelState
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		preparePanelScope(cx)
		state = newPanelState(cx, Model{History: history, Pinned: core.NewSignal(cx, true)})
		return panelMainRoot(cx, state, state.model)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(420, 560))
	app.WaitFor("text:Note 0", time.Second)
	app.Type("id:history-search", "Card")
	waitHistory(t, app, history.fakeHistory, func(h *fakeHistory) bool { return len(h.queries) > 1 && h.queries[len(h.queries)-1].Keyword == "Card" })
	app.PressWith("text:Note 2", core.Modifiers{Control: true})
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 2), time.Second)
	app.Hover("id:history-search")
	noteHeight := app.Find("id:history-row-0").Frame.Size.Height
	for _, mode := range []settings.NoteDisplay{settings.NoteDisplayBoth, settings.NoteDisplayHover, settings.NoteDisplayOnly, settings.NoteDisplayBoth, settings.NoteDisplayOnly} {
		history.mu.Lock()
		history.panelOptions.Display.NoteDisplay = mode
		history.mu.Unlock()
		history.updates <- struct{}{}
		if mode == settings.NoteDisplayBoth {
			app.WaitFor("text:Card 0", time.Second)
			app.WaitFor("id:history-row-note-0", time.Second)
			app.WaitUntil(time.Second, func() bool { return app.Find("id:history-row-0").Frame.Size.Height > noteHeight })
		} else {
			app.WaitForGone("id:history-row-note-0", time.Second)
			app.WaitForGone("text:Card 0", time.Second)
			app.WaitUntil(time.Second, func() bool { return app.Find("id:history-row-0").Frame.Size.Height == noteHeight })
		}
		check := make(chan bool, 1)
		app.Post(func() {
			check <- state.query.Get() == "Card" && state.selectedID.Get() == "2" && slices.Equal(state.multi.Request(presentation.BatchCopy, "").IDs, []string{"0", "2"})
		})
		if !waitEvent(t, app, check) {
			t.Fatal("display mode refresh replaced the query, focused row or selected items")
		}
		if mode == settings.NoteDisplayHover {
			app.Hover("id:history-row-0")
			app.WaitFor("text:Card 0", time.Second)
		}
	}
}

func TestPanelBothNoteDisplayHighlightsAndRecolorsNotes(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{
		{ID: "one", Kind: "text", Title: "shared original", Note: "shared annotation"},
		{ID: "two", Kind: "text", Title: "shared second", Note: "shared second note"},
	}}
	app := startPanelWithDisplay(t, history, presentation.PanelDisplay{TextMaxLines: 3, NoteDisplay: settings.NoteDisplayBoth})
	app.Type("id:history-search", "shared")
	// Highlights update before the debounced list result, which selects the
	// first row. Finish that reload before checking keyboard selection ink.
	waitHistory(t, app, history, func(h *fakeHistory) bool {
		return len(h.queries) > 0 && h.queries[len(h.queries)-1].Keyword == "shared"
	})
	app.WaitFor("id:history-footer >> text:"+labelCount(2), time.Second)
	for _, dark := range []bool{false, true} {
		env := panelTestEnv(core.LifecycleActive)
		env.Dark = dark
		app.SetEnvironment(env)
		background := core.RGB(highlightBackgroundLight)
		accentInk := core.DefaultTheme().Light.AccentText
		if dark {
			background = core.RGB(highlightBackgroundDark)
			accentInk = core.DefaultTheme().Dark.AccentText
		}
		for _, selector := range []string{"text:shared original", "id:history-row-note-one >> text:" + presentation.HistoryNotePreview("shared annotation")} {
			app.WaitUntil(time.Second, func() bool {
				bg, ink, ok := highlightAt(app, selector, "shared")
				return ok && bg == background && ink == core.RGB(highlightForeground)
			})
		}
		note := app.Find("id:history-row-note-one >> text:" + presentation.HistoryNotePreview("shared annotation"))
		if note.TextStyle.Color != accentInk {
			t.Fatal("selected note did not use the full selection ink")
		}
	}
	app.Focus("id:history-list")
	app.Key("down")
	app.WaitUntil(time.Second, func() bool {
		note := app.Find("id:history-row-note-two >> text:" + presentation.HistoryNotePreview("shared second note"))
		return note.TextStyle.Color == core.DefaultTheme().Dark.AccentText
	})
	first := app.Find("id:history-row-note-one >> text:" + presentation.HistoryNotePreview("shared annotation"))
	darkPalette := ui.Palette{Text: core.DefaultTheme().Dark.Text}
	if first.TextStyle.Color != panelLabelInk(darkPalette, true) {
		t.Fatal("unselected note did not restore the primary dark ink")
	}
}
