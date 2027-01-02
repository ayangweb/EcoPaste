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
	mu              sync.Mutex
	items           []presentation.HistoryItem
	groups          []presentation.GroupOption
	preview         presentation.HistoryPreview
	previewedID     string
	previewErr      error
	openedID        string
	revealedID      string
	savedImageID    string
	openErr         error
	revealErr       error
	saveImageErr    error
	savedNoteID     string
	savedNote       string
	saveNoteErr     error
	editContent     presentation.EditContent
	editContentErr  error
	editedID        string
	editedText      string
	saveEditErr     error
	copiedID        string
	copiedText      string
	dragFiles       map[string][]string
	dragCalls       []string
	dragErr         error
	pastedID        string
	pasteErr        error
	copyCalls       int
	copyTextCall    int
	pasteCalls      int
	copyPlain       bool
	copyTextErr     error
	favoriteTog     int
	pinnedTog       int
	deletedID       string
	clearCalls      int
	clearAll        bool
	createdGroup    presentation.GroupOption
	renamedID       string
	renamedName     string
	deletedGroup    string
	movedItemID     string
	movedGroupID    string
	queries         []presentation.HistoryQuery
	groupCalls      int
	updates         chan struct{}
	panelOptions    presentation.HistoryPanelOptions
	openBehavior    presentation.HistoryOpenBehavior
	openSet         bool
	pastedPlainID   string
	pastePlainCalls int
}

