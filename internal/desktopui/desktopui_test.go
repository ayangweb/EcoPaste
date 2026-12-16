package desktopui

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMain(m *testing.M) {
	i18n.SetLanguage("en-US")
	nsgotest.Main(m)
}

type fakeHistory struct {
	mu          sync.Mutex
	items       []presentation.HistoryItem
	preview     presentation.HistoryPreview
	previewedID string
	copiedID    string
	pastedID    string
	copyPlain   bool
	favoriteTog int
	pinnedTog   int
	deletedID   string
	clearCalls  int
	clearAll    bool
	queries     []presentation.HistoryQuery
	updates     chan struct{}
}

func (f *fakeHistory) List(_ context.Context, query presentation.HistoryQuery) (presentation.HistoryPage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queries = append(f.queries, query)
	items := make([]presentation.HistoryItem, 0, len(f.items))
	keyword := strings.ToLower(strings.TrimSpace(query.Keyword))
	for _, item := range f.items {
		if query.FavoriteOnly && !item.Favorite {
			continue
		}
		if query.Filter != "" && item.Kind != query.Filter {
			continue
		}
		if keyword != "" && !strings.Contains(strings.ToLower(item.Title), keyword) {
			continue
		}
		items = append(items, item)
	}
	return presentation.HistoryPage{Items: items, Total: int64(len(items))}, nil
}

func (f *fakeHistory) Preview(_ context.Context, id string) (presentation.HistoryPreview, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.previewedID = id
	return f.preview, nil
}

func (f *fakeHistory) Copy(_ context.Context, id string, plain bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.copiedID = id
	f.copyPlain = plain
	return nil
}

func (f *fakeHistory) Paste(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pastedID = id
	return nil
}

func (f *fakeHistory) ToggleFavorite(_ context.Context, id string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.favoriteTog++
	for i := range f.items {
		if f.items[i].ID == id {
			f.items[i].Favorite = !f.items[i].Favorite
			return f.items[i].Favorite, nil
		}
	}
	return false, nil
}

func (f *fakeHistory) TogglePinned(_ context.Context, id string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pinnedTog++
	for i := range f.items {
		if f.items[i].ID == id {
			f.items[i].Pinned = !f.items[i].Pinned
			return f.items[i].Pinned, nil
		}
	}
	return false, nil
}

func (f *fakeHistory) Delete(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deletedID = id
	kept := f.items[:0]
	for _, item := range f.items {
		if item.ID != id {
			kept = append(kept, item)
		}
	}
	f.items = kept
	return nil
}

func (f *fakeHistory) Clear(_ context.Context, all bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clearCalls++
	f.clearAll = all
	kept := f.items[:0]
	for _, item := range f.items {
		if !all && (item.Favorite || item.Pinned) {
			kept = append(kept, item)
		}
	}
	f.items = kept
	return nil
}

func (f *fakeHistory) Updates() <-chan struct{} { return f.updates }

type fakeSettings struct {
	values       presentation.SettingsValues
	applied      []string
	openDirCalls atomic.Int32
	applyFn      func(path string, value any)
	applyErr     error
}

func (f *fakeSettings) Load() presentation.SettingsValues { return f.values }

func (f *fakeSettings) Apply(path string, value any) error {
	f.applied = append(f.applied, path)
	if f.applyFn != nil {
		f.applyFn(path, value)
	}
	return f.applyErr
}

func (f *fakeSettings) OpenDataDir() error {
	f.openDirCalls.Add(1)
	return nil
}

