package desktopui

import (
	"context"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// gatedHistory holds List until gate is closed, so a test can inspect a cold
// panel while its first history page is still in flight.
type gatedHistory struct {
	*fakeHistory
	gate chan struct{}
}

func (g *gatedHistory) List(ctx context.Context, query presentation.HistoryQuery) (presentation.HistoryPage, error) {
	select {
	case <-g.gate:
	case <-ctx.Done():
		return presentation.HistoryPage{}, ctx.Err()
	}
	return g.fakeHistory.List(ctx, query)
}

func startPanelWithEnv(t *testing.T, env core.Environment, opts ...nsgotest.Option) *nsgotest.App {
	t.Helper()
	history := &fakeHistory{items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}}}
	all := append([]nsgotest.Option{
		nsgotest.Environment(env),
		nsgotest.Size(420, 612),
	}, opts...)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{History: history})(cx)
	}, all...)
	app.WaitUntil(2*time.Second, func() bool { return len(app.Query("id:history-row-one")) == 1 })
	return app
}

func TestPanelFadeInAnimatesRootOpacity(t *testing.T) {
	app := startPanelWithEnv(t, panelTestEnv(core.LifecycleActive), nsgotest.ManualFrames())
	root := "id:panel-root"
	if got := app.Animated(root).Opacity; got != 0 {
		t.Fatalf("initial root opacity = %v, want 0", got)
	}
	app.Advance(70 * time.Millisecond)
	mid := app.Animated(root).Opacity
	if mid <= 0 || mid >= 1 {
		t.Fatalf("mid-fade root opacity = %v, want between 0 and 1", mid)
	}
	// easeOut reaches past the linear midpoint by 70ms.
	if mid <= 0.5 {
		t.Fatalf("mid-fade root opacity = %v, want easeOut progress above 0.5", mid)
	}
	app.Advance(70 * time.Millisecond)
	if got := app.Animated(root).Opacity; got != 1 {
		t.Fatalf("settled root opacity = %v, want 1", got)
	}
}

func TestPanelColdOpenWaitsForFirstPageBeforeFading(t *testing.T) {
	gate := make(chan struct{})
	history := &gatedHistory{
		fakeHistory: &fakeHistory{items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}}},
		gate:        gate,
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{History: history})(cx)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(420, 612), nsgotest.ManualFrames())
	root := "id:panel-root"
	// The first page is still loading: the fade has to wait so the content
	// lands at zero opacity instead of showing up mid-fade.
	app.Advance(panelFadeDuration)
	if got := app.Animated(root).Opacity; got != 0 {
		t.Fatalf("opacity while the first page loads = %v, want 0", got)
	}
	close(gate)
	app.WaitUntil(2*time.Second, func() bool { return len(app.Query("id:history-row-one")) == 1 })
	app.Advance(70 * time.Millisecond)
	if mid := app.Animated(root).Opacity; mid <= 0.5 || mid >= 1 {
		t.Fatalf("mid-fade opacity after the first page landed = %v, want easeOut progress between 0.5 and 1", mid)
	}
	app.Advance(panelFadeDuration)
	if got := app.Animated(root).Opacity; got != 1 {
		t.Fatalf("settled opacity = %v, want 1", got)
	}
}

func TestPanelFadeInSkipsUnderReduceMotion(t *testing.T) {
	env := panelTestEnv(core.LifecycleActive)
	env.ReduceMotion = true
	app := startPanelWithEnv(t, env, nsgotest.ManualFrames())
	if got := app.Animated("id:panel-root").Opacity; got != 1 {
		t.Fatalf("reduced-motion root opacity = %v, want 1 immediately", got)
	}
}

