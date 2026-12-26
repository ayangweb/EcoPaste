package desktopui

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func startBackupSettings(t *testing.T, settingsModel *fakeSettings) *nsgotest.App {
	t.Helper()
	var app *nsgotest.App
	model := Model{Settings: settingsModel, Version: "2.0.0"}
	model.Post = func(fn func()) { app.Post(fn) }
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(480, 900), nsgotest.PendingAlerts())
	app.WaitFor("id:settings-tab-data", 2*time.Second)
	app.Press("id:settings-tab-data")
	app.WaitFor("id:settings-backup-export", 2*time.Second)
	app.WaitFor("id:settings-backup-import", 2*time.Second)
	return app
}

type alertView struct {
	title   string
	message string
	labels  []string
}

func waitAlert(t *testing.T, app *nsgotest.App) alertView {
	t.Helper()
	var view alertView
	app.WaitUntil(2*time.Second, func() bool {
		alerts := app.Alerts()
		if len(alerts) == 0 {
			return false
		}
		view = alertView{title: alerts[0].Title, message: alerts[0].Message}
		for _, action := range alerts[0].Actions {
			view.labels = append(view.labels, action.Label)
		}
		return true
	})
	if view.title == "" {
		t.Fatal("alert did not appear")
	}
	return view
}

func requireAlert(t *testing.T, app *nsgotest.App, title, message string, labels ...string) {
	t.Helper()
	alert := waitAlert(t, app)
	if alert.title != title || (message != "" && alert.message != message) || !slices.Equal(alert.labels, labels) {
		t.Fatalf("alert = %+v, want title=%q message=%q labels=%q", alert, title, message, labels)
	}
}

func waitText(t *testing.T, app *nsgotest.App, want string) {
	t.Helper()
	app.WaitUntil(2*time.Second, func() bool { return slices.Contains(app.Texts(), want) })
	if !slices.Contains(app.Texts(), want) {
		t.Fatalf("settings view does not show %q; texts: %q", want, app.Texts())
	}
}

func TestSettingsBackupOpensFromSystemFileRequest(t *testing.T) {
	settingsModel := &fakeSettings{
		values:             presentation.SettingsValues{Theme: "auto", Language: "en-US"},
		backupInspectMode:  presentation.BackupModePlain,
		backupImportResult: presentation.BackupImportResult{Action: presentation.BackupImportMerge, Items: 3, Skipped: 1, Resources: 2},
	}
	requests := make(chan string, 2)
	var app *nsgotest.App
	model := Model{Settings: settingsModel, Version: "2.0.0", BackupRequests: requests}
	model.Post = func(fn func()) { app.Post(fn) }
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(480, 900), nsgotest.PendingAlerts())
	app.WaitFor("id:settings-tab-data", 2*time.Second)
	if app.Exists("id:settings-backup-export") {
		t.Fatal("backup section is visible before switching to the data tab")
	}

	backupPath := `C:\Backups\EcoPaste-2026-12-17.ecopastebak`
	requests <- backupPath
	app.WaitFor("id:settings-backup-export", 2*time.Second)
	requireAlert(t, app, i18n.T(i18n.BackupImportTitle), i18n.T(i18n.BackupImportBody),
		i18n.T(i18n.BackupImportMerge), i18n.T(i18n.BackupImportOverwrite), i18n.T(i18n.CommonCancel))
	app.Answer(0)
	app.WaitFor("text:"+i18n.T(i18n.BackupMergedDoneTitle), 2*time.Second)
	waitText(t, app, i18n.Tf(i18n.BackupMergeSummary, int64(3), int64(1), int64(2)))
	if len(settingsModel.backupInspectPaths) != 1 || settingsModel.backupInspectPaths[0] != backupPath {
		t.Fatalf("inspect calls = %q", settingsModel.backupInspectPaths)
	}
	if len(settingsModel.backupImportCalls) != 1 || settingsModel.backupImportCalls[0] != (backupImportCall{path: backupPath, action: presentation.BackupImportMerge}) {
		t.Fatalf("import calls = %+v", settingsModel.backupImportCalls)
	}

	// An encrypted archive opened from the system asks for its password before
	// offering merge or overwrite.
	settingsModel.backupInspectMode = presentation.BackupModeEncrypted
	settingsModel.backupImportResult = presentation.BackupImportResult{Action: presentation.BackupImportOverwrite, Items: 5}
	securePath := `C:\Backups\secure.ecopastebak`
	requests <- securePath
	app.WaitFor("id:settings-backup-password-input", 2*time.Second)
	app.Type("id:settings-backup-password-input", "s3cret\n")
	requireAlert(t, app, i18n.T(i18n.BackupImportTitle), i18n.T(i18n.BackupImportBody),
		i18n.T(i18n.BackupImportMerge), i18n.T(i18n.BackupImportOverwrite), i18n.T(i18n.CommonCancel))
	app.Answer(1)
	requireAlert(t, app, i18n.T(i18n.BackupOverwriteTitle), i18n.T(i18n.BackupOverwriteBody),
		i18n.T(i18n.BackupOverwriteConfirm), i18n.T(i18n.CommonCancel))
	app.Answer(0)
	app.WaitFor("text:"+i18n.T(i18n.BackupOverwrittenTitle), 2*time.Second)
	if len(settingsModel.backupImportCalls) != 2 || settingsModel.backupImportCalls[1] != (backupImportCall{
		path: securePath, password: "s3cret", action: presentation.BackupImportOverwrite,
	}) {
		t.Fatalf("encrypted import calls = %+v", settingsModel.backupImportCalls)
	}
}

