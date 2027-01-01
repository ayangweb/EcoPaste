package desktopui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func panelTestEnv(lifecycle core.Lifecycle) core.Environment {
	return core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: lifecycle, Locale: "en-US"}
}

// panelTestSettingsShortcuts aligns default shortcuts with the Windows
// keyboard platform simulated by panelTestEnv, so Control bindings work on any
// host running the shared desktop tests.
func panelTestSettingsShortcuts() settings.Shortcuts {
	shortcuts := settings.Default().Shortcuts
	if shortcut.PrimaryModifier() == "Control" {
		return shortcuts
	}
	window := &shortcuts.Window
	for _, binding := range []*settings.ShortcutBinding{
		&window.Paste, &window.PasteNth, &window.Preview, &window.Copy, &window.CopyPlain,
		&window.Edit, &window.Open, &window.Favorite, &window.Pin, &window.Note, &window.MoveToGroup, &window.Delete,
		&window.Search, &window.PinWindow, &window.NewGroup, &window.ShortcutHelp, &window.Close,
	} {
		binding.Keys = strings.Replace(binding.Keys, "Command+", "Control+", 1)
	}
	return shortcuts
}

func panelTestShortcuts() presentation.PanelShortcuts {
	return presentation.PanelShortcutsFromSettings(panelTestSettingsShortcuts())
}

func startPanel(t *testing.T, model Model) *nsgotest.App {
	t.Helper()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(model)(cx)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(420, 612))
	// The first history page lands asynchronously and starts the reveal fade.
	// A pointer step taken while the root is still fully transparent hit-tests
	// nothing, so wait for the panel to finish fading in before interacting.
	app.WaitUntil(2*time.Second, func() bool { return app.Animated("id:panel-root").Opacity == 1 })
	return app
}

func TestPanelShortcutHelpPopover(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{
			{ID: "one", Kind: "text", Title: "First clip"},
			{ID: "two", Kind: "text", Title: "Second clip"},
		},
	}
	hidden := 0
	model := Model{History: history, OnHide: func() { hidden++ }}
	app := startPanel(t, model)
	app.WaitFor("text:First clip", 2*time.Second)
	app.Press("id:history-shortcuts")
	app.WaitFor("text:"+i18n.T(i18n.PanelShortcutsTitle)+" >> nth=0", 2*time.Second)
	app.WaitFor("text:"+i18n.T(i18n.PanelShortcutPasteNth)+" >> nth=0", 2*time.Second)
	app.WaitFor("text:Ctrl+1–0", 2*time.Second)
	app.Key("escape")
	app.WaitUntil(2*time.Second, func() bool {
		return !app.Exists("text:" + i18n.T(i18n.PanelShortcutPasteNth))
	})
	if hidden != 0 {
		t.Fatalf("escape closed the panel instead of only the shortcut sheet: %d", hidden)
	}
	app.Key("mod+k")
	app.WaitFor("text:"+i18n.T(i18n.PanelShortcutPasteNth)+" >> nth=0", 2*time.Second)
	app.Key("mod+k")
	app.WaitUntil(2*time.Second, func() bool {
		return !app.Exists("text:" + i18n.T(i18n.PanelShortcutPasteNth))
	})
}

func TestPanelKeyboardNavigationAndPaste(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{
			{ID: "one", Kind: "text", Title: "First clip"},
			{ID: "two", Kind: "text", Title: "Second clip"},
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	app.Key("down")
	app.Key("down")
	if app.Exists("id:history-preview") {
		t.Fatal("keyboard navigation opened the preview overlay")
	}
	app.Key("enter")
	waitForPaste(t, app, history, "two")
}

func TestPanelPasteFailureShowsTitleAndReason(t *testing.T) {
	history := &fakeHistory{
		items:    []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "Only clip"}},
		pasteErr: errors.New("input desktop unavailable"),
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Only clip", 2*time.Second)
	app.Key("enter")
	toast := app.WaitFor("id:panel-notice", 2*time.Second)
	want := i18n.T(i18n.NoticePasteFailed) + ". input desktop unavailable"
	if toast.Props.Role != core.RoleAlert || toast.Props.Label != want {
		t.Fatalf("paste failure toast = role %q label %q, want %q", toast.Props.Role, toast.Props.Label, want)
	}
}

func TestPanelPreviewFailureClosesPreviewAndShowsReason(t *testing.T) {
	history := &fakeHistory{
		items:      []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "Broken preview"}},
		previewErr: errors.New("preview unreadable"),
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Broken preview", 2*time.Second)
	app.Key("space")
	toast := app.WaitFor("id:panel-notice", 2*time.Second)
	want := i18n.T(i18n.NoticePreviewFailed) + ". preview unreadable"
	if toast.Props.Role != core.RoleAlert || toast.Props.Label != want {
		t.Fatalf("preview failure toast = role %q label %q, want %q", toast.Props.Role, toast.Props.Label, want)
	}
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:history-preview") })
	if app.Exists("id:history-preview") {
		t.Fatal("preview stayed open after a failed load")
	}
	app.WaitUntil(2*time.Second, func() bool { return app.Find("id:history-search").Focused })
	if !app.Find("id:history-search").Focused {
		t.Fatal("closing a failed preview did not restore search focus")
	}
}

