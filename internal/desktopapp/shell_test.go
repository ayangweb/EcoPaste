//go:build windows || linux

package desktopapp

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/desktopui"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/itemshortcut"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMain(m *testing.M) {
	i18n.SetLanguage("en-US")
	nsgotest.Main(m)
}

func TestShellTrayAndHotKeysNavigateSharedUI(t *testing.T) {
	pages := make(chan string, 8)
	toggles := make(chan struct{}, 8)
	requests := make(chan string, 8)
	updates := make(chan struct{}, 4)
	restarts := make(chan struct{}, 4)
	sendPage := func(page string) {
		requests <- page
		pages <- page
	}
	sendToggle := func() { toggles <- struct{}{} }
	var desktopShell *shell
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		i18n.Bind(app)
		nsgo.SetMainView(app, func(cx *core.Scope) core.Node {
			return desktopui.SettingsWindow(desktopui.Model{
				History:  &fakeShellHistory{},
				ReadOnly: true,
			})(cx)
		})
		desktopShell = newShell(app, settings.Default(), sendPage, sendToggle)
		paused := false
		desktopShell.paused = func() bool { return paused }
		desktopShell.onTogglePause = func() { paused = !paused }
		desktopShell.onCheckUpdates = func() { updates <- struct{}{} }
		desktopShell.onRestart = func() { restarts <- struct{}{} }
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}), nsgotest.Size(480, 620))

	trays := app.Trays()
	if len(trays) != 1 {
		t.Fatalf("trays = %d, want 1", len(trays))
	}
	if len(trays[0].Icon) != len(shellTrayIcon()) || trays[0].Tooltip != "EcoPaste" {
		t.Fatalf("tray = %+v", trays[0])
	}

	waitPage := func(want string) {
		t.Helper()
		if got := waitSignal(t, app, requests); got != want {
			t.Fatalf("page = %q, want %q", got, want)
		}
	}

	waitToggle := func() {
		t.Helper()
		waitSignal(t, app, toggles)
	}

	app.ClickTray("index:0", core.MouseButtonLeft)
	waitToggle()
	app.ClickTray("index:0", core.MouseButtonRight)
	app.ChoosePopup(i18n.T(i18n.TrayOpenClipboard))
	waitPage(desktopui.PageHistory)
	app.ClickTray("index:0", core.MouseButtonRight)
	app.ChoosePopup(i18n.T(i18n.TrayPause))
	if !desktopShell.paused() {
		t.Fatal("pause menu item did not pause clipboard watching")
	}
	app.ClickTray("index:0", core.MouseButtonRight)
	app.ChoosePopup(i18n.T(i18n.TrayResume))
	if desktopShell.paused() {
		t.Fatal("resume menu item did not resume clipboard watching")
	}

	app.ClickTray("index:0", core.MouseButtonRight)
	app.ChoosePopup(i18n.T(i18n.TraySettings))
	waitPage(desktopui.PageSettings)

	menu := desktopShell.trayMenu()
	versionLabel := i18n.Tf(i18n.TrayVersion, core.App().Version)
	var labels []string
	versionDisabled := false
	for _, item := range menu {
		if item.Separator {
			continue
		}
		labels = append(labels, item.Label)
		if item.Label == versionLabel {
			versionDisabled = item.Disabled && item.OnSelect == nil
		}
		switch item.Label {
		case i18n.T(i18n.TrayOpenClipboard), i18n.T(i18n.TraySettings):
			if item.Shortcut == "" {
				t.Errorf("tray %q missing shortcut label", item.Label)
			}
		case i18n.T(i18n.TrayQuit):
			if item.Shortcut != "mod+q" {
				t.Errorf("tray quit shortcut = %q, want mod+q", item.Shortcut)
			}
		}
	}
	wantLabels := []string{
		i18n.T(i18n.TrayOpenClipboard), i18n.T(i18n.TrayPause), i18n.T(i18n.TraySettings),
		i18n.T(i18n.TrayCheckUpdates), versionLabel, i18n.T(i18n.TrayRestart), i18n.T(i18n.TrayQuit),
	}
	if len(labels) != len(wantLabels) {
		t.Fatalf("tray labels = %q, want %q", labels, wantLabels)
	}
	for i := range wantLabels {
		if labels[i] != wantLabels[i] {
			t.Fatalf("tray label %d = %q, want %q", i, labels[i], wantLabels[i])
		}
	}
	if !versionDisabled {
		t.Fatal("tray version item must be disabled without an action")
	}
	app.ClickTray("index:0", core.MouseButtonRight)
	app.ChoosePopup(i18n.T(i18n.TrayCheckUpdates))
	waitSignal(t, app, updates)
	app.ClickTray("index:0", core.MouseButtonRight)
	app.ChoosePopup(i18n.T(i18n.TrayRestart))
	waitSignal(t, app, restarts)

	app.HotKey("alt+c")
	waitToggle()
	app.HotKey("alt+x")
	waitPage(desktopui.PageSettings)

	if desktopShell == nil {
		t.Fatal("shell was not constructed")
	}
	desktopShell.setTray(false)
	if trays := app.Trays(); len(trays) != 0 {
		t.Fatalf("trays after disable = %d, want 0", len(trays))
	}
	desktopShell.setTray(true)
	if trays := app.Trays(); len(trays) != 1 {
		t.Fatalf("trays after enable = %d, want 1", len(trays))
	}
}

