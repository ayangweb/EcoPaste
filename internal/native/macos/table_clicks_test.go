//go:build darwin

package macos

import (
	"slices"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ebitengine/purego/objc"
)

type middleClickActionCase struct {
	action settings.MiddleClickAction
	event  string
}

var middleClickActionCases = []middleClickActionCase{
	{settings.MiddleClickCopy, "copy"},
	{settings.MiddleClickPaste, "activate"},
	{settings.MiddleClickPastePlain, "activatePlain"},
}

func TestPanelMiddleClickActionsGuardRowsAndCancelPendingClick(t *testing.T) {
	for _, tc := range middleClickActionCases {
		t.Run(string(tc.action), func(t *testing.T) {
			onMain(func() {
				pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
				defer pool.Send(sel("drain"))
				panel := NewPanel(nil).(*Panel)
				defer panel.Close()
				var events []string
				panel.cx = previewTestEmitter(func(name string, data any) {
					switch name {
					case "copy", "activate", "activatePlain", "activateSingleClick":
						events = append(events, name+":"+data.(string))
					}
				})
				panel.SetProp("rows", []presentation.HistoryRow{{ID: "one"}, {ID: "two"}})
				panel.selectRow(0)
				panel.behavior = presentation.PanelBehavior{SingleClick: true, DoubleClick: true, MiddleClickAction: tc.action}
				panel.handleSingleClick(panel.table, 0)
				if panel.pendingClick != "one" {
					t.Fatal("fixture did not queue a left click")
				}
				if panel.middleClickRow(-1) || panel.middleClickRow(len(panel.rows)) {
					t.Error("out-of-range middle click was handled")
				}
				panel.multi.Start("one")
				if panel.middleClickRow(1) || !panel.multi.Active() {
					t.Error("middle click interrupted multi-selection")
				}
				if len(events) != 0 || panel.selection != "one" || panel.pendingClick != "one" {
					t.Fatalf("ignored clicks changed panel state: events=%v selection=%q pending=%q", events, panel.selection, panel.pendingClick)
				}
				panel.multi.Reset()

				if !panel.middleClickRow(1) {
					t.Fatal("enabled middle click did not handle row 1")
				}
				if !slices.Equal(events, []string{tc.event + ":two"}) || panel.selection != "two" {
					t.Fatalf("middle-click events=%v selection=%q, want %s:two", events, panel.selection, tc.event)
				}
				if panel.pendingClick != "" {
					t.Errorf("middle click left a pending left click: %q", panel.pendingClick)
				}
				historyTableActivatePendingClick(panel.table, sel("activatePendingClick:"), 0)
				if len(events) != 1 {
					t.Errorf("pending left click fired after middle click: %v", events)
				}
			})
		})
	}
}

func sendHistoryMiddleClick(t *testing.T, f *interactionFixture, row int) {
	t.Helper()
	rect := send[CGRect](f.panel.table, sel("rectOfRow:"), int64(row))
	center := CGPoint{X: rect.Origin.X + rect.Size.Width/2, Y: rect.Origin.Y + rect.Size.Height/2}
	point := send[CGPoint](f.panel.table, sel("convertPoint:toView:"), center, objc.ID(0))
	event := objc.ID(class("NSEvent")).Send(
		sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
		uint64(eventOtherMouseDown), point, uint64(0), 1.0, send[int64](f.window, sel("windowNumber")),
		objc.ID(0), int64(0), int64(1), float32(1))
	// AppKit's factory assigns button 0 to otherMouseDown. Correct only that
	// getter so the real event still passes through NSApplication, popovers
	// and the window's native hit testing.
	withNativeGetter(t, objc.Class(event.Send(sel("class"))), "buttonNumber", false,
		func(objc.ID, objc.SEL) int64 { return 2 }, func() {
			app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
			app.Send(sel("sendEvent:"), event)
		})
}