func TestBackupImportNoticeWarnsWhenAutostartFails(t *testing.T) {
	notice := backupImportNotice(presentation.BackupImportResult{
		Action: presentation.BackupImportMerge, Items: 2, Skipped: 1, Resources: 3, AutostartError: "denied",
	})
	if notice.kind != backupNoticeWarning || notice.title != i18n.T(i18n.BackupMergedDoneTitle) {
		t.Fatalf("autostart failure notice = %+v", notice)
	}
	want := i18n.Tf(i18n.BackupMergeSummary, int64(2), int64(1), int64(3)) + "\n" + i18n.T(i18n.BackupAutostartFailed) + "denied"
	if notice.message != want {
		t.Fatalf("autostart failure message = %q, want %q", notice.message, want)
	}
	settingsError := backupImportNotice(presentation.BackupImportResult{Action: presentation.BackupImportMerge, SettingsError: "bad patch"})
	if settingsError.kind != backupNoticeWarning || settingsError.title != i18n.T(i18n.BackupMergedNoSettings) || settingsError.message != "bad patch" {
		t.Fatalf("settings failure notice = %+v", settingsError)
	}
	overwritten := backupImportNotice(presentation.BackupImportResult{Action: presentation.BackupImportOverwrite, Items: 4})
	if overwritten.kind != backupNoticeSuccess || overwritten.title != i18n.T(i18n.BackupOverwrittenTitle) ||
		overwritten.message != i18n.Tf(i18n.BackupOverwrittenBody, int64(4)) {
		t.Fatalf("overwrite notice = %+v", overwritten)
	}
	both := backupImportNotice(presentation.BackupImportResult{
		Action: presentation.BackupImportMerge, Items: 2, Skipped: 1, Resources: 3,
		AutostartError: "denied", ShortcutError: "hook denied",
	})
	wantBoth := i18n.Tf(i18n.BackupMergeSummary, int64(2), int64(1), int64(3)) +
		"\n" + i18n.T(i18n.BackupShortcutFailed) + "hook denied" +
		"\n" + i18n.T(i18n.BackupAutostartFailed) + "denied"
	if both.kind != backupNoticeWarning || both.message != wantBoth {
		t.Fatalf("combined failure notice = %+v, want message %q", both, wantBoth)
	}
	overwriteShortcut := backupImportNotice(presentation.BackupImportResult{
		Action: presentation.BackupImportOverwrite, Items: 4, ShortcutError: "hook denied",
	})
	wantOverwriteShortcut := i18n.Tf(i18n.BackupOverwrittenBody, int64(4)) + "\n" + i18n.T(i18n.BackupShortcutFailed) + "hook denied"
	if overwriteShortcut.kind != backupNoticeWarning || overwriteShortcut.message != wantOverwriteShortcut {
		t.Fatalf("overwrite shortcut failure notice = %+v, want message %q", overwriteShortcut, wantOverwriteShortcut)
	}
}

