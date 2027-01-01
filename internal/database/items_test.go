package database

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func openTestDB(t *testing.T) *DB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "db", "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func testItem(kind Kind, content, search string) *Item {
	item := &Item{Kind: kind, Content: content}
	if search != "" {
		item.SearchText = &search
		item.Summary = &search
	}
	return item
}

func TestUpsertDeduplicatesAndRefreshesUpdatedAt(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	item := testItem(KindText, "hello", "hello")
	item.CreatedAt = time.Now().Add(-time.Hour).UTC()
	item.UpdatedAt = item.CreatedAt

	id, dedup, err := db.Upsert(ctx, item)
	if err != nil {
		t.Fatal(err)
	}
	if dedup {
		t.Fatal("first insert reported a dedupe")
	}
	before, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	again := testItem(KindText, "hello", "hello")
	secondID, dedup, err := db.Upsert(ctx, again)
	if err != nil {
		t.Fatal(err)
	}
	if !dedup || secondID != id {
		t.Fatalf("dedupe = %v, id = %q, want %q", dedup, secondID, id)
	}
	after, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if after.UseCount != before.UseCount+1 {
		t.Errorf("use count = %d, want %d", after.UseCount, before.UseCount+1)
	}
	if !after.UpdatedAt.After(before.UpdatedAt) {
		t.Errorf("updated_at did not move: %v -> %v", before.UpdatedAt, after.UpdatedAt)
	}
}

func TestIncrementUseCountRefreshesUpdatedAt(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	created := time.Now().UTC().Add(-time.Hour)
	id, _, err := db.Upsert(ctx, &Item{
		Kind: KindText, Content: "reuse me", CreatedAt: created, UpdatedAt: created,
	})
	if err != nil {
		t.Fatal(err)
	}
	before, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.IncrementUseCount(ctx, id); err != nil {
		t.Fatal(err)
	}
	after, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if after.UseCount != before.UseCount+1 {
		t.Errorf("use count = %d, want %d", after.UseCount, before.UseCount+1)
	}
	if !after.UpdatedAt.After(before.UpdatedAt) {
		t.Errorf("updated_at did not move: %v -> %v", before.UpdatedAt, after.UpdatedAt)
	}
	if !after.CreatedAt.Equal(before.CreatedAt) {
		t.Errorf("created_at moved: %v -> %v", before.CreatedAt, after.CreatedAt)
	}
}

func TestHashMatchesPublishedFormat(t *testing.T) {
	got := Hash(KindText, "hello")
	if len(got) != 64 {
		t.Fatalf("hash length = %d", len(got))
	}
	if got == Hash(KindFiles, "hello") {
		t.Fatal("kind is missing from the hash")
	}
	if got != Hash(KindText, "hello") {
		t.Fatal("hash is not stable")
	}
}

func TestPageStripsTextContent(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	if _, _, err := db.Upsert(ctx, testItem(KindText, "long body", "long body")); err != nil {
		t.Fatal(err)
	}
	page, err := db.Page(ctx, Query{})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("items = %d", len(page.Items))
	}
	if page.Items[0].Content != "" {
		t.Errorf("list content = %q, want empty", page.Items[0].Content)
	}
	if page.Items[0].Summary == nil || *page.Items[0].Summary != "long body" {
		t.Errorf("summary = %v", page.Items[0].Summary)
	}
}

func TestPageReturnsSourceAppName(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	icon := "editor.png"
	if err := db.EnsureApp(ctx, "com.example.editor", "Example Editor", &icon); err != nil {
		t.Fatal(err)
	}
	source := "com.example.editor"
	if _, _, err := db.Upsert(ctx, &Item{
		Kind: KindText, Content: "from editor", SourceAppID: &source,
	}); err != nil {
		t.Fatal(err)
	}
	page, err := db.Page(ctx, Query{})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].SourceAppName == nil || *page.Items[0].SourceAppName != "Example Editor" {
		t.Fatalf("page = %+v", page.Items)
	}
	if page.Items[0].SourceAppIcon == nil || *page.Items[0].SourceAppIcon != icon {
		t.Fatalf("icon = %v", page.Items[0].SourceAppIcon)
	}
	icons, err := db.AppIconFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := icons[icon]; !ok {
		t.Errorf("icon files = %v", icons)
	}
}

