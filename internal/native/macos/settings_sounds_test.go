//go:build darwin

package macos

import (
	"slices"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func soundField(t *testing.T, view *SettingsView, path string) *settingsField {
	t.Helper()
	for _, field := range view.fields {
		if field.path == path {
			return field
		}
	}
	t.Fatalf("missing field %s", path)
	return nil
}

func TestSettingsSoundPickerActions(t *testing.T) {
	onMain(func() {
		view, changes := newTestSettingsView(t)
		copyField := soundField(t, view, "sounds.copy.effect")
		pasteField := soundField(t, view, "sounds.paste.effect")
		values := presentation.SettingsValues{
			CopySound:  presentation.SoundSettings{Effect: "tap"},
			PasteSound: presentation.SoundSettings{Effect: "drop"},
		}
		view.apply(values)
		checkVisibility := func(field *settingsField, visible bool) {
			t.Helper()
			for _, control := range []objc.ID{field.control, field.sound.preview} {
				if send[bool](control, sel("isHidden")) == visible {
					t.Errorf("%s expected visible=%v", field.path, visible)
				}
			}
		}
		checkChange := func(path string, value any) {
			t.Helper()
			if len(*changes) != 1 || (*changes)[0] != (presentation.SettingsChange{Path: path, Value: value}) {
				t.Errorf("got changes %+v, want %s = %v", *changes, path, value)
			}
			*changes = nil
		}
		selectChoice := func(value string) {
			t.Helper()
			index := slices.Index(copyField.options, value)
			if index < 0 {
				t.Errorf("missing choice %s in %v", value, copyField.options)
				return
			}
			copyField.control.Send(sel("selectItemAtIndex:"), int64(index))
			settingsPopupChanged(0, 0, copyField.control)
		}
		checkVisibility(copyField, false)
		checkVisibility(pasteField, false)
		settingsPreviewSoundPressed(0, 0, copyField.sound.preview)
		selectChoice("drop")
		values.CopySound.Enabled = true
		view.apply(values)
		checkVisibility(copyField, true)
		checkVisibility(pasteField, false)
		copyField.sound.preview.Send(sel("performClick:"), objc.ID(0))
		checkChange("sounds.copy.preview", nil)

		original := chooseSoundFile
		defer func() { chooseSoundFile = original }()
		chooseSoundFile = func(_ objc.ID, completion func(string, bool)) { completion("", false) }
		selectChoice("import")
		if len(*changes) != 0 || settingsPopupTitle(copyField.control) != i18n.T(i18n.SettingsSoundTap) {
			t.Error("cancelling import changed the selection")
		}
		chooseSoundFile = func(_ objc.ID, completion func(string, bool)) { completion("/tmp/tone.wav", true) }
		selectChoice("import")
		checkChange("sounds.copy.import", "/tmp/tone.wav")
		values.CopySound.Effect, values.CopySound.CustomName = "custom", "tone.wav"
		view.apply(values)
		selectChoice("chime")
		checkChange("sounds.copy.effect", "chime")
		values.CopySound.Effect = "chime"
		view.apply(values)
		selectChoice("custom")
		checkChange("sounds.copy.effect", "custom")
		values.CopySound.Effect = "custom"
		view.apply(values)
		selectChoice("remove")
		checkChange("sounds.copy.remove", nil)
		values.CopySound = presentation.SoundSettings{Effect: "tap"}
		values.PasteSound.Enabled = true
		view.apply(values)
		checkVisibility(copyField, false)
		checkVisibility(pasteField, true)
		if slices.Contains(copyField.options, "custom") || slices.Contains(copyField.options, "remove") {
			t.Error("removed sound still present in the menu")
		}
		pasteField.sound.preview.Send(sel("performClick:"), objc.ID(0))
		checkChange("sounds.paste.preview", nil)
	})
}

func TestSettingsSoundPickerLayoutAndLocalization(t *testing.T) {
	onMain(func() {
		previous := i18n.Current()
		defer i18n.SetLanguage(string(previous))
		view, _ := newTestSettingsView(t)
		name := strings.Repeat("长文件名", 12) + ".m4a"
		view.apply(presentation.SettingsValues{
			CopySound:  presentation.SoundSettings{Enabled: true, Effect: "custom", CustomName: name},
			PasteSound: presentation.SoundSettings{Enabled: true, Effect: "drop"},
		})
		copyField := soundField(t, view, "sounds.copy.effect")
		pasteField := soundField(t, view, "sounds.paste.effect")
		for _, language := range []string{"en-US", "zh-CN"} {
			i18n.SetLanguage(language)
			view.applyLanguage(language)
			if settingsPopupTitle(copyField.control) != name || goString(copyField.control.Send(sel("toolTip"))) != name {
				t.Errorf("%s lost the full custom file name", language)
			}
			if settingsPopupTitle(pasteField.control) != i18n.T(i18n.SettingsSoundDrop) {
				t.Errorf("%s lost the paste selection", language)
			}
			for _, field := range []*settingsField{copyField, pasteField} {
				image, _ := renderSettingsPopup(field.control, send[CGRect](field.control, sel("frame")), drawSettingsPopup)
				image.Send(sel("release"))
				if goString(field.sound.preview.Send(sel("title"))) != i18n.T(i18n.SettingsSoundPreview) {
					t.Errorf("%s preview title did not update", language)
				}
				toggle := soundField(t, view, field.sound.path+".enabled")
				left := settingsContentX + settingsRowInset + settingsTextWidth(i18n.T(field.title), systemFont(13))
				rowY := send[CGRect](toggle.control, sel("frame")).Origin.Y
				for _, control := range []objc.ID{field.control, field.sound.preview, toggle.control} {
					frame := send[CGRect](control, sel("frame"))
					if frame.Size.Height != settingsControlHeight || frame.Origin.Y != rowY || frame.Origin.X < left+soundControlGap-0.5 {
						t.Errorf("%s %s misaligned control %+v following %f", language, field.path, frame, left)
					}
					left = frame.Origin.X + frame.Size.Width
				}
			}
		}
	})
}

func TestSettingsSoundImportEmitsWhenPickerCompletes(t *testing.T) {
	onMain(func() {
		view, changes := newTestSettingsView(t)
		copyField := soundField(t, view, "sounds.copy.effect")
		view.apply(presentation.SettingsValues{
			CopySound: presentation.SoundSettings{Enabled: true, Effect: "tap"},
		})
		original := chooseSoundFile
		defer func() { chooseSoundFile = original }()
		var pending func(string, bool)
		chooseSoundFile = func(_ objc.ID, completion func(string, bool)) {
			pending = completion
		}
		index := slices.Index(copyField.options, "import")
		if index < 0 {
			t.Fatal("missing import choice")
		}
		copyField.control.Send(sel("selectItemAtIndex:"), int64(index))
		settingsPopupChanged(0, 0, copyField.control)
		if pending == nil || len(*changes) != 0 {
			t.Fatalf("import emitted before the picker completed: pending=%v changes=%+v", pending != nil, *changes)
		}
		pending("/tmp/tone.wav", true)
		if len(*changes) != 1 || (*changes)[0] != (presentation.SettingsChange{
			Path:  "sounds.copy.import",
			Value: "/tmp/tone.wav",
		}) {
			t.Errorf("changes after picker completion = %+v", *changes)
		}
	})
}
