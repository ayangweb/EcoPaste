//go:build darwin

package macos

import (
	"math"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func settingsButtonStateFor(t *testing.T, button objc.ID) *settingsButtonState {
	t.Helper()
	state := settingsButtons[button]
	if state == nil {
		t.Fatal("button is not registered with the shared component")
	}
	return state
}

func settingsButtonTestButton(t *testing.T, text string, variant settingsButtonVariant, minWidth float64) objc.ID {
	t.Helper()
	registerSettingsButtonOnce.Do(registerSettingsButtonTargets)
	button := newSettingsButton(text, variant, settingsButtonHeight, minWidth, 0)
	t.Cleanup(func() { discardSettingsButton(button) })
	return button
}

func TestSettingsButtonVariantsShareCapsuleMetrics(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))

		text := "Export Backup…"
		if settingsButtonHeight != settingsControlHeight {
			t.Fatalf("button height = %v, want the shared control height %v", settingsButtonHeight, settingsControlHeight)
		}
		if permissionPillHeight != settingsControlHeight || permissionPillTextSize != settingsButtonTextSize {
			t.Fatalf("permission pill metrics diverged from the shared control metrics")
		}
		textWidth := settingsTextWidth(text, systemFont(settingsButtonTextSize))
		for _, variant := range []settingsButtonVariant{
			settingsButtonPrimary,
			settingsButtonOutline,
			settingsButtonDestructive,
			settingsButtonLink,
		} {
			button := settingsButtonTestButton(t, text, variant, 0)
			frame := send[CGRect](button, sel("frame"))
			if frame.Size.Height != settingsButtonHeight {
				t.Errorf("variant %d height = %v, want %v", variant, frame.Size.Height, settingsButtonHeight)
			}
			if got := settingsButtonCornerRadius(frame.Size.Height); got != frame.Size.Height/2 {
				t.Errorf("variant %d radius = %v, want %v", variant, got, frame.Size.Height/2)
			}
			padding := settingsButtonPaddingX
			if variant == settingsButtonLink {
				padding = settingsButtonLinkPaddingX
			}
			wantWidth := 2*padding + textWidth + settingsButtonTextSlack
			if math.Abs(frame.Size.Width-wantWidth) > 0.5 {
				t.Errorf("variant %d width = %v, want %v", variant, frame.Size.Width, wantWidth)
			}
			if got := send[float64](settingsButtonFont(variant), sel("pointSize")); got != settingsButtonTextSize {
				t.Errorf("variant %d font = %v, want %v", variant, got, settingsButtonTextSize)
			}
		}
	})
}

