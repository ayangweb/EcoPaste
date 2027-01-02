package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func waitCollection(t *testing.T, app *nsgotest.App, history *fakeHistory, group string, favorite bool) {
	t.Helper()
	waitHistory(t, app, history, func(h *fakeHistory) bool {
		if len(h.queries) == 0 {
			return false
		}
		query := h.queries[len(h.queries)-1]
		return query.GroupID == group && query.FavoriteOnly == favorite
	})
}

func requireCollection(t *testing.T, app *nsgotest.App, history *fakeHistory, group string, favorite bool) {
	t.Helper()
	app.Settle()
	history.mu.Lock()
	defer history.mu.Unlock()
	query := history.queries[len(history.queries)-1]
	if query.GroupID != group || query.FavoriteOnly != favorite {
		t.Fatalf("collection = %q/%v, want %q/%v", query.GroupID, query.FavoriteOnly, group, favorite)
	}
}

func TestPanelCollectionArrowKeysCycleAllCollections(t *testing.T) {
	for _, os := range []core.OS{core.OSWindows, core.OSLinux} {
		t.Run(string(os), func(t *testing.T) {
			history := &fakeHistory{
				items:  alignmentItems(),
				groups: []presentation.GroupOption{{ID: "work", Name: "Work"}, {ID: "home", Name: "Home"}},
			}
			env := panelTestEnv(core.LifecycleActive)
			env.OS = os
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return ClipboardPanel(Model{History: history})(cx) }, nsgotest.Environment(env), nsgotest.Size(420, 612))
			app.WaitUntil(2*time.Second, func() bool { return app.Animated("id:panel-root").Opacity == 1 })
			app.WaitFor("id:capsule-group-work", time.Second)
			app.Focus("id:history-list")
			app.Key("right")
			waitCollection(t, app, history, "", true)
			for _, tc := range []struct {
				key, group string
				favorite   bool
			}{
				{"right", "work", false}, {"right", "home", false}, {"right", "", false},
				{"left", "home", false}, {"left", "work", false}, {"left", "", true}, {"left", "", false},
			} {
				// Empty collections still have a keyboard route via panel controls.
				app.Focus("id:history-clear")
				app.Key(tc.key)
				waitCollection(t, app, history, tc.group, tc.favorite)
			}
		})
	}
}

func TestPanelCollectionArrowsYieldToSearchAndComposition(t *testing.T) {
	history := &fakeHistory{items: alignmentItems()}
	app := startPanel(t, Model{History: history})
	waitForSearchFocus(t, app, "panel open")
	app.Key("left")
	requireCollection(t, app, history, "", false)
	app.Key("right")
	requireCollection(t, app, history, "", false)
	app.Type("id:history-search", "clip")
	app.Select("id:history-search", 4, 4)
	app.Key("left")
	app.Key("right")
	// The headless input model does not emulate arrow caret movement. Keep
	// the field focused and leave collection state untouched; native caret
	// movement is part of the target-platform keyboard acceptance.
	if search := app.Find("id:history-search"); !search.Focused || search.Text != "clip" {
		t.Fatalf("arrows changed the search field: focused=%v text=%q", search.Focused, search.Text)
	}
	requireCollection(t, app, history, "", false)
	app.Clear("id:history-search")
	app.Compose("id:history-search", "中")
	app.Key("left")
	app.Key("right")
	requireCollection(t, app, history, "", false)
	app.Compose("id:history-search", "")
	// The same keys must still work after leaving the text field.
	app.Focus("id:history-list")
	app.Key("right")
	waitCollection(t, app, history, "", true)
}

func TestPanelCollectionArrowsRespectIndependentLiveSwitches(t *testing.T) {
	history := &fakeHistory{items: alignmentItems(), updates: make(chan struct{}, 1)}
	app := startPanel(t, Model{History: history})
	updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) { s.Window.NextCollection.Enabled = false })
	app.Focus("id:history-list")
	app.Key("right")
	requireCollection(t, app, history, "", false)
	app.Key("left")
	waitCollection(t, app, history, "", true)
	updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) { s.Window.PreviousCollection.Enabled = false })
	app.Focus("id:history-list")
	app.Key("left")
	requireCollection(t, app, history, "", true)
	app.Key("right")
	waitCollection(t, app, history, "", false)
	app.Key("mod+k")
	app.WaitFor("text:"+i18n.T(i18n.SettingsShortcutNextCollection), time.Second)
	if app.Exists("text:" + i18n.T(i18n.SettingsShortcutPreviousCollection)) {
		t.Fatal("disabled collection binding remained in shortcut help")
	}
}

func TestPanelCollectionArrowsStayLocalToPreviewAndDialogs(t *testing.T) {
	history := &fakeHistory{items: alignmentItems(), preview: alignmentPreview()}
	app := startPanel(t, Model{History: history})
	app.Key("space")
	app.WaitFor("id:history-preview-text", time.Second)
	app.SelectTextRange("id:history-preview-text-area", "id:history-preview-text", 0, "id:history-preview-text", 5)
	app.Key("left")
	app.Key("right")
	requireCollection(t, app, history, "", false)
	if !app.Exists("id:history-preview") {
		t.Fatal("collection arrow dismissed preview")
	}
	app.Focus("id:history-list")
	app.Key("right")
	requireCollection(t, app, history, "", false)
	app.Key("escape")
	app.WaitForGone("id:history-preview", time.Second)
	for _, tc := range []struct{ key, input, cancel string }{
		{"mod+n", "group-name-input", ""},
		{"mod+m", "note-editor-input", "note-cancel"},
		{"mod+e", "edit-editor-input", "edit-cancel"},
	} {
		app.Key(tc.key)
		app.WaitFor("id:"+tc.input, time.Second)
		app.Type("id:"+tc.input, "draft")
		app.Key("left")
		app.Key("right")
		requireCollection(t, app, history, "", false)
		if tc.cancel == "" {
			app.Key("escape")
		} else {
			app.Press("id:" + tc.cancel)
		}
		app.WaitForGone("id:"+tc.input, time.Second)
	}
}
