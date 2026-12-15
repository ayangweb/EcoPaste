//go:build darwin

package macos

import (
	"sync"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/base/toast"
)

var (
	registerNoticeOnce     sync.Once
	noticeCardClass        objc.Class
	noticeBorderClass      objc.Class
	noticeWindowClass      objc.Class
	noticeHUDRootClass     objc.Class
	noticeTarget           objc.ID
	noticeTargetClass      objc.Class
	noticeCardsByView      = map[objc.ID]*noticeCard{}
	noticeCardsByClose     = map[objc.ID]*noticeCard{}
	noticeCardsByAction    = map[objc.ID]*noticeCard{}
	postNoticeAnnouncement func(uintptr, uintptr, uintptr)
)

func registerNoticeClasses() {
	if err := registerIconButtonClass(); err != nil {
		panic(err)
	}
	var err error
	noticeCardClass, err = objc.RegisterClass("EcoPasteNoticeCard", class("NSView"), nil, nil, []objc.MethodDef{
		{Cmd: sel("acceptsFirstMouse:"), Fn: func(objc.ID, objc.SEL, objc.ID) bool { return true }},
		{Cmd: sel("mouseDown:"), Fn: func(objc.ID, objc.SEL, objc.ID) {}},
		{Cmd: sel("updateTrackingAreas"), Fn: func(self objc.ID, _ objc.SEL) {
			sendSuper[objc.ID](self, noticeCardClass, sel("updateTrackingAreas"))
			ensureHoverTracking(self)
		}},
		{Cmd: sel("mouseEntered:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
			if card := noticeCardsByView[self]; card != nil {
				card.host.hoverStack(true, time.Now())
			}
		}},
		{Cmd: sel("mouseExited:"), Fn: func(self objc.ID, _ objc.SEL, event objc.ID) {
			if card := noticeCardsByView[self]; card != nil {
				card.host.pointerExited(event)
			}
		}},
		{Cmd: sel("viewDidChangeEffectiveAppearance"), Fn: func(self objc.ID, _ objc.SEL) {
			sendSuper[objc.ID](self, noticeCardClass, sel("viewDidChangeEffectiveAppearance"))
			if card := noticeCardsByView[self]; card != nil {
				card.refreshAppearance()
			}
		}},
	})
	if err != nil {
		panic(err)
	}
	registerNoticeStack()
	noticeBorderClass, err = objc.RegisterClass("EcoPasteNoticeBorder", class("NSView"), nil, nil, []objc.MethodDef{
		{Cmd: sel("drawRect:"), Fn: drawNoticeBorder},
		{Cmd: sel("hitTest:"), Fn: func(objc.ID, objc.SEL, CGPoint) objc.ID { return 0 }},
	})
	if err != nil {
		panic(err)
	}
	noticeWindowClass, err = objc.RegisterClass("EcoPasteNoticeHUD", class("NSPanel"), nil, nil, []objc.MethodDef{
		{Cmd: sel("canBecomeKeyWindow"), Fn: func(objc.ID, objc.SEL) bool { return false }},
		{Cmd: sel("canBecomeMainWindow"), Fn: func(objc.ID, objc.SEL) bool { return false }},
	})
	if err != nil {
		panic(err)
	}
	noticeHUDRootClass, err = objc.RegisterClass("EcoPasteNoticeHUDRoot", class("NSView"), nil, nil, []objc.MethodDef{
		{Cmd: sel("hitTest:"), Fn: func(self objc.ID, _ objc.SEL, point CGPoint) objc.ID {
			hit := sendSuper[objc.ID](self, noticeHUDRootClass, sel("hitTest:"), point)
			if hit == self {
				return 0
			}
			return hit
		}},
	})
	if err != nil {
		panic(err)
	}
	targetClass, err := objc.RegisterClass("EcoPasteNoticeTarget", class("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("noticeTick:"), Fn: func(objc.ID, objc.SEL, objc.ID) {
			now := time.Now()
			for host := range noticeHosts {
				host.advance(now)
			}
			refreshNoticeTimer()
		}},
		{Cmd: sel("dismissNotice:"), Fn: func(_ objc.ID, _ objc.SEL, sender objc.ID) {
			if card := noticeCardsByClose[sender]; card != nil && !card.covered && card.status != toast.Ending && card.data.Kind != NoticeLoading {
				card.host.dismiss(card.id, time.Now())
			}
		}},
		{Cmd: sel("noticeFocusChanged:"), Fn: func(_ objc.ID, _ objc.SEL, sender objc.ID) {
			card := noticeCardsByClose[sender]
			if card == nil {
				card = noticeCardsByAction[sender]
			}
			if card != nil {
				now := time.Now()
				card.host.consumeAdvance(now, true)
				card.host.sync(now)
			}
		}},
		{Cmd: sel("activateNotice:"), Fn: func(_ objc.ID, _ objc.SEL, sender objc.ID) {
			if card := noticeCardsByAction[sender]; card != nil {
				card.activateAction()
			}
		}},
		{Cmd: sel("noticeWindowChanged:"), Fn: noticeWindowChanged},
		{Cmd: sel("noticeScreensChanged:"), Fn: func(objc.ID, objc.SEL, objc.ID) {
			resetNoticeHUDScreen()
			positionNoticeHUD()
		}},
		{Cmd: sel("noticeDisplayChanged:"), Fn: func(objc.ID, objc.SEL, objc.ID) {
			for host := range noticeHosts {
				for _, card := range host.cards {
					card.refreshAppearance()
				}
				host.visibilityChanged(time.Now())
			}
		}},
	})
	if err != nil {
		panic(err)
	}
	noticeTargetClass = targetClass
	if lib, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil {
		if symbol, err := purego.Dlsym(lib, "NSAccessibilityPostNotificationWithUserInfo"); err == nil {
			purego.RegisterFunc(&postNoticeAnnouncement, symbol)
		}
		_ = purego.Dlclose(lib)
	}
}