// updateShortcuts re-registers the global shortcuts after the settings change.
// HotKeys are owned by a child scope because NSGo has no single unregister
// call; disposing it removes the old set.
func (s *shell) updateShortcuts(bindings settings.Shortcuts) {
	s.shortcuts = bindings
	if s.hotkeysSuspended {
		return
	}
	s.registerHotKeys(bindings, "", false, nil)
}

func TestShellRebindsAndSuspendsHotKeys(t *testing.T) {
	toggles := make(chan struct{}, 8)
	var desktopShell *shell
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		i18n.Bind(app)
		desktopShell = newShell(app, settings.Default(), nil, func() { toggles <- struct{}{} })
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}), nsgotest.Size(480, 620))

	app.HotKey("alt+c")
	waitSignal(t, app, toggles)

	desktopShell.updateShortcuts(settings.Shortcuts{
		OpenClipboard:  settings.ShortcutBinding{Enabled: true, Keys: "Control+Alt+K"},
		OpenPreference: settings.ShortcutBinding{Enabled: true, Keys: "Alt+X"},
	})
	app.HotKey("ctrl+alt+k")
	waitSignal(t, app, toggles)

	desktopShell.setShortcutsSuspended(true)
	desktopShell.updateShortcuts(settings.Shortcuts{
		OpenClipboard:  settings.ShortcutBinding{Enabled: true, Keys: "Control+Alt+J"},
		OpenPreference: settings.ShortcutBinding{Enabled: true, Keys: "Alt+X"},
	})
	desktopShell.setShortcutsSuspended(false)
	app.HotKey("ctrl+alt+j")
	waitSignal(t, app, toggles)
}

func TestShellFunctionKeyAndComboTogglePanel(t *testing.T) {
	toggles := make(chan struct{}, 8)
	visible := false
	cfg := settings.Default()
	cfg.Shortcuts.OpenClipboard = settings.ShortcutBinding{Enabled: true, Keys: "F1"}
	cfg.Shortcuts.OpenPreference = settings.ShortcutBinding{Enabled: true, Keys: "Alt+X"}
	var desktopShell *shell
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		i18n.Bind(app)
		desktopShell = newShell(app, cfg, nil, func() {
			visible = !visible
			toggles <- struct{}{}
		})
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}), nsgotest.Size(480, 620))

	press := func(key string, wantVisible bool) {
		t.Helper()
		app.HotKey(key)
		waitToggle(t, app, toggles)
		if visible != wantVisible {
			t.Fatalf("after pressing %s, panel visible = %v, want %v", key, visible, wantVisible)
		}
	}

	press("f1", true)
	press("f1", false)

	desktopShell.updateShortcuts(settings.Shortcuts{
		OpenClipboard:  settings.ShortcutBinding{Enabled: true, Keys: "Control+Alt+K"},
		OpenPreference: settings.ShortcutBinding{Enabled: true, Keys: "Alt+X"},
	})
	press("ctrl+alt+k", true)
	press("ctrl+alt+k", false)
}

