package desktopui

import (
	"context"
	"sync"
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
	copyPlain   bool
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

func (f *fakeHistory) Updates() <-chan struct{} { return nil }

type fakeSettings struct {
	values  presentation.SettingsValues
	applied []string
}

func (f *fakeSettings) Load() presentation.SettingsValues { return f.values }

func (f *fakeSettings) Apply(path string, _ any) error {
	f.applied = append(f.applied, path)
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
	app.Press("id:nav-settings")
	app.WaitFor("id:settings-tab-general", 2*time.Second)
	if !app.Exists("id:settings-tab-general") {
		t.Fatal("settings page did not open")
	}
}

func TestReadOnlyShellShowsPlaceholder(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return App{Model: Model{ReadOnly: true}}.Render(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(960, 640))
	app.Press("id:nav-settings")
	app.WaitFor("text:"+i18n.T(i18n.ShellPlaceholder), 2*time.Second)
	if !app.Exists("text:" + i18n.T(i18n.ShellPlaceholder)) {
		t.Fatal("read-only placeholder was not shown")
	}
}
