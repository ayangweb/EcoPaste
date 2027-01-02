//go:build darwin

package macos

import (
	"slices"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

type groupMoveMenu struct {
	menu         objc.ID
	request      presentation.BatchRequest
	groups       []presentation.GroupOption
	choice       int
	query        string
	filter       string
	group        string
	favoriteOnly bool
}

// prepareMoveGroupMenu freezes IDs before NSMenu enters its tracking loop:
// clipboard captures and group refreshes may still arrive while it is open.
func (p *Panel) prepareMoveGroupMenu() *groupMoveMenu {
	if p.moveGroupMenu != nil || p.loading || p.selectionIntent == selectionFirst {
		return nil
	}
	row := p.selectedRow()
	req := presentation.BatchRequest{Action: presentation.BatchMove, Token: p.selectionToken}
	groupID := row.GroupID
	if p.multi.Active() {
		req = p.multi.Request(presentation.BatchMove, "")
		req.Token = p.selectionToken
		groupID = p.multi.Options().GroupID
	} else if row.ID != "" {
		req.IDs = []string{row.ID}
	}
	if len(req.IDs) == 0 {
		return nil
	}
	menu := p.newMoveGroupMenu(groupID)
	menu.Send(sel("setAutoenablesItems:"), false)
	count := send[int64](menu, sel("numberOfItems"))
	for index := int64(0); index < count; index++ {
		item := menu.Send(sel("itemAtIndex:"), index)
		if !send[bool](item, sel("isSeparatorItem")) {
			item.Send(sel("setAction:"), sel("menuChooseMoveGroup:"))
		}
	}
	return &groupMoveMenu{
		menu: menu, request: req, groups: slices.Clone(p.groups), choice: -1,
		query: p.query, filter: p.filterValue, group: p.groupID, favoriteOnly: p.favoriteOnly,
	}
}

func (p *Panel) showMoveToGroupMenu() {
	if !send[bool](send[objc.ID](p.view, sel("window")), sel("isVisible")) {
		return
	}
	move := p.prepareMoveGroupMenu()
	if move == nil {
		return
	}
	defer move.menu.Send(sel("release"))
	p.moveGroupMenu = move
	defer func() { p.moveGroupMenu = nil }()
	cancelPendingClick(p.table)
	p.pendingClick = ""
	p.hideHover()
	anchor := p.table
	visible := send[CGRect](anchor, sel("visibleRect"))
	point := CGPoint{X: visible.Origin.X + 14, Y: visible.Origin.Y + 14}
	if index := p.selectedIndex(); index >= 0 {
		row := send[CGRect](anchor, sel("rectOfRow:"), int64(index))
		if row.Origin.Y >= visible.Origin.Y && row.Origin.Y < visible.Origin.Y+visible.Size.Height {
			point.Y = row.Origin.Y + 14
		}
	}
	move.menu.Send(sel("popUpMenuPositioningItem:atLocation:inView:"), objc.ID(0), point, anchor)
	p.finishMoveGroupMenu(move)
}

func historyTargetChooseMoveGroup(_ objc.ID, _ objc.SEL, sender objc.ID) {
	p := menuPanel(sender)
	if p == nil || p.moveGroupMenu == nil || send[objc.ID](sender, sel("menu")) != p.moveGroupMenu.menu {
		return
	}
	p.moveGroupMenu.choice = int(send[int64](sender, sel("tag")))
}

func (p *Panel) finishMoveGroupMenu(move *groupMoveMenu) {
	if panelsByTable[p.table] != p || move.choice < 0 || move.choice > len(move.groups) ||
		p.query != move.query || p.filterValue != move.filter || p.groupID != move.group ||
		p.favoriteOnly != move.favoriteOnly {
		return
	}
	if move.choice > 0 {
		move.request.GroupID = move.groups[move.choice-1].ID
	}
	p.cx.Emit("batch", move.request)
}

func (p *Panel) cancelMoveGroupMenu() {
	if move := p.moveGroupMenu; move != nil {
		move.choice = -1
		move.menu.Send(sel("cancelTracking"))
	}
}