func applyDesktopSetting(t *testing.T, app *nsgotest.App, config *desktopSettings, path string, value any) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- config.Apply(path, value) }()
	var result error
	app.WaitUntil(2*time.Second, func() bool {
		select {
		case result = <-done:
			return true
		default:
			return false
		}
	})
	app.Settle()
	return result
}

func TestShellHotKeyClosesVisiblePanelWhenWakeBlocked(t *testing.T) {
	toggles := make(chan struct{}, 2)
	visible := false
	var desktopShell *shell
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		i18n.Bind(cx)
		desktopShell = newShell(cx, settings.Default(), nil, func() { toggles <- struct{}{} })
		desktopShell.wakeBlocked = func() bool { return true }
		desktopShell.panelVisible = func() bool { return visible }
	})
	app.Settle()
	app.HotKey("alt+c")
	select {
	case <-toggles:
		t.Fatal("BlockWake should keep a hidden panel closed")
	default:
	}
	visible = true
	app.HotKey("alt+c")
	waitToggle(t, app, toggles)
}

func newShortcutSettingsApp(t *testing.T, options ...nsgotest.Option) (*nsgotest.App, *settings.Store, *desktopSettings, *shell, chan struct{}) {
	t.Helper()
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	toggles := make(chan struct{}, 8)
	var desktopShell *shell
	var app *nsgotest.App
	opts := append([]nsgotest.Option{
		nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}),
		nsgotest.Size(480, 620),
	}, options...)
	app = nsgotest.StartApp(t, func(cx *core.Scope) {
		i18n.Bind(cx)
		desktopShell = newShell(cx, store.Snapshot(), nil, func() { toggles <- struct{}{} })
	}, opts...)
	app.Settle()
	config := &desktopSettings{store: store, onShortcuts: desktopShell.applyShortcuts}
	return app, store, config, desktopShell, toggles
}

func waitToggle(t *testing.T, app *nsgotest.App, toggles chan struct{}) {
	t.Helper()
	waitSignal(t, app, toggles)
}

func TestDesktopSettingsRejectsTakenShortcutAndRestoresBinding(t *testing.T) {
	app, store, config, desktopShell, toggles := newShortcutSettingsApp(t, nsgotest.HotKeyTaken("ctrl+alt+k"))
	err := applyDesktopSetting(t, app, config, "shortcuts.openClipboard", "Control+Alt+K")
	if err == nil || err.Error() != i18n.Tf(i18n.ShortcutOccupied, "Control+Alt+K") {
		t.Fatalf("apply error = %v, want occupied message", err)
	}
	if got := store.Snapshot().Shortcuts.OpenClipboard.Keys; got != "Alt+C" {
		t.Fatalf("stored shortcut = %q, want Alt+C", got)
	}
	if got := desktopShell.shortcuts.OpenClipboard.Keys; got != "Alt+C" {
		t.Fatalf("shell shortcut = %q, want Alt+C", got)
	}
	app.HotKey("alt+c")
	waitToggle(t, app, toggles)
}

func TestDesktopSettingsRejectsUnsupportedShortcutAndRestoresBinding(t *testing.T) {
	app, store, config, desktopShell, toggles := newShortcutSettingsApp(t, nsgotest.HotKeyUnsupported("ctrl+alt+k"))
	err := applyDesktopSetting(t, app, config, "shortcuts.openClipboard", "Control+Alt+K")
	if err == nil || err.Error() != i18n.Tf(i18n.ShortcutRegister, "Control+Alt+K") {
		t.Fatalf("apply error = %v, want register message", err)
	}
	if got := store.Snapshot().Shortcuts.OpenClipboard.Keys; got != "Alt+C" {
		t.Fatalf("stored shortcut = %q, want Alt+C", got)
	}
	if got := desktopShell.shortcuts.OpenClipboard.Keys; got != "Alt+C" {
		t.Fatalf("shell shortcut = %q, want Alt+C", got)
	}
	app.HotKey("alt+c")
	waitToggle(t, app, toggles)
}

