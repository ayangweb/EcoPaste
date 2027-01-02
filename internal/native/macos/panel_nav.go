//go:build darwin

package macos

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

// The clipboard panel is two windows: this capsule bar above, and the
// history window below, which owns it as a child window. The bar has a
// frosted capsule surface of its own so it stays translucent over a dark
// desktop.

const (
	panelNavHeight      = 42.0
	panelNavGap         = 10.0
	panelNavPadding     = 12.0
	panelNavPaddingEnd  = 8.0
	panelNavCapsuleH    = 30.0
	panelNavCapsulePad  = 11.0
	panelNavDotSize     = 10.0
	panelNavDotLabelGap = 6.0
	panelNavCapsuleGap  = 5.0
	panelNavActionSize  = 24.0
	panelNavTitleSize   = 13.0
	panelNavLabelAlpha  = 0.66

	// panelNavCompactPad and panelNavCompactGap tighten the capsules when
	// the bar is too narrow for the default spacing.
	panelNavCompactPad = 6.0
	panelNavCompactGap = 2.0

	// panelNavFixedCapsules is how many category capsules always stay in the
	// bar; only trailing group capsules can be dropped when it runs out of
	// width.
	panelNavFixedCapsules = 2

	// panelNavCapsuleTextMax bounds the label width of one capsule. Group
	// names may be long, and one of them must not squeeze every other
	// capsule out of the bar, so the drawn label is ellipsized past this
	// width; accessibility still reports the full name.
	panelNavCapsuleTextMax = 132.0

	windowStyleNonactivating = 1 << 7
	windowOrderedAbove       = 1
)

// panelFilter is one content category the panel filters by. The filter menu
// lists every category with menu set; capsule keeps "all" and "favorites" in
// the bar, because the remaining categories would crowd out the user's
// groups.
type panelFilter struct {
	value   string
	label   i18n.Key
	dot     string
	icon    clipboardIcon
	capsule bool
	menu    bool
}

var panelFilters = []panelFilter{
	{value: "", label: i18n.PanelAll, dot: "tertiaryLabelColor", icon: clipboardIconClipboard, capsule: true, menu: true},
	{value: "text", label: i18n.PanelTextCategory, dot: "systemBlueColor", icon: clipboardIconFileText, menu: true},
	{value: "image", label: i18n.PanelImageCategory, dot: "systemOrangeColor", icon: clipboardIconPhoto, menu: true},
	{value: "files", label: i18n.PanelFilesCategory, dot: "systemTealColor", icon: clipboardIconFiles, menu: true},
	{value: "url", label: i18n.SubKindURL, dot: "systemPurpleColor", icon: clipboardIconExternalLink, menu: true},
	{value: "email", label: i18n.SubKindEmail, dot: "systemGreenColor", icon: clipboardIconMail, menu: true},
	{value: "color", label: i18n.SubKindColor, dot: "systemRedColor", icon: clipboardIconPalette, menu: true},
	{value: "path", label: i18n.SubKindPath, dot: "systemBrownColor", icon: clipboardIconFolderOpen, menu: true},
	{value: "favorite", label: i18n.PanelFavorites, dot: "systemPinkColor", icon: clipboardIconStar, capsule: true},
}

// menuFilters returns the categories the toolbar filter menu lists, in
// display order. Favorites and groups stay in the capsule bar instead.
func menuFilters() []panelFilter {
	filters := make([]panelFilter, 0, len(panelFilters))
	for _, filter := range panelFilters {
		if filter.menu {
			filters = append(filters, filter)
		}
	}
	return filters
}

// panelNavGroupDots mirrors the group dot palette in desktopui/panel_groups.go
// so custom groups rotate through distinct system colors in creation order.
var panelNavGroupDots = [presentation.GroupDotPaletteSize]string{
	"systemIndigoColor",
	"systemOrangeColor",
	"systemTealColor",
	"systemGreenColor",
	"systemBlueColor",
	"systemPurpleColor",
	"systemBrownColor",
}

func panelNavGroupDotColor(position int) string {
	return panelNavGroupDots[presentation.GroupDotPaletteIndex(position)]
}

