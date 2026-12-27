//go:build windows || linux

// Package desktopapp assembles the NSGo desktop shell shared by Windows and
// Linux. Windows connects it to the real data and settings stores; Linux
// mounts the same interface with a placeholder model until its services exist.
package desktopapp

import (
	"context"
	"os"
	"time"

	"github.com/ayangweb/EcoPaste/internal/desktopui"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

const (
	panelWidth  = desktopui.PanelMainWidth
	panelHeight = desktopui.PanelMainHeight

	sharedFileTimeout = 5 * time.Second

	loginLaunchArgument = "--ecopaste-login-launch"
	loginLaunchPayload  = "login"
)

type panelHandles struct {
	main, capsule           *desktop.Window
	mainScope, capsuleScope *core.Scope
	// prepareShow parks the panel views at zero opacity before a reveal.
	prepareShow func()
	// deferReveal, set on Windows, replaces the last composed frame with that
	// transparent one before it runs show on the next engine pass.
	deferReveal func(app *core.Scope, show func())
	// fadeOut, set on Windows, fades both panel windows to zero opacity before
	// they are hidden; nil hides immediately.
	fadeOut func(done func(finished bool))
}

type runner struct {
	model                desktopui.Model
	theme                string
	language             string
	startHidden          bool
	skipRun              bool
	showSettingsOnLaunch bool
	// loginLaunch marks a process started by a system login entry. Its launch
	// handoff carries a payload so a duplicate login copy stays silent instead
	// of dispatching EventReopen and opening settings.
	loginLaunch     bool
	placer          *panelPlacer
	hidePanel       func()
	showPanel       func()
	beforeShowPanel func()
	beforeView      func(app *core.Scope)
	onApp           func(app *core.Scope, navigate func(page string), togglePanel func())
	// onMainScope runs with the main window's scope before its view builds;
	// Linux attaches the application menu to that window.
	onMainScope func(scope *core.Scope)
	onPanel     func(app *core.Scope, panel *desktop.Window)
	// panelNoActivate keeps the Windows non-activating panel behaviour and
	// reports keyboard ownership through panelActive instead of lifecycle.
	panelNoActivate bool
	// preparePanelActivation runs on the UI loop just before the panel is
	// shown, so a Linux Wayland portal shortcut can hand its xdg-activation
	// token to the panel's GTK toplevel before the present call.
	preparePanelActivation func()
	panelActivationToken   string
	// panelFocusTracking makes the panel view follow the panel window's own
	// focus (Linux) instead of the app-wide lifecycle, which stays active while
	// Settings is focused and hides the panel during Wayland's asynchronous
	// focus handoff.
	panelFocusTracking bool
	panelFocusWatch    func(app *core.Scope, active *core.Signal[bool])
	beforePanelReveal  func(panel *desktop.Window)
	onPanelShown       func(app *core.Scope, panel *desktop.Window, active *core.Signal[bool])
	onPanelReshown     func(app *core.Scope, panel *desktop.Window, active *core.Signal[bool])
	beforePanelHide    func(panel *desktop.Window)
	afterPanelHide     func()
	closeFunc          func() error
}

// Run starts the desktop application and blocks until it exits.
func Run() error {
	desktopui.UseEnglishKeyLabels()
	if err := storage.ValidateDevelopmentIdentity(core.App()); err != nil {
		return err
	}
	current, err := newPlatformRunner()
	if err != nil {
		return err
	}
	if current.closeFunc != nil {
		defer current.closeFunc()
	}
	if current.skipRun {
		return nil
	}
	showSettingsEnv := os.Getenv("ECOPASTE_SHOW_SETTINGS") == "1"
	showPanelEnv := os.Getenv("ECOPASTE_SHOW_ON_LAUNCH") == "1"
	options := []nsgo.Option{
		nsgo.WindowSize(480, 620),
		nsgo.WindowConstraints(desktop.WindowConstraints{
			MinWidth: 480, MaxWidth: 480, MinHeight: 420, NoMaximize: true,
		}),
	}
	if current.startHidden {
		options = append(options, nsgo.StartHidden())
	}
	if current.loginLaunch {
		current.restoreLoginLaunchArgument()
		options = append(options, current.loginLaunchOption())
	}
	backupRequests := make(chan string, 4)
	current.model.BackupRequests = backupRequests
	nsgo.Run(func(app *core.Scope) {
		i18n.Bind(app)
		applyTheme(app, current.theme)
		applyAppLanguage(app, current.language)
		desktop.SetShutdownMode(app, desktop.ShutdownOnExplicit)
		if current.beforeView != nil {
			current.beforeView(app)
		}
		pinned := core.NewSignal(app, false)
		current.model.Pinned = pinned
		panelActive := core.NewSignal(app, false)
		panelVisible := core.NewSignal(app, false)
		current.model.PanelVisible = panelVisible

		handles := &panelHandles{}
		var showSeq uint64
		hiding := false
		hidePanel := func() {
			if hiding {
				return
			}
			showSeq++
			seq := showSeq
			panelVisible.Set(false)
			if handles.main == nil {
				return
			}
			current.placer.save(handles.main)
			if current.beforePanelHide != nil {
				current.beforePanelHide(handles.main)
			}
			// Focus and foreground are handed back before the closing fade
			// starts so a hide-and-paste keystroke still reaches the restored
			// app even while the panel is fading out.
			if current.afterPanelHide != nil {
				current.afterPanelHide()
			}
			if current.panelNoActivate || current.panelFocusTracking {
				panelActive.Set(false)
			}
			finishHide := func() {
				if seq != showSeq || handles.main == nil {
					return
				}
				hiding = false
				handles.main.Hide()
				if handles.capsule != nil {
					handles.capsule.Hide()
				}
			}
			if handles.fadeOut != nil && handles.main.Visible() {
				hiding = true
				handles.fadeOut(func(finished bool) {
					if !finished {
						return
					}
					app.Post(finishHide)
				})
				return
			}
			finishHide()
		}
		current.hidePanel = hidePanel
		showSettings := func() {
			app.Post(func() {
				if handles.main != nil && handles.main.Visible() && !current.model.Pinned.Get() {
					hidePanel()
				}
				window := app.MainWindow()
				if window == nil {
					return
				}
				window.Show()
				window.Focus()
			})
		}
		showPanel := func(toggle bool) {
			if current.beforeShowPanel != nil {
				current.beforeShowPanel()
			}
			app.Post(func() {
				if handles.main == nil {
					return
				}
				if toggle && handles.main.Visible() && !hiding {
					current.panelActivationToken = ""
					hidePanel()
					return
				}
				showSeq++
				seq := showSeq
				reveal := func() {
					if seq != showSeq || handles.main == nil {
						return
					}
					preparePanelShow(handles)
					wasVisible := handles.main.Visible()
					if current.beforePanelReveal != nil {
						current.beforePanelReveal(handles.main)
					}
					show := func() {
						if seq != showSeq || handles.main == nil {
							return
						}
						hiding = false
						if current.preparePanelActivation != nil {
							current.preparePanelActivation()
						}
						if !wasVisible {
							handles.main.Show()
						}
						panelVisible.Set(true)
						handles.main.Focus()
						if current.panelFocusWatch != nil {
							current.panelFocusWatch(app, panelActive)
						}
						if handles.capsule != nil {
							if !handles.capsule.Visible() {
								handles.capsule.Show()
							}
							handles.capsule.Focus()
						}
						if wasVisible {
							if current.onPanelReshown != nil {
								current.onPanelReshown(app, handles.main, panelActive)
							}
						} else if current.onPanelShown != nil {
							current.onPanelShown(app, handles.main, panelActive)
						}
					}
					if !wasVisible && handles.deferReveal != nil {
						handles.deferReveal(app, show)
						return
					}
					show()
				}
				if current.placer == nil || handles.mainScope == nil {
					reveal()
					return
				}
				size := panelPlacementSize(handles.main)
				if handles.capsule != nil {
					size.Height += desktopui.PanelCapsuleHeight + desktopui.PanelCapsuleGap
				}
				apply := func(frame core.WindowFrame) {
					if handles.mainScope == nil {
						return
					}
					if handles.capsuleScope != nil {
						mainFrame := frame
						mainFrame.Y += core.Points(desktopui.PanelCapsuleHeight + desktopui.PanelCapsuleGap)
						desktop.SetWindowFrame(handles.mainScope, mainFrame)
						desktop.SetWindowFrame(handles.capsuleScope, frame)
						return
					}
					desktop.SetWindowFrame(handles.mainScope, frame)
				}
				current.placer.place(app, size, apply, reveal)
			})
		}
		navigate := func(page string) {
			if page == desktopui.PageSettings {
				showSettings()
				return
			}
			showPanel(false)
		}
		togglePanel := func() { showPanel(true) }
		current.showPanel = func() { showPanel(false) }

		current.model.Post = app.Post
		current.model.OpenSettings = showSettings
		if current.panelNoActivate || current.panelFocusTracking {
			current.model.PanelActive = panelActive
		}
		current.model.OnFocusLost = func() {
			app.Post(func() {
				if handles.main != nil && handles.main.Visible() {
					hidePanel()
				}
			})
		}
		current.model.OnHide = func() {
			app.Post(func() {
				if handles.main != nil {
					hidePanel()
				}
			})
		}

		view := desktopui.SettingsWindow(current.model)
		if current.onMainScope != nil {
			inner := view
			view = func(scope *core.Scope) core.Node {
				current.onMainScope(scope)
				return inner(scope)
			}
		}
		nsgo.SetMainView(app, view)
		if window := app.MainWindow(); window != nil {
			window.OnClosing(app, func(closing *desktop.WindowClosing) {
				closing.Cancel()
				window.Hide()
			})
		}
		fillClipboardPanel(app, current.model, handles)
		if handles.main != nil {
			handles.main.Hide()
		}
		if handles.capsule != nil {
			handles.capsule.Hide()
		}
		if current.onPanel != nil {
			current.onPanel(app, handles.main)
		}
		if current.onApp != nil {
			current.onApp(app, navigate, togglePanel)
		}
		desktop.OnReopen(app, showSettings)
		desktop.OnLaunchData(app, func([]byte) {})
		desktop.OnOpenFiles(app, func(paths []string) {
			handleOpenFiles(paths, showSettings, func(path string) {
				select {
				case backupRequests <- path:
				default:
				}
			})
		})
		switch {
		case current.showSettingsOnLaunch:
			showSettings()
		case showPanelEnv:
			showPanel(false)
		case showSettingsEnv:
			showSettings()
		}
	}, options...)
	return nil
}

// restoreLoginLaunchArgument makes a login launch visible to NSGo's launch
// parser. NSGo strips its own login marker from os.Args before Run, and
// parseLaunch only invokes the app data parser when arguments remain.
func (r *runner) restoreLoginLaunchArgument() {
	if !r.loginLaunch || len(os.Args) > 1 {
		return
	}
	os.Args = append(os.Args, loginLaunchArgument)
}

func (r *runner) loginLaunchOption() nsgo.Option {
	return nsgo.LaunchData(r.parseLoginLaunchData)
}

func (r *runner) parseLoginLaunchData([]string) ([]byte, error) {
	if !r.loginLaunch {
		return nil, nil
	}
	return []byte(loginLaunchPayload), nil
}

// applyAppLanguage resolves the stored language and keeps NSGo's locale in
// sync so framework-provided text such as menus follows EcoPaste's own
// language setting; shortcut key names stay English as set by
// desktopui.UseEnglishKeyLabels. Auto clears the override and follows the
// system locale.
func applyAppLanguage(app *core.Scope, requested string) i18n.Language {
	var resolved i18n.Language
	switch i18n.Language(requested) {
	case i18n.LanguageZhCN, i18n.LanguageEnUS:
		resolved = i18n.Language(requested)
		app.SetLocale(string(resolved))
	default:
		app.SetLocale("")
		resolved = i18n.ResolveLanguage(requested, app.Env().Locale())
	}
	i18n.Publish(resolved)
	return resolved
}

// openFolder asks the system file manager to open path through NSGo's
// OpenFile, waiting for the platform answer so settings can report failures.
func openFolder(app *core.Scope, path string) error {
	return openFolderWithFailure(app, path, i18n.OpenDataDirFailed)
}

type sharedFileOutcome struct {
	opened bool
	err    error
}

// waitOnScope runs request on the app thread and waits for its callback to
// deliver one value, giving up after timeout when the platform never answers.
func waitOnScope[T any](app *core.Scope, timeout time.Duration, request func(done func(T))) (T, bool) {
	var zero T
	done := make(chan T, 1)
	app.Post(func() {
		request(func(value T) { done <- value })
	})
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case value := <-done:
		return value, true
	case <-timer.C:
		return zero, false
	}
}

