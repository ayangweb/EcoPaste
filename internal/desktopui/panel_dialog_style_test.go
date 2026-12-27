package desktopui

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func TestPanelAlertCancelUsesSecondaryVariant(t *testing.T) {
	called := false
	action := panelAlertCancel("dialog-cancel", func() { called = true })
	if action.Variant != ui.ButtonSecondary {
		t.Fatalf("cancel variant = %v, want ButtonSecondary", action.Variant)
	}
	if action.Role != core.AlertCancel {
		t.Fatalf("cancel role = %v, want AlertCancel", action.Role)
	}
	if action.TestID != "dialog-cancel" {
		t.Fatalf("cancel test id = %q", action.TestID)
	}
	if got := action.TextFunc(); got != i18n.T(i18n.CommonCancel) {
		t.Fatalf("cancel label = %q, want %q", got, i18n.T(i18n.CommonCancel))
	}
	action.OnPress()
	if !called {
		t.Fatal("cancel action did not run its handler")
	}
}
