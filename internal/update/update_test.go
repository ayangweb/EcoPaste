package update

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type recordedNotice struct {
	loading   macos.Notice
	updates   []macos.Notice
	dismissed int
}

func (r *recordedNotice) Update(n macos.Notice) { r.updates = append(r.updates, n) }
func (r *recordedNotice) Dismiss()              { r.dismissed++ }

func recordNotices(t *testing.T) *[]*recordedNotice {
	t.Helper()
	previous := showNotice
	var notices []*recordedNotice
	showNotice = func(n macos.Notice) noticeHandle {
		recorded := &recordedNotice{loading: n}
		notices = append(notices, recorded)
		return recorded
	}
	t.Cleanup(func() { showNotice = previous })
	return &notices
}

func TestCheckNowKeepsOperationIdentityAcrossResultsAndRetries(t *testing.T) {
	notices := recordNotices(t)
	var scope *core.Scope
	app := nsgotest.StartApp(t, func(cx *core.Scope) { scope = cx })
	results := []core.UpdateCheck{
		{Current: "2.0.0"},
		{Err: errors.New("offline")},
		{Current: "2.0.0"},
	}
	wantKinds := []macos.NoticeKind{macos.NoticeSuccess, macos.NoticeError, macos.NoticeSuccess}
	request := 0
	app.Update = func(background bool) core.UpdateCheck {
		if background {
			t.Error("explicit update check ran in the background")
		}
		result := results[request]
		request++
		return result
	}
	for index, kind := range wantKinds {
		scope.Post(func() { CheckNow(scope) })
		app.Settle()
		if len(*notices) != index+1 {
			t.Fatalf("check %d showed %d notices", index, len(*notices))
		}
		notice := (*notices)[index]
		if notice.loading.ID != checkUpdatesNoticeID || notice.loading.Kind != macos.NoticeLoading {
			t.Fatalf("check %d started without stable loading identity: %+v", index, notice.loading)
		}
		if notice.dismissed != 0 || len(notice.updates) != 1 || notice.updates[0].Kind != kind {
			t.Fatalf("check %d replaced its result instead of updating its handle: %+v", index, notice)
		}
	}
}

func TestCheckNowRapidRequestsKeepTheSameOperationIdentity(t *testing.T) {
	notices := recordNotices(t)
	var scope *core.Scope
	app := nsgotest.StartApp(t, func(cx *core.Scope) { scope = cx })
	app.Update = func(bool) core.UpdateCheck { return core.UpdateCheck{Current: "2.0.0"} }
	scope.Post(func() {
		for range 12 {
			CheckNow(scope)
		}
	})
	app.Settle()
	if len(*notices) != 12 || len(app.UpdateChecks) != 12 {
		t.Fatalf("rapid checks: notices=%d, requests=%d", len(*notices), len(app.UpdateChecks))
	}
	for _, notice := range *notices {
		if notice.loading.ID != checkUpdatesNoticeID || notice.dismissed != 0 {
			t.Fatalf("rapid request lost operation identity or completion: %+v", notice)
		}
	}
	for index, notice := range *notices {
		wantUpdates := 0
		if index == len(*notices)-1 {
			wantUpdates = 1
		}
		if len(notice.updates) != wantUpdates {
			t.Fatalf("check %d applied %d results, want %d for the current invocation", index, len(notice.updates), wantUpdates)
		}
	}
}

func captureUpdateChecks(t *testing.T) *[]func(core.UpdateCheck) {
	t.Helper()
	previousCheck, previousConfirm, previousOpen := checkForUpdates, confirmUpdate, openUpdateURL
	var completions []func(core.UpdateCheck)
	checkForUpdates = func(_ *core.Scope, done func(core.UpdateCheck)) {
		completions = append(completions, done)
	}
	t.Cleanup(func() { checkForUpdates, confirmUpdate, openUpdateURL = previousCheck, previousConfirm, previousOpen })
	return &completions
}

func TestCheckNowIgnoresOutOfOrderAvailableResults(t *testing.T) {
	notices := recordNotices(t)
	completions := captureUpdateChecks(t)
	scope := core.NewRoot(core.RootOptions{})
	t.Cleanup(scope.Dispose)
	confirmed := 0
	confirmUpdate = func(string, string, string) bool { confirmed++; return false }
	CheckNow(scope)
	CheckNow(scope)
	(*completions)[0](core.UpdateCheck{Current: "2.0.0", Version: "2.1.0", URL: "https://example.test/update"})
	if confirmed != 0 || len(*notices) != 2 || (*notices)[0].dismissed != 0 || len((*notices)[0].updates) != 0 {
		t.Fatal("an obsolete available result changed feedback or opened its confirmation")
	}
	(*completions)[1](core.UpdateCheck{Current: "2.0.0"})
	if len((*notices)[1].updates) != 1 || (*notices)[1].updates[0].Kind != macos.NoticeSuccess {
		t.Fatal("the current check did not settle after an obsolete result")
	}
}

