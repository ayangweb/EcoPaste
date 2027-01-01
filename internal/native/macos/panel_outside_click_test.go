//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

type panelEventRecorder struct {
	events []string
}

func (r *panelEventRecorder) Emit(name string, _ any) {
	r.events = append(r.events, name)
}

func (r *panelEventRecorder) count(name string) int {
	total := 0
	for _, event := range r.events {
		if event == name {
			total++
		}
	}
	return total
}

func TestPanelOutsideClickMonitorLifecycle(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		panel := NewPanel(nil).(*Panel)
		panel.cx = &panelEventRecorder{}
		window := newPanelFixtureWindow(t, panel, CGRect{
			Origin: CGPoint{X: 120, Y: 120},
			Size:   CGSize{Width: 420, Height: 560},
		})
		closed := false
		defer func() {
			window.Send(sel("close"))
			window.Send(sel("release"))
			if !closed {
				panel.Close()
			}
		}()

		if panel.outsideMonitor != 0 {
			t.Error("outside-click monitor installed before panel was shown")
			pool.Send(sel("drain"))
			return
		}

		showPanelFixtureWindow(window)
		first := panel.outsideMonitor
		if first == 0 {
			t.Error("ordering panel on screen did not install outside-click monitor")
			pool.Send(sel("drain"))
			return
		}

		panel.startOutsideClickMonitor()
		if panel.outsideMonitor != first {
			t.Error("startOutsideClickMonitor replaced an active monitor")
			pool.Send(sel("drain"))
			return
		}

		first.Send(sel("retain"))
		window.Send(sel("orderOut:"), objc.ID(0))
		pool.Send(sel("drain"))
		if panel.outsideMonitor != 0 {
			t.Error("ordering panel off screen left outside-click monitor active")
		}
		if count := objc.Send[uint](first, sel("retainCount")); count != 1 {
			t.Errorf("monitor retainCount after orderOut = %d, want 1", count)
		}
		first.Send(sel("release"))

		pool = objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		showPanelFixtureWindow(window)
		second := panel.outsideMonitor
		if second == 0 {
			t.Error("re-showing panel did not reinstall outside-click monitor")
			pool.Send(sel("drain"))
			return
		}
		second.Send(sel("retain"))
		panel.Close()
		closed = true
		pool.Send(sel("drain"))
		if panel.outsideMonitor != 0 {
			t.Error("Panel.Close left outside-click monitor active")
		}
		if count := objc.Send[uint](second, sel("retainCount")); count != 1 {
			t.Errorf("monitor retainCount after Close = %d, want 1", count)
		}
		second.Send(sel("release"))
	})
}

func TestPanelOutsideClickHidesUnpinnedVisiblePanel(t *testing.T) {
	onMain(func() {
		recorder := &panelEventRecorder{}
		panel := NewPanel(nil).(*Panel)
		panel.cx = recorder
		window := newPanelFixtureWindow(t, panel, CGRect{
			Origin: CGPoint{X: 120, Y: 120},
			Size:   CGSize{Width: 420, Height: 560},
		})
		closed := false
		defer func() {
			window.Send(sel("close"))
			window.Send(sel("release"))
			if !closed {
				panel.Close()
			}
		}()

		showPanelFixtureWindow(window)
		panel.handleOutsideClick()
		if got := recorder.count("blurHide"); got != 1 {
			t.Errorf("blurHide count after outside click = %d, want 1", got)
			return
		}
		if panel.outsideMonitor != 0 {
			t.Error("outside-click monitor stayed active after emitting blurHide")
		}

		// A second queued callback before Hide completes must not emit again.
		panel.handleOutsideClick()
		if got := recorder.count("blurHide"); got != 1 {
			t.Errorf("blurHide count after queued duplicate click = %d, want 1", got)
			return
		}

		// If the window was already hidden before the callback ran, clean up without emitting.
		window.Send(sel("orderOut:"), objc.ID(0))
		panel.startOutsideClickMonitor()
		panel.handleOutsideClick()
		if got := recorder.count("blurHide"); got != 1 {
			t.Errorf("blurHide count when panel is hidden = %d, want 1", got)
			return
		}
		if panel.outsideMonitor != 0 {
			t.Error("outside-click monitor stayed active for a hidden window")
		}

		// A stale callback after Close must be a safe no-op.
		panel.Close()
		closed = true
		panel.handleOutsideClick()
		if got := recorder.count("blurHide"); got != 1 {
			t.Errorf("blurHide count after Close = %d, want 1", got)
		}
	})
}

