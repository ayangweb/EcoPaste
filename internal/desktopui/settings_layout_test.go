package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// TestSettingsRowsAndButtonsOmitDecorativeIcons keeps the Windows/Linux
// settings window on the macOS layout: card rows lead with their title (no
// icon tile) and action buttons carry only their label.
func TestSettingsRowsAndButtonsOmitDecorativeIcons(t *testing.T) {
	settingsModel := &fakeSettings{values: presentation.SettingsValues{
		Theme: "auto", Language: "en-US", Sort: "updatedAtDesc", DataDir: "C:/data",
	}}
	model := Model{Settings: settingsModel, Version: "2.0.0"}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))

	// formRowPad is the card row's horizontal padding in NSGo's form rows.
	const formRowPad = 12
	pages := []struct {
		tab  string
		rows []i18n.Key
	}{
		{"general", []i18n.Key{i18n.SettingsAutoStart, i18n.ShellShowTrayIcon}},
		{"appearance", []i18n.Key{i18n.SettingsTheme, i18n.SettingsLanguage, i18n.SettingsDensityLevel, i18n.SettingsTimeFormat}},
		{"clipboard", []i18n.Key{i18n.SettingsKeepAllFormats, i18n.SettingsMaxText, i18n.SettingsMaxImage, i18n.SettingsSort, i18n.SettingsRetention, i18n.SettingsMaxCount, i18n.SettingsMaxStorage}},
		{"interaction", []i18n.Key{i18n.SettingsPosition, i18n.SettingsDefaultPinned, i18n.SettingsClearFilters, i18n.SettingsScrollTop, i18n.SettingsClickAction, i18n.SettingsMiddleClickAction, i18n.SettingsMiddleClickOpen, i18n.SettingsCopyThenHide, i18n.SettingsUpdateOnReuse, i18n.SettingsAutoFavorite, i18n.SettingsNoteDisplay, i18n.SettingsCopySound, i18n.SettingsPasteSound}},
		{"shortcuts", []i18n.Key{i18n.SettingsOpenClipboard, i18n.SettingsOpenPreference, i18n.SettingsShortcutPaste, i18n.SettingsShortcutPreview, i18n.SettingsShortcutDelete}},
		{"data", []i18n.Key{i18n.SettingsSecretHandling, i18n.SettingsDeleteConfirm, i18n.SettingsDataDir, i18n.SettingsExportBackup, i18n.SettingsImportBackup}},
	}
	for _, page := range pages {
		if page.tab != "general" {
			app.Press("id:settings-tab-" + page.tab)
		}
		for _, key := range page.rows {
			title := app.WaitFor("text:"+i18n.T(key)+" >> nth=0", 2*time.Second)
			column := title.Parent
			row := column.Parent
			if row == nil || len(row.Children) == 0 || row.Children[0] != column {
				t.Fatalf("%s/%s: title is not the row's first column; row children = %d, want the title column without a leading icon", page.tab, key, len(row.Children))
			}
			if got := float64(column.Frame.Origin.X); got < formRowPad-0.5 || got > formRowPad+0.5 {
				t.Fatalf("%s/%s: title column inset = %v, want %d (no leading icon slot)", page.tab, key, got, formRowPad)
			}
		}
	}

	buttons := []struct {
		id    string
		label i18n.Key
	}{
		{"settings-open-data-dir", i18n.SettingsOpen},
		{"settings-change-data-dir", i18n.SettingsChange},
		{"settings-restore-data-dir", i18n.SettingsRestoreDefault},
		{"settings-backup-export", i18n.SettingsExportBackupAction},
		{"settings-backup-import", i18n.SettingsImportBackupAction},
	}
	for _, spec := range buttons {
		button := app.WaitFor("id:"+spec.id, 2*time.Second)
		if len(button.Children) != 1 || len(button.Children[0].Children) != 1 ||
			button.Children[0].Children[0].Kind != nsgotest.KindText {
			t.Fatalf("%s should carry only its text label without an icon", spec.id)
		}
		app.WaitFor("id:"+spec.id+" >> text:"+i18n.T(spec.label), 2*time.Second)
	}
}

