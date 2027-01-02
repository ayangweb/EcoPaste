//go:build darwin

package macos

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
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

func shortcutHelpItems() []shortcutHelpItem {
	return shortcutHelpItemsFor(presentation.DefaultPanelShortcuts())
}

func shortcutHelpItemsFor(shortcuts presentation.PanelShortcuts) []shortcutHelpItem {
	items := make([]shortcutHelpItem, 0, 22)
	add := func(enabled bool, label i18n.Key, keys string) {
		if !enabled || strings.TrimSpace(keys) == "" {
			return
		}
		items = append(items, shortcutHelpItem{Label: i18n.T(label), Keys: formatShortcutGlyphs(keys)})
	}
	addFixed := func(enabled bool, label i18n.Key, action shortcut.Action) {
		add(enabled, label, shortcut.DefaultKeys(action))
	}
	add(shortcuts.PasteEnabled, i18n.MenuPaste, shortcuts.Paste)
	add(shortcuts.PasteNthEnabled, i18n.PanelShortcutPasteNth, numberedShortcutGlyphs())
	add(shortcuts.PreviewEnabled, i18n.PanelShortcutPreview, shortcut.DefaultKeys(shortcut.Preview))
	add(shortcuts.CopyEnabled, i18n.MenuCopy, shortcuts.Copy)
	add(shortcuts.CopyPlainEnabled, i18n.SettingsShortcutCopyPlain, shortcuts.CopyPlain)
	add(shortcuts.EditEnabled, i18n.PanelShortcutEdit, shortcuts.Edit)
	add(shortcuts.OpenEnabled, i18n.PanelShortcutOpen, shortcuts.Open)
	add(shortcuts.FavoriteEnabled, i18n.PanelShortcutFavorite, shortcuts.Favorite)
	add(shortcuts.PinEnabled, i18n.MenuPin, shortcuts.Pin)
	add(shortcuts.NoteEnabled, i18n.PanelShortcutNote, shortcuts.Note)
	add(shortcuts.MoveToGroupEnabled, i18n.SettingsShortcutMoveToGroup, shortcuts.MoveToGroup)
	add(shortcuts.DeleteEnabled, i18n.CommonDelete, shortcuts.Delete)
	addFixed(shortcuts.MoveUpEnabled, i18n.SettingsShortcutMoveUp, shortcut.MoveUp)
	addFixed(shortcuts.MoveDownEnabled, i18n.SettingsShortcutMoveDown, shortcut.MoveDown)
	addFixed(shortcuts.PreviousCollectionEnabled, i18n.SettingsShortcutPreviousCollection, shortcut.PreviousCollection)
	addFixed(shortcuts.NextCollectionEnabled, i18n.SettingsShortcutNextCollection, shortcut.NextCollection)
	addFixed(shortcuts.JumpFirstEnabled, i18n.SettingsShortcutJumpFirst, shortcut.JumpFirst)
	addFixed(shortcuts.JumpLastEnabled, i18n.SettingsShortcutJumpLast, shortcut.JumpLast)
	addFixed(shortcuts.PageUpEnabled, i18n.SettingsShortcutPageUp, shortcut.PageUp)
	addFixed(shortcuts.PageDownEnabled, i18n.SettingsShortcutPageDown, shortcut.PageDown)
	add(shortcuts.SearchEnabled, i18n.PanelShortcutSearch, shortcuts.Search)
	add(shortcuts.PinWindowEnabled, i18n.PanelPinWindow, shortcuts.PinWindow)
	add(shortcuts.NewGroupEnabled, i18n.PanelNewGroup, shortcuts.NewGroup)
	add(shortcuts.ShortcutHelpEnabled, i18n.PanelShortcutHelp, shortcuts.ShortcutHelp)
	add(shortcuts.CloseEnabled, i18n.PanelShortcutClose, shortcut.DefaultKeys(shortcut.Close))
	return items
}

func numberedShortcutGlyphs() string {
	return shortcutModifierGlyph(strings.ToLower(shortcut.PrimaryModifier())) + "1–0"
}

func shortcutHelpHeightFor(items []shortcutHelpItem) float64 {
	return shortcutHelpHeader + shortcutHelpRow*float64(len(items)) + shortcutHelpPadding
}

func shortcutHelpHeight() float64 {
	return shortcutHelpHeightFor(shortcutHelpItems())
}

// buildShortcutHelp creates the keyboard cheat sheet shown by Command-K
// and the footer keyboard button. Labels are allocated for the largest
// window action list; refresh hides rows for disabled shortcuts.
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

	for _, definition := range shortcut.Definitions() {
		if definition.Scope != shortcut.ScopeWindow {
			continue
		}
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
	items := shortcutHelpItemsFor(p.shortcuts)
	width := shortcutHelpWidth
	height := shortcutHelpHeightFor(items)
	setFrame(p.shortcutTitle, shortcutHelpPadding, height-shortcutHelpPadding-17,
		width-2*shortcutHelpPadding, 17)
	for index, label := range p.shortcutLabels {
		keysLabel := p.shortcutKeys[index]
		if index >= len(items) {
			label.Send(sel("setHidden:"), true)
			keysLabel.Send(sel("setHidden:"), true)
			continue
		}
		item := items[index]
		label.Send(sel("setHidden:"), false)
		keysLabel.Send(sel("setHidden:"), false)
		y := height - shortcutHelpHeader - shortcutHelpRow*float64(index+1)
		setFrame(label, shortcutHelpPadding, y, width-2*shortcutHelpPadding-90, 17)
		setFrame(keysLabel, width-shortcutHelpPadding-90, y, 90, 17)
		label.Send(sel("setStringValue:"), nsString(item.Label))
		keysLabel.Send(sel("setStringValue:"), nsString(item.Keys))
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
	showPopoverWithKeys(p.shortcutPopover, p.shortcutButton, bounds(p.shortcutButton), uint64(3), func(event objc.ID) bool {
		key := send[uint16](event, sel("keyCode"))
		flags := uint64(send[uint](event, sel("modifierFlags")))
		if (key != keyEscape || userModifiers(flags) != 0) &&
			!panelShortcutMatchesAction(p.shortcuts, shortcut.ShortcutHelp, key, flags) {
			return false
		}
		if !send[bool](event, sel("isARepeat")) {
			p.shortcutPopover.Send(sel("close"))
		}
		return true
	})
}
