//go:build darwin

package macos

import (
	"strings"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"
)

func TestPreviewReleasesContentWithoutVisibleAnchor(t *testing.T) {
	image := previewResourceTestContent(t)
	for _, test := range []struct {
		name    string
		content presentation.PreviewContent
		text    string
	}{
		{"image", image, image.Text},
		{"plain text", presentation.PreviewContent{Active: true, Title: "Plain text", Text: strings.Repeat("Synthetic preview text\n", 1024)}, strings.Repeat("Synthetic preview text\n", 1024)},
		{"rich text", presentation.PreviewContent{Active: true, Title: "RTF", Text: "fallback", RichText: `{\rtf1\ansi Rich \b preview\b0}`, RichFormat: "rtf"}, "Rich preview"},
	} {
		t.Run(test.name, func(t *testing.T) {
			onMain(func() {
				pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
				defer pool.Send(sel("drain"))
				panel := NewPanel(nil).(*Panel)
				defer panel.Close()
				panel.setPreview(test.content)
				if objc.Send[bool](panel.previewPopover, sel("isShown")) || !panel.previewing {
					t.Error("preview without a window must stay active without showing a popover")
				}
				if text := goString(panel.previewText.Send(sel("string"))); text != test.text {
					t.Error("active preview did not render its content")
				}
				if test.content.ImagePath != "" && panel.previewImage.Send(sel("image")) == 0 {
					t.Error("active image preview has no image")
				}
				panel.setPreview(presentation.PreviewContent{})
				assertPreviewResourcesCleared(t, panel)
				panel.setPreview(presentation.PreviewContent{})
				assertPreviewResourcesCleared(t, panel)
			})
		})
	}
}

func TestPreviewReleasesContentAfterProgrammaticClose(t *testing.T) {
	content := previewResourceTestContent(t)
	withPreviewPanel(t, func(panel *Panel) {
		var events []string
		panel.cx = previewTestEmitter(func(name string, _ any) { events = append(events, name) })
		panel.setPreview(content)
		assertPreviewResourceContent(t, panel, content)
		panel.setPreview(presentation.PreviewContent{})
		assertPreviewResourcesCleared(t, panel)
		if panel.previewing || objc.Send[bool](panel.previewPopover, sel("isShown")) {
			t.Error("programmatic close left the preview active or shown")
		}
		panel.setPreview(presentation.PreviewContent{})
		if len(events) != 0 {
			t.Errorf("programmatic close emitted events: %v", events)
		}
		panel.setPreview(content)
		assertPreviewResourceContent(t, panel, content)
		if !panel.previewing || !objc.Send[bool](panel.previewPopover, sel("isShown")) {
			t.Error("preview did not reopen after its resources were cleared")
		}
		panel.setPreview(presentation.PreviewContent{})
		assertPreviewResourcesCleared(t, panel)
	})
}

func TestPreviewReleasesContentAfterNativeClose(t *testing.T) {
	content := previewResourceTestContent(t)
	withPreviewPanel(t, func(panel *Panel) {
		var events []string
		panel.cx = previewTestEmitter(func(name string, _ any) { events = append(events, name) })
		panel.setPreview(content)
		assertPreviewResourceContent(t, panel, content)
		panel.previewPopover.Send(sel("close"))
		assertPreviewResourcesCleared(t, panel)
		if panel.previewing || objc.Send[bool](panel.previewPopover, sel("isShown")) {
			t.Error("native close left the preview active or shown")
		}
		panel.setPreview(presentation.PreviewContent{})
		if len(events) != 1 || events[0] != "hidePreview" {
			t.Errorf("native close emitted events: %v, want one hidePreview", events)
		}
		panel.setPreview(content)
		assertPreviewResourceContent(t, panel, content)
		if !panel.previewing || !objc.Send[bool](panel.previewPopover, sel("isShown")) {
			t.Error("preview did not reopen after native dismissal")
		}
		panel.setPreview(presentation.PreviewContent{})
	})
}

