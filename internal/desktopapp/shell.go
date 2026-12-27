//go:build windows || linux

package desktopapp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/desktopui"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/itemshortcut"
	"github.com/ayangweb/EcoPaste/internal/menu"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

const defaultHotKeyRegistrationTimeout = 5 * time.Second

// shell owns the window-level desktop integration shared by Windows and
// Linux: the tray icon, global shortcuts and routing into the clipboard panel
// and the settings window.
type shell struct {
	app                   *core.Scope
	shortcuts             settings.Shortcuts
	navigate              func(page string)
	togglePanel           func()
	togglePanelActivated  func(activationToken string)
	tray                  *desktop.Tray
	paused                func() bool
	onTogglePause         func()
	onCheckUpdates        func()
	onRestart             func()
	wakeBlocked           func() bool
	panelVisible          func() bool
	setWinV               func(bool) error
	menuScope             *core.Scope
	hotkeyOwner           *core.Scope
	hotkeyPlatform        any
	hotkeyPlatformRelease func()
	registerNumpadHotKey  func(key string, onPress func()) (shellHotKeyHandle, bool)
	hotkeysSuspended      bool
	itemShortcuts         func(context.Context) ([]database.ItemShortcut, error)
	pasteItem             func(context.Context, string) error
	beforeItemPaste       func()
}

func newShell(app *core.Scope, cfg settings.Settings, navigate func(page string), togglePanel func()) *shell {
	s := &shell{
		app:         app,
		shortcuts:   cfg.Shortcuts,
		navigate:    navigate,
		togglePanel: togglePanel,
	}
	s.registerNumpadHotKey = newNumpadHotKeyRegistrar(s)
	s.setTray(cfg.General.TrayIcon)
	s.registerHotKeys(cfg.Shortcuts, "", false, nil)
	return s
}

func (s *shell) setTray(visible bool) {
	if visible {
		if s.tray != nil {
			return
		}
		s.tray = desktop.NewTray(s.app, desktop.TrayOptions{
			Icon:    shellTrayIcon(),
			Tooltip: "EcoPaste",
			OnClick: s.togglePanelFromTray,
			Menu:    s.trayMenu,
		})
		return
	}
	if s.tray != nil {
		s.tray.Remove()
		s.tray = nil
	}
}

// setMenuScope points the application menu at the main window's scope. NSGo
// routes the Linux and Windows menu bar through the window that owns it; an
// app-scope menu never reaches that window.
func (s *shell) setMenuScope(scope *core.Scope) {
	if s != nil {
		s.menuScope = scope
	}
}

// applyApplicationMenu installs the localized window menu bar.
func (s *shell) applyApplicationMenu(language string) {
	if s == nil || s.app == nil {
		return
	}
	target := s.app
	if s.menuScope != nil {
		target = s.menuScope
	}
	desktop.SetMenuBar(target, shellMenuBarMode())
	desktop.SetApplicationMenu(target, menu.DesktopApplication(language, menu.DesktopActions{
		OpenClipboard: s.openClipboardFromMenu,
		Settings: func() {
			if s.navigate != nil {
				s.navigate(desktopui.PageSettings)
			}
		},
		CheckUpdates: s.onCheckUpdates,
		Restart: func() {
			if s.onRestart != nil {
				s.onRestart()
				return
			}
			desktop.Restart(s.app)
		},
		Quit: s.app.Quit,
	}))
}

// openClipboardFromMenu opens the panel from a menu or launcher entry. The
// platform hook lets Linux drop focus from settings first so the panel keeps
// the keyboard when it opens without a live input timestamp.
func (s *shell) openClipboardFromMenu() {
	prepareOpenClipboardFromMenu(s.app)
	if s.navigate != nil {
		s.navigate(desktopui.PageHistory)
	}
}

// togglePanelFromTray handles a tray icon's primary activation, which hosts
// such as Plasma and GNOME deliver over D-Bus rather than as an X input event.
func (s *shell) togglePanelFromTray() {
	if s.panelVisible == nil || !s.panelVisible() {
		prepareOpenClipboardFromMenu(s.app)
	}
	if s.togglePanel != nil {
		s.togglePanel()
		return
	}
	if s.navigate != nil {
		s.navigate(desktopui.PageHistory)
	}
}