func TestSettingsButtonVariantsCarryDistinctWeights(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))

		type levels struct {
			variant settingsButtonVariant
			base    float64
			hover   float64
			pressed float64
		}
		cases := []levels{
			{settingsButtonOutline, 0, 0.05, 0.11},
		}
		for _, test := range cases {
			button := settingsButtonTestButton(t, "Change…", test.variant, 0)
			button.Send(sel("setAppearance:"), namedAppearance("NSAppearanceNameAqua"))
			state := settingsButtonStateFor(t, button)
			if got := settingsButtonFillAlpha(settingsButtonFill(state, button, true, false, 0)); math.Abs(got-test.base) > 1e-6 {
				t.Errorf("variant %d base alpha = %.3f, want %.3f", test.variant, got, test.base)
			}
			if got := settingsButtonFillAlpha(settingsButtonFill(state, button, true, false, 1)); math.Abs(got-test.hover) > 1e-6 {
				t.Errorf("variant %d hover alpha = %.3f, want %.3f", test.variant, got, test.hover)
			}
			if got := settingsButtonFillAlpha(settingsButtonFill(state, button, true, true, 0)); math.Abs(got-test.pressed) > 1e-6 {
				t.Errorf("variant %d pressed alpha = %.3f, want %.3f", test.variant, got, test.pressed)
			}
		}

		primary := settingsButtonTestButton(t, "Export Backup…", settingsButtonPrimary, 0)
		primary.Send(sel("setAppearance:"), namedAppearance("NSAppearanceNameAqua"))
		primaryState := settingsButtonStateFor(t, primary)
		if got := settingsButtonFillAlpha(settingsButtonFill(primaryState, primary, true, false, 0)); got < 0.99 {
			t.Errorf("primary rest fill alpha = %.3f, want an opaque accent", got)
		}
		if got := settingsButtonFillAlpha(settingsButtonFill(primaryState, primary, false, false, 0)); math.Abs(got-settingsButtonDisabledFill) > 1e-6 {
			t.Errorf("primary disabled fill alpha = %.3f, want %.3f", got, settingsButtonDisabledFill)
		}

		destructive := settingsButtonTestButton(t, "Restore Default…", settingsButtonDestructive, 0)
		destructive.Send(sel("setAppearance:"), namedAppearance("NSAppearanceNameAqua"))
		destructiveState := settingsButtonStateFor(t, destructive)
		base := settingsButtonFillAlpha(settingsButtonFill(destructiveState, destructive, true, false, 0))
		hover := settingsButtonFillAlpha(settingsButtonFill(destructiveState, destructive, true, false, 1))
		if base <= 0 || hover <= base {
			t.Errorf("destructive fill base %.3f hover %.3f, want a visible red wash", base, hover)
		}
		if got := settingsButtonBorder(destructiveState, destructive, true); got == 0 {
			t.Error("destructive button lost its hairline border")
		}
		if got := settingsButtonBorder(destructiveState, destructive, false); got == 0 {
			t.Error("disabled destructive button lost its border")
		}

		link := settingsButtonTestButton(t, "GitHub ↗", settingsButtonLink, 0)
		linkState := settingsButtonStateFor(t, link)
		for _, hover := range []float64{0, 0.5, 1} {
			if got := settingsButtonFill(linkState, link, true, false, hover); got != 0 {
				t.Errorf("link hover %v painted a background", hover)
			}
		}

		outline := settingsButtonTestButton(t, "Import Backup…", settingsButtonOutline, 0)
		outline.Send(sel("setAppearance:"), namedAppearance("NSAppearanceNameAqua"))
		outlineState := settingsButtonStateFor(t, outline)
		if got := settingsButtonBorder(outlineState, outline, true); got == 0 {
			t.Error("outline button lost its hairline border")
		}
		if got := settingsButtonBorder(outlineState, outline, false); got == 0 {
			t.Error("disabled outline button lost its border")
		}
	})
}

func TestSettingsButtonTextWeightsMatchHierarchy(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))

		primary := settingsButtonTestButton(t, "Export", settingsButtonPrimary, 0)
		primary.Send(sel("setAppearance:"), namedAppearance("NSAppearanceNameAqua"))
		primaryState := settingsButtonStateFor(t, primary)
		if got := settingsButtonTextColor(primaryState, primary, true, false, 0); !colorsEqual(got, objc.ID(classNSColor).Send(sel("whiteColor"))) {
			t.Error("primary text is not white")
		}
		if got := settingsButtonTextColor(primaryState, primary, false, false, 0); colorsEqual(got, objc.ID(classNSColor).Send(sel("whiteColor"))) {
			t.Error("disabled primary text kept the enabled color")
		}

		destructive := settingsButtonTestButton(t, "Clean", settingsButtonDestructive, 0)
		destructive.Send(sel("setAppearance:"), namedAppearance("NSAppearanceNameAqua"))
		destructiveState := settingsButtonStateFor(t, destructive)
		if got := settingsButtonTextColor(destructiveState, destructive, true, false, 0); !colorsEqual(got, objc.ID(classNSColor).Send(sel("systemRedColor"))) {
			t.Error("destructive text is not red")
		}

		link := settingsButtonTestButton(t, "GitHub ↗", settingsButtonLink, 0)
		link.Send(sel("setAppearance:"), namedAppearance("NSAppearanceNameAqua"))
		linkState := settingsButtonStateFor(t, link)
		if got := settingsButtonTextColor(linkState, link, true, false, 0); !colorsEqual(got, objc.ID(classNSColor).Send(sel("controlAccentColor"))) {
			t.Error("link text is not the accent color")
		}

		outline := settingsButtonTestButton(t, "Open", settingsButtonOutline, 0)
		outline.Send(sel("setAppearance:"), namedAppearance("NSAppearanceNameAqua"))
		outlineState := settingsButtonStateFor(t, outline)
		if got := settingsButtonTextColor(outlineState, outline, true, false, 0); !colorsEqual(got, objc.ID(classNSColor).Send(sel("labelColor"))) {
			t.Error("outline text is not the label color")
		}
	})
}

