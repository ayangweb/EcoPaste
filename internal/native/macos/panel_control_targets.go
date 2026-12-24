//go:build darwin

package macos

import (
	"github.com/ebitengine/purego/objc"
)

func registerPanelControlTargetClass() error {
	target, err := objc.RegisterClass("EcoPasteSearchTarget", class("NSObject"), nil, nil, panelControlMethods())
	if err != nil {
		return err
	}
	searchTarget = objc.ID(target).Send(sel("new"))
	return nil
}

func panelControlMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: sel("searchChanged:"), Fn: panelSearchChanged},
		{Cmd: sel("pinPressed:"), Fn: panelPinPressed},
		{Cmd: sel("filterPressed:"), Fn: panelFilterPressed},
		{Cmd: sel("filterMenuPressed:"), Fn: panelFilterMenuPressed},
		{Cmd: sel("settingsPressed:"), Fn: panelSettingsPressed},
		{Cmd: sel("clearPressed:"), Fn: panelClearPressed},
		{Cmd: sel("allPressed:"), Fn: panelAllPressed},
		{Cmd: sel("favoritePressed:"), Fn: panelFavoritePressed},
		{Cmd: sel("elevateDialog:"), Fn: panelElevateDialog},
		{Cmd: sel("shortcutHelpPressed:"), Fn: panelShortcutHelpPressed},
		{Cmd: sel("capsulePressed:"), Fn: panelCapsulePressed},
		{Cmd: sel("navPlusPressed:"), Fn: panelNavPlusPressed},
		{Cmd: sel("menuRenameGroup:"), Fn: panelMenuRenameGroup},
		{Cmd: sel("menuDeleteGroup:"), Fn: panelMenuDeleteGroup},
	}
}

func panelSearchChanged(_ objc.ID, _ objc.SEL, sender objc.ID) {
	panelApplySearch(sender)
}

// panelApplySearch turns a changed search field into one query event. The
// field's action and its text-change notification both call it; whichever sees
// the new text first announces it, and the other is a no-op.
func panelApplySearch(sender objc.ID) {
	p := panelsBySearch[sender]
	if p == nil {
		return
	}
	next := goString(sender.Send(sel("stringValue")))
	if next == p.query {
		return
	}
	p.query = next
	p.markSelectionFirst()
	p.cx.Emit("query", next)
}

func panelPinPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	if p := panelsByControl[sender]; p != nil {
		p.togglePinned()
	}
}

func panelFilterPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	if p := panelsByControl[sender]; p != nil {
		p.showFilterMenu(sender)
	}
}

func panelFilterMenuPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	if p := menuPanel(sender); p != nil {
		p.applyFilterMenuItem(int(send[int64](sender, sel("tag"))))
	}
}

func panelSettingsPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	if p := panelsByControl[sender]; p != nil {
		p.cx.Emit("openSettings", "")
	}
}

func panelClearPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	if p := panelsByControl[sender]; p != nil {
		p.cx.Emit("clearHistory", nil)
	}
}

func panelAllPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	if p := panelsByControl[sender]; p != nil {
		p.cx.Emit("group", "")
	}
}

func panelFavoritePressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	if p := panelsByControl[sender]; p != nil {
		p.cx.Emit("favorite", true)
	}
}

func panelElevateDialog(_ objc.ID, _ objc.SEL, timer objc.ID) {
	window := send[objc.ID](timer, sel("userInfo"))
	if window == 0 {
		return
	}
	window.Send(sel("setLevel:"), int64(1000))
	// The alert's final size is only known once the modal session laid it
	// out, so center it on the panel again here in case the size changed
	// after the first placement.
	placeDialogOverPanel(window)
	window.Send(sel("orderFront:"), objc.ID(0))
}

func panelShortcutHelpPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	if p := panelsByControl[sender]; p != nil {
		p.toggleShortcutHelp()
	}
}

func panelCapsulePressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	nav := navsByCapsule[sender]
	if nav == nil {
		return
	}
	index := int(send[int64](sender, sel("tag")))
	if index < 0 || index >= len(nav.items) {
		return
	}
	item := nav.items[index]
	// The capsule bar selects the collection; the content category from the
	// toolbar filter stays untouched. Favorites and groups are the same
	// dimension, so picking one clears the other.
	if item.groupID != "" {
		nav.applySelection(item.groupID, false)
		nav.panel.cx.Emit("group", item.groupID)
		return
	}
	favorite := item.filter == "favorite"
	nav.applySelection("", favorite)
	nav.panel.cx.Emit("favorite", favorite)
}

func panelNavPlusPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	if nav := navsByPlus[sender]; nav != nil && nav.panel != nil {
		nav.panel.showNewGroupPopover(nav.plus)
	}
}

func panelMenuRenameGroup(_ objc.ID, _ objc.SEL, sender objc.ID) {
	if p := menuPanel(sender); p != nil {
		p.renameGroup(p.groupMenuTarget())
	}
}

func panelMenuDeleteGroup(_ objc.ID, _ objc.SEL, sender objc.ID) {
	if p := menuPanel(sender); p != nil {
		if id := p.groupMenuTarget(); id != "" {
			p.cx.Emit("deleteGroup", id)
		}
	}
}