func TestDesktopSettingsIgnoresUnchangedShortcutConflict(t *testing.T) {
	app, store, config, desktopShell, toggles := newShortcutSettingsApp(t, nsgotest.HotKeyTaken("alt+x"))
	if err := applyDesktopSetting(t, app, config, "shortcuts.openClipboard", "Control+Alt+K"); err != nil {
		t.Fatalf("changed shortcut was rejected by the other binding: %v", err)
	}
	if got := store.Snapshot().Shortcuts.OpenClipboard.Keys; got != "Control+Alt+K" {
		t.Fatalf("stored shortcut = %q, want Control+Alt+K", got)
	}
	if got := desktopShell.shortcuts.OpenClipboard.Keys; got != "Control+Alt+K" {
		t.Fatalf("shell shortcut = %q, want Control+Alt+K", got)
	}
	app.HotKey("ctrl+alt+k")
	waitToggle(t, app, toggles)
}

func TestDesktopSettingsValidatesShortcutWhileRecorderPaused(t *testing.T) {
	app, store, config, desktopShell, toggles := newShortcutSettingsApp(t, nsgotest.HotKeyTaken("ctrl+alt+k", "alt+x"))
	app.Post(func() { desktopShell.setShortcutsSuspended(true) })
	app.Settle()
	if desktopShell.hotkeyOwner != nil || !desktopShell.hotkeysSuspended {
		t.Fatal("pausing did not release the active shortcuts")
	}
	err := applyDesktopSetting(t, app, config, "shortcuts.openClipboard", "Control+Alt+K")
	if err == nil || err.Error() != i18n.Tf(i18n.ShortcutOccupied, "Control+Alt+K") {
		t.Fatalf("apply error = %v, want occupied message", err)
	}
	if got := store.Snapshot().Shortcuts.OpenClipboard.Keys; got != "Alt+C" {
		t.Fatalf("stored shortcut = %q, want Alt+C", got)
	}
	if !desktopShell.hotkeysSuspended || desktopShell.hotkeyOwner != nil {
		t.Fatal("rejected recording resumed the global shortcuts")
	}
	app.Post(func() { desktopShell.setShortcutsSuspended(false) })
	app.Settle()
	app.HotKey("alt+c")
	waitToggle(t, app, toggles)
}

func TestPanelFocusLossHidesOnlyPanel(t *testing.T) {
	env := func(lifecycle core.Lifecycle) core.Environment {
		return core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: lifecycle}
	}
	var mainWindow *core.Window
	var panel *desktop.Window
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		i18n.Bind(app)
		pinned := core.NewSignal(app, false)
		model := desktopui.Model{
			History:  &fakeShellHistory{},
			ReadOnly: true,
			Pinned:   pinned,
		}
		model.OnFocusLost = func() {
			app.Post(func() {
				if panel != nil && panel.Visible() {
					panel.Hide()
				}
			})
		}
		nsgo.SetMainView(app, desktopui.SettingsWindow(model))
		mainWindow = app.MainWindow()
		panel = desktop.OpenPanel(app, desktop.PanelOptions{
			Width:       panelWidth,
			Height:      panelHeight,
			Transparent: true,
		}, desktopui.ClipboardPanel(model))
	}, nsgotest.Environment(env(core.LifecycleActive)), nsgotest.Size(480, 620))
	if mainWindow == nil || panel == nil {
		t.Fatal("settings window or clipboard panel was not opened")
	}
	if !mainWindow.Visible() {
		t.Fatal("settings window should start visible")
	}
	if panel.Visible() {
		t.Fatal("clipboard panel should start hidden")
	}
	panel.Show()
	app.WaitUntil(time.Second, panel.Visible)
	if !panel.Visible() {
		t.Fatal("panel did not show")
	}
	app.SetEnvironment(env(core.LifecycleInactive))
	app.WaitUntil(time.Second, func() bool { return !panel.Visible() })
	if panel.Visible() {
		t.Fatal("focus loss did not hide the clipboard panel")
	}
	if !mainWindow.Visible() {
		t.Fatal("focus loss hid the settings window")
	}
	app.SetEnvironment(env(core.LifecycleActive))
	panel.Show()
	app.WaitUntil(time.Second, panel.Visible)
	if !panel.Visible() {
		t.Fatal("panel did not show again")
	}
}

