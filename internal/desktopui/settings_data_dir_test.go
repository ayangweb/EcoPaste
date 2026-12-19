package desktopui

import (
	"errors"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestSettingsDataDirChangeAndRestoreFlow(t *testing.T) {
	const (
		oldDir = `C:\Old\EcoPasteData\dev`
		newDir = `D:\Data\EcoPasteData\dev`
		defDir = `C:\Default\dev`
	)
	settingsModel := &fakeSettings{
		values: presentation.SettingsValues{Theme: "auto", Language: "en-US", DataDir: oldDir},
	}
	settingsModel.changeDirFn = func(string) {
		settingsModel.values.DataDir = newDir
		settingsModel.values.CanRestoreDataDir = true
	}
	settingsModel.restoreFn = func() {
		settingsModel.values.DataDir = defDir
		settingsModel.values.CanRestoreDataDir = false
	}
	app := startBackupSettings(t, settingsModel)
	if !app.Exists("id:settings-restore-data-dir") {
		t.Fatal("restore default data folder button is missing")
	}
	parent := `D:\Data`
	var pickerStart, pickerTitle string
	app.PickDirectories = func(r nsgotest.DirectoryPick) []core.Directory {
		pickerStart, pickerTitle = r.Start, r.Title
		return []core.Directory{{Path: parent}}
	}

	app.Press("id:settings-change-data-dir")
	requireAlert(t, app, i18n.T(i18n.SettingsChangeDataDirTitle), i18n.T(i18n.SettingsChangeDataDirBody),
		i18n.T(i18n.SettingsMigrateConfirm), i18n.T(i18n.CommonCancel))
	if pickerTitle != i18n.T(i18n.SettingsChooseDataDir) || pickerStart != oldDir {
		t.Fatalf("directory picker = %q start %q", pickerTitle, pickerStart)
	}
	app.Answer(0)
	waitText(t, app, i18n.T(i18n.NoticeDataDirMoved))
	openSettingsInfo(t, app, "settings-info-data-dir", i18n.T(i18n.SettingsDataDirHint))
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("text:" + newDir) })
	closeSettingsInfo(t, app, i18n.T(i18n.SettingsDataDirHint))
	if len(settingsModel.changeDirCalls) != 1 || settingsModel.changeDirCalls[0] != parent {
		t.Fatalf("change calls = %q", settingsModel.changeDirCalls)
	}
	if len(app.Alerts()) != 0 {
		t.Fatalf("unexpected alerts after move: %+v", app.Alerts())
	}

	app.Press("id:settings-restore-data-dir")
	requireAlert(t, app, i18n.T(i18n.SettingsRestoreDirTitle), i18n.T(i18n.SettingsRestoreDirBody),
		i18n.T(i18n.SettingsMigrateConfirm), i18n.T(i18n.CommonCancel))
	app.Answer(0)
	waitText(t, app, i18n.T(i18n.NoticeDataDirRestored))
	openSettingsInfo(t, app, "settings-info-data-dir", i18n.T(i18n.SettingsDataDirHint))
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("text:" + defDir) })
	closeSettingsInfo(t, app, i18n.T(i18n.SettingsDataDirHint))
	if settingsModel.restoreCalls != 1 {
		t.Fatalf("restore calls = %d, want 1", settingsModel.restoreCalls)
	}
}

