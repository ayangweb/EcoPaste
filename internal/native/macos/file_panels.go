//go:build darwin

package macos

import (
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"
)

const filePanelResponseOK = 1

type filePanelRequest struct {
	save           bool
	title          string
	defaultName    string
	extensions     []string
	directories    bool
	parent         objc.ID
	preferSettings bool
}

type filePanelResult struct {
	path string
	ok   bool
}

// File panels are expensive to construct: AppKit initializes its remote panel
// service for every new instance, which took 110-160ms per panel (about 590ms
// for the first) on macOS 27 before the panel could appear. AppKit documents
// that both NSSavePanel and NSOpenPanel return to the configuration phase after
// dismissal and can be reused, so the app keeps one of each for its lifetime.
// Carrying the last directory between the two instances preserves the shared
// last-used directory that new panel instances pick up from user defaults.
var (
	fileSavePanel objc.ID
	fileOpenPanel objc.ID

	activeFilePanel           objc.ID
	activeFilePanelCompletion func(string, bool)

	lastFilePanelDirectory objc.ID
)

// SavePanel asks for a destination and returns it when the user confirms.
// It blocks the calling goroutine until the panel closes, so call it from a
// worker goroutine rather than the main thread.
func SavePanel(defaultName, title string) (string, bool) {
	return runFilePanel(filePanelRequest{save: true, title: title, defaultName: defaultName})
}

// SaveBackupPanel asks for a backup destination from the settings window.
func SaveBackupPanel(defaultName, title string) (string, bool) {
	return runFilePanel(filePanelRequest{
		save:           true,
		title:          title,
		defaultName:    defaultName,
		preferSettings: true,
	})
}

// OpenBackupPanel asks for an .ecopastebak file from the settings window.
func OpenBackupPanel(title string) (string, bool) {
	return runFilePanel(filePanelRequest{
		title:          title,
		extensions:     []string{"ecopastebak"},
		preferSettings: true,
	})
}

// OpenDataDirectoryPanel asks for a folder that will hold EcoPaste's data.
// completion runs on the main thread after the panel closes.
func OpenDataDirectoryPanel(title string, completion func(string, bool)) {
	presentFilePanel(filePanelRequest{
		title:          title,
		directories:    true,
		preferSettings: true,
	}, completion)
}

func runFilePanel(req filePanelRequest) (string, bool) {
	if send[bool](objc.ID(class("NSThread")), sel("isMainThread")) {
		// A sheet completes through the main run loop; blocking here would
		// deadlock its completion handler.
		return "", false
	}
	result := make(chan filePanelResult, 1)
	presentFilePanel(req, func(path string, ok bool) {
		result <- filePanelResult{path: path, ok: ok}
	})
	response := <-result
	return response.path, response.ok
}

// presentFilePanel shows the reusable panel as a sheet on the triggering
// window, falling back to an app-modal panel when no window can host a sheet.
// completion runs on the main thread after the panel is dismissed.
func presentFilePanel(req filePanelRequest, completion func(string, bool)) {
	onMain(func() {
		presentFilePanelOnMain(req, completion)
	})
}

func presentFilePanelOnMain(req filePanelRequest, completion func(string, bool)) {
	if activeFilePanel != 0 {
		if completion != nil {
			completion("", false)
		}
		return
	}
	panel := reusableFilePanel(req.save)
	configureFilePanel(panel, req)
	if lastFilePanelDirectory != 0 {
		panel.Send(sel("setDirectoryURL:"), lastFilePanelDirectory)
	}
	parent := resolveFilePanelParent(req)
	activeFilePanel = panel
	activeFilePanelCompletion = completion
	suppressPanelBlur.Store(true)
	activateFilePanelApp()
	done := apple.NewBlock(func(_ objc.Block, response int) {
		completeFilePanel(panel, response)
	})
	if parent != 0 {
		panel.Send(sel("beginSheetModalForWindow:completionHandler:"), parent, objc.ID(done))
	} else {
		panel.Send(sel("beginWithCompletionHandler:"), objc.ID(done))
	}
	done.Release()
}

func completeFilePanel(panel objc.ID, response int) {
	if activeFilePanel != panel {
		return
	}
	path := ""
	if response == filePanelResponseOK {
		if url := send[objc.ID](panel, sel("URL")); url != 0 {
			path = goString(send[objc.ID](url, sel("path")))
		}
	}
	if dir := send[objc.ID](panel, sel("directoryURL")); dir != 0 {
		next := dir.Send(sel("retain"))
		if lastFilePanelDirectory != 0 {
			lastFilePanelDirectory.Send(sel("release"))
		}
		lastFilePanelDirectory = next
	}
	// AppKit may invoke the completion handler while the sheet is still on
	// screen; close it before a follow-up alert or another panel.
	panel.Send(sel("orderOut:"), objc.ID(0))
	completion := activeFilePanelCompletion
	activeFilePanel = 0
	activeFilePanelCompletion = nil
	suppressPanelBlur.Store(false)
	if completion != nil {
		completion(path, path != "")
	}
}

func reusableFilePanel(save bool) objc.ID {
	if save {
		if fileSavePanel == 0 {
			fileSavePanel = objc.ID(class("NSSavePanel")).Send(sel("savePanel"))
			fileSavePanel.Send(sel("retain"))
		}
		return fileSavePanel
	}
	if fileOpenPanel == 0 {
		fileOpenPanel = objc.ID(class("NSOpenPanel")).Send(sel("openPanel"))
		fileOpenPanel.Send(sel("retain"))
	}
	return fileOpenPanel
}

