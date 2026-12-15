package app

import (
	"slices"
	"sync"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type permissionFixture struct {
	app       *nsgotest.App
	manager   *permissionManager
	state     macos.PermissionState
	published []macos.PermissionState
	changes   int
	resets    []core.Permission
}

func startPermissionFixture(t *testing.T) *permissionFixture {
	t.Helper()
	f := &permissionFixture{state: macos.PermissionState{
		Accessibility: core.PermissionUnknown, FullDiskAccess: core.PermissionUnknown,
	}}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		f.manager = newPermissionManager(cx, func() { f.changes++ })
		f.manager.backend.reset = func(p core.Permission, done func(error)) func() {
			f.resets = append(f.resets, p)
			done(nil)
			return func() {}
		}
		f.manager.publish = func(state macos.PermissionState) bool {
			f.published = append(f.published, state)
			changed := f.state != state
			f.state = state
			return changed
		}
		return core.View{}
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	return f
}

func TestPermissionRefreshIsPassiveAndPublishesWholeState(t *testing.T) {
	f := startPermissionFixture(t)
	f.app.Permissions[core.PermissionAccessibility] = core.PermissionNotAsked
	f.app.Permissions[core.PermissionFullDiskAccess] = core.PermissionUnknown
	f.app.Advance(permissionRefreshDelay)
	want := macos.PermissionState{Accessibility: core.PermissionNotAsked, FullDiskAccess: core.PermissionUnknown}
	if f.state != want || len(f.published) != 1 || f.changes != 1 {
		t.Fatalf("initial refresh = %+v, publications %v, changes %d", f.state, f.published, f.changes)
	}
	if f.app.Permissions[core.PermissionAccessibility] != core.PermissionNotAsked || len(f.app.PermissionSettings) != 0 || f.app.Guide != "" || len(f.resets) != 0 {
		t.Fatal("passive check requested permission or opened settings")
	}
	f.manager.Refresh()
	f.manager.Refresh()
	f.app.Settle()
	f.app.Advance(permissionRefreshDelay)
	if len(f.published) != 2 || f.changes != 1 {
		t.Fatalf("duplicate refreshes published %d times and signaled %d changes", len(f.published), f.changes)
	}
	f.app.Permissions[core.PermissionAccessibility] = core.PermissionDenied
	f.app.Permissions[core.PermissionFullDiskAccess] = core.PermissionUnavailable
	f.manager.Refresh()
	f.app.Settle()
	f.app.Advance(permissionRefreshDelay)
	if f.state.Accessibility != core.PermissionDenied || f.state.FullDiskAccess != core.PermissionUnavailable || len(f.resets) != 0 {
		t.Fatalf("non-granted states were collapsed: %+v", f.state)
	}
}

func TestPermissionManagerRunsInWindowlessApplicationScope(t *testing.T) {
	var manager *permissionManager
	var published []macos.PermissionState
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		manager = newPermissionManager(cx, nil)
		manager.backend.reset = completePermissionReset
		manager.publish = func(state macos.PermissionState) bool {
			published = append(published, state)
			return true
		}
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Permissions[core.PermissionAccessibility] = core.PermissionNotAsked
	app.PermissionAnswers[core.PermissionAccessibility] = core.PermissionDenied
	app.Permissions[core.PermissionFullDiskAccess] = core.PermissionUnknown
	app.Advance(permissionRefreshDelay)
	want := macos.PermissionState{Accessibility: core.PermissionNotAsked, FullDiskAccess: core.PermissionUnknown}
	if !slices.Equal(published, []macos.PermissionState{want}) || len(app.PermissionSettings) != 0 || app.Guide != "" {
		t.Fatalf("windowless passive refresh = %v, settings %v, guide %q", published, app.PermissionSettings, app.Guide)
	}
	var calls int
	manager.RequestPermission(core.PermissionAccessibility, func(err error) {
		calls++
		if err != nil {
			t.Errorf("windowless permission cancellation returned %v", err)
		}
	})
	app.Settle()
	if app.Guide != core.PermissionAccessibility || calls != 0 ||
		!slices.Equal(app.PermissionSettings, []core.Permission{core.PermissionAccessibility}) {
		t.Fatalf("windowless request = %q, settings %v, callbacks %d", app.Guide, app.PermissionSettings, calls)
	}
	app.CloseGuide()
	app.Advance(permissionRefreshDelay)
	if calls != 1 || app.Guide != "" || len(published) != 2 || published[1] != want {
		t.Fatalf("windowless cancellation = %q, callbacks %d, publications %v", app.Guide, calls, published)
	}
}

func TestPermissionRequestRestartsGuideAndRefreshesOnGrant(t *testing.T) {
	f := startPermissionFixture(t)
	f.app.Permissions[core.PermissionAccessibility] = core.PermissionDenied
	f.app.Permissions[core.PermissionFullDiskAccess] = core.PermissionUnknown
	var results []error
	done := func(err error) { results = append(results, err) }
	f.manager.RequestPermission(core.PermissionAccessibility, done)
	f.app.Settle()
	f.manager.RequestPermission(core.PermissionAccessibility, done)
	f.app.Settle()
	if f.app.Guide != core.PermissionAccessibility || len(results) != 1 || results[0] != nil ||
		!slices.Equal(f.app.PermissionSettings, []core.Permission{core.PermissionAccessibility, core.PermissionAccessibility}) ||
		!slices.Equal(f.resets, []core.Permission{core.PermissionAccessibility, core.PermissionAccessibility}) {
		t.Fatalf("guide = %q, resets %v, settings %v, callbacks %v", f.app.Guide, f.resets, f.app.PermissionSettings, results)
	}
	f.app.GrantPermission(core.PermissionAccessibility)
	if f.app.Guide != "" || len(results) != 2 || results[1] != nil {
		t.Fatalf("grant guide = %q, callbacks %v", f.app.Guide, results)
	}
	f.app.Advance(permissionRefreshDelay)
	if f.state.Accessibility != core.PermissionGranted || f.state.FullDiskAccess != core.PermissionUnknown {
		t.Fatalf("grant snapshot = %+v", f.state)
	}
	f.manager.RequestPermission(core.PermissionAccessibility, done)
	f.app.Settle()
	if len(results) != 3 || results[2] != nil || len(f.app.PermissionSettings) != 3 || len(f.resets) != 3 || f.app.Guide != "" {
		t.Fatalf("already granted request = %v, resets %v, settings %v, guide %q", results, f.resets, f.app.PermissionSettings, f.app.Guide)
	}
}

func TestPermissionRequestReplacesGuideAndAllowsCancellation(t *testing.T) {
	f := startPermissionFixture(t)
	f.app.Permissions[core.PermissionAccessibility] = core.PermissionDenied
	f.app.Permissions[core.PermissionFullDiskAccess] = core.PermissionUnknown
	var ended []core.Permission
	done := func(p core.Permission) func(error) {
		return func(err error) {
			if err != nil {
				t.Errorf("closing %q returned %v", p, err)
			}
			ended = append(ended, p)
		}
	}
	f.manager.RequestPermission(core.PermissionAccessibility, done(core.PermissionAccessibility))
	f.app.Settle()
	f.manager.RequestPermission(core.PermissionFullDiskAccess, done(core.PermissionFullDiskAccess))
	f.app.Settle()
	if f.app.Guide != core.PermissionFullDiskAccess || !slices.Equal(ended, []core.Permission{core.PermissionAccessibility}) {
		t.Fatalf("replacement guide = %q, callbacks %v", f.app.Guide, ended)
	}
	f.app.CloseGuide()
	if !slices.Equal(ended, []core.Permission{core.PermissionAccessibility, core.PermissionFullDiskAccess}) {
		t.Fatalf("close callbacks = %v", ended)
	}
	f.app.Advance(permissionRefreshDelay)
	if f.state.FullDiskAccess != core.PermissionUnknown {
		t.Fatalf("canceling unknown FDA manufactured a grant or denial: %+v", f.state)
	}
}

func TestPermissionRequestReportsSettingsFailure(t *testing.T) {
	f := startPermissionFixture(t)
	f.app.Permissions[core.PermissionAccessibility] = core.PermissionDenied
	f.manager.backend.openSettings = func(_ core.Permission, done func(bool)) { done(false) }
	var result error
	var calls int
	f.manager.RequestPermission(core.PermissionAccessibility, func(err error) { result, calls = err, calls+1 })
	f.app.Settle()
	if calls != 1 || result == nil || result.Error() != i18n.T(i18n.ErrorPermissionSettings) || f.app.Guide != "" {
		t.Fatalf("settings failure = %v (%d callbacks), guide %q", result, calls, f.app.Guide)
	}
}

func TestPermissionRequestDiscardsReplacedStatusAnswers(t *testing.T) {
	f := startPermissionFixture(t)
	var checks []func(core.PermissionStatus)
	f.manager.backend.check = func(_ core.Permission, done func(core.PermissionStatus)) {
		checks = append(checks, done)
	}
	var completed []core.Permission
	for _, permission := range []core.Permission{core.PermissionAccessibility, core.PermissionFullDiskAccess} {
		f.manager.RequestPermission(permission, func(err error) {
			if err != nil {
				t.Errorf("%q action returned %v", permission, err)
			}
			completed = append(completed, permission)
		})
		f.app.Settle()
	}
	checks[0](core.PermissionUnavailable)
	if !slices.Equal(completed, []core.Permission{core.PermissionAccessibility}) || len(f.app.PermissionSettings) != 0 {
		t.Fatalf("stale status answer ran: completed %v, settings %v", completed, f.app.PermissionSettings)
	}
	f.app.Permissions[core.PermissionFullDiskAccess] = core.PermissionDenied
	checks[1](core.PermissionDenied)
	f.app.Settle()
	if f.app.Guide != core.PermissionFullDiskAccess {
		t.Fatalf("active request guide = %q", f.app.Guide)
	}
	f.app.CloseGuide()
	if !slices.Equal(completed, []core.Permission{core.PermissionAccessibility, core.PermissionFullDiskAccess}) {
		t.Fatalf("active request completions = %v", completed)
	}
}

func TestPermissionRequestRejectsUnavailableAndUnsupported(t *testing.T) {
	for _, permission := range []core.Permission{core.PermissionAccessibility, core.PermissionFullDiskAccess, core.PermissionCamera} {
		t.Run(string(permission), func(t *testing.T) {
			f := startPermissionFixture(t)
			f.app.Permissions[permission] = core.PermissionUnavailable
			var result error
			var calls int
			f.manager.RequestPermission(permission, func(err error) { result, calls = err, calls+1 })
			f.app.Settle()
			if calls != 1 || result == nil || result.Error() != i18n.T(i18n.ErrorPermissionUnavailable) ||
				f.app.Guide != "" || len(f.app.PermissionSettings) != 0 {
				t.Fatalf("unavailable request = %v (%d callbacks), guide %q, settings %v", result, calls, f.app.Guide, f.app.PermissionSettings)
			}
			if permission == core.PermissionCamera && len(f.resets) != 0 {
				t.Fatalf("unsupported permission reset %v", f.resets)
			}
		})
	}
	for _, request := range []func(core.Permission, func(error)){
		(&historyModel{}).RequestPermission, (&settingsModel{}).RequestPermission,
	} {
		var result error
		request(core.PermissionAccessibility, func(err error) { result = err })
		if result == nil || result.Error() != i18n.T(i18n.ErrorPermissionUnavailable) {
			t.Fatalf("missing manager = %v", result)
		}
	}
}

func TestPermissionRefreshDiscardsStaleAndDuplicateAnswers(t *testing.T) {
	f := startPermissionFixture(t)
	var checks []func(core.PermissionStatus)
	f.manager.backend.check = func(_ core.Permission, done func(core.PermissionStatus)) { checks = append(checks, done) }
	f.app.Advance(permissionRefreshDelay)
	if len(checks) != 2 {
		t.Fatalf("initial checks = %d", len(checks))
	}
	checks[0](core.PermissionGranted)
	if len(f.published) != 0 {
		t.Fatal("partial snapshot published before the second answer")
	}
	f.manager.Refresh()
	f.app.Settle()
	checks[1](core.PermissionGranted)
	if len(f.published) != 0 {
		t.Fatal("invalidated refresh published during debounce")
	}
	f.app.Advance(permissionRefreshDelay)
	if len(checks) != 4 {
		t.Fatalf("second checks = %d", len(checks))
	}
	checks[3](core.PermissionUnknown)
	checks[2](core.PermissionDenied)
	checks[2](core.PermissionGranted)
	checks[0](core.PermissionGranted)
	checks[1](core.PermissionGranted)
	want := macos.PermissionState{Accessibility: core.PermissionDenied, FullDiskAccess: core.PermissionUnknown}
	if len(f.published) != 1 || f.state != want {
		t.Fatalf("stale answer changed snapshot: %+v, publications %v", f.state, f.published)
	}
}

func TestPermissionRefreshMayBeCalledFromOtherGoroutines(t *testing.T) {
	f := startPermissionFixture(t)
	var workers sync.WaitGroup
	for range 8 {
		workers.Go(f.manager.Refresh)
	}
	workers.Wait()
	f.app.Settle()
	f.app.Advance(permissionRefreshDelay)
	if len(f.published) != 1 || len(f.app.PermissionSettings) != 0 || f.app.Guide != "" || len(f.resets) != 0 {
		t.Fatalf("concurrent refreshes = %v, settings %v, guide %q", f.published, f.app.PermissionSettings, f.app.Guide)
	}
}

func TestPermissionCloseIgnoresPendingAnswersAndActions(t *testing.T) {
	f := startPermissionFixture(t)
	var checks []func(core.PermissionStatus)
	check := f.manager.backend.check
	f.manager.backend.check = func(_ core.Permission, done func(core.PermissionStatus)) { checks = append(checks, done) }
	f.app.Advance(permissionRefreshDelay)
	f.manager.backend.check = check
	f.app.Permissions[core.PermissionAccessibility] = core.PermissionDenied
	var calls int
	f.manager.RequestPermission(core.PermissionAccessibility, func(error) { calls++ })
	f.app.Settle()
	if f.app.Guide != core.PermissionAccessibility {
		t.Fatal("no guide started before shutdown")
	}
	f.manager.Close()
	f.manager.Close()
	f.app.Settle()
	checks[0](core.PermissionGranted)
	checks[1](core.PermissionGranted)
	f.manager.Refresh()
	f.manager.RequestPermission(core.PermissionAccessibility, func(error) { calls++ })
	f.app.Settle()
	f.app.Advance(permissionRefreshDelay)
	if f.app.Guide != "" || calls != 0 || len(f.published) != 0 {
		t.Fatalf("closed manager ran callbacks: guide %q, callbacks %d, publications %v", f.app.Guide, calls, f.published)
	}
}

func TestPermissionManagerStopsWhenOwnerDisappears(t *testing.T) {
	var shown *core.Signal[bool]
	var manager *permissionManager
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		shown = core.NewSignal(cx, true)
		return core.Show{When: shown.Get, Then: func(cx *core.Scope) core.Node {
			manager = newPermissionManager(cx, nil)
			manager.backend.reset = completePermissionReset
			manager.publish = func(macos.PermissionState) bool { return false }
			return core.View{}
		}}
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Permissions[core.PermissionFullDiskAccess] = core.PermissionDenied
	manager.RequestPermission(core.PermissionFullDiskAccess, func(error) { t.Error("disposed owner received a callback") })
	app.Settle()
	if app.Guide != core.PermissionFullDiskAccess {
		t.Fatalf("owner guide = %q", app.Guide)
	}
	shown.Set(false)
	app.Settle()
	if !manager.closed || app.Guide != "" {
		t.Fatalf("owner cleanup closed=%t, guide=%q", manager.closed, app.Guide)
	}
}