// panelNavItem is one capsule of the bar: a category or a custom group.
type panelNavItem struct {
	filter  string
	groupID string
	label   string
	dot     string
}

// navItems builds the bar's capsules: the categories kept in the bar followed
// by every custom group.
func (p *Panel) navItems() []panelNavItem {
	items := make([]panelNavItem, 0, len(panelFilters)+len(p.groups))
	for _, filter := range panelFilters {
		if filter.capsule {
			items = append(items, panelNavItem{filter: filter.value, label: i18n.T(filter.label), dot: filter.dot})
		}
	}
	for position, group := range p.groups {
		items = append(items, panelNavItem{groupID: group.ID, label: group.Name, dot: panelNavGroupDotColor(position)})
	}
	return items
}

var (
	navPanelClass      objc.Class
	navBackgroundClass objc.Class
	navEffectClass     objc.Class
	navSurfaceClass    objc.Class
	navCapsuleClass    objc.Class
	navObserverClass   objc.Class

	navsByCapsule    = map[objc.ID]*panelNav{}
	navsByPlus       = map[objc.ID]*panelNav{}
	navsByBackground = map[objc.ID]*panelNav{}
	navsByParentNote = map[objc.ID]*panelNav{}
	navCapsuleHovers = map[objc.ID]*transition{}
)

// panelNav is the top child window of the clipboard panel.
type panelNav struct {
	panel    *Panel
	window   objc.ID
	surface  objc.ID
	effect   objc.ID
	tint     objc.ID
	favorite bool
	groupID  string
	// menuGroupID is the group whose capsule menu is open. Right-clicking a
	// capsule must not select it, so menu actions read this target instead of
	// the bar's current collection.
	menuGroupID string
	items       []panelNavItem
	capsules    []objc.ID
	plus        objc.ID
	width       float64
	pad         float64
	observer    objc.ID
}

