//go:build darwin

package macos

import (
	"strconv"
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
	km := defaultPanelKeymap()
	if p := panelsByTable[table]; p != nil {
		km = p.keymapValue()
	}
	key, modifiers := contextMenuAcceleratorWith(km, action)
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
// the right of a context-menu item using the default bindings.
func contextMenuAccelerator(action string) (key string, modifiers uint64) {
	return contextMenuAcceleratorWith(defaultPanelKeymap(), action)
}

// contextMenuAcceleratorWith mirrors the shortcuts the panel actually handles
// with the effective bindings, so the menu never advertises a shortcut that
// does nothing; an empty key means the action has no shortcut or is disabled.
func contextMenuAcceleratorWith(km panelKeymap, action string) (key string, modifiers uint64) {
	id := contextMenuActionID(action)
	if id == "" {
		return "", 0
	}
	binding := km.binding(id)
	if binding == "" {
		return "", 0
	}
	return menuKeyEquivalent(binding)
}

func contextMenuActionID(action string) string {
	switch action {
	case "menuPaste:":
		return "activate"
	case "menuCopy:":
		return "copy"
	case "menuCopyPlain:":
		return "copyPlain"
	case "menuOpen:", "menuReveal:":
		return "open"
	case "menuNote:":
		return "note"
	case "menuFavorite:":
		return "favorite"
	case "menuPin:":
		return "pin"
	case "menuDelete:":
		return "delete"
	}
	return ""
}

// menuKeyEquivalent converts a stored shortcut into the key equivalent and
// modifier mask an NSMenuItem displays. Keys without a menu equivalent yield
// an empty key so the menu simply leaves the accelerator blank.
func menuKeyEquivalent(binding string) (key string, modifiers uint64) {
	parts := strings.Split(strings.TrimSpace(binding), "+")
	name := parts[len(parts)-1]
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
		}
	}
	return keyEquivalentForName(name), modifiers
}

func keyEquivalentForName(name string) string {
	switch strings.ToLower(name) {
	case "enter", "return":
		return keyEquivalentReturn
	case "backspace":
		return keyEquivalentBackspace
	case "delete":
		return "\x7f"
	case "space":
		return " "
	case "tab":
		return "\t"
	case "esc", "escape":
		return "\x1b"
	case "arrowup":
		return string(rune(0xF700))
	case "arrowdown":
		return string(rune(0xF701))
	case "arrowleft":
		return string(rune(0xF702))
	case "arrowright":
		return string(rune(0xF703))
	case "home":
		return string(rune(0xF729))
	case "end":
		return string(rune(0xF72B))
	case "pageup":
		return string(rune(0xF72C))
	case "pagedown":
		return string(rune(0xF72D))
	}
	if len(name) == 1 {
		return strings.ToLower(name)
	}
	if len(name) >= 2 && (name[0] == 'F' || name[0] == 'f') {
		if number, err := strconv.Atoi(name[1:]); err == nil && number >= 1 && number <= 12 {
			return string(rune(0xF704 + number - 1))
		}
	}
	return ""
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

// confirmDelete asks before removing one history item. Like the group delete
// alert it is raised above the floating panel and keeps the panel from hiding
// while the alert owns key focus; a bare NSAlert would open behind the panel
// and ignore the first click.
func confirmDelete() bool {
	confirmed := false
	onMain(func() {
		suppressPanelBlur.Store(true)
		defer suppressPanelBlur.Store(false)

		alert := newAlert(i18n.T(i18n.DeleteItemTitle), i18n.T(i18n.DeleteItemDetail),
			i18n.T(i18n.CommonDelete), i18n.T(i18n.CommonCancel))
		defer alert.Send(sel("release"))
		presentPanelAlert(alert)
		confirmed = alert.Send(sel("runModal")) == 1000
		restorePanelFocus()
	})
	return confirmed
}