func TestOpenDataFolderUsesNSGoOpenFile(t *testing.T) {
	dir := t.TempDir()
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		i18n.Bind(app)
		config := &desktopSettings{dataDir: func() string { return dir }}
		config.openDataDir = func() error { return openFolder(app, dir) }
		nsgo.SetMainView(app, desktopui.SettingsWindow(desktopui.Model{Settings: config}))
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive}), nsgotest.Size(480, 900))
	app.WaitFor("id:settings-tab-data", 2*time.Second)
	app.Press("id:settings-tab-data")
	app.WaitFor("id:settings-open-data-dir", 2*time.Second)
	app.Press("id:settings-open-data-dir")
	app.WaitUntil(time.Second, func() bool { return len(app.OpenedFiles) == 1 })
	if len(app.OpenedFiles) != 1 || app.OpenedFiles[0].Path != dir {
		t.Fatalf("opened files = %+v, want %s", app.OpenedFiles, dir)
	}
}

func TestShellApplicationMenuNavigatesAndFollowsLanguage(t *testing.T) {
	i18n.SetLanguage("en-US")
	t.Cleanup(func() { i18n.SetLanguage("en-US") })
	pages := make(chan string, 8)
	updates := make(chan struct{}, 4)
	restarts := make(chan struct{}, 4)
	var desktopShell *shell
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		i18n.Bind(app)
		nsgo.SetMainView(app, func(cx *core.Scope) core.Node {
			return desktopui.SettingsWindow(desktopui.Model{
				History:  &fakeShellHistory{},
				ReadOnly: true,
			})(cx)
		})
		desktopShell = newShell(app, settings.Default(), func(page string) { pages <- page }, func() {})
		desktopShell.onCheckUpdates = func() { updates <- struct{}{} }
		desktopShell.onRestart = func() { restarts <- struct{}{} }
		desktopShell.applyApplicationMenu("en-US")
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}), nsgotest.Size(480, 620))

	if len(app.Menu) != 3 || app.Menu[0].Label != "EcoPaste" || app.Menu[1].Label != "Edit" || app.Menu[2].Label != "Window" {
		t.Fatalf("recorded menu = %+v", app.Menu)
	}
	waitPage := func(want string) {
		t.Helper()
		if got := waitSignal(t, app, pages); got != want {
			t.Fatalf("page = %q, want %q", got, want)
		}
	}
	app.ChooseMenu("EcoPaste", i18n.T(i18n.TrayOpenClipboard))
	waitPage(desktopui.PageHistory)
	app.ChooseMenu("EcoPaste", i18n.T(i18n.TraySettings))
	waitPage(desktopui.PageSettings)
	app.ChooseMenu("EcoPaste", i18n.T(i18n.TrayCheckUpdates))
	waitSignal(t, app, updates)
	app.ChooseMenu("EcoPaste", i18n.T(i18n.TrayRestart))
	waitSignal(t, app, restarts)

	app.Post(func() {
		i18n.Publish(i18n.LanguageZhCN)
		desktopShell.applyApplicationMenu("zh-CN")
	})
	app.Settle()
	if app.Menu[0].Label != "EcoPaste" || app.Menu[1].Label != "编辑" || app.Menu[2].Label != "窗口" {
		t.Fatalf("localized menu = %+v", app.Menu)
	}
	app.ChooseMenu("EcoPaste", i18n.T(i18n.TrayOpenClipboard))
	waitPage(desktopui.PageHistory)
}

func TestShellDockMenuOpensPanelAndSettingsAndFollowsLanguage(t *testing.T) {
	i18n.SetLanguage("en-US")
	t.Cleanup(func() { i18n.SetLanguage("en-US") })
	pages := make(chan string, 8)
	var desktopShell *shell
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		i18n.Bind(app)
		nsgo.SetMainView(app, func(cx *core.Scope) core.Node {
			return desktopui.SettingsWindow(desktopui.Model{
				History:  &fakeShellHistory{},
				ReadOnly: true,
			})(cx)
		})
		desktopShell = newShell(app, settings.Default(), func(page string) { pages <- page }, func() {})
		desktopShell.applyDockMenu("en-US")
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}), nsgotest.Size(480, 620))
	waitPage := func(want string) {
		t.Helper()
		if got := waitSignal(t, app, pages); got != want {
			t.Fatalf("page = %q, want %q", got, want)
		}
	}
	app.ChooseDockMenu(i18n.T(i18n.TrayOpenClipboard))
	waitPage(desktopui.PageHistory)
	app.ChooseDockMenu(i18n.T(i18n.TraySettings))
	waitPage(desktopui.PageSettings)

	app.Post(func() {
		i18n.Publish(i18n.LanguageZhCN)
		desktopShell.applyDockMenu("zh-CN")
	})
	app.Settle()
	app.ChooseDockMenu(i18n.T(i18n.TrayOpenClipboard))
	waitPage(desktopui.PageHistory)
	app.ChooseDockMenu(i18n.T(i18n.TraySettings))
	waitPage(desktopui.PageSettings)
}