func TestCheckNowModalRetryCannotOverwriteNewLoading(t *testing.T) {
	for _, phase := range []string{"confirmation", "open"} {
		t.Run(phase, func(t *testing.T) {
			notices := recordNotices(t)
			completions := captureUpdateChecks(t)
			scope := core.NewRoot(core.RootOptions{})
			t.Cleanup(scope.Dispose)
			confirmUpdate = func(string, string, string) bool {
				if phase == "confirmation" {
					CheckNow(scope)
				}
				return true
			}
			opened := 0
			openUpdateURL = func(string) error {
				opened++
				if phase == "open" {
					CheckNow(scope)
				}
				return errors.New("synthetic download destination failure")
			}
			CheckNow(scope)
			(*completions)[0](core.UpdateCheck{Current: "2.0.0", Version: "2.1.0", URL: "https://example.test/update"})
			wantOpened := 0
			if phase == "open" {
				wantOpened = 1
			}
			if opened != wantOpened || len(*notices) != 2 || (*notices)[0].dismissed != 1 ||
				(*notices)[1].loading.Kind != macos.NoticeLoading || len((*notices)[1].updates) != 0 || (*notices)[1].dismissed != 0 {
				t.Fatalf("obsolete %s work replaced the new loading invocation: opened=%d, notices=%+v", phase, opened, *notices)
			}
			(*completions)[1](core.UpdateCheck{Current: "2.0.0"})
			if len((*notices)[1].updates) != 1 || (*notices)[1].updates[0].Kind != macos.NoticeSuccess {
				t.Fatal("the modal retry could not complete its current feedback")
			}
		})
	}
}

func TestCheckNowCancellationClearsOnlyItsOwnFeedback(t *testing.T) {
	for _, phase := range []string{"result", "confirmation", "open"} {
		t.Run(phase, func(t *testing.T) {
			notices := recordNotices(t)
			completions := captureUpdateChecks(t)
			scope := core.NewRoot(core.RootOptions{})
			t.Cleanup(scope.Dispose)
			confirmUpdate = func(string, string, string) bool {
				if phase == "confirmation" {
					scope.Dispose()
				}
				return true
			}
			opened := 0
			openUpdateURL = func(string) error {
				opened++
				scope.Dispose()
				return errors.New("synthetic canceled download destination")
			}
			CheckNow(scope)
			result := core.UpdateCheck{Err: context.Canceled}
			if phase != "result" {
				result = core.UpdateCheck{Current: "2.0.0", Version: "2.1.0", URL: "https://example.test/update"}
			}
			(*completions)[0](result)
			wantOpened := 0
			if phase == "open" {
				wantOpened = 1
			}
			if opened != wantOpened || len(*notices) != 1 || (*notices)[0].dismissed != 1 || len((*notices)[0].updates) != 0 {
				t.Fatalf("canceled %s continued update UI: opened=%d, notices=%+v", phase, opened, *notices)
			}
		})
	}
}

func TestCheckNowCurrentDownloadFailureKeepsOperationIdentity(t *testing.T) {
	notices := recordNotices(t)
	completions := captureUpdateChecks(t)
	scope := core.NewRoot(core.RootOptions{})
	t.Cleanup(scope.Dispose)
	confirmUpdate = func(string, string, string) bool { return true }
	failure := errors.New("synthetic download destination failure")
	openUpdateURL = func(string) error { return failure }
	CheckNow(scope)
	(*completions)[0](core.UpdateCheck{Current: "2.0.0", Version: "2.1.0", URL: "https://example.test/update"})
	if len(*notices) != 2 || (*notices)[0].dismissed != 1 || (*notices)[1].loading.ID != checkUpdatesNoticeID ||
		(*notices)[1].loading.Kind != macos.NoticeError || (*notices)[1].loading.Message != failure.Error() {
		t.Fatal("the current download failure did not retain its operation identity")
	}
}