func registerNavClasses() error {
	var err error
	navPanelClass, err = objc.RegisterClass("EcoPasteNavPanel", class("NSPanel"), nil, nil,
		[]objc.MethodDef{
			{Cmd: sel("canBecomeKeyWindow"), Fn: func(_ objc.ID, _ objc.SEL) bool { return false }},
			{Cmd: sel("canBecomeMainWindow"), Fn: func(_ objc.ID, _ objc.SEL) bool { return false }},
			{Cmd: sel("acceptsFirstMouse:"), Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID) bool { return true }},
		})
	if err != nil {
		return err
	}
	navBackgroundClass, err = objc.RegisterClass("EcoPasteNavBackground", class("NSView"), nil, nil,
		[]objc.MethodDef{
			{Cmd: sel("mouseDown:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if nav := navsByBackground[self]; nav != nil {
					nav.beginNavDrag()
				}
			}},
			{Cmd: sel("mouseDownCanMoveWindow"), Fn: func(_ objc.ID, _ objc.SEL) bool { return false }},
			{Cmd: sel("acceptsFirstMouse:"), Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID) bool { return true }},
		})
	if err != nil {
		return err
	}
	navEffectClass, err = objc.RegisterClass("EcoPasteNavEffect", class("NSVisualEffectView"), nil, nil,
		[]objc.MethodDef{
			{Cmd: sel("hitTest:"), Fn: func(_ objc.ID, _ objc.SEL, _ CGPoint) objc.ID { return 0 }},
		})
	if err != nil {
		return err
	}
	navSurfaceClass, err = objc.RegisterClass("EcoPasteNavTint", class("NSView"), nil, nil,
		[]objc.MethodDef{
			{Cmd: sel("drawRect:"), Fn: func(self objc.ID, _ objc.SEL, _ CGRect) {
				fillRoundedRect(bounds(self), panelNavHeight/2, navSurfaceTint(self))
			}},
			{Cmd: sel("viewDidChangeEffectiveAppearance"), Fn: func(self objc.ID, _ objc.SEL) {
				sendSuper[objc.ID](self, navSurfaceClass, sel("viewDidChangeEffectiveAppearance"))
				self.Send(sel("setNeedsDisplay:"), true)
			}},
			{Cmd: sel("hitTest:"), Fn: func(_ objc.ID, _ objc.SEL, _ CGPoint) objc.ID { return 0 }},
		})
	if err != nil {
		return err
	}
	navCapsuleClass, err = objc.RegisterClass("EcoPasteNavCapsule", class("NSButton"), nil, nil,
		[]objc.MethodDef{
			{Cmd: sel("drawRect:"), Fn: drawNavCapsule},
			{Cmd: sel("acceptsFirstMouse:"), Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID) bool { return true }},
			{Cmd: sel("hitTest:"), Fn: func(self objc.ID, _ objc.SEL, point CGPoint) objc.ID {
				frame := send[CGRect](self, sel("frame"))
				rect := send[CGRect](self, sel("bounds"))
				if point.X >= frame.Origin.X && point.Y >= frame.Origin.Y &&
					point.X < frame.Origin.X+rect.Size.Width && point.Y < frame.Origin.Y+rect.Size.Height {
					return self
				}
				return 0
			}},
			{Cmd: sel("updateTrackingAreas"), Fn: func(self objc.ID, _ objc.SEL) {
				sendSuper[objc.ID](self, navCapsuleClass, sel("updateTrackingAreas"))
				ensureHoverTracking(self)
			}},
			{Cmd: sel("mouseEntered:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if hover := navCapsuleHovers[self]; hover != nil {
					hover.setTarget(1)
				}
			}},
			{Cmd: sel("mouseExited:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if hover := navCapsuleHovers[self]; hover != nil {
					hover.setTarget(0)
				}
			}},
			{Cmd: sel("rightMouseDown:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if nav := navsByCapsule[self]; nav != nil {
					nav.showGroupMenu(self)
				}
			}},
			{Cmd: sel("viewDidChangeEffectiveAppearance"), Fn: func(self objc.ID, _ objc.SEL) {
				sendSuper[objc.ID](self, navCapsuleClass, sel("viewDidChangeEffectiveAppearance"))
				self.Send(sel("setNeedsDisplay:"), true)
			}},
		})
	if err != nil {
		return err
	}
	navObserverClass, err = objc.RegisterClass("EcoPasteNavObserver", class("NSObject"), nil, nil,
		[]objc.MethodDef{
			{Cmd: sel("parentChanged:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if nav := navsByParentNote[self]; nav != nil {
					nav.position()
				}
			}},
		})
	return err
}

