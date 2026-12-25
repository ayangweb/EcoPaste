//go:build darwin

package macos

import (
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

var (
	previewCopyTestOnce  sync.Once
	previewCopyTestClass objc.Class
	previewCopyTestErr   error
	previewCopyTestCalls atomic.Int64
)

// newPreviewCopyTestView is a selectable text view that records copy: instead
// of touching the system pasteboard, so the test never replaces the user's
// clipboard content.
func newPreviewCopyTestView(t *testing.T) objc.ID {
	t.Helper()
	previewCopyTestOnce.Do(func() {
		previewCopyTestClass, previewCopyTestErr = objc.RegisterClass("EcoPastePreviewCopyTestView",
			class("NSTextView"), nil, nil, []objc.MethodDef{
				{Cmd: sel("copy:"), Fn: func(objc.ID, objc.SEL, objc.ID) { previewCopyTestCalls.Add(1) }},
			})
	})
	if previewCopyTestErr != nil {
		t.Fatalf("register preview copy test view: %v", previewCopyTestErr)
	}
	return objc.ID(previewCopyTestClass).Send(sel("new"))
}

func TestPreviewCommandCCopiesSelectedText(t *testing.T) {
	withPreviewPanel(t, func(panel *Panel) {
		var events []string
		panel.cx = previewTestEmitter(func(name string, _ any) { events = append(events, name) })
		view := newPreviewCopyTestView(t)
		defer view.Send(sel("release"))
		view.Send(sel("setString:"), nsString("selected preview text"))
		view.Send(sel("setSelectedRange:"), NSRange{Location: 0, Length: 8})
		original := panel.previewText
		panel.previewText = view
		defer func() { panel.previewText = original }()

		previewCopyTestCalls.Store(0)
		if !panel.handlePreviewKey(keyC, commandModifier, false) {
			t.Fatal("Command-C with a preview selection was not handled")
		}
		if calls := previewCopyTestCalls.Load(); calls != 1 {
			t.Fatalf("preview copy: ran %d times, want once", calls)
		}
		if len(events) != 0 {
			t.Fatalf("selected-text copy emitted list actions: %v", events)
		}
		if !panel.previewing {
			t.Error("copying selected text dismissed the preview")
		}
	})
}

func TestPreviewCommandCWithoutSelectionCopiesEntry(t *testing.T) {
	withPreviewPanel(t, func(panel *Panel) {
		var events []string
		panel.cx = previewTestEmitter(func(name string, _ any) { events = append(events, name) })
		panel.previewText.Send(sel("setSelectedRange:"), NSRange{})
		if !panel.handlePreviewKey(keyC, commandModifier, false) {
			t.Fatal("Command-C without a selection was not handled")
		}
		if want := []string{"hidePreview", "copy"}; !slices.Equal(events, want) {
			t.Fatalf("events = %v, want %v", events, want)
		}
	})
}

func TestPreviewSelectionCopyNeedsVisiblePopover(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		view := newPreviewCopyTestView(t)
		defer view.Send(sel("release"))
		view.Send(sel("setString:"), nsString("selected preview text"))
		view.Send(sel("setSelectedRange:"), NSRange{Location: 0, Length: 8})
		panel := &Panel{
			previewing:  true,
			previewText: view,
			rows:        []presentation.HistoryRow{{ID: "row", Kind: "text"}},
			selection:   "row",
			shortcuts:   presentation.DefaultPanelShortcuts(),
		}
		var events []string
		panel.cx = previewTestEmitter(func(name string, _ any) { events = append(events, name) })
		previewCopyTestCalls.Store(0)
		if !panel.handlePreviewKey(keyC, commandModifier, false) {
			t.Fatal("Command-C without a visible popover was not handled")
		}
		if calls := previewCopyTestCalls.Load(); calls != 0 {
			t.Fatalf("hidden preview copied its stale selection %d times", calls)
		}
		if want := []string{"hidePreview", "copy"}; !slices.Equal(events, want) {
			t.Fatalf("events = %v, want %v", events, want)
		}
	})
}
