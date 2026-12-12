package app

import (
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/update"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// trayMenu keeps the status-bar menu to daily actions, update checks and
// version controls. Backups and storage maintenance live in the settings
// window.
type trayMenu struct {
	app          *core.Scope
	runtime      *clipboardRuntime
	showPanel    func()
	openSettings func()
	shortcuts    func() (string, string)
}

func (t trayMenu) items() []desktop.MenuItem {
	hotKey, preferenceHotKey := t.shortcuts()
	pauseLabel := i18n.T(i18n.TrayPause)
	if t.runtime != nil && t.runtime.watcher.Paused() {
		pauseLabel = i18n.T(i18n.TrayResume)
	}
	return []desktop.MenuItem{
		{Label: i18n.T(i18n.TrayShow), Shortcut: hotKey, OnSelect: t.showPanel},
		{Label: pauseLabel, Disabled: t.runtime == nil, OnSelect: t.togglePause},
		{Label: i18n.T(i18n.TrayReadClipboard), OnSelect: t.readClipboard},
		{Label: i18n.T(i18n.TraySettings), Shortcut: preferenceHotKey, OnSelect: t.openSettings},
		{Separator: true},
		{Label: i18n.T(i18n.TrayCheckUpdates), OnSelect: func() { update.CheckNow(t.app) }},
		{Label: i18n.Tf(i18n.TrayVersion, core.App().Version), Disabled: true},
		{Label: i18n.T(i18n.TrayRestart), OnSelect: func() { desktop.Restart(t.app) }},
		{Separator: true},
		{Label: i18n.T(i18n.TrayQuit), Shortcut: "mod+q", OnSelect: t.app.Quit},
	}
}

func (t trayMenu) togglePause() {
	if t.runtime != nil {
		watcher := t.runtime.watcher
		watcher.SetPaused(!watcher.Paused())
	}
}

func (t trayMenu) readClipboard() {
	if t.runtime == nil {
		return
	}
	runProgressAction(t.app, t.runtime.ctx, progressAction{
		NoticeID: clipboardReadNoticeID,
		Loading:  i18n.NoticeClipboardReading,
		Failure:  i18n.NoticeClipboardReadFailed,
		Action:   "read clipboard",
		Module:   "app.tray",
		Timeout:  30 * time.Second,
		Work:     t.runtime.readClipboard,
		Finish: func(notice progressNotice) {
			notice.Update(macos.Notice{Kind: macos.NoticeSuccess, Title: i18n.T(i18n.NoticeClipboardRead)})
		},
	})
}
