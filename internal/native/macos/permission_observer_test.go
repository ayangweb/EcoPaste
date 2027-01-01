//go:build darwin

package macos

import (
	"sync"
	"testing"

	"github.com/ebitengine/purego/objc"
)

var (
	permissionTestApplicationsOnce sync.Once
	permissionSettingsTestClass    objc.Class
	permissionOtherTestClass       objc.Class
)

func permissionTestApplications() (objc.ID, objc.ID) {
	permissionTestApplicationsOnce.Do(func() {
		var err error
		permissionSettingsTestClass, err = objc.RegisterClass("EcoPastePermissionSettingsTestApplication", class("NSObject"), nil, nil,
			[]objc.MethodDef{{Cmd: sel("bundleIdentifier"), Fn: func(objc.ID, objc.SEL) objc.ID {
				return nsString(systemSettingsBundleID)
			}}})
		if err != nil {
			panic(err)
		}
		permissionOtherTestClass, err = objc.RegisterClass("EcoPastePermissionOtherTestApplication", class("NSObject"), nil, nil,
			[]objc.MethodDef{{Cmd: sel("bundleIdentifier"), Fn: func(objc.ID, objc.SEL) objc.ID {
				return nsString("com.example.other")
			}}})
		if err != nil {
			panic(err)
		}
	})
	return objc.ID(permissionSettingsTestClass).Send(sel("new")), objc.ID(permissionOtherTestClass).Send(sel("new"))
}

func postPermissionApplicationNotification(center objc.ID, name string, application objc.ID) {
	info := objc.ID(class("NSDictionary")).Send(sel("dictionaryWithObject:forKey:"), application, nsString("NSWorkspaceApplicationKey"))
	workspace := objc.ID(class("NSWorkspace")).Send(sel("sharedWorkspace"))
	center.Send(sel("postNotificationName:object:userInfo:"), nsString(name), workspace, info)
}

func postPermissionFocusNotification(center objc.ID, name string, window objc.ID) {
	sender := window
	if name == "NSApplicationDidBecomeActiveNotification" {
		sender = objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
	}
	// AppKit observers also receive these broadcasts and require the real sender.
	center.Send(sel("postNotificationName:object:"), nsString(name), sender)
}

func TestPermissionObserverRefreshesAfterSettingsVisits(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		window := newTestDialogWindow(t, CGRect{Size: CGSize{Width: 100, Height: 100}})
		defer window.Send(sel("release"))
		defer window.Send(sel("close"))
		settings, other := permissionTestApplications()
		defer settings.Send(sel("release"))
		defer other.Send(sel("release"))
		refreshes := 0
		observer := observePermissions(func() { refreshes++ })
		defer observer.close()
		// The host's frontmost app must not affect this synthetic lifecycle.
		observer.settingsActive, observer.pending = false, false
		center := objc.ID(class("NSNotificationCenter")).Send(sel("defaultCenter"))
		workspaceCenter := objc.ID(class("NSWorkspace")).Send(sel("sharedWorkspace")).Send(sel("notificationCenter"))
		postWindow := func(name string) {
			postPermissionFocusNotification(center, name, window)
		}
		assertRefreshes := func(stage string, want int) {
			t.Helper()
			if refreshes != want {
				t.Errorf("%s: refreshes=%d, want %d", stage, refreshes, want)
			}
		}
		assertRefreshes("registration", 0)

		postPermissionApplicationNotification(workspaceCenter, "NSWorkspaceDidActivateApplicationNotification", other)
		assertRefreshes("other application", 0)
		if observer.pending || observer.settingsActive {
			t.Error("unrelated application marked permission state dirty")
		}
		postPermissionApplicationNotification(center, "NSWorkspaceDidActivateApplicationNotification", settings)
		assertRefreshes("wrong notification center", 0)
		if observer.pending || observer.settingsActive {
			t.Error("wrong notification center marked permission state dirty")
		}

		postPermissionApplicationNotification(workspaceCenter, "NSWorkspaceDidActivateApplicationNotification", settings)
		if !observer.pending || !observer.settingsActive {
			t.Error("System Settings activation did not mark permission state dirty")
		}
		assertRefreshes("System Settings activation", 0)
		postWindow("NSApplicationDidBecomeActiveNotification")
		assertRefreshes("application return", 1)
		postWindow(windowDidBecomeKey)
		assertRefreshes("key window return", 2)
		postPermissionApplicationNotification(workspaceCenter, "NSWorkspaceDidDeactivateApplicationNotification", settings)
		assertRefreshes("consumed Settings return", 2)
		if observer.pending || observer.settingsActive {
			t.Error("System Settings deactivation did not consume pending refresh")
		}

		postPermissionApplicationNotification(workspaceCenter, "NSWorkspaceDidActivateApplicationNotification", settings)
		postWindow(windowDidBecomeKey)
		assertRefreshes("nonactivating panel return", 3)
		if !observer.settingsActive || observer.pending {
			t.Error("panel return lost the active Settings application or retained dirty state")
		}
		postWindow(windowDidResignKey)
		if !observer.pending {
			t.Error("returning focus to active System Settings did not mark state dirty")
		}
		postWindow(windowDidBecomeKey)
		assertRefreshes("repeated nonactivating panel return", 4)
		postPermissionApplicationNotification(workspaceCenter, "NSWorkspaceDidDeactivateApplicationNotification", settings)
		assertRefreshes("consumed nonactivating return", 4)

		postPermissionApplicationNotification(workspaceCenter, "NSWorkspaceDidActivateApplicationNotification", settings)
		postPermissionApplicationNotification(workspaceCenter, "NSWorkspaceDidDeactivateApplicationNotification", settings)
		assertRefreshes("Settings return to another application", 5)
		postWindow(windowDidResignKey)
		if observer.pending {
			t.Error("resigning outside System Settings marked permission state dirty")
		}
		postWindow("NSApplicationDidBecomeActiveNotification")
		postWindow(windowDidBecomeKey)
		assertRefreshes("focus without Settings visit", 7)
	})
}