// applyDockMenu installs the quick actions the Windows taskbar Jump List and
// Linux launcher entries show. They mirror the primary tray actions so the
// panel and settings are one click away.
func (s *shell) applyDockMenu(language string) {
	if s == nil || s.app == nil {
		return
	}
	desktop.SetDockMenu(s.app, []desktop.MenuItem{
		{
			Label:    i18n.T(i18n.TrayOpenClipboard),
			OnSelect: s.openClipboardFromMenu,
		},
		{
			Label: i18n.T(i18n.TraySettings),
			OnSelect: func() {
				if s.navigate != nil {
					s.navigate(desktopui.PageSettings)
				}
			},
		},
	})
}

func (s *shell) trayMenu() []desktop.MenuItem {
	items := []desktop.MenuItem{
		{
			Label:    i18n.T(i18n.TrayOpenClipboard),
			Shortcut: shortcut.NSGoKey(s.shortcuts.OpenClipboard.ActiveKey()),
			OnSelect: s.openClipboardFromMenu,
		},
	}
	if s.onTogglePause != nil {
		label := i18n.T(i18n.TrayPause)
		if s.paused != nil && s.paused() {
			label = i18n.T(i18n.TrayResume)
		}
		items = append(items, desktop.MenuItem{Label: label, OnSelect: s.onTogglePause})
	}
	return append(items,
		desktop.MenuItem{
			Label:    i18n.T(i18n.TraySettings),
			Shortcut: shortcut.NSGoKey(s.shortcuts.OpenPreference.ActiveKey()),
			OnSelect: func() {
				if s.navigate != nil {
					s.navigate(desktopui.PageSettings)
				}
			},
		},
		desktop.MenuItem{Separator: true},
		desktop.MenuItem{
			Label:    i18n.T(i18n.TrayCheckUpdates),
			Disabled: s.onCheckUpdates == nil,
			OnSelect: func() {
				if s.onCheckUpdates != nil {
					s.onCheckUpdates()
				}
			},
		},
		desktop.MenuItem{Label: i18n.Tf(i18n.TrayVersion, core.App().Version), Disabled: true},
		desktop.MenuItem{
			Label: i18n.T(i18n.TrayRestart),
			OnSelect: func() {
				if s.onRestart != nil {
					s.onRestart()
					return
				}
				desktop.Restart(s.app)
			},
		},
		desktop.MenuItem{Separator: true},
		desktop.MenuItem{Label: i18n.T(i18n.TrayQuit), Shortcut: "mod+q", OnSelect: s.app.Quit},
	)
}

func (s *shell) togglePanelShortcut() {
	if s.hotkeysSuspended {
		return
	}
	s.panelAction("")
}

func (s *shell) panelAction(activationToken string) {
	// BlockWake only refuses opening a hidden panel; a visible panel
	// must still close through the same shortcut.
	visible := s.panelVisible != nil && s.panelVisible()
	if !visible && s.wakeBlocked != nil && s.wakeBlocked() {
		return
	}
	if s.togglePanelActivated != nil && activationToken != "" {
		s.togglePanelActivated(activationToken)
		return
	}
	if s.togglePanel != nil {
		s.togglePanel()
		return
	}
	if s.navigate != nil {
		s.navigate(desktopui.PageHistory)
	}
}

type shellHotKey struct {
	id     string
	key    string
	handle shellHotKeyHandle
}

// shellHotKeyHandle is the registration state shared by NSGo's HotKey and
// platform-specific implementations.
type shellHotKeyHandle interface {
	State() desktop.HotKeyState
}

type shellHotKeyReleaser interface {
	Release()
}

const itemHotKeyIDPrefix = "item:"

type itemShortcutPasteKey struct{}