// newPanelNav builds the capsule bar window for p and makes it a child
// window of the panel window.
func newPanelNav(p *Panel, parent objc.ID) *panelNav {
	nav := &panelNav{panel: p, pad: panelNavCapsulePad}
	parentFrame := send[CGRect](parent, sel("frame"))
	nav.width = parentFrame.Size.Width
	// Borderless on purpose: a titled window is clamped by AppKit to the
	// screen's visible frame when it moves, which pushed this bar down over
	// the panel near the menu bar. The layer draws the capsule and AppKit
	// still casts the window's shadow from that shape.
	nav.window = objc.ID(navPanelClass).Send(sel("alloc")).
		Send(sel("initWithContentRect:styleMask:backing:defer:"),
			CGRect{Size: CGSize{Width: nav.width, Height: panelNavHeight}},
			uint(windowStyleNonactivating), uint(2), false)
	nav.window.Send(sel("setReleasedWhenClosed:"), false)
	nav.window.Send(sel("setMovable:"), false)
	nav.window.Send(sel("setFloatingPanel:"), true)
	nav.window.Send(sel("setHidesOnDeactivate:"), false)
	nav.window.Send(sel("setLevel:"), int64(panelWindowLevel))
	nav.window.Send(sel("setCollectionBehavior:"), int64(1|256))

	surface := objc.ID(navBackgroundClass).Send(sel("new"))
	surface.Send(sel("setWantsLayer:"), true)
	surface.Send(sel("setAutoresizesSubviews:"), false)
	layer := surface.Send(sel("layer"))
	layer.Send(sel("setCornerRadius:"), panelNavHeight/2)
	layer.Send(sel("setMasksToBounds:"), true)
	nav.surface = surface
	navsByBackground[surface] = nav
	nav.window.Send(sel("setContentView:"), surface)
	nav.window.Send(sel("setOpaque:"), false)
	nav.window.Send(sel("setBackgroundColor:"), objc.ID(classNSColor).Send(sel("clearColor")))
	nav.window.Send(sel("setHasShadow:"), true)

	nav.effect = objc.ID(navEffectClass).Send(sel("new"))
	nav.effect.Send(sel("setMaterial:"), int64(7))
	nav.effect.Send(sel("setBlendingMode:"), int64(0))
	nav.effect.Send(sel("setState:"), int64(1))
	surface.Send(sel("addSubview:"), nav.effect)

	nav.tint = objc.ID(navSurfaceClass).Send(sel("new"))
	nav.tint.Send(sel("setAutoresizesSubviews:"), false)
	surface.Send(sel("addSubview:"), nav.tint)
	nav.tint.Send(sel("release"))
	nav.effect.Send(sel("release"))
	surface.Send(sel("release"))

	nav.syncItems()

	nav.plus = newCircularIconButton()
	nav.plus.Send(sel("setBordered:"), false)
	nav.plus.Send(sel("setImage:"), clipboardIconImage(clipboardIconPlus, panelNavIconSize))
	nav.plus.Send(sel("setImagePosition:"), int64(1))
	nav.plus.Send(sel("setContentTintColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
	nav.plus.Send(sel("setTarget:"), searchTarget)
	nav.plus.Send(sel("setAction:"), sel("navPlusPressed:"))
	nav.plus.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(i18n.PanelNewGroup)))
	navsByPlus[nav.plus] = nav
	nav.surface.Send(sel("addSubview:"), nav.plus)

	parent.Send(sel("addChildWindow:ordered:"), nav.window, int64(windowOrderedAbove))
	nav.layout()
	nav.position()
	nav.observeParent(parent)
	nav.applySelection(p.groupID, p.favoriteOnly)
	return nav
}

// syncItems rebuilds the capsules from the panel's categories and groups. It
// runs whenever the group list or the language changes, which is rare enough
// that recreating the views is cheaper than diffing them.
func (n *panelNav) syncItems() {
	n.releaseCapsules()
	n.items = n.panel.navItems()
	for index, item := range n.items {
		capsule := objc.ID(navCapsuleClass).Send(sel("new"))
		capsule.Send(sel("setBordered:"), false)
		capsule.Send(sel("setTag:"), int64(index))
		capsule.Send(sel("setTarget:"), searchTarget)
		capsule.Send(sel("setAction:"), sel("capsulePressed:"))
		capsule.Send(sel("setAccessibilityLabel:"), nsString(item.label))
		capsule.Send(sel("setAccessibilityRole:"), nsString("AXButton"))
		navsByCapsule[capsule] = n
		navCapsuleHovers[capsule] = newViewTransition(capsule)
		n.capsules = append(n.capsules, capsule)
		n.surface.Send(sel("addSubview:"), capsule)
	}
	n.layout()
}

func (n *panelNav) releaseCapsules() {
	for _, capsule := range n.capsules {
		delete(navsByCapsule, capsule)
		if hover := navCapsuleHovers[capsule]; hover != nil {
			hover.stop()
			delete(navCapsuleHovers, capsule)
		}
		capsule.Send(sel("removeFromSuperview"))
		capsule.Send(sel("release"))
	}
	n.capsules = n.capsules[:0]
}

func (n *panelNav) observeParent(parent objc.ID) {
	center := objc.ID(class("NSNotificationCenter")).Send(sel("defaultCenter"))
	n.observer = objc.ID(navObserverClass).Send(sel("new"))
	navsByParentNote[n.observer] = n
	for _, name := range []string{"NSWindowDidMoveNotification", "NSWindowDidResizeNotification"} {
		center.Send(sel("addObserver:selector:name:object:"), n.observer, sel("parentChanged:"),
			nsString(name), parent)
	}
}

