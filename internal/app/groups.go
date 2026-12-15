package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

var deleteGroup = macos.ConfirmDeleteGroup

const groupNameMaxChars = 32

func (m *historyModel) Groups(ctx context.Context) ([]presentation.GroupOption, error) {
	groups, err := m.runtime.db.ListGroups(ctx)
	if err != nil {
		return nil, err
	}
	options := make([]presentation.GroupOption, 0, len(groups))
	for _, group := range groups {
		options = append(options, presentation.GroupOption{ID: group.ID, Name: group.Name})
	}
	return options, nil
}

// CreateGroup validates a user-supplied name and appends a new group. The
// name arrives from the panel's inline popover, so no dialog is involved.
func (m *historyModel) CreateGroup(ctx context.Context, value string) (*presentation.GroupOption, error) {
	name, err := normalizeGroupName(value)
	if err != nil {
		return nil, err
	}
	if err := m.ensureUniqueGroupName(ctx, name, ""); err != nil {
		return nil, err
	}
	group, err := m.runtime.db.CreateGroup(ctx, name)
	if err != nil {
		return nil, err
	}
	option := presentation.GroupOption{ID: group.ID, Name: group.Name}
	return &option, nil
}

// RenameGroup validates a user-supplied name that arrives from the panel's
// shared group popover, so the rename prompt lives in the same component as
// creating a group.
func (m *historyModel) RenameGroup(ctx context.Context, id, value string) (bool, error) {
	group, err := m.runtime.db.FindGroup(ctx, id)
	if err != nil {
		return false, err
	}
	if group == nil {
		return false, i18n.Error(i18n.ErrorGroupMissing)
	}
	name, err := normalizeGroupName(value)
	if err != nil {
		return false, err
	}
	if name == group.Name {
		return false, nil
	}
	if err := m.ensureUniqueGroupName(ctx, name, id); err != nil {
		return false, err
	}
	if err := m.runtime.db.RenameGroup(ctx, id, name); err != nil {
		return false, err
	}
	return true, nil
}

func (m *historyModel) DeleteGroup(ctx context.Context, id string) (bool, error) {
	group, err := m.runtime.db.FindGroup(ctx, id)
	if err != nil {
		return false, err
	}
	if group == nil {
		return false, i18n.Error(i18n.ErrorGroupMissing)
	}
	if !deleteGroup(group.Name) {
		return false, nil
	}
	if err := m.runtime.db.DeleteGroup(ctx, id); err != nil {
		return false, err
	}
	return true, nil
}

func (m *historyModel) MoveToGroup(ctx context.Context, itemID, groupID string) error {
	var value *string
	if groupID != "" {
		group, err := m.runtime.db.FindGroup(ctx, groupID)
		if err != nil {
			return err
		}
		if group == nil {
			return i18n.Error(i18n.ErrorGroupMissing)
		}
		value = &groupID
	}
	return m.runtime.db.SetGroup(ctx, itemID, value)
}

func (m *historyModel) ensureUniqueGroupName(ctx context.Context, name, exceptID string) error {
	groups, err := m.runtime.db.ListGroups(ctx)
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

func normalizeGroupName(value string) (string, error) {
	name := strings.TrimSpace(value)
	if name == "" {
		return "", i18n.Error(i18n.ErrorGroupNameEmpty)
	}
	if runes := []rune(name); len(runes) > groupNameMaxChars {
		return "", fmt.Errorf(i18n.T(i18n.ErrorGroupNameLong), groupNameMaxChars)
	}
	return name, nil
}
