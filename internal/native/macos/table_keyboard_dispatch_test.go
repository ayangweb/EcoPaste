//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func TestNativeEditRolesRespectKeyboardBindings(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		p := f.panel
		for _, test := range []struct {
			name, selector, binding string
			enabled                 bool
			key                     uint16
			flags                   uint64
			want                    string
		}{
			{"disabled Copy", "copy:", "Command+C", false, keyC, commandModifier, ""},
			{"remapped Copy", "copy:", "Alt+J", true, keyC, commandModifier, ""},
			{"enabled Copy", "copy:", "Command+C", true, keyC, commandModifier, "copy"},
			{"disabled Paste", "paste:", "Enter", false, keyV, commandModifier, ""},
			{"remapped Paste", "paste:", "Alt+J", true, keyV, commandModifier, ""},
			{"enabled Paste", "paste:", "Enter", true, keyV, commandModifier, "activate"},
			{"menu Enter selects Copy", "copy:", "Alt+J", false, keyReturn, 0, "copy"},
			{"menu Enter selects Paste", "paste:", "Alt+J", false, keyReturn, 0, "activate"},
		} {
			p.shortcuts.CopyEnabled, p.shortcuts.Copy = test.enabled, test.binding
			p.shortcuts.PasteEnabled, p.shortcuts.Paste = test.enabled, test.binding
			event := interactionKeyEvent(f.window, test.key, test.flags, false)
			withNativeGetter(t, class("NSApplication"), "currentEvent", false,
				func(objc.ID, objc.SEL) objc.ID { return event }, func() {
					p.table.Send(sel(test.selector), objc.ID(0))
				})
			want := []string(nil)
			if test.want != "" {
				want = append(want, test.want)
			}
			assertInteractionEvents(t, f, want...)
		}
		// Context-menu commands remain explicit even while menu tracking blocks
		// the panel's keyboard bindings and Copy itself is disabled.
		menu := objc.ID(class("NSMenu")).Send(sel("new"))
		defer menu.Send(sel("release"))
		item := addMenuItem(menu, p.table, i18n.T(i18n.MenuCopy), "menuCopy:", clipboardIconCopy)
		center := objc.ID(class("NSNotificationCenter")).Send(sel("defaultCenter"))
		center.Send(sel("postNotificationName:object:"), nsString("NSMenuDidBeginTrackingNotification"), menu)
		menuAction("copy")(0, 0, item)
		center.Send(sel("postNotificationName:object:"), nsString("NSMenuDidEndTrackingNotification"), menu)
		assertInteractionEvents(t, f, "copy")
	})
}

func TestShortcutHelpOwnsItsToggleWithoutUnlockingHistory(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		p := f.panel
		if !f.key(keyK, commandModifier) || !send[bool](p.shortcutPopover, sel("isShown")) {
			t.Error("help shortcut did not show help")
			return
		}
		f.window.Send(sel("makeKeyWindow"))
		if f.key(keyDelete, 0) {
			t.Error("help unlocked the history Delete shortcut")
		}
		if !f.key(keyK, commandModifier) || send[bool](p.shortcutPopover, sel("isShown")) {
			t.Error("help did not handle its own toggle")
		}
		p.toggleShortcutHelp()
		p.showEditPopover(presentation.EditContent{ID: "one", Text: "draft"})
		p.editArea.setString("unsaved draft")
		window := send[objc.ID](p.editArea.text, sel("window"))
		if p.handlePanelKeyEvent(interactionKeyEvent(window, keyK, commandModifier, false)) {
			t.Error("help toggle crossed a higher editor")
		}
		assertInteractionEvents(t, f)
	})
}

func TestEditorReceivesNativeSelectDeletePasteAndUndo(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		p := f.panel
		p.showEditPopover(presentation.EditContent{ID: "one", Text: "draft"})
		f.focus(t, p.editArea.text)
		window := send[objc.ID](p.editArea.text, sel("window"))
		app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
		previousMenu := send[objc.ID](app, sel("mainMenu")).Send(sel("retain"))
		menu := objc.ID(class("NSMenu")).Send(sel("new"))
		edit := objc.ID(class("NSMenu")).Send(sel("new"))
		item := menu.Send(sel("addItemWithTitle:action:keyEquivalent:"), nsString("Edit"), objc.SEL(0), nsString(""))
		item.Send(sel("setSubmenu:"), edit)
		for _, command := range []struct{ title, action, key string }{
			{"Select All", "selectAll:", "a"}, {"Paste", "paste:", "v"}, {"Undo", "undo:", "z"},
		} {
			edit.Send(sel("addItemWithTitle:action:keyEquivalent:"), nsString(command.title), sel(command.action), nsString(command.key))
		}
		app.Send(sel("setMainMenu:"), menu)
		defer func() {
			app.Send(sel("setMainMenu:"), previousMenu)
			previousMenu.Send(sel("release"))
			edit.Send(sel("release"))
			menu.Send(sel("release"))
		}()
		f.events = nil
		withPrivatePasteboard(t, func(board objc.ID, _ func()) {
			board.Send(sel("setString:forType:"), nsString("inserted"), nsString(TypeString))
			app.Send(sel("sendEvent:"), interactionKeyEvent(window, 0, commandModifier, false))
			if got := send[NSRange](p.editArea.text, sel("selectedRange")); got.Length != 5 {
				t.Errorf("native Select All selection = %+v, want length 5", got)
			}
			app.Send(sel("sendEvent:"), interactionKeyEvent(window, keyDelete, 0, false))
			if got := p.editArea.stringValue(); got != "" {
				t.Errorf("native Delete left %q", got)
			}
			app.Send(sel("sendEvent:"), interactionKeyEvent(window, keyV, commandModifier, false))
			if got := p.editArea.stringValue(); got != "inserted" {
				t.Errorf("native Paste = %q, want inserted", got)
			}
			app.Send(sel("sendEvent:"), interactionKeyEvent(window, 6, commandModifier, false))
			if got := p.editArea.stringValue(); got == "inserted" {
				t.Error("native Undo did not undo the paste")
			}
		})
		assertInteractionEvents(t, f)
	})
}
