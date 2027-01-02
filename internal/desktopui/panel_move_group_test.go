package desktopui

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type moveGroupHistory struct {
	*selectionHistory
	batchErr  error
	batchGate <-chan struct{}
}

func (h *moveGroupHistory) Batch(ctx context.Context, request presentation.BatchRequest) (bool, error) {
	h.requests <- request
	if h.batchGate != nil {
		select {
		case <-h.batchGate:
		case <-ctx.Done():
			return false, ctx.Err()
		}
	}
	return h.batchErr == nil, h.batchErr
}

func moveGroupFixture() *moveGroupHistory {
	h := &moveGroupHistory{selectionHistory: selectionHistoryFixture(3)}
	h.updates = make(chan struct{}, 1)
	h.groups = []presentation.GroupOption{{ID: "work", Name: "Work"}, {ID: "personal", Name: "Personal"}}
	shortcuts := panelTestSettingsShortcuts()
	shortcuts.Window.MoveToGroup = settings.ShortcutBinding{Enabled: true, Keys: "Control+Shift+M"}
	h.panelOptions.Shortcuts = presentation.PanelShortcutsFromSettings(shortcuts)
	return h
}

func openGroupPicker(t *testing.T, app *nsgotest.App) {
	t.Helper()
	app.WaitFor("text:Work", time.Second)
	app.Focus("id:history-list")
	app.Key("mod+shift+m")
	app.WaitFor("id:move-group-commands", time.Second)
}

func waitForMoveGroupIdle(t *testing.T, app *nsgotest.App, state *panelState) {
	t.Helper()
	app.WaitUntil(2*time.Second, func() bool {
		completed := make(chan bool, 1)
		app.Post(func() { completed <- !state.batchBusy && !state.loading.Get() })
		app.Settle()
		return <-completed
	})
}

func TestPanelMoveGroupShortcutUsesKeyboardPicker(t *testing.T) {
	h := moveGroupFixture()
	app := startPanel(t, Model{History: h})
	app.WaitFor("text:Card 0", time.Second)
	app.WaitFor("text:Work", time.Second)
	waitForSearchFocus(t, app, "before group picker")
	app.Key("mod+shift+m")
	app.WaitFor("id:move-group-commands", time.Second)
	if frame := app.Find("id:move-group-picker").Frame; frame.Size.Width > 380 {
		t.Fatalf("group picker exceeds panel width: %+v", frame)
	}
	app.Key("down")
	app.Key("enter")
	request := h.next(t)
	if request.Action != presentation.BatchMove || request.GroupID != "work" || !slices.Equal(request.IDs, []string{"0"}) {
		t.Fatalf("move = %+v", request)
	}
	app.WaitForGone("id:move-group-commands", time.Second)
	waitForSearchFocus(t, app, "group picker accepted")
}

func TestPanelMoveGroupPickerSearchAndCancelOwnTheKeyboard(t *testing.T) {
	h := moveGroupFixture()
	var hidden atomic.Int32
	var state *panelState
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		preparePanelScope(cx)
		state = newPanelState(cx, Model{History: h, OnHide: func() { hidden.Add(1) }})
		return panelMainRoot(cx, state, state.model)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(420, 560))
	app.WaitFor("text:Card 0", time.Second)
	app.WaitUntil(2*time.Second, func() bool { return app.Animated("id:panel-root").Opacity == 1 })
	open := func() {
		app.Focus("id:history-list")
		app.Key("mod+shift+m")
		app.WaitFor("id:move-group-commands >> text:Work", time.Second)
	}
	open()
	app.Type("id:move-group-commands >> role:textbox", "Personal")
	app.Key("enter")
	if request := h.next(t); request.GroupID != "personal" {
		t.Fatalf("search selected %q", request.GroupID)
	}
	app.WaitForGone("id:move-group-commands", time.Second)
	// Closing the picker precedes batch completion and the resulting reload.
	waitForMoveGroupIdle(t, app, state)
	open()
	app.Key("mod+shift+m")
	app.Key("mod+c")
	app.Key("backspace")
	app.Key("escape")
	app.WaitForGone("id:move-group-commands", time.Second)
	waitForSearchFocus(t, app, "group picker cancelled")
	if hidden.Load() != 0 {
		t.Fatal("picker Escape hid the panel")
	}
	select {
	case request := <-h.requests:
		t.Fatalf("cancel dispatched %+v", request)
	default:
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.copyCalls != 0 || h.pasteCalls != 0 || h.deletedID != "" {
		t.Fatal("picker leaked keys to a history action")
	}
}

