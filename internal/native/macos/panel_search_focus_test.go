//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func reopenSearchPanel(t *testing.T, f *interactionFixture) {
	t.Helper()
	f.window.Send(sel("orderOut:"), objc.ID(0))
	showPanelFixtureWindow(f.window)
	f.window.Send(sel("makeKeyWindow"))
	responder := send[objc.ID](f.window, sel("firstResponder"))
	if !f.panel.searchOwnsResponder(responder) {
		t.Fatalf("reopening did not restore default search focus: responder=%x", responder)
	}
	f.events = nil
}

func TestPanelSearchEmptyArrowsRespectDisabledBindingsAndPreview(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		p := f.panel
		reopenSearchPanel(t, f)
		p.shortcuts.PreviousCollectionEnabled = false
		p.shortcuts.NextCollectionEnabled = false
		for _, key := range []uint16{keyLeftArrow, keyRightArrow} {
			sendSearchPanelKey(f, key, functionModifier|numericPadModifier)
		}
		if p.favoriteOnly || p.groupID != "" || p.searchText() != "" {
			t.Fatal("disabled collection binding changed the collection or search")
		}
		assertInteractionEvents(t, f)
		p.shortcuts.PreviousCollectionEnabled = true
		p.shortcuts.NextCollectionEnabled = true
		p.setPreview(presentation.PreviewContent{Active: true, Text: "Synthetic preview"})
		p.focusSearch()
		f.events = nil
		for _, key := range []uint16{keyLeftArrow, keyRightArrow} {
			sendSearchPanelKey(f, key, functionModifier|numericPadModifier)
		}
		if !p.previewing || p.favoriteOnly || p.groupID != "" {
			t.Fatal("empty search beneath a preview changed collection or closed the preview")
		}
		assertInteractionEvents(t, f)
	})
}

func sendSearchPanelKey(f *interactionFixture, key uint16, flags uint64) {
	app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
	app.Send(sel("sendEvent:"), interactionKeyEvent(f.window, key, flags, false))
}

func clickSearchPanelView(f *interactionFixture, view objc.ID, point CGPoint) {
	point = send[CGPoint](view, sel("convertPoint:toView:"), point, objc.ID(0))
	app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
	mouse := func(kind uint64) objc.ID {
		return objc.ID(class("NSEvent")).Send(
			sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
			kind, point, uint64(0), 1.0, send[int64](f.window, sel("windowNumber")),
			objc.ID(0), int64(0), int64(1), float32(1))
	}
	app.Send(sel("postEvent:atStart:"), mouse(2), false)
	app.Send(sel("sendEvent:"), mouse(1))
}

func TestPanelSearchDefaultFocusNavigatesCollectionsThroughNativeEvents(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		p := f.panel
		p.SetProp("groups", overflowingNavGroups)
		reopenSearchPanel(t, f)
		sendSearchPanelKey(f, keyRightArrow, functionModifier|numericPadModifier)
		if !p.favoriteOnly || p.groupID != "" || p.searchText() != "" {
			t.Fatalf("right after opening selected group=%q favorite=%v query=%q", p.groupID, p.favoriteOnly, p.searchText())
		}
		sendSearchPanelKey(f, keyDownArrow, functionModifier|numericPadModifier)
		if p.selection != "two" || !p.searchOwnsResponder(send[objc.ID](f.window, sel("firstResponder"))) {
			t.Fatal("Down did not move the row while retaining default field-editor focus")
		}
		sendSearchPanelKey(f, keyRightArrow, functionModifier|numericPadModifier)
		if p.groupID != overflowingNavGroups[0].ID || p.favoriteOnly {
			t.Fatal("Down then Right did not reach the first custom group")
		}
		sendSearchPanelKey(f, keyLeftArrow, functionModifier|numericPadModifier)
		if !p.favoriteOnly {
			t.Fatal("Left did not return to Favorites")
		}
		// A real row click is also a reachable list-focus path.
		rect := send[CGRect](p.table, sel("rectOfRow:"), int64(0))
		clickSearchPanelView(f, p.table, CGPoint{X: 30, Y: rect.Origin.Y + rect.Size.Height/2})
		if send[objc.ID](f.window, sel("firstResponder")) != p.table {
			t.Fatal("clicking a history row did not focus the native table")
		}
		sendSearchPanelKey(f, keyRightArrow, 0)
		if p.groupID != overflowingNavGroups[0].ID {
			t.Fatal("Right after clicking a row did not switch collection")
		}
	})
}