func TestPanelShowsHistoryAndPreviewActions(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}},
		preview: presentation.HistoryPreview{
			Enabled: true,
			Kind:    "text",
			Title:   "First clip",
			Text:    "Hello from preview",
		},
	}
	settings := &fakeSettings{values: presentation.SettingsValues{Theme: "auto", Language: "en-US", Sort: "updatedAtDesc"}}
	model := Model{History: history, Settings: settings, Version: "2.0.0"}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(436, 576))
	app.WaitFor("text:First clip", 2*time.Second)
	if !app.Exists("text:First clip") {
		t.Fatal("history item was not rendered")
	}
	app.Press("text:First clip")
	app.WaitFor("text:Hello from preview", 2*time.Second)
	history.mu.Lock()
	previewed := history.previewedID
	history.mu.Unlock()
	if previewed != "one" {
		t.Fatalf("preview requested for %q, want one", previewed)
	}
	app.Press("id:history-copy")
	deadline := time.Now().Add(time.Second)
	var copied string
	var plain bool
	for time.Now().Before(deadline) {
		history.mu.Lock()
		copied, plain = history.copiedID, history.copyPlain
		history.mu.Unlock()
		if copied != "" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if copied != "one" || plain {
		t.Fatalf("copy = (%q, %v), want (one, false)", copied, plain)
	}
	app.WaitFor("text:"+i18n.T(i18n.NoticeCopied)+" >> nth=0", 2*time.Second)
	app.Press("id:history-copy-plain")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.copyPlain
	})
	app.WaitFor("text:"+i18n.T(i18n.NoticeCopied)+" >> nth=0", 2*time.Second)
	history.mu.Lock()
	plain = history.copyPlain
	history.mu.Unlock()
	if !plain {
		t.Fatal("plain copy was not requested")
	}
	app.Press("id:history-paste")
	deadline = time.Now().Add(time.Second)
	var pasted string
	for time.Now().Before(deadline) {
		history.mu.Lock()
		pasted = history.pastedID
		history.mu.Unlock()
		if pasted != "" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if pasted != "one" {
		t.Fatalf("pasted = %q, want one", pasted)
	}
	app.Press("id:history-favorite")
	app.WaitFor("text:"+i18n.T(i18n.MenuUnfavorite), 2*time.Second)
	app.Press("id:history-pin")
	app.WaitFor("text:"+i18n.T(i18n.MenuUnpin), 2*time.Second)
	history.mu.Lock()
	favoriteTog, pinnedTog := history.favoriteTog, history.pinnedTog
	history.mu.Unlock()
	if favoriteTog != 1 || pinnedTog != 1 {
		t.Fatalf("toggles = (%d, %d), want (1, 1)", favoriteTog, pinnedTog)
	}
	app.Press("id:history-preview-close")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Hello from preview") })
	if app.Exists("text:Hello from preview") {
		t.Fatal("preview did not close")
	}
}

func TestPanelCategoriesAndFilterMenu(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{
			{ID: "text", Kind: "text", Title: "Text clip", Favorite: true},
			{ID: "image", Kind: "image", Title: "Image clip"},
		},
	}
	model := Model{History: history}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(436, 576))
	app.WaitFor("text:Text clip", 2*time.Second)
	app.Press("id:capsule-favorite")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Image clip") })
	if app.Exists("text:Image clip") {
		t.Fatal("favorite capsule kept a non-favorite item")
	}
	history.mu.Lock()
	lastQuery := history.queries[len(history.queries)-1]
	history.mu.Unlock()
	if !lastQuery.FavoriteOnly {
		t.Fatalf("favorite capsule query = %+v, want FavoriteOnly", lastQuery)
	}
	app.Press("id:capsule-all")
	app.WaitFor("text:Image clip", 2*time.Second)
	app.Press("id:history-filter")
	app.WaitFor("id:filter-image", 2*time.Second)
	app.Press("id:filter-image")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Text clip") })
	if app.Exists("text:Text clip") {
		t.Fatal("image filter kept a text item")
	}
	if !app.Exists("text:Image clip") {
		t.Fatal("image filter dropped the image item")
	}
}

func TestSettingsWindowTabsAndActions(t *testing.T) {
	settings := &fakeSettings{values: presentation.SettingsValues{Theme: "auto", Language: "en-US", Sort: "updatedAtDesc"}}
	model := Model{Settings: settings, Version: "2.0.0"}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))
	for _, tab := range []string{"general", "appearance", "clipboard", "interaction", "data", "about"} {
		if !app.Exists("id:settings-tab-" + tab) {
			t.Fatalf("settings tab %q is missing", tab)
		}
	}
	app.Press("id:settings-tab-data")
	app.WaitFor("id:settings-open-data-dir", 2*time.Second)
	app.Press("id:settings-open-data-dir")
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) && settings.openDirCalls.Load() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if settings.openDirCalls.Load() != 1 {
		t.Fatalf("OpenDataDir calls = %d, want 1", settings.openDirCalls.Load())
	}
	app.Press("id:settings-tab-about")
	app.WaitFor("text:2.0.0", 2*time.Second)
	if !app.Exists("text:2.0.0") {
		t.Fatal("about tab did not show the version")
	}
}

