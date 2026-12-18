package update

import (
	"errors"
	"slices"
	"testing"

	_ "github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func startApp(t *testing.T, updaterState *core.UpdaterState) (*nsgotest.App, *core.Scope) {
	t.Helper()
	var scope *core.Scope
	options := []nsgotest.Option{nsgotest.Size(320, 120)}
	if updaterState != nil {
		options = append(options, nsgotest.UpdaterState(*updaterState))
	}
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		scope = cx
		cx.SetLocale("zh-CN")
	}, options...)
	return app, scope
}

func TestCheckNowPresentsUpToDateFromBuiltInUpdater(t *testing.T) {
	app, scope := startApp(t, nil)
	requested := []bool{}
	app.Update = func(background bool) core.UpdateCheck {
		requested = append(requested, background)
		return core.UpdateCheck{App: "EcoPaste", Current: "2.0.0"}
	}
	scope.Post(func() { CheckNow(scope) })
	app.Settle()

	alerts := app.Alerts()
	if len(alerts) != 1 || alerts[0].Title != "已是最新版本" ||
		alerts[0].Message != "EcoPaste 2.0.0 是目前最新的版本。" {
		t.Fatalf("alerts = %+v", alerts)
	}
	if !slices.Equal(requested, []bool{false}) {
		t.Fatalf("update requests = %v, want one explicit check", requested)
	}
}

func TestCheckNowOffersUpdateAndOpensItsPage(t *testing.T) {
	app, scope := startApp(t, nil)
	app.Update = func(bool) core.UpdateCheck {
		return core.UpdateCheck{
			App: "EcoPaste", Current: "2.0.0", Version: "2.1.0",
			URL: "https://example.test/eco-paste/2.1.0",
			Releases: []core.UpdateRelease{{
				Version: "2.1.0", Page: "https://example.test/eco-paste/2.1.0",
				Notes: []core.UpdateNotes{{Text: "## 更新内容\n\n- 修复剪贴板问题"}},
			}},
		}
	}
	scope.Post(func() { CheckNow(scope) })
	app.Settle()

	alerts := app.Alerts()
	if len(alerts) != 1 || alerts[0].Title != "EcoPaste 有新版本可用" ||
		alerts[0].Message != "EcoPaste 2.1.0 现已推出，你的版本是 2.0.0。\n\n更新内容\n• 修复剪贴板问题" {
		t.Fatalf("alerts = %+v", alerts)
	}
	if len(alerts[0].Actions) != 2 || alerts[0].Actions[0].Label != "更新" || alerts[0].Actions[1].Label != "稍后" {
		t.Fatalf("actions = %+v", alerts[0].Actions)
	}
	app.Answer(0)
	if !slices.Equal(app.OpenedURLs, []string{"https://example.test/eco-paste/2.1.0"}) {
		t.Fatalf("opened URLs = %v", app.OpenedURLs)
	}
}

func TestCheckNowReportsFailureAndDevelopmentBuild(t *testing.T) {
	t.Run("failure", func(t *testing.T) {
		app, scope := startApp(t, nil)
		app.Update = func(bool) core.UpdateCheck { return core.UpdateCheck{Err: errors.New("offline")} }
		scope.Post(func() { CheckNow(scope) })
		app.Settle()
		alerts := app.Alerts()
		if len(alerts) != 1 || alerts[0].Title != "无法检查更新" ||
			alerts[0].Message != "检查更新时出错，请稍后再试。" {
			t.Fatalf("alerts = %+v", alerts)
		}
	})

	t.Run("development build", func(t *testing.T) {
		app, scope := startApp(t, nil)
		app.Update = func(bool) core.UpdateCheck {
			return core.UpdateCheck{Managed: core.UpdaterDevelopment}
		}
		scope.Post(func() { CheckNow(scope) })
		app.Settle()
		alerts := app.Alerts()
		if len(alerts) != 1 || alerts[0].Title != "无法检查更新" ||
			alerts[0].Message != "这是开发版本，不会自行更新。" {
			t.Fatalf("alerts = %+v", alerts)
		}
	})
}
