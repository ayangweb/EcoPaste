package desktopui

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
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
}

func (f *fakeHistory) List(_ context.Context, query presentation.HistoryQuery) (presentation.HistoryPage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	items := f.items
	if query.Filter != "" {
		filtered := make([]presentation.HistoryItem, 0, len(items))
		for _, item := range items {
			if item.Kind == query.Filter {
				filtered = append(filtered, item)
			}
		}
		items = filtered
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

func (f *fakeHistory) Updates() <-chan struct{} { return nil }

type fakeSettings struct {
	values       presentation.SettingsValues
	applied      []string
	openDirCalls atomic.Int32
}

func (f *fakeSettings) Load() presentation.SettingsValues { return f.values }

func (f *fakeSettings) Apply(path string, _ any) error {
	f.applied = append(f.applied, path)
	return nil
}

func (f *fakeSettings) OpenDataDir() error {
	f.openDirCalls.Add(1)
	return nil
}

func TestShellShowsHistoryAndSettings(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}},
		preview: presentation.HistoryPreview{
			Enabled: true,
			Kind:    "text",
			Title:   "First clip",
			Text:    "Hello from preview",
		},
	}
	settings := &fakeSettings{values: presentation.SettingsValues{Theme: "system", Language: "en-US", Sort: "updatedAtDesc"}}
	model := Model{History: history, Settings: settings, Version: "2.0.0"}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return App{Model: model}.Render(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(960, 640))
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
	app.WaitFor("text:"+i18n.T(i18n.NoticeCopied), 2*time.Second)
	app.Press("id:history-copy-plain")
	app.WaitFor("text:"+i18n.T(i18n.NoticeCopied), 2*time.Second)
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
	app.Press("id:nav-settings")
	app.WaitFor("id:settings-tab-general", 2*time.Second)
	if !app.Exists("id:settings-tab-general") {
		t.Fatal("settings page did not open")
	}
	app.Press("id:settings-tab-data")
	app.WaitFor("id:settings-open-data-dir", 2*time.Second)
	app.Press("id:settings-open-data-dir")
	deadline = time.Now().Add(time.Second)
	for time.Now().Before(deadline) && settings.openDirCalls.Load() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if settings.openDirCalls.Load() != 1 {
		t.Fatalf("OpenDataDir calls = %d, want 1", settings.openDirCalls.Load())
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
	settings := &fakeSettings{values: presentation.SettingsValues{Theme: "system", Language: "en-US"}}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return App{Model: Model{History: history, Settings: settings}}.Render(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(960, 640))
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
	settings := &fakeSettings{values: presentation.SettingsValues{Theme: "system", Language: "en-US"}}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return App{Model: Model{History: history, Settings: settings}}.Render(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(960, 640))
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

func TestFocusLostCallbackOnlyAfterActive(t *testing.T) {
	lost := 0
	env := func(lifecycle core.Lifecycle) core.Environment {
		return core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: lifecycle}
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return App{Model: Model{
			ReadOnly:    true,
			OnFocusLost: func() { lost++ },
		}}.Render(cx)
	}, nsgotest.Environment(env(core.LifecycleActive)), nsgotest.Size(960, 640))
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
	app.SetEnvironment(env(core.LifecycleInactive))
	if lost != 2 {
		t.Fatalf("focus lost after reactivation = %d, want 2", lost)
	}
	app.SetEnvironment(env(core.LifecycleBackground))
	app.SetEnvironment(env(core.LifecycleInactive))
	if lost != 2 {
		t.Fatalf("inactive after background fired without focus: %d", lost)
	}
	app.SetEnvironment(env(core.LifecycleActive))
	app.SetEnvironment(env(core.LifecycleInactive))
	if lost != 3 {
		t.Fatalf("focus lost after background cycle = %d, want 3", lost)
	}
}

func TestReadOnlyShellShowsPlaceholder(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return App{Model: Model{ReadOnly: true}}.Render(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(960, 640))
	if app.Exists("id:history-clear") {
		t.Fatal("read-only shell exposed clear action")
	}
	app.Press("id:nav-settings")
	app.WaitFor("text:"+i18n.T(i18n.ShellPlaceholder), 2*time.Second)
	if !app.Exists("text:" + i18n.T(i18n.ShellPlaceholder)) {
		t.Fatal("read-only placeholder was not shown")
	}
}

func TestNavigationChannelRequestsPage(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "Clip"}},
	}
	navigate := make(chan string, 2)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return App{Model: Model{History: history, Navigate: navigate}}.Render(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(960, 640))
	app.WaitFor("role:option >> text:Clip", 2*time.Second)

	navigate <- PageSettings
	app.WaitFor("id:settings-tab-general", 2*time.Second)
	if !app.Exists("id:settings-tab-general") {
		t.Fatal("host navigation did not open settings")
	}

	navigate <- PageHistory
	app.WaitFor("role:option >> text:Clip", 2*time.Second)
	if !app.Exists("role:option >> text:Clip") {
		t.Fatal("host navigation did not return to history")
	}
}