func (f *fakeHistory) List(ctx context.Context, query presentation.HistoryQuery) (presentation.HistoryPage, error) {
	if err := ctx.Err(); err != nil {
		return presentation.HistoryPage{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queries = append(f.queries, query)
	items := make([]presentation.HistoryItem, 0, len(f.items))
	keyword := strings.ToLower(strings.TrimSpace(query.Keyword))
	for _, item := range f.items {
		if query.FavoriteOnly && !item.Favorite {
			continue
		}
		if query.GroupID != "" && item.GroupID != query.GroupID {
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
	total := len(items)
	start := max(query.Offset, 0)
	if start > total {
		start = total
	}
	end := total
	if query.Limit > 0 {
		end = min(total, start+query.Limit)
	}
	return presentation.HistoryPage{Items: items[start:end], Total: int64(total), HasMore: end < total}, nil
}

func (f *fakeHistory) Preview(ctx context.Context, id string) (presentation.HistoryPreview, error) {
	if err := ctx.Err(); err != nil {
		return presentation.HistoryPreview{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.previewedID = id
	return f.preview, f.previewErr
}

func (f *fakeHistory) Copy(_ context.Context, id string, plain bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.copiedID = id
	f.copyCalls++
	f.copyPlain = plain
	return nil
}

func (f *fakeHistory) CopyText(_ context.Context, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.copiedText = text
	f.copyTextCall++
	return f.copyTextErr
}

func (f *fakeHistory) DragFiles(_ context.Context, id string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dragCalls = append(f.dragCalls, id)
	if f.dragErr != nil {
		return nil, f.dragErr
	}
	return append([]string(nil), f.dragFiles[id]...), nil
}

func (f *fakeHistory) Paste(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pastedID = id
	f.pasteCalls++
	return f.pasteErr
}

func (f *fakeHistory) PastePlain(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pastedPlainID = id
	f.pastePlainCalls++
	return f.pasteErr
}

func (f *fakeHistory) Open(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.openedID = id
	return f.openErr
}

func (f *fakeHistory) Reveal(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.revealedID = id
	return f.revealErr
}

func (f *fakeHistory) SaveImage(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.savedImageID = id
	return f.saveImageErr
}

func (f *fakeHistory) EditContent(_ context.Context, id string) (presentation.EditContent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.editContentErr != nil {
		return presentation.EditContent{}, f.editContentErr
	}
	if f.editContent.ID != "" {
		return f.editContent, nil
	}
	for i := range f.items {
		if f.items[i].ID == id {
			return presentation.EditContent{ID: id, Text: f.items[i].Title}, nil
		}
	}
	return presentation.EditContent{}, nil
}

func (f *fakeHistory) SaveEdit(_ context.Context, id, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.saveEditErr != nil {
		return f.saveEditErr
	}
	f.editedID = id
	f.editedText = text
	for i := range f.items {
		if f.items[i].ID == id {
			f.items[i].Title = text
			break
		}
	}
	return nil
}

func (f *fakeHistory) SaveNote(_ context.Context, id, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.saveNoteErr != nil {
		return f.saveNoteErr
	}
	f.savedNoteID = id
	f.savedNote = strings.TrimSpace(text)
	for i := range f.items {
		if f.items[i].ID == id {
			f.items[i].Note = f.savedNote
			break
		}
	}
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

func (f *fakeHistory) Groups(ctx context.Context) ([]presentation.GroupOption, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.groupCalls++
	return append([]presentation.GroupOption(nil), f.groups...), nil
}

func (f *fakeHistory) CreateGroup(_ context.Context, value string) (*presentation.GroupOption, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	group := presentation.GroupOption{
		ID:   "group-" + strings.ReplaceAll(strings.ToLower(value), " ", "-"),
		Name: strings.TrimSpace(value),
	}
	f.groups = append(f.groups, group)
	f.createdGroup = group
	return &group, nil
}

func (f *fakeHistory) RenameGroup(_ context.Context, id, value string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.renamedID = id
	f.renamedName = strings.TrimSpace(value)
	for i := range f.groups {
		if f.groups[i].ID == id {
			f.groups[i].Name = strings.TrimSpace(value)
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeHistory) DeleteGroup(_ context.Context, id string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deletedGroup = id
	kept := f.groups[:0]
	found := false
	for _, group := range f.groups {
		if group.ID == id {
			found = true
			continue
		}
		kept = append(kept, group)
	}
	f.groups = kept
	for i := range f.items {
		if f.items[i].GroupID == id {
			f.items[i].GroupID = ""
		}
	}
	return found, nil
}

func (f *fakeHistory) MoveToGroup(_ context.Context, itemID, groupID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.movedItemID = itemID
	f.movedGroupID = groupID
	for i := range f.items {
		if f.items[i].ID == itemID {
			f.items[i].GroupID = groupID
		}
	}
	return nil
}

func (f *fakeHistory) Updates() <-chan struct{} { return f.updates }

func (f *fakeHistory) PanelOptions() presentation.HistoryPanelOptions {
	f.mu.Lock()
	defer f.mu.Unlock()
	options := f.panelOptions
	if options.Display.NoteDisplay == "" {
		options.Display.NoteDisplay = settings.NoteDisplayHover
	}
	if options.Shortcuts.IsZero() {
		options.Shortcuts = panelTestShortcuts()
	}
	return options
}

func (f *fakeHistory) OpenBehavior() presentation.HistoryOpenBehavior {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.openSet {
		return presentation.HistoryOpenBehavior{Filter: "preserve", GroupID: "preserve"}
	}
	return f.openBehavior
}

type fakeSettings struct {
	values           presentation.SettingsValues
	applied          []string
	openDirCalls     atomic.Int32
	updateCalls      atomic.Int32
	diagnosticsCalls atomic.Int32
	logsCalls        atomic.Int32
	sourceCalls      atomic.Int32
	issuesCalls      atomic.Int32
	aboutErr         error
	updateErr        error
	updateFn         func() error
	applyFn          func(path string, value any)
	applyErr         error
	loadCalls        atomic.Int32
	resizeCalls      atomic.Int32
	resizeHeight     atomic.Int64
	resizeScope      *core.Scope

	backupInspectMode  string
	backupInspectErr   error
	backupInspectPaths []string
	backupExportResult presentation.BackupExportResult
	backupExportErr    error
	backupExportCalls  []backupExportCall
	backupImportResult presentation.BackupImportResult
	backupImportErr    error
	backupImportCalls  []backupImportCall

	changeDirCalls []string
	changeDirErr   error
	changeDirFn    func(parent string)
	restoreCalls   int
	restoreErr     error
	restoreFn      func()
}

type backupExportCall struct {
	mode     string
	password string
}

type backupImportCall struct {
	path     string
	password string
	action   string
}

func (f *fakeSettings) Load() presentation.SettingsValues {
	f.loadCalls.Add(1)
	values := f.values
	if values.NoteDisplay == "" {
		values.NoteDisplay = string(settings.NoteDisplayHover)
	}
	values.Apps = append([]presentation.SettingsApp(nil), f.values.Apps...)
	values.Shortcuts = append([]presentation.SettingsShortcut(nil), f.values.Shortcuts...)
	return values
}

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

func (f *fakeSettings) ChangeDataDir(parent string) error {
	f.changeDirCalls = append(f.changeDirCalls, parent)
	if f.changeDirFn != nil {
		f.changeDirFn(parent)
	}
	return f.changeDirErr
}

func (f *fakeSettings) RestoreDefaultDataDir() error {
	f.restoreCalls++
	if f.restoreFn != nil {
		f.restoreFn()
	}
	return f.restoreErr
}

func (f *fakeSettings) CheckForUpdates() error {
	f.updateCalls.Add(1)
	if f.updateFn != nil {
		return f.updateFn()
	}
	return f.updateErr
}

func (f *fakeSettings) CopyDiagnostics() error {
	f.diagnosticsCalls.Add(1)
	return f.aboutErr
}

func (f *fakeSettings) OpenLogs() error {
	f.logsCalls.Add(1)
	return f.aboutErr
}

func (f *fakeSettings) OpenSource() error {
	f.sourceCalls.Add(1)
	return f.aboutErr
}

func (f *fakeSettings) OpenIssues() error {
	f.issuesCalls.Add(1)
	return f.aboutErr
}

func (f *fakeSettings) SetSettingsScope(scope *core.Scope) {
	f.resizeScope = scope
}

func (f *fakeSettings) ResizeSettings(height float64) {
	f.resizeCalls.Add(1)
	f.resizeHeight.Store(int64(height))
}

func (f *fakeSettings) InspectBackup(path string) (string, error) {
	f.backupInspectPaths = append(f.backupInspectPaths, path)
	return f.backupInspectMode, f.backupInspectErr
}

func (f *fakeSettings) ExportBackup(mode, password string) (presentation.BackupExportResult, error) {
	f.backupExportCalls = append(f.backupExportCalls, backupExportCall{mode: mode, password: password})
	return f.backupExportResult, f.backupExportErr
}

func (f *fakeSettings) ImportBackup(path, password, action string) (presentation.BackupImportResult, error) {
	f.backupImportCalls = append(f.backupImportCalls, backupImportCall{path: path, password: password, action: action})
	return f.backupImportResult, f.backupImportErr
}

func TestPanelShowsHistoryAndPreviewShortcuts(t *testing.T) {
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
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
	app.WaitFor("text:First clip", 2*time.Second)
	if !app.Exists("text:First clip") {
		t.Fatal("history item was not rendered")
	}
	app.Press("text:First clip")
	if app.Exists("text:Hello from preview") {
		t.Fatal("single click opened the preview")
	}
	openPreview := func() {
		app.Key("escape")
		app.Press("text:First clip")
		app.Key("space")
		app.WaitFor("text:Hello from preview", 2*time.Second)
	}
	openPreview()
	history.mu.Lock()
	previewed := history.previewedID
	history.mu.Unlock()
	if previewed != "one" {
		t.Fatalf("preview requested for %q, want one", previewed)
	}
	app.Key("mod+c")
	waitForCopy(t, app, history, "one", nil)
	history.mu.Lock()
	plain := history.copyPlain
	history.mu.Unlock()
	if plain {
		t.Fatal("copy = plain, want rich")
	}
	app.WaitFor("text:"+i18n.T(i18n.NoticeCopied)+" >> nth=0", 2*time.Second)
	openPreview()
	app.Key("mod+alt+c")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.copyPlain
	})
	app.WaitFor("text:"+i18n.T(i18n.NoticeCopied)+" >> nth=0", 2*time.Second)
	openPreview()
	app.Key("mod+d")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.favoriteTog == 1
	})
	openPreview()
	app.Key("mod+t")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.pinnedTog == 1
	})
	openPreview()
	app.Key("enter")
	waitForPaste(t, app, history, "one")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Hello from preview") })
	if app.Exists("text:Hello from preview") {
		t.Fatal("pasting did not close the preview")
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
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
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

func TestPanelGroupCapsulesFilterAndMove(t *testing.T) {
	history := &fakeHistory{
		groups: []presentation.GroupOption{
			{ID: "g-work", Name: "Work"},
			{ID: "g-personal", Name: "Home"},
		},
		items: []presentation.HistoryItem{
			{ID: "work-text", Kind: "text", Title: "Work text", GroupID: "g-work"},
			{ID: "work-image", Kind: "image", Title: "Work image", GroupID: "g-work"},
			{ID: "free-item", Kind: "text", Title: "Free clip"},
		},
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{History: history})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
	app.WaitFor("id:capsule-group-g-work", 2*time.Second)
	app.WaitFor("text:Free clip", 2*time.Second)
	app.WaitFor("id:capsule-group-g-work", 2*time.Second)
	app.WaitFor("id:capsule-group-g-personal", 2*time.Second)

	app.Press("id:capsule-group-g-work")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Free clip") })
	if app.Exists("text:Free clip") {
		t.Fatal("group capsule kept an item outside the group")
	}
	history.mu.Lock()
	lastQuery := history.queries[len(history.queries)-1]
	history.mu.Unlock()
	if lastQuery.GroupID != "g-work" {
		t.Fatalf("group capsule query = %+v, want GroupID g-work", lastQuery)
	}

	app.Press("id:history-filter")
	app.WaitFor("id:filter-image", 2*time.Second)
	if app.Exists("id:filter-favorite") {
		t.Fatal("filter menu repeated the favorites capsule")
	}
	app.Press("id:filter-image")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Work text") })
	if !app.Exists("text:Work image") {
		t.Fatal("group and filter combination lost the matching image")
	}
	history.mu.Lock()
	lastQuery = history.queries[len(history.queries)-1]
	history.mu.Unlock()
	if lastQuery.GroupID != "g-work" || lastQuery.Filter != "image" {
		t.Fatalf("combined query = %+v, want group g-work and image filter", lastQuery)
	}

	app.Press("id:capsule-all")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		last := history.queries[len(history.queries)-1]
		return last.GroupID == "" && last.Filter == "image"
	})
	app.Press("id:history-filter")
	app.WaitFor("id:filter-all", 2*time.Second)
	app.Press("id:filter-all")
	app.WaitFor("text:Free clip", 2*time.Second)
	app.RightClick("id:history-row-free-item")
	app.WaitFor("id:row-menu-move-group", 2*time.Second)
	app.Press("id:row-menu-move-group")
	app.WaitFor("id:row-move-group-g-work", 2*time.Second)
	app.Press("id:row-move-group-g-work")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.movedItemID == "free-item" && history.movedGroupID == "g-work"
	})
}

func TestPanelMoveToGroupKeepsActiveGroup(t *testing.T) {
	history := &fakeHistory{
		groups: []presentation.GroupOption{
			{ID: "g-work", Name: "Work"},
			{ID: "g-home", Name: "Home"},
		},
		items: []presentation.HistoryItem{
			{ID: "work-item", Kind: "text", Title: "Work clip", GroupID: "g-work"},
		},
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{History: history})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
	app.WaitFor("id:capsule-group-g-work", 2*time.Second)
	app.Press("id:capsule-group-g-work")
	app.WaitFor("text:Work clip", 2*time.Second)
	history.mu.Lock()
	before := len(history.queries)
	history.mu.Unlock()
	app.RightClick("id:history-row-work-item")
	app.WaitFor("id:row-menu-move-group", 2*time.Second)
	app.Press("id:row-menu-move-group")
	app.WaitFor("id:row-move-group-g-home", 2*time.Second)
	app.Press("id:row-move-group-g-home")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.movedItemID == "work-item" && history.movedGroupID == "g-home" &&
			len(history.queries) > before && history.queries[len(history.queries)-1].GroupID == "g-work"
	})
	history.mu.Lock()
	defer history.mu.Unlock()
	for _, query := range history.queries[before:] {
		if query.GroupID != "g-work" {
			t.Fatalf("moving a row changed the active group query: %+v", query)
		}
	}
}

