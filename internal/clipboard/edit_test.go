package clipboard

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestEditTextUpdatesDerivedFieldsAndKeepsRowIdentity(t *testing.T) {
	cfg := settings.Default().Clipboard
	svc, db, _ := testService(t, cfg)
	ctx := context.Background()
	older := time.Now().UTC().Add(-2 * time.Hour)
	// Backdate the row so a wrongly refreshed updated_at is visible.
	id, _, err := db.Upsert(ctx, &database.Item{
		Kind:       database.KindText,
		Content:    "original alphaword",
		CreatedAt:  older,
		UpdatedAt:  older,
		UseCount:   3,
		SearchText: ptr("original alphaword"),
	})
	if err != nil {
		t.Fatal(err)
	}
	// Metadata that editing must never disturb.
	note := "keep this note"
	if err := db.SetNote(ctx, id, &note); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ToggleFavorite(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.TogglePinned(ctx, id); err != nil {
		t.Fatal(err)
	}
	group, err := db.CreateGroup(ctx, "Work")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetGroup(ctx, id, &group.ID); err != nil {
		t.Fatal(err)
	}
	before, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	edited := "  https://example.com/betaword  "
	gotChanged, err := svc.EditText(ctx, id, edited)
	if err != nil || !gotChanged {
		t.Fatalf("EditText changed=%t err=%v", gotChanged, err)
	}
	item, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if item.Content != edited {
		t.Errorf("content = %q, want %q", item.Content, edited)
	}
	if item.ContentHash != database.Hash(database.KindText, edited) {
		t.Errorf("content hash = %q", item.ContentHash)
	}
	if item.SearchText == nil || *item.SearchText != edited {
		t.Errorf("search text = %v", item.SearchText)
	}
	if item.Size == nil || *item.Size != int64(len(edited)) {
		t.Errorf("size = %v, want %d", item.Size, len(edited))
	}
	wantSummary := strings.TrimSpace(edited)
	if item.Summary == nil || *item.Summary != wantSummary {
		t.Errorf("summary = %v, want %q", item.Summary, wantSummary)
	}
	if item.SubKind == nil || *item.SubKind != database.SubURL {
		t.Errorf("sub kind = %v, want url", item.SubKind)
	}
	if item.IsSensitive {
		t.Error("edited plain text marked sensitive")
	}
	if !item.UpdatedAt.Equal(before.UpdatedAt) || !item.CreatedAt.Equal(before.CreatedAt) {
		t.Errorf("edit changed timestamps: updated_at %v -> %v, created_at %v -> %v",
			before.UpdatedAt, item.UpdatedAt, before.CreatedAt, item.CreatedAt)
	}
	if item.UseCount != before.UseCount {
		t.Errorf("use count = %d, want %d", item.UseCount, before.UseCount)
	}
	if !item.IsFavorite || !item.IsPinned {
		t.Errorf("favorite=%t pinned=%t, want both kept", item.IsFavorite, item.IsPinned)
	}
	if item.Note == nil || *item.Note != note {
		t.Errorf("note = %v, want %q", item.Note, note)
	}
	if item.GroupID == nil || *item.GroupID != group.ID {
		t.Errorf("group = %v, want %q", item.GroupID, group.ID)
	}

	// The search index follows search_text: the new content matches, the old
	// content does not.
	page, err := db.Page(ctx, database.Query{Keyword: "betaword"})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || page.Items[0].ID != id {
		t.Fatalf("search for edited text matched %+v", page)
	}
	page, err = db.Page(ctx, database.Query{Keyword: "alphaword"})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 0 {
		t.Fatalf("search for replaced text still matched %d rows", page.Total)
	}

	// Both paste paths write the edited text and nothing of the old value.
	for _, plain := range []bool{false, true} {
		write, err := svc.BuildWrite(item, plain)
		if err != nil {
			t.Fatalf("plain=%t: build write: %v", plain, err)
		}
		if write.Text != edited || write.HTML != "" || write.RTF != "" {
			t.Errorf("plain=%t: write = %+v, want edited text only", plain, write)
		}
	}

	// An unchanged save is a no-op and reports changed=false.
	gotChanged, err = svc.EditText(ctx, id, edited)
	if err != nil || gotChanged {
		t.Fatalf("unchanged EditText changed=%t err=%v", gotChanged, err)
	}
}

func TestEditTextRecomputesSubKindAndWhitespace(t *testing.T) {
	svc, db, _ := testService(t, settings.Default().Clipboard)
	ctx := context.Background()
	id, _, _, err := svc.CaptureDetailed(ctx, Payload{Text: "https://example.com"}, SourceApp{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.EditText(ctx, id, "just plain words"); err != nil {
		t.Fatal(err)
	}
	item, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if item.SubKind != nil {
		t.Errorf("sub kind = %v, want cleared", *item.SubKind)
	}
	if _, err := svc.EditText(ctx, id, "   "); err != nil {
		t.Fatalf("whitespace-only edit rejected: %v", err)
	}
	item, err = db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if item.Content != "   " {
		t.Errorf("content = %q, want whitespace kept verbatim", item.Content)
	}
	if item.Summary == nil || *item.Summary != "   " {
		t.Errorf("summary = %v, want the whitespace kept as visible text", item.Summary)
	}
}

func TestEditRichTextStartsFromPlainTextAndSavesPlainText(t *testing.T) {
	svc, db, _ := testService(t, settings.Default().Clipboard)
	ctx := context.Background()
	html := "<p><b>original</b> rich</p>"
	plain := "original rich"
	summary := plain
	size := int64(len(html))
	sub := database.SubHTML
	id, _, err := db.Upsert(ctx, &database.Item{
		Kind:        database.KindText,
		SubKind:     &sub,
		Content:     html,
		ContentHash: database.Hash(database.KindText, html),
		SearchText:  &plain,
		Summary:     &summary,
		Size:        &size,
	})
	if err != nil {
		t.Fatal(err)
	}
	item, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	content, err := EditContent(item)
	if err != nil {
		t.Fatal(err)
	}
	if content.Text != plain || !content.Rich || content.ID != id {
		t.Fatalf("EditContent = %+v, want plain text with rich flag", content)
	}

	// Saving unchanged text leaves the rich markup intact.
	changed, err := svc.EditText(ctx, id, plain)
	if err != nil || changed {
		t.Fatalf("unchanged rich edit changed=%t err=%v", changed, err)
	}
	kept, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if kept.Content != html || kept.SubKind == nil || *kept.SubKind != database.SubHTML {
		t.Fatalf("unchanged rich edit rewrote markup: %+v", kept)
	}

	// Saving different text keeps plain text only.
	newText := "rewritten rich"
	changed, err = svc.EditText(ctx, id, newText)
	if err != nil || !changed {
		t.Fatalf("rich EditText changed=%t err=%v", changed, err)
	}
	item, err = db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if item.Content != newText || item.SearchText == nil || *item.SearchText != newText {
		t.Errorf("content=%q search=%v, want plain text only", item.Content, item.SearchText)
	}
	if item.SubKind != nil {
		t.Errorf("sub kind = %v, want rich sub kind dropped", *item.SubKind)
	}
	content, err = EditContent(item)
	if err != nil {
		t.Fatal(err)
	}
	if content.Rich {
		t.Error("edited row still reported as rich")
	}
	for _, plain := range []bool{false, true} {
		write, err := svc.BuildWrite(item, plain)
		if err != nil {
			t.Fatalf("plain=%t: build write: %v", plain, err)
		}
		if write.Text != newText || write.HTML != "" || write.RTF != "" {
			t.Errorf("plain=%t: write = %+v, want plain edited text", plain, write)
		}
	}
}

func TestEditTextRejectsInvalidTargetsAndContent(t *testing.T) {
	cfg := settings.Default().Clipboard
	cfg.Capture.MaxTextMB = 1
	svc, db, _ := testService(t, cfg)
	ctx := context.Background()
	id, _, _, err := svc.CaptureDetailed(ctx, Payload{Text: "small"}, SourceApp{})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.EditText(ctx, "missing", "text"); err == nil || err.Error() != i18n.T(i18n.HistoryItemMissing) {
		t.Errorf("missing id error = %v", err)
	}
	if _, err := svc.EditText(ctx, id, ""); err == nil || err.Error() != i18n.T(i18n.ErrorEditEmpty) {
		t.Errorf("empty text error = %v", err)
	}
	tooLarge := strings.Repeat("a", (1<<20)+1)
	if _, err := svc.EditText(ctx, id, tooLarge); err == nil || err.Error() != i18n.T(i18n.ErrorEditTooLarge) {
		t.Errorf("oversized text error = %v", err)
	}
	// Rejected saves never touch the stored row.
	item, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if item.Content != "small" {
		t.Errorf("content = %q after rejected saves", item.Content)
	}

	imageID, _, err := db.Upsert(ctx, &database.Item{
		Kind:        database.KindImage,
		Content:     "clipboard-images/sha.png",
		ContentHash: database.Hash(database.KindImage, "clipboard-images/sha.png"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.EditText(ctx, imageID, "text"); err == nil || err.Error() != i18n.T(i18n.ErrorEditUnsupported) {
		t.Errorf("image edit error = %v", err)
	}
	image, err := db.FindByID(ctx, imageID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := EditContent(image); err == nil || err.Error() != i18n.T(i18n.ErrorEditUnsupported) {
		t.Errorf("image EditContent error = %v", err)
	}
	if _, err := EditContent(nil); err == nil {
		t.Error("nil EditContent succeeded")
	}
}

func TestEditTextAllowsUnlimitedSizeWhenConfigured(t *testing.T) {
	cfg := settings.Default().Clipboard
	cfg.Capture.MaxTextMB = 0
	svc, db, _ := testService(t, cfg)
	ctx := context.Background()
	id, _, _, err := svc.CaptureDetailed(ctx, Payload{Text: "small"}, SourceApp{})
	if err != nil {
		t.Fatal(err)
	}
	large := strings.Repeat("x", (1<<20)+10)
	if changed, err := svc.EditText(ctx, id, large); err != nil || !changed {
		t.Fatalf("unlimited edit changed=%t err=%v", changed, err)
	}
	item, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(item.Content) != len(large) {
		t.Errorf("stored %d bytes, want %d", len(item.Content), len(large))
	}
}

func TestEditTextKeepsRowWhenHashMatchesAnotherItem(t *testing.T) {
	svc, db, _ := testService(t, settings.Default().Clipboard)
	ctx := context.Background()
	first, _, _, err := svc.CaptureDetailed(ctx, Payload{Text: "first alphaword"}, SourceApp{})
	if err != nil {
		t.Fatal(err)
	}
	second, _, _, err := svc.CaptureDetailed(ctx, Payload{Text: "second betaword"}, SourceApp{})
	if err != nil {
		t.Fatal(err)
	}
	firstItem, err := db.FindByID(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	secondItem, err := db.FindByID(ctx, second)
	if err != nil {
		t.Fatal(err)
	}

	if changed, err := svc.EditText(ctx, first, "second betaword"); err != nil || !changed {
		t.Fatalf("EditText changed=%t err=%v", changed, err)
	}
	edited, err := db.FindByID(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	if edited.ID != first || edited.Content != "second betaword" {
		t.Errorf("edited row = %+v", edited)
	}
	if !edited.CreatedAt.Equal(firstItem.CreatedAt) || !edited.UpdatedAt.Equal(firstItem.UpdatedAt) {
		t.Errorf("edited row lost its identity timestamps: %+v", edited)
	}
	other, err := db.FindByID(ctx, second)
	if err != nil {
		t.Fatal(err)
	}
	if other.Content != "second betaword" || !other.UpdatedAt.Equal(secondItem.UpdatedAt) || other.UseCount != secondItem.UseCount {
		t.Errorf("existing row with the same hash was modified: %+v", other)
	}
	page, err := db.Page(ctx, database.Query{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 {
		t.Errorf("total = %d, want both rows kept", page.Total)
	}
}

func TestEditTextRecomputesSensitivity(t *testing.T) {
	svc, db, _ := testService(t, settings.Default().Clipboard)
	ctx := context.Background()
	id, _, _, err := svc.CaptureDetailed(ctx, Payload{Text: "plain"}, SourceApp{})
	if err != nil {
		t.Fatal(err)
	}
	token := "ghp_" + strings.Repeat("a", 36)
	if changed, err := svc.EditText(ctx, id, "token "+token); err != nil || !changed {
		t.Fatalf("EditText changed=%t err=%v", changed, err)
	}
	item, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !item.IsSensitive {
		t.Error("edited row with a token was not marked sensitive")
	}
	if changed, err := svc.EditText(ctx, id, "cleaned up"); err != nil || !changed {
		t.Fatalf("EditText changed=%t err=%v", changed, err)
	}
	item, err = db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if item.IsSensitive {
		t.Error("edited row without secrets stayed sensitive")
	}
}

func ptr[T any](value T) *T { return &value }
