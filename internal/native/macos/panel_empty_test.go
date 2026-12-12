//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
)

func TestPanelStatusUpdatesKeepSearchAndFooterInSync(t *testing.T) {
	onMain(func() {
		panel := NewPanel(nil).(*Panel)
		defer panel.Close()
		text := func(label objc.ID) string { return goString(label.Send(sel("stringValue"))) }

		// A native search can change the query while both the old and new
		// result lists are empty, so there may be no rows prop to repaint it.
		panel.query = "missing"
		panel.SetProp("query", "missing")
		if got := text(panel.empty); got != i18n.T(i18n.PanelNoMatches) {
			t.Errorf("search status = %q", got)
		}
		panel.Command("notice", Notice{Kind: NoticeError, Title: "database unavailable"})
		if panel.notices.manager.Len() != 1 || objc.Send[bool](panel.shortcutButton, sel("isHidden")) {
			t.Error("error notice missing or shortcuts hidden")
		}
		panel.SetProp("loading", true)
		if got := text(panel.footer); got != i18n.T(i18n.PanelLoading) || objc.Send[bool](panel.shortcutButton, sel("isHidden")) {
			t.Errorf("loading footer = %q, want loading with shortcuts visible", got)
		}
		panel.SetProp("loading", false)
		if got := text(panel.footer); got != i18n.Tf(i18n.PanelCount, 0) {
			t.Errorf("result footer = %q", got)
		}
	})
}

func TestEmptyStateForContent(t *testing.T) {
	previous := string(i18n.Current())
	t.Cleanup(func() { i18n.SetLanguage(previous) })
	i18n.SetLanguage("zh-CN")

	if state := emptyStateFor(1, "", "", false, ""); state.Title != "" {
		t.Fatalf("state with rows = %+v", state)
	}
	if state := emptyStateFor(0, "abc", "", false, ""); state.Kind != emptyKindSearch ||
		state.Title != i18n.T(i18n.PanelNoMatches) || state.Detail != i18n.T(i18n.PanelNoMatchesDetail) {
		t.Fatalf("no-match state = %+v", state)
	}
	if state := emptyStateFor(0, "", "", false, ""); state.Kind != emptyKindHistory ||
		state.Title != i18n.T(i18n.PanelEmpty) || state.Detail != i18n.T(i18n.PanelEmptyDetail) {
		t.Fatalf("empty state = %+v", state)
	}
}

func TestEmptyStateForCategories(t *testing.T) {
	previous := string(i18n.Current())
	t.Cleanup(func() { i18n.SetLanguage(previous) })
	i18n.SetLanguage("zh-CN")

	cases := []struct {
		filter string
		kind   emptyStateKind
		title  i18n.Key
		detail i18n.Key
	}{
		{"text", emptyKindText, i18n.PanelEmptyText, i18n.PanelEmptyTextDetail},
		{"image", emptyKindImage, i18n.PanelEmptyImage, i18n.PanelEmptyImageDetail},
		{"files", emptyKindFiles, i18n.PanelEmptyFiles, i18n.PanelEmptyFilesDetail},
		{"url", emptyKindLink, i18n.PanelEmptyLink, i18n.PanelEmptyLinkDetail},
		{"email", emptyKindEmail, i18n.PanelEmptyEmail, i18n.PanelEmptyEmailDetail},
		{"color", emptyKindColor, i18n.PanelEmptyColor, i18n.PanelEmptyColorDetail},
		{"path", emptyKindPath, i18n.PanelEmptyPath, i18n.PanelEmptyPathDetail},
	}
	for _, c := range cases {
		state := emptyStateFor(0, "", c.filter, false, "")
		if state.Kind != c.kind || state.Title != i18n.T(c.title) || state.Detail != i18n.T(c.detail) {
			t.Fatalf("%s empty state = %+v", c.filter, state)
		}
		if state.Title == i18n.T(i18n.PanelEmpty) {
			t.Fatalf("%s should not reuse the all-history copy", c.filter)
		}
	}

	state := emptyStateFor(0, "", "", true, "")
	if state.Kind != emptyKindFavorites || state.Title != i18n.T(i18n.PanelEmptyFavorites) ||
		state.Detail != i18n.T(i18n.PanelEmptyFavoritesDetail) {
		t.Fatalf("favorites empty state = %+v", state)
	}
}

