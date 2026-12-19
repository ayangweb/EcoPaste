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
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

const (
	panelWidth  = desktopui.PanelMainWidth
	panelHeight = desktopui.PanelMainHeight

	sharedFileTimeout = 5 * time.Second
)

type panelHandles struct {
	main, capsule           *desktop.Window
	mainScope, capsuleScope *core.Scope
}

type runner struct {
	model           desktopui.Model
	theme           string
	language        string
	startHidden     bool
	placer          *panelPlacer
	hidePanel       func()
	showPanel       func()
	beforeShowPanel func()
	beforeView      func(app *core.Scope)
	requestUpdate   func()
	onApp           func(app *core.Scope, navigate func(page string), togglePanel func())
	onPanel         func(app *core.Scope, panel *desktop.Window)
	// Non-activating panel hooks are only wired by Windows; Linux keeps the
	// ordinary panel Show+Focus flow.
	panelNoActivate   bool
	beforePanelReveal func(panel *desktop.Window)
	onPanelShown      func(app *core.Scope, panel *desktop.Window, active *core.Signal[bool])
	onPanelReshown    func(app *core.Scope, panel *desktop.Window, active *core.Signal[bool])
	beforePanelHide   func(panel *desktop.Window)
	afterPanelHide    func()
	closeFunc         func() error
}

// Run starts the desktop application and blocks until it exits.
func Run() error {
	current, err := newPlatformRunner()
	if err != nil {
		return err
	}
	if current.closeFunc != nil {
		defer current.closeFunc()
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
	backupRequests := make(chan string, 4)
	current.model.BackupRequests = backupRequests
	updateRequests := make(chan struct{}, 4)
	current.model.UpdateRequests = updateRequests
	current.requestUpdate = func() {
		select {
		case updateRequests <- struct{}{}:
		default:
		}
	}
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

		handles := &panelHandles{}
		var showSeq uint64
		hidePanel := func() {
			showSeq++
			if handles.main == nil {
				return
			}
			current.placer.save(handles.main)
			if current.beforePanelHide != nil {
				current.beforePanelHide(handles.main)
			}
			handles.main.Hide()
			if handles.capsule != nil {
				handles.capsule.Hide()
			}
			if current.afterPanelHide != nil {
				current.afterPanelHide()
			}
			if current.panelNoActivate {
				panelActive.Set(false)
			}
		}
		current.hidePanel = hidePanel
		showSettings := func() {
			app.Post(func() {
				if handles.main != nil && handles.main.Visible() {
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
				if toggle && handles.main.Visible() {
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
					if !wasVisible {
						handles.main.Show()
					}
					handles.main.Focus()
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
		if current.panelNoActivate {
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

		nsgo.SetMainView(app, desktopui.SettingsWindow(current.model))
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
		desktop.OnOpenFiles(app, func(paths []string) {
			handleOpenFiles(paths, showSettings, func(path string) {
				select {
				case backupRequests <- path:
				default:
				}
			})
		})
		switch {
		case showPanelEnv:
			showPanel(false)
		case showSettingsEnv:
			showSettings()
		}
	}, options...)
	return nil
}

// applyAppLanguage resolves the stored language and keeps NSGo's locale in
// sync so framework-provided text such as key labels follows EcoPaste's own
// language setting. Auto clears the override and follows the system locale.
func applyAppLanguage(app *core.Scope, requested string) i18n.Language {
	app.SetLocale("")
	resolved := i18n.ResolveLanguage(requested, app.Env().Locale())
	i18n.Publish(resolved)
	if requested != "" && requested != string(i18n.LanguageAuto) {
		app.SetLocale(string(resolved))
	}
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

func openSharedFile(app *core.Scope, path string) (opened bool, err error, timedOut bool) {
	done := make(chan sharedFileOutcome, 1)
	app.Post(func() {
		app.OpenFile(core.SharedFile{Path: path}, func(opened bool, err error) {
			done <- sharedFileOutcome{opened: opened, err: err}
		})
	})
	timer := time.NewTimer(sharedFileTimeout)
	defer timer.Stop()
	select {
	case outcome := <-done:
		return outcome.opened, outcome.err, false
	case <-timer.C:
		return false, nil, true
	}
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
	done := make(chan error, 1)
	app.Post(func() {
		app.RevealFile(path, func(err error) { done <- err })
	})
	timer := time.NewTimer(sharedFileTimeout)
	defer timer.Stop()
	select {
	case err := <-done:
		if err != nil {
			return i18n.Error(failure)
		}
		return nil
	case <-timer.C:
		return i18n.Error(failure)
	}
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
	done := make(chan bool, 1)
	app.Post(func() {
		app.OpenURL(target, func(opened bool) {
			done <- opened
		})
	})
	timer := time.NewTimer(sharedFileTimeout)
	defer timer.Stop()
	select {
	case opened := <-done:
		if !opened {
			return i18n.Error(i18n.ErrorOpenLink)
		}
		return nil
	case <-timer.C:
		return i18n.Error(i18n.ErrorOpenLink)
	}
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
