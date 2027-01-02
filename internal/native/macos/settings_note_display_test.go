//go:build darwin

package macos

import (
	"slices"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ebitengine/purego/objc"
)

func noteDisplaySettingsFields(view *SettingsView) map[string]*settingsField {
	fields := make(map[string]*settingsField, len(view.fields))
	for _, field := range view.fields {
		fields[field.path] = field
	}
	return fields
}

func TestSettingsNoteDisplayStaysInContentProcessingOrder(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		fields := noteDisplaySettingsFields(view)
		note := fields["content.noteDisplay"]
		if note == nil {
			t.Fatal("note display control is missing")
		}
		if note.tab != "interaction" || note.kind != "popup" || !send[bool](note.control, sel("isKindOfClass:"), class("NSPopUpButton")) {
			t.Fatal("note display is not a native Interaction popup")
		}
		if !slices.Equal(note.options, []string{string(settings.NoteDisplayBoth), string(settings.NoteDisplayHover), string(settings.NoteDisplayOnly)}) {
			t.Errorf("note display options = %v", note.options)
		}
		if len(note.choices) != 3 || note.choices[0].Key != i18n.SettingsNoteDisplayBoth || note.choices[1].Key != i18n.SettingsNoteDisplayHover || note.choices[2].Key != i18n.SettingsNoteDisplayOnly {
			t.Errorf("note display choices = %+v", note.choices)
		}
		document := note.control.Send(sel("superview"))
		children := document.Send(sel("subviews"))
		var contentCard CGRect
		for index := uint(0); index < send[uint](children, sel("count")); index++ {
			child := children.Send(sel("objectAtIndex:"), index)
			if !send[bool](child, sel("isKindOfClass:"), classNSBox) || send[int64](child, sel("boxType")) != 4 {
				continue
			}
			frame := send[CGRect](child, sel("frame"))
			control := send[CGRect](note.control, sel("frame"))
			if control.Origin.Y >= frame.Origin.Y && control.Origin.Y+control.Size.Height <= frame.Origin.Y+frame.Size.Height {
				contentCard = frame
			}
		}
		if contentCard.Size.Height != 4*settingsRowHeight {
			t.Fatalf("content processing card = %+v, want four rows", contentCard)
		}
		for index, path := range []string{"content.copyThenHideWindow", "content.updateOnReuse", "content.autoFavorite", "content.noteDisplay"} {
			field := fields[path]
			if field == nil {
				t.Fatalf("missing content setting %s", path)
			}
			frame := send[CGRect](field.control, sel("frame"))
			want := contentCard.Origin.Y + (float64(index)+0.5)*settingsRowHeight
			if frame.Origin.Y+frame.Size.Height/2 != want || frame.Size.Height != settingsControlHeight {
				t.Errorf("%s frame %+v is not centered at content row %d", path, frame, index)
			}
		}
	})
}

func TestSettingsNoteDisplayUsesThreeExclusiveModes(t *testing.T) {
	onMain(func() {
		view, changes := newTestSettingsView(t)
		fields := noteDisplaySettingsFields(view)
		note := fields["content.noteDisplay"]
		if note == nil {
			t.Fatal("note display control is missing")
		}
		view.apply(presentation.SettingsValues{NoteDisplay: string(settings.Default().Clipboard.Content.NoteDisplay)})
		if selected := send[int64](note.control, sel("indexOfSelectedItem")); selected != 1 {
			t.Errorf("default selection = %d, want hover at index 1", selected)
		}
		for index, mode := range []settings.NoteDisplay{settings.NoteDisplayBoth, settings.NoteDisplayHover, settings.NoteDisplayOnly} {
			*changes = nil
			view.apply(presentation.SettingsValues{NoteDisplay: string(mode)})
			if selected := send[int64](note.control, sel("indexOfSelectedItem")); selected != int64(index) {
				t.Errorf("mode %q selects index %d, want %d", mode, selected, index)
			}
			if !send[bool](note.control, sel("isEnabled")) {
				t.Error("note display popup is disabled")
			}
			if len(*changes) != 0 {
				t.Errorf("loading mode %q emitted settings changes: %+v", mode, *changes)
			}
			note.control.Send(sel("selectItemAtIndex:"), int64(index))
			settingsPopupChanged(0, 0, note.control)
			if len(*changes) != 1 || (*changes)[0].Path != "content.noteDisplay" || (*changes)[0].Value != string(mode) {
				t.Errorf("selecting mode %q emitted %+v", mode, *changes)
			}
		}
	})
}