// position puts the bar right above the panel window, with the same
// width, so the two read as one floating stack.
func (n *panelNav) position() {
	parent := n.panel.view.Send(sel("window"))
	if parent == 0 || n.window == 0 {
		return
	}
	frame := send[CGRect](parent, sel("frame"))
	if frame.Size.Width != n.width {
		n.width = frame.Size.Width
		n.layout()
	}
	n.window.Send(sel("setFrame:display:"),
		CGRect{
			Origin: CGPoint{X: frame.Origin.X, Y: frame.Origin.Y + frame.Size.Height + panelNavGap},
			Size:   CGSize{Width: frame.Size.Width, Height: panelNavHeight},
		}, true)
}

func (n *panelNav) layout() {
	setFrame(n.effect, 0, 0, n.width, panelNavHeight)
	setFrame(n.tint, 0, 0, n.width, panelNavHeight)
	pad, gap := panelNavCapsulePad, panelNavCapsuleGap
	if n.usedWidth(pad, gap) > n.width {
		pad, gap = panelNavCompactPad, panelNavCompactGap
	}
	n.pad = pad
	widths := make([]float64, len(n.items))
	for index, item := range n.items {
		widths[index] = capsuleWidth(item.label, pad)
	}
	y := (panelNavHeight - panelNavCapsuleH) / 2
	limit := n.width - panelNavPaddingEnd - panelNavActionSize
	x := panelNavPadding
	visible := len(n.capsules)
	for index, capsule := range n.capsules {
		// Groups past the bar's width stay in the filter menu, so the two
		// categories always keep their place.
		if index >= panelNavFixedCapsules && index < len(widths) && x+widths[index] > limit {
			visible = index
			break
		}
		if index < len(widths) {
			capsule.Send(sel("setHidden:"), false)
			setFrame(capsule, x, y, widths[index], panelNavCapsuleH)
			x += widths[index] + gap
		}
	}
	if visible < len(n.capsules) {
		for _, capsule := range n.capsules[visible:] {
			capsule.Send(sel("setHidden:"), true)
		}
	}
	// syncItems lays out before the + button exists, when the bar is first
	// built.
	if n.plus != 0 {
		setFrame(n.plus, n.width-panelNavPaddingEnd-panelNavActionSize,
			(panelNavHeight-panelNavActionSize)/2, panelNavActionSize, panelNavActionSize)
	}
}

// usedWidth reports how much of the bar the capsules need with one spacing.
func (n *panelNav) usedWidth(pad, gap float64) float64 {
	used := panelNavPadding + panelNavPaddingEnd + panelNavActionSize
	for _, item := range n.items {
		used += capsuleWidth(item.label, pad) + gap
	}
	return used
}

// capsuleWidth is the width one capsule needs for its dot and label.
func capsuleWidth(label string, pad float64) float64 {
	return pad*2 + panelNavDotSize + panelNavDotLabelGap + textWidth(capsuleLabel(label), panelNavTitleSize) + 1
}

// capsuleLabel truncates a label that would make the capsule too wide.
func capsuleLabel(label string) string {
	if textWidth(label, panelNavTitleSize) <= panelNavCapsuleTextMax {
		return label
	}
	runes := []rune(label)
	for len(runes) > 0 {
		runes = runes[:len(runes)-1]
		shortened := string(runes) + "…"
		if textWidth(shortened, panelNavTitleSize) <= panelNavCapsuleTextMax {
			return shortened
		}
	}
	return "…"
}

// applySelection marks the capsule the bar draws as selected. The capsule
// bar selects the collection (all, favorites or a group), while filter is the
// independent content category chosen in the toolbar menu.
func (n *panelNav) applySelection(group string, favorite bool) {
	n.groupID = group
	n.favorite = favorite
	for _, capsule := range n.capsules {
		capsule.Send(sel("setNeedsDisplay:"), true)
	}
}

// isSelected reports whether item is the bar's current collection. The three
// collection capsules are mutually exclusive, while the content category is
// independent and lives in the filter menu.
func (n *panelNav) isSelected(item panelNavItem) bool {
	if item.groupID != "" {
		return n.groupID == item.groupID
	}
	if item.filter == "favorite" {
		return n.groupID == "" && n.favorite
	}
	return n.groupID == "" && !n.favorite
}