func TestHistoryTableMiddleClickEventsDispatchConfiguredAction(t *testing.T) {
	cases := append(slices.Clone(middleClickActionCases),
		middleClickActionCase{settings.MiddleClickDisabled, ""},
		middleClickActionCase{"unknown", ""})
	for _, tc := range cases {
		t.Run(string(tc.action), func(t *testing.T) {
			withInteractionPanel(t, func(f *interactionFixture) {
				p := f.panel
				p.behavior.MiddleClickAction = tc.action
				p.pendingClick = "one"
				sendHistoryMiddleClick(t, f, 1)
				if tc.event == "" {
					assertInteractionEvents(t, f)
					if p.selection != "one" || p.pendingClick != "one" {
						t.Errorf("inactive middle click changed selection=%q pending=%q", p.selection, p.pendingClick)
					}
					return
				}
				assertInteractionEvents(t, f, "select", tc.event)
				if p.selection != "two" || p.pendingClick != "" {
					t.Errorf("middle click selection=%q pending=%q, want two and no pending click", p.selection, p.pendingClick)
				}
			})
		})
	}
}

func TestHistoryTableMiddleClickRespectsOpenEditor(t *testing.T) {
	for _, tc := range middleClickActionCases {
		t.Run(string(tc.action), func(t *testing.T) {
			for _, text := range []string{"original", "unsaved synthetic draft"} {
				t.Run(text, func(t *testing.T) {
					withInteractionPanel(t, func(f *interactionFixture) {
						p := f.panel
						p.behavior.MiddleClickAction = tc.action
						sendHistoryMiddleClick(t, f, 1)
						assertInteractionEvents(t, f, "select", tc.event)
						p.selectRow(0)
						p.showEditPopover(presentation.EditContent{ID: "one", Text: "original"})
						p.editArea.setString(text)
						f.focus(t, p.editArea.text)
						f.events = nil

						sendHistoryMiddleClick(t, f, 1)
						assertInteractionEvents(t, f)
						if p.selection != "one" || !p.editPopoverActive() || p.editTargetID != "one" || p.editArea.stringValue() != text {
							t.Errorf("middle click changed the open editor: selection=%q active=%v target=%q text=%q",
								p.selection, p.editPopoverActive(), p.editTargetID, p.editArea.stringValue())
						}

						p.cancelEdit()
						f.focus(t, p.table)
						f.events = nil
						sendHistoryMiddleClick(t, f, 1)
						assertInteractionEvents(t, f, "select", tc.event)
					})
				})
			}
		})
	}
}

func TestPanelSingleClickTimingByBehavior(t *testing.T) {
	cases := []struct {
		name      string
		behavior  presentation.PanelBehavior
		immediate bool
		waits     bool
	}{
		{name: "single paste", behavior: presentation.PanelBehavior{SingleClick: true, Paste: true}, immediate: true},
		{name: "single copy", behavior: presentation.PanelBehavior{SingleClick: true}, immediate: true},
		{name: "single waits with double click", behavior: presentation.PanelBehavior{SingleClick: true, DoubleClick: true, Paste: true}, waits: true},
		{name: "double paste", behavior: presentation.PanelBehavior{DoubleClick: true, Paste: true}},
		{name: "double copy", behavior: presentation.PanelBehavior{DoubleClick: true}},
		{name: "disabled", behavior: presentation.PanelBehavior{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			onMain(func() {
				pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
				defer pool.Send(sel("drain"))
				panel := NewPanel(nil).(*Panel)
				defer panel.Close()
				panel.setRows([]presentation.HistoryRow{{ID: "one"}})
				var events []string
				panel.cx = previewTestEmitter(func(name string, data any) {
					if name == "activateSingleClick" {
						events = append(events, data.(string))
					}
				})
				panel.behavior = tc.behavior
				panel.handleSingleClick(panel.table, 0)
				if tc.immediate {
					if len(events) != 1 || events[0] != "one" {
						t.Fatalf("single-click events = %v, want [one] immediately", events)
					}
					if panel.pendingClick != "" {
						t.Errorf("immediate single click left pending click %q", panel.pendingClick)
					}
					return
				}
				if len(events) != 0 {
					t.Fatalf("single-click fired before the double-click window: %v", events)
				}
				if !tc.waits {
					if panel.pendingClick != "" {
						t.Errorf("unexpected pending click %q", panel.pendingClick)
					}
					return
				}
				if panel.pendingClick != "one" {
					t.Fatalf("pendingClick = %q, want one", panel.pendingClick)
				}
				historyTableActivatePendingClick(panel.table, sel("activatePendingClick:"), 0)
				if len(events) != 1 || events[0] != "one" {
					t.Errorf("delayed single-click events = %v, want [one]", events)
				}
				if panel.pendingClick != "" {
					t.Errorf("fired pending click was not cleared: %q", panel.pendingClick)
				}
			})
		})
	}
}