func TestPanelFadeInRestartsOnNextActivation(t *testing.T) {
	env := panelTestEnv(core.LifecycleActive)
	app := startPanelWithEnv(t, env, nsgotest.ManualFrames())
	app.Advance(panelFadeDuration)
	if got := app.Animated("id:panel-root").Opacity; got != 1 {
		t.Fatalf("first fade settled opacity = %v, want 1", got)
	}
	app.SetEnvironment(panelTestEnv(core.LifecycleInactive))
	app.SetEnvironment(panelTestEnv(core.LifecycleActive))
	if got := app.Animated("id:panel-root").Opacity; got != 0 {
		t.Fatalf("opacity after re-activation = %v, want 0 before the fade", got)
	}
	app.Advance(panelFadeDuration)
	if got := app.Animated("id:panel-root").Opacity; got != 1 {
		t.Fatalf("second fade settled opacity = %v, want 1", got)
	}
}

func TestPinnedPanelRefocusKeepsRevealedOpacity(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}}}
	var active, visible, pinned *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		active = core.NewSignal(cx, false)
		visible = core.NewSignal(cx, false)
		pinned = core.NewSignal(cx, true)
		return ClipboardPanel(Model{
			History:      history,
			ReadOnly:     true,
			Pinned:       pinned,
			PanelActive:  active,
			PanelVisible: visible,
		})(cx)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(420, 612), nsgotest.ManualFrames())
	root := "id:panel-root"
	visible.Set(true)
	active.Set(true)
	app.Settle()
	deadline := time.Now().Add(2 * time.Second)
	for len(app.Query("id:history-row-content-one")) != 1 {
		if time.Now().After(deadline) {
			t.Fatal("history row did not render after reveal")
		}
		app.Advance(16 * time.Millisecond)
	}
	app.Advance(panelFadeDuration)
	if got := app.Animated(root).Opacity; got != 1 {
		t.Fatalf("settled opacity = %v, want 1", got)
	}
	history.mu.Lock()
	queriesBefore := len(history.queries)
	history.mu.Unlock()
	active.Set(false)
	app.Settle()
	if got := app.Animated(root).Opacity; got != 1 {
		t.Fatalf("opacity after pinned focus loss = %v, want 1", got)
	}
	active.Set(true)
	app.Settle()
	if got := app.Animated(root).Opacity; got != 1 {
		t.Fatalf("opacity right after refocus = %v, want 1 without replaying the fade", got)
	}
	app.Advance(panelFadeDuration)
	if got := app.Animated(root).Opacity; got != 1 {
		t.Fatalf("opacity after refocus settled = %v, want 1", got)
	}
	history.mu.Lock()
	queriesAfter := len(history.queries)
	history.mu.Unlock()
	if queriesAfter != queriesBefore {
		t.Fatalf("refocus reloaded history: %d -> %d queries", queriesBefore, queriesAfter)
	}
	visible.Set(false)
	active.Set(false)
	app.Settle()
	visible.Set(true)
	app.Settle()
	if got := app.Animated(root).Opacity; got != 0 {
		t.Fatalf("opacity after reveal = %v, want 0 before the fade", got)
	}
	active.Set(true)
	app.Advance(panelFadeDuration)
	if got := app.Animated(root).Opacity; got != 1 {
		t.Fatalf("reveal fade settled opacity = %v, want 1", got)
	}
}

func TestPanelCapsuleFadeTracksMainWindowFade(t *testing.T) {
	app := startPanelWithEnv(t, panelTestEnv(core.LifecycleActive), nsgotest.ManualFrames())
	rail := "id:panel-capsule-rail"
	if got := app.Animated(rail).Opacity; got != 0 {
		t.Fatalf("initial capsule opacity = %v, want 0", got)
	}
	app.Advance(70 * time.Millisecond)
	mid := app.Animated(rail).Opacity
	if mid <= 0.5 || mid >= 1 {
		t.Fatalf("mid-fade capsule opacity = %v, want easeOut progress between 0.5 and 1", mid)
	}
	if got := app.Animated("id:panel-root").Opacity; got != mid {
		t.Fatalf("capsule opacity = %v, want same as main root %v", got, mid)
	}
	app.Advance(70 * time.Millisecond)
	if got := app.Animated(rail).Opacity; got != 1 {
		t.Fatalf("settled capsule opacity = %v, want 1", got)
	}
}