type fakeShellHistory struct{}

func (*fakeShellHistory) List(context.Context, presentation.HistoryQuery) (presentation.HistoryPage, error) {
	return presentation.HistoryPage{Items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "ShellClip"}}}, nil
}

func (*fakeShellHistory) Preview(context.Context, string) (presentation.HistoryPreview, error) {
	return presentation.HistoryPreview{}, nil
}

func (*fakeShellHistory) Copy(context.Context, string, bool) error {
	return i18n.Error(i18n.ShellUnavailable)
}

func (*fakeShellHistory) CopyText(context.Context, string) error {
	return i18n.Error(i18n.ShellUnavailable)
}

func (*fakeShellHistory) DragFiles(context.Context, string) ([]string, error) {
	return nil, i18n.Error(i18n.ShellUnavailable)
}

func (*fakeShellHistory) Paste(context.Context, string) error {
	return i18n.Error(i18n.ShellUnavailable)
}

func (*fakeShellHistory) SaveNote(context.Context, string, string) error {
	return i18n.Error(i18n.ShellUnavailable)
}

func (*fakeShellHistory) SetShortcut(context.Context, string, string) (string, error) {
	return "", i18n.Error(i18n.ShellUnavailable)
}

func (*fakeShellHistory) Open(context.Context, string) error {
	return i18n.Error(i18n.ShellUnavailable)
}

func (*fakeShellHistory) Reveal(context.Context, string) error {
	return i18n.Error(i18n.ShellUnavailable)
}

func (*fakeShellHistory) SaveImage(context.Context, string) error {
	return i18n.Error(i18n.ShellUnavailable)
}

func (*fakeShellHistory) ToggleFavorite(context.Context, string) (bool, error) {
	return false, i18n.Error(i18n.ShellUnavailable)
}

func (*fakeShellHistory) TogglePinned(context.Context, string) (bool, error) {
	return false, i18n.Error(i18n.ShellUnavailable)
}

func (*fakeShellHistory) Delete(context.Context, string) error {
	return i18n.Error(i18n.ShellUnavailable)
}

func (*fakeShellHistory) Clear(context.Context, bool) error {
	return i18n.Error(i18n.ShellUnavailable)
}

func (*fakeShellHistory) Groups(context.Context) ([]presentation.GroupOption, error) {
	return nil, nil
}

func (*fakeShellHistory) CreateGroup(context.Context, string) (*presentation.GroupOption, error) {
	return nil, i18n.Error(i18n.ShellUnavailable)
}

func (*fakeShellHistory) RenameGroup(context.Context, string, string) (bool, error) {
	return false, i18n.Error(i18n.ShellUnavailable)
}

func (*fakeShellHistory) DeleteGroup(context.Context, string) (bool, error) {
	return false, i18n.Error(i18n.ShellUnavailable)
}

func (*fakeShellHistory) MoveToGroup(context.Context, string, string) error {
	return i18n.Error(i18n.ShellUnavailable)
}

func (*fakeShellHistory) PanelOptions() presentation.HistoryPanelOptions {
	return presentation.HistoryPanelOptions{}
}

func (*fakeShellHistory) OpenBehavior() presentation.HistoryOpenBehavior {
	return presentation.HistoryOpenBehavior{Filter: "preserve", GroupID: "preserve"}
}

func (*fakeShellHistory) Updates() <-chan struct{} { return nil }

type itemPasteCall struct {
	id     string
	marked bool
}

