package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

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
		i18n.SettingsMaxText, i18n.SettingsMaxImage,
		i18n.SettingsSort, i18n.SettingsRetention, i18n.SettingsMaxCount, i18n.SettingsMaxStorage,
	} {
		app.WaitFor("text:"+i18n.T(key)+" >> nth=0", 2*time.Second)
	}
	if app.Exists("text:" + i18n.T(i18n.SettingsSecretHandling)) {
		t.Fatal("clipboard tab still shows a data setting")
	}

	app.Press("id:settings-tab-interaction")
	for _, key := range []i18n.Key{
		i18n.SettingsPosition, i18n.SettingsClearFilters, i18n.SettingsScrollTop,
		i18n.SettingsClickAction, i18n.SettingsCopyThenHide, i18n.SettingsAutoFavorite, i18n.SettingsShowOriginal,
	} {
		app.WaitFor("text:"+i18n.T(key)+" >> nth=0", 2*time.Second)
	}

	app.Press("id:settings-tab-data")
	for _, key := range []i18n.Key{i18n.SettingsSecretHandling, i18n.SettingsDeleteConfirm} {
		app.WaitFor("text:"+i18n.T(key)+" >> nth=0", 2*time.Second)
	}
	app.WaitFor("id:settings-open-data-dir", 2*time.Second)
	if app.Exists("text:" + i18n.T(i18n.SettingsSort)) {
		t.Fatal("data tab still shows a clipboard setting")
	}
}

func TestClipboardSelectAppliesCaptureAndHistoryLimits(t *testing.T) {
	settingsModel := &fakeSettings{values: presentation.SettingsValues{
		Sort: "updatedAtDesc", Retention: "forever",
	}}
	settingsModel.applyFn = func(path string, value any) {
		text, ok := value.(string)
		if !ok {
			return
		}
		switch path {
		case "capture.maxTextMb":
			settingsModel.values.MaxTextMB = 32
		case "history.retention":
			settingsModel.values.Retention = text
		}
	}
	var app *nsgotest.App
	model := Model{Settings: settingsModel, Version: "2.0.0"}
	model.Post = func(fn func()) { app.Post(fn) }
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))

	app.Press("id:settings-tab-clipboard")
	app.Press("id:settings-capture-maxTextMb")
	app.WaitFor("id:settings-capture-maxTextMb-6", 2*time.Second)
	app.Press("id:settings-capture-maxTextMb-6")
	app.WaitFor("id:settings-capture-maxTextMb >> text:32 MB", 2*time.Second)

	app.Press("id:settings-history-retention")
	app.WaitFor("id:settings-history-retention-4", 2*time.Second)
	app.Press("id:settings-history-retention-4")
	label := i18n.T(i18n.SettingsRetention3Months)
	app.WaitFor("id:settings-history-retention >> text:"+label, 2*time.Second)
	if settingsModel.values.MaxTextMB != 32 || settingsModel.values.Retention != "3mo" {
		t.Fatalf("values = %+v, want MaxTextMB 32 and retention 3mo", settingsModel.values)
	}
}
