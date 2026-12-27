//go:build windows

package windows

import "testing"

func TestWinVRepeatedPressAndRelease(t *testing.T) {
	var toggles, masks int
	h := winVHook{post: func() { toggles++ }}
	key := kbdLLHookStruct{vkCode: vkV}
	mods := uint32(panelSideWinL)
	press := func(message uintptr, wantConsumed bool, wantToggles int) {
		t.Helper()
		got := h.handle(message, &key, func() uint32 { return mods }, func() bool { masks++; return true })
		if got != wantConsumed || toggles != wantToggles || masks != wantToggles {
			t.Fatalf("message %#x: consumed=%t, toggles=%d, masks=%d, want %t and %d each", message, got, toggles, masks, wantConsumed, wantToggles)
		}
	}

	press(wmKeyDown, true, 1)
	press(wmKeyDown, true, 1)
	key.flags = llkhfInjected
	press(wmKeyUp, false, 1)
	key.flags = 0
	press(wmKeyDown, true, 1)
	press(wmKeyUp, true, 1)
	// Releasing V alone must re-arm the shortcut while Win stays down.
	press(wmKeyDown, true, 2)
	mods = 0
	press(wmKeyDown, true, 2)
	press(wmKeyUp, true, 2)

	// A V that reached the foreground app must stay there when Win is pressed.
	press(wmKeyDown, false, 2)
	mods = panelSideWinR
	press(wmKeyDown, false, 2)
	press(wmKeyUp, false, 2)
	press(wmSysKeyDown, true, 3)
	press(wmSysKeyUp, true, 3)
}

func TestWinVPassesUnrelatedKeys(t *testing.T) {
	unexpected := func() { t.Fatal("unexpected menu mask or panel toggle") }
	h := winVHook{post: unexpected}
	for _, test := range []struct {
		vk, flags, mods uint32
	}{
		{vkV, 0, 0},
		{vkV, 0, panelSideCtrlL},
		{vkV, 0, panelSideWinL | panelSideShiftR},
		{vkV, 0, panelSideWinR | panelSideCtrlL},
		{vkV, 0, panelSideWinL | panelSideAltR},
		{vkV, llkhfInjected, panelSideWinL},
		{'E', 0, panelSideWinL},
		{0x5B, 0, 0},
	} {
		key := kbdLLHookStruct{vkCode: test.vk, flags: test.flags}
		for _, message := range []uintptr{wmKeyDown, wmKeyUp} {
			if h.handle(message, &key, func() uint32 { return test.mods }, func() bool { unexpected(); return false }) {
				t.Fatalf("consumed message %#x for %+v", message, test)
			}
		}
	}
	if h.handle(wmChar, &kbdLLHookStruct{vkCode: vkV}, nil, nil) {
		t.Fatal("consumed an unrelated hook message")
	}
	if h.handle(wmKeyDown, nil, nil, nil) {
		t.Fatal("consumed a missing keyboard record")
	}
}

func TestWinVPanelHookSharesPressState(t *testing.T) {
	toggles := 0
	h := &winVHook{post: func() { toggles++ }}
	activeWinV.Store(h)
	t.Cleanup(func() { activeWinV.Store(nil) })
	key := kbdLLHookStruct{vkCode: vkV}
	win := func() uint32 { return panelSideWinL }
	mask := func() bool { return true }

	// The panel handled the first V. Only the repeat reaches both hooks.
	if trackPanelV(true, 0) || trackPanelV(true, panelModWin) || h.handle(wmKeyDown, &key, win, mask) {
		t.Fatal("took over a V that started as panel text")
	}
	if trackPanelV(false, 0) || h.press.Load() != winVIdle || toggles != 0 {
		t.Fatal("panel did not finish its text input")
	}
	if trackPanelV(true, panelModWin) || !h.handle(wmKeyDown, &key, win, mask) {
		t.Fatal("fresh Win+V did not reach the global hook")
	}
	if !trackPanelV(false, 0) || !h.handle(wmKeyUp, &key, win, mask) || toggles != 1 {
		t.Fatal("panel took the release from the global hook")
	}
}

func TestWinVMaskFailureForwardsWholePress(t *testing.T) {
	h := winVHook{post: func() { t.Fatal("toggled without masking the Start menu") }}
	key := kbdLLHookStruct{vkCode: vkV}
	attempts := 0
	win := func() uint32 { return panelSideWinR }
	mask := func() bool { attempts++; return false }
	for _, message := range []uintptr{wmKeyDown, wmKeyDown, wmKeyUp} {
		if h.handle(message, &key, win, mask) {
			t.Fatalf("consumed %#x after input injection failed", message)
		}
	}
	if attempts != 1 || h.press.Load() != winVIdle {
		t.Fatalf("mask attempts = %d, state = %d", attempts, h.press.Load())
	}
	if h := (winVHook{}); h.handle(wmKeyDown, &key, win, mask) {
		t.Fatal("consumed Win+V without a panel callback")
	}
}

func TestWinVTimeoutDetachesOnlyItsOwnThread(t *testing.T) {
	h := &winVHook{}
	activeWinV.Store(h)
	t.Cleanup(func() { activeWinV.Store(nil) })
	if err := h.waitReady(nil, 0); err == nil || activeWinV.Load() != nil {
		t.Fatal("startup timeout kept the hook active")
	}
	next := &winVHook{}
	activeWinV.Store(next)
	h.detach(0)
	if activeWinV.Load() != next {
		t.Fatal("late cleanup detached a newer hook")
	}
	next.detach(0)
	if activeWinV.Load() != nil {
		t.Fatal("shutdown timeout kept the hook active")
	}
}

func TestWinVHookLifecycle(t *testing.T) {
	if err := SetWinV(false, nil); err != nil {
		t.Fatalf("initial disable: %v", err)
	}
	t.Cleanup(func() {
		if err := SetWinV(false, nil); err != nil {
			t.Errorf("cleanup disable: %v", err)
		}
	})
	if err := SetWinV(true, func() {}); err != nil {
		t.Skipf("low-level keyboard hook unavailable in this session: %v", err)
	}
	if !WinVActive() {
		t.Fatal("hook reported inactive after install")
	}
	if err := SetWinV(true, func() {}); err != nil || !WinVActive() {
		t.Fatalf("idempotent enable: active=%t err=%v", WinVActive(), err)
	}
	if err := SetWinV(false, nil); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if WinVActive() {
		t.Fatal("hook still active after disable")
	}
	if err := SetWinV(false, nil); err != nil {
		t.Fatalf("idempotent disable: %v", err)
	}
}