func TestSettingsPagesFollowMacOSLayout(t *testing.T) {
	settingsModel := &fakeSettings{values: presentation.SettingsValues{
		Theme: "auto", Language: "en-US", Sort: "updatedAtDesc", DataDir: "C:/data",
	}}
	model := Model{Settings: settingsModel, Version: "2.0.0"}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))

	app.WaitFor("text:"+i18n.T(i18n.SettingsAutoStart), 2*time.Second)
	app.WaitFor("text:"+i18n.T(i18n.ShellShowTrayIcon), 2*time.Second)
	if app.Exists("text:" + i18n.T(i18n.SettingsCopyThenHide)) {
		t.Fatal("general tab still shows an interaction setting")
	}

	app.Press("id:settings-tab-appearance")
	app.WaitFor("text:"+i18n.T(i18n.SettingsTheme), 2*time.Second)
	app.WaitFor("text:"+i18n.T(i18n.SettingsDensityLevel), 2*time.Second)
	if app.Exists("text:" + i18n.T(i18n.SettingsPosition)) {
		t.Fatal("appearance tab still shows a window setting")
	}

	app.Press("id:settings-tab-clipboard")
	for _, key := range []i18n.Key{
		i18n.SettingsKeepAllFormats, i18n.SettingsMaxText, i18n.SettingsMaxImage,
		i18n.SettingsSort, i18n.SettingsRetention, i18n.SettingsMaxCount, i18n.SettingsMaxStorage,
	} {
		app.WaitFor("text:"+i18n.T(key)+" >> nth=0", 2*time.Second)
	}
	if app.Exists("text:" + i18n.T(i18n.SettingsKeepAllFormatsHint)) {
		t.Fatal("keep all formats hint is still stacked on the page instead of hidden behind the ? button")
	}
	revealSettingsInfo(t, app, "settings-info-keep-all-formats", i18n.T(i18n.SettingsKeepAllFormatsHint))
	if app.Exists("text:" + i18n.T(i18n.SettingsSecretHandling)) {
		t.Fatal("clipboard tab still shows a data setting")
	}

	app.Press("id:settings-tab-interaction")
	for _, key := range []i18n.Key{
		i18n.SettingsPosition, i18n.SettingsDefaultPinned, i18n.SettingsClearFilters, i18n.SettingsScrollTop,
		i18n.SettingsClickAction, i18n.SettingsMiddleClickAction, i18n.SettingsMiddleClickOpen,
		i18n.SettingsCopyThenHide, i18n.SettingsUpdateOnReuse, i18n.SettingsAutoFavorite, i18n.SettingsNoteDisplay,
	} {
		app.WaitFor("text:"+i18n.T(key)+" >> nth=0", 2*time.Second)
	}
	if app.Exists("text:" + i18n.T(i18n.SettingsUpdateOnReuseHint)) {
		t.Fatal("update on reuse hint is still stacked on the page instead of hidden behind the ? button")
	}
	revealSettingsInfo(t, app, "settings-info-update-on-reuse", i18n.T(i18n.SettingsUpdateOnReuseHint))

	app.Press("id:settings-tab-data")
	for _, key := range []i18n.Key{i18n.SettingsSecretHandling, i18n.SettingsDeleteConfirm} {
		app.WaitFor("text:"+i18n.T(key)+" >> nth=0", 2*time.Second)
	}
	app.WaitFor("id:settings-open-data-dir", 2*time.Second)
	if app.Exists("text:" + i18n.T(i18n.SettingsSort)) {
		t.Fatal("data tab still shows a clipboard setting")
	}
}

