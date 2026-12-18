package desktopui

import (
	"log/slog"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func (s *historyState) reloadGroups() {
	if s.model == nil {
		return
	}
	seq := s.groupsSeq.Add(1)
	ctx := s.ctx
	go func() {
		groups, err := s.model.Groups(ctx)
		s.scope.Post(func() {
			if s.groupsSeq.Load() != seq || ctx.Err() != nil {
				return
			}
			if err != nil {
				slog.Error("load desktop groups", "module", "desktopui.history", "error", err)
				s.notices.failure(panelNoticeID, i18n.T(i18n.NoticeGroupLoadFailed))
				return
			}
			s.groups.Set(groups)
			id := s.groupID.Get()
			if id != "" && !hasGroup(groups, id) {
				s.groupID.Set("")
				s.selectionFirst.Store(true)
				s.reload()
			}
		})
	}()
}

func hasGroup(groups []presentation.GroupOption, id string) bool {
	for _, group := range groups {
		if group.ID == id {
			return true
		}
	}
	return false
}

func (s *historyState) groupName(id string) string {
	for _, group := range s.groups.Get() {
		if group.ID == id {
			return group.Name
		}
	}
	return ""
}

func (s *historyState) openCreateGroup() {
	s.groupPromptRenameID.Set("")
	s.groupPromptName.Set("")
	s.groupPromptOpen.Set(true)
}

func (s *historyState) openRenameGroup(group presentation.GroupOption) {
	s.groupPromptRenameID.Set(group.ID)
	s.groupPromptName.Set(group.Name)
	s.groupPromptOpen.Set(true)
}

func (s *historyState) closeGroupPrompt() {
	s.groupPromptOpen.Set(false)
	s.groupPromptRenameID.Set("")
	s.groupPromptName.Set("")
}

func (s *historyState) setGroupPromptOpen(open bool) {
	if !open {
		s.closeGroupPrompt()
		return
	}
	s.groupPromptOpen.Set(true)
}

func (s *historyState) submitGroupPrompt() {
	name := strings.TrimSpace(s.groupPromptName.Get())
	if name == "" {
		return
	}
	id := s.groupPromptRenameID.Get()
	s.closeGroupPrompt()
	if id != "" {
		s.renameGroup(id, name)
		return
	}
	s.createGroup(name)
}

func (s *historyState) createGroup(name string) {
	if s.model == nil {
		return
	}
	ctx := s.ctx
	go func() {
		group, err := s.model.CreateGroup(ctx, name)
		s.scope.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				slog.Error("create desktop group", "module", "desktopui.history", "error", err)
				s.notices.failure(panelNoticeID, noticeText(err, i18n.NoticeGroupCreateFailed))
				return
			}
			if group == nil {
				return
			}
			s.reloadGroups()
			s.reload()
			s.notices.success(panelNoticeID, i18n.T(i18n.NoticeGroupCreated))
		})
	}()
}

func (s *historyState) renameGroup(id, name string) {
	if s.model == nil || id == "" {
		return
	}
	ctx := s.ctx
	go func() {
		renamed, err := s.model.RenameGroup(ctx, id, name)
		s.scope.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				slog.Error("rename desktop group", "module", "desktopui.history", "error", err)
				s.notices.failure(panelNoticeID, noticeText(err, i18n.NoticeGroupRenameFailed))
				return
			}
			if !renamed {
				return
			}
			s.reloadGroups()
			s.reload()
			s.notices.success(panelNoticeID, i18n.T(i18n.NoticeGroupRenamed))
		})
	}()
}

func (s *historyState) openDeleteGroup(group presentation.GroupOption) {
	s.groupDeleteID.Set(group.ID)
	s.groupDeleteOpen.Set(true)
}

func (s *historyState) deleteGroup() {
	if s.model == nil {
		return
	}
	id := s.groupDeleteID.Get()
	s.groupDeleteOpen.Set(false)
	s.groupDeleteID.Set("")
	if id == "" {
		return
	}
	ctx := s.ctx
	go func() {
		deleted, err := s.model.DeleteGroup(ctx, id)
		s.scope.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				slog.Error("delete desktop group", "module", "desktopui.history", "error", err)
				s.notices.failure(panelNoticeID, noticeText(err, i18n.NoticeGroupDeleteFailed))
				return
			}
			if !deleted {
				return
			}
			if s.groupID.Get() == id {
				s.groupID.Set("")
				s.selectionFirst.Store(true)
			}
			s.reloadGroups()
			s.reload()
			s.notices.success(panelNoticeID, i18n.T(i18n.NoticeGroupDeleted))
		})
	}()
}

func (s *historyState) moveToGroup(itemID, groupID string) {
	if s.model == nil || itemID == "" {
		return
	}
	ctx := s.ctx
	go func() {
		err := s.model.MoveToGroup(ctx, itemID, groupID)
		s.scope.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				slog.Error("move desktop item to group", "module", "desktopui.history", "error", err)
				s.notices.failure(panelNoticeID, noticeText(err, i18n.NoticeGroupMoveFailed))
				return
			}
			if s.groupID.Get() != "" && s.groupID.Get() != groupID {
				s.groupID.Set("")
				s.selectionFirst.Store(true)
			}
			s.reload()
		})
	}()
}

func noticeText(err error, fallback i18n.Key) string {
	if err != nil {
		if text := strings.TrimSpace(err.Error()); text != "" {
			return text
		}
	}
	return i18n.T(fallback)
}
