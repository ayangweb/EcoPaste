//go:build darwin

package macos

import (
	"sync"

	"github.com/ebitengine/purego/objc"
)

var (
	runningAppsObserverOnce  sync.Once
	runningAppsObserverClass objc.Class
	runningAppsObservers     = map[objc.ID]*runningAppsObserver{}
)

type runningAppsObserver struct {
	target objc.ID
	change func()
}

// ObserveRunningApps reports when a regular application launches or quits so
// the source-app settings list can re-check which applications are running.
// The returned function removes observation when the application quits.
func ObserveRunningApps(change func()) func() {
	var observer *runningAppsObserver
	onMain(func() {
		observer = observeRunningApps(change)
	})
	return func() { onMain(observer.close) }
}

func observeRunningApps(change func()) *runningAppsObserver {
	runningAppsObserverOnce.Do(registerRunningAppsObserver)
	observer := &runningAppsObserver{
		target: objc.ID(runningAppsObserverClass).Send(sel("new")),
		change: change,
	}
	runningAppsObservers[observer.target] = observer
	center := objc.ID(class("NSWorkspace")).Send(sel("sharedWorkspace")).Send(sel("notificationCenter"))
	for _, name := range []string{
		"NSWorkspaceDidLaunchApplicationNotification",
		"NSWorkspaceDidTerminateApplicationNotification",
	} {
		center.Send(sel("addObserver:selector:name:object:"), observer.target,
			sel("runningAppsChanged:"), nsString(name), objc.ID(0))
	}
	return observer
}

func registerRunningAppsObserver() {
	var err error
	runningAppsObserverClass, err = objc.RegisterClass("EcoPasteRunningAppsObserver", class("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("runningAppsChanged:"), Fn: func(self objc.ID, _ objc.SEL, note objc.ID) {
			observer := runningAppsObservers[self]
			if observer == nil {
				return
			}
			application := note.Send(sel("userInfo")).Send(sel("objectForKey:"), nsString("NSWorkspaceApplicationKey"))
			if application == 0 || send[int64](application, sel("activationPolicy")) != activationPolicyRegular {
				return
			}
			if observer.change != nil {
				observer.change()
			}
		}},
	})
	if err != nil {
		panic(err)
	}
}

func (o *runningAppsObserver) close() {
	if o.target == 0 {
		return
	}
	objc.ID(class("NSWorkspace")).Send(sel("sharedWorkspace")).Send(sel("notificationCenter")).
		Send(sel("removeObserver:"), o.target)
	delete(runningAppsObservers, o.target)
	o.target.Send(sel("release"))
	o.target = 0
	o.change = nil
}
