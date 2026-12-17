package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func startPanelWithEnv(t *testing.T, env core.Environment, opts ...nsgotest.Option) *nsgotest.App {
	t.Helper()
	history := &fakeHistory{items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}}}
	all := append([]nsgotest.Option{
		nsgotest.Environment(env),
		nsgotest.Size(436, 576),
	}, opts...)
	return nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{History: history})(cx)
	}, all...)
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