func TestPanelOutsideClickRespectsBlurGuards(t *testing.T) {
	guards := []struct {
		name  string
		arm   func(*Panel)
		clear func(*Panel)
	}{
		{
			name:  "pinned",
			arm:   func(p *Panel) { p.pinned = true },
			clear: func(p *Panel) { p.pinned = false },
		},
		{
			name:  "dragging",
			arm:   func(p *Panel) { p.dragging = true },
			clear: func(p *Panel) { p.dragging = false },
		},
		{
			name:  "previewing",
			arm:   func(p *Panel) { p.previewing = true },
			clear: func(p *Panel) { p.previewing = false },
		},
		{
			name:  "suppressPanelBlur",
			arm:   func(*Panel) { suppressPanelBlur.Store(true) },
			clear: func(*Panel) { suppressPanelBlur.Store(false) },
		},
		{
			name: "groupPopover",
			arm: func(p *Panel) {
				p.groupPopover.Send(sel("setAnimates:"), false)
				p.showNewGroupPopover(0)
			},
			clear: func(p *Panel) {
				p.dismissGroupPopover(true)
			},
		},
		{
			name: "notePopover",
			arm: func(p *Panel) {
				p.notePopover.Send(sel("setAnimates:"), false)
				p.SetProp("rows", []presentation.HistoryRow{{ID: "row-1", Title: "hello"}})
				p.showNotePopover("row-1")
			},
			clear: func(p *Panel) {
				p.dismissNotePopover(true)
			},
		},
		{
			name: "editPopover",
			arm: func(p *Panel) {
				p.editPopover.Send(sel("setAnimates:"), false)
				p.SetProp("rows", []presentation.HistoryRow{{ID: "row-1", Title: "hello", Kind: "text"}})
				p.SetProp("edit", presentation.EditContent{Active: true, ID: "row-1", Text: "hello"})
			},
			clear: func(p *Panel) {
				p.dismissEditPopover(true)
			},
		},
	}

	for _, guard := range guards {
		t.Run(guard.name, func(t *testing.T) {
			onMain(func() {
				recorder := &panelEventRecorder{}
				panel := NewPanel(nil).(*Panel)
				panel.cx = recorder
				window := newPanelFixtureWindow(t, panel, CGRect{
					Origin: CGPoint{X: 120, Y: 120},
					Size:   CGSize{Width: 420, Height: 560},
				})
				defer func() {
					suppressPanelBlur.Store(false)
					guard.clear(panel)
					window.Send(sel("close"))
					window.Send(sel("release"))
					panel.Close()
				}()

				showPanelFixtureWindow(window)
				guard.arm(panel)
				panel.handleOutsideClick()
				if got := recorder.count("blurHide"); got != 0 {
					t.Errorf("guard %s emitted blurHide %d times, want 0", guard.name, got)
					return
				}
				if panel.outsideMonitor == 0 {
					t.Errorf("guard %s stopped outside-click monitor while panel stayed visible", guard.name)
					return
				}

				guard.clear(panel)
				panel.handleOutsideClick()
				if got := recorder.count("blurHide"); got != 1 {
					t.Errorf("clearing guard %s emitted blurHide %d times, want 1", guard.name, got)
				}
			})
		})
	}
}

func TestPanelResignKeyDeduplicatesQueuedOutsideClick(t *testing.T) {
	onMain(func() {
		recorder := &panelEventRecorder{}
		panel := NewPanel(nil).(*Panel)
		panel.cx = recorder
		window := newPanelFixtureWindow(t, panel, CGRect{
			Origin: CGPoint{X: 120, Y: 120},
			Size:   CGSize{Width: 420, Height: 560},
		})
		defer func() {
			window.Send(sel("close"))
			window.Send(sel("release"))
			panel.Close()
		}()

		showPanelFixtureWindow(window)
		note := objc.ID(class("NSNotification")).Send(
			sel("notificationWithName:object:"), nsString(windowDidResignKey), window)
		panelWindowResignedKey(panel.observer, 0, note)
		if got := recorder.count("blurHide"); got != 1 {
			t.Errorf("blurHide count after resignKey = %d, want 1", got)
			return
		}
		if panel.outsideMonitor != 0 {
			t.Error("resignKey blur hide left outside-click monitor active")
		}

		panel.handleOutsideClick()
		if got := recorder.count("blurHide"); got != 1 {
			t.Errorf("blurHide count after queued outside click = %d, want 1", got)
		}
	})
}

func TestPanelOutsideClickMonitorInstallsWhenAttachedToVisibleWindow(t *testing.T) {
	onMain(func() {
		recorder := &panelEventRecorder{}
		panel := NewPanel(nil).(*Panel)
		panel.cx = recorder

		frame := CGRect{
			Origin: CGPoint{X: 120, Y: 120},
			Size:   CGSize{Width: 420, Height: 560},
		}
		placeholder := objc.ID(class("NSView")).Send(sel("new"))
		window := newPanelCardFixtureWindow(t, placeholder, frame)
		placeholder.Send(sel("release"))
		defer func() {
			window.Send(sel("close"))
			window.Send(sel("release"))
			panel.Close()
		}()

		// Reproduce first-show ordering (e.g. ECOPASTE_SHOW_ON_LAUNCH=1) where
		// the window orders on screen and becomes key before panel.view moves
		// into the window.
		showPanelFixtureWindow(window)
		keyNote := objc.ID(class("NSNotification")).Send(
			sel("notificationWithName:object:"), nsString(windowDidBecomeKey), window)
		panelWindowBecameKey(panel.observer, 0, keyNote)
		if panel.outsideMonitor != 0 {
			t.Error("outside-click monitor installed before panel view moved to window")
			return
		}

		content := window.Send(sel("contentView"))
		setFrame(panel.view, 0, 0, frame.Size.Width, frame.Size.Height)
		content.Send(sel("addSubview:"), panel.view)
		if panel.outsideMonitor == 0 {
			t.Error("attaching panel view to an already visible window did not install outside-click monitor")
			return
		}

		panel.handleOutsideClick()
		if got := recorder.count("blurHide"); got != 1 {
			t.Errorf("blurHide count after outside click on late-attached view = %d, want 1", got)
		}
		if panel.outsideMonitor != 0 {
			t.Error("outside-click monitor stayed active after emitting blurHide")
		}
	})
}
