//go:build darwin

package macos

import (
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/ebitengine/purego/objc"
)

type interactionFixture struct {
	panel  *Panel
	window objc.ID
	events []string
}

var interactionWindowClass struct {
	once  sync.Once
	class objc.Class
}

func keyablePanelFixtureClass() objc.Class {
	interactionWindowClass.once.Do(func() {
		var err error
		interactionWindowClass.class, err = objc.RegisterClass("EcoPasteInteractionTestPanel", class("NSPanel"), nil, nil, []objc.MethodDef{
			{Cmd: sel("canBecomeKeyWindow"), Fn: func(objc.ID, objc.SEL) bool { return true }},
		})
		if err != nil {
			panic(err)
		}
	})
	return interactionWindowClass.class
}

func newInteractionWindow(t *testing.T, view objc.ID) objc.ID {
	t.Helper()
	window := objc.ID(keyablePanelFixtureClass()).Send(sel("alloc")).Send(
		sel("initWithContentRect:styleMask:backing:defer:"),
		CGRect{Origin: CGPoint{X: 120, Y: 120}, Size: CGSize{Width: 420, Height: 440}},
		uint64(windowStyleNonactivating), uint64(2), false)
	window.Send(sel("setReleasedWhenClosed:"), false)
	window.Send(sel("setContentView:"), view)
	return window
}

func withInteractionPanel(t *testing.T, run func(*interactionFixture)) {
	t.Helper()
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		f := &interactionFixture{panel: NewPanel(nil).(*Panel)}
		f.panel.cx = previewTestEmitter(func(name string, _ any) { f.events = append(f.events, name) })
		f.panel.pinned = true
		f.panel.loading = true
		f.window = newInteractionWindow(t, f.panel.view)
		defer func() {
			f.panel.Close()
			f.window.Send(sel("close"))
			f.window.Send(sel("release"))
		}()
		for _, popover := range []objc.ID{f.panel.previewPopover, f.panel.editPopover, f.panel.notePopover, f.panel.groupPopover, f.panel.shortcutPopover} {
			popover.Send(sel("setAnimates:"), false)
		}
		f.panel.SetProp("rows", []presentation.HistoryRow{
			{ID: "one", Kind: "text", SubKind: "url", Title: "https://example.test", CanDelete: true},
			{ID: "two", Kind: "text", Title: "Synthetic second row", CanDelete: true},
		})
		showPanelFixtureWindow(f.window)
		objc.ID(class("NSApplication")).Send(sel("sharedApplication")).Send(sel("activateIgnoringOtherApps:"), true)
		f.focus(t, f.panel.table)
		f.panel.selectRow(0)
		f.events = nil
		run(f)
	})
}

func (f *interactionFixture) focus(t *testing.T, view objc.ID) {
	t.Helper()
	window := send[objc.ID](view, sel("window"))
	window.Send(sel("makeKeyWindow"))
	if !send[bool](window, sel("makeFirstResponder:"), view) || !send[bool](window, sel("isKeyWindow")) {
		t.Error("fixture could not give the native view keyboard focus")
	}
}

