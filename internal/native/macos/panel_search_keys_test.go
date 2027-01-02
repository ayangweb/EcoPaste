//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/ebitengine/purego/objc"
)

func TestPanelSearchKeepsNativeTextEditing(t *testing.T) {
	for _, query := range []string{"", "typed query"} {
		t.Run(query, func(t *testing.T) {
			withInteractionPanel(t, func(f *interactionFixture) {
				p := f.panel
				p.search.Send(sel("setStringValue:"), nsString(query))
				f.focus(t, p.search)
				f.events = nil
				for _, key := range []struct {
					key   uint16
					flags uint64
				}{
					{keyC, commandModifier}, {keyV, commandModifier}, {7, commandModifier},
					{6, commandModifier}, {6, commandModifier | shiftModifier},
					{keyDelete, alternateModifier}, {keyDelete, commandModifier},
					{keyLeftArrow, shiftModifier}, {keyRightArrow, shiftModifier}, {keyHome, 0}, {keyEnd, 0},
					{keyReturn, commandModifier}, {keyReturn, shiftModifier}, {keyTab, 0},
				} {
					if f.key(key.key, key.flags) {
						t.Errorf("search lost native editing key %d / %#x", key.key, key.flags)
					}
				}
				if query != "" {
					for _, key := range []uint16{keyLeftArrow, keyRightArrow} {
						if f.key(key, 0) {
							t.Errorf("nonempty search lost cursor key %d", key)
						}
					}
					for _, key := range []uint16{keyDelete, keyForwardDelete, keySpace} {
						if f.key(key, 0) {
							t.Errorf("nonempty search lost typing key %d", key)
						}
					}
				}
				assertInteractionEvents(t, f)
			})
		})
	}
}

func TestPanelSearchBridgesNavigationAndEmptySearchActions(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		p := f.panel
		f.focus(t, p.search)
		f.events = nil
		if !f.key(keyDownArrow, 0) || p.selection != "two" {
			t.Error("search Down did not move the selected row")
		}
		f.events = nil
		if !f.key(keyReturn, 0) {
			t.Error("search Return did not activate selection")
		}
		assertInteractionEvents(t, f, "activate")
		if !f.key(keyDelete, 0) {
			t.Error("empty search Backspace did not delete selection")
		}
		assertInteractionEvents(t, f, "delete")
		if !f.key(keySpace, 0) {
			t.Error("empty search Space did not preview selection")
		}
		assertInteractionEvents(t, f, "preview")
		p.shortcuts.MoveDownEnabled = false
		before := p.selection
		if !f.key(keyDownArrow, 0) || p.selection != before {
			t.Error("disabled search navigation was not suppressed")
		}
		assertInteractionEvents(t, f)
	})
}

func TestPanelSearchSelectionAndCompositionHavePriority(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		p := f.panel
		p.search.Send(sel("setStringValue:"), nsString("query"))
		f.focus(t, p.search)
		editor := send[objc.ID](p.search, sel("currentEditor"))
		if editor == 0 {
			t.Fatal("search did not start an AppKit field editor")
		}
		editor.Send(sel("setSelectedRange:"), NSRange{Length: 2})
		f.events = nil
		for _, key := range []struct {
			key   uint16
			flags uint64
		}{{0, commandModifier}, {keyUpArrow, shiftModifier}, {keyDownArrow, shiftModifier}, {keyDelete, 0}} {
			if f.key(key.key, key.flags) {
				t.Errorf("search text selection lost key %d", key.key)
			}
		}
		assertInteractionEvents(t, f)
		editor.Send(sel("setMarkedText:selectedRange:replacementRange:"), nsString("拼"),
			NSRange{Location: 1}, NSRange{Location: ^uint64(0)})
		if !nativeHasMarkedText(editor) {
			t.Fatal("fixture did not start an input-method composition")
		}
		for _, key := range interactionConflictKeys {
			if f.key(key.key, key.flags) {
				t.Errorf("IME lost key %d / %#x to the panel", key.key, key.flags)
			}
		}
		assertInteractionEvents(t, f)
		editor.Send(sel("unmarkText"))
	})
}

func TestPreviewDoesNotOverrideSearchFocus(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		p := f.panel
		p.setPreview(presentation.PreviewContent{Active: true, Text: "preview selection"})
		p.previewText.Send(sel("setSelectedRange:"), NSRange{Length: 7})
		p.search.Send(sel("setStringValue:"), nsString("current query"))
		f.focus(t, p.search)
		editor := send[objc.ID](p.search, sel("currentEditor"))
		editor.Send(sel("setSelectedRange:"), NSRange{Length: 7})
		ctx, selected := p.panelInteraction(f.window, "meta+c")
		if ctx.Target != shortcut.TargetSearch || selected != editor {
			t.Fatalf("search beneath preview had target %v / responder %x", ctx.Target, selected)
		}
		f.events = nil
		for _, key := range []struct {
			key   uint16
			flags uint64
		}{{keyC, commandModifier}, {keyV, commandModifier}, {keyDelete, alternateModifier}, {keyDelete, 0}} {
			if f.key(key.key, key.flags) {
				t.Errorf("preview overrode search editing key %d", key.key)
			}
		}
		assertInteractionEvents(t, f)
	})
}