func openSharedFile(app *core.Scope, path string) (opened bool, err error, timedOut bool) {
	outcome, ok := waitOnScope(app, sharedFileTimeout, func(done func(sharedFileOutcome)) {
		app.OpenFile(core.SharedFile{Path: path}, func(opened bool, err error) {
			done(sharedFileOutcome{opened: opened, err: err})
		})
	})
	if !ok {
		return false, nil, true
	}
	return outcome.opened, outcome.err, false
}

func openFolderWithFailure(app *core.Scope, path string, failure i18n.Key) error {
	opened, err, timedOut := openSharedFile(app, path)
	if timedOut || !opened {
		if err != nil {
			return err
		}
		return i18n.Error(failure)
	}
	return nil
}

func openFileWithFailure(app *core.Scope, path string, failure i18n.Key) error {
	opened, err, timedOut := openSharedFile(app, path)
	if timedOut || err != nil || !opened {
		return i18n.Error(failure)
	}
	return nil
}

func revealFileWithFailure(app *core.Scope, path string, failure i18n.Key) error {
	if path == "" {
		return i18n.Error(failure)
	}
	revealErr, completed := waitOnScope(app, sharedFileTimeout, func(done func(error)) {
		app.RevealFile(path, done)
	})
	if !completed || revealErr != nil {
		return i18n.Error(failure)
	}
	return nil
}

