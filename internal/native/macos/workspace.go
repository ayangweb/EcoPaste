//go:build darwin

package macos

import (
	"fmt"
	"os"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"
)

// OpenURL opens an http, file or mailto URL with the default handler.
func OpenURL(raw string) error {
	var result error
	onMain(func() {
		url := objc.ID(class("NSURL")).Send(sel("URLWithString:"), nsString(raw))
		if url == 0 {
			result = i18n.Error(i18n.ErrorOpenLinkParse)
			return
		}
		if !send[bool](objc.ID(class("NSWorkspace")).Send(sel("sharedWorkspace")), sel("openURL:"), url) {
			result = i18n.Error(i18n.ErrorOpenLink)
		}
	})
	return result
}

// OpenPath opens one existing file or folder with its default app.
func OpenPath(path string) error {
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf(i18n.T(i18n.ErrorFileMissing), err)
	}
	var result error
	onMain(func() {
		url := objc.ID(class("NSURL")).Send(sel("fileURLWithPath:"), nsString(path))
		if !send[bool](objc.ID(class("NSWorkspace")).Send(sel("sharedWorkspace")), sel("openURL:"), url) {
			result = i18n.Error(i18n.ErrorOpenFile)
		}
	})
	return result
}

// RevealPaths selects existing files in Finder.
func RevealPaths(paths []string) error {
	var existing []string
	for _, path := range paths {
		if _, err := os.Stat(path); err == nil {
			existing = append(existing, path)
		}
	}
	if len(existing) == 0 {
		return i18n.Error(i18n.ErrorFilesMissing)
	}
	onMain(func() {
		urls := objc.ID(class("NSMutableArray")).Send(sel("array"))
		for _, path := range existing {
			url := objc.ID(class("NSURL")).Send(sel("fileURLWithPath:"), nsString(path))
			urls.Send(sel("addObject:"), url)
		}
		workspace := objc.ID(class("NSWorkspace")).Send(sel("sharedWorkspace"))
		workspace.Send(sel("activateFileViewerSelectingURLs:"), urls)
	})
	return nil
}

var runOnMain = dispatchOnMain

// onMain runs AppKit work on the application's main thread. Tests replace
// runOnMain because the test binary has no AppKit run loop.
func onMain(fn func()) {
	if send[bool](objc.ID(class("NSThread")), sel("isMainThread")) {
		fn()
		return
	}
	runOnMain(fn)
}

func dispatchOnMain(fn func()) {
	done := make(chan struct{})
	apple.OnMain(func() {
		defer close(done)
		fn()
	})
	<-done
}
