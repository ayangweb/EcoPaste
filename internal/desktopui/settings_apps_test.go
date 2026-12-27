package desktopui

import (
	"fmt"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

func waitRuleCheckbox(t *testing.T, app *nsgotest.App, id string, checked, disabled bool) {
	t.Helper()
	app.WaitUntil(2*time.Second, func() bool {
		views := app.Query("id:" + id)
		if len(views) != 1 {
			return false
		}
		return views[0].Props.Checked == checked && views[0].Props.Disabled == disabled
	})
}

func TestSettingsSourceAppsRulesPopoverCombinesRules(t *testing.T) {
	settingsModel := &fakeSettings{values: presentation.SettingsValues{
		Sort: "updatedAtDesc", Retention: "forever",
		Apps: []presentation.SettingsApp{
			{ID: `C:\Apps\Notepad.exe`, Name: "Notepad", IconPath: writePanelFileIcon(t), Mode: sourceapp.ModeBlockCapture},
			{ID: `C:\Apps\Terminal.exe`, Name: "Terminal", Mode: sourceapp.ModeAllowed},
		},
	}}
	applied := make(chan presentation.SettingsAppSelection, 8)
	settingsModel.applyFn = func(path string, value any) {
		if path != presentation.SourceAppModePath {
			return
		}
		selection, ok := value.(presentation.SettingsAppSelection)
		if !ok {
			return
		}
		applied <- selection
		for i := range settingsModel.values.Apps {
			if settingsModel.values.Apps[i].ID == selection.ID {
				settingsModel.values.Apps[i].Mode = selection.Mode
			}
		}
	}
	var app *nsgotest.App
	model := Model{Settings: settingsModel, Version: "2.0.0"}
	model.Post = func(fn func()) { app.Post(fn) }
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))

	app.Press("id:settings-tab-clipboard")
	app.WaitFor("text:"+i18n.T(i18n.SettingsAppsSection), 2*time.Second)
	revealSettingsInfo(t, app, "settings-info-apps", i18n.T(i18n.SettingsAppsIntroWindows))
	app.WaitFor("text:Notepad", 2*time.Second)
	app.WaitFor("text:Terminal", 2*time.Second)
	assertNoIconBackdrop(t, app.WaitFor(`id:settings-source-icon-C:\Apps\Notepad.exe`, 2*time.Second))

	trigger := app.WaitFor("id:settings-app-rules-0", 2*time.Second)
	if trigger.Props.Role != core.RoleButton || trigger.Props.Expanded {
		t.Fatalf("rule trigger role/expanded = %v/%v, want button/collapsed", trigger.Props.Role, trigger.Props.Expanded)
	}
	field := app.WaitFor("id:settings-app-select-0", 2*time.Second)
	if field.Props.Role != core.RoleCombobox {
		t.Fatalf("rule select role = %v, want combobox", field.Props.Role)
	}
	if got, want := float64(field.Frame.Size.Height), float64(ui.SizeDefault.Height()); got != want {
		t.Fatalf("rule select height = %v, want native %v", got, want)
	}
	if !app.Exists("id:settings-app-select-0 >> text:" + i18n.T(i18n.SettingsAppModeBlockCapture)) {
		t.Fatal("rule select field does not show the current rule summary")
	}

	theme := core.DefaultTheme()
	app.Hover("id:settings-app-rules-0")
	app.WaitUntil(2*time.Second, func() bool {
		return app.Find("id:settings-app-select-state-0").Style.Background == theme.Light.SurfaceHover
	})
	if got := app.Find("id:settings-app-select-state-0").Style.Background; got != theme.Light.SurfaceHover {
		t.Fatalf("hovered select background = %v, want native SurfaceHover %v", got, theme.Light.SurfaceHover)
	}
	app.HoverOut()
	app.WaitUntil(2*time.Second, func() bool {
		return app.Find("id:settings-app-select-state-0").Style.Background == 0
	})

	app.Press("id:settings-app-rules-0")
	if layer := app.Find("id:settings-app-select-state-0"); layer.Style.BorderWidth != 0 {
		t.Fatalf("state layer border width = %v, want 0", layer.Style.BorderWidth)
	}
	if !app.Find("id:settings-app-rules-0").Props.Expanded {
		t.Fatal("pressing the select trigger did not expand the rule panel")
	}
	waitRuleCheckbox(t, app, "settings-app-rule-0-blockCapture", true, false)
	waitRuleCheckbox(t, app, "settings-app-rule-0-copyPlain", false, true)
	waitRuleCheckbox(t, app, "settings-app-rule-0-skipSensitive", false, true)
	app.WaitFor("text:"+i18n.T(i18n.SettingsAppRuleCaptureConflict), 2*time.Second)

	nodeID := func(selector string) string { return fmt.Sprint(app.Find(selector).ID) }
	rowIDs := map[string]string{
		"row-0":    nodeID("id:settings-app-row-0"),
		"row-1":    nodeID("id:settings-app-row-1"),
		"icon-0":   nodeID(`id:settings-source-icon-C:\Apps\Notepad.exe`),
		"select-1": nodeID("id:settings-app-select-1"),
		"rule-box": nodeID("id:settings-app-rule-0-blockCapture"),
	}
	app.Press("id:settings-app-rule-0-blockCapture")
	app.WaitFor("id:settings-app-rules-0 >> text:"+i18n.T(i18n.SettingsAppModeAllowed), 2*time.Second)
	waitRuleCheckbox(t, app, "settings-app-rule-0-copyPlain", false, false)
	app.WaitFor("text:"+i18n.T(i18n.SettingsAppRulePopoverHelp), 2*time.Second)
	for name, want := range rowIDs {
		var got string
		switch name {
		case "row-0":
			got = nodeID("id:settings-app-row-0")
		case "row-1":
			got = nodeID("id:settings-app-row-1")
		case "icon-0":
			got = nodeID(`id:settings-source-icon-C:\Apps\Notepad.exe`)
		case "select-1":
			got = nodeID("id:settings-app-select-1")
		case "rule-box":
			got = nodeID("id:settings-app-rule-0-blockCapture")
		}
		if got != want {
			t.Fatalf("%s node was rebuilt after toggling one rule: id %s -> %s", name, want, got)
		}
	}

	app.Press("id:settings-app-rule-0-copyPlain")
	waitRuleCheckbox(t, app, "settings-app-rule-0-copyPlain", true, false)
	app.WaitFor("id:settings-app-rules-0 >> text:"+i18n.T(i18n.SettingsAppModeCopyPlain), 2*time.Second)

	app.Press("id:settings-app-rule-0-pastePlain")
	wantSummary := i18n.Tf(i18n.SettingsAppRuleCount, 2)
	app.WaitFor("id:settings-app-rules-0 >> text:"+wantSummary, 2*time.Second)

	want := sourceapp.ModeCopyPlain | sourceapp.ModePastePlain
	// Rule changes apply one at a time: each completion posts back to the app
	// loop before the next queued change starts, so wait through the app so
	// those posts run instead of blocking on the channel alone.
	app.WaitUntil(5*time.Second, func() bool { return len(applied) >= 3 })
	for i := 0; i < 3; i++ {
		selection := <-applied
		if i == 2 && (selection.ID != `C:\Apps\Notepad.exe` || selection.Name != "Notepad" || selection.Mode != want) {
			t.Fatalf("last selection = %+v, want Notepad mode %v", selection, want)
		}
	}
	if len(applied) != 0 {
		t.Fatalf("unexpected extra selections: %d", len(applied))
	}
	for _, path := range settingsModel.applied {
		if path != presentation.SourceAppModePath {
			t.Fatalf("unexpected applied path %q", path)
		}
	}
}
