//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
)

const (
	shortcutHelpWidth   = 300.0
	shortcutHelpPadding = popoverContentPadding
	shortcutHelpHeader  = 32.0
	shortcutHelpRow     = 24.0
)

type shortcutHelpItem struct {
	Label string
	Keys  string
}

// shortcutHelpItems lists the cheat sheet rows with the default bindings.
func shortcutHelpItems() []shortcutHelpItem {
	return shortcutHelpItemsWith(defaultPanelKeymap())
}

// shortcutHelpItemsWith lists the cheat sheet rows with the effective
// bindings; disabled actions read as off and customized bindings show the
// keys the panel actually answers to.
func shortcutHelpItemsWith(km panelKeymap) []shortcutHelpItem {
	return []shortcutHelpItem{
		{i18n.T(i18n.MenuPaste), appShortcutGlyphs(km.binding("activate"))},
		{i18n.T(i18n.PanelShortcutPasteNth), pasteNthGlyphs(km.binding("pasteNth"))},
		{i18n.T(i18n.PanelShortcutPreview), appShortcutGlyphs(km.binding("preview"))},
		{i18n.T(i18n.MenuCopy), appShortcutGlyphs(km.binding("copy"))},
		{i18n.T(i18n.PanelShortcutOpen), appShortcutGlyphs(km.binding("open"))},
		{i18n.T(i18n.PanelShortcutFavorite), appShortcutGlyphs(km.binding("favorite"))},
		{i18n.T(i18n.MenuPin), appShortcutGlyphs(km.binding("pin"))},
		{i18n.T(i18n.PanelShortcutNote), appShortcutGlyphs(km.binding("note"))},
		{i18n.T(i18n.CommonDelete), appShortcutGlyphs(km.binding("delete"))},
		{i18n.T(i18n.PanelShortcutNavigate), "↑ ↓"},
		{i18n.T(i18n.PanelShortcutSearch), appShortcutGlyphs(km.binding("search"))},
		{i18n.T(i18n.PanelPinWindow), appShortcutGlyphs(km.binding("pinWindow"))},
		{i18n.T(i18n.PanelNewGroup), appShortcutGlyphs(km.binding("newGroup"))},
		{i18n.T(i18n.PanelShortcutClose), "Esc"},
	}
}

func shortcutHelpHeight() float64 {
	return shortcutHelpHeader + shortcutHelpRow*float64(len(shortcutHelpItems())) + shortcutHelpPadding
}

// buildShortcutHelp creates the keyboard cheat sheet shown by Command-K
// and the footer keyboard button.
func (p *Panel) buildShortcutHelp() {
	// NSPopover owns the content view frame and insets it inside its own
	// window, so the view is only ever resized through setPopoverContentSize;
	// its origin must not be rewritten on refresh.
	view := newPopoverContentView(shortcutHelpWidth, shortcutHelpHeight())
	p.shortcutView = view

	title := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(i18n.T(i18n.PanelShortcutsTitle)))
	title.Send(sel("setFont:"), objc.ID(classNSFont).Send(sel("boldSystemFontOfSize:"), 13.0))
	title.Send(sel("setLineBreakMode:"), int64(4))
	title.Send(sel("setMaximumNumberOfLines:"), int64(1))
	view.Send(sel("addSubview:"), title)
	p.shortcutTitle = title

	for range shortcutHelpItems() {
		label := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(""))
		label.Send(sel("setFont:"), systemFont(12))
		label.Send(sel("setLineBreakMode:"), int64(4))
		label.Send(sel("setMaximumNumberOfLines:"), int64(1))
		view.Send(sel("addSubview:"), label)
		p.shortcutLabels = append(p.shortcutLabels, label)

		keys := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(""))
		keys.Send(sel("setFont:"), systemFont(11))
		keys.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
		keys.Send(sel("setAlignment:"), textAlignmentRight)
		keys.Send(sel("setLineBreakMode:"), int64(4))
		keys.Send(sel("setMaximumNumberOfLines:"), int64(1))
		view.Send(sel("addSubview:"), keys)
		p.shortcutKeys = append(p.shortcutKeys, keys)
	}

	controller := newPopoverController(view)
	p.shortcutController = controller

	p.shortcutPopover = objc.ID(class("NSPopover")).Send(sel("new"))
	p.shortcutPopover.Send(sel("setBehavior:"), int64(1))
	p.shortcutPopover.Send(sel("setAnimates:"), true)
	p.shortcutPopover.Send(sel("setContentViewController:"), controller)
}

func (p *Panel) refreshShortcutHelp() {
	items := shortcutHelpItemsWith(p.keymapValue())
	width := shortcutHelpWidth
	height := shortcutHelpHeight()
	setFrame(p.shortcutTitle, shortcutHelpPadding, height-shortcutHelpPadding-17,
		width-2*shortcutHelpPadding, 17)
	for index, item := range items {
		y := height - shortcutHelpHeader - shortcutHelpRow*float64(index+1)
		setFrame(p.shortcutLabels[index], shortcutHelpPadding, y,
			width-2*shortcutHelpPadding-70, 17)
		setFrame(p.shortcutKeys[index], width-shortcutHelpPadding-70, y, 70, 17)
		p.shortcutLabels[index].Send(sel("setStringValue:"), nsString(item.Label))
		p.shortcutKeys[index].Send(sel("setStringValue:"), nsString(item.Keys))
	}
	setPopoverContentSize(p.shortcutPopover, p.shortcutView, width, height)
}

// toggleShortcutHelp shows or hides the cheat sheet for the footer
// keyboard button. Anchoring to the whole button keeps the arrow centered
// on it; on a flipped button the maxY edge is the visual bottom, so the
// popover opens below the button when the screen has room and above it,
// pointing at the button's top edge, otherwise.
func (p *Panel) toggleShortcutHelp() {
	if p.shortcutPopover != 0 && send[bool](p.shortcutPopover, sel("isShown")) {
		p.shortcutPopover.Send(sel("close"))
		return
	}
	p.refreshShortcutHelp()
	showPopover(p.shortcutPopover, p.shortcutButton, bounds(p.shortcutButton), uint64(3))
}
