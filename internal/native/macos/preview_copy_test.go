//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func TestPreviewCopiesOnlyTheFocusedSelection(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		p := f.panel
		p.setPreview(presentation.PreviewContent{Active: true, Title: "Preview",
			Text: "bold and plain", RichText: `{\rtf1\ansi \b bold\b0  and plain}`, RichFormat: "rtf"})
		f.focus(t, p.previewText)
		p.previewText.Send(sel("setSelectedRange:"), NSRange{Length: 4})
		window := send[objc.ID](p.previewText, sel("window"))
		f.events = nil
		withPrivatePasteboard(t, func(board objc.ID, _ func()) {
			if !p.handlePanelKeyEvent(interactionKeyEvent(window, keyC, commandModifier, false)) {
				t.Fatal("preview selection copy was not handled")
			}
			if got := goString(board.Send(sel("stringForType:"), nsString(TypeString))); got != "bold" {
				t.Errorf("selected copy = %q, want bold", got)
			}
			if board.Send(sel("dataForType:"), nsString(TypeRTF)) == 0 {
				t.Error("native selected copy lost rich formatting")
			}
			assertInteractionEvents(t, f)
			p.shortcuts.CopyEnabled = false
			if !p.handlePanelKeyEvent(interactionKeyEvent(window, keyC, commandModifier, false)) {
				t.Error("disabling row Copy disabled native selected copy")
			}
			p.shortcuts.CopyEnabled = true
			p.shortcuts.Copy = "Alt+J"
			if !p.handlePanelKeyEvent(interactionKeyEvent(window, 38, alternateModifier, false)) {
				t.Error("custom copy shortcut did not copy the focused selection")
			}
			assertInteractionEvents(t, f)
		})
		if !p.previewing || send[NSRange](p.previewText, sel("selectedRange")).Length != 4 {
			t.Error("copy changed the preview or its text selection")
		}
	})
}

func TestPreviewPlainSelectionPreservesWhitespaceAndEmoji(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		p := f.panel
		p.setPreview(presentation.PreviewContent{Active: true, Text: "a \n😀z"})
		f.focus(t, p.previewText)
		window := send[objc.ID](p.previewText, sel("window"))
		for _, selected := range []struct {
			rangeValue NSRange
			want       string
		}{{NSRange{Location: 1, Length: 2}, " \n"}, {NSRange{Location: 3, Length: 2}, "😀"}} {
			p.previewText.Send(sel("setSelectedRange:"), selected.rangeValue)
			withPrivatePasteboard(t, func(board objc.ID, _ func()) {
				board.Send(sel("setString:forType:"), nsString("<b>stale</b>"), nsString(TypeHTML))
				writeNativePlainSelection(p.previewText, board)
				if got := goString(board.Send(sel("stringForType:"), nsString(TypeString))); got != selected.want {
					t.Errorf("plain selected copy = %q, want %q", got, selected.want)
				}
				if board.Send(sel("stringForType:"), nsString(TypeHTML)) != 0 || board.Send(sel("dataForType:"), nsString(TypeRTF)) != 0 {
					t.Error("plain selected copy retained rich representations")
				}
				// This getter is redirected to the unique board by the fixture.
				if !p.handlePanelKeyEvent(interactionKeyEvent(window, keyC, commandModifier|alternateModifier, false)) {
					t.Error("plain selected copy event was not handled")
				}
			})
		}
		assertInteractionEvents(t, f)
	})
}

func TestPreviewWithoutSelectionKeepsEntryActionsAndTextSelectionKeys(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		p := f.panel
		p.setPreview(presentation.PreviewContent{Active: true, Text: "preview text"})
		f.focus(t, p.previewText)
		p.previewText.Send(sel("setSelectedRange:"), NSRange{})
		window := send[objc.ID](p.previewText, sel("window"))
		f.events = nil
		if !p.handlePanelKeyEvent(interactionKeyEvent(window, keyC, commandModifier, false)) {
			t.Error("preview without a selection did not copy its entry")
		}
		assertInteractionEvents(t, f, "hidePreview", "copy")
		p.shortcuts.Copy = "Shift+ArrowLeft"
		for _, key := range []struct {
			key   uint16
			flags uint64
		}{{0, commandModifier}, {keyLeftArrow, shiftModifier}, {keyDownArrow, shiftModifier}} {
			if p.handlePanelKeyEvent(interactionKeyEvent(window, key.key, key.flags, false)) {
				t.Errorf("preview intercepted text selection key %d", key.key)
			}
		}
		assertInteractionEvents(t, f)
	})
}

func TestPreviewUsesTheSharedItemActionDispatcher(t *testing.T) {
	for _, key := range []uint16{keyE, keyM, keyN} {
		withInteractionPanel(t, func(f *interactionFixture) {
			p := f.panel
			p.setPreview(presentation.PreviewContent{Active: true, Text: "preview text"})
			f.focus(t, p.previewText)
			p.previewText.Send(sel("setSelectedRange:"), NSRange{})
			window := send[objc.ID](p.previewText, sel("window"))
			f.events = nil
			if !p.handlePanelKeyEvent(interactionKeyEvent(window, key, commandModifier, false)) {
				t.Errorf("preview did not dispatch item action for key %d", key)
			}
			switch key {
			case keyE:
				assertInteractionEvents(t, f, "hidePreview", "edit")
			case keyM:
				if !p.notePopoverActive() {
					t.Error("preview Note did not open the note editor")
				}
			case keyN:
				if !p.groupPopoverActive() {
					t.Error("preview New Group did not open the group prompt")
				}
			}
			if key != keyE {
				if len(f.events) == 0 {
					t.Error("new component did not request preview dismissal")
				}
				// AppKit may also close its transient preview before the graph
				// applies hidePreview. Both close notifications are idempotent.
				for _, event := range f.events {
					if event != "hidePreview" {
						t.Errorf("new component emitted unexpected row action %q", event)
					}
				}
			}
		})
	}
}