func TestPanelGroupCapsulesScrollToEveryGroup(t *testing.T) {
	history := &fakeHistory{
		groups: []presentation.GroupOption{
			{ID: "g-work", Name: "Work"},
			{ID: "g-personal", Name: "Personal"},
			{ID: "g-projects", Name: "Projects"},
			{ID: "g-learning", Name: "Learning"},
		},
		items: []presentation.HistoryItem{
			{ID: "work-item", Kind: "text", Title: "Work clip", GroupID: "g-work"},
			{ID: "learning-item", Kind: "text", Title: "Learning clip", GroupID: "g-learning"},
		},
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{History: history})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
	app.WaitFor("id:capsule-group-g-learning", 2*time.Second)
	scroll := app.WaitFor("id:collection-scroll", 2*time.Second)
	if !scroll.Scroll.Horizontal || scroll.Content.Width <= scroll.Frame.Size.Width {
		t.Fatalf("collection rail is not horizontally scrollable: %+v", scroll)
	}
	if app.Exists("id:group-overflow") {
		t.Fatal("group rail kept an overflow menu")
	}
	app.Scroll("id:collection-scroll", 5000)
	app.Press("id:capsule-group-g-learning")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return len(history.queries) > 0 && history.queries[len(history.queries)-1].GroupID == "g-learning"
	})
	app.WaitFor("id:capsule-group-g-learning", 2*time.Second)
	app.WaitFor("text:Learning clip", 2*time.Second)
}