func startNoticeObservers() {
	if noticeTarget != 0 {
		return
	}
	noticeTarget = objc.ID(noticeTargetClass).Send(sel("new"))
	center := objc.ID(class("NSNotificationCenter")).Send(sel("defaultCenter"))
	center.Send(sel("addObserver:selector:name:object:"), noticeTarget, sel("noticeScreensChanged:"),
		nsString("NSApplicationDidChangeScreenParametersNotification"), objc.ID(0))
	for _, name := range []string{windowDidOrderOnScreen, windowDidOrderOffScreen, windowDidBecomeKey,
		windowDidResignKey, "NSWindowDidMiniaturizeNotification", "NSWindowDidDeminiaturizeNotification",
		"NSWindowDidResizeNotification", "NSWindowWillCloseNotification"} {
		center.Send(sel("addObserver:selector:name:object:"), noticeTarget, sel("noticeWindowChanged:"), nsString(name), objc.ID(0))
	}
	workspace := objc.ID(class("NSWorkspace")).Send(sel("sharedWorkspace"))
	workspace.Send(sel("notificationCenter")).Send(sel("addObserver:selector:name:object:"), noticeTarget,
		sel("noticeDisplayChanged:"), nsString("NSWorkspaceAccessibilityDisplayOptionsDidChangeNotification"), objc.ID(0))
}

func stopNoticeObservers() {
	if noticeTarget == 0 {
		return
	}
	objc.ID(class("NSObject")).Send(sel("cancelPreviousPerformRequestsWithTarget:"), noticeTarget)
	objc.ID(class("NSNotificationCenter")).Send(sel("defaultCenter")).Send(sel("removeObserver:"), noticeTarget)
	objc.ID(class("NSWorkspace")).Send(sel("sharedWorkspace")).Send(sel("notificationCenter")).
		Send(sel("removeObserver:"), noticeTarget)
	noticeTarget.Send(sel("release"))
	noticeTarget = 0
}

func noticeWindowChanged(_ objc.ID, _ objc.SEL, note objc.ID) {
	window := note.Send(sel("object"))
	for host := range noticeHosts {
		if host.window() == window && host != noticeHUDHost {
			if goString(note.Send(sel("name"))) == "NSWindowWillCloseNotification" {
				host.close(true)
				continue
			}
			host.visibilityChanged(time.Now())
		}
	}
}