func TestPanelNumberShortcutPastesNthRow(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{
			{ID: "one", Kind: "text", Title: "First clip"},
			{ID: "two", Kind: "text", Title: "Second clip"},
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Second clip", 2*time.Second)
	app.Key("mod+2")
	waitForPaste(t, app, history, "two")
}

func TestPanelShortcutFlagsAndWindowPin(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}},
	}
	var pinned *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		pinned = core.NewSignal(cx, false)
		return ClipboardPanel(Model{History: history, Pinned: pinned})(cx)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(420, 612))
	app.WaitFor("text:First clip", 2*time.Second)
	app.Key("down")
	app.Key("mod+d")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.favoriteTog == 1
	})
	app.Key("mod+t")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.pinnedTog == 1
	})
	app.Key("mod+p")
	app.WaitUntil(2*time.Second, func() bool { return pinned.Get() })
	if !pinned.Get() {
		t.Fatal("mod+p did not pin the panel window")
	}
}

func TestPanelSearchAutofocusAndEscape(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{
			{ID: "one", Kind: "text", Title: "First clip"},
			{ID: "two", Kind: "text", Title: "Second clip"},
		},
		preview: presentation.HistoryPreview{Enabled: true, Kind: "text", Title: "First clip", Text: "Preview body"},
	}
	hidden := 0
	app := startPanel(t, Model{History: history, OnHide: func() { hidden++ }})
	app.WaitFor("text:First clip", 2*time.Second)
	app.Type("id:history-search", "Second")
	app.WaitFor("text:Second clip", 2*time.Second)
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:First clip") })
	app.Key("escape")
	app.WaitUntil(2*time.Second, func() bool { return hidden == 1 })
	if hidden != 1 {
		t.Fatalf("escape hid panel %d times, want 1", hidden)
	}
}

func TestPanelCopyShortcutFromList(t *testing.T) {
	history := &fakeHistory{
		items:   []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}},
		preview: presentation.HistoryPreview{Enabled: true, Kind: "text", Title: "First clip", Text: "Preview body"},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	app.Focus("id:history-list")
	app.Key("down")
	app.Key("space")
	app.WaitFor("text:Preview body", 2*time.Second)
	app.Key("mod+c")
	waitForCopy(t, app, history, "one", nil)
}

func TestPanelEscapeClosesPreviewBeforeHiding(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}},
		preview: presentation.HistoryPreview{
			Enabled: true,
			Kind:    "text",
			Title:   "First clip",
			Text:    "Preview body",
		},
	}
	hidden := 0
	app := startPanel(t, Model{History: history, OnHide: func() { hidden++ }})
	app.WaitFor("text:First clip", 2*time.Second)
	app.Press("text:First clip")
	if app.Exists("text:Preview body") {
		t.Fatal("single click opened the preview")
	}
	app.Key("space")
	app.WaitFor("text:Preview body", 2*time.Second)
	app.Key("escape")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Preview body") })
	if hidden != 0 {
		t.Fatalf("escape hid panel while preview was open: %d", hidden)
	}
	app.Key("escape")
	app.WaitUntil(2*time.Second, func() bool { return hidden == 1 })
	if hidden != 1 {
		t.Fatalf("second escape hid panel %d times, want 1", hidden)
	}
}

func TestPanelSpaceTogglesPreviewAfterRowClick(t *testing.T) {
	history := &fakeHistory{
		items:   []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}},
		preview: presentation.HistoryPreview{Enabled: true, Kind: "text", Title: "First clip", Text: "Preview body"},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	app.Press("text:First clip")
	app.WaitUntil(2*time.Second, func() bool { return !app.Find("id:history-search").Focused })
	app.Key("space")
	app.WaitFor("text:Preview body", 2*time.Second)
	app.Key("space")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Preview body") })
	app.Key("space")
	app.WaitFor("text:Preview body", 2*time.Second)
}

func TestPanelClosingPreviewRestoresSearchFocus(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}},
		preview: presentation.HistoryPreview{
			Enabled: true,
			Kind:    "text",
			Title:   "First clip",
			Text:    "Preview body",
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	if search := app.WaitFor("id:history-search", 2*time.Second); !search.Focused {
		t.Fatal("search was not focused when the panel opened")
	}
	app.Key("space")
	app.WaitFor("text:Preview body", 2*time.Second)
	app.Key("space")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Preview body") })
	app.WaitUntil(2*time.Second, func() bool { return app.Find("id:history-search").Focused })
	if !app.Find("id:history-search").Focused {
		t.Fatal("closing preview with Space did not restore search focus")
	}
	app.Key("space")
	app.WaitFor("text:Preview body", 2*time.Second)
	app.Key("escape")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Preview body") })
	app.WaitUntil(2*time.Second, func() bool { return app.Find("id:history-search").Focused })
	if !app.Find("id:history-search").Focused {
		t.Fatal("closing preview with Escape did not restore search focus")
	}
}
