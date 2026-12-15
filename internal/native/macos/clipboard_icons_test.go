//go:build darwin

package macos

import (
	"testing"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/core"
)

var testClipboardIcons = []clipboardIcon{
	clipboardIconPin, clipboardIconPinFilled, clipboardIconFilter,
	clipboardIconSettings, clipboardIconTrash, clipboardIconKeyboard,
	clipboardIconPlus, clipboardIconStar, clipboardIconStarFilled,
	clipboardIconCopy, clipboardIconClipboard, clipboardIconFileText,
	clipboardIconFolder, clipboardIconFolderOpen, clipboardIconExternalLink, clipboardIconMail,
	clipboardIconPhoto, clipboardIconPhotoDown, clipboardIconFiles,
	clipboardIconPalette,
	clipboardIconNote, clipboardIconPencil, clipboardIconX,
	clipboardIconArrowRight,
}

func TestClipboardIconsHaveSources(t *testing.T) {
	for _, icon := range testClipboardIcons {
		if clipboardIconSources[icon] == nil {
			t.Errorf("%q has no SVG source", icon)
		}
	}
}

func TestClipboardIconsUseSupportedSVGOps(t *testing.T) {
	supported := map[core.DrawKind]bool{
		core.DrawSave: true, core.DrawRestore: true,
		core.DrawTranslate: true, core.DrawScale: true, core.DrawRotate: true,
		core.DrawTransform: true, core.DrawSetTransform: true,
		core.DrawBeginPath: true, core.DrawMoveTo: true, core.DrawLineTo: true,
		core.DrawQuadTo: true, core.DrawCubicTo: true, core.DrawClosePath: true,
		core.DrawFill: true, core.DrawStroke: true, core.DrawClip: true,
		core.DrawFillColor: true, core.DrawStrokeColor: true,
		core.DrawLineWidth: true, core.DrawLineCap: true, core.DrawLineJoin: true,
		core.DrawAlpha: true,
	}
	for _, icon := range testClipboardIcons {
		source := clipboardIconSources[icon]
		if source == nil {
			continue
		}
		svg := source()
		width, height := svg.Size()
		drawing := core.NewDrawing(nil)
		svg.Draw(drawing, core.Size{Width: width, Height: height}, core.RGB(0))
		for _, op := range drawing.Ops {
			if !supported[op.Kind] {
				t.Errorf("%q records unsupported draw op %d", icon, op.Kind)
			}
		}
	}
}

func TestClipboardIconsRenderTemplateImages(t *testing.T) {
	for _, icon := range testClipboardIcons {
		image := clipboardIconImage(icon, 16)
		if image == 0 {
			t.Errorf("%q rendered no image", icon)
			continue
		}
		onMain(func() {
			if !send[bool](image, sel("isTemplate")) {
				t.Errorf("%q image is not a template", icon)
			}
			reps := send[objc.ID](image, sel("representations"))
			if count := send[uint](reps, sel("count")); count != 2 {
				t.Errorf("%q image has %d representations, want 2", icon, count)
			}
		})
	}
}

func TestNoticeHostIconsFollowOwner(t *testing.T) {
	onMain(func() {
		panel := &noticeHost{tablerIcons: true}
		settings := &noticeHost{}
		if panel.closeIcon() == 0 || settings.closeIcon() == 0 || panel.closeIcon() == settings.closeIcon() {
			t.Error("panel and settings notices should use different close icons")
		}
		if panel.actionIcon() == 0 || settings.actionIcon() == 0 || panel.actionIcon() == settings.actionIcon() {
			t.Error("panel and settings notices should use different action icons")
		}
	})
}
