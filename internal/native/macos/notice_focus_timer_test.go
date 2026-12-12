//go:build darwin

package macos

import (
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
)

func TestNoticeNonKeyPanelIgnoresInactiveCloseResponder(t *testing.T) {
	withNoticePanelTimerHost(t, func(host *noticeHost, window objc.ID) {
		handle := host.show(Notice{Kind: NoticeInfo, Title: "Operation complete", Duration: 80 * time.Millisecond}, time.Now())
		card := host.cards[handle.id]
		// AppKit preserves firstResponder when another window takes key focus.
		// That stored responder is no longer a keyboard interaction.
		if !objc.Send[bool](window, sel("makeFirstResponder:"), card.closeButton) ||
			window.Send(sel("firstResponder")) != card.closeButton {
			t.Error("fixture could not preserve the close button as first responder")
			return
		}
		if host.controlFocused() {
			t.Error("a non-key window reports an actively focused close button")
		}
		if !waitNoticeRunLoop("", time.Second, func() bool { return host.manager.Len() == 0 }) {
			t.Errorf("inactive first responder prevented automatic expiry: paused=%v timer=%v", host.paused(), noticeTimer != 0)
			return
		}
		assertNoticeTimerCleanup(t, host, handle)
	})
}