func TestPanelSearchExplicitEmptyFocusNavigatesCollections(t *testing.T) {
	for _, method := range []string{"click field editor", "search shortcut"} {
		t.Run(method, func(t *testing.T) {
			withInteractionPanel(t, func(f *interactionFixture) {
				p := f.panel
				reopenSearchPanel(t, f)
				if method == "click field editor" {
					rect := bounds(p.search)
					clickSearchPanelView(f, p.search, CGPoint{X: rect.Size.Width / 2, Y: rect.Size.Height / 2})
				} else {
					sendSearchPanelKey(f, keyF, commandModifier)
				}
				sendSearchPanelKey(f, keyRightArrow, functionModifier|numericPadModifier)
				if !p.favoriteOnly || !p.searchOwnsResponder(send[objc.ID](f.window, sel("firstResponder"))) {
					t.Fatal("explicit empty search did not navigate collections while retaining native editor focus")
				}
				sendSearchPanelKey(f, keyLeftArrow, functionModifier|numericPadModifier)
				if p.favoriteOnly || p.groupID != "" {
					t.Fatal("Left did not return to All")
				}
			})
		})
	}
}

func TestPanelSearchTypingThenClearingRestoresCollectionNavigation(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		p := f.panel
		reopenSearchPanel(t, f)
		sendSearchPanelKey(f, keyE, 0)
		if p.query != "e" || p.searchText() != "e" {
			t.Fatalf("default search did not receive typed input: query=%q", p.query)
		}
		reopenSearchPanel(t, f)
		editor := send[objc.ID](p.search, sel("currentEditor"))
		editor.Send(sel("setSelectedRange:"), NSRange{})
		sendSearchPanelKey(f, keyRightArrow, 0)
		if p.favoriteOnly || p.groupID != "" {
			t.Fatal("a restored nonempty query lost its text-editing arrow")
		}
		if caret := send[NSRange](editor, sel("selectedRange")); caret.Location != 1 || caret.Length != 0 {
			t.Fatalf("Right in nonempty search did not move the native caret: %+v", caret)
		}
		sendSearchPanelKey(f, keyLeftArrow, 0)
		if caret := send[NSRange](editor, sel("selectedRange")); caret.Location != 0 || caret.Length != 0 {
			t.Fatalf("Left in nonempty search did not move the native caret: %+v", caret)
		}
		sendSearchPanelKey(f, keyRightArrow, 0)
		sendSearchPanelKey(f, keyDelete, 0)
		if p.query != "" || p.searchText() != "" {
			t.Fatalf("native Backspace did not clear the query: query=%q", p.query)
		}
		sendSearchPanelKey(f, keyRightArrow, 0)
		if !p.favoriteOnly || p.groupID != "" {
			t.Fatal("clearing a typed query did not restore collection navigation")
		}
	})
}

func TestPanelSearchSelectionAndIMEKeepNativeArrows(t *testing.T) {
	for _, mode := range []string{"selection", "composition"} {
		t.Run(mode, func(t *testing.T) {
			withInteractionPanel(t, func(f *interactionFixture) {
				p := f.panel
				reopenSearchPanel(t, f)
				editor := send[objc.ID](p.search, sel("currentEditor"))
				if mode == "selection" {
					p.search.Send(sel("setStringValue:"), nsString("query"))
					editor.Send(sel("setSelectedRange:"), NSRange{Length: 2})
				} else {
					editor.Send(sel("setMarkedText:selectedRange:replacementRange:"), nsString("拼"),
						NSRange{Location: 1}, NSRange{Location: ^uint64(0)})
					if !nativeHasMarkedText(editor) {
						t.Fatal("fixture did not begin native input-method composition")
					}
				}
				sendSearchPanelKey(f, keyRightArrow, functionModifier|numericPadModifier)
				if p.favoriteOnly || p.groupID != "" {
					t.Fatal("native selection or IME did not keep its arrow key")
				}
				editor.Send(sel("unmarkText"))
				p.search.Send(sel("setStringValue:"), nsString(""))
				sendSearchPanelKey(f, keyRightArrow, 0)
				if !p.favoriteOnly || p.groupID != "" {
					t.Fatal("empty search did not navigate after selection or composition ended")
				}
			})
		})
	}
}