func TestCheckNowDismissesWhenNativeUpdaterTakesOver(t *testing.T) {
	notices := recordNotices(t)
	var scope *core.Scope
	app := nsgotest.StartApp(t, func(cx *core.Scope) { scope = cx })
	app.Update = func(bool) core.UpdateCheck { return core.UpdateCheck{Shown: true} }
	scope.Post(func() { CheckNow(scope) })
	app.Settle()
	if len(*notices) != 1 || (*notices)[0].dismissed != 1 || len((*notices)[0].updates) != 0 {
		t.Fatalf("native updater handoff left feedback active: %+v", *notices)
	}
}

func TestCheckNowShowsFailureWhenSparkleCannotCheck(t *testing.T) {
	notices := recordNotices(t)
	previousActivate := activateApp
	activateApp = func() {}
	t.Cleanup(func() { activateApp = previousActivate })

	var scope *core.Scope
	app := nsgotest.StartApp(t, func(cx *core.Scope) { scope = cx },
		nsgotest.UpdaterState(core.UpdaterState{Managed: core.UpdaterSelf, NativePreferences: true}))
	app.Update = func(bool) core.UpdateCheck { return core.UpdateCheck{Err: errors.New("offline")} }
	scope.Post(func() { CheckNow(scope) })
	app.Settle()
	if len(*notices) != 1 || (*notices)[0].loading.ID != checkUpdatesNoticeID ||
		(*notices)[0].loading.Kind != macos.NoticeError {
		t.Fatalf("native updater failure did not show one error notice: %+v", *notices)
	}
}

func TestCheckNowExplainsDevelopmentBuildWithoutChecking(t *testing.T) {
	notices := recordNotices(t)
	var scope *core.Scope
	app := nsgotest.StartApp(t, func(cx *core.Scope) { scope = cx },
		nsgotest.UpdaterState(core.UpdaterState{Managed: core.UpdaterDevelopment}))
	app.Update = func(bool) core.UpdateCheck {
		t.Error("development build asked the platform updater")
		return core.UpdateCheck{}
	}
	scope.Post(func() { CheckNow(scope) })
	app.Settle()
	if len(*notices) != 1 || (*notices)[0].loading.Kind != macos.NoticeInfo ||
		(*notices)[0].loading.Title != i18n.T(i18n.UpdateDevelopmentTitle) ||
		(*notices)[0].loading.Message != i18n.T(i18n.UpdateDevelopmentBody) {
		t.Fatalf("development build feedback = %+v, want one development notice", *notices)
	}
	if len(app.UpdateChecks) != 0 {
		t.Fatalf("development build made %d update requests", len(app.UpdateChecks))
	}
}

func TestCheckNowLetsSparkleOwnNativeFeedback(t *testing.T) {
	notices := recordNotices(t)
	activated := 0
	previousActivate := activateApp
	activateApp = func() { activated++ }
	t.Cleanup(func() { activateApp = previousActivate })

	var scope *core.Scope
	app := nsgotest.StartApp(t, func(cx *core.Scope) { scope = cx },
		nsgotest.UpdaterState(core.UpdaterState{Managed: core.UpdaterSelf, NativePreferences: true}))
	app.Update = func(bool) core.UpdateCheck { return core.UpdateCheck{Shown: true} }
	scope.Post(func() { CheckNow(scope) })
	app.Settle()
	if activated != 1 || len(*notices) != 0 {
		t.Fatalf("native Sparkle handoff activated=%d notices=%d, want 1 and 0", activated, len(*notices))
	}
}

func TestDescribeUpdateResult(t *testing.T) {
	i18n.SetLanguage("zh-CN")
	t.Cleanup(func() { i18n.SetLanguage("zh-CN") })

	tests := []struct {
		name        string
		result      core.UpdateCheck
		wantTitle   string
		wantMessage string
	}{
		{
			name:        "failure",
			result:      core.UpdateCheck{Err: errors.New("offline")},
			wantTitle:   i18n.T(i18n.UpdateCheckFailedTitle),
			wantMessage: i18n.T(i18n.UpdateCheckFailedBody),
		},
		{
			name:        "up to date",
			result:      core.UpdateCheck{Current: "2.0.0"},
			wantTitle:   i18n.T(i18n.UpdateUpToDateTitle),
			wantMessage: "2.0.0",
		},
		{
			name:        "available",
			result:      core.UpdateCheck{Current: "2.0.0", Version: "2.1.0"},
			wantTitle:   i18n.T(i18n.UpdateAvailableTitle),
			wantMessage: "2.1.0",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			title, message := Describe(tt.result, "2.0.0")
			if title != tt.wantTitle {
				t.Errorf("title = %q, want %q", title, tt.wantTitle)
			}
			if !strings.Contains(message, tt.wantMessage) {
				t.Errorf("message = %q, want it to contain %q", message, tt.wantMessage)
			}
		})
	}
}