func TestPanelCapsuleRerenderKeepsFadeValue(t *testing.T) {
	app := startPanelWithEnv(t, panelTestEnv(core.LifecycleActive), nsgotest.ManualFrames())
	app.Advance(40 * time.Millisecond)
	before := app.Animated("id:panel-capsule-rail").Opacity
	if before <= 0 || before >= 1 {
		t.Fatalf("mid-fade capsule opacity = %v, want between 0 and 1", before)
	}
	// Switching the collection re-renders the capsule rail mid-fade; the rail
	// must keep the fade's value instead of binding a fresh opaque value.
	app.Press("id:capsule-favorite")
	if got := app.Animated("id:panel-capsule-rail").Opacity; got != before {
		t.Fatalf("capsule opacity after re-render = %v, want unchanged %v", got, before)
	}
}

func TestPanelResetFadeParksPanelTransparentUntilNextActivation(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}}}
	var prepareShow func()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		main, capsule, _, prepare, _ := ClipboardPanelWindows(Model{History: history})
		prepareShow = prepare
		return core.View{
			Style: core.Style{Width: core.Pct(100), Height: core.Pct(100), Direction: core.Column},
			Children: []core.Node{
				core.View{Style: core.Style{Width: core.Pct(100), Height: core.Pt(panelCapsuleHeight)}, Children: []core.Node{capsule(cx)}},
				core.View{Style: core.Style{Width: core.Pct(100), FlexGrow: 1}, Children: []core.Node{main(cx)}},
			},
		}
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(panelCardWidth, panelCardHeight+panelCapsuleHeight), nsgotest.ManualFrames())
	app.WaitUntil(2*time.Second, func() bool { return len(app.Query("id:history-row-one")) == 1 })
	if prepareShow == nil {
		t.Fatal("ClipboardPanelWindows returned no prepareShow")
	}
	app.Advance(panelFadeDuration)
	for _, id := range []string{"id:panel-root", "id:panel-capsule-rail"} {
		if got := app.Animated(id).Opacity; got != 1 {
			t.Fatalf("settled %s opacity = %v, want 1", id, got)
		}
	}
	prepareShow()
	app.Settle()
	for _, id := range []string{"id:panel-root", "id:panel-capsule-rail"} {
		if got := app.Animated(id).Opacity; got != 0 {
			t.Fatalf("%s opacity after reset = %v, want 0", id, got)
		}
	}
	// The reset parks the panel without starting a fade of its own.
	app.Advance(panelFadeDuration)
	for _, id := range []string{"id:panel-root", "id:panel-capsule-rail"} {
		if got := app.Animated(id).Opacity; got != 0 {
			t.Fatalf("%s opacity parked = %v, want 0 until the next activation", id, got)
		}
	}
	app.SetEnvironment(panelTestEnv(core.LifecycleInactive))
	app.SetEnvironment(panelTestEnv(core.LifecycleActive))
	app.Advance(panelFadeDuration)
	for _, id := range []string{"id:panel-root", "id:panel-capsule-rail"} {
		if got := app.Animated(id).Opacity; got != 1 {
			t.Fatalf("%s opacity after next activation = %v, want 1", id, got)
		}
	}
}