func TestSettingsNoteDisplayHelpAndLabelsInBothLanguages(t *testing.T) {
	onMain(func() {
		previous := i18n.Current()
		defer i18n.SetLanguage(string(previous))
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		view.SetProp("tab", "interaction")
		fields := noteDisplaySettingsFields(view)
		if fields["content.noteDisplay"] == nil {
			t.Fatal("note display control is missing")
		}
		window := objc.ID(class("NSWindow")).Send(sel("alloc")).Send(
			sel("initWithContentRect:styleMask:backing:defer:"),
			CGRect{Size: CGSize{Width: settingsWidth, Height: view.pageHeights["interaction"]}}, uint64(1), uint64(2), false)
		window.Send(sel("setReleasedWhenClosed:"), false)
		defer window.Send(sel("release"))
		defer window.Send(sel("close"))
		window.Send(sel("setContentView:"), view.view)
		window.Send(sel("orderFront:"), objc.ID(0))
		for _, language := range []string{"en-US", "zh-CN"} {
			i18n.SetLanguage(language)
			view.applyLanguage(language)
			view.apply(presentation.SettingsValues{NoteDisplay: string(settings.NoteDisplayBoth)})
			for _, row := range []struct {
				path        string
				title, hint i18n.Key
			}{
				{"content.noteDisplay", i18n.SettingsNoteDisplay, i18n.SettingsNoteDisplayHint},
			} {
				field := fields[row.path]
				if field == nil {
					t.Fatalf("%s control is missing", row.path)
				}
				field.control.Send(sel("display"))
				control := send[CGRect](field.control, sel("frame"))
				children := field.control.Send(sel("superview")).Send(sel("subviews"))
				foundTitle := false
				for index := uint(0); index < send[uint](children, sel("count")); index++ {
					child := children.Send(sel("objectAtIndex:"), index)
					if !send[bool](child, sel("isKindOfClass:"), classNSTextField) {
						continue
					}
					text := goString(child.Send(sel("stringValue")))
					if text == i18n.T(row.hint) {
						t.Errorf("%s %s help appears inline", language, row.path)
					}
					if text == i18n.T(row.title) {
						foundTitle = true
						if width := settingsTextWidth(text, systemFont(13)); width > send[CGRect](child, sel("frame")).Size.Width {
							t.Errorf("%s %s title is clipped", language, row.path)
						}
					}
				}
				if !foundTitle {
					t.Errorf("%s %s title is missing", language, row.path)
				}
				var info *settingsInfo
				for _, button := range view.infoButtons {
					if candidate := settingsInfos[button]; candidate.key == row.hint {
						if info != nil {
							t.Fatalf("%s has duplicate help buttons", row.path)
						}
						info = candidate
					}
				}
				if info == nil {
					t.Fatalf("%s has no help button", row.path)
				}
				frame := send[CGRect](info.button, sel("frame"))
				if frame.Origin.Y+frame.Size.Height/2 != control.Origin.Y+control.Size.Height/2 || frame.Origin.X+frame.Size.Width+settingsInfoButtonGap > control.Origin.X {
					t.Errorf("%s %s help does not fit beside its title", language, row.path)
				}
				if info.detail != 0 || send[uint](info.view.Send(sel("subviews")), sel("count")) != 1 {
					t.Errorf("%s help has extra status or detail rows", row.path)
				}
				if send[bool](info.popover, sel("isShown")) {
					t.Errorf("%s help is shown before hover", row.path)
				}
				info.popover.Send(sel("setAnimates:"), false)
				info.button.Send(sel("mouseEntered:"), objc.ID(0))
				if !send[bool](info.popover, sel("isShown")) || goString(info.label.Send(sel("stringValue"))) != i18n.T(row.hint) {
					t.Errorf("%s %s hover did not show its localized help", language, row.path)
				}
				info.button.Send(sel("mouseExited:"), objc.ID(0))
				if send[bool](info.popover, sel("isShown")) {
					t.Errorf("%s help remains after hover", row.path)
				}
			}
			note := fields["content.noteDisplay"]
			for index, key := range []i18n.Key{i18n.SettingsNoteDisplayBoth, i18n.SettingsNoteDisplayHover, i18n.SettingsNoteDisplayOnly} {
				if title := goString(note.control.Send(sel("itemTitleAtIndex:"), int64(index))); title != i18n.T(key) {
					t.Errorf("%s note option %d = %q", language, index, title)
				}
				view.apply(presentation.SettingsValues{NoteDisplay: note.options[index]})
				if selected := settingsPopupTitle(note.control); selected != i18n.T(key) {
					t.Errorf("%s note selection = %q, want %q", language, selected, i18n.T(key))
				}
				frame := bounds(note.control)
				textWidth := frame.Size.Width - settingsPopupTextInset - settingsPopupGap - settingsPopupIconSize - settingsPopupIconInset
				if want := settingsTextWidth(i18n.T(key), systemFont(13)); want > textWidth+1 {
					t.Errorf("%s selected note display text is clipped: need %.1f, have %.1f", language, want, textWidth)
				}
			}
		}
	})
}