func TestPanelGroupCreateRenameAndDelete(t *testing.T) {
	history := &fakeHistory{
		groups: []presentation.GroupOption{{ID: "g-work", Name: "Work"}},
		items:  []presentation.HistoryItem{{ID: "item", Kind: "text", Title: "Work clip", GroupID: "g-work"}},
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{History: history})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
	app.WaitFor("id:capsule-group-g-work", 2*time.Second)

	app.Press("id:group-add")
	app.WaitFor("id:group-name-input", 2*time.Second)
	app.Type("id:group-name-input", "Ops\n")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.createdGroup.Name == "Ops"
	})
	app.WaitFor("id:capsule-group-group-ops", 2*time.Second)
	app.WaitFor("text:"+i18n.T(i18n.NoticeGroupCreated), 2*time.Second)
	app.RightClick("id:history-row-item")
	app.WaitFor("id:row-menu-move-group", 2*time.Second)
	app.Press("id:row-menu-move-group")
	app.WaitFor("id:row-move-group-group-ops", 2*time.Second)
	app.Press("id:row-move-group-group-ops")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.movedGroupID == "group-ops"
	})
	app.WaitFor("id:history-row-item", 2*time.Second)

	app.Press("id:capsule-group-g-work")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return len(history.queries) > 0 && history.queries[len(history.queries)-1].GroupID == "g-work"
	})
	app.RightClick("id:capsule-group-g-work")
	app.WaitFor("id:group-rename-g-work", 2*time.Second)
	app.Press("id:group-rename-g-work")
	app.WaitFor("id:group-name-input", 2*time.Second)
	app.Clear("id:group-name-input")
	app.Type("id:group-name-input", "Office\n")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.renamedID == "g-work" && history.renamedName == "Office"
	})
	app.WaitFor("text:Office", 2*time.Second)
	app.WaitFor("text:"+i18n.T(i18n.NoticeGroupRenamed), 2*time.Second)

	app.RightClick("id:capsule-group-g-work")
	app.WaitFor("id:group-delete-g-work", 2*time.Second)
	app.Press("id:group-delete-g-work")
	app.WaitFor("id:group-delete-confirm", 2*time.Second)
	app.Press("id:group-delete-confirm-action")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.deletedGroup == "g-work"
	})
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:capsule-group-g-work") })
	app.WaitFor("text:"+i18n.T(i18n.NoticeGroupDeleted), 2*time.Second)
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return len(history.queries) > 0 && history.queries[len(history.queries)-1].GroupID == ""
	})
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
	waitFor(t, app, func() bool { return settings.openDirCalls.Load() == 1 })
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
		TimeFormat:     string(defaults.Clipboard.Display.TimeFormat),
		WindowPosition: string(defaults.Clipboard.Window.Position),
		Sort:           string(defaults.Clipboard.Content.Sort),
		AutoPaste:      string(defaults.Clipboard.Content.AutoPaste),
		NoteDisplay:    string(defaults.Clipboard.Content.NoteDisplay),
		SecretHandling: string(defaults.Clipboard.Sensitive.Handling),
	}}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(Model{Settings: settingsModel, Version: "2.0.0"})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))
	app.Press("id:settings-tab-appearance")
	for _, key := range []i18n.Key{i18n.SettingsThemeAuto, i18n.SettingsLanguageAuto, i18n.SettingsDensityStandard, i18n.SettingsTimeRelative} {
		label := i18n.T(key)
		app.WaitFor("text:"+label+" >> nth=0", 2*time.Second)
		if !app.Exists("text:" + label) {
			t.Fatalf("appearance tab does not show the stored %q value", label)
		}
	}
	app.Press("id:settings-tab-interaction")
	for _, key := range []i18n.Key{i18n.SettingsPositionFollow, i18n.SettingsDoubleClickPaste, i18n.SettingsNoteDisplayHover} {
		label := i18n.T(key)
		app.WaitFor("text:"+label+" >> nth=0", 2*time.Second)
		if !app.Exists("text:" + label) {
			t.Fatalf("interaction tab does not show the stored %q value", label)
		}
	}
	app.Press("id:settings-tab-data")
	label := i18n.T(i18n.SettingsSecretMask)
	app.WaitFor("text:"+label+" >> nth=0", 2*time.Second)
	if !app.Exists("text:" + label) {
		t.Fatalf("data tab does not show the stored %q value", label)
	}
}