func TestSettingsButtonHugWidthKeepsRightEdge(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))

		registerSettingsButtonOnce.Do(registerSettingsButtonTargets)
		const rightEdge = 400.0
		button := newSettingsButton("上移", settingsButtonOutline, settingsButtonHeight, 90, rightEdge)
		defer discardSettingsButton(button)
		setSettingsButtonIcon(button, "chevron.up", settingsButtonIconSize)

		frame := send[CGRect](button, sel("frame"))
		if frame.Size.Width < 90 || frame.Origin.X+frame.Size.Width != rightEdge {
			t.Fatalf("initial frame = %+v, want min width 90 anchored to %v", frame, rightEdge)
		}
		minWidth := frame.Size.Width

		setSettingsButtonTitle(button, "Move Down")
		frame = send[CGRect](button, sel("frame"))
		if frame.Origin.X+frame.Size.Width != rightEdge {
			t.Errorf("right edge = %v, want %v", frame.Origin.X+frame.Size.Width, rightEdge)
		}
		if frame.Size.Width <= minWidth {
			t.Errorf("width = %v, want the longer title to grow leftwards", frame.Size.Width)
		}
		want := 2*settingsButtonPaddingX + settingsTextWidth("Move Down", systemFont(settingsButtonTextSize)) +
			settingsButtonTextSlack + settingsButtonIconSize + settingsButtonIconGap
		if math.Abs(frame.Size.Width-want) > 0.5 {
			t.Errorf("width = %v, want %v", frame.Size.Width, want)
		}
	})
}

func TestSettingsButtonDisabledDropsHoverAndStaysDimmed(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))

		button := settingsButtonTestButton(t, "View", settingsButtonOutline, 80)
		state := settingsButtonStateFor(t, button)
		state.hover.setTarget(1)
		state.hover.snap(1)
		button.Send(sel("setEnabled:"), false)
		if state.hover.value != 0 || state.hover.target != 0 {
			t.Errorf("disabled button kept hover=%v value=%v", state.hover.target, state.hover.value)
		}
		button.Send(sel("setAppearance:"), namedAppearance("NSAppearanceNameAqua"))
		if got := settingsButtonFillAlpha(settingsButtonFill(state, button, false, false, 0)); got > 0.03 {
			t.Errorf("disabled outline fill alpha = %.3f, want a barely visible wash", got)
		}
	})
}

func TestSettingsButtonsUseSharedComponentAndVariants(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))

		view, _ := newTestSettingsView(t)
		view.applyApps(presentation.SettingsValues{Apps: settingsAppsReconcileFixture()})
		if len(view.buttons) != 14 {
			t.Fatalf("settings buttons = %d, want 12 page actions and 2 source apps", len(view.buttons))
		}
		want := map[settingsButtonVariant]int{
			settingsButtonOutline:     7, // Open and Change directory, Export, Import, View, two app rules
			settingsButtonDestructive: 2, // Restore default, Clean
			settingsButtonLink:        5, // Update check, Source, Feedback, Diagnostics, Logs
		}
		seen := map[settingsButtonVariant]int{}
		for _, button := range view.buttons {
			if classID := button.Send(sel("class")); classID != objc.ID(settingsButtonClass) {
				t.Errorf("button %v is not the shared capsule component", button)
				continue
			}
			state := settingsButtonStateFor(t, button)
			if got := send[CGRect](button, sel("frame")).Size.Height; got != settingsButtonHeight {
				t.Errorf("button %v height = %v, want %v", button, got, settingsButtonHeight)
			}
			if action := button.Send(sel("action")); action == 0 {
				t.Errorf("button %v has no action", button)
			}
			seen[state.variant]++
		}
		for variant, count := range want {
			if seen[variant] != count {
				t.Errorf("variant %d count = %d, want %d", variant, seen[variant], count)
			}
		}

		buttons := append([]objc.ID(nil), view.buttons...)
		view.closeSettingsButtons()
		for _, button := range buttons {
			if settingsButtons[button] != nil {
				t.Errorf("closed settings kept button %v registered", button)
			}
			if settingsViews[button] != nil {
				t.Errorf("closed settings kept button %v owned", button)
			}
		}
	})
}