// releaseFilePanels drops the reused panels. Tests call it after exercising
// the panel configuration so their native views do not outlive the test; the
// app keeps the panels for its lifetime.
func releaseFilePanels() {
	for _, panel := range []objc.ID{fileSavePanel, fileOpenPanel} {
		if panel == 0 {
			continue
		}
		panel.Send(sel("orderOut:"), objc.ID(0))
		panel.Send(sel("release"))
	}
	fileSavePanel = 0
	fileOpenPanel = 0
	activeFilePanel = 0
	activeFilePanelCompletion = nil
	if lastFilePanelDirectory != 0 {
		lastFilePanelDirectory.Send(sel("release"))
		lastFilePanelDirectory = 0
	}
}

func configureFilePanel(panel objc.ID, req filePanelRequest) {
	panel.Send(sel("setTitle:"), nsString(req.title))
	if req.save {
		panel.Send(sel("setCanCreateDirectories:"), true)
		panel.Send(sel("setNameFieldStringValue:"), nsString(req.defaultName))
		// A reused save panel keeps tag names and type filters from its
		// previous run; reset both to the defaults of a fresh panel.
		panel.Send(sel("setAllowedContentTypes:"), emptyFilePanelArray())
		panel.Send(sel("setTagNames:"), emptyFilePanelArray())
		return
	}
	panel.Send(sel("setAllowsMultipleSelection:"), false)
	panel.Send(sel("setTreatsFilePackagesAsDirectories:"), false)
	if req.directories {
		panel.Send(sel("setAllowedContentTypes:"), emptyFilePanelArray())
		panel.Send(sel("setCanChooseFiles:"), false)
		panel.Send(sel("setCanChooseDirectories:"), true)
		return
	}
	// macOS 27 derives canChooseFiles/canChooseDirectories when content
	// types change, so set the filter first and the chooser flags after it.
	panel.Send(sel("setAllowedContentTypes:"), filePanelTypes(req.extensions))
	panel.Send(sel("setCanChooseFiles:"), true)
	panel.Send(sel("setCanChooseDirectories:"), false)
}

var (
	utTypeOnce  sync.Once
	utTypeClass objc.Class
)

func loadUTType() objc.Class {
	utTypeOnce.Do(func() {
		if _, err := purego.Dlopen("/System/Library/Frameworks/UniformTypeIdentifiers.framework/UniformTypeIdentifiers",
			purego.RTLD_GLOBAL|purego.RTLD_NOW); err != nil {
			panic(err)
		}
		utTypeClass = class("UTType")
	})
	return utTypeClass
}

func filePanelTypes(extensions []string) objc.ID {
	types := emptyFilePanelArray()
	if len(extensions) == 0 {
		return types
	}
	utType := loadUTType()
	for _, extension := range extensions {
		if extension == "" {
			continue
		}
		if fileType := objc.ID(utType).Send(sel("typeWithFilenameExtension:"), nsString(extension)); fileType != 0 {
			types.Send(sel("addObject:"), fileType)
		}
	}
	return types
}

func emptyFilePanelArray() objc.ID {
	return objc.ID(class("NSMutableArray")).Send(sel("array"))
}

func resolveFilePanelParent(req filePanelRequest) objc.ID {
	if canAttachFilePanelSheet(req.parent) {
		return req.parent
	}
	app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
	if req.preferSettings {
		if window := visibleSettingsWindow(); canAttachFilePanelSheet(window) {
			return window
		}
	}
	if window := send[objc.ID](app, sel("keyWindow")); canAttachFilePanelSheet(window) {
		return window
	}
	if window := send[objc.ID](app, sel("mainWindow")); canAttachFilePanelSheet(window) {
		return window
	}
	if req.preferSettings {
		if window := visiblePanelWindow(); canAttachFilePanelSheet(window) {
			return window
		}
		return 0
	}
	if window := visiblePanelWindow(); canAttachFilePanelSheet(window) {
		return window
	}
	if window := visibleSettingsWindow(); canAttachFilePanelSheet(window) {
		return window
	}
	return 0
}

func canAttachFilePanelSheet(window objc.ID) bool {
	if window == 0 {
		return false
	}
	if !send[bool](window, sel("isVisible")) || send[bool](window, sel("isMiniaturized")) {
		return false
	}
	app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
	if send[bool](app, sel("isHidden")) {
		return false
	}
	frame := send[CGRect](window, sel("frame"))
	for _, screen := range screensBounds() {
		area := screen.Frame
		if min(frame.Origin.X+frame.Size.Width, area.X+area.Width) > max(frame.Origin.X, area.X) &&
			min(frame.Origin.Y+frame.Size.Height, area.Y+area.Height) > max(frame.Origin.Y, area.Y) {
			return true
		}
	}
	return false
}

func visibleSettingsWindow() objc.ID {
	settingsTabMu.Lock()
	views := make([]*SettingsView, 0, len(settingsOpenViews))
	for view := range settingsOpenViews {
		views = append(views, view)
	}
	settingsTabMu.Unlock()
	var fallback objc.ID
	for _, view := range views {
		window := view.view.Send(sel("window"))
		if window == 0 || !send[bool](window, sel("isVisible")) {
			continue
		}
		if send[bool](window, sel("isKeyWindow")) {
			return window
		}
		if fallback == 0 {
			fallback = window
		}
	}
	return fallback
}

func visiblePanelWindow() objc.ID {
	for _, p := range panelsByView {
		window := send[objc.ID](p.view, sel("window"))
		if window != 0 && send[bool](window, sel("isVisible")) {
			return window
		}
	}
	return 0
}

func activateFilePanelApp() {
	app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
	if send[bool](app, sel("isActive")) {
		return
	}
	if send[bool](app, sel("respondsToSelector:"), sel("activateIgnoringOtherApps:")) {
		app.Send(sel("activateIgnoringOtherApps:"), true)
	} else {
		app.Send(sel("activate"))
	}
}