func saveFileWithContext(ctx context.Context, app *core.Scope, options core.SaveOptions) (bool, error) {
	type outcome struct {
		saved bool
		err   error
	}
	done := make(chan outcome, 1)
	app.Post(func() {
		app.SaveFile(options, func(saved bool, _ string, err error) {
			done <- outcome{saved: saved, err: err}
		})
	})
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case result := <-done:
		return result.saved, result.err
	}
}

// openExternalURL asks NSGo to open a web link in the system browser and waits
// for its answer so the settings footer can report a failure.
func openExternalURL(app *core.Scope, target string) error {
	opened, completed := waitOnScope(app, sharedFileTimeout, func(done func(bool)) {
		app.OpenURL(target, done)
	})
	if !completed || !opened {
		return i18n.Error(i18n.ErrorOpenLink)
	}
	return nil
}

// handleOpenFiles asks the settings window to import the first backup archive
// among the files the system opened.
func handleOpenFiles(paths []string, showSettings func(), request func(string)) {
	path, ok := presentation.FirstBackupPath(paths)
	if !ok {
		return
	}
	showSettings()
	request(path)
}

func applyTheme(cx *core.Scope, theme string) {
	switch theme {
	case "light":
		cx.SetAppearance(core.AppearanceLight)
	case "dark":
		cx.SetAppearance(core.AppearanceDark)
	default:
		cx.SetAppearance(core.AppearanceSystem)
	}
}