// showGroupMenu opens the management menu for a group capsule. Groups live
// in the bar, so rename and delete stay anchored to the group itself instead
// of being repeated in the filter menu. Opening the menu does not select the
// group: only a left click changes the collection. The menu actions read
// menuGroupID so they still target the right-clicked group.
func (n *panelNav) showGroupMenu(capsule objc.ID) {
	index := int(send[int64](capsule, sel("tag")))
	if n.panel == nil || index < 0 || index >= len(n.items) || n.items[index].groupID == "" {
		return
	}
	n.menuGroupID = n.items[index].groupID
	defer func() { n.menuGroupID = "" }()
	menu := n.buildGroupMenu()
	defer menu.Send(sel("release"))
	menu.Send(sel("popUpMenuPositioningItem:atLocation:inView:"), objc.ID(0),
		CGPoint{X: 0, Y: bounds(capsule).Size.Height}, capsule)
}

// groupMenuTarget returns the group whose capsule menu is currently open.
func (p *Panel) groupMenuTarget() string {
	if p.nav == nil {
		return ""
	}
	return p.nav.menuGroupID
}

// buildGroupMenu lists the edits a group capsule offers. It is split from the
// popup so the item list can be verified without a running menu.
func (n *panelNav) buildGroupMenu() objc.ID {
	menu := objc.ID(class("NSMenu")).Send(sel("new"))
	menu.Send(sel("setAutoenablesItems:"), false)
	addMenuAction(menu, n.panel, i18n.T(i18n.PanelRenameGroup), clipboardIconPencil, "menuRenameGroup:", 0, true)
	addMenuAction(menu, n.panel, i18n.T(i18n.PanelDeleteGroup), clipboardIconTrash, "menuDeleteGroup:", 0, true)
	return menu
}

// show makes the bar visible, ordering it in before positioning it.
func (n *panelNav) show() {
	if n.window == 0 {
		return
	}
	// Order the bar in before positioning it: a child window ordered in
	// after the parent moved is first placed at AppKit's remembered
	// offset, so positioning before orderFront would be overwritten.
	n.window.Send(sel("orderFront:"), objc.ID(0))
	n.position()
}

func (n *panelNav) hide() {
	if n.window == 0 {
		return
	}
	n.window.Send(sel("orderOut:"), objc.ID(0))
}

func (n *panelNav) close() {
	if n.window == 0 {
		return
	}
	center := objc.ID(class("NSNotificationCenter")).Send(sel("defaultCenter"))
	if n.observer != 0 {
		center.Send(sel("removeObserver:"), n.observer)
		delete(navsByParentNote, n.observer)
		n.observer.Send(sel("release"))
		n.observer = 0
	}
	if parent := n.panel.view.Send(sel("window")); parent != 0 {
		parent.Send(sel("removeChildWindow:"), n.window)
	}
	delete(navsByBackground, n.surface)
	n.window.Send(sel("orderOut:"), objc.ID(0))
	n.window.Send(sel("close"))
	n.releaseCapsules()
	delete(navsByPlus, n.plus)
	discardIconButton(n.plus)
	n.plus.Send(sel("release"))
	n.window.Send(sel("release"))
	n.window = 0
}

func fillRoundedRect(rect CGRect, radius float64, color objc.ID) {
	path := objc.ID(class("NSBezierPath")).Send(sel("bezierPathWithRoundedRect:xRadius:yRadius:"),
		rect, radius, radius)
	color.Send(sel("setFill"))
	path.Send(sel("fill"))
}

func appearanceIsDark(view objc.ID) bool {
	name := goString(view.Send(sel("effectiveAppearance")).Send(sel("name")))
	return strings.Contains(name, "Dark")
}

func textWidth(label string, size float64) float64 {
	attributes := objc.ID(class("NSDictionary")).Send(sel("dictionaryWithObject:forKey:"),
		systemFont(size), nsString("NSFont"))
	measured := send[CGSize](nsString(label), sel("sizeWithAttributes:"), attributes)
	return measured.Width + 0.5
}
