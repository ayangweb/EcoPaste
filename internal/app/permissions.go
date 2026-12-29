package app

import (
	"log/slog"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

const permissionRefreshDelay = 80 * time.Millisecond

type permissionBackend struct {
	check        func(core.Permission, func(core.PermissionStatus))
	reset        func(core.Permission, func(error)) func()
	openSettings func(core.Permission, func(bool))
	guide        func(core.Permission, func(core.PermissionStatus)) func()
}

type permissionAction struct {
	permission  core.Permission
	done        func(error)
	cancelReset func()
	stop        func()
}

// permissionManager coordinates the app's two permission flows. Passive
// refreshes never reset a grant or ask for permission.
type permissionManager struct {
	cx          *core.Scope
	backend     permissionBackend
	publish     func(macos.PermissionState) bool
	changed     func()
	closed      bool
	generation  uint64
	stopRefresh func() bool
	action      *permissionAction
}

func newPermissionManager(cx *core.Scope, changed func()) *permissionManager {
	m := &permissionManager{
		cx: cx, publish: macos.SetPermissionState, changed: changed,
		backend: permissionBackend{
			check: cx.PermissionStatus, reset: newPermissionReset(cx, macos.ResetPermission),
			openSettings: cx.OpenPermissionSettings,
			guide: func(p core.Permission, done func(core.PermissionStatus)) func() {
				return desktop.GuidePermission(cx, p, desktop.GuideOptions{Name: "EcoPaste"}, done)
			},
		},
	}
	cx.Cleanup(m.Close)
	m.Refresh()
	return m
}

// Refresh may be called by AppKit notifications on any goroutine. A new refresh
// invalidates both pending answers so the UI never publishes a mixed snapshot.
func (m *permissionManager) Refresh() {
	if m == nil {
		return
	}
	m.cx.Post(func() {
		if m.closed {
			return
		}
		m.generation++
		generation := m.generation
		if m.stopRefresh != nil {
			m.stopRefresh()
		}
		m.stopRefresh = m.cx.AfterFunc(permissionRefreshDelay, func() {
			m.stopRefresh = nil
			m.refresh(generation)
		})
	})
}

func (m *permissionManager) refresh(generation uint64) {
	state := macos.PermissionState{
		Accessibility: core.PermissionUnknown, FullDiskAccess: core.PermissionUnknown,
	}
	var answered [2]bool
	answer := func(index int, status core.PermissionStatus) {
		if m.closed || generation != m.generation || answered[index] {
			return
		}
		answered[index] = true
		if index == 0 {
			state.Accessibility = status
		} else {
			state.FullDiskAccess = status
		}
		if answered[0] && answered[1] && m.publish(state) && m.changed != nil {
			m.changed()
		}
	}
	m.backend.check(core.PermissionAccessibility, func(s core.PermissionStatus) { answer(0, s) })
	m.backend.check(core.PermissionFullDiskAccess, func(s core.PermissionStatus) { answer(1, s) })
}

// RequestPermission runs only after a user invokes an action that needs access.
// A denied grant is reset first so a stale TCC record from an ad-hoc build, a
// replaced certificate, or an earlier refusal cannot block reauthorization.
func (m *permissionManager) RequestPermission(p core.Permission, done func(error)) {
	if m == nil {
		answerPermissionAction(done, i18n.Error(i18n.ErrorPermissionUnavailable))
		return
	}
	m.cx.Post(func() {
		if m.closed {
			return
		}
		if p != core.PermissionAccessibility && p != core.PermissionFullDiskAccess {
			answerPermissionAction(done, i18n.Error(i18n.ErrorPermissionUnavailable))
			return
		}
		if m.action != nil {
			m.finish(m.action, nil)
			if m.closed {
				return
			}
		}
		action := &permissionAction{permission: p, done: done}
		m.action = action
		// RequestPermission would show the system's AX prompt before the settings
		// page. The settings action only needs a passive status check and navigation.
		m.backend.check(p, func(status core.PermissionStatus) {
			if !m.current(action) {
				return
			}
			if status == core.PermissionUnavailable {
				m.complete(action, status)
				return
			}
			if status != core.PermissionDenied {
				m.openSettings(action, status)
				return
			}
			cancel := m.backend.reset(p, func(err error) {
				if !m.current(action) {
					return
				}
				action.cancelReset = nil
				m.Refresh()
				if err != nil {
					slog.Error("reset system permission", "module", "app.permissions", "permission", p, "error", err)
					m.finish(action, i18n.Error(i18n.ErrorPermissionReset))
					return
				}
				m.openSettings(action, status)
			})
			if m.current(action) {
				action.cancelReset = cancel
			} else if cancel != nil {
				cancel()
			}
		})
	})
}

func (m *permissionManager) openSettings(action *permissionAction, status core.PermissionStatus) {
	m.backend.openSettings(action.permission, func(opened bool) {
		if !m.current(action) {
			return
		}
		if !opened {
			m.Refresh()
			m.finish(action, i18n.Error(i18n.ErrorPermissionSettings))
			return
		}
		if status.Allowed() {
			m.complete(action, status)
			return
		}
		stop := m.backend.guide(action.permission, func(status core.PermissionStatus) {
			if m.current(action) {
				m.complete(action, status)
			}
		})
		// An unsupported or already granted guide may answer synchronously.
		if m.current(action) {
			action.stop = stop
		} else if stop != nil {
			stop()
		}
	})
}

func (m *permissionManager) current(action *permissionAction) bool {
	return !m.closed && m.action == action
}

func (m *permissionManager) complete(action *permissionAction, status core.PermissionStatus) {
	m.Refresh()
	var err error
	if status == core.PermissionUnavailable {
		err = i18n.Error(i18n.ErrorPermissionUnavailable)
	}
	m.finish(action, err)
}

func (m *permissionManager) finish(action *permissionAction, err error) {
	if !m.current(action) {
		return
	}
	m.action = nil
	if action.cancelReset != nil {
		action.cancelReset()
		action.cancelReset = nil
	}
	if action.stop != nil {
		action.stop()
		action.stop = nil
	}
	answerPermissionAction(action.done, err)
	action.done = nil
}

// Close runs on the NSGo graph goroutine, as OnQuit and owner cleanup do.
func (m *permissionManager) Close() {
	if m == nil || m.closed {
		return
	}
	m.closed = true
	m.generation++
	if m.stopRefresh != nil {
		m.stopRefresh()
		m.stopRefresh = nil
	}
	if action := m.action; action != nil {
		m.action = nil
		action.done = nil
		if action.cancelReset != nil {
			action.cancelReset()
			action.cancelReset = nil
		}
		if action.stop != nil {
			action.stop()
			action.stop = nil
		}
	}
	m.changed = nil
}

func answerPermissionAction(done func(error), err error) {
	if done != nil {
		done(err)
	}
}

func (m *historyModel) RequestPermission(p core.Permission, done func(error)) {
	m.permissions.RequestPermission(p, done)
}

func (m *settingsModel) RequestPermission(p core.Permission, done func(error)) {
	m.permissions.RequestPermission(p, done)
}