func TestPreviewKeepsContentForOffscreenAnchor(t *testing.T) {
	content := previewResourceTestContent(t)
	withPreviewPanel(t, func(panel *Panel) {
		panel.selectRow(3)
		panel.setPreview(content)
		image := panel.previewImage.Send(sel("image"))
		row := objc.Send[CGRect](panel.table, sel("rectOfRow:"), int64(3))
		clip := panel.scroll.Send(sel("contentView"))
		clip.Send(sel("scrollToPoint:"), CGPoint{Y: row.Origin.Y + row.Size.Height + rowSpacing})
		panel.scroll.Send(sel("reflectScrolledClipView:"), clip)
		if objc.Send[bool](panel.previewPopover, sel("isShown")) || !panel.previewing {
			t.Error("offscreen anchor must hide only the popover, keeping its session")
		}
		assertPreviewResourceContent(t, panel, content)
		if panel.previewImage.Send(sel("image")) != image {
			t.Error("offscreen anchor discarded the active preview image")
		}
		panel.selectRow(3)
		assertPreviewPointsAtSelection(t, panel)
		assertPreviewResourceContent(t, panel, content)
		if panel.previewImage.Send(sel("image")) != image {
			t.Error("restoring the anchor replaced the active preview image")
		}
		// A session can also end while its anchor remains off screen, when
		// there is no visible popover left to deliver another close callback.
		clip.Send(sel("scrollToPoint:"), CGPoint{Y: row.Origin.Y + row.Size.Height + rowSpacing})
		panel.scroll.Send(sel("reflectScrolledClipView:"), clip)
		panel.setPreview(presentation.PreviewContent{})
		assertPreviewResourcesCleared(t, panel)
		panel.selectRow(3)
		if panel.previewing || objc.Send[bool](panel.previewPopover, sel("isShown")) {
			t.Error("returning to the anchor reopened a dismissed preview")
		}
	})
}

func TestPreviewDefersReleaseUntilCloseCallback(t *testing.T) {
	content := previewResourceTestContent(t)
	withPreviewPanel(t, func(panel *Panel) {
		panel.cx = previewTestEmitter(func(name string, _ any) {
			t.Errorf("programmatic close unexpectedly emitted %q", name)
		})
		panel.setPreview(content)
		completed := false
		center := objc.ID(class("NSNotificationCenter")).Send(sel("defaultCenter"))
		block := apple.NewBlock(func(_ objc.Block, _ objc.ID) { completed = true })
		observer := center.Send(sel("addObserverForName:object:queue:usingBlock:"),
			nsString("NSPopoverDidCloseNotification"), panel.previewPopover, objc.ID(0), objc.ID(block))
		block.Release()
		defer center.Send(sel("removeObserver:"), observer)
		panel.previewPopover.Send(sel("setAnimates:"), true)
		panel.setPreview(presentation.PreviewContent{})
		panel.setPreview(presentation.PreviewContent{})
		if completed {
			// AppKit may ignore animates, including when the system reduces
			// motion. A completed native close may release content immediately.
			assertPreviewResourcesCleared(t, panel)
			return
		}
		assertPreviewResourceContent(t, panel, content)
		// This explicitly exercises the callback boundary. The test harness
		// does not run the application event loop, so this is not evidence
		// that a real closing animation completed.
		panel.previewDelegate.Send(sel("popoverDidClose:"), objc.ID(0))
		assertPreviewResourcesCleared(t, panel)
	})
}

func TestPreviewKeepsReopenedContentAfterAnimatedClose(t *testing.T) {
	content := previewResourceTestContent(t)
	withPreviewPanel(t, func(panel *Panel) {
		panel.cx = previewTestEmitter(func(name string, _ any) {
			t.Errorf("programmatic close unexpectedly emitted %q", name)
		})
		panel.setPreview(content)
		panel.previewPopover.Send(sel("setAnimates:"), true)
		panel.setPreview(presentation.PreviewContent{})
		content.Title = "Reopened preview"
		panel.setPreview(content)
		waitForPreviewClose(panel)
		if !panel.previewing || !objc.Send[bool](panel.previewPopover, sel("isShown")) {
			t.Error("a pending native close dismissed the reopened preview")
		}
		assertPreviewResourceContent(t, panel, content)
		panel.setPreview(presentation.PreviewContent{})
	})
}

func TestPreviewKeepsLatestContentAfterNativeAnimatedClose(t *testing.T) {
	withPreviewPanel(t, func(panel *Panel) {
		panel.cx = previewTestEmitter(func(string, any) {})
		panel.previewPopover.Send(sel("setAnimates:"), true)
		panel.previewPopover.Send(sel("close"))
		for _, title := range []string{"First request", "Latest request"} {
			panel.setPreview(presentation.PreviewContent{Active: true, Title: title, Text: title})
		}
		waitForPreviewClose(panel)
		if !panel.previewing || !objc.Send[bool](panel.previewPopover, sel("isShown")) {
			t.Error("native close discarded the replacement preview")
		}
		if goString(panel.previewTitle.Send(sel("stringValue"))) != "Latest request" ||
			goString(panel.previewText.Send(sel("string"))) != "Latest request" {
			t.Error("native close did not retain the latest requested content")
		}
		panel.setPreview(presentation.PreviewContent{})
	})
}

