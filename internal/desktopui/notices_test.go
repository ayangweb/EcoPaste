package desktopui

import (
	"errors"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func startNoticePanel(t *testing.T, history *fakeHistory, opts ...nsgotest.Option) *nsgotest.App {
	t.Helper()
	all := append([]nsgotest.Option{
		nsgotest.Environment(panelTestEnv(core.LifecycleActive)),
		nsgotest.Size(436, 576),
	}, opts...)
	return nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{History: history})(cx)
	}, all...)
}

func TestPanelNoticesUseOneToastAcrossOutcomes(t *testing.T) {
	history := previewSelectionHistory()
	app := startNoticePanel(t, history)
	app.WaitFor("text:Preview clip", 2*time.Second)
	app.Press("text:Preview clip")
	app.Key("space")
	app.WaitFor("id:history-preview-text", 2*time.Second)
	app.SelectTextRange("id:history-preview-text-area", "id:history-preview-text", 0, "id:history-preview-text", 5)

	app.Key("mod+c")
	waitForCopyResult(t, history, func() bool { return history.copyTextCall == 1 })
	toast := app.WaitFor("id:panel-notice", 2*time.Second)
	if toast.Props.Role != core.RoleStatus || toast.Props.Label != i18n.T(i18n.NoticeCopied) {
		t.Fatalf("success toast reads %q as %v", toast.Props.Label, toast.Props.Role)
	}

	app.Press("id:panel-notice-close")
	app.WaitForGone("id:panel-notice", 2*time.Second)
	app.WaitForGone("id:history-preview", 2*time.Second)
	// The transient popover closes on the outside press that dismissed the
	// toast; reopen it and restore a preview selection for the next outcome.
	app.Key("space")
	app.WaitFor("id:history-preview-text", 2*time.Second)
	app.SelectTextRange("id:history-preview-text-area", "id:history-preview-text", 0, "id:history-preview-text", 5)

	history.mu.Lock()
	history.copyTextErr = errors.New("writer unavailable")
	history.mu.Unlock()
	app.Key("mod+c")
	waitForCopyResult(t, history, func() bool { return history.copyTextCall == 2 })
	toast = app.WaitFor("id:panel-notice", 2*time.Second)
	if toast.Props.Role != core.RoleAlert || toast.Props.Label != i18n.T(i18n.NoticeCopyFailed)+". writer unavailable" {
		t.Fatalf("failure toast reads %q as %v", toast.Props.Label, toast.Props.Role)
	}

	history.mu.Lock()
	history.copyTextErr = nil
	history.mu.Unlock()
	app.Key("mod+c")
	waitForCopyResult(t, history, func() bool { return history.copyTextCall == 3 })
	app.WaitFor("text:"+i18n.T(i18n.NoticeCopied), 2*time.Second)
	if len(app.Query("id:panel-notice")) != 1 {
		t.Fatalf("notices stacked instead of replacing: %d toasts", len(app.Query("id:panel-notice")))
	}
	if app.Exists("text:" + i18n.T(i18n.NoticeCopyFailed)) {
		t.Fatal("previous failure toast stayed after a new notice replaced it")
	}
}

func TestPanelNoticesDismissAfterTheirDuration(t *testing.T) {
	history := previewSelectionHistory()
	app := startNoticePanel(t, history, nsgotest.ManualFrames())
	app.Advance(panelFadeDuration)
	app.WaitFor("text:Preview clip", 2*time.Second)
	app.Press("text:Preview clip")
	app.Key("space")
	app.Advance(panelFadeDuration)
	app.WaitFor("id:history-preview-text", 2*time.Second)
	app.SelectTextRange("id:history-preview-text-area", "id:history-preview-text", 0, "id:history-preview-text", 5)
	app.Key("mod+c")
	waitForCopyResult(t, history, func() bool { return history.copyTextCall == 1 })
	deadline := time.Now().Add(2 * time.Second)
	for !app.Exists("id:panel-notice") {
		if time.Now().After(deadline) {
			t.Fatal("toast did not appear")
		}
		app.Advance(50 * time.Millisecond)
	}
	app.Advance(noticeSuccessDuration - time.Second)
	if !app.Exists("id:panel-notice") {
		t.Fatal("success toast closed before its duration")
	}
	app.Advance(2 * time.Second)
	if app.Exists("id:panel-notice") {
		t.Fatal("success toast stayed past its duration")
	}
}