func interactionKeyEvent(window objc.ID, key uint16, flags uint64, repeat bool) objc.ID {
	characters := strings.ToLower(shortcutKeyName(key))
	if flags&shiftModifier != 0 && len(characters) == 1 {
		characters = strings.ToUpper(characters)
	}
	switch key {
	case keyReturn, keyEnter:
		characters = "\r"
	case keySpace:
		characters = " "
	case keyDelete:
		characters = "\b"
	case keyEscape:
		characters = "\x1b"
	case keyUpArrow:
		characters = "\uf700"
	case keyDownArrow:
		characters = "\uf701"
	case keyLeftArrow:
		characters = "\uf702"
	case keyRightArrow:
		characters = "\uf703"
	}
	args := []any{uint64(10), CGPoint{}, flags, 0.0, send[int64](window, sel("windowNumber")),
		objc.ID(0), nsString(characters), nsString(characters)}
	// AppKit's final BOOL and unsigned short share a stack word on arm64.
	// NSGo uses this same packing in internal/platform/apple.KeyEvent.
	if runtime.GOARCH == "arm64" {
		packed := uint64(key) << 16
		if repeat {
			packed |= 1
		}
		args = append(args, packed)
	} else {
		args = append(args, repeat, key)
	}
	return objc.ID(class("NSEvent")).Send(
		sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"), args...)
}

func (f *interactionFixture) key(key uint16, flags uint64) bool {
	return f.panel.handlePanelKeyEvent(interactionKeyEvent(f.window, key, flags, false))
}

func assertInteractionEvents(t *testing.T, f *interactionFixture, want ...string) {
	t.Helper()
	if !slices.Equal(f.events, want) {
		t.Errorf("panel events = %v, want %v", f.events, want)
	}
	f.events = nil
}

var interactionConflictKeys = []struct {
	key   uint16
	flags uint64
}{
	{keyC, commandModifier}, {keyC, commandModifier | alternateModifier},
	{keyV, commandModifier}, {keyReturn, 0}, {keyDelete, 0},
	{keyE, commandModifier}, {keyM, commandModifier}, {keyD, commandModifier},
	{keyT, commandModifier}, {keyO, commandModifier}, {key1, commandModifier},
	{0, commandModifier}, {keyUpArrow, 0}, {keyDownArrow, shiftModifier},
	{keyK, commandModifier}, {keyEscape, 0}, {keySpace, 0},
	{keyLeftArrow, 0}, {keyRightArrow, 0},
}

func TestPanelPopoversOwnConflictingKeysAndRestoreList(t *testing.T) {
	for _, name := range []string{"edit", "note", "group", "help", "future component"} {
		t.Run(name, func(t *testing.T) {
			withInteractionPanel(t, func(f *interactionFixture) {
				p := f.panel
				p.previewPopover.Send(sel("setBehavior:"), int64(0))
				p.setPreview(presentation.PreviewContent{Active: true, Text: "Background preview selection"})
				var popover, content, controller objc.ID
				switch name {
				case "edit":
					p.showEditPopover(presentation.EditContent{ID: "one", Text: "original"})
					p.editArea.setString("unsaved text")
					popover = p.editPopover
				case "note":
					p.showNotePopover("one")
					popover = p.notePopover
				case "group":
					p.showNewGroupPopover(p.newGroupAnchor())
					popover = p.groupPopover
				case "help":
					p.toggleShortcutHelp()
					popover = p.shortcutPopover
				default:
					content = newPopoverContentView(220, 120)
					controller = newPopoverController(content)
					popover = objc.ID(class("NSPopover")).Send(sel("new"))
					popover.Send(sel("setAnimates:"), false)
					popover.Send(sel("setContentViewController:"), controller)
					showPopover(popover, p.view, bounds(p.view), 2)
					defer content.Send(sel("release"))
					defer controller.Send(sel("release"))
					defer popover.Send(sel("release"))
				}
				if !send[bool](popover, sel("isShown")) {
					t.Error("interaction popover was not shown")
					return
				}
				controllerView := send[objc.ID](popover, sel("contentViewController")).Send(sel("view"))
				popupWindow := send[objc.ID](controllerView, sel("window"))
				popupWindow.Send(sel("makeKeyWindow"))
				if !p.previewing {
					t.Error("fixture unexpectedly ended the background preview session")
				}
				f.events = nil
				for _, key := range interactionConflictKeys {
					if name == "help" && (key.key == keyEscape || key.key == keyK) {
						continue
					}
					if f.key(key.key, key.flags) {
						t.Errorf("popover allowed panel shortcut %d / %#x", key.key, key.flags)
					}
					if p.handlePanelKeyEvent(interactionKeyEvent(popupWindow, key.key, key.flags, false)) {
						t.Errorf("popover's own event escaped to the panel: %d / %#x", key.key, key.flags)
					}
				}
				// A parent key transition must not bypass a still-open editor.
				f.window.Send(sel("makeKeyWindow"))
				if f.key(keyDelete, 0) {
					t.Error("parent focus let delete through an open popover")
				}
				assertInteractionEvents(t, f)
				p.editClosing = true
				popover.Send(sel("close"))
				p.setPreview(presentation.PreviewContent{})
				f.focus(t, p.table)
				f.events = nil
				if !f.key(keyC, commandModifier) {
					t.Error("closing popover did not restore list shortcuts")
				}
				assertInteractionEvents(t, f, "copy")
			})
		})
	}
}

func TestPanelForeignInputAndFocusedControlsOwnTheirKeys(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		input := newTextArea(100)
		defer input.close()
		setFrame(input.control, 20, 80, 240, 100)
		f.panel.view.Send(sel("addSubview:"), input.control)
		f.focus(t, input.text)
		for _, key := range interactionConflictKeys {
			if f.key(key.key, key.flags) {
				t.Errorf("unregistered input allowed panel key %d / %#x", key.key, key.flags)
			}
		}
		assertInteractionEvents(t, f)
		// A text input receives the original event through the real monitor.
		app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
		app.Send(sel("sendEvent:"), interactionKeyEvent(f.window, keyE, 0, false))
		if got := input.stringValue(); got != "e" {
			t.Errorf("native input after monitor = %q, want e", got)
		}
		assertInteractionEvents(t, f)
		input.control.Send(sel("removeFromSuperview"))

		button := f.panel.pin
		f.focus(t, button)
		for _, key := range []uint16{keyReturn, keySpace, keyTab} {
			if f.key(key, 0) {
				t.Errorf("button lost its native activation/focus key %d", key)
			}
		}
		if !f.key(keyC, commandModifier) {
			t.Error("focused button disabled an unrelated window shortcut")
		}
		assertInteractionEvents(t, f, "copy")
	})
}