func TestPanelMoveGroupPickerFreezesSingleAndBatchTargets(t *testing.T) {
	for _, multiple := range []bool{false, true} {
		t.Run(map[bool]string{false: "single", true: "batch"}[multiple], func(t *testing.T) {
			h := moveGroupFixture()
			app := startPanel(t, Model{History: h})
			app.WaitFor("text:Card 0", time.Second)
			want := []string{"0"}
			if multiple {
				app.PressWith("text:Card 2", core.Modifiers{Control: true})
				want = []string{"0", "2"}
			}
			openGroupPicker(t, app)
			h.mu.Lock()
			h.items = []presentation.HistoryItem{{ID: "new", Kind: "text", Title: "New arrival"}}
			h.mu.Unlock()
			h.updates <- struct{}{}
			app.WaitFor("text:New arrival", time.Second)
			app.Key("down")
			app.Key("enter")
			request := h.next(t)
			if request.Action != presentation.BatchMove || request.GroupID != "work" || !slices.Equal(request.IDs, want) {
				t.Fatalf("refresh changed frozen targets: %+v, want %v", request, want)
			}
		})
	}
}

func TestPanelMoveGroupPickerFailureShowsReason(t *testing.T) {
	h := moveGroupFixture()
	h.batchErr = errors.New("database unavailable")
	app := startPanel(t, Model{History: h})
	app.WaitFor("text:Card 0", time.Second)
	openGroupPicker(t, app)
	app.Key("enter")
	request := h.next(t)
	if request.GroupID != "" {
		t.Fatalf("first option should be ungrouped: %+v", request)
	}
	app.WaitFor("text:"+i18n.T(i18n.NoticeGroupMoveFailed)+" >> nth=0", time.Second)
	app.WaitFor("text:database unavailable", time.Second)
}

func TestPanelMoveGroupCompletionKeepsNewSelection(t *testing.T) {
	h := moveGroupFixture()
	gate := make(chan struct{})
	h.batchGate = gate
	var state *panelState
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		preparePanelScope(cx)
		state = newPanelState(cx, Model{History: h})
		return panelMainRoot(cx, state, state.model)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(420, 560))
	app.WaitFor("text:Card 0", time.Second)
	app.WaitUntil(2*time.Second, func() bool { return app.Animated("id:panel-root").Opacity == 1 })
	app.Focus("id:history-list")
	app.Key("mod+shift+m")
	app.WaitFor("id:move-group-commands >> text:Work", time.Second)
	app.Key("down")
	app.Key("enter")
	if request := h.next(t); request.Action != presentation.BatchMove || request.GroupID != "work" || !slices.Equal(request.IDs, []string{"0"}) {
		t.Fatalf("move = %+v", request)
	}
	app.WaitForGone("id:move-group-commands", time.Second)
	app.Press("id:history-multi")
	app.Press("text:Card 1")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 1), time.Second)
	close(gate)
	// The selection toolbar is already visible while the earlier move is busy.
	waitForMoveGroupIdle(t, app, state)
	app.WaitFor("id:history-exit-multi", time.Second)
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 1), time.Second)
	app.Focus("id:history-list")
	app.Key("ctrl+c")
	if request := h.next(t); request.Action != presentation.BatchCopy || !slices.Equal(request.IDs, []string{"1"}) {
		t.Fatalf("move completion replaced new selection: %+v", request)
	}
}

func TestPanelMoveGroupPickerClearsWhenPanelHides(t *testing.T) {
	h := moveGroupFixture()
	var visible *core.Signal[bool]
	var state *panelState
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		preparePanelScope(cx)
		visible = core.NewSignal(cx, true)
		state = newPanelState(cx, Model{History: h, PanelVisible: visible})
		return panelMainRoot(cx, state, state.model)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(420, 560))
	app.WaitFor("text:Card 0", time.Second)
	app.Post(state.openMoveGroupPicker)
	app.WaitFor("id:move-group-commands", time.Second)
	app.Post(func() { visible.Set(false) })
	app.WaitForGone("id:move-group-commands", time.Second)
	if len(state.moveGroupPicker.request.IDs) != 0 {
		t.Fatal("hidden panel retained move targets")
	}
}

