//go:build darwin

package macos

import (
	"testing"

	"github.com/ebitengine/purego/objc"
)

func TestFilePanelsAreReusedAndReconfigured(t *testing.T) {
	t.Cleanup(func() {
		onMain(func() {
			pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
			releaseFilePanels()
			pool.Send(sel("drain"))
		})
	})
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))

		save := reusableFilePanel(true)
		if save == 0 || reusableFilePanel(true) != save {
			t.Fatal("save panel was not reused")
		}
		open := reusableFilePanel(false)
		if open == 0 || reusableFilePanel(false) != open {
			t.Fatal("open panel was not reused")
		}

		configureFilePanel(save, filePanelRequest{
			save:        true,
			title:       "Export Backup",
			defaultName: "EcoPaste-2026-12-15.ecopastebak",
		})
		if got := goString(save.Send(sel("title"))); got != "Export Backup" {
			t.Errorf("save title = %q", got)
		}
		if got := goString(send[objc.ID](save, sel("nameFieldStringValue"))); got != "EcoPaste-2026-12-15.ecopastebak" {
			t.Errorf("save name = %q", got)
		}
		if !send[bool](save, sel("canCreateDirectories")) {
			t.Error("save panel cannot create directories")
		}
		if count := send[int64](send[objc.ID](save, sel("allowedContentTypes")), sel("count")); count != 0 {
			t.Errorf("save panel kept %d allowed types", count)
		}

		tags := objc.ID(class("NSMutableArray")).Send(sel("array"))
		tags.Send(sel("addObject:"), nsString("old-tag"))
		save.Send(sel("setTagNames:"), tags)
		configureFilePanel(save, filePanelRequest{save: true, title: "Save Image", defaultName: "EcoPaste.png"})
		if count := send[int64](send[objc.ID](save, sel("tagNames")), sel("count")); count != 0 {
			t.Errorf("reused save panel kept %d tags", count)
		}
		if got := goString(send[objc.ID](save, sel("nameFieldStringValue"))); got != "EcoPaste.png" {
			t.Errorf("reused save name = %q", got)
		}

		configureFilePanel(open, filePanelRequest{title: "Import Backup", extensions: []string{"ecopastebak"}})
		if got := goString(open.Send(sel("title"))); got != "Import Backup" {
			t.Errorf("open title = %q", got)
		}
		if count := send[int64](send[objc.ID](open, sel("allowedContentTypes")), sel("count")); count != 1 {
			t.Errorf("backup filter has %d types, want 1", count)
		}
		if !send[bool](open, sel("canChooseFiles")) || send[bool](open, sel("canChooseDirectories")) {
			t.Error("backup panel does not choose files only")
		}
		if send[bool](open, sel("allowsMultipleSelection")) {
			t.Error("backup panel allows multiple selection")
		}
		if send[bool](open, sel("treatsFilePackagesAsDirectories")) {
			t.Error("backup panel treats packages as directories")
		}

		configureFilePanel(open, filePanelRequest{title: "Choose Data Folder", directories: true})
		if count := send[int64](send[objc.ID](open, sel("allowedContentTypes")), sel("count")); count != 0 {
			t.Errorf("folder panel kept %d allowed types", count)
		}
		if send[bool](open, sel("canChooseFiles")) || !send[bool](open, sel("canChooseDirectories")) {
			t.Error("folder panel does not choose folders only")
		}

		soundExtensions := []string{"wav", "aif", "aiff", "m4a", "mp3", "flac"}
		configureFilePanel(open, filePanelRequest{title: "Choose Sound", extensions: soundExtensions})
		// aif and aiff both resolve to public.aiff-audio, so AppKit keeps five
		// unique content types for the six extensions.
		if count := send[int64](send[objc.ID](open, sel("allowedContentTypes")), sel("count")); count != 5 {
			t.Errorf("sound filter has %d types, want 5", count)
		}
		if !send[bool](open, sel("canChooseFiles")) || send[bool](open, sel("canChooseDirectories")) {
			t.Error("sound panel did not restore file selection")
		}
	})
}

func TestFilePanelSyncCallerOnMainDoesNotBlock(t *testing.T) {
	onMain(func() {
		if path, ok := SavePanel("blocked.png", "Save Image"); ok || path != "" {
			t.Fatalf("SavePanel on main = %q, %v", path, ok)
		}
	})
}

func TestFilePanelParentPrefersSettingsWindow(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
		app.Send(sel("activateIgnoringOtherApps:"), true)

		view, _ := newTestSettingsView(t)
		window := objc.ID(class("NSWindow")).Send(sel("alloc")).Send(
			sel("initWithContentRect:styleMask:backing:defer:"),
			CGRect{Origin: CGPoint{X: 100, Y: 100}, Size: CGSize{Width: 480, Height: 420}}, uint64(1|2|4), uint64(2), false)
		window.Send(sel("setReleasedWhenClosed:"), false)
		t.Cleanup(func() {
			onMain(func() {
				window.Send(sel("orderOut:"), objc.ID(0))
				window.Send(sel("close"))
				window.Send(sel("release"))
			})
		})
		window.Send(sel("setContentView:"), view.view)
		window.Send(sel("orderFront:"), objc.ID(0))

		if got := visibleSettingsWindow(); got != window {
			t.Fatal("visible settings window was not found")
		}
		if got := resolveFilePanelParent(filePanelRequest{preferSettings: true}); got != window {
			t.Error("settings-triggered panel did not attach to the settings window")
		}
		other := objc.ID(class("NSWindow")).Send(sel("alloc")).Send(
			sel("initWithContentRect:styleMask:backing:defer:"),
			CGRect{Origin: CGPoint{X: 650, Y: 100}, Size: CGSize{Width: 320, Height: 240}}, uint64(1|2|4), uint64(2), false)
		other.Send(sel("setReleasedWhenClosed:"), false)
		defer func() {
			other.Send(sel("orderOut:"), objc.ID(0))
			other.Send(sel("close"))
			other.Send(sel("release"))
		}()
		other.Send(sel("orderFront:"), objc.ID(0))
		if got := resolveFilePanelParent(filePanelRequest{parent: other}); got != other {
			t.Error("explicit parent was not used")
		}
		other.Send(sel("orderOut:"), objc.ID(0))
		if got := resolveFilePanelParent(filePanelRequest{parent: other}); got == other {
			t.Error("hidden explicit parent was used")
		}
	})
}

func TestFilePanelParentFallsBackToClipboardPanel(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		panel := NewPanel(nil).(*Panel)
		panel.cx = previewTestEmitter(func(string, any) {})
		defer panel.Close()
		window := newPanelFixtureWindow(t, panel, CGRect{Origin: CGPoint{X: 100, Y: 100}, Size: CGSize{Width: 420, Height: 560}})
		defer func() {
			window.Send(sel("orderOut:"), objc.ID(0))
			window.Send(sel("close"))
			window.Send(sel("release"))
		}()
		showPanelFixtureWindow(window)

		if got := resolveFilePanelParent(filePanelRequest{}); got != window {
			t.Error("clipboard panel was not used as the file panel parent")
		}
	})
}
