//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func TestPanelShiftShortcutsRespectFocusedSearchAndList(t *testing.T) {
	for _, binding := range []struct {
		key  uint16
		keys string
	}{{keyC, "Shift+C"}, {keySpace, "Shift+Space"}, {keyReturn, "Shift+Enter"}, {key1, "Shift+1"}, {keyEscape, "Shift+Esc"}} {
		t.Run(binding.keys, func(t *testing.T) {
			withInteractionPanel(t, func(f *interactionFixture) {
				p := f.panel
				p.shortcuts.Copy = binding.keys
				for _, query := range []string{"", "typed query"} {
					p.search.Send(sel("setStringValue:"), nsString(query))
					f.focus(t, p.search)
					if f.key(binding.key, shiftModifier) {
						t.Errorf("custom %s stole input from search %q", binding.keys, query)
					}
					assertInteractionEvents(t, f)
				}
				f.focus(t, p.table)
				if !f.key(binding.key, shiftModifier) {
					t.Fatal("Shift shortcut did not run from the list")
				}
				assertInteractionEvents(t, f, "copy")
				p.shortcuts.CopyEnabled = false
				f.key(binding.key, shiftModifier)
				if binding.key == keyReturn {
					assertInteractionEvents(t, f, "activate")
				} else {
					assertInteractionEvents(t, f)
				}
			})
		})
	}
}

func TestPanelShiftSpaceAndEnterWorkFromPreview(t *testing.T) {
	for _, binding := range []struct {
		key  uint16
		keys string
	}{{keySpace, "Shift+Space"}, {keyReturn, "Shift+Enter"}, {keyEscape, "Shift+Esc"}} {
		t.Run(binding.keys, func(t *testing.T) {
			withInteractionPanel(t, func(f *interactionFixture) {
				p := f.panel
				p.shortcuts.Copy = binding.keys
				p.setPreview(presentation.PreviewContent{Active: true, Text: "Synthetic preview"})
				f.focus(t, p.table)
				f.events = nil
				if !f.key(binding.key, shiftModifier) {
					t.Fatal("preview did not recognize the Shift shortcut")
				}
				assertInteractionEvents(t, f, "hidePreview", "copy")
			})
		})
	}
}

func TestPanelShiftTypingPassesThroughNativeMonitor(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		p := f.panel
		p.shortcuts.Copy = "Shift+C"
		f.focus(t, p.search)
		app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
		event := interactionKeyEvent(f.window, keyC, shiftModifier, false)
		app.Send(sel("sendEvent:"), event)
		if got := p.searchText(); got != "C" {
			t.Errorf("search input after native dispatch = %q, want C", got)
		}
		assertInteractionEvents(t, f, "query")
	})
}

func TestPanelShiftEnterAndEscapeStayLocalThroughNativeDispatch(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		p := f.panel
		f.focus(t, p.search)
		for _, binding := range []struct {
			key  uint16
			keys string
		}{{keyReturn, "Shift+Enter"}, {keyEscape, "Shift+Esc"}} {
			p.shortcuts.Copy = binding.keys
			app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
			app.Send(sel("postEvent:atStart:"), interactionKeyEvent(f.window, binding.key, shiftModifier, false), true)
			event := app.Send(sel("nextEventMatchingMask:untilDate:inMode:dequeue:"), uint64(1<<10),
				objc.ID(class("NSDate")).Send(sel("dateWithTimeIntervalSinceNow:"), 1.0), nsString("kCFRunLoopDefaultMode"), true)
			if event == 0 {
				t.Fatal("native event queue did not return the posted key")
			}
			app.Send(sel("sendEvent:"), event)
			assertInteractionEvents(t, f)
		}
	})
}

func TestPanelShiftHelpShowsCustomKeysAndHidesDisabledBinding(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		p := f.panel
		p.shortcuts.Copy = "Shift+Space"
		p.refreshShortcutHelp()
		var copyIndex = -1
		for index, item := range shortcutHelpItemsFor(p.shortcuts) {
			if item.Label == i18n.T(i18n.MenuCopy) {
				copyIndex = index
			}
		}
		if copyIndex < 0 || goString(p.shortcutKeys[copyIndex].Send(sel("stringValue"))) != "⇧ ␣" {
			t.Error("help did not show the custom Shift+Space binding")
		}
		p.shortcuts.CopyEnabled = false
		p.refreshShortcutHelp()
		for _, item := range shortcutHelpItemsFor(p.shortcuts) {
			if item.Label == i18n.T(i18n.MenuCopy) {
				t.Error("disabled Shift shortcut remained in help")
			}
		}
	})
}

func TestPanelShiftEscapeCopiesBatchAndBareEscapeEndsSelection(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		p := f.panel
		p.shortcuts.Copy = "Shift+Esc"
		p.selectMultiple(0, false, false)
		p.addSelectionRow(1)
		f.events = nil
		if !f.key(keyEscape, shiftModifier) || !p.multi.Active() {
			t.Fatal("Shift+Esc ended selection instead of copying the batch")
		}
		assertInteractionEvents(t, f, "batch")
		if !f.key(keyEscape, 0) || p.multi.Active() {
			t.Error("bare Escape did not end selection")
		}
		assertInteractionEvents(t, f, "select")
	})
}