func TestSettingsSelectAppliesAndShowsNewValue(t *testing.T) {
	settingsModel := &fakeSettings{values: presentation.SettingsValues{Theme: "auto", Language: "auto"}}
	appliedTheme := make(chan string, 1)
	settingsModel.applyFn = func(path string, value any) {
		theme, ok := value.(string)
		if !ok {
			return
		}
		switch path {
		case "appearance.theme":
			settingsModel.values.Theme = theme
			appliedTheme <- theme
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
	app.Press("id:settings-tab-appearance")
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
	if got := waitEvent(t, app, appliedTheme); got != "light" {
		t.Fatalf("applied theme = %q, want light", got)
	}
	if got := settingsModel.values.Theme; got != "light" {
		t.Fatalf("stored theme = %q, want light", got)
	}
}

func TestSettingsTimeFormatSelectApplies(t *testing.T) {
	settingsModel := &fakeSettings{values: presentation.SettingsValues{
		Theme: "auto", Language: "auto", TimeFormat: "relative",
	}}
	applied := make(chan string, 1)
	settingsModel.applyFn = func(path string, value any) {
		text, ok := value.(string)
		if !ok || path != "display.timeFormat" {
			return
		}
		settingsModel.values.TimeFormat = text
		applied <- text
	}
	var app *nsgotest.App
	model := Model{Settings: settingsModel, Version: "2.0.0"}
	model.Post = func(fn func()) { app.Post(fn) }
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))
	app.Press("id:settings-tab-appearance")
	app.Press("id:settings-display-timeFormat")
	app.WaitFor("id:settings-display-timeFormat-1", 2*time.Second)
	app.Press("id:settings-display-timeFormat-1")
	label := i18n.T(i18n.SettingsTimeAbsolute)
	field := "id:settings-display-timeFormat >> text:" + label
	app.WaitFor(field, 2*time.Second)
	if !app.Exists(field) {
		t.Fatalf("time format select did not show the applied value %q; texts: %v", label, app.Texts())
	}
	if got := waitEvent(t, app, applied); got != "absolute" {
		t.Fatalf("applied time format = %q, want absolute", got)
	}
	if got := settingsModel.values.TimeFormat; got != "absolute" {
		t.Fatalf("stored time format = %q, want absolute", got)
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
	app.Press("id:settings-tab-appearance")
	app.Press("id:settings-appearance-theme")
	app.WaitFor("id:settings-appearance-theme-1", 2*time.Second)
	app.Press("id:settings-appearance-theme-1")
	app.WaitFor("text:"+i18n.T(i18n.NoticeSettingsFailed)+" >> nth=0", 2*time.Second)
	app.WaitFor("text:write failed", 2*time.Second)
	if toast := app.Find("id:" + settingsApplyNoticeID); toast.Props.Label != i18n.T(i18n.NoticeSettingsFailed)+". write failed" {
		t.Fatalf("failure toast reads %q, want the localized title with the backend reason", toast.Props.Label)
	}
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
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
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

func TestPanelUpdateAndCollectionSwitchClosePreview(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}},
		preview: presentation.HistoryPreview{
			Enabled: true,
			Kind:    "text",
			Title:   "First clip",
			Text:    "Preview body",
		},
		updates: make(chan struct{}, 1),
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{History: history})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
	app.WaitFor("text:First clip", 2*time.Second)
	waitPreviewed(t, app, history, "one")
	app.Key("space")
	app.WaitFor("text:Preview body", 2*time.Second)

	history.mu.Lock()
	history.items = append([]presentation.HistoryItem{{ID: "two", Kind: "text", Title: "Second clip"}}, history.items...)
	history.mu.Unlock()
	history.updates <- struct{}{}
	app.WaitFor("text:Second clip", 2*time.Second)
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Preview body") })

	app.WaitFor("text:First clip", 2*time.Second)
	app.Press("text:First clip")
	waitPreviewed(t, app, history, "one")
	app.Key("space")
	app.WaitFor("text:Preview body", 2*time.Second)
	app.Press("id:capsule-favorite")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Preview body") })
}

