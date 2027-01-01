//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
)

func TestSettingsMouseActionsShareCardAndHaveRowHints(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		view.SetProp("tab", "interaction")

		fields := map[string]*settingsField{}
		for _, field := range view.fields {
			if field.tab == "interaction" {
				fields[field.path] = field
			}
		}
		left, middle := fields["content.autoPaste"], fields["window.middleClick"]
		if left == nil || middle == nil {
			t.Fatal("mouse action controls are missing")
		}
		document := left.control.Send(sel("superview"))
		subviews := document.Send(sel("subviews"))
		var cards []CGRect
		for index := uint(0); index < send[uint](subviews, sel("count")); index++ {
			child := subviews.Send(sel("objectAtIndex:"), index)
			if send[bool](child, sel("isKindOfClass:"), classNSBox) && send[int64](child, sel("boxType")) == 4 {
				cards = append(cards, send[CGRect](child, sel("frame")))
			}
		}
		groups := [][]string{
			{"window.position", "window.clearFiltersOnOpen", "window.scrollToTopOnOpen"},
			{"content.autoPaste", "window.middleClick"},
			{"content.copyThenHideWindow", "content.updateOnReuse", "content.autoFavorite", "content.showOriginalPreview"},
			{"sounds.copy.effect", "sounds.paste.effect"},
		}
		if len(cards) != len(groups) {
			t.Fatalf("interaction has %d cards, want %d", len(cards), len(groups))
		}
		for index, paths := range groups {
			card := cards[index]
			if card.Size.Height != float64(len(paths))*settingsRowHeight {
				t.Errorf("card %d height = %v, want %d rows", index, card.Size.Height, len(paths))
			}
			for row, path := range paths {
				field := fields[path]
				if field == nil {
					t.Fatalf("interaction control %q is missing", path)
				}
				frame := send[CGRect](field.control, sel("frame"))
				want := card.Origin.Y + (float64(row)+0.5)*settingsRowHeight
				if center := frame.Origin.Y + frame.Size.Height/2; center != want {
					t.Errorf("%s center = %v, want %v in card %d row %d", path, center, want, index, row)
				}
			}
		}

		window := objc.ID(class("NSWindow")).Send(sel("alloc")).Send(
			sel("initWithContentRect:styleMask:backing:defer:"),
			CGRect{Size: CGSize{Width: settingsWidth, Height: view.pageHeights["interaction"]}}, uint64(1), uint64(2), false)
		window.Send(sel("setReleasedWhenClosed:"), false)
		defer window.Send(sel("release"))
		defer window.Send(sel("close"))
		window.Send(sel("setContentView:"), view.view)
		window.Send(sel("orderFront:"), objc.ID(0))

		for _, row := range []struct {
			field *settingsField
			hint  i18n.Key
		}{
			{left, i18n.SettingsInteractionIntro},
			{middle, i18n.SettingsMiddleClickHint},
		} {
			var info *settingsInfo
			for _, button := range view.infoButtons {
				if candidate := settingsInfos[button]; candidate.key == row.hint {
					if info != nil {
						t.Fatalf("%s has duplicate help buttons", row.field.path)
					}
					info = candidate
				}
			}
			if info == nil {
				t.Fatalf("%s has no help button", row.field.path)
			}
			control := send[CGRect](row.field.control, sel("frame"))
			hint := send[CGRect](info.button, sel("frame"))
			if hint.Origin.Y+hint.Size.Height/2 != control.Origin.Y+control.Size.Height/2 ||
				hint.Origin.X+hint.Size.Width >= control.Origin.X {
				t.Errorf("%s help is not aligned beside its row title", row.field.path)
			}
			if info.detail != 0 || send[uint](info.view.Send(sel("subviews")), sel("count")) != 1 {
				t.Errorf("%s help has extra detail or status rows", row.field.path)
			}
			if send[bool](info.popover, sel("isShown")) {
				t.Errorf("%s help is visible before hover", row.field.path)
			}
			info.popover.Send(sel("setAnimates:"), false)
			info.button.Send(sel("mouseEntered:"), objc.ID(0))
			if !send[bool](info.popover, sel("isShown")) || goString(info.label.Send(sel("stringValue"))) != i18n.T(row.hint) {
				t.Errorf("%s hover did not reveal its own help", row.field.path)
			}
			info.button.Send(sel("mouseExited:"), objc.ID(0))
			if send[bool](info.popover, sel("isShown")) {
				t.Errorf("%s help remained visible after hover", row.field.path)
			}
		}
	})
}