func TestPreviewCanCancelReopenDuringAnimatedClose(t *testing.T) {
	content := previewResourceTestContent(t)
	withPreviewPanel(t, func(panel *Panel) {
		panel.cx = previewTestEmitter(func(name string, _ any) {
			t.Errorf("programmatic close unexpectedly emitted %q", name)
		})
		panel.setPreview(content)
		panel.previewPopover.Send(sel("setAnimates:"), true)
		panel.setPreview(presentation.PreviewContent{})
		panel.setPreview(content)
		panel.setPreview(presentation.PreviewContent{})
		waitForPreviewClose(panel)
		if panel.previewing || objc.Send[bool](panel.previewPopover, sel("isShown")) {
			t.Error("cancelled replacement reopened the preview")
		}
		assertPreviewResourcesCleared(t, panel)
	})
}

func waitForPreviewClose(panel *Panel) {
	loop := objc.ID(class("NSRunLoop")).Send(sel("mainRunLoop"))
	deadline := time.Now().Add(time.Second)
	for panel.previewClosing && time.Now().Before(deadline) {
		until := objc.ID(class("NSDate")).Send(sel("dateWithTimeIntervalSinceNow:"), 0.01)
		loop.Send(sel("runUntilDate:"), until)
	}
}

func TestPreviewReleasesContentWhenAnimatedCloseCompletes(t *testing.T) {
	content := previewResourceTestContent(t)
	withPreviewPanel(t, func(panel *Panel) {
		panel.cx = previewTestEmitter(func(name string, _ any) {
			t.Errorf("programmatic close unexpectedly emitted %q", name)
		})
		panel.setPreview(content)
		completed := false
		center := objc.ID(class("NSNotificationCenter")).Send(sel("defaultCenter"))
		block := apple.NewBlock(func(_ objc.Block, _ objc.ID) { completed = true })
		observer := center.Send(sel("addObserverForName:object:queue:usingBlock:"),
			nsString("NSPopoverDidCloseNotification"), panel.previewPopover, objc.ID(0), objc.ID(block))
		block.Release()
		defer center.Send(sel("removeObserver:"), observer)
		panel.previewPopover.Send(sel("setAnimates:"), true)
		panel.setPreview(presentation.PreviewContent{})
		panel.setPreview(presentation.PreviewContent{})
		loop := objc.ID(class("NSRunLoop")).Send(sel("mainRunLoop"))
		deadline := time.Now().Add(time.Second)
		for !completed && time.Now().Before(deadline) {
			until := objc.ID(class("NSDate")).Send(sel("dateWithTimeIntervalSinceNow:"), 0.01)
			loop.Send(sel("runUntilDate:"), until)
		}
		if !completed {
			t.Error("native popover close did not complete through its run loop")
		}
		assertPreviewResourcesCleared(t, panel)
	})
}

func previewResourceTestContent(t *testing.T) presentation.PreviewContent {
	t.Helper()
	return presentation.PreviewContent{
		Active: true, Kind: "image", Title: "Synthetic image preview", Meta: "Synthetic metadata",
		Text:      strings.Repeat("Synthetic image fallback\n", 1024),
		ImagePath: writeHistoryRowTestImage(t, "preview-resources.png"),
	}
}

func assertPreviewResourceContent(t *testing.T, panel *Panel, content presentation.PreviewContent) {
	t.Helper()
	if panel.previewImage.Send(sel("image")) == 0 || panel.previewImageSize == (CGSize{}) {
		t.Error("active preview did not retain its image and measured size")
	}
	if goString(panel.previewText.Send(sel("string"))) != content.Text {
		t.Error("active preview text changed")
	}
	if goString(panel.previewTitle.Send(sel("stringValue"))) != content.Title ||
		goString(panel.previewMeta.Send(sel("stringValue"))) != content.Meta {
		t.Error("active preview header changed")
	}
}

func assertPreviewResourcesCleared(t *testing.T, panel *Panel) {
	t.Helper()
	if panel.previewImage.Send(sel("image")) != 0 {
		t.Error("dismissed preview still retains its image")
	}
	if panel.previewImageSize != (CGSize{}) {
		t.Error("dismissed preview still retains its measured image size")
	}
	for name, text := range map[string]objc.ID{
		"text":  panel.previewText.Send(sel("string")),
		"title": panel.previewTitle.Send(sel("stringValue")),
		"meta":  panel.previewMeta.Send(sel("stringValue")),
	} {
		if objc.Send[uint](text, sel("length")) != 0 {
			t.Errorf("dismissed preview still retains its %s", name)
		}
	}
}
