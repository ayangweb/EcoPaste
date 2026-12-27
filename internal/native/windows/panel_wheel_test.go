package windows

import "testing"

func TestPanelWheelParams(t *testing.T) {
	for _, delta := range []int16{-240, -120, -15, 1, 30, 120} {
		wp, lp := panelWheelParams(-1450, -23, uint32(uint16(delta))<<16|1, 12)
		if int16(wp>>16) != delta || uint16(wp) != 12 || int16(lp) != -1450 || int16(lp>>16) != -23 {
			t.Fatalf("delta %d: wp=%x lp=%x", delta, wp, lp)
		}
	}
}
