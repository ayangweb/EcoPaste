//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
)

type editEventRecorder struct {
	saves   []presentation.EditSave
	cancels int
	others  []string
}

func (r *editEventRecorder) Emit(name string, data any) {
	switch name {
	case "saveEdit":
		r.saves = append(r.saves, data.(presentation.EditSave))
	case "cancelEdit":
		r.cancels++
	default:
		r.others = append(r.others, name)
	}
}

func TestHistoryKeyActionEditTextOnlyForTextRows(t *testing.T) {
	shortcuts := presentation.DefaultPanelShortcuts()
	action, handled := historyKeyActionWith(shortcuts, keyE, commandModifier,
		presentation.HistoryRow{Kind: "text", ID: "one"})
	if !handled || action != "editText" {
		t.Fatalf("text row edit shortcut = %q, %v; want editText, true", action, handled)
	}
	if action, handled := historyKeyActionWith(shortcuts, keyE, commandModifier,
		presentation.HistoryRow{Kind: "image", ID: "img"}); handled || action == "editText" {
		t.Fatalf("image row edit shortcut = %q, %v; want no match", action, handled)
	}
}

func TestEditPopoverSaveCancelAndDirtyGuard(t *testing.T) {
	onMain(func() {
		recorder := &editEventRecorder{}
		panel := NewPanel(nil).(*Panel)
		panel.cx = recorder
		panel.editPopover.Send(sel("setAnimates:"), false)
		window := newPanelFixtureWindow(t, panel, CGRect{
			Origin: CGPoint{X: 120, Y: 120},
			Size:   CGSize{Width: 420, Height: 560},
		})
		defer func() {
			panel.dismissEditPopover(true)
			window.Send(sel("close"))
			window.Send(sel("release"))
			panel.Close()
		}()
		showPanelFixtureWindow(window)
		panel.SetProp("rows", []presentation.HistoryRow{{ID: "row-1", Kind: "text", Title: "hello"}})
		panel.SetProp("edit", presentation.EditContent{Active: true, ID: "row-1", Text: "hello"})
		if !panel.editPopoverActive() {
			t.Fatal("edit popover did not open")
		}
		if got := panel.editArea.stringValue(); got != "hello" {
			t.Fatalf("editor text = %q, want hello", got)
		}
		if panel.editDirty() {
			t.Fatal("fresh editor reported dirty")
		}
		if !send[bool](panel.editHint, sel("isHidden")) {
			t.Error("rich hint shown for plain text row")
		}
		if !panelEditPopoverShouldClose(0, 0, panel.editPopover) {
			t.Error("clean editor refused to close")
		}

		panel.editArea.setString("draft")
		if !panel.editDirty() {
			t.Fatal("edited text not reported dirty")
		}
		if panelEditPopoverShouldClose(0, 0, panel.editPopover) {
			t.Error("dirty editor allowed an outside click to discard edits")
		}
		panel.saveEdit()
		if len(recorder.saves) != 1 || recorder.saves[0] != (presentation.EditSave{ID: "row-1", Text: "draft"}) {
			t.Fatalf("save events = %+v", recorder.saves)
		}
		if recorder.cancels != 0 {
			t.Fatalf("changed save emitted %d cancels", recorder.cancels)
		}

		panel.editArea.setString("hello")
		panel.saveEdit()
		if len(recorder.saves) != 1 || recorder.cancels != 1 {
			t.Fatalf("unchanged save: saves=%+v cancels=%d", recorder.saves, recorder.cancels)
		}
	})
}

func TestEditPopoverRichHintAndHeight(t *testing.T) {
	if editPopoverHeight(true) <= editPopoverHeight(false) {
		t.Fatalf("rich height %v should exceed plain height %v", editPopoverHeight(true), editPopoverHeight(false))
	}
	onMain(func() {
		recorder := &editEventRecorder{}
		panel := NewPanel(nil).(*Panel)
		panel.cx = recorder
		panel.editPopover.Send(sel("setAnimates:"), false)
		window := newPanelFixtureWindow(t, panel, CGRect{
			Origin: CGPoint{X: 120, Y: 120},
			Size:   CGSize{Width: 420, Height: 560},
		})
		defer func() {
			panel.dismissEditPopover(true)
			window.Send(sel("close"))
			window.Send(sel("release"))
			panel.Close()
		}()
		showPanelFixtureWindow(window)
		panel.SetProp("rows", []presentation.HistoryRow{{ID: "row-1", Kind: "text", Title: "hello"}})
		panel.SetProp("edit", presentation.EditContent{Active: true, ID: "row-1", Text: "hello", Rich: true})
		if send[bool](panel.editHint, sel("isHidden")) {
			t.Error("rich hint hidden for rich text row")
		}
	})
}
