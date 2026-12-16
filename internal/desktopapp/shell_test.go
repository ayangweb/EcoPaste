//go:build windows || linux

package desktopapp

import (
	"context"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/desktopui"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMain(m *testing.M) {
	i18n.SetLanguage("en-US")
	nsgotest.Main(m)
}

func TestShellTrayAndHotKeysNavigateSharedUI(t *testing.T) {
	pages := make(chan string, 8)
	requests := make(chan string, 8)
	sendPage := func(page string) {
		requests <- page
		pages <- page
	}
	var desktopShell *shell
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		i18n.Bind(app)
		nsgo.SetMainView(app, func(cx *core.Scope) core.Node {
			return desktopui.App{Model: desktopui.Model{
				History:  &fakeShellHistory{},
				Navigate: pages,
				ReadOnly: true,
			}}.Render(cx)
		})
		desktopShell = newShell(app, settings.Default(), sendPage)
		paused := false
		desktopShell.paused = func() bool { return paused }
		desktopShell.onTogglePause = func() { paused = !paused }
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}), nsgotest.Size(960, 640))

	trays := app.Trays()
	if len(trays) != 1 {
		t.Fatalf("trays = %d, want 1", len(trays))
	}
	if len(trays[0].Icon) == 0 || trays[0].Tooltip != "EcoPaste" {
		t.Fatalf("tray = %+v", trays[0])
	}

	waitPage := func(want string) {
		t.Helper()
		select {
		case got := <-requests:
			if got != want {
				t.Fatalf("page = %q, want %q", got, want)
			}
		case <-time.After(time.Second):
			t.Fatalf("no page request for %q", want)
		}
	}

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

	app.HotKey("alt+c")
	waitPage(desktopui.PageHistory)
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

func TestFocusLossHidesMainWindow(t *testing.T) {
	env := func(lifecycle core.Lifecycle) core.Environment {
		return core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: lifecycle}
	}
	var mainWindow *core.Window
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		i18n.Bind(app)
		var model desktopui.Model
		wireFocusLossHide(app, &model)
		nsgo.SetMainView(app, func(cx *core.Scope) core.Node {
			return desktopui.App{Model: model}.Render(cx)
		})
		mainWindow = app.MainWindow()
	}, nsgotest.Environment(env(core.LifecycleActive)), nsgotest.Size(960, 640))
	if mainWindow == nil {
		t.Fatal("main window was not opened")
	}
	if !mainWindow.Visible() {
		t.Fatal("main window should start visible")
	}
	app.SetEnvironment(env(core.LifecycleInactive))
	app.WaitUntil(time.Second, func() bool { return !mainWindow.Visible() })
	if mainWindow.Visible() {
		t.Fatal("focus loss did not hide the main window")
	}
	app.SetEnvironment(env(core.LifecycleActive))
	mainWindow.Focus()
	app.WaitUntil(time.Second, mainWindow.Visible)
	if !mainWindow.Visible() {
		t.Fatal("focus did not show the main window again")
	}
	app.SetEnvironment(env(core.LifecycleInactive))
	app.WaitUntil(time.Second, func() bool { return !mainWindow.Visible() })
	if mainWindow.Visible() {
		t.Fatal("second focus loss did not hide the main window")
	}
}

func TestOpenDataFolderUsesNSGoOpenFile(t *testing.T) {
	dir := t.TempDir()
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		i18n.Bind(app)
		config := &desktopSettings{dataDir: dir}
		config.openDataDir = func() error { return openFolder(app, dir) }
		nsgo.SetMainView(app, func(cx *core.Scope) core.Node {
			return desktopui.App{Model: desktopui.Model{Settings: config}}.Render(cx)
		})
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive}), nsgotest.Size(960, 640))
	app.Press("id:nav-settings")
	app.WaitFor("id:settings-tab-data", 2*time.Second)
	app.Press("id:settings-tab-data")
	app.WaitFor("id:settings-open-data-dir", 2*time.Second)
	app.Press("id:settings-open-data-dir")
	app.WaitUntil(time.Second, func() bool { return len(app.OpenedFiles) == 1 })
	if len(app.OpenedFiles) != 1 || app.OpenedFiles[0].Path != dir {
		t.Fatalf("opened files = %+v, want %s", app.OpenedFiles, dir)
	}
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

func (*fakeShellHistory) Paste(context.Context, string) error {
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

func (*fakeShellHistory) Updates() <-chan struct{} { return nil }