func TestShellItemShortcutsBindTriggerRebindClearAndRollback(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(filepath.Join(t.TempDir(), "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	itemID, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindText, Content: "first item"})
	if err != nil {
		t.Fatal(err)
	}

	pastes := make(chan itemPasteCall, 8)
	toggles := make(chan struct{}, 8)
	events := make(chan string, 16)
	before := make(chan struct{}, 8)
	var visible atomic.Bool
	var desktopShell *shell
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		i18n.Bind(app)
		desktopShell = newShell(app, settings.Default(), nil, func() {
			events <- "toggle"
			toggles <- struct{}{}
		})
		desktopShell.panelVisible = visible.Load
		desktopShell.beforeItemPaste = func() { before <- struct{}{} }
		desktopShell.setItemSource(db.ItemShortcuts, func(ctx context.Context, id string) error {
			call := itemPasteCall{id: id, marked: isItemShortcutPaste(ctx)}
			events <- "paste:" + id
			pastes <- call
			return nil
		})
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}), nsgotest.Size(480, 620), nsgotest.HotKeyTaken("ctrl+alt+k"))

	waitPaste := func(wantID string) itemPasteCall {
		t.Helper()
		select {
		case call := <-pastes:
			if call.id != wantID || !call.marked {
				t.Fatalf("item paste = %+v, want id %q with shortcut context", call, wantID)
			}
			return call
		case <-time.After(2 * time.Second):
			t.Fatalf("item %q was not pasted", wantID)
			return itemPasteCall{}
		}
	}
	requireNoPaste := func() {
		t.Helper()
		select {
		case call := <-pastes:
			t.Fatalf("unexpected item paste: %+v", call)
		case <-time.After(120 * time.Millisecond):
		}
	}
	requireNoBefore := func() {
		t.Helper()
		select {
		case <-before:
			t.Fatal("hidden-only paste target hook ran while the panel was visible")
		default:
		}
	}

	setShortcut := func(value string) error {
		t.Helper()
		done := make(chan error, 1)
		go func() {
			_, err := itemshortcut.Set(ctx, db, nil, desktopShell.applyItemShortcut, itemID, value)
			done <- err
		}()
		var result error
		app.WaitUntil(2*time.Second, func() bool {
			select {
			case result = <-done:
				return true
			default:
				return false
			}
		})
		return result
	}

	// A shortcut already owned by the platform is rejected and the stored value
	// stays empty.
	if err := setShortcut("Control+Alt+K"); err == nil || err.Error() != i18n.Tf(i18n.ShortcutOccupied, "Control+Alt+K") {
		t.Fatalf("occupied item shortcut error = %v", err)
	}
	item, err := db.FindByID(ctx, itemID)
	if err != nil || item.Shortcut != "" {
		t.Fatalf("item after rejected binding = %+v, %v", item, err)
	}
	app.HotKey("ctrl+alt+k")
	requireNoPaste()

	if err := setShortcut("Control+Alt+J"); err != nil {
		t.Fatalf("bind item shortcut: %v", err)
	}
	app.HotKey("ctrl+alt+j")
	waitPaste(itemID)
	select {
	case <-before:
	default:
		t.Fatal("hidden panel did not receive the pre-paste target hook")
	}

	visible.Store(true)
	app.HotKey("ctrl+alt+j")
	waitPaste(itemID)
	requireNoBefore()
	visible.Store(false)

	if err := setShortcut("Control+Alt+L"); err != nil {
		t.Fatalf("rebind item shortcut: %v", err)
	}
	app.HotKey("ctrl+alt+j")
	requireNoPaste()
	app.HotKey("ctrl+alt+l")
	waitPaste(itemID)
	select {
	case <-before:
	default:
		t.Fatal("hidden panel did not receive the pre-paste target hook after rebind")
	}

	if err := setShortcut(""); err != nil {
		t.Fatalf("clear item shortcut: %v", err)
	}
	app.HotKey("ctrl+alt+l")
	requireNoPaste()

	// App-wide shortcuts keep working alongside item shortcuts.
	app.HotKey("alt+c")
	select {
	case event := <-events:
		if event != "toggle" {
			t.Fatalf("event = %q, want toggle", event)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("application shortcut stopped triggering after item shortcut changes")
	}
	select {
	case <-toggles:
	default:
		t.Fatal("application shortcut callback did not run")
	}
}
