//go:build windows

package desktopapp

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPreparePanelPasteKeepsPinnedPanelVisible(t *testing.T) {
	hidden, restored, released, resumed := 0, 0, 0, 0
	finish := preparePanelPaste(true,
		func() { hidden++ },
		func() { restored++ },
		func() bool { released++; return true },
		func() { resumed++ },
	)
	if hidden != 0 || restored != 0 || released != 1 {
		t.Fatalf("pinned prepare = hidden %d, restored %d, released %d", hidden, restored, released)
	}
	if finish == nil {
		t.Fatal("pinned paste returned no resume callback")
	}
	finish(true)
	if hidden != 0 || restored != 0 || resumed != 1 {
		t.Fatalf("pinned success = hidden %d, restored %d, resumed %d", hidden, restored, resumed)
	}
	finish(false)
	if hidden != 0 || restored != 0 || resumed != 2 {
		t.Fatalf("pinned failure = hidden %d, restored %d, resumed %d", hidden, restored, resumed)
	}

	finish = preparePanelPaste(true, nil, nil, func() bool { return false }, func() { t.Fatal("resume ran without release") })
	if finish != nil {
		t.Fatal("pinned paste without a released focus returned a resume callback")
	}

	hidden, restored = 0, 0
	finish = preparePanelPaste(false,
		func() { hidden++ },
		func() { restored++ },
		func() bool { t.Fatal("unpinned paste released panel focus"); return true },
		func() { t.Fatal("unpinned paste resumed panel focus") },
	)
	if hidden != 1 || restored != 0 || finish == nil {
		t.Fatalf("unpinned prepare = hidden %d, restored %d, finish %v", hidden, restored, finish != nil)
	}
	finish(true)
	if restored != 0 {
		t.Fatalf("unpinned success restored %d times", restored)
	}
	finish(false)
	if restored != 1 {
		t.Fatalf("unpinned failure restored %d times, want 1", restored)
	}
}

func TestPasteIntoForegroundResumesPinnedPanelAfterPasteAttempt(t *testing.T) {
	var root *core.Scope
	app := nsgotest.StartApp(t, func(cx *core.Scope) { root = cx },
		nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive}))
	originalSend := sendPaste
	t.Cleanup(func() { sendPaste = originalSend })

	run := func(sendErr error) error {
		sendPaste = func() error { return sendErr }
		hidden, released, resumed, pasted := 0, 0, 0, 0
		result := make(chan error, 1)
		go func() {
			result <- pasteIntoForeground(t.Context(), root, func() func(bool) {
				return preparePanelPaste(true,
					func() { hidden++ },
					func() { t.Error("pinned paste restored a hidden panel") },
					func() bool { released++; return true },
					func() { resumed++ },
				)
			}, func() { pasted++ })
		}()
		var err error
		done := false
		app.WaitUntil(2*time.Second, func() bool {
			select {
			case err = <-result:
				done = true
				return true
			default:
				return false
			}
		})
		if !done {
			t.Fatal("paste did not finish")
		}
		app.Settle()
		if hidden != 0 || released != 1 {
			t.Fatalf("pinned prepare = hidden %d, released %d", hidden, released)
		}
		if resumed != 1 {
			t.Fatalf("pinned resume after paste = %d, want 1", resumed)
		}
		wantPasted := 0
		if sendErr == nil {
			wantPasted = 1
		}
		if pasted != wantPasted {
			t.Fatalf("pasted callback = %d, want %d", pasted, wantPasted)
		}
		return err
	}

	if err := run(nil); err != nil {
		t.Fatalf("pinned paste error = %v", err)
	}
	err := run(errors.New("send failed"))
	if err == nil || !strings.Contains(err.Error(), "send failed") {
		t.Fatalf("pinned paste failure = %v", err)
	}
}
