//go:build darwin

package macos

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

// Key equivalents for menu items whose shortcut is a named key rather than a
// printable character. NSMenuItem renders "\r" (Return) as ↩ and "\b"
// (backspace, U+0008) as ⌫.
const (
	keyEquivalentReturn    = "\r"
	keyEquivalentBackspace = "\b"
)

func (p *Panel) populateMenu(menu objc.ID, row presentation.HistoryRow) {
	menu.Send(sel("removeAllItems"))
	addMenuItem(menu, p.table, i18n.T(i18n.MenuPaste), "menuPaste:", clipboardIconClipboard)
	addMenuItem(menu, p.table, i18n.T(i18n.MenuCopy), "menuCopy:", clipboardIconCopy)
	if row.Kind == "text" {
		addMenuItem(menu, p.table, i18n.T(i18n.MenuCopyPlain), "menuCopyPlain:", clipboardIconFileText)
	}
	switch row.SubKind {
	case "url":
		addMenuItem(menu, p.table, i18n.T(i18n.MenuOpenLink), "menuOpen:", clipboardIconExternalLink)
	case "email":
		addMenuItem(menu, p.table, i18n.T(i18n.MenuSendEmail), "menuOpen:", clipboardIconMail)
	}
	if row.SubKind == "path" || row.Kind == "files" {
		addMenuItem(menu, p.table, i18n.T(i18n.MenuReveal), "menuReveal:", clipboardIconFolderOpen)
	}
	if row.Kind == "image" {
		addMenuItem(menu, p.table, i18n.T(i18n.MenuSaveImage), "menuSaveImage:", clipboardIconPhotoDown)
	}
	note := i18n.T(i18n.MenuAddNote)
	if strings.TrimSpace(row.Note) != "" {
		note = i18n.T(i18n.MenuEditNote)
	}
	addMenuItem(menu, p.table, note, "menuNote:", clipboardIconNote)
	shortcutTitle := i18n.T(i18n.MenuSetShortcut)
	if row.Shortcut != "" {
		shortcutTitle = i18n.T(i18n.MenuChangeShortcut)
	}
	shortcutItem := addMenuItem(menu, p.table, shortcutTitle, "menuShortcut:", clipboardIconKeyboard)
	if row.Shortcut != "" {
		if key, modifiers := itemShortcutMenuAccelerator(row.Shortcut); key != "" {
			shortcutItem.Send(sel("setKeyEquivalent:"), nsString(key))
			shortcutItem.Send(sel("setKeyEquivalentModifierMask:"), modifiers)
		}
		addMenuItem(menu, p.table, i18n.T(i18n.MenuClearShortcut), "menuClearShortcut:", clipboardIconX)
	}
	menu.Send(sel("addItem:"), objc.ID(class("NSMenuItem")).Send(sel("separatorItem")))

	favorite := i18n.T(i18n.MenuFavorite)
	favoriteIcon := clipboardIconStar
	if row.Favorite {
		favorite = i18n.T(i18n.MenuUnfavorite)
		favoriteIcon = clipboardIconStarFilled
	}
	addMenuItem(menu, p.table, favorite, "menuFavorite:", favoriteIcon)
	pin := i18n.T(i18n.MenuPin)
	pinIcon := clipboardIconPin
	if row.Pinned {
		pin = i18n.T(i18n.MenuUnpin)
		pinIcon = clipboardIconPinFilled
	}
	addMenuItem(menu, p.table, pin, "menuPin:", pinIcon)
	moveItem := objc.ID(class("NSMenuItem")).Send(sel("alloc")).
		Send(sel("initWithTitle:action:keyEquivalent:"), nsString(i18n.T(i18n.MenuMoveToGroup)), objc.SEL(0), nsString(""))
	moveItem.Send(sel("setImage:"), clipboardIconImage(clipboardIconFolder, panelMenuIconSize))
	submenu := objc.ID(class("NSMenu")).Send(sel("new"))
	addMoveGroupItem(submenu, p, i18n.T(i18n.MenuUngrouped), "", row.GroupID == "")
	if len(p.groups) > 0 {
		submenu.Send(sel("addItem:"), objc.ID(class("NSMenuItem")).Send(sel("separatorItem")))
	}
	for _, group := range p.groups {
		addMoveGroupItem(submenu, p, group.Name, group.ID, row.GroupID == group.ID)
	}
	moveItem.Send(sel("setSubmenu:"), submenu)
	submenu.Send(sel("release"))
	menu.Send(sel("addItem:"), moveItem)
	moveItem.Send(sel("release"))
	if row.CanDelete {
		menu.Send(sel("addItem:"), objc.ID(class("NSMenuItem")).Send(sel("separatorItem")))
		addMenuItem(menu, p.table, i18n.T(i18n.CommonDelete), "menuDelete:", clipboardIconTrash)
	}
}