// withItemShortcutPaste marks a paste requested by a global item shortcut so
// platform paste handlers can skip panel hide/focus restoration when the
// panel is already closed.
func withItemShortcutPaste(ctx context.Context) context.Context {
	return context.WithValue(ctx, itemShortcutPasteKey{}, true)
}

func isItemShortcutPaste(ctx context.Context) bool {
	marked, _ := ctx.Value(itemShortcutPasteKey{}).(bool)
	return marked
}

func shellHotKeyResult(bindings []shellHotKey, changed string) (error, bool) {
	var result error
	pending := false
	for _, binding := range bindings {
		state := binding.handle.State()
		pending = pending || state == desktop.HotKeyPending
		if changed == "" && strings.HasPrefix(binding.id, itemHotKeyIDPrefix) {
			continue
		}
		if result != nil || (changed != "" && binding.id != changed) {
			continue
		}
		switch state {
		case desktop.HotKeyTaken:
			result = fmt.Errorf(i18n.T(i18n.ShortcutOccupied), binding.key)
		case desktop.HotKeyUnsupported:
			result = fmt.Errorf(i18n.T(i18n.ShortcutRegister), binding.key)
		}
	}
	return result, pending
}

// logShellItemHotKeyErrors records item shortcuts that could not be registered
// without failing the surrounding settings or item update.
func logShellItemHotKeyErrors(bindings []shellHotKey, changed string) {
	if changed != "" {
		return
	}
	for _, binding := range bindings {
		if !strings.HasPrefix(binding.id, itemHotKeyIDPrefix) {
			continue
		}
		switch binding.handle.State() {
		case desktop.HotKeyTaken:
			slog.Warn("item shortcut occupied", "module", "desktopapp.hotkey", "binding", binding.id, "key", binding.key)
		case desktop.HotKeyUnsupported:
			slog.Warn("item shortcut unsupported", "module", "desktopapp.hotkey", "binding", binding.id, "key", binding.key)
		}
	}
}

func shellHotKeyLabelFor(bindings settings.Shortcuts, registered []shellHotKey, changed string) string {
	for _, binding := range registered {
		if binding.id == changed {
			return binding.key
		}
	}
	return shellHotKeyLabel(bindings, changed)
}

func shellHotKeyLabel(bindings settings.Shortcuts, changed string) string {
	switch changed {
	case "winV":
		return "Win+V"
	case "openClipboard":
		if key := bindings.OpenClipboard.ActiveKey(); key != "" {
			return key
		}
	case "openPreference":
		if key := bindings.OpenPreference.ActiveKey(); key != "" {
			return key
		}
	}
	if key := bindings.OpenClipboard.ActiveKey(); key != "" {
		return key
	}
	return bindings.OpenPreference.ActiveKey()
}

// hotKeyTimeout bounds how long shortcut registration may stay pending before
// it is reported as failed. Platforms that ask the user through a system dialog
// extend the default deadline.
func (s *shell) hotKeyTimeout() time.Duration {
	if s != nil {
		if timeout := platformHotKeyRegistrationTimeout(s.app); timeout > 0 {
			return timeout
		}
	}
	return defaultHotKeyRegistrationTimeout
}