func TestImageFilesListsReferencedRows(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	if _, _, err := db.Upsert(ctx, &Item{Kind: KindImage, Content: "aabb.png"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.Upsert(ctx, &Item{Kind: KindText, Content: "plain text"}); err != nil {
		t.Fatal(err)
	}
	files, err := db.ImageFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := files["aabb.png"]; !ok || len(files) != 1 {
		t.Fatalf("image files = %v", files)
	}
}

func TestSearchUsesFTSAndLikeFallback(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	for _, item := range []*Item{
		testItem(KindText, "hello world", "hello world"),
		testItem(KindText, "中文搜索测试", "中文搜索测试"),
		testItem(KindText, "he short", "he short"),
	} {
		if _, _, err := db.Upsert(ctx, item); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		keyword string
		want    string
	}{
		{"hel", "hello world"},
		{"he", "he short"},
		{"中文搜", "中文搜索测试"},
		{"中", "中文搜索测试"},
	}
	for _, tc := range cases {
		page, err := db.Page(ctx, Query{Keyword: tc.keyword})
		if err != nil {
			t.Fatalf("%q: %v", tc.keyword, err)
		}
		if len(page.Items) == 0 {
			t.Fatalf("%q: no result", tc.keyword)
		}
		found := false
		for _, item := range page.Items {
			if item.Summary != nil && *item.Summary == tc.want {
				found = true
			}
		}
		if !found {
			t.Errorf("%q: %q not in %+v", tc.keyword, tc.want, page.Items)
		}
	}
}

func TestMetadataUpdatesKeepUpdatedAt(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	id, _, err := db.Upsert(ctx, testItem(KindText, "pin me", "pin me"))
	if err != nil {
		t.Fatal(err)
	}
	before, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ToggleFavorite(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.TogglePinned(ctx, id); err != nil {
		t.Fatal(err)
	}
	note := "a note"
	if err := db.SetNote(ctx, id, &note); err != nil {
		t.Fatal(err)
	}
	after, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !after.IsFavorite || !after.IsPinned {
		t.Errorf("flags = favorite %v pinned %v", after.IsFavorite, after.IsPinned)
	}
	if !after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Errorf("updated_at moved: %v -> %v", before.UpdatedAt, after.UpdatedAt)
	}
}

func TestPagePaginationAndPinnedFirst(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	for i := 0; i < 4; i++ {
		if _, _, err := db.Upsert(ctx, testItem(KindText, string(rune('a'+i)), "text")); err != nil {
			t.Fatal(err)
		}
	}
	page, err := db.Page(ctx, Query{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 4 || len(page.Items) != 2 || !page.HasMore {
		t.Fatalf("page = %+v", page)
	}
	if _, err := db.TogglePinned(ctx, page.Items[0].ID); err != nil {
		t.Fatal(err)
	}
	next, err := db.Page(ctx, Query{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if !next.Items[0].IsPinned {
		t.Error("pinned item is not first")
	}
}

func TestKeywordWithFTSSyntaxCharacters(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	for _, text := range []string{`say "hi" now`, "100% done", "under_score"} {
		if _, _, err := db.Upsert(ctx, testItem(KindText, text, text)); err != nil {
			t.Fatal(err)
		}
	}
	for _, keyword := range []string{`"hi"`, "100%", "_"} {
		if _, err := db.Page(ctx, Query{Keyword: keyword}); err != nil {
			t.Errorf("%q: %v", keyword, err)
		}
	}
}

func TestPageFiltersTextSubKinds(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	subKind := func(value SubKind) *SubKind { return &value }
	items := []*Item{
		{Kind: KindText, Content: "https://example.com", SubKind: subKind(SubURL)},
		{Kind: KindText, Content: "name@example.com", SubKind: subKind(SubEmail)},
		{Kind: KindText, Content: "#ff8800", SubKind: subKind(SubColor)},
		{Kind: KindText, Content: "/tmp/report.pdf", SubKind: subKind(SubPath)},
		{Kind: KindText, Content: "plain text"},
		{Kind: KindImage, Content: "image.png"},
		{Kind: KindFiles, Content: "/tmp/report.pdf"},
	}
	for _, item := range items {
		if _, _, err := db.Upsert(ctx, item); err != nil {
			t.Fatal(err)
		}
	}

	cases := []struct {
		filter  string
		content string
		total   int64
		subKind bool
	}{
		{"text", "", 5, false},
		{"image", "image.png", 1, false},
		{"files", "/tmp/report.pdf", 1, false},
		{"url", "url", 1, true},
		{"email", "email", 1, true},
		{"color", "color", 1, true},
		{"path", "path", 1, true},
	}
	for _, tc := range cases {
		page, err := db.Page(ctx, Query{Filter: tc.filter})
		if err != nil {
			t.Fatalf("%s: %v", tc.filter, err)
		}
		if page.Total != tc.total || len(page.Items) != int(tc.total) {
			t.Errorf("%s page = total %d items %d, want %d", tc.filter, page.Total, len(page.Items), tc.total)
			continue
		}
		if tc.subKind {
			item := page.Items[0]
			if item.SubKind == nil || string(*item.SubKind) != tc.content {
				t.Errorf("%s sub kind = %v, want %q", tc.filter, item.SubKind, tc.content)
			}
		} else if tc.content != "" && page.Items[0].Content != tc.content {
			t.Errorf("%s content = %q, want %q", tc.filter, page.Items[0].Content, tc.content)
		}
	}
}

func TestPageCombinesCollectionAndContentCategory(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	group, err := db.CreateGroup(ctx, "test group")
	if err != nil {
		t.Fatal(err)
	}
	groupID := group.ID
	favoriteImage := &Item{Kind: KindImage, Content: "fav.png", GroupID: &groupID, IsFavorite: true}
	plainImage := &Item{Kind: KindImage, Content: "plain.png", GroupID: &groupID}
	favoriteText := &Item{Kind: KindText, Content: "fav text", GroupID: &groupID, IsFavorite: true}
	for _, item := range []*Item{favoriteImage, plainImage, favoriteText} {
		if _, _, err := db.Upsert(ctx, item); err != nil {
			t.Fatal(err)
		}
	}
	favorite := true
	page, err := db.Page(ctx, Query{Filter: "image", Favorite: &favorite, GroupID: &groupID})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].Content != "fav.png" {
		t.Fatalf("combined page = total %d items %+v", page.Total, page.Items)
	}

	page, err = db.Page(ctx, Query{Filter: "image", GroupID: &groupID})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 {
		t.Fatalf("group image total = %d, want 2", page.Total)
	}
}

func TestUpdateTextPreservesIdentityAndRequiresTextKind(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	created := time.Now().UTC().Add(-3 * time.Hour).Truncate(time.Second)
	item := testItem(KindText, "before", "before")
	item.CreatedAt = created
	item.UpdatedAt = created
	item.UseCount = 4
	id, _, err := db.Upsert(ctx, item)
	if err != nil {
		t.Fatal(err)
	}
	note := "kept"
	if err := db.SetNote(ctx, id, &note); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ToggleFavorite(ctx, id); err != nil {
		t.Fatal(err)
	}
	summary := "after"
	size := int64(len("after"))
	sub := SubURL
	if err := db.UpdateText(ctx, id, TextUpdate{
		Content:     "after",
		ContentHash: Hash(KindText, "after"),
		SearchText:  "after",
		Summary:     &summary,
		Size:        size,
		SubKind:     &sub,
		IsSensitive: true,
	}); err != nil {
		t.Fatal(err)
	}
	got, err := db.FindByID(ctx, id)
	if err != nil || got == nil {
		t.Fatalf("item = %v, err = %v", got, err)
	}
	if got.Content != "after" || got.ContentHash != Hash(KindText, "after") || got.SearchText == nil ||
		*got.SearchText != "after" || got.Summary == nil || *got.Summary != "after" ||
		got.Size == nil || *got.Size != size || got.SubKind == nil || *got.SubKind != SubURL || !got.IsSensitive {
		t.Fatalf("updated text fields = %+v", got)
	}
	if !got.UpdatedAt.Equal(created) || !got.CreatedAt.Equal(created) || got.UseCount != 4 {
		t.Errorf("update changed identity fields: %+v", got)
	}
	if got.Note == nil || *got.Note != note || !got.IsFavorite {
		t.Errorf("update changed note/favorite: %+v", got)
	}

	image := testItem(KindImage, "clipboard-images/a.png", "")
	imageID, _, err := db.Upsert(ctx, image)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateText(ctx, imageID, TextUpdate{Content: "text", SearchText: "text"}); err != nil {
		t.Fatal(err)
	}
	got, err = db.FindByID(ctx, imageID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Content != "clipboard-images/a.png" {
		t.Errorf("image row was rewritten: %+v", got)
	}
}