// TestGeneralSettingsFollowsMacOSSectionOrder keeps the Windows/Linux general
// page in the macOS section order (Startup → System Tray → System Permissions)
// and verifies permissions never move ahead of the tray section.
func TestGeneralSettingsFollowsMacOSSectionOrder(t *testing.T) {
	settingsModel := &fakeSettings{values: presentation.SettingsValues{
		Theme: "auto", Language: "en-US", Sort: "updatedAtDesc",
		AdminLaunchSupported: true,
	}}
	model := Model{Settings: settingsModel, Version: "2.0.0"}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))

	startup := app.WaitFor("text:"+i18n.T(i18n.SettingsStartup), 2*time.Second)
	tray := app.WaitFor("text:"+i18n.T(i18n.SettingsTrayGroup), 2*time.Second)
	permissions := app.WaitFor("text:"+i18n.T(i18n.SettingsPermissionsSystem), 2*time.Second)
	startupY, trayY, permissionsY := absoluteOriginY(startup), absoluteOriginY(tray), absoluteOriginY(permissions)
	if !(startupY < trayY && trayY < permissionsY) {
		t.Fatalf("general section order y = startup %v, tray %v, permissions %v; want startup → tray → permissions",
			startupY, trayY, permissionsY)
	}

	autoStart := app.WaitFor("text:"+i18n.T(i18n.SettingsAutoStart), 2*time.Second)
	trayIcon := app.WaitFor("text:"+i18n.T(i18n.ShellShowTrayIcon), 2*time.Second)
	runAsAdmin := app.WaitFor("text:"+i18n.T(i18n.SettingsRunAsAdmin), 2*time.Second)
	autoStartY, trayIconY, runAsAdminY := absoluteOriginY(autoStart), absoluteOriginY(trayIcon), absoluteOriginY(runAsAdmin)
	if !(autoStartY < trayIconY && trayIconY < runAsAdminY) {
		t.Fatalf("general row order y = autoStart %v, trayIcon %v, runAsAdmin %v; want startup → tray → permissions",
			autoStartY, trayIconY, runAsAdminY)
	}
	for _, key := range []i18n.Key{i18n.SettingsRunAsAdminDetail} {
		if app.Exists("text:" + i18n.T(key)) {
			t.Fatalf("%s should stay hidden behind the ? button instead of being stacked on the page", i18n.T(key))
		}
	}
}

// absoluteOriginY walks the relative layout frames up to the window.
func absoluteOriginY(node *nsgotest.View) float64 {
	var y float64
	for view := node; view != nil; view = view.Parent {
		y += float64(view.Frame.Origin.Y)
	}
	return y
}

func TestClipboardSelectAppliesCaptureAndHistoryLimits(t *testing.T) {
	settingsModel := &fakeSettings{values: presentation.SettingsValues{
		Sort: "updatedAtDesc", Retention: "forever",
	}}
	applied := make(chan struct{}, 2)
	settingsModel.applyFn = func(path string, value any) {
		text, ok := value.(string)
		if !ok {
			return
		}
		switch path {
		case "capture.maxTextMb":
			settingsModel.values.MaxTextMB = 32
			applied <- struct{}{}
		case "history.retention":
			settingsModel.values.Retention = text
			applied <- struct{}{}
		}
	}
	var app *nsgotest.App
	refreshed := make(chan struct{}, 1)
	model := Model{Settings: settingsModel, Version: "2.0.0"}
	model.Post = func(fn func()) {
		app.Post(func() {
			fn()
			select {
			case refreshed <- struct{}{}:
			default:
			}
		})
	}
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))

	app.Press("id:settings-tab-clipboard")
	// Switching to the clipboard tab reloads settings off the UI goroutine and
	// replaces the page values; wait for that to land before opening a select,
	// otherwise the rebuild can close an already-open picker.
	app.WaitUntil(2*time.Second, func() bool {
		select {
		case <-refreshed:
			return true
		default:
			return false
		}
	})
	app.Press("id:settings-capture-maxTextMb")
	app.WaitFor("id:settings-capture-maxTextMb-6", 2*time.Second)
	app.Press("id:settings-capture-maxTextMb-6")
	app.WaitFor("id:settings-capture-maxTextMb >> text:32 MB", 2*time.Second)

	app.Press("id:settings-history-retention")
	app.WaitFor("id:settings-history-retention-4", 2*time.Second)
	app.Press("id:settings-history-retention-4")
	label := i18n.T(i18n.SettingsRetention3Months)
	app.WaitFor("id:settings-history-retention >> text:"+label, 2*time.Second)
	for range 2 {
		waitEvent(t, app, applied)
	}
	if settingsModel.values.MaxTextMB != 32 || settingsModel.values.Retention != "3mo" {
		t.Fatalf("values = %+v, want MaxTextMB 32 and retention 3mo", settingsModel.values)
	}
}