// registerHotKeys replaces the current owner and reports the platform's
// registration states through done. temporary releases the owner again if the
// recorder is still suspended when the answer arrives.
func (s *shell) registerHotKeys(bindings settings.Shortcuts, changed string, temporary bool, done func(error)) {
	s.releaseHotKeys()
	if s.app == nil {
		if done != nil {
			done(nil)
		}
		return
	}
	preferenceAction := func() {
		if s.navigate != nil {
			s.navigate(desktopui.PageSettings)
		}
	}
	actions := map[string]func(){
		"openClipboard":  func() { s.panelAction("") },
		"openPreference": preferenceAction,
	}
	activationActions := map[string]func(string){
		"openClipboard":  s.panelAction,
		"openPreference": func(string) { preferenceAction() },
	}
	var items []database.ItemShortcut
	if s.itemShortcuts != nil && s.pasteItem != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		items, _ = s.itemShortcuts(ctx)
		cancel()
		for _, item := range items {
			if item.Shortcut == "" {
				continue
			}
			action := "item-" + item.ID
			id := item.ID
			activationActions[action] = func(string) { s.triggerItemPaste(id) }
		}
	}
	if s.registerPlatformHotKeys(bindings, changed, temporary, done, activationActions) {
		return
	}
	var owner *core.Scope
	s.app.Run(func() { owner = s.app.Child() })
	s.hotkeyOwner = owner
	owner.Run(func() {
		registered := make([]shellHotKey, 0, 2+len(items))
		add := func(id, key string) {
			if key == "" {
				return
			}
			if s.registerNumpadHotKey != nil {
				guarded := func() {
					owner.Post(func() {
						if s.hotkeyOwner != owner || s.hotkeysSuspended {
							return
						}
						actions[id]()
					})
				}
				if handle, ok := s.registerNumpadHotKey(key, guarded); ok {
					if releaser, ok := handle.(shellHotKeyReleaser); ok {
						owner.Cleanup(releaser.Release)
					}
					registered = append(registered, shellHotKey{id: id, key: key, handle: handle})
					return
				}
			}
			handle := desktop.RegisterHotKey(owner, shortcut.NSGoKey(key), actions[id])
			registered = append(registered, shellHotKey{id: id, key: key, handle: handle})
		}
		add("openClipboard", bindings.OpenClipboard.ActiveKey())
		add("openPreference", bindings.OpenPreference.ActiveKey())
		for _, item := range items {
			if item.Shortcut == "" {
				continue
			}
			bindingID := itemshortcut.BindingID(item.ID)
			id := item.ID
			actions[bindingID] = func() { s.triggerItemPaste(id) }
			add(bindingID, item.Shortcut)
		}
		finished := false
		var stopEffect func()
		var stopTimer func() bool
		complete := func(err error) {
			if finished {
				return
			}
			finished = true
			if stopEffect != nil {
				stopEffect()
			}
			if stopTimer != nil {
				stopTimer()
			}
			if s.hotkeyOwner != owner {
				if done != nil {
					done(context.Canceled)
				}
				return
			}
			logShellItemHotKeyErrors(registered, changed)
			if temporary && s.hotkeysSuspended {
				s.releaseHotKeys()
			}
			if done != nil {
				done(err)
				return
			}
			if err != nil {
				slog.Error("register global shortcut", "module", "desktopapp.hotkey", "error", err)
			}
		}
		stopEffect = owner.Effect(func() {
			err, pending := shellHotKeyResult(registered, changed)
			if pending {
				return
			}
			s.app.Post(func() { complete(err) })
		})
		if len(registered) > 0 {
			stopTimer = owner.AfterFunc(s.hotKeyTimeout(), func() {
				complete(fmt.Errorf(i18n.T(i18n.ShortcutRegister), shellHotKeyLabelFor(bindings, registered, changed)))
			})
		}
	})
}

// loadItemShortcuts reads the persisted item shortcuts outside the hotkey
// registration pass while keeping failures non-fatal for app-level shortcuts.
func (s *shell) loadItemShortcuts() []database.ItemShortcut {
	if s == nil || s.itemShortcuts == nil || s.pasteItem == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	items, err := s.itemShortcuts(ctx)
	if err != nil {
		slog.Error("load item shortcuts", "module", "desktopapp.hotkey", "error", err)
		return nil
	}
	return items
}

func itemShortcutPortalAction(id string) string { return "item-" + id }

func itemShortcutPortalID(action string) string {
	if strings.HasPrefix(action, "item-") {
		return itemshortcut.BindingID(strings.TrimPrefix(action, "item-"))
	}
	return action
}

// setItemSource installs the item shortcut source and registers all current
// item shortcuts without disturbing the existing app-wide bindings.
func (s *shell) setItemSource(source func(context.Context) ([]database.ItemShortcut, error), paste func(context.Context, string) error) {
	s.itemShortcuts = source
	s.pasteItem = paste
	s.reloadHotKeys()
}

