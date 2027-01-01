package desktopui

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPanelNestedInteractionsReleaseOnlyTheirOwnKeys(t *testing.T) {
	for _, outerFirst := range []bool{false, true} {
		name := "inner first"
		if outerFirst {
			name = "outer first"
		}
		t.Run(name, func(t *testing.T) {
			history := &fakeHistory{items: alignmentItems()}
			var state *panelState
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				preparePanelScope(cx)
				state = newPanelState(cx, Model{History: history})
				return panelMainRoot(cx, state, state.model)
			}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(420, 560))
			app.WaitFor("text:First clip", time.Second)
			app.Focus("id:history-list")
			var outer, inner *panelKeyInteraction
			var outerScope, innerScope *core.Scope
			app.Post(func() {
				state.keyScope.Run(func() {
					outerScope = state.keyScope.Child()
					innerScope = state.keyScope.Child()
				})
				outerScope.Run(func() { outer = state.newKeyInteraction(outerScope, "") })
				innerScope.Run(func() { inner = state.newKeyInteraction(innerScope, "") })
				outer.set(true)
				inner.set(true)
			})
			app.Key("mod+c")
			assertNoPanelActions(t, app, history)
			first, second := innerScope, outerScope
			if outerFirst {
				first, second = outerScope, innerScope
			}
			app.Post(first.Dispose)
			app.Key("mod+c")
			assertNoPanelActions(t, app, history)
			app.Post(second.Dispose)
			app.Key("mod+c")
			waitForCopy(t, app, history, "one", nil)
			app.Post(func() { outer.set(false); inner.set(false) })
			if len(state.keyInteractions) != 0 {
				t.Fatal("releasing an interaction twice retained a keyboard claim")
			}
		})
	}
}

func TestPanelKeysFollowActivationAndVisibility(t *testing.T) {
	history := &fakeHistory{items: alignmentItems()}
	var active, visible *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		active, visible = core.NewSignal(cx, true), core.NewSignal(cx, true)
		return ClipboardPanel(Model{History: history, PanelActive: active, PanelVisible: visible})(cx)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(420, 612))
	app.WaitFor("text:First clip", time.Second)
	app.Focus("id:history-list")
	app.Post(func() { active.Set(false) })
	assertInactivePanelKeys(t, app, history)
	app.Post(func() { visible.Set(false); active.Set(true) })
	assertInactivePanelKeys(t, app, history)
	app.Post(func() { visible.Set(true) })
	app.Focus("id:history-list")
	app.Key("mod+c")
	waitForCopy(t, app, history, "one", nil)
}

func assertInactivePanelKeys(t *testing.T, app *nsgotest.App, history *fakeHistory) {
	t.Helper()
	for _, target := range []string{"history-search", "history-list"} {
		app.Focus("id:" + target)
		app.Key("enter")
		app.Key("mod+c")
		app.Key("mod+v")
		assertNoPanelActions(t, app, history)
	}
}

func TestPanelKeysFollowWindowLifecycle(t *testing.T) {
	history := &fakeHistory{items: alignmentItems()}
	app := startPanel(t, Model{History: history})
	app.SetEnvironment(panelTestEnv(core.LifecycleInactive))
	assertInactivePanelKeys(t, app, history)
	app.SetEnvironment(panelTestEnv(core.LifecycleActive))
	app.Focus("id:history-list")
	app.Key("enter")
	waitForPaste(t, app, history, "one")
}

func TestPanelUnmountReleasesInteractionsAndBindings(t *testing.T) {
	history := &fakeHistory{items: alignmentItems()}
	var mounted *core.Signal[bool]
	var state *panelState
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		mounted = core.NewSignal(cx, true)
		return core.Show{When: mounted.Get, Then: func(cx *core.Scope) core.Node {
			preparePanelScope(cx)
			state = newPanelState(cx, Model{History: history})
			return panelMainRoot(cx, state, state.model)
		}}
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(420, 560))
	app.WaitFor("text:First clip", time.Second)
	app.Key("mod+n")
	app.WaitFor("id:group-name-input", time.Second)
	owner := state.shortcutOwner
	app.Post(func() { mounted.Set(false) })
	app.WaitForGone("id:panel-root", time.Second)
	if state.keyScope != nil || !owner.Disposed() || len(state.keyInteractions) != 0 {
		t.Fatal("unmounted panel retained keyboard ownership")
	}
	app.Key("mod+c")
	app.Key("mod+v")
	assertNoPanelActions(t, app, history)
}
