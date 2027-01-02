package windows

import "testing"

func TestPanelWheelTargetKeepsWheelOnItsExactSurface(t *testing.T) {
	for _, test := range []struct {
		name                string
		owner, capsule, hit uintptr
		mainActive          bool
		want                uintptr
	}{
		{"inactive main", 10, 20, 10, false, 10},
		{"inactive capsule", 10, 20, 20, false, 20},
		{"active main uses native delivery", 10, 20, 10, true, 0},
		{"capsule stays inactive beside active main", 10, 20, 20, true, 20},
		{"unrelated window", 10, 20, 30, false, 0},
		{"unbound capsule", 10, 0, 20, false, 0},
		{"no hit", 10, 20, 0, false, 0},
		{"no owner", 0, 20, 20, false, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := panelWheelTarget(test.owner, test.capsule, test.hit, test.mainActive); got != test.want {
				t.Errorf("target = %d, want %d", got, test.want)
			}
		})
	}
}

func TestPanelWheelParams(t *testing.T) {
	for _, delta := range []int16{-240, -120, -15, 1, 30, 120} {
		wp, lp := panelWheelParams(-1450, -23, uint32(uint16(delta))<<16|1, 12)
		if int16(wp>>16) != delta || uint16(wp) != 12 || int16(lp) != -1450 || int16(lp>>16) != -23 {
			t.Fatalf("delta %d: wp=%x lp=%x", delta, wp, lp)
		}
	}
}