func (s *shell) reloadHotKeys() {
	if s == nil || s.app == nil || s.hotkeysSuspended {
		return
	}
	s.registerHotKeys(s.shortcuts, "", false, nil)
}

func (s *shell) triggerItemPaste(id string) {
	if s.hotkeysSuspended || s.pasteItem == nil {
		return
	}
	if s.panelVisible == nil || !s.panelVisible() {
		if s.beforeItemPaste != nil {
			s.beforeItemPaste()
		}
	}
	go func() {
		ctx, cancel := context.WithTimeout(withItemShortcutPaste(s.app.Context()), 10*time.Second)
		defer cancel()
		if err := s.pasteItem(ctx, id); err != nil {
			if errors.Is(err, context.Canceled) {
				return
			}
			slog.Error("paste item shortcut", "module", "desktopapp.hotkey", "item", id, "error", err)
			s.notifyItemShortcutError(err)
		}
	}()
}

func (s *shell) notifyItemShortcutError(err error) {
	if s.app == nil || err == nil {
		return
	}
	s.app.Post(func() {
		if notifyErr := s.app.ShowNotification(core.Notification{
			ID:    "item-shortcut-error",
			Title: "EcoPaste",
			Body:  err.Error(),
		}, nil); notifyErr != nil {
			slog.Warn("show item shortcut warning", "module", "desktopapp.hotkey", "error", notifyErr)
		}
	})
}

// applyItemShortcut re-registers all shortcuts and reports the result for one
// item binding so callers can roll back failed changes.
func (s *shell) applyItemShortcut(ctx context.Context, id string) error {
	if s.app == nil {
		return nil
	}
	changed := itemshortcut.BindingID(id)
	done := make(chan error, 1)
	s.app.Post(func() {
		if s.hotkeysSuspended {
			done <- nil
			return
		}
		s.registerHotKeys(s.shortcuts, changed, true, func(err error) {
			done <- err
		})
	})
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *shell) releaseHotKeys() {
	if s.hotkeyPlatformRelease != nil {
		release := s.hotkeyPlatformRelease
		s.hotkeyPlatformRelease = nil
		s.hotkeyPlatform = nil
		release()
	}
	if s.hotkeyOwner == nil {
		return
	}
	s.hotkeyOwner.Dispose()
	s.hotkeyOwner = nil
}

// applyShortcuts checks the new bindings against the platform before the
// settings worker accepts them, so occupied shortcuts can be rolled back.
func (s *shell) applyShortcuts(bindings settings.Shortcuts, changed string) error {
	if s.app == nil {
		s.shortcuts = bindings
		return nil
	}
	done := make(chan error, 1)
	s.app.Post(func() {
		// A restore must still register ordinary hotkeys if Win+V fails.
		// A normal rebind must never replace the live hook's state.
		var hookErr error
		if s.setWinV != nil && (changed == "winV" || changed == "") {
			hookErr = s.setWinV(bindings.WinV)
			if hookErr == nil {
				s.shortcuts.WinV = bindings.WinV
			}
		}
		if changed == "winV" {
			done <- hookErr
			return
		}
		bindings.WinV = s.shortcuts.WinV
		s.shortcuts = bindings
		s.registerHotKeys(bindings, changed, true, func(err error) {
			done <- errors.Join(hookErr, err)
		})
	})
	timer := time.NewTimer(s.hotKeyTimeout())
	defer timer.Stop()
	select {
	case err := <-done:
		return err
	case <-timer.C:
		return fmt.Errorf(i18n.T(i18n.ShortcutRegister), shellHotKeyLabel(bindings, changed))
	}
}

// setShortcutsSuspended releases the global shortcuts while a shortcut is
// being recorded so the recorder receives keys that would otherwise trigger
// an action. It restores the current bindings when recording ends.
func (s *shell) setShortcutsSuspended(suspended bool) {
	if s.hotkeysSuspended == suspended {
		return
	}
	s.hotkeysSuspended = suspended
	if suspended {
		s.releaseHotKeys()
		return
	}
	s.registerHotKeys(s.shortcuts, "", false, nil)
}