func TestSettingsRefreshesValuesWhenReopened(t *testing.T) {
	env := func(lifecycle core.Lifecycle) core.Environment {
		return core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: lifecycle}
	}
	settingsModel := &fakeSettings{values: presentation.SettingsValues{Theme: "auto", Language: "auto"}}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(Model{Settings: settingsModel, Version: "2.0.0"})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900), nsgotest.Environment(env(core.LifecycleInactive)))
	if got := settingsModel.loadCalls.Load(); got != 1 {
		t.Fatalf("initial settings loads = %d, want 1", got)
	}
	settingsModel.values.Theme = "dark"
	app.SetEnvironment(env(core.LifecycleActive))
	app.WaitUntil(2*time.Second, func() bool { return settingsModel.loadCalls.Load() == 2 })
	app.Press("id:settings-tab-appearance")
	app.WaitFor("text:"+i18n.T(i18n.SettingsThemeDark)+" >> nth=0", 2*time.Second)
}

func TestPanelOpenSettingsCallback(t *testing.T) {
	opened := make(chan struct{}, 1)
	model := Model{
		History:      &fakeHistory{},
		OpenSettings: func() { opened <- struct{}{} },
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
	app.Press("id:history-open-settings")
	waitEvent(t, app, opened)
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
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
	app.WaitFor("text:Second clip", 2*time.Second)
	app.Press("text:Second clip")
	app.Key("space")
	app.WaitFor("text:Delete me", 2*time.Second)
	app.Key("delete")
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
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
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
	waitHistory(t, app, history, func(h *fakeHistory) bool { return h.clearCalls == 1 })
	history.mu.Lock()
	calls, all := history.clearCalls, history.clearAll
	history.mu.Unlock()
	if calls != 1 || all {
		t.Fatalf("clear protected = (calls %d, all %v), want (1, false)", calls, all)
	}
	app.WaitFor("text:Keep me", 2*time.Second)
	app.WaitForGone("text:Drop me", 2*time.Second)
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

func TestPanelActiveSignalOverridesLifecycleFocus(t *testing.T) {
	lost := 0
	env := func(lifecycle core.Lifecycle) core.Environment {
		return core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: lifecycle}
	}
	var active *core.Signal[bool]
	var pinned *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		active = core.NewSignal(cx, false)
		pinned = core.NewSignal(cx, false)
		return ClipboardPanel(Model{
			History:     &fakeHistory{},
			ReadOnly:    true,
			Pinned:      pinned,
			PanelActive: active,
			OnFocusLost: func() { lost++ },
		})(cx)
	}, nsgotest.Environment(env(core.LifecycleActive)), nsgotest.Size(420, 612))
	active.Set(true)
	app.SetEnvironment(env(core.LifecycleInactive))
	app.Settle()
	if lost != 0 {
		t.Fatalf("non-activating panel lost focus while active signal stayed true: %d", lost)
	}
	active.Set(false)
	app.Settle()
	if lost != 1 {
		t.Fatalf("focus lost after active signal cleared = %d, want 1", lost)
	}
	app.SetEnvironment(env(core.LifecycleActive))
	active.Set(true)
	pinned.Set(true)
	active.Set(false)
	app.Settle()
	if lost != 1 {
		t.Fatalf("pinned non-activating panel still fired focus lost: %d", lost)
	}
	pinned.Set(false)
	active.Set(true)
	active.Set(false)
	app.Settle()
	if lost != 2 {
		t.Fatalf("focus lost after unpin = %d, want 2", lost)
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
	}, nsgotest.Environment(env(core.LifecycleActive)), nsgotest.Size(420, 612))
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
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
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

func (*fakeHistory) MatchingItems(context.Context, presentation.HistoryQuery) ([]presentation.SelectionItem, error) {
	return nil, nil
}
func (*fakeHistory) Batch(context.Context, presentation.BatchRequest) (bool, error) {
	return false, nil
}
