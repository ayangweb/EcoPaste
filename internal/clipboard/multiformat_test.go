package clipboard

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
)

func keepAllClipboard() settings.Clipboard {
	cfg := settings.Default().Clipboard
	cfg.Capture.KeepAllFormats = true
	return cfg
}

func allFormatsPayload(t *testing.T) (Payload, []string) {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(file, []byte("note"), 0o644); err != nil {
		t.Fatal(err)
	}
	return Payload{
		Files: []string{file, dir},
		PNG:   ingestFixturePNG(t),
		HTML:  "<p><b>plain</b></p>",
		RTF:   `{\rtf1\ansi plain}`,
		Text:  "plain",
	}, []string{file, dir}
}

func TestCaptureKeepAllFormatsDefaultOffStoresMostSpecificOnly(t *testing.T) {
	svc, db, _ := testService(t, settings.Default().Clipboard)
	payload, paths := allFormatsPayload(t)
	id, changed, err := svc.Capture(context.Background(), payload, SourceApp{})
	if err != nil || !changed {
		t.Fatalf("changed = %v err = %v", changed, err)
	}
	item, err := db.FindByID(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if item.Kind != database.KindFiles || item.Content != strings.Join(paths, "\n") {
		t.Fatalf("item = %+v, want files %v", item, paths)
	}
	page, err := db.Page(context.Background(), database.Query{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 {
		t.Fatalf("history rows = %d, want only the files row", page.Total)
	}
}

func TestCaptureKeepAllFormatsStoresEveryRepresentation(t *testing.T) {
	svc, db, images := testService(t, keepAllClipboard())
	ctx := context.Background()
	source := SourceApp{ID: "com.example.app", Name: "Example"}
	payload, _ := allFormatsPayload(t)

	id, changed, deduplicated, err := svc.CaptureDetailed(ctx, payload, source)
	if err != nil || !changed || deduplicated {
		t.Fatalf("id=%q changed=%t deduplicated=%t err=%v", id, changed, deduplicated, err)
	}
	primary, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if primary.Kind != database.KindFiles {
		t.Fatalf("primary item kind = %s, want files", primary.Kind)
	}

	page, err := db.Page(ctx, database.Query{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 5 {
		t.Fatalf("history rows = %d, want files, image, HTML, RTF, and plain text", page.Total)
	}
	seen := map[string]bool{}
	var imageContent string
	for _, item := range page.Items {
		if item.SourceAppID == nil || *item.SourceAppID != source.ID {
			t.Errorf("%s item lost its source app: %v", item.Kind, item.SourceAppID)
		}
		switch item.Kind {
		case database.KindFiles:
			seen["files"] = true
		case database.KindImage:
			seen["image"] = true
			imageContent = item.Content
		case database.KindText:
			sub := ""
			if item.SubKind != nil {
				sub = string(*item.SubKind)
			}
			seen["text:"+sub] = true
			full, err := db.FindByID(ctx, item.ID)
			if err != nil {
				t.Fatal(err)
			}
			if full.SearchText == nil || *full.SearchText != "plain" {
				t.Errorf("text/%s search fallback = %v, want plain", sub, full.SearchText)
			}
		}
	}
	for _, key := range []string{"files", "image", "text:html", "text:rtf", "text:"} {
		if !seen[key] {
			t.Errorf("missing history representation %q; seen=%v", key, seen)
		}
	}
	if imageContent == "" {
		t.Fatal("image item has no stored file name")
	}
	if _, err := os.Stat(images.OriginPath(imageContent)); err != nil {
		t.Errorf("image was not stored: %v", err)
	}
}

func TestCaptureKeepAllFormatsDeduplicatesEveryRow(t *testing.T) {
	svc, db, _ := testService(t, keepAllClipboard())
	ctx := context.Background()
	payload := Payload{Text: "same plain", HTML: "<b>same plain</b>", RTF: `{\rtf1 same plain}`}

	id, changed, deduplicated, err := svc.CaptureDetailed(ctx, payload, SourceApp{})
	if err != nil || !changed || deduplicated {
		t.Fatalf("first capture id=%q changed=%t deduplicated=%t err=%v", id, changed, deduplicated, err)
	}
	page, err := db.Page(ctx, database.Query{})
	if err != nil || page.Total != 3 {
		t.Fatalf("rows after first capture = %d, err=%v", page.Total, err)
	}

	id, changed, deduplicated, err = svc.CaptureDetailed(ctx, payload, SourceApp{})
	if err != nil || !changed || !deduplicated {
		t.Fatalf("repeat capture id=%q changed=%t deduplicated=%t err=%v", id, changed, deduplicated, err)
	}
	page, err = db.Page(ctx, database.Query{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 3 {
		t.Fatalf("repeat capture changed row count to %d", page.Total)
	}
	for _, item := range page.Items {
		if item.UseCount != 2 {
			t.Errorf("%s/%v use count = %d, want 2", item.Kind, item.SubKind, item.UseCount)
		}
	}

	mixed := Payload{Text: "new plain", HTML: "<b>same plain</b>", RTF: `{\rtf1 same plain}`}
	_, changed, deduplicated, err = svc.CaptureDetailed(ctx, mixed, SourceApp{})
	if err != nil || !changed || deduplicated {
		t.Fatalf("mixed capture changed=%t deduplicated=%t err=%v", changed, deduplicated, err)
	}
	page, err = db.Page(ctx, database.Query{})
	if err != nil || page.Total != 4 {
		t.Fatalf("rows after mixed capture = %d, err=%v", page.Total, err)
	}
}

func TestCaptureKeepAllFormatsDuplicatesIdenticalContentOnce(t *testing.T) {
	svc, db, _ := testService(t, keepAllClipboard())
	ctx := context.Background()
	_, changed, err := svc.Capture(ctx, Payload{Text: "same", HTML: "same"}, SourceApp{})
	if err != nil || !changed {
		t.Fatalf("changed=%t err=%v", changed, err)
	}
	page, err := db.Page(ctx, database.Query{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 {
		t.Fatalf("identical text representations created %d rows, want 1", page.Total)
	}
	if page.Items[0].SubKind == nil || *page.Items[0].SubKind != database.SubHTML {
		t.Fatalf("kept representation sub kind = %v, want HTML", page.Items[0].SubKind)
	}
	if page.Items[0].UseCount != 1 {
		t.Fatalf("use count = %d, want 1", page.Items[0].UseCount)
	}
}

func TestCaptureKeepAllFormatsRespectsCopyPlainSourceRule(t *testing.T) {
	svc, db, _ := testService(t, keepAllClipboard())
	ctx := context.Background()
	source := SourceApp{ID: "com.example.plain"}
	svc.SourceApps.Replace([]sourceapp.Permission{
		{AppID: source.ID, Mode: sourceapp.ModeCopyPlain, Origin: sourceapp.OriginUser},
	})
	payload := Payload{Text: "plain", HTML: "<b>plain</b>", RTF: `{\rtf1 plain}`, PNG: ingestFixturePNG(t)}
	if _, changed, err := svc.Capture(ctx, payload, source); err != nil || !changed {
		t.Fatalf("changed=%t err=%v", changed, err)
	}
	page, err := db.Page(ctx, database.Query{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 {
		t.Fatalf("copy-as-plain rows = %d, want image and plain text", page.Total)
	}
	for _, item := range page.Items {
		if item.Kind == database.KindText && item.SubKind != nil {
			t.Errorf("copy-as-plain kept rich text sub kind %s", *item.SubKind)
		}
	}
}

func TestCaptureKeepAllFormatsBlocksSecretSnapshot(t *testing.T) {
	cfg := keepAllClipboard()
	cfg.Sensitive.Handling = settings.SecretHandlingSkip
	svc, db, images := testService(t, cfg)
	ctx := context.Background()
	secret := "sk-" + strings.Repeat("z", 32)
	payload := Payload{
		Files: []string{t.TempDir()},
		PNG:   ingestFixturePNG(t),
		HTML:  "<b>" + secret + "</b>",
		Text:  secret,
	}
	if _, changed, err := svc.Capture(ctx, payload, SourceApp{}); err != nil || changed {
		t.Fatalf("secret snapshot changed=%t err=%v", changed, err)
	}
	page, err := db.Page(ctx, database.Query{})
	if err != nil || page.Total != 0 {
		t.Fatalf("secret snapshot stored %d rows, err=%v", page.Total, err)
	}
	originDir := filepath.Dir(filepath.Dir(images.OriginPath(strings.Repeat("ab", 32) + ".png")))
	if entries, err := os.ReadDir(originDir); err == nil && len(entries) != 0 {
		t.Fatalf("secret snapshot still stored %d images", len(entries))
	}
}

func TestCaptureKeepAllFormatsMarksSensitiveTextRepresentations(t *testing.T) {
	cfg := keepAllClipboard()
	cfg.Sensitive.Handling = settings.SecretHandlingMask
	svc, db, _ := testService(t, cfg)
	ctx := context.Background()
	secret := "sk-" + strings.Repeat("z", 32)
	if _, changed, err := svc.Capture(ctx, Payload{
		Text: "key " + secret, HTML: "<b>key " + secret + "</b>", RTF: `{\rtf1 key ` + secret + `}`,
	}, SourceApp{}); err != nil || !changed {
		t.Fatalf("changed=%t err=%v", changed, err)
	}
	page, err := db.Page(ctx, database.Query{})
	if err != nil || page.Total != 3 {
		t.Fatalf("rows = %d, err=%v", page.Total, err)
	}
	for _, item := range page.Items {
		if item.Kind != database.KindText || !item.IsSensitive {
			t.Errorf("item = %+v, want sensitive text representation", item)
		}
	}
}

func TestCaptureKeepAllFormatsSkipsOversizedRepresentations(t *testing.T) {
	svc, db, _ := testService(t, keepAllClipboard())
	ctx := context.Background()
	svc.policy.maxTextBytes = 64
	svc.policy.maxImageBytes = 1
	payload := Payload{
		PNG:  ingestFixturePNG(t),
		HTML: "<p>" + strings.Repeat("x", 128) + "</p>",
		RTF:  `{\rtf1 ok}`,
		Text: "plain",
	}
	if _, changed, err := svc.Capture(ctx, payload, SourceApp{}); err != nil || !changed {
		t.Fatalf("changed=%t err=%v", changed, err)
	}
	page, err := db.Page(ctx, database.Query{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 {
		t.Fatalf("rows = %d, want RTF and plain text only", page.Total)
	}
	for _, item := range page.Items {
		if item.Kind != database.KindText {
			t.Fatalf("item = %+v, want oversized image skipped", item)
		}
		if item.SubKind != nil && *item.SubKind == database.SubHTML {
			t.Fatal("oversized HTML was stored")
		}
	}
}

func TestCaptureKeepAllFormatsSkipsCorruptImageAndKeepsOtherFormats(t *testing.T) {
	svc, db, _ := testService(t, keepAllClipboard())
	ctx := context.Background()
	payload := Payload{PNG: []byte("invalid PNG"), HTML: "<b>plain</b>", Text: "plain"}
	if _, changed, err := svc.Capture(ctx, payload, SourceApp{}); err != nil || !changed {
		t.Fatalf("changed=%t err=%v", changed, err)
	}
	page, err := db.Page(ctx, database.Query{})
	if err != nil || page.Total != 2 {
		t.Fatalf("rows = %d, want HTML and plain text despite corrupt image, err=%v", page.Total, err)
	}

	if _, changed, err := svc.Capture(ctx, Payload{PNG: []byte("invalid PNG")}, SourceApp{}); err == nil || changed {
		t.Fatalf("image-only corrupt payload changed=%t err=%v, want error", changed, err)
	}
}

func TestCaptureKeepAllFormatsCachesFileIconsOnceAfterPersistence(t *testing.T) {
	svc, db, _ := testService(t, keepAllClipboard())
	ctx := context.Background()
	payload, paths := allFormatsPayload(t)
	calls := 0
	svc.CacheFileIcons = func(gotCtx context.Context, files []FileReference) {
		calls++
		if len(files) != len(paths) {
			t.Errorf("cached files = %d, want %d", len(files), len(paths))
		}
		page, err := db.Page(gotCtx, database.Query{})
		if err != nil || page.Total != 5 {
			t.Errorf("icon cache ran before all formats persisted: rows=%d err=%v", page.Total, err)
		}
	}
	if _, changed, err := svc.Capture(ctx, payload, SourceApp{}); err != nil || !changed {
		t.Fatalf("changed=%t err=%v", changed, err)
	}
	if calls != 1 {
		t.Fatalf("icon cache calls = %d, want 1", calls)
	}
}
