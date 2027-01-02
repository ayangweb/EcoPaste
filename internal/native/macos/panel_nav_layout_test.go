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

var panelNavTestGroups = []presentation.GroupOption{
	{ID: "g1", Name: "工作"},
	{ID: "g2", Name: "常用链接"},
}

func newPanelNavLayoutFixture() (*panelNav, func()) {
	return newPanelNavFixture(panelNavTestGroups)
}

func newPanelNavFixture(groups []presentation.GroupOption) (*panelNav, func()) {
	registerPanelOnce.Do(registerPanelTargets)
	nav := &panelNav{
		panel:   &Panel{groups: groups},
		surface: objc.ID(class("NSView")).Send(sel("new")),
		effect:  objc.ID(class("NSView")).Send(sel("new")),
		tint:    objc.ID(class("NSView")).Send(sel("new")),
		plus:    objc.ID(class("NSButton")).Send(sel("new")),
		width:   420,
	}
	nav.syncItems()
	nav.applySelection("", false)
	return nav, func() {
		nav.releaseCapsules()
		nav.plus.Send(sel("release"))
		nav.tint.Send(sel("release"))
		nav.effect.Send(sel("release"))
		nav.surface.Send(sel("release"))
	}
}

func itemLabels(items []panelNavItem) []string {
	labels := make([]string, len(items))
	for index, item := range items {
		labels[index] = item.label
	}
	return labels
}

func referencePanelNavLabels() []string {
	labels := []string{i18n.T(i18n.PanelAll), i18n.T(i18n.PanelFavorites)}
	for _, group := range panelNavTestGroups {
		labels = append(labels, group.Name)
	}
	return labels
}

// hiddenCapsules splits the capsules into the ones the bar shows and the ones
// it drops past its width.
func hiddenCapsules(nav *panelNav, pad, gap float64) int {
	limit := nav.width - panelNavPaddingEnd - panelNavActionSize
	x := panelNavPadding
	for index := range nav.capsules {
		width := capsuleWidth(nav.items[index].label, pad)
		if index >= panelNavFixedCapsules && x+width > limit {
			return index
		}
		x += width + gap
	}
	return len(nav.capsules)
}

func TestPanelNavGroupDotsUseDistinctPaletteColors(t *testing.T) {
	if got := panelNavGroupDotColor(0); got != "systemIndigoColor" {
		t.Fatalf("first group dot = %q, want systemIndigoColor", got)
	}
	if got := panelNavGroupDotColor(1); got != "systemOrangeColor" {
		t.Fatalf("second group dot = %q, want systemOrangeColor", got)
	}
	if panelNavGroupDotColor(0) == panelNavGroupDotColor(1) {
		t.Fatal("neighboring group dots must use different system colors")
	}
	if got, want := panelNavGroupDotColor(presentation.GroupDotPaletteSize), panelNavGroupDotColor(0); got != want {
		t.Fatalf("palette wrap dot = %q, want %q", got, want)
	}
	items := (&Panel{groups: panelNavTestGroups}).navItems()
	groupItems := items[panelNavFixedCapsules:]
	if len(groupItems) != len(panelNavTestGroups) {
		t.Fatalf("group items = %d, want %d", len(groupItems), len(panelNavTestGroups))
	}
	if groupItems[0].dot == groupItems[1].dot {
		t.Fatalf("group dots = %q and %q, want distinct colors", groupItems[0].dot, groupItems[1].dot)
	}
}