func TestPanelMenuTrackingBlocksUntilEveryMenuCloses(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		center := objc.ID(class("NSNotificationCenter")).Send(sel("defaultCenter"))
		menus := []objc.ID{objc.ID(class("NSMenu")).Send(sel("new")), objc.ID(class("NSMenu")).Send(sel("new"))}
		for _, menu := range menus {
			defer menu.Send(sel("release"))
			center.Send(sel("postNotificationName:object:"), nsString("NSMenuDidBeginTrackingNotification"), menu)
		}
		for index, menu := range menus {
			if f.key(keyDelete, 0) {
				t.Errorf("delete escaped while %d menu(s) still tracked", len(menus)-index)
			}
			center.Send(sel("postNotificationName:object:"), nsString("NSMenuDidEndTrackingNotification"), menu)
		}
		assertInteractionEvents(t, f)
		if !f.key(keyDelete, 0) {
			t.Error("closed menus left delete disabled")
		}
		assertInteractionEvents(t, f, "delete")
	})
}

func TestPanelWrongWindowHiddenPanelAndModalAreIsolated(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		p := f.panel
		p.setPreview(presentation.PreviewContent{Active: true, Title: "Preview", Text: "selection"})
		other := objc.ID(class("NSWindow")).Send(sel("alloc")).Send(
			sel("initWithContentRect:styleMask:backing:defer:"),
			CGRect{Size: CGSize{Width: 240, Height: 120}}, uint64(1), uint64(2), false)
		other.Send(sel("setReleasedWhenClosed:"), false)
		defer other.Send(sel("release"))
		defer other.Send(sel("close"))
		other.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
		f.events = nil
		for _, key := range interactionConflictKeys {
			if p.handlePanelKeyEvent(interactionKeyEvent(other, key.key, key.flags, false)) {
				t.Errorf("preview stole key %d from another window", key.key)
			}
		}
		assertInteractionEvents(t, f)
		p.setPreview(presentation.PreviewContent{})
		f.focus(t, p.table)
		f.events = nil
		app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
		session := send[uintptr](app, sel("beginModalSessionForWindow:"), other)
		if f.key(keyDelete, 0) {
			t.Error("modal session let a list action through")
		}
		app.Send(sel("endModalSession:"), session)
		f.focus(t, p.table)
		assertInteractionEvents(t, f)
		f.window.Send(sel("orderOut:"), objc.ID(0))
		if f.key(keyC, commandModifier) {
			t.Error("hidden panel consumed copy")
		}
		assertInteractionEvents(t, f)
	})
}

func TestPanelSheetOwnsKeysAndRestoresShortcuts(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		sheet := objc.ID(class("NSPanel")).Send(sel("alloc")).Send(
			sel("initWithContentRect:styleMask:backing:defer:"),
			CGRect{Size: CGSize{Width: 240, Height: 120}}, uint64(1), uint64(2), false)
		sheet.Send(sel("setReleasedWhenClosed:"), false)
		defer sheet.Send(sel("release"))
		f.window.Send(sel("beginSheet:completionHandler:"), sheet, objc.ID(0))
		for _, key := range interactionConflictKeys {
			if f.key(key.key, key.flags) {
				t.Errorf("attached sheet let key %d through", key.key)
			}
		}
		f.window.Send(sel("endSheet:"), sheet)
		sheet.Send(sel("orderOut:"), objc.ID(0))
		f.focus(t, f.panel.table)
		f.events = nil
		if !f.key(keyC, commandModifier) {
			t.Error("closed sheet did not restore shortcuts")
		}
		assertInteractionEvents(t, f, "copy")
	})
}

func TestPanelDisabledCloseAndRepeatedActions(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		f.panel.shortcuts.CloseEnabled = false
		if f.key(keyEscape, 0) {
			t.Error("disabled Close swallowed native Escape")
		}
		for _, key := range []uint16{keyReturn, keyDelete} {
			if !f.panel.handlePanelKeyEvent(interactionKeyEvent(f.window, key, 0, true)) {
				t.Errorf("repeat %d was left to a native second action", key)
			}
		}
		assertInteractionEvents(t, f)
		f.panel.shortcuts.Copy = "Alt+J"
		if !f.key(38, alternateModifier) {
			t.Error("custom copy binding did not work in the list")
		}
		assertInteractionEvents(t, f, "copy")
		if ctx, _ := f.panel.panelInteraction(f.window, "meta+c"); ctx.Target != shortcut.TargetList {
			t.Errorf("list target = %v", ctx.Target)
		}
	})
}