func TestSettingsButtonUnavailableGlyphIsIgnored(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))

		registerSettingsButtonOnce.Do(registerSettingsButtonTargets)
		button := newSettingsButton("Move Up", settingsButtonOutline, settingsButtonHeight, 90, 0)
		defer discardSettingsButton(button)
		state := settingsButtonStateFor(t, button)
		setSettingsButtonIcon(button, "a.symbol.that.does.not.exist", settingsButtonIconSize)
		if state.iconView != 0 || state.iconSize != 0 {
			t.Error("missing symbol created an icon view")
		}
	})
}

func TestSettingsButtonActionVariantsOnDataPage(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))

		view, _ := newTestSettingsView(t)
		readVariant := func(action string) settingsButtonVariant {
			t.Helper()
			return settingsButtonStateFor(t, settingsActionButton(t, view, action)).variant
		}
		if got := readVariant("exportBackupPressed:"); got != settingsButtonOutline {
			t.Errorf("export variant = %d, want outline", got)
		}
		if got := readVariant("importBackupPressed:"); got != settingsButtonOutline {
			t.Errorf("import variant = %d, want outline", got)
		}
		if got := readVariant("dataDirPressed:"); got != settingsButtonOutline {
			t.Errorf("change variant = %d, want outline", got)
		}
		if got := readVariant("defaultDataDirPressed:"); got != settingsButtonDestructive {
			t.Errorf("restore variant = %d, want destructive", got)
		}
		if got := readVariant("cleanCachePressed:"); got != settingsButtonDestructive {
			t.Errorf("clean variant = %d, want destructive", got)
		}
		if got := readVariant("openDataDirPressed:"); got != settingsButtonOutline {
			t.Errorf("open variant = %d, want outline", got)
		}
	})
}

func TestSettingsButtonEnglishLabelsFitTheirSlots(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))

		previous := i18n.Current()
		defer i18n.SetLanguage(string(previous))
		i18n.SetLanguage(string(i18n.LanguageEnUS))

		view, _ := newTestSettingsView(t)
		for _, button := range view.buttons {
			state := settingsButtonStateFor(t, button)
			title := goString(button.Send(sel("title")))
			if title == "" {
				continue
			}
			frame := send[CGRect](button, sel("frame"))
			need := 2*settingsButtonPaddingX + settingsTextWidth(title, settingsButtonFont(state.variant)) + settingsButtonTextSlack
			if state.variant == settingsButtonLink {
				need = 2*settingsButtonLinkPaddingX + settingsTextWidth(title, settingsButtonFont(state.variant)) + settingsButtonTextSlack
			}
			if frame.Size.Width+0.5 < need {
				t.Errorf("%q width %.1f clips its label (needs %.1f)", title, frame.Size.Width, need)
			}
		}
	})
}

func TestSettingsButtonClicksDispatchActions(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))

		view, changes := newTestSettingsView(t)
		for action, path := range map[string]string{
			"openDataDirPressed:":  "storage.open",
			"exportBackupPressed:": "backup.export",
		} {
			button := settingsActionButton(t, view, action)
			*changes = nil
			button.Send(sel("performClick:"), objc.ID(0))
			if len(*changes) != 1 || (*changes)[0].Path != path {
				t.Errorf("%s emitted %+v, want %s", action, *changes, path)
			}
		}
	})
}

func settingsActionButton(t *testing.T, view *SettingsView, action string) objc.ID {
	t.Helper()
	for _, button := range view.buttons {
		if button.Send(sel("action")) == objc.ID(sel(action)) {
			return button
		}
	}
	t.Fatalf("no button for %q", action)
	return 0
}

func settingsButtonFillAlpha(color objc.ID) float64 {
	if color == 0 {
		return 0
	}
	return send[float64](color, sel("alphaComponent"))
}

func colorsEqual(a, b objc.ID) bool {
	if a == 0 || b == 0 {
		return a == b
	}
	// Dynamic colors compare by their resolved RGBA in the current appearance.
	return send[bool](a, sel("isEqualTo:"), b)
}