func TestPanelNavLayoutMatchesReference(t *testing.T) {
	previous := i18n.Current()
	defer i18n.SetLanguage(string(previous))
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		nav, close := newPanelNavLayoutFixture()
		defer close()
		for _, language := range []i18n.Language{i18n.LanguageZhCN, i18n.LanguageEnUS, i18n.LanguageZhCN} {
			i18n.SetLanguage(string(language))
			nav.refreshLanguage()
			labels := itemLabels(nav.items)
			if want := referencePanelNavLabels(); !slices.Equal(labels, want) {
				t.Errorf("%s: labels = %v, want %v", language, labels, want)
			}
			threshold := nav.usedWidth(panelNavCapsulePad, panelNavCapsuleGap)
			for _, width := range []float64{200, 320, 420, 600, threshold - 0.01, threshold, threshold + 0.01} {
				nav.width = width
				nav.layout()
				pad, gap := panelNavCapsulePad, panelNavCapsuleGap
				if threshold > width {
					pad, gap = panelNavCompactPad, panelNavCompactGap
				}
				if nav.pad != pad {
					t.Errorf("%s width %.2f: pad = %.2f, want %.2f", language, width, nav.pad, pad)
				}
				visible := hiddenCapsules(nav, pad, gap)
				x := panelNavPadding
				for index, capsule := range nav.capsules[:visible] {
					want := CGRect{
						Origin: CGPoint{X: x, Y: (panelNavHeight - panelNavCapsuleH) / 2},
						Size:   CGSize{Width: capsuleWidth(labels[index], pad), Height: panelNavCapsuleH},
					}
					if frame := objc.Send[CGRect](capsule, sel("frame")); frame != want {
						t.Errorf("%s width %.2f capsule %d: frame = %+v, want %+v", language, width, index, frame, want)
					}
					if hidden := objc.Send[bool](capsule, sel("isHidden")); hidden {
						t.Errorf("%s width %.2f capsule %d: visible capsule is hidden", language, width, index)
					}
					x += want.Size.Width + gap
				}
				for _, capsule := range nav.capsules[visible:] {
					if hidden := objc.Send[bool](capsule, sel("isHidden")); !hidden {
						t.Errorf("%s width %.2f: overflowing capsule stays visible", language, width)
					}
				}
				want := CGRect{
					Origin: CGPoint{X: width - panelNavPaddingEnd - panelNavActionSize, Y: (panelNavHeight - panelNavActionSize) / 2},
					Size:   CGSize{Width: panelNavActionSize, Height: panelNavActionSize},
				}
				if frame := objc.Send[CGRect](nav.plus, sel("frame")); frame != want {
					t.Errorf("%s width %.2f: plus frame = %+v, want %+v", language, width, frame, want)
				}
			}
			for index, capsule := range nav.capsules {
				if got := goString(capsule.Send(sel("accessibilityLabel"))); got != labels[index] {
					t.Errorf("%s capsule %d: accessibility label = %q, want %q", language, index, got, labels[index])
				}
			}
			if got, want := goString(nav.plus.Send(sel("accessibilityLabel"))), i18n.T(i18n.PanelNewGroup); got != want {
				t.Errorf("%s: plus accessibility label = %q, want %q", language, got, want)
			}
		}
	})
}

// TestPanelNavSelectionFollowsCollection guards the capsule highlight: the
// bar selects one collection at a time (all, favorites or a group), while the
// content category lives in the filter menu and does not affect this state.
func TestPanelNavSelectionFollowsCollection(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		nav, close := newPanelNavLayoutFixture()
		defer close()
		nav.applySelection("", false)
		if !nav.isSelected(nav.items[0]) {
			t.Error("all capsule is not selected without a group or favorites")
		}
		nav.applySelection("", true)
		if nav.isSelected(nav.items[0]) || !nav.isSelected(nav.items[1]) {
			t.Error("favorites capsule is not the only selected capsule")
		}
		nav.applySelection("g2", false)
		if nav.isSelected(nav.items[0]) || nav.isSelected(nav.items[1]) {
			t.Error("favorites or all stayed selected while a group is active")
		}
		if !nav.isSelected(nav.items[3]) {
			t.Error("group capsule is not selected for the active group")
		}
	})
}

func TestPanelNavDrawingMatchesReference(t *testing.T) {
	previous := i18n.Current()
	defer i18n.SetLanguage(string(previous))
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		nav, close := newPanelNavLayoutFixture()
		defer close()
		nav.width = 420
		for _, language := range []i18n.Language{i18n.LanguageZhCN, i18n.LanguageEnUS, i18n.LanguageZhCN} {
			i18n.SetLanguage(string(language))
			nav.refreshLanguage()
			nav.layout()
			for _, item := range nav.items {
				for _, state := range []string{"idle", "hover", "selected"} {
					nav.applySelection("no-group", false)
					hover := &transition{}
					if state == "hover" {
						hover.value = 0.5
					} else if state == "selected" {
						nav.applySelection(item.groupID, item.filter == "favorite")
					}
					capsule := nav.capsules[nav.itemIndex(item)]
					navCapsuleHovers[capsule] = hover
					actual := renderPanelNavCapsule(capsule, drawNavCapsule)
					want := renderPanelNavCapsule(capsule, referenceDrawNavCapsule)
					if !objc.Send[bool](actual, sel("isEqualToData:"), want) {
						t.Errorf("%s capsule %q %s: rendered output differs from reference", language, item.label, state)
					}
					actual.Send(sel("release"))
					want.Send(sel("release"))
					delete(navCapsuleHovers, capsule)
				}
			}
		}
	})
}

