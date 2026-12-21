//go:build windows

package desktopapp

import (
	"context"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func (h *windowsHistory) Groups(ctx context.Context) ([]presentation.GroupOption, error) {
	groups, err := h.db.ListGroups(ctx)
	if err != nil {
		return nil, err
	}
	options := make([]presentation.GroupOption, 0, len(groups))
	for _, group := range groups {
		options = append(options, presentation.GroupOption{ID: group.ID, Name: group.Name})
	}
	return options, nil
}

func (h *windowsHistory) CreateGroup(ctx context.Context, value string) (*presentation.GroupOption, error) {
	name, err := presentation.NormalizeGroupName(value)
	if err != nil {
		return nil, err
	}
	if err := h.ensureUniqueGroupName(ctx, name, ""); err != nil {
		return nil, err
	}
	group, err := h.db.CreateGroup(ctx, name)
	if err != nil {
		return nil, err
	}
	option := presentation.GroupOption{ID: group.ID, Name: group.Name}
	return &option, nil
}

func (h *windowsHistory) RenameGroup(ctx context.Context, id, value string) (bool, error) {
	group, err := h.db.FindGroup(ctx, id)
	if err != nil {
		return false, err
	}
	if group == nil {
		return false, i18n.Error(i18n.ErrorGroupMissing)
	}
	name, err := presentation.NormalizeGroupName(value)
	if err != nil {
		return false, err
	}
	if name == group.Name {
		return false, nil
	}
	if err := h.ensureUniqueGroupName(ctx, name, id); err != nil {
		return false, err
	}
	if err := h.db.RenameGroup(ctx, id, name); err != nil {
		return false, err
	}
	return true, nil
}

func (h *windowsHistory) DeleteGroup(ctx context.Context, id string) (bool, error) {
	group, err := h.db.FindGroup(ctx, id)
	if err != nil {
		return false, err
	}
	if group == nil {
		return false, i18n.Error(i18n.ErrorGroupMissing)
	}
	if err := h.db.DeleteGroup(ctx, id); err != nil {
		return false, err
	}
	return true, nil
}

func (h *windowsHistory) MoveToGroup(ctx context.Context, itemID, groupID string) error {
	var value *string
	if groupID != "" {
		group, err := h.db.FindGroup(ctx, groupID)
		if err != nil {
			return err
		}
		if group == nil {
			return i18n.Error(i18n.ErrorGroupMissing)
		}
		value = &groupID
	}
	return h.db.SetGroup(ctx, itemID, value)
}

func (h *windowsHistory) ensureUniqueGroupName(ctx context.Context, name, exceptID string) error {
	groups, err := h.db.ListGroups(ctx)
	if err != nil {
		return err
	}
	for _, group := range groups {
		if group.ID != exceptID && strings.EqualFold(group.Name, name) {
			return i18n.Error(i18n.ErrorGroupNameDuplicate)
		}
	}
	return nil
}