func TestSettingsSelectsRenderStoredValues(t *testing.T) {
	defaults := settings.Default()
	settingsModel := &fakeSettings{values: presentation.SettingsValues{
		Theme:          string(defaults.Appearance.Theme),
		Language:       string(defaults.Appearance.Language),
		Density:        string(defaults.Clipboard.Display.Density),
		WindowPosition: string(defaults.Clipboard.Window.Position),
		Sort:           string(defaults.Clipboard.Content.Sort),
		AutoPaste:      string(defaults.Clipboard.Content.AutoPaste),
		SecretHandling: string(defaults.Clipboard.Sensitive.Handling),
	}}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(Model{Settings: settingsModel, Version: "2.0.0"})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))
	for _, key := range []i18n.Key{i18n.SettingsThemeAuto, i18n.SettingsLanguageAuto} {
		label := i18n.T(key)
		app.WaitFor("text:"+label+" >> nth=0", 2*time.Second)
		if !app.Exists("text:" + label) {
			t.Fatalf("general tab does not show the stored %q value", label)
		}
	}
	app.Press("id:settings-tab-appearance")
	for _, key := range []i18n.Key{i18n.SettingsDensityStandard, i18n.SettingsPositionFollow} {
		label := i18n.T(key)
		app.WaitFor("text:"+label+" >> nth=0", 2*time.Second)
		if !app.Exists("text:" + label) {
			t.Fatalf("appearance tab does not show the stored %q value", label)
		}
	}
}

func TestSettingsSelectAppliesAndShowsNewValue(t *testing.T) {
	settingsModel := &fakeSettings{values: presentation.SettingsValues{Theme: "auto", Language: "auto"}}
	settingsModel.applyFn = func(path string, value any) {
		theme, ok := value.(string)
		if !ok {
			return
		}
		switch path {
		case "appearance.theme":
			settingsModel.values.Theme = theme
		case "appearance.language":
			settingsModel.values.Language = theme
		}
	}
	var app *nsgotest.App
	model := Model{Settings: settingsModel, Version: "2.0.0"}
	model.Post = func(fn func()) { app.Post(fn) }
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))
	app.Press("id:settings-appearance-theme")
	app.WaitFor("id:settings-appearance-theme-1", 2*time.Second)
	app.Press("id:settings-appearance-theme-1")
	label := i18n.T(i18n.SettingsThemeLight)
	field := "id:settings-appearance-theme >> text:" + label
	app.WaitFor(field, 2*time.Second)
	if !app.Exists(field) {
		t.Fatalf("theme select did not show the applied value %q; texts: %v", label, app.Texts())
	}
	if app.Exists("text:" + label + " >> nth=1") {
		t.Fatalf("popup option remained after selection; texts: %v", app.Texts())
	}
	settingsModel.applied = append(settingsModel.applied, "")
	if got := settingsModel.values.Theme; got != "light" {
		t.Fatalf("stored theme = %q, want light", got)
	}
}

func TestSettingsSelectRollsBackOnApplyFailure(t *testing.T) {
	settingsModel := &fakeSettings{
		values:   presentation.SettingsValues{Theme: "auto", Language: "auto"},
		applyErr: errors.New("write failed"),
	}
	var app *nsgotest.App
	model := Model{Settings: settingsModel, Version: "2.0.0"}
	model.Post = func(fn func()) { app.Post(fn) }
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))
	app.Press("id:settings-appearance-theme")
	app.WaitFor("id:settings-appearance-theme-1", 2*time.Second)
	app.Press("id:settings-appearance-theme-1")
	app.WaitFor("text:"+i18n.T(i18n.NoticeSettingsFailed)+" >> nth=0", 2*time.Second)
	label := i18n.T(i18n.SettingsThemeAuto)
	field := "id:settings-appearance-theme >> text:" + label
	app.WaitFor(field, 2*time.Second)
	if !app.Exists(field) {
		t.Fatalf("failed apply did not restore %q; texts: %v", label, app.Texts())
	}
}

func TestPanelRefreshesRowsFromUpdates(t *testing.T) {
	history := &fakeHistory{
		items:   []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}},
		updates: make(chan struct{}, 1),
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{History: history})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(436, 576))
	app.WaitFor("text:First clip", 2*time.Second)
	history.mu.Lock()
	history.items = append([]presentation.HistoryItem{{ID: "two", Kind: "text", Title: "Second clip"}}, history.items...)
	history.mu.Unlock()
	history.updates <- struct{}{}
	app.WaitFor("text:Second clip", 2*time.Second)
	if !app.Exists("text:First clip") {
		t.Fatal("refresh dropped the earlier item")
	}
	app.WaitFor("text:"+labelCount(2), 2*time.Second)
}

func TestPanelOpenSettingsCallback(t *testing.T) {
	opened := make(chan struct{}, 1)
	model := Model{
		History:      &fakeHistory{},
		OpenSettings: func() { opened <- struct{}{} },
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(436, 576))
	app.Press("id:history-open-settings")
	select {
	case <-opened:
	case <-time.After(time.Second):
		t.Fatal("open settings callback was not called")
	}
}

