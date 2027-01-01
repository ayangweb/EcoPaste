//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func TestPanelMiddleClickActivatesPlainText(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		panel := NewPanel(nil).(*Panel)
		defer panel.Close()
		panel.setRows([]presentation.HistoryRow{{ID: "one"}, {ID: "two"}})
		var events []string
		panel.cx = previewTestEmitter(func(name string, data any) {
			if name == "activatePlain" {
				events = append(events, data.(string))
			}
		})

		panel.behavior = presentation.PanelBehavior{MiddleClickPastePlain: false}
		if panel.middleClickRow(1) || len(events) != 0 {
			t.Fatalf("disabled middle click handled events: %v", events)
		}

		panel.behavior = presentation.PanelBehavior{MiddleClickPastePlain: true}
		if !panel.middleClickRow(1) {
			t.Fatal("enabled middle click did not handle row 1")
		}
		if len(events) != 1 || events[0] != "two" {
			t.Fatalf("middle-click events = %v, want [two]", events)
		}
		if panel.selection != "two" {
			t.Fatalf("selection = %q, want two", panel.selection)
		}
		if panel.middleClickRow(-1) || panel.middleClickRow(len(panel.rows)) {
			t.Fatal("out-of-range middle click was handled")
		}
		if len(events) != 1 {
			t.Fatalf("out-of-range middle click emitted more events: %v", events)
		}
	})
}

var (
	testMiddleClickButton   int64
	testMiddleClickLocation CGPoint
)

func testMiddleClickButtonNumber(objc.ID, objc.SEL) int64 {
	return testMiddleClickButton
}

func testMiddleClickLocationInWindow(objc.ID, objc.SEL) CGPoint {
	return testMiddleClickLocation
}

func TestHistoryTableMiddleClickEventActivatesPlainText(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		panel := NewPanel(nil).(*Panel)
		window := newPanelFixtureWindow(t, panel, CGRect{Origin: CGPoint{X: 80, Y: 100}, Size: CGSize{Width: 420, Height: 440}})
		defer func() {
			panel.Close()
			window.Send(sel("close"))
			window.Send(sel("release"))
		}()
		var events []string
		panel.cx = previewTestEmitter(func(name string, data any) {
			if name == "activatePlain" {
				events = append(events, data.(string))
			}
		})
		panel.behavior = presentation.PanelBehavior{MiddleClickPastePlain: false}
		panel.SetProp("rows", []presentation.HistoryRow{{ID: "one"}, {ID: "two"}})
		panel.SetProp("total", int64(2))
		showPanelFixtureWindow(window)
		panel.view.Send(sel("layoutSubtreeIfNeeded"))

		rect := objc.Send[CGRect](panel.table, sel("rectOfRow:"), int64(1))
		center := CGPoint{X: rect.Origin.X + rect.Size.Width/2, Y: rect.Origin.Y + rect.Size.Height/2}
		testMiddleClickLocation = objc.Send[CGPoint](panel.table, sel("convertPoint:toView:"), center, objc.ID(0))
		testMiddleClickButton = 2
		eventClass, err := objc.RegisterClass("EcoPasteTestMiddleClickEvent", class("NSObject"), nil, nil, []objc.MethodDef{
			{Cmd: sel("buttonNumber"), Fn: testMiddleClickButtonNumber},
			{Cmd: sel("locationInWindow"), Fn: testMiddleClickLocationInWindow},
		})
		if err != nil {
			t.Fatal(err)
		}
		event := objc.ID(eventClass).Send(sel("new"))
		defer event.Send(sel("release"))

		panel.table.Send(sel("otherMouseDown:"), event)
		if len(events) != 0 {
			t.Fatalf("disabled middle-click fired events: %v", events)
		}
		panel.behavior = presentation.PanelBehavior{MiddleClickPastePlain: true}
		panel.table.Send(sel("otherMouseDown:"), event)
		if len(events) != 1 || events[0] != "two" {
			t.Fatalf("middle-click events = %v, want [two]", events)
		}
		if panel.selection != "two" {
			t.Fatalf("selection = %q, want two", panel.selection)
		}
	})
}

func TestHistoryTableMiddleClickRespectsOpenEditor(t *testing.T) {
	for _, text := range []string{"original", "unsaved synthetic draft"} {
		t.Run(text, func(t *testing.T) {
			withInteractionPanel(t, func(f *interactionFixture) {
				p := f.panel
				p.behavior.MiddleClickPastePlain = true
				clickSecondRow := func() {
					rect := send[CGRect](p.table, sel("rectOfRow:"), int64(1))
					center := CGPoint{X: rect.Origin.X + rect.Size.Width/2, Y: rect.Origin.Y + rect.Size.Height/2}
					point := send[CGPoint](p.table, sel("convertPoint:toView:"), center, objc.ID(0))
					event := objc.ID(class("NSEvent")).Send(
						sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
						uint64(eventOtherMouseDown), point, uint64(0), 1.0, send[int64](f.window, sel("windowNumber")),
						objc.ID(0), int64(0), int64(1), float32(1))
					// AppKit's mouse-event factory assigns button 0 to otherMouseDown.
					// Correct only that getter; the real event still passes through
					// NSApplication, the popover and the window's native hit testing.
					withNativeGetter(t, objc.Class(event.Send(sel("class"))), "buttonNumber", false,
						func(objc.ID, objc.SEL) int64 { return 2 }, func() {
							app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
							app.Send(sel("sendEvent:"), event)
						})
				}

				clickSecondRow()
				assertInteractionEvents(t, f, "select", "activatePlain")
				p.selectRow(0)
				p.showEditPopover(presentation.EditContent{ID: "one", Text: "original"})
				p.editArea.setString(text)
				f.focus(t, p.editArea.text)
				f.events = nil

				clickSecondRow()
				assertInteractionEvents(t, f)
				if p.selection != "one" || !p.editPopoverActive() || p.editTargetID != "one" || p.editArea.stringValue() != text {
					t.Errorf("middle click changed the open editor: selection=%q active=%v target=%q text=%q",
						p.selection, p.editPopoverActive(), p.editTargetID, p.editArea.stringValue())
				}

				p.cancelEdit()
				f.focus(t, p.table)
				f.events = nil
				clickSecondRow()
				assertInteractionEvents(t, f, "select", "activatePlain")
			})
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
