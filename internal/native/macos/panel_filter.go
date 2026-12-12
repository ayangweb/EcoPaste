//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
)

// showFilterMenu opens the toolbar filter menu with every content category in
// one native menu. Favorites and custom groups live in the capsule bar, so
// they are not repeated here.
func (p *Panel) showFilterMenu(anchor objc.ID) {
	menu := p.buildFilterMenu()
	defer menu.Send(sel("release"))
	menu.Send(sel("popUpMenuPositioningItem:atLocation:inView:"), objc.ID(0),
		CGPoint{X: 0, Y: bounds(anchor).Size.Height}, anchor)
}

// buildFilterMenu fills the filter menu from the current content category.
// The menu checks the category regardless of the collection selected in the
// capsule bar, because the two dimensions combine.
func (p *Panel) buildFilterMenu() objc.ID {
	menu := objc.ID(class("NSMenu")).Send(sel("new"))
	menu.Send(sel("setAutoenablesItems:"), false)
	for index, filter := range menuFilters() {
		item := addMenuAction(menu, p, i18n.T(filter.label), filter.icon, "filterMenuPressed:", index, true)
		if filter.value == p.filterValue {
			item.Send(sel("setState:"), int64(1))
		}
	}
	return menu
}

// panelFilterInNav reports whether the capsule bar has a capsule for a
// category, which is what makes the active category visible without help.
func panelFilterInNav(value string) bool {
	for _, filter := range panelFilters {
		if filter.value == value {
			return filter.capsule
		}
	}
	return false
}

// updateFilterIndicator accents the toolbar filter button while a category
// without a capsule is active. Without it the bar would show no selection and
// the filter would look inactive after picking a menu-only category.
func (p *Panel) updateFilterIndicator() {
	// The idle tint mirrors newToolbarButton, so clearing the accent
	// restores the same secondary color the other toolbar icons use.
	tint := objc.ID(classNSColor).Send(sel("secondaryLabelColor"))
	if !panelFilterInNav(p.filterValue) {
		tint = objc.ID(classNSColor).Send(sel("controlAccentColor"))
	}
	p.filterButton.Send(sel("setContentTintColor:"), tint)
}

// applyFilterMenuItem resolves the tag of a filter menu item into a filter.
func (p *Panel) applyFilterMenuItem(tag int) {
	filters := menuFilters()
	if tag >= 0 && tag < len(filters) {
		p.cx.Emit("filter", filters[tag].value)
	}
}

// addMenuAction appends one icon menu item. The menu owns the returned item,
// so callers may still adjust it (for example its state) until the menu goes
// away.
func addMenuAction(menu objc.ID, p *Panel, title string, icon clipboardIcon, action string, tag int, enabled bool) objc.ID {
	item := objc.ID(class("NSMenuItem")).Send(sel("alloc")).
		Send(sel("initWithTitle:action:keyEquivalent:"), nsString(title), sel(action), nsString(""))
	item.Send(sel("setTarget:"), searchTarget)
	item.Send(sel("setRepresentedObject:"), p.table)
	item.Send(sel("setTag:"), int64(tag))
	item.Send(sel("setEnabled:"), enabled)
	if image := clipboardIconImage(icon, panelMenuIconSize); image != 0 {
		item.Send(sel("setImage:"), image)
	}
	menu.Send(sel("addItem:"), item)
	item.Send(sel("release"))
	return item
}