// TestPanelNavEllipsizesLongGroupNames keeps one long group name from
// squeezing the other capsules out of the bar: the drawn label is shortened,
// the accessibility label keeps the full name.
func TestPanelNavEllipsizesLongGroupNames(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		const name = "一个非常非常非常非常非常非常非常长的分组名称"
		nav, close := newPanelNavFixture([]presentation.GroupOption{{ID: "g1", Name: name}})
		defer close()
		nav.width = 420
		nav.layout()

		if got := goString(nav.capsules[2].Send(sel("accessibilityLabel"))); got != name {
			t.Errorf("accessibility label = %q, want the full name %q", got, name)
		}
		label := capsuleLabel(name)
		if !strings.HasSuffix(label, "…") {
			t.Errorf("capsule label %q is not ellipsized", label)
		}
		if width := textWidth(label, panelNavTitleSize); width > panelNavCapsuleTextMax {
			t.Errorf("capsule label width = %.2f, want at most %.2f", width, panelNavCapsuleTextMax)
		}
		if hidden := objc.Send[bool](nav.capsules[2], sel("isHidden")); hidden {
			t.Error("long group capsule is hidden instead of shortened")
		}
	})
}

// itemIndex finds the capsule index of an item; items and capsules stay in
// the same order.
func (n *panelNav) itemIndex(item panelNavItem) int {
	for index, candidate := range n.items {
		if candidate == item {
			return index
		}
	}
	return -1
}

func renderPanelNavCapsule(capsule objc.ID, draw func(objc.ID, objc.SEL, CGRect)) objc.ID {
	image := objc.ID(class("NSImage")).Send(sel("alloc")).Send(sel("initWithSize:"), bounds(capsule).Size)
	defer image.Send(sel("release"))
	image.Send(sel("lockFocus"))
	draw(capsule, sel("drawRect:"), bounds(capsule))
	image.Send(sel("unlockFocus"))
	return image.Send(sel("TIFFRepresentation")).Send(sel("retain"))
}

func referenceDrawNavCapsule(self objc.ID, _ objc.SEL, _ CGRect) {
	nav := navsByCapsule[self]
	index := int(objc.Send[int64](self, sel("tag")))
	item := nav.items[index]
	capsuleRect := bounds(self)
	selected := nav.isSelected(item)
	hover := navCapsuleHovers[self].value
	if selected {
		fillRoundedRect(capsuleRect, panelNavCapsuleH/2, navCapsuleFill(self, true))
	} else if hover > 0.001 {
		fillRoundedRect(capsuleRect, panelNavCapsuleH/2, fadeColor(navCapsuleFill(self, false), hover))
	}
	dotRect := CGRect{
		Origin: CGPoint{X: nav.pad, Y: (capsuleRect.Size.Height - panelNavDotSize) / 2},
		Size:   CGSize{Width: panelNavDotSize, Height: panelNavDotSize},
	}
	dotColor := objc.ID(classNSColor).Send(sel(item.dot))
	path := objc.ID(class("NSBezierPath")).Send(sel("bezierPathWithOvalInRect:"), dotRect)
	dotColor.Send(sel("setFill"))
	path.Send(sel("fill"))
	label := capsuleLabel(item.label)
	textColor := objc.ID(classNSColor).Send(sel("labelColor"))
	if !selected {
		textColor = textColor.Send(sel("colorWithAlphaComponent:"), panelNavLabelAlpha)
	}
	attributes := objc.ID(class("NSMutableDictionary")).Send(sel("dictionary"))
	attributes.Send(sel("setObject:forKey:"), systemFont(panelNavTitleSize), nsString("NSFont"))
	attributes.Send(sel("setObject:forKey:"), textColor, nsString("NSColor"))
	textSize := objc.Send[CGSize](nsString(label), sel("sizeWithAttributes:"), attributes)
	textX := nav.pad + panelNavDotSize + panelNavDotLabelGap
	textRect := CGRect{
		Origin: CGPoint{X: textX, Y: (capsuleRect.Size.Height - textSize.Height) / 2},
		Size:   CGSize{Width: capsuleRect.Size.Width - textX - nav.pad, Height: textSize.Height},
	}
	nsString(label).Send(sel("drawInRect:withAttributes:"), textRect, attributes)
}
