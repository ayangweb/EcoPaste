package desktopui

import (
	"fmt"
	"math"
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

func TestPanelNoteBlockWrapsWithinTheContentColumn(t *testing.T) {
	for _, density := range []int{1, 3, 5} {
		for _, mode := range []settings.NoteDisplay{settings.NoteDisplayBoth, settings.NoteDisplayOnly} {
			t.Run(fmt.Sprintf("%s/%d", mode, density), func(t *testing.T) {
				note := "First line\nSecond line 📝 " + strings.Repeat("没有空格的长备注", 30)
				history := &fakeHistory{items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "Original content", Note: note}}}
				app := startPanelWithDisplay(t, history, presentation.PanelDisplay{TextMaxLines: density, NoteDisplay: mode})
				blockID := "history-row-note-one"
				wantLines := min(density, 2)
				if mode == settings.NoteDisplayOnly {
					blockID = "history-row-note-replacement-one"
					wantLines = density
				}
				block := app.WaitFor("id:"+blockID, time.Second)
				text := app.Find("id:" + blockID + " >> text:First line")
				icon := app.Find("id:history-row-note-icon-one")
				column := app.Find("id:history-row-content-one")
				if text.MaxLines != wantLines || text.Frame.Size.Height > core.Points(15*wantLines)+0.5 || text.Frame.Size.Height < 14.5 {
					t.Fatalf("note exceeds its density limit: lines=%d frame=%+v want=%d", text.MaxLines, text.Frame, wantLines)
				}
				if text.TextStyle.Font.Size != 12 || text.TextStyle.Font.Weight != ui.Regular || text.TextStyle.LineHeight != 15 {
					t.Fatalf("note did not use a regular 12pt/15pt hierarchy: %+v", text.TextStyle)
				}
				if block.Frame.Size.Width > column.Frame.Size.Width+0.5 || block.Frame.Size.Height > core.Points(15*wantLines+8)+0.5 {
					t.Fatalf("long note expanded its content column or height: block=%+v column=%+v", block.Frame, column.Frame)
				}
				textFrame, blockFrame, iconFrame := text.WindowFrame(), block.WindowFrame(), icon.WindowFrame()
				if textFrame.Origin.X < iconFrame.Origin.X+iconFrame.Size.Width+5.5 || textFrame.Origin.X+textFrame.Size.Width > blockFrame.Origin.X+blockFrame.Size.Width-7.5 {
					t.Fatalf("wrapped text overlapped the icon or trailing padding: text=%+v icon=%+v block=%+v", textFrame, iconFrame, blockFrame)
				}
				if iconFrame.Size.Width != 13 || iconFrame.Size.Height != 13 ||
					math.Abs(float64(iconFrame.Origin.Y-blockFrame.Origin.Y)-5) > 0.5 || math.Abs(float64(textFrame.Origin.Y-blockFrame.Origin.Y)-4) > 0.5 {
					t.Fatalf("icon should align to the first line with 4pt content padding: icon=%+v text=%+v block=%+v", iconFrame, textFrame, blockFrame)
				}
				if block.Props.Label != i18n.T(i18n.NoteDetailPrefix)+note || strings.HasPrefix(text.Text, i18n.T(i18n.NoteDetailPrefix)) {
					t.Fatal("note should expose its full semantic label without repeating a visible prefix")
				}
				if block.Props.Description != "" {
					t.Fatal("the visual tooltip repeated the full accessible note as a second description")
				}
				if mode == settings.NoteDisplayBoth && strings.ContainsAny(text.Text, "\r\n\t") {
					t.Fatal("separate note did not collapse display whitespace")
				}
			})
		}
	}
}

func TestPanelNoteBlockTracksSelectionAndTheme(t *testing.T) {
	for _, os := range []core.OS{core.OSWindows, core.OSLinux} {
		t.Run(string(os), func(t *testing.T) {
			history := &fakeHistory{items: []presentation.HistoryItem{
				{ID: "one", Kind: "text", Title: "First clip", Note: "First annotation"},
				{ID: "two", Kind: "text", Title: "Second clip", Note: "Second annotation"},
			}, panelOptions: presentation.HistoryPanelOptions{Display: presentation.PanelDisplay{TextMaxLines: 3, NoteDisplay: settings.NoteDisplayBoth}}}
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return ClipboardPanel(Model{History: history})(cx) },
				nsgotest.Environment(core.Environment{OS: os, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive}), nsgotest.Size(420, 612))
			app.WaitFor("id:history-row-note-one", time.Second)
			for _, dark := range []bool{false, true, false} {
				app.SetEnvironment(core.Environment{OS: os, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive, Dark: dark})
				theme := core.DefaultTheme().Light
				if dark {
					theme = core.DefaultTheme().Dark
				}
				p := ui.Palette{Text: theme.Text, OnAccent: theme.AccentText}
				for _, selected := range []string{"two", "one"} {
					app.Press("text:" + map[string]string{"one": "First clip", "two": "Second clip"}[selected])
					for _, id := range []string{"one", "two"} {
						isSelected := id == selected
						app.WaitUntil(time.Second, func() bool {
							block := app.Find("id:history-row-note-" + id)
							text := app.Find("id:history-row-note-" + id + " >> text:annotation")
							icon := app.Find("id:history-row-note-icon-" + id)
							wantText, wantIcon := panelLabelInk(p, dark), panelSecondaryInk(p, dark)
							if isSelected {
								wantText, wantIcon = p.OnAccent, ui.Alpha(p.OnAccent, 0.85)
							}
							return block.Style.Background == historyRowNoteFill(p, dark, isSelected) && text.TextStyle.Color == wantText && firstTint(icon) == wantIcon
						})
					}
				}
			}
		})
	}
}