func addMoveGroupItem(menu objc.ID, p *Panel, title, groupID string, selected bool) {
	item := objc.ID(class("NSMenuItem")).Send(sel("alloc")).
		Send(sel("initWithTitle:action:keyEquivalent:"), nsString(title), sel("menuMoveGroup:"), nsString(""))
	item.Send(sel("setTarget:"), historyTarget)
	item.Send(sel("setRepresentedObject:"), p.table)
	tag := int64(0)
	if groupID != "" {
		for index, group := range p.groups {
			if group.ID == groupID {
				tag = int64(index + 1)
				break
			}
		}
	}
	item.Send(sel("setTag:"), tag)
	if selected {
		item.Send(sel("setState:"), int64(1))
	}
	menu.Send(sel("addItem:"), item)
	item.Send(sel("release"))
}

func addMenuItem(menu, table objc.ID, title, action string, icon clipboardIcon) objc.ID {
	key, modifiers := contextMenuAccelerator(action)
	item := objc.ID(class("NSMenuItem")).Send(sel("alloc")).Send(sel("initWithTitle:action:keyEquivalent:"),
		nsString(title), sel(action), nsString(key))
	item.Send(sel("setTarget:"), historyTarget)
	item.Send(sel("setRepresentedObject:"), table)
	item.Send(sel("setImage:"), clipboardIconImage(icon, panelMenuIconSize))
	if key != "" {
		item.Send(sel("setKeyEquivalentModifierMask:"), modifiers)
	}
	menu.Send(sel("addItem:"), item)
	item.Send(sel("release"))
	return item
}

// contextMenuAccelerator returns the key equivalent and modifier mask shown on
// the right of a context-menu item. It mirrors the shortcuts the panel actually
// handles in table_keys.go, so the menu never advertises a shortcut that does
// nothing; an empty key means the action has no shortcut.
func contextMenuAccelerator(action string) (key string, modifiers uint64) {
	switch action {
	case "menuPaste:":
		return keyEquivalentReturn, 0
	case "menuCopy:":
		return "c", commandModifier
	case "menuCopyPlain:":
		return "c", commandModifier | alternateModifier
	case "menuOpen:", "menuReveal:":
		return "o", commandModifier
	case "menuNote:":
		return "m", commandModifier
	case "menuFavorite:":
		return "d", commandModifier
	case "menuPin:":
		return "t", commandModifier
	case "menuDelete:":
		return keyEquivalentBackspace, 0
	}
	return "", 0
}

// itemShortcutMenuAccelerator converts a stored global shortcut into the
// key equivalent AppKit displays on the right side of the menu item.
func itemShortcutMenuAccelerator(value string) (string, uint64) {
	parts := strings.Split(value, "+")
	if len(parts) == 0 {
		return "", 0
	}
	rawKey := strings.TrimSpace(parts[len(parts)-1])
	var modifiers uint64
	for _, part := range parts[:len(parts)-1] {
		switch strings.ToLower(strings.TrimSpace(part)) {
		case "command":
			modifiers |= commandModifier
		case "control":
			modifiers |= controlModifier
		case "alt":
			modifiers |= alternateModifier
		case "shift":
			modifiers |= shiftModifier
		default:
			return "", 0
		}
	}
	lower := strings.ToLower(rawKey)
	if len([]rune(lower)) == 1 {
		return strings.ToLower(lower), modifiers
	}
	switch lower {
	case "enter":
		return "\r", modifiers
	case "tab":
		return "\t", modifiers
	case "space":
		return " ", modifiers
	case "backspace":
		return keyEquivalentBackspace, modifiers
	case "delete":
		return "\uF728", modifiers
	case "esc", "escape":
		return "\u001b", modifiers
	case "up", "arrowup":
		return "\uF700", modifiers
	case "down", "arrowdown":
		return "\uF701", modifiers
	case "left", "arrowleft":
		return "\uF702", modifiers
	case "right", "arrowright":
		return "\uF703", modifiers
	case "home":
		return "\uF729", modifiers
	case "end":
		return "\uF72B", modifiers
	case "pageup":
		return "\uF72C", modifiers
	case "pagedown":
		return "\uF72D", modifiers
	}
	if len(lower) >= 2 && lower[0] == 'f' {
		n := 0
		for _, r := range lower[1:] {
			if r < '0' || r > '9' {
				return "", 0
			}
			n = n*10 + int(r-'0')
		}
		if n >= 1 && n <= 12 {
			return string(rune(0xF704 + n - 1)), modifiers
		}
	}
	return "", 0
}

func menuPanel(item objc.ID) *Panel {
	table := send[objc.ID](item, sel("representedObject"))
	return panelsByTable[table]
}

func menuAction(event string) func(objc.ID, objc.SEL, objc.ID) {
	return func(_ objc.ID, _ objc.SEL, sender objc.ID) {
		if p := menuPanel(sender); p != nil {
			p.cx.Emit(event, p.selection)
		}
	}
}

func confirmDelete() bool {
	confirmed := false
	onMain(func() {
		alert := newAlert(i18n.T(i18n.DeleteItemTitle), i18n.T(i18n.DeleteItemDetail),
			i18n.T(i18n.CommonDelete), i18n.T(i18n.CommonCancel))
		defer alert.Send(sel("release"))
		confirmed = runPanelAlert(alert) == 1000
	})
	return confirmed
}