func TestPermissionObserverRefreshesAfterSessionReturns(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		refreshes := 0
		observer := observePermissions(func() { refreshes++ })
		defer observer.close()
		center := objc.ID(class("NSNotificationCenter")).Send(sel("defaultCenter"))
		workspaceCenter := objc.ID(class("NSWorkspace")).Send(sel("sharedWorkspace")).Send(sel("notificationCenter"))
		for index, name := range []string{"NSWorkspaceDidWakeNotification", "NSWorkspaceSessionDidBecomeActiveNotification"} {
			center.Send(sel("postNotificationName:object:"), nsString(name), objc.ID(0))
			if refreshes != index {
				t.Errorf("%s on default center triggered refresh", name)
			}
			observer.pending = true
			workspaceCenter.Send(sel("postNotificationName:object:"), nsString(name), objc.ID(0))
			if refreshes != index+1 || observer.pending {
				t.Errorf("%s: refreshes=%d pending=%t", name, refreshes, observer.pending)
			}
		}
	})
}

func TestPermissionObserverCloseRemovesNotificationHandlers(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		window := newTestDialogWindow(t, CGRect{Size: CGSize{Width: 100, Height: 100}})
		defer window.Send(sel("release"))
		defer window.Send(sel("close"))
		settings, other := permissionTestApplications()
		defer settings.Send(sel("release"))
		defer other.Send(sel("release"))
		refreshes := 0
		observer := observePermissions(func() { refreshes++ })
		observer.pending = true
		target := observer.target
		observer.close()
		observer.close()
		if observer.target != 0 || observer.refresh != nil || observer.pending || observer.settingsActive || permissionObservers[target] != nil {
			t.Error("closing observer retained its target, callback, state, or registration")
		}
		center := objc.ID(class("NSNotificationCenter")).Send(sel("defaultCenter"))
		for _, name := range []string{"NSApplicationDidBecomeActiveNotification", windowDidBecomeKey, windowDidResignKey} {
			postPermissionFocusNotification(center, name, window)
		}
		workspaceCenter := objc.ID(class("NSWorkspace")).Send(sel("sharedWorkspace")).Send(sel("notificationCenter"))
		postPermissionApplicationNotification(workspaceCenter, "NSWorkspaceDidActivateApplicationNotification", settings)
		postPermissionApplicationNotification(workspaceCenter, "NSWorkspaceDidDeactivateApplicationNotification", settings)
		for _, name := range []string{"NSWorkspaceDidWakeNotification", "NSWorkspaceSessionDidBecomeActiveNotification"} {
			workspaceCenter.Send(sel("postNotificationName:object:"), nsString(name), objc.ID(0))
		}
		if refreshes != 0 {
			t.Errorf("closed observer still refreshed %d times", refreshes)
		}
	})
}