func TestHistoryDeleteConfirmation(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "two", Kind: "text", Title: "Second clip", CanDelete: true, DeleteConfirm: true}},
		preview: presentation.HistoryPreview{
			Enabled: true,
			Kind:    "text",
			Title:   "Second clip",
			Text:    "Delete me",
		},
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{History: history})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(436, 576))
	app.WaitFor("text:Second clip", 2*time.Second)
	app.Press("text:Second clip")
	app.WaitFor("text:Delete me", 2*time.Second)
	app.Press("id:history-delete")
	app.WaitFor("id:delete-confirm", 2*time.Second)
	history.mu.Lock()
	deleted := history.deletedID
	history.mu.Unlock()
	if deleted != "" {
		t.Fatalf("delete ran before confirmation: %q", deleted)
	}
	app.Press("id:delete-confirm-action")
	app.WaitFor("text:"+i18n.T(i18n.PanelEmptyDetail), 2*time.Second)
	history.mu.Lock()
	deleted = history.deletedID
	history.mu.Unlock()
	if deleted != "two" {
		t.Fatalf("deleted = %q, want two", deleted)
	}
}

func TestHistoryClearConfirmation(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{
			{ID: "keep", Kind: "text", Title: "Keep me", Favorite: true},
			{ID: "drop", Kind: "text", Title: "Drop me"},
		},
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{History: history})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(436, 576))
	app.WaitFor("text:Drop me", 2*time.Second)
	app.Press("id:history-clear")
	app.WaitFor("id:clear-confirm", 2*time.Second)
	history.mu.Lock()
	calls := history.clearCalls
	history.mu.Unlock()
	if calls != 0 {
		t.Fatalf("clear ran before confirmation: %d", calls)
	}
	app.Press("id:clear-protected")
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		history.mu.Lock()
		calls = history.clearCalls
		history.mu.Unlock()
		if calls == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	history.mu.Lock()
	calls, all := history.clearCalls, history.clearAll
	history.mu.Unlock()
	if calls != 1 || all {
		t.Fatalf("clear protected = (calls %d, all %v), want (1, false)", calls, all)
	}
	app.WaitFor("text:Keep me", 2*time.Second)
	if app.Exists("text:Drop me") {
		t.Fatal("unprotected item remained after clear")
	}
	app.Press("id:history-clear")
	app.WaitFor("id:clear-confirm", 2*time.Second)
	app.Press("id:clear-all")
	app.WaitFor("text:"+i18n.T(i18n.PanelEmptyDetail), 2*time.Second)
	history.mu.Lock()
	calls, all = history.clearCalls, history.clearAll
	remaining := len(history.items)
	history.mu.Unlock()
	if calls != 2 || !all || remaining != 0 {
		t.Fatalf("clear all = (calls %d, all %v, remaining %d), want (2, true, 0)", calls, all, remaining)
	}
}

func TestPanelFocusLostRespectsPin(t *testing.T) {
	lost := 0
	env := func(lifecycle core.Lifecycle) core.Environment {
		return core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: lifecycle}
	}
	var pinned *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		pinned = core.NewSignal(cx, false)
		return ClipboardPanel(Model{
			History:     &fakeHistory{},
			ReadOnly:    true,
			Pinned:      pinned,
			OnFocusLost: func() { lost++ },
		})(cx)
	}, nsgotest.Environment(env(core.LifecycleActive)), nsgotest.Size(436, 576))
	if lost != 0 {
		t.Fatalf("focus lost ran on mount: %d", lost)
	}
	app.SetEnvironment(env(core.LifecycleInactive))
	if lost != 1 {
		t.Fatalf("focus lost after active = %d, want 1", lost)
	}
	app.SetEnvironment(env(core.LifecycleInactive))
	if lost != 1 {
		t.Fatalf("repeated inactive fired again: %d", lost)
	}
	app.SetEnvironment(env(core.LifecycleActive))
	pinned.Set(true)
	app.SetEnvironment(env(core.LifecycleInactive))
	if lost != 1 {
		t.Fatalf("pinned panel still fired focus lost: %d", lost)
	}
	pinned.Set(false)
	app.SetEnvironment(env(core.LifecycleActive))
	app.SetEnvironment(env(core.LifecycleInactive))
	if lost != 2 {
		t.Fatalf("focus lost after unpin = %d, want 2", lost)
	}
}

func TestReadOnlyPanelHidesWriteActions(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{ReadOnly: true})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(436, 576))
	if app.Exists("id:history-clear") {
		t.Fatal("read-only panel exposed clear action")
	}
	if app.Exists("id:history-pin-window") {
		t.Fatal("read-only panel exposed pin window action")
	}
	settings := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(Model{ReadOnly: true})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 700))
	settings.WaitFor("text:"+i18n.T(i18n.ShellReadOnlyNote), 2*time.Second)
}
