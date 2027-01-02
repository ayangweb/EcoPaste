//go:build windows

package windows

import "testing"

func TestPanelFocusWheelUsesOnlyItsBoundCapsule(t *testing.T) {
	const owner, capsule, unrelated = uintptr(10), uintptr(20), uintptr(30)
	p := &PanelFocus{hwnd: owner}
	panelSubclassesMu.Lock()
	before, existed := panelSubclasses[owner]
	panelSubclasses[owner] = &panelSubclass{binding: &panelWindowBinding{owner: owner, capsule: capsule}}
	panelSubclassesMu.Unlock()
	defer func() {
		panelSubclassesMu.Lock()
		if existed {
			panelSubclasses[owner] = before
		} else {
			delete(panelSubclasses, owner)
		}
		panelSubclassesMu.Unlock()
	}()
	if got := p.wheelTarget(capsule); got != capsule {
		t.Fatalf("bound capsule route = %d, want %d", got, capsule)
	}
	if got := p.wheelTarget(unrelated); got != 0 {
		t.Errorf("unrelated window route = %d", got)
	}
	p.realActive.Store(true)
	if got := p.wheelTarget(owner); got != 0 {
		t.Errorf("active main route = %d, want native delivery", got)
	}
	if got := p.wheelTarget(capsule); got != capsule {
		t.Errorf("capsule beside active main route = %d, want %d", got, capsule)
	}
	panelSubclassesMu.Lock()
	delete(panelSubclasses, owner)
	panelSubclassesMu.Unlock()
	if got := p.wheelTarget(capsule); got != 0 {
		t.Errorf("removed binding route = %d", got)
	}
}
