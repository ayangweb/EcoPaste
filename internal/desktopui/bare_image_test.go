package desktopui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

func assertNoIconBackdrop(t *testing.T, view *nsgotest.View) {
	t.Helper()
	if uint32(view.Style.Background)&0xff != 0 {
		t.Fatalf("icon background = %#08x, want transparent", uint32(view.Style.Background))
	}
	if view.Style.CornerRadius != 0 {
		t.Fatalf("icon corner radius = %v, want 0", view.Style.CornerRadius)
	}
	if view.Style.Clip {
		t.Fatal("icon is clipped to a rounded box")
	}
}