func TestPanelMoveGroupPickerCancelsWhenScopeChanges(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*panelState)
	}{
		{"search", func(s *panelState) { s.setQuery("Card 1") }},
		{"type", func(s *panelState) { s.setFilter("image") }},
		{"group", func(s *panelState) { s.setCollection("work", false) }},
		{"favorites", func(s *panelState) { s.setCollection("", true) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, callbackBeforeEffect := range []bool{false, true} {
				t.Run(map[bool]string{false: "reactive-close", true: "stale-callback"}[callbackBeforeEffect], func(t *testing.T) {
					h := moveGroupFixture()
					var state *panelState
					app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
						preparePanelScope(cx)
						state = newPanelState(cx, Model{History: h})
						return panelMainRoot(cx, state, state.model)
					}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(420, 560))
					app.WaitFor("text:Card 0", time.Second)
					app.Post(state.openMoveGroupPicker)
					app.WaitFor("id:move-group-commands >> text:Work", time.Second)
					beforeEffect := make(chan bool, 1)
					app.Post(func() {
						state.scope.Batch(func() {
							tc.change(state)
							if callbackBeforeEffect {
								beforeEffect <- state.moveGroupPicker.open.Get()
								state.chooseMoveGroup("group:work")
							}
						})
					})
					app.WaitForGone("id:move-group-commands", time.Second)
					if callbackBeforeEffect && !<-beforeEffect {
						t.Fatal("test did not exercise the callback before the closing effect")
					}
					cleared := make(chan bool, 1)
					app.Post(func() {
						state.chooseMoveGroup("group:work")
						cleared <- !state.moveGroupPicker.open.Get() && len(state.moveGroupPicker.request.IDs) == 0 && !state.batchBusy
					})
					app.Settle()
					if !<-cleared {
						t.Fatal("scope change retained or dispatched move targets")
					}
					select {
					case request := <-h.requests:
						t.Fatalf("scope change dispatched %+v", request)
					default:
					}
				})
			}
		})
	}
}

func TestSettingsMoveGroupShortcutHasNamedEditableRow(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	app := startShortcutSettings(t, settingsModel)
	app.WaitFor("text:"+i18n.T(i18n.SettingsShortcutMoveToGroup), time.Second)
	recorder := app.Find("id:settings-shortcut-window-moveToGroup")
	if recorder == nil || recorder.Props.Disabled {
		t.Fatal("move-to-group shortcut recorder is missing or not editable")
	}
	toggle := app.Find("id:settings-shortcut-enabled-window-moveToGroup")
	if toggle == nil || toggle.Props.Checked {
		t.Fatal("move-to-group shortcut should stay off until configured")
	}
}

func TestPanelMoveGroupShortcutStartsUnassigned(t *testing.T) {
	h := moveGroupFixture()
	h.panelOptions.Shortcuts = presentation.PanelShortcutsFromSettings(panelTestSettingsShortcuts())
	app := startPanel(t, Model{History: h})
	app.WaitFor("text:Card 0", time.Second)
	app.Focus("id:history-list")
	app.Key("mod+shift+m")
	if app.Exists("id:move-group-commands") {
		t.Fatal("unassigned move shortcut claimed a key combination")
	}
	app.Press("id:history-shortcuts")
	app.WaitFor("text:"+i18n.T(i18n.PanelShortcutsTitle), time.Second)
	if app.Exists("text:" + i18n.T(i18n.SettingsShortcutMoveToGroup)) {
		t.Fatal("unassigned move shortcut appeared in shortcut help")
	}
}

func TestPanelMoveGroupShortcutTracksEnabledAndCustomKeys(t *testing.T) {
	h := moveGroupFixture()
	app := startPanel(t, Model{History: h})
	app.WaitFor("text:Card 0", time.Second)
	updatePanelShortcuts(t, app, h.fakeHistory, func(s *settings.Shortcuts) {
		s.Window.MoveToGroup.Enabled = false
	})
	app.Focus("id:history-list")
	app.Key("mod+shift+m")
	if app.Exists("id:move-group-commands") {
		t.Fatal("disabled move shortcut opened picker")
	}
	updatePanelShortcuts(t, app, h.fakeHistory, func(s *settings.Shortcuts) {
		s.Window.MoveToGroup = settings.ShortcutBinding{Enabled: true, Keys: "Control+Shift+G"}
	})
	app.Focus("id:history-list")
	app.Key("mod+shift+m")
	if app.Exists("id:move-group-commands") {
		t.Fatal("old move shortcut opened picker after rebinding")
	}
	app.Key("mod+shift+g")
	app.WaitFor("id:move-group-commands", time.Second)
	app.Key("escape")
	app.WaitForGone("id:move-group-commands", time.Second)
	app.Press("id:history-shortcuts")
	app.WaitFor("text:"+i18n.T(i18n.SettingsShortcutMoveToGroup), time.Second)
	app.WaitFor("text:Ctrl+Shift+G", time.Second)
}

func TestPanelMoveGroupShortcutIgnoresEmptyAndReadOnlyHistory(t *testing.T) {
	for _, readOnly := range []bool{false, true} {
		h := moveGroupFixture()
		if !readOnly {
			h.items = nil
		}
		app := startPanel(t, Model{History: h, ReadOnly: readOnly})
		app.Focus("id:history-list")
		app.Key("mod+shift+m")
		if app.Exists("id:move-group-commands") {
			t.Fatalf("picker opened without writable selection (readOnly=%v)", readOnly)
		}
	}
}
