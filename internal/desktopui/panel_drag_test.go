package desktopui

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

var errDragStaging = errors.New("drag staging failed")

func TestPanelRowDragFilesOutAndHide(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "Draggable clip"}},
		dragFiles: map[string][]string{
			"one": {`C:\Temp\EcoPaste\Text.txt`},
		},
	}
	var hidden atomic.Int32
	app := startPanel(t, Model{History: history, OnHide: func() { hidden.Add(1) }})
	app.WaitFor("text:Draggable clip", 2*time.Second)
	paths := app.DragFilesOut("id:history-row-one", core.DragCopied)
	if len(paths) != 1 || paths[0] != `C:\Temp\EcoPaste\Text.txt` {
		t.Fatalf("drag files = %q", paths)
	}
	if hidden.Load() != 1 {
		t.Fatalf("hide calls = %d, want 1", hidden.Load())
	}
}

func TestPanelRowDragCancelKeepsPanelOpen(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "Draggable clip"}},
		dragFiles: map[string][]string{
			"one": {`C:\Temp\EcoPaste\Text.txt`},
		},
	}
	var hidden atomic.Int32
	app := startPanel(t, Model{History: history, OnHide: func() { hidden.Add(1) }})
	app.WaitFor("text:Draggable clip", 2*time.Second)
	app.DragFilesOut("id:history-row-one", core.DragCancelled)
	if hidden.Load() != 0 {
		t.Fatalf("cancelled drag hid the panel %d times", hidden.Load())
	}
}

func TestPanelRowDragAcceptedKeepsPinnedPanelOpen(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "Draggable clip"}},
		dragFiles: map[string][]string{
			"one": {`C:\Temp\EcoPaste\Text.txt`},
		},
	}
	var hidden atomic.Int32
	var pinned *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		pinned = core.NewSignal(cx, false)
		return ClipboardPanel(Model{
			History: history,
			Pinned:  pinned,
			OnHide:  func() { hidden.Add(1) },
		})(cx)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(420, 612))
	app.WaitFor("text:Draggable clip", 2*time.Second)
	pinned.Set(true)
	app.DragFilesOut("id:history-row-one", core.DragCopied)
	if hidden.Load() != 0 {
		t.Fatalf("pinned panel hid after drag %d times", hidden.Load())
	}
}

func TestPanelRowDragErrorOffersNoFiles(t *testing.T) {
	history := &fakeHistory{
		items:     []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "Draggable clip"}},
		dragFiles: map[string][]string{"one": {`C:\Temp\EcoPaste\Text.txt`}},
		dragErr:   errDragStaging,
	}
	var state *panelState
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = newPanelState(cx, Model{History: history})
		return state.notices.toasts(ui.ToastBottom, 30, "panel-notices")
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(420, 612))
	var paths []string
	done := make(chan struct{})
	app.Post(func() {
		paths = state.dragFiles(presentation.HistoryRow{ID: "one"})
		close(done)
	})
	app.WaitUntil(2*time.Second, func() bool {
		select {
		case <-done:
			return true
		default:
			return false
		}
	})
	if len(paths) != 0 {
		t.Fatalf("error drag files = %q, want none", paths)
	}
	toast := app.WaitFor("id:panel-notice", 2*time.Second)
	want := i18n.T(i18n.NoticeDragFailed) + ". drag staging failed"
	if toast.Props.Role != core.RoleAlert || toast.Props.Label != want {
		t.Fatalf("drag failure toast = role %q label %q, want %q", toast.Props.Role, toast.Props.Label, want)
	}
}
