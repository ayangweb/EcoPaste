package desktopui

import (
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPanelPublishesOnlyFocusedPrintableShiftCommands(t *testing.T) {
	history := &fakeHistory{
		updates: make(chan struct{}, 1),
		items:   []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "A clip"}},
		preview: presentation.HistoryPreview{Enabled: true, Kind: "text", Title: "A clip", Text: "Synthetic preview"},
	}
	var published atomic.Pointer[[]string]
	app := startPanel(t, Model{History: history, OnPanelCommandKeys: func(keys []string) { published.Store(&keys) }})
	app.WaitFor("text:A clip", 2*time.Second)
	assertKeys := func(want ...string) {
		t.Helper()
		app.WaitUntil(2*time.Second, func() bool {
			if current := published.Load(); current != nil {
				return slices.Equal(*current, want)
			}
			return len(want) == 0
		})
	}
	update := func(enabled bool) {
		updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
			s.Window.Copy = settings.ShortcutBinding{Enabled: enabled, Keys: "Shift+A"}
			s.Window.Note = settings.ShortcutBinding{Enabled: true, Keys: "Shift+B"}
			s.Window.Pin = settings.ShortcutBinding{Enabled: true, Keys: "Shift+Enter"}
		})
	}
	update(true)
	waitForSearchFocus(t, app, "panel open")
	assertKeys()
	app.Focus("id:history-list")
	assertKeys("shift+a", "shift+b")
	app.Focus("id:history-clear")
	assertKeys("shift+a", "shift+b")
	app.Focus("id:history-search")
	assertKeys()
	app.Key("shift+a")
	app.WaitUntil(2*time.Second, func() bool { return searchText(app) == "A" })
	assertKeys()
	app.Focus("id:history-list")
	app.Key("space")
	app.WaitFor("text:Synthetic preview", 2*time.Second)
	assertKeys("shift+a", "shift+b")
	app.Key("escape")
	waitForSearchFocus(t, app, "preview closed")
	assertKeys()
	app.Focus("id:history-list")
	app.Key("shift+b")
	app.WaitFor("id:note-editor", 2*time.Second)
	assertKeys()
	app.Key("escape")
	app.WaitForGone("id:note-editor", 2*time.Second)
	app.Focus("id:history-list")
	assertKeys("shift+a", "shift+b")
	app.Press("id:history-shortcuts")
	assertKeys()
	app.Key("escape")
	app.Focus("id:history-list")
	assertKeys("shift+a", "shift+b")
	update(false)
	assertKeys("shift+b")
}

func TestPanelClearsPublishedCommandsWhenHiddenOrDisposed(t *testing.T) {
	history := &fakeHistory{
		updates: make(chan struct{}, 1),
		items:   []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "A clip"}},
	}
	var active, visible, mounted *core.Signal[bool]
	var published atomic.Pointer[[]string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		active = core.NewSignal(cx, true)
		visible = core.NewSignal(cx, true)
		mounted = core.NewSignal(cx, true)
		return core.Show{When: mounted.Get, Then: func(cx *core.Scope) core.Node {
			return ClipboardPanel(Model{History: history, PanelActive: active, PanelVisible: visible,
				OnPanelCommandKeys: func(keys []string) { published.Store(&keys) },
			})(cx)
		}}
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(420, 612))
	app.WaitFor("text:A clip", 2*time.Second)
	updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
		s.Window.Copy = settings.ShortcutBinding{Enabled: true, Keys: "Shift+A"}
	})
	app.Focus("id:history-list")
	app.WaitUntil(2*time.Second, func() bool {
		keys := published.Load()
		return keys != nil && slices.Equal(*keys, []string{"shift+a"})
	})
	app.Post(func() { active.Set(false); visible.Set(false) })
	app.WaitUntil(2*time.Second, func() bool { return len(*published.Load()) == 0 })
	app.Post(func() { visible.Set(true); active.Set(true) })
	waitForSearchFocus(t, app, "reopened panel")
	app.Focus("id:history-list")
	app.WaitUntil(2*time.Second, func() bool { return slices.Equal(*published.Load(), []string{"shift+a"}) })
	app.Post(func() { mounted.Set(false) })
	app.WaitUntil(2*time.Second, func() bool { return len(*published.Load()) == 0 })
}

func TestPanelCommandKeysClearDuringCompositionAndInputFocus(t *testing.T) {
	history := &fakeHistory{items: alignmentItems(), updates: make(chan struct{}, 1)}
	var state *panelState
	var published atomic.Pointer[[]string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		preparePanelScope(cx)
		state = newPanelState(cx, Model{History: history, OnPanelCommandKeys: func(keys []string) { published.Store(&keys) }})
		return panelMainRoot(cx, state, state.model)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(420, 560))
	app.WaitFor("text:First clip", time.Second)
	updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
		s.Window.Copy = settings.ShortcutBinding{Enabled: true, Keys: "Shift+A"}
	})
	assertKeys := func(want ...string) {
		t.Helper()
		app.WaitUntil(time.Second, func() bool {
			keys := published.Load()
			return keys != nil && slices.Equal(*keys, want)
		})
	}
	app.Focus("id:history-list")
	assertKeys("shift+a")
	app.Post(func() { state.searchCompositionChanged(core.Composition{Composing: true}) })
	assertKeys()
	app.Post(func() { state.searchCompositionChanged(core.Composition{}) })
	assertKeys("shift+a")
	app.Focus("id:history-search")
	assertKeys()
}

func TestPanelPublishesShiftNumpadCommandsOnlyOutsideSearch(t *testing.T) {
	history := &fakeHistory{items: alignmentItems(), updates: make(chan struct{}, 1)}
	var published atomic.Pointer[[]string]
	app := startPanel(t, Model{History: history, OnPanelCommandKeys: func(keys []string) { published.Store(&keys) }})
	app.WaitFor("text:First clip", time.Second)
	for _, key := range []string{"Numpad0", "Numpad1", "Numpad2", "Numpad3", "Numpad4", "Numpad5", "Numpad6", "Numpad7", "Numpad8", "Numpad9",
		"NumpadAdd", "NumpadSubtract", "NumpadMultiply", "NumpadDivide", "NumpadDecimal"} {
		t.Run(key, func(t *testing.T) {
			value := "Shift+" + key
			updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
				s.Window.Copy = settings.ShortcutBinding{Enabled: true, Keys: value}
			})
			app.Focus("id:history-list")
			app.WaitUntil(time.Second, func() bool {
				keys := published.Load()
				return keys != nil && slices.Equal(*keys, []string{shortcut.NSGoKey(value)})
			})
			app.Focus("id:history-search")
			app.WaitUntil(time.Second, func() bool {
				keys := published.Load()
				return keys != nil && len(*keys) == 0
			})
		})
	}
}
