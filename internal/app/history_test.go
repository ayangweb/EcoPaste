package app

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/keystroke"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func TestNeedsAccessibility(t *testing.T) {
	model := &historyModel{}
	if !model.NeedsAccessibility(keystroke.ErrPermission) {
		t.Error("permission error was not recognized")
	}
	if model.NeedsAccessibility(nil) {
		t.Error("nil error asked for permission")
	}
}

func TestDeletePolicyProtectsFavoritesAndPinnedItems(t *testing.T) {
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	store, err := settings.Open(filepath.Join(root, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	favorite, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindText, Content: "favorite", IsFavorite: true})
	if err != nil {
		t.Fatal(err)
	}
	pinned, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindText, Content: "pinned", IsPinned: true})
	if err != nil {
		t.Fatal(err)
	}
	normal, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindText, Content: "normal"})
	if err != nil {
		t.Fatal(err)
	}
	model := &historyModel{runtime: &clipboardRuntime{db: db}, store: store}

	page, err := model.List(ctx, presentation.HistoryQuery{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]presentation.HistoryItem{}
	for _, row := range page.Items {
		rows[row.ID] = row
	}
	if rows[favorite].CanDelete || rows[favorite].DeleteConfirm {
		t.Errorf("favorite row = %+v", rows[favorite])
	}
	if rows[pinned].CanDelete || rows[pinned].DeleteConfirm {
		t.Errorf("pinned row = %+v", rows[pinned])
	}
	if !rows[normal].CanDelete || !rows[normal].DeleteConfirm {
		t.Errorf("normal row = %+v", rows[normal])
	}
	if err := model.Delete(ctx, favorite); err == nil {
		t.Error("protected favorite was deleted")
	}
	if err := model.Delete(ctx, pinned); err == nil {
		t.Error("protected pinned item was deleted")
	}

	if _, err := store.Update(map[string]any{"clipboard": map[string]any{"content": map[string]any{
		"confirmDelete": false,
	}}}); err != nil {
		t.Fatal(err)
	}
	page, err = model.List(ctx, presentation.HistoryQuery{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range page.Items {
		if row.ID == normal && (!row.CanDelete || row.DeleteConfirm) {
			t.Errorf("direct normal = %+v", row)
		}
	}
	if err := model.Delete(ctx, normal); err != nil {
		t.Errorf("direct delete failed: %v", err)
	}
}

func TestHistoryItemRedactsSensitiveSummary(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	summary := "sk-" + strings.Repeat("z", 32)
	model := &historyModel{store: store}
	row := model.historyItem(context.Background(), database.Item{Kind: database.KindText, Summary: &summary, IsSensitive: true}, model.clipboardConfig())
	if row.Title == summary || !strings.Contains(row.Title, "*") {
		t.Errorf("title was not redacted: %q", row.Title)
	}

	if _, err := store.Update(map[string]any{
		"clipboard": map[string]any{"sensitive": map[string]any{"handling": "show"}},
	}); err != nil {
		t.Fatal(err)
	}
	row = model.historyItem(context.Background(), database.Item{Kind: database.KindText, Summary: &summary, IsSensitive: true}, model.clipboardConfig())
	if row.Title != summary {
		t.Errorf("title = %q, want full summary", row.Title)
	}
}

func TestHistoryItemIncludesSourceAppIcon(t *testing.T) {
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	icons := storage.NewAppIconStore(filepath.Join(root, "resources"))
	iconFile, err := icons.StorePNG(testPNG(t))
	if err != nil {
		t.Fatal(err)
	}
	source := "com.example.editor"
	if err := db.EnsureApp(context.Background(), source, "Editor", &iconFile); err != nil {
		t.Fatal(err)
	}
	summary := "hello"
	if _, _, err := db.Upsert(context.Background(), &database.Item{
		Kind:        database.KindText,
		Content:     summary,
		Summary:     &summary,
		SourceAppID: &source,
	}); err != nil {
		t.Fatal(err)
	}
	page, err := db.Page(context.Background(), database.Query{})
	if err != nil {
		t.Fatal(err)
	}
	model := &historyModel{runtime: &clipboardRuntime{db: db, appIcons: icons}}
	row := model.historyItem(context.Background(), page.Items[0], model.clipboardConfig())
	if row.SourceAppIcon != icons.Path(iconFile) {
		t.Errorf("source icon = %q", row.SourceAppIcon)
	}
}

func TestPreviewRedactsSensitiveText(t *testing.T) {
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	store, err := settings.Open(filepath.Join(root, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	secret := "sk-" + strings.Repeat("z", 32)
	html := database.SubHTML
	plain := "token: " + secret
	item := &database.Item{
		Kind:        database.KindText,
		Content:     "<p>token: " + secret + "</p>",
		Summary:     &secret,
		SearchText:  &plain,
		SubKind:     &html,
		IsSensitive: true,
	}
	id, _, err := db.Upsert(context.Background(), item)
	if err != nil {
		t.Fatal(err)
	}
	model := &historyModel{
		runtime: &clipboardRuntime{db: db, images: storage.NewImageStore(filepath.Join(root, "resources"))},
		store:   store,
	}
	preview, err := model.Preview(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if !preview.Enabled {
		t.Fatal("preview was disabled")
	}
	if preview.Title != i18n.T(i18n.PreviewTitleText) {
		t.Errorf("preview title = %q, want fixed text title %q", preview.Title, i18n.T(i18n.PreviewTitleText))
	}
	if strings.Contains(preview.Text, secret) || strings.Contains(preview.Title, secret) {
		t.Errorf("preview leaked secret: %+v", preview)
	}
	if preview.RichText != "" {
		t.Error("sensitive preview kept raw rich text")
	}

}

func TestImagePreviewUsesFixedTitle(t *testing.T) {
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	store, err := settings.Open(filepath.Join(root, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	images := storage.NewImageStore(filepath.Join(root, "resources"))
	stored, err := images.StorePNG(testPNG(t))
	if err != nil {
		t.Fatal(err)
	}
	id, _, err := db.Upsert(context.Background(), &database.Item{
		Kind:    database.KindImage,
		Content: stored.FileName,
		Width:   &stored.Width,
		Height:  &stored.Height,
	})
	if err != nil {
		t.Fatal(err)
	}
	model := &historyModel{
		runtime: &clipboardRuntime{db: db, images: images},
		store:   store,
	}

	preview, err := model.Preview(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Title != i18n.T(i18n.PreviewTitleImage) {
		t.Errorf("preview title = %q, want fixed image title %q", preview.Title, i18n.T(i18n.PreviewTitleImage))
	}
	// The leading metadata segment must be the dimensions label, so the
	// preview does not fall back to the generic image type name.
	wantMeta := i18n.Tf(i18n.ImageSizeTitle, 2, 2) + " · "
	if !strings.HasPrefix(preview.Meta, wantMeta) {
		t.Errorf("image metadata = %q, want prefix %q", preview.Meta, wantMeta)
	}
	if preview.ImagePath != images.OriginPath(stored.FileName) {
		t.Errorf("image path = %q", preview.ImagePath)
	}
}

func TestPreviewIncludesRichText(t *testing.T) {
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	store, err := settings.Open(filepath.Join(root, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := &historyModel{
		runtime: &clipboardRuntime{db: db, images: storage.NewImageStore(filepath.Join(root, "resources"))},
		store:   store,
	}
	cases := []struct {
		name    string
		subKind database.SubKind
		content string
		format  string
	}{
		{"html", database.SubHTML, "<p>Hello <b>world</b></p>", "html"},
		{"rtf", database.SubRTF, `{\rtf1\ansi Hello \b world\b0}`, "rtf"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plain := "Hello world"
			subKind := tc.subKind
			id, _, err := db.Upsert(context.Background(), &database.Item{
				Kind:       database.KindText,
				Content:    tc.content,
				Summary:    &plain,
				SearchText: &plain,
				SubKind:    &subKind,
			})
			if err != nil {
				t.Fatal(err)
			}
			preview, err := model.Preview(context.Background(), id)
			if err != nil {
				t.Fatal(err)
			}
			if preview.RichFormat != tc.format || preview.RichText != tc.content {
				t.Errorf("rich preview = %q/%q, want %q/%q",
					preview.RichFormat, preview.RichText, tc.format, tc.content)
			}
			if preview.Text != plain {
				t.Errorf("plain fallback = %q, want %q", preview.Text, plain)
			}
		})
	}
}

func TestDeleteRemovesImageFile(t *testing.T) {
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "db", "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	images := storage.NewImageStore(filepath.Join(root, "resources"))
	stored, err := images.StorePNG(testPNG(t))
	if err != nil {
		t.Fatal(err)
	}
	item := &database.Item{
		ID:      database.NewID(),
		Kind:    database.KindImage,
		Content: stored.FileName,
	}
	id, _, err := db.Upsert(context.Background(), item)
	if err != nil {
		t.Fatal(err)
	}

	model := &historyModel{runtime: &clipboardRuntime{db: db, images: images}}
	if err := model.Delete(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(images.OriginPath(stored.FileName)); !os.IsNotExist(err) {
		t.Errorf("image still exists: %v", err)
	}
	found, err := db.FindByID(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if found != nil {
		t.Errorf("item %s still exists", id)
	}
}

func TestDeleteRemovesAlternateImageFile(t *testing.T) {
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "db", "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	images := storage.NewImageStore(filepath.Join(root, "resources"))
	stored, err := images.StorePNG(testPNG(t))
	if err != nil {
		t.Fatal(err)
	}
	id, _, err := db.Upsert(context.Background(), &database.Item{
		ID:      database.NewID(),
		Kind:    database.KindFiles,
		Content: "/tmp/a",
		Formats: []database.ItemFormat{{Kind: database.FormatImage, Content: stored.FileName}},
	})
	if err != nil {
		t.Fatal(err)
	}
	model := &historyModel{runtime: &clipboardRuntime{db: db, images: images}}
	if err := model.Delete(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(images.OriginPath(stored.FileName)); !os.IsNotExist(err) {
		t.Errorf("alternate image still exists: %v", err)
	}
	found, err := db.FindByID(context.Background(), id)
	if err != nil || found != nil {
		t.Errorf("item after delete = %+v, %v", found, err)
	}
}

func TestDeleteUnknownItemIsNoop(t *testing.T) {
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	model := &historyModel{runtime: &clipboardRuntime{db: db, images: storage.NewImageStore(root)}}
	if err := model.Delete(context.Background(), "missing"); err != nil {
		t.Fatalf("delete missing item: %v", err)
	}
}

func testPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