func TestEmptyStateForGroup(t *testing.T) {
	previous := string(i18n.Current())
	t.Cleanup(func() { i18n.SetLanguage(previous) })
	i18n.SetLanguage("zh-CN")

	state := emptyStateFor(0, "", "", false, "group-1")
	if state.Kind != emptyKindHistory || state.Title != i18n.T(i18n.PanelEmptyGroup) ||
		state.Detail != i18n.T(i18n.PanelEmptyGroupDetail) {
		t.Fatalf("group empty state = %+v", state)
	}

	// A search query still wins over the group copy.
	state = emptyStateFor(0, "abc", "", false, "group-1")
	if state.Kind != emptyKindSearch {
		t.Fatalf("search should win over group, got %+v", state)
	}

	// A content category inside the group gets narrower copy that names the
	// missing record type.
	state = emptyStateFor(0, "", "image", false, "group-1")
	if state.Title != i18n.Tf(i18n.PanelEmptyGroupFilter, i18n.T(i18n.PanelEmptyTypeImage)) ||
		state.Detail != i18n.T(i18n.PanelEmptyGroupFilterDetail) {
		t.Fatalf("group category empty state = %+v", state)
	}

	// The same category under favorites also names the narrower scope.
	state = emptyStateFor(0, "", "image", true, "")
	if state.Kind != emptyKindFavorites ||
		state.Title != i18n.Tf(i18n.PanelEmptyFavoriteFilter, i18n.T(i18n.PanelEmptyTypeImage)) ||
		state.Detail != i18n.T(i18n.PanelEmptyFavoriteFilterDetail) {
		t.Fatalf("favorite category empty state = %+v", state)
	}
}

func TestEmptyStateIcons(t *testing.T) {
	cases := map[emptyStateKind]string{
		emptyKindHistory:   "clipboard",
		emptyKindSearch:    "search",
		emptyKindText:      "file-text",
		emptyKindImage:     "image",
		emptyKindFiles:     "folder",
		emptyKindFavorites: "star",
		emptyKindLink:      "link",
		emptyKindEmail:     "mail",
		emptyKindColor:     "palette",
		emptyKindPath:      "folder-open",
	}
	for kind, want := range cases {
		if name := emptyIconSymbol(kind).Name(); name != want {
			t.Fatalf("icon for kind %d = %q, want %q", kind, name, want)
		}
	}
}

func TestEmptyStateFollowsLanguage(t *testing.T) {
	previous := string(i18n.Current())
	t.Cleanup(func() { i18n.SetLanguage(previous) })
	i18n.SetLanguage("en-US")

	if state := emptyStateFor(0, "", "", false, ""); state.Title != "No clipboard items yet" ||
		state.Detail != "Copied items appear here." {
		t.Fatalf("english empty state = %+v", state)
	}
	if state := emptyStateFor(0, "", "text", false, ""); state.Title != "No text yet" ||
		state.Detail != "Copied text appears here." {
		t.Fatalf("english text empty state = %+v", state)
	}
	if state := emptyStateFor(0, "", "", false, "group-1"); state.Title != "This group is empty" {
		t.Fatalf("english group empty state = %+v", state)
	}
	if state := emptyStateFor(0, "", "image", false, "group-1"); state.Title != "No images in this group" {
		t.Fatalf("english group category empty state = %+v", state)
	}
	if state := emptyStateFor(0, "", "url", true, ""); state.Title != "No links in favorites yet" {
		t.Fatalf("english favorite category empty state = %+v", state)
	}
}

func TestEmptyStateNamesMissingType(t *testing.T) {
	previous := string(i18n.Current())
	t.Cleanup(func() { i18n.SetLanguage(previous) })
	i18n.SetLanguage("zh-CN")

	cases := []struct {
		filter string
		label  i18n.Key
	}{
		{"text", i18n.PanelEmptyTypeText},
		{"image", i18n.PanelEmptyTypeImage},
		{"files", i18n.PanelEmptyTypeFiles},
		{"url", i18n.PanelEmptyTypeLink},
		{"email", i18n.PanelEmptyTypeEmail},
		{"color", i18n.PanelEmptyTypeColor},
		{"path", i18n.PanelEmptyTypePath},
	}
	for _, c := range cases {
		wantGroup := i18n.Tf(i18n.PanelEmptyGroupFilter, i18n.T(c.label))
		if state := emptyStateFor(0, "", c.filter, false, "group-1"); state.Title != wantGroup {
			t.Errorf("group %s title = %q, want %q", c.filter, state.Title, wantGroup)
		}
		wantFavorite := i18n.Tf(i18n.PanelEmptyFavoriteFilter, i18n.T(c.label))
		if state := emptyStateFor(0, "", c.filter, true, ""); state.Title != wantFavorite {
			t.Errorf("favorites %s title = %q, want %q", c.filter, state.Title, wantFavorite)
		}
	}
}
