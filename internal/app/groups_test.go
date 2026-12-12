package app

import (
	"context"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
)

func TestCreateGroupNormalizesAndSelects(t *testing.T) {
	model, db := actionModel(t)
	ctx := context.Background()

	option, err := model.CreateGroup(ctx, "  Work  ")
	if err != nil {
		t.Fatal(err)
	}
	if option == nil || option.Name != "Work" {
		t.Fatalf("option = %+v", option)
	}
	group, err := db.FindGroup(ctx, option.ID)
	if err != nil {
		t.Fatal(err)
	}
	if group == nil || group.Name != "Work" {
		t.Fatalf("group = %+v", group)
	}
}

func TestCreateGroupRejectsEmptyLongAndDuplicateNames(t *testing.T) {
	model, db := actionModel(t)
	ctx := context.Background()
	if _, err := db.CreateGroup(ctx, "Work"); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		value string
		want  string
	}{
		{"   ", "不能为空"},
		{strings.Repeat("a", groupNameMaxChars+1), "最多可包含"},
		{"work", i18n.T(i18n.ErrorGroupNameDuplicate)},
	}
	for _, tc := range cases {
		if _, err := model.CreateGroup(ctx, tc.value); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: err = %v", tc.value, err)
		}
	}
}

func TestRenameGroupCancelAndDuplicate(t *testing.T) {
	model, db := actionModel(t)
	ctx := context.Background()
	work, err := db.CreateGroup(ctx, "Work")
	if err != nil {
		t.Fatal(err)
	}
	ideas, err := db.CreateGroup(ctx, "Ideas")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { editGroup = macos.EditGroupName })

	editGroup = func(string) (string, bool) { return "", false }
	renamed, err := model.RenameGroup(ctx, work.ID)
	if err != nil || renamed {
		t.Fatalf("cancel: renamed = %v, err = %v", renamed, err)
	}

	editGroup = func(string) (string, bool) { return "ideas", true }
	renamed, err = model.RenameGroup(ctx, work.ID)
	if err == nil || renamed || !strings.Contains(err.Error(), i18n.T(i18n.ErrorGroupNameDuplicate)) {
		t.Fatalf("duplicate: renamed = %v, err = %v", renamed, err)
	}

	editGroup = func(string) (string, bool) { return "Projects", true }
	renamed, err = model.RenameGroup(ctx, work.ID)
	if err != nil || !renamed {
		t.Fatalf("rename: renamed = %v, err = %v", renamed, err)
	}
	found, err := db.FindGroup(ctx, work.ID)
	if err != nil {
		t.Fatal(err)
	}
	if found.Name != "Projects" || ideas.ID == "" {
		t.Fatalf("group = %+v", found)
	}
}

func TestGroupValidationFollowsLanguage(t *testing.T) {
	previous := i18n.Current()
	t.Cleanup(func() { i18n.SetLanguage(string(previous)) })
	i18n.SetLanguage("en-US")

	if _, err := normalizeGroupName(" "); err == nil || err.Error() != "Enter a group name" {
		t.Fatalf("empty name error = %v", err)
	}
	if _, err := normalizeGroupName(strings.Repeat("a", groupNameMaxChars+1)); err == nil ||
		err.Error() != "Use no more than 32 characters for the group name" {
		t.Fatalf("long name error = %v", err)
	}
}

func TestDeleteGroupRequiresConfirmationAndKeepsItems(t *testing.T) {
	model, db := actionModel(t)
	ctx := context.Background()
	group, err := db.CreateGroup(ctx, "Temporary")
	if err != nil {
		t.Fatal(err)
	}
	groupID := group.ID
	item := &database.Item{
		Kind: database.KindText, Content: "hello", GroupID: &groupID}
	id, _, err := db.Upsert(ctx, item)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { deleteGroup = macos.ConfirmDeleteGroup })

	deleteGroup = func(string) bool { return false }
	deleted, err := model.DeleteGroup(ctx, group.ID)
	if err != nil || deleted {
		t.Fatalf("cancel: deleted = %v, err = %v", deleted, err)
	}
	if found, err := db.FindGroup(ctx, group.ID); err != nil || found == nil {
		t.Fatalf("group after cancel = %+v, err = %v", found, err)
	}

	deleteGroup = func(string) bool { return true }
	deleted, err = model.DeleteGroup(ctx, group.ID)
	if err != nil || !deleted {
		t.Fatalf("delete: deleted = %v, err = %v", deleted, err)
	}
	found, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if found == nil || found.GroupID != nil {
		t.Fatalf("item after delete = %+v", found)
	}
}

func TestMoveToGroupAndBackToUngrouped(t *testing.T) {
	model, db := actionModel(t)
	ctx := context.Background()
	group, err := db.CreateGroup(ctx, "Work")
	if err != nil {
		t.Fatal(err)
	}
	item := &database.Item{Kind: database.KindText, Content: "hello"}
	id, _, err := db.Upsert(ctx, item)
	if err != nil {
		t.Fatal(err)
	}
	if err := model.MoveToGroup(ctx, id, group.ID); err != nil {
		t.Fatal(err)
	}
	found, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if found.GroupID == nil || *found.GroupID != group.ID {
		t.Fatalf("group id = %v", found.GroupID)
	}
	if err := model.MoveToGroup(ctx, id, ""); err != nil {
		t.Fatal(err)
	}
	found, err = db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if found.GroupID != nil {
		t.Fatalf("group id = %v", found.GroupID)
	}
	if err := model.MoveToGroup(ctx, id, "missing"); err == nil {
		t.Fatal("missing group was accepted")
	}
}
