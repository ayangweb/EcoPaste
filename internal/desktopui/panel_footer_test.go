package desktopui

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type footerBlockingHistory struct {
	*fakeHistory
	started sync.Once
	release chan struct{}
	start   chan struct{}
}

func (h *footerBlockingHistory) List(ctx context.Context, query presentation.HistoryQuery) (presentation.HistoryPage, error) {
	h.started.Do(func() { close(h.start) })
	select {
	case <-h.release:
		return h.fakeHistory.List(ctx, query)
	case <-ctx.Done():
		return presentation.HistoryPage{}, ctx.Err()
	}
}

func TestPanelFooterUsesLoadingAndZeroCountCopy(t *testing.T) {
	history := &footerBlockingHistory{
		fakeHistory: &fakeHistory{},
		release:     make(chan struct{}),
		start:       make(chan struct{}),
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{History: history})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
	<-history.start

	loading := app.WaitFor("id:history-footer >> text:"+i18n.T(i18n.PanelLoading), 2*time.Second)
	if got, want := loading.TextStyle.Color, core.DefaultTheme().Light.Colors["faint"]; got != want {
		t.Fatalf("loading footer color = %v, want faint %v", got, want)
	}

	close(history.release)
	zero := app.WaitFor("id:history-footer >> text:"+labelCount(0), 2*time.Second)
	if got, want := zero.TextStyle.Color, core.DefaultTheme().Light.TextMuted; got != want {
		t.Fatalf("zero count footer color = %v, want muted %v", got, want)
	}
	if app.Exists("id:history-footer >> text:" + i18n.T(i18n.PanelHistoryLabel)) {
		t.Fatal("empty footer still shows the panel label instead of a zero count")
	}

	app.SetEnvironment(core.Environment{
		OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive, Dark: true,
	})
	app.WaitUntil(2*time.Second, func() bool {
		return app.Find("id:history-footer >> text:"+labelCount(0)).TextStyle.Color == core.DefaultTheme().Dark.TextMuted
	})
	if got, want := app.Find("id:history-footer >> text:"+labelCount(0)).TextStyle.Color, core.DefaultTheme().Dark.TextMuted; got != want {
		t.Fatalf("dark zero count footer color = %v, want %v", got, want)
	}
}
