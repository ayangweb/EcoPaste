//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

// filterMenuItems returns the menu's items in display order.
func filterMenuItems(menu objc.ID) []objc.ID {
	array := menu.Send(sel("itemArray"))
	count := send[uint](array, sel("count"))
	items := make([]objc.ID, count)
	for index := range items {
		items[index] = send[objc.ID](array, sel("objectAtIndex:"), uint(index))
	}
	return items
}

// TestFilterMenuListsContentCategoriesWithIcon guards the toolbar filter menu:
// it lists every content category with its icon and nothing else. Favorites
// and groups stay in the capsule bar, so they must not be repeated here.
func TestFilterMenuListsContentCategoriesWithIcon(t *testing.T) {
	previous := i18n.Current()
	defer i18n.SetLanguage(string(previous))
	i18n.SetLanguage(string(i18n.LanguageZhCN))
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		objc.ID(class("NSApplication")).Send(sel("sharedApplication"))

		p := &Panel{groups: []presentation.GroupOption{
			{ID: "g1", Name: "工作"},
			{ID: "g2", Name: "常用链接"},
		}}
		menu := p.buildFilterMenu()
		defer menu.Send(sel("release"))
		items := filterMenuItems(menu)

		want := []i18n.Key{
			i18n.PanelAll, i18n.PanelTextCategory, i18n.PanelImageCategory,
			i18n.PanelFilesCategory, i18n.SubKindURL, i18n.SubKindEmail,
			i18n.SubKindColor, i18n.SubKindPath,
		}
		if len(items) != len(want) {
			t.Fatalf("menu has %d items, want %d", len(items), len(want))
		}
		for index, key := range want {
			item := items[index]
			if send[bool](item, sel("isSeparatorItem")) {
				t.Errorf("item %d is a separator", index)
			}
			if got, want := goString(item.Send(sel("title"))), i18n.T(key); got != want {
				t.Errorf("item %d title = %q, want %q", index, got, want)
			}
			if item.Send(sel("image")) == 0 {
				t.Errorf("item %d (%s) has no icon", index, i18n.T(key))
			}
			if tag := send[int64](item, sel("tag")); tag != int64(index) {
				t.Errorf("item %d tag = %d, want %d", index, tag, index)
			}
		}

		for _, item := range items {
			title := goString(item.Send(sel("title")))
			if title == i18n.T(i18n.PanelFavorites) {
				t.Error("favorites is repeated in the filter menu")
			}
			for _, group := range p.groups {
				if title == group.Name {
					t.Errorf("group %q is repeated in the filter menu", group.Name)
				}
			}
		}
	})
}

// TestFilterMenuChecksActiveCategory guards the menu checkmarks: the content
// category is marked independently of the collection selected in the capsule
// bar, because the two dimensions combine.
func TestFilterMenuChecksActiveCategory(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		objc.ID(class("NSApplication")).Send(sel("sharedApplication"))

		p := &Panel{groups: []presentation.GroupOption{{ID: "g1", Name: "工作"}}}
		filters := menuFilters()
		check := func(menu objc.ID, value string) bool {
			for index, filter := range filters {
				if filter.value != value {
					continue
				}
				return send[int64](filterMenuItems(menu)[index], sel("state")) == 1
			}
			return false
		}
		menu := func() objc.ID { return p.buildFilterMenu() }

		m := menu()
		if !check(m, "") {
			t.Error("all category is not checked without a filter")
		}
		m.Send(sel("release"))

		// A group collection keeps the category checkmark: the menu filters
		// within that group instead of being disabled by it.
		p.filterValue = "text"
		p.groupID = "g1"
		p.favoriteOnly = false
		m = menu()
		if !check(m, "text") || check(m, "") {
			t.Error("text category checkmark does not follow the filter inside a group")
		}
		m.Send(sel("release"))

		// Favorites is the other collection dimension, and it also keeps the
		// content category checkmark.
		p.filterValue = "url"
		p.groupID = ""
		p.favoriteOnly = true
		m = menu()
		if !check(m, "url") || check(m, "text") {
			t.Error("link category checkmark does not follow the filter inside favorites")
		}
		m.Send(sel("release"))

		p.filterValue = ""
		p.favoriteOnly = true
		m = menu()
		if !check(m, "") {
			t.Error("all category is not checked inside favorites")
		}
		m.Send(sel("release"))
	})
}

// TestGroupCapsuleMenuEditsGroup guards the group capsule's right-click menu:
// group management is anchored to the group itself because the filter menu
// only lists content categories.
func TestGroupCapsuleMenuEditsGroup(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		nav, close := newPanelNavLayoutFixture()
		defer close()

		menu := nav.buildGroupMenu()
		defer menu.Send(sel("release"))
		items := filterMenuItems(menu)
		want := []i18n.Key{i18n.PanelRenameGroup, i18n.PanelDeleteGroup}
		if len(items) != len(want) {
			t.Fatalf("group menu items = %d, want %d", len(items), len(want))
		}
		for index, key := range want {
			item := items[index]
			if got, want := goString(item.Send(sel("title"))), i18n.T(key); got != want {
				t.Errorf("group menu item %d title = %q, want %q", index, got, want)
			}
			if item.Send(sel("image")) == 0 {
				t.Errorf("group menu item %d has no icon", index)
			}
			if !send[bool](item, sel("isEnabled")) {
				t.Errorf("group menu item %d is disabled", index)
			}
		}
	})
}