// startTwoWindowPanel mounts both Windows panel windows in one test tree and
// hands back the fade hooks returned by ClipboardPanelWindows.
func startTwoWindowPanel(t *testing.T, env core.Environment, history *fakeHistory) (*nsgotest.App, func(func(bool))) {
	t.Helper()
	var fadeOut func(func(bool))
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		main, capsule, _, _, fade := ClipboardPanelWindows(Model{History: history})
		fadeOut = fade
		return core.View{
			Style: core.Style{Width: core.Pct(100), Height: core.Pct(100), Direction: core.Column},
			Children: []core.Node{
				core.View{Style: core.Style{Width: core.Pct(100), Height: core.Pt(panelCapsuleHeight)}, Children: []core.Node{capsule(cx)}},
				core.View{Style: core.Style{Width: core.Pct(100), FlexGrow: 1}, Children: []core.Node{main(cx)}},
			},
		}
	}, nsgotest.Environment(env), nsgotest.Size(panelCardWidth, panelCardHeight+panelCapsuleHeight), nsgotest.ManualFrames())
	if fadeOut == nil {
		t.Fatal("ClipboardPanelWindows returned no fadeOut")
	}
	// Fade-in waits for the first history page; wait for the row so the fade
	// has started before tests advance the clock.
	app.WaitUntil(2*time.Second, func() bool { return len(app.Query("id:history-row-one")) == 1 })
	return app, fadeOut
}

func TestPanelFadeOutFadesBothWindowsToZero(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}}}
	app, fadeOut := startTwoWindowPanel(t, panelTestEnv(core.LifecycleActive), history)
	app.Advance(panelFadeDuration)
	for _, id := range []string{"id:panel-root", "id:panel-capsule-rail"} {
		if got := app.Animated(id).Opacity; got != 1 {
			t.Fatalf("settled %s opacity = %v, want 1", id, got)
		}
	}
	var results []bool
	app.Post(func() {
		fadeOut(func(finished bool) { results = append(results, finished) })
	})
	app.Advance(panelFadeOutDuration / 2)
	mainMid := app.Animated("id:panel-root").Opacity
	capsuleMid := app.Animated("id:panel-capsule-rail").Opacity
	if mainMid <= 0 || mainMid >= 1 {
		t.Fatalf("mid-fade-out main opacity = %v, want between 0 and 1", mainMid)
	}
	// EaseIn is slower than linear at the start, so half the duration keeps
	// the card above half opacity.
	if mainMid <= 0.5 {
		t.Fatalf("mid-fade-out main opacity = %v, want easeIn to keep more than half at the midpoint", mainMid)
	}
	if capsuleMid != mainMid {
		t.Fatalf("mid-fade-out capsule opacity = %v, want same as main %v", capsuleMid, mainMid)
	}
	if len(results) != 0 {
		t.Fatalf("fade-out finished early: %v", results)
	}
	app.Advance(panelFadeOutDuration)
	for _, id := range []string{"id:panel-root", "id:panel-capsule-rail"} {
		if got := app.Animated(id).Opacity; got != 0 {
			t.Fatalf("%s opacity after fade-out = %v, want 0", id, got)
		}
	}
	if len(results) != 1 || !results[0] {
		t.Fatalf("fade-out results = %v, want one finished report", results)
	}
}

func TestPanelFadeOutSkipsUnderReduceMotion(t *testing.T) {
	env := panelTestEnv(core.LifecycleActive)
	env.ReduceMotion = true
	history := &fakeHistory{items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}}}
	app, fadeOut := startTwoWindowPanel(t, env, history)
	for _, id := range []string{"id:panel-root", "id:panel-capsule-rail"} {
		if got := app.Animated(id).Opacity; got != 1 {
			t.Fatalf("reduced-motion %s opacity = %v, want 1 immediately", id, got)
		}
	}
	var results []bool
	app.Post(func() {
		fadeOut(func(finished bool) { results = append(results, finished) })
	})
	app.Settle()
	for _, id := range []string{"id:panel-root", "id:panel-capsule-rail"} {
		if got := app.Animated(id).Opacity; got != 0 {
			t.Fatalf("reduced-motion %s opacity after fade-out = %v, want 0", id, got)
		}
	}
	if len(results) != 1 || !results[0] {
		t.Fatalf("reduced-motion fade-out results = %v, want one finished report", results)
	}
}
