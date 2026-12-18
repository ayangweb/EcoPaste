package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func switchPanelToDark(t *testing.T, app interface {
	SetEnvironment(core.Environment)
}) {
	t.Helper()
	app.SetEnvironment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive, Dark: true})
}

func TestPanelShortcutHelpAdaptsTextColorsAfterThemeSwitch(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}}}
	app := startPanel(t, Model{History: history})
	switchPanelToDark(t, app)
	theme := core.DefaultTheme()

	app.Press("id:history-shortcuts")
	title := app.WaitFor("text:"+i18n.T(i18n.PanelShortcutsTitle), 2*time.Second)
	if title.TextStyle.Color != theme.Dark.Text {
		t.Fatalf("dark shortcut help title = %v, want %v", title.TextStyle.Color, theme.Dark.Text)
	}
}

func TestPanelGroupPopoverAdaptsColorsAfterThemeSwitch(t *testing.T) {
	app := startPanel(t, Model{History: &fakeHistory{}})
	switchPanelToDark(t, app)
	theme := core.DefaultTheme()

	app.Press("id:group-add")
	title := app.WaitFor("text:"+i18n.T(i18n.GroupNewTitle), 2*time.Second)
	if title.TextStyle.Color != theme.Dark.Text {
		t.Fatalf("dark group popover title = %v, want %v", title.TextStyle.Color, theme.Dark.Text)
	}
	input := app.WaitFor("id:group-name-input", 2*time.Second)
	if got, want := input.Style.Background, theme.Dark.Colors["field"]; got != want {
		t.Fatalf("dark group name input = %v, want %v", got, want)
	}
}

func TestPanelNoteEditorActionsAdaptColorsAfterThemeSwitch(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip", Note: "old note"}},
		preview: presentation.HistoryPreview{
			Enabled: true, Kind: "text", Title: "First clip", Text: "First clip",
		},
	}
	app := startPanel(t, Model{History: history})
	switchPanelToDark(t, app)
	theme := core.DefaultTheme()

	app.WaitFor("text:"+i18n.T(i18n.NoteDetailPrefix)+"old note", 2*time.Second)
	app.Press("text:" + i18n.T(i18n.NoteDetailPrefix) + "old note")
	app.Key("space")
	app.WaitFor("id:history-note", 2*time.Second)
	app.Press("id:history-note")
	app.WaitFor("id:note-editor-input", 2*time.Second)
	save := app.WaitFor("id:note-save", 2*time.Second)
	if save.Style.Background != ui.Alpha(theme.Dark.Accent, 0.12) {
		t.Fatalf("dark note save fill = %v, want 12%% dark accent", save.Style.Background)
	}
	label := app.Find("id:note-save >> text:" + i18n.T(i18n.CommonSave))
	if label.TextStyle.Color != theme.Dark.Accent {
		t.Fatalf("dark note save ink = %v, want %v", label.TextStyle.Color, theme.Dark.Accent)
	}
}