func TestPanelNoteTooltipKeepsMultilineTextAndRowInteraction(t *testing.T) {
	for _, mode := range []settings.NoteDisplay{settings.NoteDisplayBoth, settings.NoteDisplayOnly} {
		t.Run(string(mode), func(t *testing.T) {
			fullNote := "First note line\n" + strings.Repeat("Important context. ", 20)
			history := &fakeHistory{items: []presentation.HistoryItem{
				{ID: "one", Kind: "text", Title: "First clip"},
				{ID: "two", Kind: "text", Title: "Second clip", Note: fullNote},
			}}
			app := startPanelWithDisplay(t, history, presentation.PanelDisplay{TextMaxLines: 3, NoteDisplay: mode})
			blockID := "history-row-note-two"
			if mode == settings.NoteDisplayOnly {
				blockID = "history-row-note-replacement-two"
			}
			app.WaitFor("id:"+blockID, time.Second)
			app.WaitUntil(time.Second, func() bool { return app.Animated("id:panel-root").Opacity == 1 })
			rowSize := app.Find("id:history-row-two").Frame.Size
			tipText := i18n.T(i18n.NoteDetailPrefix) + strings.TrimSpace(fullNote)
			app.Hover("id:" + blockID)
			app.Advance(600 * time.Millisecond)
			tip := app.WaitFor("text:"+tipText, time.Second)
			if tip.Text != tipText || app.Find("id:"+blockID).Props.Description != "" {
				t.Fatalf("the full multiline tooltip changed its text or duplicated the accessible label: text=%q description=%q", tip.Text, app.Find("id:"+blockID).Props.Description)
			}
			if app.Find("id:history-row-two").Frame.Size != rowSize {
				t.Fatal("showing the complete note tooltip changed the row layout")
			}
			app.Press("id:" + blockID)
			app.Key("mod+m")
			app.WaitFor("id:note-editor-input", time.Second)
			app.Key("escape")
			app.WaitForGone("id:note-editor-input", time.Second)
			app.Focus("id:history-list")
			app.Key("up")
			app.Key("down")
			app.Key("mod+c")
			waitHistory(t, app, history, func(h *fakeHistory) bool { return h.copiedID == "two" })
		})
	}
}

func TestPanelNoteHoverDoesNotShowACompetingTooltip(t *testing.T) {
	app := startRowRevealTest(t, presentation.HistoryItem{Kind: "text", Title: "Original headline", Note: "Annotation\nfull details"}, core.OSWindows, false)
	app.Hover("id:history-row-one")
	app.Advance(time.Second)
	app.WaitFor("text:Original headline", time.Second)
	if app.Exists("text:Annotation") {
		t.Fatal("hover mode showed a note tooltip while revealing the original content")
	}
}

func TestPanelNoteBlockClearsAcrossListReuse(t *testing.T) {
	items := make([]presentation.HistoryItem, 96)
	for i := range items {
		items[i] = presentation.HistoryItem{ID: fmt.Sprint(i), Kind: "text", Title: fmt.Sprintf("Clip %02d", i)}
		if i%2 == 0 {
			items[i].Note = fmt.Sprintf("Annotation %02d\nFull context %02d", i, i)
		}
	}
	app := startPanelWithDisplay(t, &fakeHistory{items: items}, presentation.PanelDisplay{TextMaxLines: 3, NoteDisplay: settings.NoteDisplayBoth})
	app.WaitFor("id:history-row-note-0", time.Second)
	app.WaitUntil(time.Second, func() bool { return app.Animated("id:panel-root").Opacity == 1 })
	app.Hover("id:history-row-note-0")
	app.Advance(600 * time.Millisecond)
	app.WaitFor("text:"+items[0].Note, time.Second)
	app.Scroll("id:history-list", 50000)
	app.Scroll("id:history-list", 50000)
	app.Advance(time.Second)
	app.WaitFor("text:Clip 95", time.Second)
	app.WaitForGone("text:"+items[0].Note, time.Second)
	block := app.WaitFor("id:history-row-note-94", time.Second)
	if block.Props.Label != i18n.T(i18n.NoteDetailPrefix)+items[94].Note || app.Exists("id:history-row-note-icon-95") {
		t.Fatal("recycled rows retained another clip's note or decorated an unannotated clip")
	}
	app.Scroll("id:history-list", -50000)
	block = app.WaitFor("id:history-row-note-0", time.Second)
	if block.Props.Label != i18n.T(i18n.NoteDetailPrefix)+items[0].Note || app.Exists("id:history-row-note-icon-1") {
		t.Fatal("scrolling back did not restore each clip's own annotation state")
	}
	app.Hover("id:history-search")
	app.Hover("id:history-row-note-0")
	app.Advance(200 * time.Millisecond)
	app.Scroll("id:history-list", 50000)
	app.Advance(time.Second)
	if app.Exists("text:" + items[0].Note) {
		t.Fatal("a pending hover timer reopened the note tooltip after scrolling")
	}
	app.Scroll("id:history-list", -50000)
	app.Hover("id:history-search")
	app.Hover("id:history-row-note-0")
	app.Advance(600 * time.Millisecond)
	app.WaitFor("text:"+items[0].Note, time.Second)
}