func TestSettingsDataDirCancelsAndReportsFailure(t *testing.T) {
	settingsModel := &fakeSettings{
		values: presentation.SettingsValues{Theme: "auto", Language: "en-US", DataDir: `C:\Old`, CanRestoreDataDir: true},
	}
	app := startBackupSettings(t, settingsModel)

	// Cancelling the folder picker shows neither a confirmation nor an error.
	app.PickDirectories = func(nsgotest.DirectoryPick) []core.Directory { return nil }
	app.Press("id:settings-change-data-dir")
	app.Settle()
	if len(app.Alerts()) != 0 || len(settingsModel.changeDirCalls) != 0 {
		t.Fatalf("cancelled picker produced alerts=%+v calls=%q", app.Alerts(), settingsModel.changeDirCalls)
	}

	// Cancelling the confirmation leaves the data folder unchanged.
	app.PickDirectories = func(nsgotest.DirectoryPick) []core.Directory {
		return []core.Directory{{Path: `D:\Data`}}
	}
	app.Press("id:settings-change-data-dir")
	requireAlert(t, app, i18n.T(i18n.SettingsChangeDataDirTitle), i18n.T(i18n.SettingsChangeDataDirBody),
		i18n.T(i18n.SettingsMigrateConfirm), i18n.T(i18n.CommonCancel))
	app.Answer(1)
	app.Settle()
	if len(settingsModel.changeDirCalls) != 0 {
		t.Fatalf("cancelled confirmation applied change: %q", settingsModel.changeDirCalls)
	}

	// A failed move is reported as an error toast and does not keep the success notice.
	settingsModel.changeDirErr = errors.New("destination already exists")
	app.Press("id:settings-change-data-dir")
	requireAlert(t, app, i18n.T(i18n.SettingsChangeDataDirTitle), i18n.T(i18n.SettingsChangeDataDirBody),
		i18n.T(i18n.SettingsMigrateConfirm), i18n.T(i18n.CommonCancel))
	app.Answer(0)
	waitText(t, app, i18n.T(i18n.NoticeDataDirMoveFailed))
	waitText(t, app, "destination already exists")
	if app.Exists("text:" + i18n.T(i18n.NoticeDataDirMoved)) {
		t.Fatal("failed move kept a success notice")
	}
	if toast := app.Find("id:" + settingsDataDirNoticeID); toast.Props.Role != core.RoleAlert {
		t.Fatalf("data folder failure toast role = %v, want alert", toast.Props.Role)
	}

	app.Press("id:settings-restore-data-dir")
	requireAlert(t, app, i18n.T(i18n.SettingsRestoreDirTitle), i18n.T(i18n.SettingsRestoreDirBody),
		i18n.T(i18n.SettingsMigrateConfirm), i18n.T(i18n.CommonCancel))
	app.Answer(0)
	waitText(t, app, i18n.T(i18n.NoticeDataDirRestored))
	if settingsModel.restoreCalls != 1 {
		t.Fatalf("restore calls = %d, want 1", settingsModel.restoreCalls)
	}
}

func TestSettingsDataDirShowsLoadingWhileMoving(t *testing.T) {
	release := make(chan struct{})
	settingsModel := &fakeSettings{
		values: presentation.SettingsValues{Theme: "auto", Language: "en-US", DataDir: `C:\Old`},
	}
	settingsModel.changeDirFn = func(string) {
		<-release
		settingsModel.values.DataDir = `D:\Data\EcoPasteData\dev`
	}
	app := startBackupSettings(t, settingsModel)
	app.PickDirectories = func(nsgotest.DirectoryPick) []core.Directory {
		return []core.Directory{{Path: `D:\Data`}}
	}
	app.Press("id:settings-change-data-dir")
	requireAlert(t, app, i18n.T(i18n.SettingsChangeDataDirTitle), i18n.T(i18n.SettingsChangeDataDirBody),
		i18n.T(i18n.SettingsMigrateConfirm), i18n.T(i18n.CommonCancel))
	app.Answer(0)
	waitText(t, app, i18n.T(i18n.NoticeDataDirMoving))
	if !app.Exists("id:" + settingsDataDirNoticeID) {
		t.Fatal("loading toast is missing")
	}
	close(release)
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("text:" + i18n.T(i18n.NoticeDataDirMoved)) })
	app.WaitFor("id:"+settingsDataDirNoticeID+"-close", 2*time.Second)
	openSettingsInfo(t, app, "settings-info-data-dir", i18n.T(i18n.SettingsDataDirHint))
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("text:" + `D:\Data\EcoPasteData\dev`) })
	closeSettingsInfo(t, app, i18n.T(i18n.SettingsDataDirHint))
	if toast := app.Find("id:" + settingsDataDirNoticeID); toast.Props.Role != core.RoleStatus {
		t.Fatalf("data folder success toast role = %v, want status", toast.Props.Role)
	}
}
