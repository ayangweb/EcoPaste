//go:build darwin

package macos

import (
	"sync"

	"github.com/ebitengine/purego/objc"
)

const systemSettingsBundleID = "com.apple.systempreferences"

var (
	permissionObserverOnce  sync.Once
	permissionObserverClass objc.Class
	permissionObservers     = map[objc.ID]*permissionObserver{}
)

type permissionObserver struct {
	target         objc.ID
	settingsActive bool
	pending        bool
	refresh        func()
}

// ObservePermissions signals when application or session activity can reveal a
// permission change, including returns to a nonactivating clipboard panel.
// The returned function removes observation when the application quits.
func ObservePermissions(refresh func()) func() {
	var observer *permissionObserver
	onMain(func() {
		observer = observePermissions(refresh)
	})
	return func() { onMain(observer.close) }
}

func observePermissions(refresh func()) *permissionObserver {
	permissionObserverOnce.Do(registerPermissionObserver)
	workspace := objc.ID(class("NSWorkspace")).Send(sel("sharedWorkspace"))
	front := workspace.Send(sel("frontmostApplication"))
	settingsActive := goString(front.Send(sel("bundleIdentifier"))) == systemSettingsBundleID
	observer := &permissionObserver{
		target:         objc.ID(permissionObserverClass).Send(sel("new")),
		settingsActive: settingsActive,
		pending:        settingsActive,
		refresh:        refresh,
	}
	permissionObservers[observer.target] = observer
	center := objc.ID(class("NSNotificationCenter")).Send(sel("defaultCenter"))
	for _, name := range []string{"NSApplicationDidBecomeActiveNotification", windowDidBecomeKey} {
		center.Send(sel("addObserver:selector:name:object:"), observer.target,
			sel("permissionReturn:"), nsString(name), objc.ID(0))
	}
	center.Send(sel("addObserver:selector:name:object:"), observer.target,
		sel("permissionWindowResigned:"), nsString(windowDidResignKey), objc.ID(0))
	workspaceCenter := workspace.Send(sel("notificationCenter"))
	for _, name := range []string{"NSWorkspaceDidActivateApplicationNotification", "NSWorkspaceDidDeactivateApplicationNotification"} {
		workspaceCenter.Send(sel("addObserver:selector:name:object:"), observer.target,
			sel("permissionSettingsChanged:"), nsString(name), objc.ID(0))
	}
	for _, name := range []string{"NSWorkspaceDidWakeNotification", "NSWorkspaceSessionDidBecomeActiveNotification"} {
		workspaceCenter.Send(sel("addObserver:selector:name:object:"), observer.target,
			sel("permissionReturn:"), nsString(name), objc.ID(0))
	}
	return observer
}

func registerPermissionObserver() {
	var err error
	permissionObserverClass, err = objc.RegisterClass("EcoPastePermissionObserver", class("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("permissionReturn:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
			if observer := permissionObservers[self]; observer != nil {
				// TCC can also change outside System Settings, for example via MDM.
				observer.signalRefresh()
			}
		}},
		{Cmd: sel("permissionWindowResigned:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
			if observer := permissionObservers[self]; observer != nil && observer.settingsActive {
				// A nonactivating panel can return focus without switching apps.
				observer.pending = true
			}
		}},
		{Cmd: sel("permissionSettingsChanged:"), Fn: permissionSettingsChanged},
	})
	if err != nil {
		panic(err)
	}
}

func permissionSettingsChanged(self objc.ID, _ objc.SEL, note objc.ID) {
	observer := permissionObservers[self]
	if observer == nil {
		return
	}
	application := note.Send(sel("userInfo")).Send(sel("objectForKey:"), nsString("NSWorkspaceApplicationKey"))
	if goString(application.Send(sel("bundleIdentifier"))) != systemSettingsBundleID {
		return
	}
	observer.settingsActive = goString(note.Send(sel("name"))) == "NSWorkspaceDidActivateApplicationNotification"
	if observer.settingsActive {
		observer.pending = true
		return
	}
	observer.refreshPending()
}

func (o *permissionObserver) refreshPending() {
	if !o.pending {
		return
	}
	o.signalRefresh()
}

func (o *permissionObserver) signalRefresh() {
	o.pending = false
	if o.refresh != nil {
		o.refresh()
	}
}

func (o *permissionObserver) close() {
	if o.target == 0 {
		return
	}
	objc.ID(class("NSNotificationCenter")).Send(sel("defaultCenter")).Send(sel("removeObserver:"), o.target)
	objc.ID(class("NSWorkspace")).Send(sel("sharedWorkspace")).Send(sel("notificationCenter")).
		Send(sel("removeObserver:"), o.target)
	delete(permissionObservers, o.target)
	o.target.Send(sel("release"))
	o.target = 0
	o.pending = false
	o.settingsActive = false
	o.refresh = nil
}
