package desktopui

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type moveGroupPickerState struct {
	open    *core.Signal[bool]
	request presentation.BatchRequest
	version int
	current string
	scope   moveGroupScope
}

type moveGroupScope struct {
	query, filter, groupID string
	favoriteOnly           bool
}

func (s *panelState) moveGroupScope() moveGroupScope {
	return moveGroupScope{
		query: s.query.Get(), filter: s.filter.Get(),
		groupID: s.groupID.Get(), favoriteOnly: s.favoriteOnly.Get(),
	}
}

func (s *panelState) openMoveGroupPicker() {
	if s.model.ReadOnly || s.model.History == nil || s.moveGroupPicker.open.Get() || s.batchBusy || s.pendingSearch != nil || s.loading.Get() {
		return
	}
	request := presentation.BatchRequest{Action: presentation.BatchMove}
	current := ""
	if s.multi.Active() {
		request = s.multi.Request(presentation.BatchMove, "")
		current = s.multi.Options().GroupID
	} else if row, ok := s.selectedRow(); ok {
		request.IDs = []string{row.ID}
		current = row.GroupID
	}
	if len(request.IDs) == 0 {
		return
	}
	s.cancelPendingClick()
	s.dismissPreview()
	// Background refreshes may replace visible rows before acceptance, but
	// changing the browsing scope cancels the picker and its frozen targets.
	s.moveGroupPicker.request = request
	s.moveGroupPicker.version = s.selectionVersion.Get()
	s.moveGroupPicker.current = current
	s.moveGroupPicker.scope = s.moveGroupScope()
	s.moveGroupPicker.open.Set(true)
}

func (s *panelState) closeMoveGroupPicker() {
	s.moveGroupPicker.open.Set(false)
	s.moveGroupPicker.request = presentation.BatchRequest{}
	s.moveGroupPicker.version = 0
	s.moveGroupPicker.current = ""
	s.moveGroupPicker.scope = moveGroupScope{}
}

func (s *panelState) chooseMoveGroup(id string) {
	groupID, ok := strings.CutPrefix(id, "group:")
	if !ok || !s.moveGroupPicker.open.Get() || s.model.ReadOnly {
		return
	}
	if s.moveGroupPicker.scope != s.moveGroupScope() {
		s.closeMoveGroupPicker()
		return
	}
	request, version := s.moveGroupPicker.request, s.moveGroupPicker.version
	s.closeMoveGroupPicker()
	if len(request.IDs) == 0 {
		return
	}
	request.GroupID = groupID
	s.runBatchAtVersion(request, version)
}

func panelMoveGroupPicker(_ *core.Scope, state *panelState) core.Node {
	return ui.CommandDialog{
		Open: state.moveGroupPicker.open.Get,
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				state.closeMoveGroupPicker()
			}
		},
		OnClose: state.restoreSearchFocus,
		Style:   core.Style{Width: core.Pt(340)},
		TestID:  "move-group-picker",
		Command: ui.Command{
			Items: func() []base.CommandItem {
				groups := state.groups.Get()
				items := make([]base.CommandItem, 0, len(groups)+1)
				items = append(items, base.CommandItem{
					ID: "group:", Label: i18n.T(i18n.MenuUngrouped),
					Checked: state.moveGroupPicker.current == "",
				})
				for _, group := range groups {
					items = append(items, base.CommandItem{
						ID: "group:" + group.ID, Label: group.Name,
						Checked: state.moveGroupPicker.current == group.ID,
					})
				}
				return items
			},
			OnSelect:        state.chooseMoveGroup,
			LabelFunc:       func() string { return i18n.T(i18n.SettingsShortcutMoveToGroup) },
			PlaceholderFunc: func() string { return i18n.T(i18n.SettingsShortcutMoveToGroup) },
			TestID:          "move-group-commands",
			Style:           core.Style{Height: core.Pt(280)},
		},
	}
}
