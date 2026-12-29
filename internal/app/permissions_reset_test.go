package app

import (
	"errors"
	"slices"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func completePermissionReset(_ core.Permission, done func(error)) func() {
	done(nil)
	return func() {}
}

func TestPermissionRequestChecksThenResetsDeniedBeforeOpening(t *testing.T) {
	for _, permission := range []core.Permission{core.PermissionAccessibility, core.PermissionFullDiskAccess} {
		t.Run(string(permission), func(t *testing.T) {
			f := startPermissionFixture(t)
			f.app.Permissions[permission] = core.PermissionDenied
			var order []string
			var resetDone func(error)
			f.manager.backend.reset = func(p core.Permission, done func(error)) func() {
				if p != permission {
					t.Fatalf("reset permission = %q, want %q", p, permission)
				}
				order = append(order, "reset")
				resetDone = done
				return func() {}
			}
			check, open, guide := f.manager.backend.check, f.manager.backend.openSettings, f.manager.backend.guide
			f.manager.backend.check = func(p core.Permission, done func(core.PermissionStatus)) {
				order = append(order, "check")
				check(p, done)
			}
			f.manager.backend.openSettings = func(p core.Permission, done func(bool)) {
				order = append(order, "open")
				open(p, done)
			}
			f.manager.backend.guide = func(p core.Permission, done func(core.PermissionStatus)) func() {
				order = append(order, "guide")
				return guide(p, done)
			}
			var completions int
			f.manager.RequestPermission(permission, func(err error) {
				completions++
				if err != nil {
					t.Errorf("permission request returned %v", err)
				}
			})
			f.app.Settle()
			if !slices.Equal(order, []string{"check", "reset"}) || completions != 0 || len(f.app.PermissionSettings) != 0 || f.app.Guide != "" {
				t.Fatalf("pending reset advanced: order %v, completions %d, settings %v, guide %q", order, completions, f.app.PermissionSettings, f.app.Guide)
			}
			resetDone(nil)
			f.app.Settle()
			if !slices.Equal(order, []string{"check", "reset", "open", "guide"}) || f.app.Guide != permission || completions != 0 {
				t.Fatalf("reset success order = %v, guide %q, completions %d", order, f.app.Guide, completions)
			}
			f.app.CloseGuide()
			if completions != 1 {
				t.Fatalf("guide completions = %d", completions)
			}
		})
	}
}

func TestPermissionResetFailureStopsAuthorizationAndRefreshes(t *testing.T) {
	f := startPermissionFixture(t)
	f.app.Permissions[core.PermissionAccessibility] = core.PermissionDenied
	f.app.Advance(permissionRefreshDelay)
	f.manager.backend.reset = func(_ core.Permission, done func(error)) func() {
		f.app.Permissions[core.PermissionAccessibility] = core.PermissionGranted
		done(errors.New("reset command failed"))
		return func() {}
	}
	f.manager.backend.openSettings = func(core.Permission, func(bool)) { t.Error("opened settings after failed reset") }
	var result error
	var calls int
	f.manager.RequestPermission(core.PermissionAccessibility, func(err error) { result, calls = err, calls+1 })
	f.app.Settle()
	if calls != 1 || result == nil || result.Error() != i18n.T(i18n.ErrorPermissionReset) || len(f.app.PermissionSettings) != 0 || f.app.Guide != "" {
		t.Fatalf("reset failure = %v (%d calls), settings %v, guide %q", result, calls, f.app.PermissionSettings, f.app.Guide)
	}
	f.app.Advance(permissionRefreshDelay)
	if f.state.Accessibility != core.PermissionGranted {
		t.Fatalf("reset failure did not refresh state: %+v", f.state)
	}
}

func TestPermissionActionsOpenSettingsWithoutPrompting(t *testing.T) {
	for _, permission := range []core.Permission{core.PermissionAccessibility, core.PermissionFullDiskAccess} {
		for _, status := range []core.PermissionStatus{core.PermissionNotAsked, core.PermissionDenied, core.PermissionGranted, core.PermissionUnknown} {
			t.Run(string(permission)+"/"+status.String(), func(t *testing.T) {
				f := startPermissionFixture(t)
				f.app.Permissions[permission] = status
				// A system prompt would consume this answer and change NotAsked to Granted.
				f.app.PermissionAnswers[permission] = core.PermissionGranted
				var completed int
				for range 2 {
					f.manager.RequestPermission(permission, func(err error) {
						if err != nil {
							t.Errorf("authorization returned %v", err)
						}
						completed++
					})
					f.app.Settle()
					if got := f.app.Permissions[permission]; got != status {
						t.Fatalf("authorization prompted or changed status: got %v, want %v", got, status)
					}
				}
				wantSettings := []core.Permission{permission, permission}
				var wantResets []core.Permission
				if status == core.PermissionDenied {
					wantResets = []core.Permission{permission, permission}
				}
				wantGuide := permission
				if status.Allowed() {
					wantGuide = ""
				}
				if !slices.Equal(f.resets, wantResets) || !slices.Equal(f.app.PermissionSettings, wantSettings) || f.app.Guide != wantGuide {
					t.Fatalf("actions resets %v, settings %v, guide %q", f.resets, f.app.PermissionSettings, f.app.Guide)
				}
				if wantGuide != "" {
					f.app.CloseGuide()
				}
				if completed != 2 {
					t.Fatalf("authorization completions = %d", completed)
				}
			})
		}
	}
}

func TestPermissionNewActionsCancelResetAndIgnoreItsLateAnswer(t *testing.T) {
	for _, second := range []core.Permission{core.PermissionAccessibility, core.PermissionFullDiskAccess} {
		t.Run(string(second), func(t *testing.T) {
			f := startPermissionFixture(t)
			f.app.Permissions[core.PermissionAccessibility] = core.PermissionDenied
			f.app.Permissions[core.PermissionFullDiskAccess] = core.PermissionDenied
			var resets []core.Permission
			var pending []func(error)
			var canceled []core.Permission
			f.manager.backend.reset = func(p core.Permission, done func(error)) func() {
				resets = append(resets, p)
				pending = append(pending, done)
				return func() { canceled = append(canceled, p) }
			}
			var ended []core.Permission
			for _, p := range []core.Permission{core.PermissionAccessibility, second} {
				f.manager.RequestPermission(p, func(err error) {
					if err != nil {
						t.Errorf("superseded action returned %v", err)
					}
					ended = append(ended, p)
				})
				f.app.Settle()
			}
			if !slices.Equal(resets, []core.Permission{core.PermissionAccessibility, second}) ||
				!slices.Equal(canceled, []core.Permission{core.PermissionAccessibility}) ||
				!slices.Equal(ended, []core.Permission{core.PermissionAccessibility}) {
				t.Fatalf("replacement resets %v, canceled %v, callbacks %v", resets, canceled, ended)
			}
			pending[0](nil)
			f.app.Settle()
			if len(f.app.PermissionSettings) != 0 || f.app.Guide != "" {
				t.Fatal("superseded reset answer opened settings")
			}
			pending[1](nil)
			f.app.Settle()
			if !slices.Equal(f.app.PermissionSettings, []core.Permission{second}) || f.app.Guide != second {
				t.Fatalf("latest reset settings %v, guide %q", f.app.PermissionSettings, f.app.Guide)
			}
			f.app.CloseGuide()
			if !slices.Equal(ended, []core.Permission{core.PermissionAccessibility, second}) {
				t.Fatalf("latest action callbacks = %v", ended)
			}
		})
	}
}

func TestPermissionCloseCancelsPendingReset(t *testing.T) {
	f := startPermissionFixture(t)
	f.app.Permissions[core.PermissionAccessibility] = core.PermissionDenied
	var pending func(error)
	var canceled, completed int
	f.manager.backend.reset = func(_ core.Permission, done func(error)) func() {
		pending = done
		return func() { canceled++ }
	}
	f.manager.RequestPermission(core.PermissionAccessibility, func(error) { completed++ })
	f.app.Settle()
	f.manager.Close()
	f.manager.Close()
	pending(nil)
	f.app.Settle()
	if canceled != 1 || completed != 0 || len(f.app.PermissionSettings) != 0 || f.app.Guide != "" {
		t.Fatalf("closed reset canceled %d, completions %d, settings %v, guide %q", canceled, completed, f.app.PermissionSettings, f.app.Guide)
	}
}

func TestPermissionOwnerDisposalCancelsPendingReset(t *testing.T) {
	var shown *core.Signal[bool]
	var manager *permissionManager
	var pending func(error)
	var canceled int
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		shown = core.NewSignal(cx, true)
		return core.Show{When: shown.Get, Then: func(cx *core.Scope) core.Node {
			manager = newPermissionManager(cx, nil)
			manager.publish = func(macos.PermissionState) bool { return false }
			manager.backend.reset = func(_ core.Permission, done func(error)) func() {
				pending = done
				return func() { canceled++ }
			}
			return core.View{}
		}}
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Permissions[core.PermissionFullDiskAccess] = core.PermissionDenied
	manager.RequestPermission(core.PermissionFullDiskAccess, func(error) { t.Error("disposed owner received completion") })
	app.Settle()
	shown.Set(false)
	app.Settle()
	pending(nil)
	app.Settle()
	if !manager.closed || canceled != 1 || len(app.PermissionSettings) != 0 || app.Guide != "" {
		t.Fatalf("disposed reset closed %t, canceled %d, settings %v, guide %q", manager.closed, canceled, app.PermissionSettings, app.Guide)
	}
}