func TestSettingsBackupMatchesMacOSFlow(t *testing.T) {
	settingsModel := &fakeSettings{values: presentation.SettingsValues{Theme: "auto", Language: "en-US"}}
	app := startBackupSettings(t, settingsModel)
	for _, key := range []i18n.Key{
		i18n.SettingsBackupIntro, i18n.SettingsExportBackup, i18n.SettingsImportBackup,
	} {
		waitText(t, app, i18n.T(key))
	}
	revealSettingsInfo(t, app, "settings-info-backup-export", i18n.T(i18n.SettingsExportBackupHint))
	revealSettingsInfo(t, app, "settings-info-backup-import", i18n.T(i18n.SettingsImportBackupHint))

	// Encrypted export asks for a password, saves through the host panel and
	// reports the saved path and counts.
	settingsModel.backupExportResult = presentation.BackupExportResult{
		Saved: true, Path: `C:\Backups\EcoPaste-2026-12-17.ecopastebak`, Items: 7, TotalBytes: 4096,
	}
	app.Press("id:settings-backup-export")
	requireAlert(t, app, i18n.T(i18n.BackupExportTitle), i18n.T(i18n.BackupExportBody),
		i18n.T(i18n.BackupExportEncrypted), i18n.T(i18n.BackupExportPlain), i18n.T(i18n.CommonCancel))
	app.Answer(0)
	app.WaitFor("id:settings-backup-password-input", 2*time.Second)
	app.Type("id:settings-backup-password-input", "s3cret\n")
	app.WaitFor("text:"+i18n.T(i18n.BackupExportedTitle), 2*time.Second)
	waitText(t, app, i18n.Tf(i18n.BackupExportedBody, settingsModel.backupExportResult.Path, int64(7), presentation.FormatBytes(4096)))
	if len(settingsModel.backupExportCalls) != 1 {
		t.Fatalf("export calls = %+v", settingsModel.backupExportCalls)
	}
	if got := settingsModel.backupExportCalls[0]; got.mode != presentation.BackupModeEncrypted || got.password != "s3cret" {
		t.Fatalf("encrypted export call = %+v", got)
	}

	// Cancelling the unencrypted confirmation leaves everything untouched.
	app.Press("id:settings-backup-export")
	requireAlert(t, app, i18n.T(i18n.BackupExportTitle), i18n.T(i18n.BackupExportBody),
		i18n.T(i18n.BackupExportEncrypted), i18n.T(i18n.BackupExportPlain), i18n.T(i18n.CommonCancel))
	app.Answer(1)
	requireAlert(t, app, i18n.T(i18n.BackupUnencryptedTitle), i18n.T(i18n.BackupUnencryptedBody),
		i18n.T(i18n.BackupUnencryptedConfirm), i18n.T(i18n.CommonCancel))
	app.Answer(1)
	app.Settle()
	if len(settingsModel.backupExportCalls) != 1 {
		t.Fatal("cancelled unencrypted export reached the backend")
	}

	// Confirming plain export but cancelling the save dialog clears the busy
	// notice without reporting an error.
	settingsModel.backupExportResult = presentation.BackupExportResult{Saved: false}
	app.Press("id:settings-backup-export")
	requireAlert(t, app, i18n.T(i18n.BackupExportTitle), i18n.T(i18n.BackupExportBody),
		i18n.T(i18n.BackupExportEncrypted), i18n.T(i18n.BackupExportPlain), i18n.T(i18n.CommonCancel))
	app.Answer(1)
	requireAlert(t, app, i18n.T(i18n.BackupUnencryptedTitle), i18n.T(i18n.BackupUnencryptedBody),
		i18n.T(i18n.BackupUnencryptedConfirm), i18n.T(i18n.CommonCancel))
	app.Answer(0)
	app.WaitUntil(2*time.Second, func() bool { return len(settingsModel.backupExportCalls) == 2 })
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:" + settingsBackupNoticeID) })
	if got := settingsModel.backupExportCalls[1]; got.mode != presentation.BackupModePlain || got.password != "" {
		t.Fatalf("plain export call = %+v", got)
	}

	// An empty password becomes a warning instead of starting the export.
	app.Press("id:settings-backup-export")
	requireAlert(t, app, i18n.T(i18n.BackupExportTitle), i18n.T(i18n.BackupExportBody),
		i18n.T(i18n.BackupExportEncrypted), i18n.T(i18n.BackupExportPlain), i18n.T(i18n.CommonCancel))
	app.Answer(0)
	app.WaitFor("id:settings-backup-password-input", 2*time.Second)
	app.Press("id:settings-backup-password-confirm")
	app.WaitFor("text:"+i18n.T(i18n.BackupExportFailed), 2*time.Second)
	waitText(t, app, i18n.T(i18n.BackupPasswordRequired))
	if len(settingsModel.backupExportCalls) != 2 {
		t.Fatal("empty password reached the backend")
	}

	// Backend failures appear as an error toast with their reason.
	settingsModel.backupExportResult = presentation.BackupExportResult{}
	settingsModel.backupExportErr = errors.New("disk full")
	app.Press("id:settings-backup-export")
	requireAlert(t, app, i18n.T(i18n.BackupExportTitle), i18n.T(i18n.BackupExportBody),
		i18n.T(i18n.BackupExportEncrypted), i18n.T(i18n.BackupExportPlain), i18n.T(i18n.CommonCancel))
	app.Answer(0)
	app.WaitFor("id:settings-backup-password-input", 2*time.Second)
	app.Type("id:settings-backup-password-input", "pw\n")
	waitText(t, app, i18n.T(i18n.BackupExportFailed))
	waitText(t, app, "disk full")
	if toast := app.Find("id:" + settingsBackupNoticeID); toast.Props.Role != core.RoleAlert {
		t.Fatalf("backup failure toast role = %v, want alert", toast.Props.Role)
	}
	settingsModel.backupExportErr = nil

	// Importing an encrypted backup asks for its password, offers merge,
	// overwrite and cancel, and reloads the settings after success.
	backupPath := `C:\Backups\older.ecopastebak`
	app.PickFiles = func(nsgotest.FilePick) []core.File {
		return []core.File{{Name: "older.ecopastebak", Path: backupPath}}
	}
	settingsModel.backupInspectMode = presentation.BackupModeEncrypted
	settingsModel.backupImportResult = presentation.BackupImportResult{
		Action: presentation.BackupImportMerge, Items: 3, Skipped: 1, Resources: 2,
	}
	loadsBefore := settingsModel.loadCalls.Load()
	app.Press("id:settings-backup-import")
	app.WaitUntil(2*time.Second, func() bool { return len(app.FilePicks) == 1 })
	pick := app.FilePicks[0]
	if pick.Limit != 1 || pick.Title != i18n.T(i18n.BackupImportPanelTitle) || !slices.Contains(pick.Types, ".ecopastebak") {
		t.Fatalf("backup picker options = %+v", pick)
	}
	app.WaitFor("id:settings-backup-password-input", 2*time.Second)
	app.Type("id:settings-backup-password-input", "pw\n")
	requireAlert(t, app, i18n.T(i18n.BackupImportTitle), i18n.T(i18n.BackupImportBody),
		i18n.T(i18n.BackupImportMerge), i18n.T(i18n.BackupImportOverwrite), i18n.T(i18n.CommonCancel))
	app.Answer(0)
	app.WaitFor("text:"+i18n.T(i18n.BackupMergedDoneTitle), 2*time.Second)
	waitText(t, app, i18n.Tf(i18n.BackupMergeSummary, int64(3), int64(1), int64(2)))
	if got := settingsModel.backupImportCalls[len(settingsModel.backupImportCalls)-1]; got != (backupImportCall{backupPath, "pw", presentation.BackupImportMerge}) {
		t.Fatalf("merge import call = %+v", got)
	}
	if settingsModel.loadCalls.Load() <= loadsBefore {
		t.Fatal("successful import did not reload settings values")
	}

	// A merge whose settings patch fails shows a warning.
	settingsModel.backupInspectMode = presentation.BackupModePlain
	settingsModel.backupImportResult = presentation.BackupImportResult{
		Action: presentation.BackupImportMerge, Items: 1, SettingsError: "invalid setting",
	}
	app.Press("id:settings-backup-import")
	requireAlert(t, app, i18n.T(i18n.BackupImportTitle), i18n.T(i18n.BackupImportBody),
		i18n.T(i18n.BackupImportMerge), i18n.T(i18n.BackupImportOverwrite), i18n.T(i18n.CommonCancel))
	app.Answer(0)
	app.WaitFor("text:"+i18n.T(i18n.BackupMergedNoSettings), 2*time.Second)
	waitText(t, app, "invalid setting")
	if got := settingsModel.backupImportCalls[len(settingsModel.backupImportCalls)-1]; got.action != presentation.BackupImportMerge || got.password != "" {
		t.Fatalf("plain merge call = %+v", got)
	}

	// Overwrite asks for a second destructive confirmation; cancelling it
	// does not import, confirming uses the overwrite action.
	beforeOverwrite := len(settingsModel.backupImportCalls)
	settingsModel.backupImportResult = presentation.BackupImportResult{Action: presentation.BackupImportOverwrite, Items: 5}
	app.Press("id:settings-backup-import")
	requireAlert(t, app, i18n.T(i18n.BackupImportTitle), i18n.T(i18n.BackupImportBody),
		i18n.T(i18n.BackupImportMerge), i18n.T(i18n.BackupImportOverwrite), i18n.T(i18n.CommonCancel))
	app.Answer(1)
	requireAlert(t, app, i18n.T(i18n.BackupOverwriteTitle), i18n.T(i18n.BackupOverwriteBody),
		i18n.T(i18n.BackupOverwriteConfirm), i18n.T(i18n.CommonCancel))
	app.Answer(1)
	app.Settle()
	if len(settingsModel.backupImportCalls) != beforeOverwrite {
		t.Fatal("cancelled overwrite reached the backend")
	}
	app.Press("id:settings-backup-import")
	requireAlert(t, app, i18n.T(i18n.BackupImportTitle), i18n.T(i18n.BackupImportBody),
		i18n.T(i18n.BackupImportMerge), i18n.T(i18n.BackupImportOverwrite), i18n.T(i18n.CommonCancel))
	app.Answer(1)
	requireAlert(t, app, i18n.T(i18n.BackupOverwriteTitle), i18n.T(i18n.BackupOverwriteBody),
		i18n.T(i18n.BackupOverwriteConfirm), i18n.T(i18n.CommonCancel))
	app.Answer(0)
	app.WaitFor("text:"+i18n.T(i18n.BackupOverwrittenTitle), 2*time.Second)
	waitText(t, app, i18n.Tf(i18n.BackupOverwrittenBody, int64(5)))
	if got := settingsModel.backupImportCalls[len(settingsModel.backupImportCalls)-1]; got.action != presentation.BackupImportOverwrite {
		t.Fatalf("overwrite call = %+v", got)
	}

	// Inspect failures appear as an error toast with their reason.
	settingsModel.backupInspectErr = errors.New("not a backup")
	app.Press("id:settings-backup-import")
	waitText(t, app, i18n.T(i18n.BackupImportFailed))
	waitText(t, app, "not a backup")
	settingsModel.backupInspectErr = nil

	// Cancelling the password prompt stops the import without an alert.
	settingsModel.backupInspectMode = presentation.BackupModeEncrypted
	beforeCancel := len(settingsModel.backupImportCalls)
	app.Press("id:settings-backup-import")
	app.WaitFor("id:settings-backup-password-input", 2*time.Second)
	app.Press("id:settings-backup-password-cancel")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:settings-backup-password-input") })
	app.Settle()
	if len(app.Alerts()) != 0 || len(settingsModel.backupImportCalls) != beforeCancel {
		t.Fatal("cancelled password prompt continued the import")
	}

	// Cancelling the file picker leaves the page as it was.
	picksBefore := len(app.FilePicks)
	app.PickFiles = nil
	app.Press("id:settings-backup-import")
	app.WaitUntil(2*time.Second, func() bool { return len(app.FilePicks) == picksBefore+1 })
	app.Settle()
	if len(app.Alerts()) != 0 || len(settingsModel.backupImportCalls) != beforeCancel {
		t.Fatal("cancelled file picker continued the import")
	}
}
