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
		addMenuItem(menu, p.table, i18n.T(i18n.MenuEditText), "menuEdit:", clipboardIconPencil)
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
	p.addMoveMenu(menu, row.GroupID)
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
	case "menuEdit:":
		return "e", commandModifier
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

func menuPanel(item objc.ID) *Panel {
	table := send[objc.ID](item, sel("representedObject"))
	return panelsByTable[table]
}

func menuAction(event string) func(objc.ID, objc.SEL, objc.ID) {
	return func(_ objc.ID, _ objc.SEL, sender objc.ID) {
		if p := menuPanel(sender); p != nil {
			if !p.batchAction(event, false) {
				p.cx.Emit(event, p.selection)
			}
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

func (p *Panel) addMoveMenu(menu objc.ID, groupID string) {
	moveItem := objc.ID(class("NSMenuItem")).Send(sel("alloc")).
		Send(sel("initWithTitle:action:keyEquivalent:"), nsString(i18n.T(i18n.MenuMoveToGroup)), objc.SEL(0), nsString(""))
	moveItem.Send(sel("setImage:"), clipboardIconImage(clipboardIconFolder, panelMenuIconSize))
	submenu := p.newMoveGroupMenu(groupID)
	moveItem.Send(sel("setSubmenu:"), submenu)
	if p.shortcuts.MoveToGroupEnabled {
		key, modifiers := menuShortcut(p.shortcuts.MoveToGroup)
		moveItem.Send(sel("setKeyEquivalent:"), nsString(key))
		moveItem.Send(sel("setKeyEquivalentModifierMask:"), modifiers)
	}
	submenu.Send(sel("release"))
	menu.Send(sel("addItem:"), moveItem)
	moveItem.Send(sel("release"))
}

func (p *Panel) newMoveGroupMenu(groupID string) objc.ID {
	submenu := objc.ID(class("NSMenu")).Send(sel("new"))
	addMoveGroupItem(submenu, p, i18n.T(i18n.MenuUngrouped), "", groupID == "")
	if len(p.groups) > 0 {
		submenu.Send(sel("addItem:"), objc.ID(class("NSMenuItem")).Send(sel("separatorItem")))
	}
	for _, group := range p.groups {
		addMoveGroupItem(submenu, p, group.Name, group.ID, groupID == group.ID)
	}
	return submenu
}

func (p *Panel) populateBatchMenu(menu objc.ID) {
	menu.Send(sel("removeAllItems"))
	if p.multi.Len() == 0 {
		return
	}
	opts := p.multi.Options()
	if opts.Text || opts.Files {
		copyLabel, pasteLabel := opts.TransferLabels()
		addMenuItem(menu, p.table, i18n.T(pasteLabel), "menuPaste:", clipboardIconClipboard)
		addMenuItem(menu, p.table, i18n.T(copyLabel), "menuCopy:", clipboardIconCopy)
		if p.multi.Len() > 1 {
			addMenuItem(menu, p.table, i18n.T(i18n.BatchPasteReverse), "menuPasteReverse:", clipboardIconClipboard)
			addMenuItem(menu, p.table, i18n.T(i18n.BatchCopyReverse), "menuCopyReverse:", clipboardIconCopy)
		}
	}
	if opts.Text || opts.Files {
		menu.Send(sel("addItem:"), objc.ID(class("NSMenuItem")).Send(sel("separatorItem")))
	}
	favorite, star := i18n.MenuFavorite, clipboardIconStar
	if opts.Favorite == presentation.BatchUnfavorite {
		favorite, star = i18n.MenuUnfavorite, clipboardIconStarFilled
	}
	addMenuItem(menu, p.table, i18n.T(favorite), "menuFavorite:", star)
	pin, pinIcon := i18n.MenuPin, clipboardIconPin
	if opts.Pin == presentation.BatchUnpin {
		pin, pinIcon = i18n.MenuUnpin, clipboardIconPinFilled
	}
	addMenuItem(menu, p.table, i18n.T(pin), "menuPin:", pinIcon)
	p.addMoveMenu(menu, opts.GroupID)
	if opts.Deletable > 0 {
		menu.Send(sel("addItem:"), objc.ID(class("NSMenuItem")).Send(sel("separatorItem")))
		addMenuItem(menu, p.table, i18n.T(i18n.CommonDelete), "menuDelete:", clipboardIconTrash)
	}
}
