package clipboard

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
)

func multiFormatConfig() settings.Clipboard {
	cfg := settings.Default().Clipboard
	cfg.Capture.KeepAllFormats = true
	return cfg
}

func formatKinds(item *database.Item) []database.Format {
	kinds := make([]database.Format, 0, len(item.Formats))
	for _, format := range item.Formats {
		kinds = append(kinds, format.Kind)
	}
	return kinds
}

func formatContent(item *database.Item, kind database.Format) string {
	for _, format := range item.Formats {
		if format.Kind == kind {
			return format.Content
		}
	}
	return ""
}

func TestMultiFormatIsDisabledByDefault(t *testing.T) {
	cfg := settings.Default().Clipboard
	if cfg.Capture.KeepAllFormats {
		t.Fatal("keepAllFormats must default to false")
	}
	svc, db, images := testService(t, cfg)
	file := filepath.Join(t.TempDir(), "note.txt")
	payload := Payload{
		Text:  "plain body",
		HTML:  "<b>plain body</b>",
		RTF:   `{\rtf1 plain body}`,
		PNG:   ingestFixturePNG(t),
		Files: []string{file},
	}
	id, changed, err := svc.Capture(context.Background(), payload, SourceApp{})
	if err != nil || !changed {
		t.Fatalf("changed = %t err = %v", changed, err)
	}
	item, err := db.FindByID(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if item.Kind != database.KindFiles || len(item.Formats) != 0 {
		t.Fatalf("item = %+v, want files only", item)
	}
	if usage, err := images.Usage(context.Background()); err != nil {
		t.Fatal(err)
	} else if usage != 0 {
		t.Errorf("disabled capture stored %d image bytes", usage)
	}
}

func TestMultiFormatKeepsEveryRepresentation(t *testing.T) {
	cfg := multiFormatConfig()
	svc, db, images := testService(t, cfg)
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "note.txt")
	png := ingestFixturePNG(t)
	payload := Payload{
		Text:  " plain body ",
		HTML:  "<b>plain body</b>",
		RTF:   `{\rtf1 plain body}`,
		PNG:   png,
		Files: []string{file},
	}
	id, changed, err := svc.Capture(ctx, payload, SourceApp{ID: "com.example.editor", Name: "Editor"})
	if err != nil || !changed {
		t.Fatalf("changed = %t err = %v", changed, err)
	}
	item, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if item.Kind != database.KindFiles {
		t.Fatalf("kind = %q, want files", item.Kind)
	}
	wantFormats := []database.Format{database.FormatHTML, database.FormatImage, database.FormatRTF, database.FormatText}
	if !slices.Equal(formatKinds(item), wantFormats) {
		t.Fatalf("formats = %v, want %v", formatKinds(item), wantFormats)
	}
	if got := formatContent(item, database.FormatText); got != "plain body" {
		t.Errorf("alt text = %q", got)
	}
	if got := formatContent(item, database.FormatHTML); got != payload.HTML {
		t.Errorf("alt html = %q", got)
	}
	if got := formatContent(item, database.FormatRTF); got != payload.RTF {
		t.Errorf("alt rtf = %q", got)
	}
	imageFile := formatContent(item, database.FormatImage)
	if _, err := os.Stat(images.OriginPath(imageFile)); err != nil {
		t.Errorf("alternate image not stored: %v", err)
	}

	write, err := svc.BuildWrite(item, false)
	if err != nil {
		t.Fatal(err)
	}
	if write.Text != "plain body" || write.HTML != payload.HTML || write.RTF != payload.RTF ||
		string(write.PNG) != string(png) || !slices.Equal(write.Files, payload.Files) {
		t.Errorf("write = text %q html %q rtf %q png %d files %v", write.Text, write.HTML, write.RTF, len(write.PNG), write.Files)
	}
	plain, err := svc.BuildWrite(item, true)
	if err != nil {
		t.Fatal(err)
	}
	if plain.HTML != "" || plain.RTF != "" {
		t.Errorf("plain write kept rich formats: %+v", plain)
	}
	if plain.Text != "plain body" || string(plain.PNG) != string(png) || !slices.Equal(plain.Files, payload.Files) {
		t.Errorf("plain write = text %q png %d files %v", plain.Text, len(plain.PNG), plain.Files)
	}
}

func TestMultiFormatKeepsRichTextAndImageAlternates(t *testing.T) {
	ctx := context.Background()
	cfg := multiFormatConfig()
	svc, db, _ := testService(t, cfg)
	payload := Payload{Text: "plain body", HTML: "<b>plain body</b>", RTF: `{\rtf1 plain body}`}
	id, _, err := svc.Capture(ctx, payload, SourceApp{})
	if err != nil {
		t.Fatal(err)
	}
	item, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if item.Kind != database.KindText || item.SubKind == nil || *item.SubKind != database.SubHTML {
		t.Fatalf("primary = %+v", item)
	}
	if !slices.Equal(formatKinds(item), []database.Format{database.FormatRTF}) {
		t.Fatalf("text formats = %v", formatKinds(item))
	}
	write, err := svc.BuildWrite(item, false)
	if err != nil {
		t.Fatal(err)
	}
	if write.Text != payload.Text || write.HTML != payload.HTML || write.RTF != payload.RTF {
		t.Errorf("write = %+v", write)
	}

	imagePayload := Payload{Text: "caption", HTML: "<p>caption</p>", PNG: ingestFixturePNG(t)}
	id, _, err = svc.Capture(ctx, imagePayload, SourceApp{})
	if err != nil {
		t.Fatal(err)
	}
	image, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if image.Kind != database.KindImage {
		t.Fatalf("image kind = %q", image.Kind)
	}
	if !slices.Equal(formatKinds(image), []database.Format{database.FormatHTML, database.FormatText}) {
		t.Fatalf("image formats = %v", formatKinds(image))
	}
	write, err = svc.BuildWrite(image, false)
	if err != nil {
		t.Fatal(err)
	}
	if write.Text != "caption" || write.HTML != "<p>caption</p>" || len(write.PNG) == 0 {
		t.Errorf("image write = %+v", write)
	}
}

func TestMultiFormatHonorsCopyPlainSourceRule(t *testing.T) {
	ctx := context.Background()
	cfg := multiFormatConfig()
	svc, db, _ := testService(t, cfg)
	source := SourceApp{ID: "com.example.plain"}
	svc.SourceApps.Apply(sourceapp.Permission{
		AppID: source.ID, Mode: sourceapp.ModeCopyPlain, Origin: sourceapp.OriginUser,
	})
	payload := Payload{
		Text:  "plain body",
		HTML:  "<b>plain body</b>",
		RTF:   `{\rtf1 plain body}`,
		PNG:   ingestFixturePNG(t),
		Files: nil,
	}
	id, changed, err := svc.Capture(ctx, payload, source)
	if err != nil || !changed {
		t.Fatalf("changed = %t err = %v", changed, err)
	}
	item, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if item.Kind != database.KindImage {
		t.Fatalf("kind = %q, want image", item.Kind)
	}
	if !slices.Equal(formatKinds(item), []database.Format{database.FormatText}) {
		t.Fatalf("copy-plain formats = %v, want text only", formatKinds(item))
	}
	if formatContent(item, database.FormatText) != "plain body" {
		t.Errorf("text = %q", formatContent(item, database.FormatText))
	}
}

func TestMultiFormatSkipsOversizedAndInvalidRepresentations(t *testing.T) {
	cfg := multiFormatConfig()
	svc, db, _ := testService(t, cfg)
	ctx := context.Background()
	large := strings.Repeat("a", 1024*1024+1)
	svc.policy.maxTextBytes = 1 << 20
	id, changed, err := svc.Capture(ctx, Payload{Text: "plain", HTML: large}, SourceApp{})
	if err != nil || !changed {
		t.Fatalf("changed = %t err = %v", changed, err)
	}
	item, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if item.Kind != database.KindText || item.Content != "plain" || len(item.Formats) != 0 || item.SubKind != nil {
		t.Fatalf("oversized html item = %+v", item)
	}

	id, changed, err = svc.Capture(ctx, Payload{Text: "fallback", PNG: []byte("not a png")}, SourceApp{})
	if err != nil || !changed {
		t.Fatalf("invalid png text capture: changed = %t err = %v", changed, err)
	}
	item, err = db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if item.Kind != database.KindText || item.Content != "fallback" || len(item.Formats) != 0 {
		t.Fatalf("invalid png item = %+v", item)
	}
}

func TestMultiFormatSecretPolicy(t *testing.T) {
	secret := "sk-" + strings.Repeat("z", 32)
	ctx := context.Background()
	png := ingestFixturePNG(t)

	cfg := multiFormatConfig()
	cfg.Sensitive.Handling = settings.SecretHandlingSkip
	svc, _, images := testService(t, cfg)
	if _, changed, err := svc.Capture(ctx, Payload{Text: secret, HTML: "<b>content</b>", PNG: png}, SourceApp{}); err != nil || changed {
		t.Fatalf("skip secret: changed = %t err = %v", changed, err)
	}
	if usage, err := images.Usage(ctx); err != nil {
		t.Fatal(err)
	} else if usage != 0 {
		t.Errorf("skipped secret wrote %d image bytes", usage)
	}

	cfg.Sensitive.Handling = settings.SecretHandlingMask
	svc, db, _ := testService(t, cfg)
	id, changed, err := svc.Capture(ctx, Payload{Text: secret, HTML: "<b>content</b>", PNG: png}, SourceApp{})
	if err != nil || !changed {
		t.Fatalf("mask secret: changed = %t err = %v", changed, err)
	}
	item, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if item.Kind != database.KindImage || !item.IsSensitive {
		t.Fatalf("masked item = %+v", item)
	}
	if got := formatContent(item, database.FormatText); got != secret {
		t.Errorf("masked alternate text = %q", got)
	}
}

func TestMultiFormatDedupeMergesFormats(t *testing.T) {
	cfg := multiFormatConfig()
	svc, db, _ := testService(t, cfg)
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "note.txt")
	first := Payload{Text: "caption", HTML: "<p>caption</p>", Files: []string{file}}
	id, _, err := svc.Capture(ctx, first, SourceApp{})
	if err != nil {
		t.Fatal(err)
	}
	secondID, _, deduplicated, err := svc.CaptureDetailed(ctx, Payload{Files: []string{file}}, SourceApp{})
	if err != nil {
		t.Fatal(err)
	}
	if !deduplicated || secondID != id {
		t.Fatalf("repeat id = %q dedup = %t, want %q", secondID, deduplicated, id)
	}
	item, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(formatKinds(item), []database.Format{database.FormatHTML, database.FormatText}) {
		t.Fatalf("formats after sparse repeat = %v", formatKinds(item))
	}
	if _, _, err := svc.Capture(ctx, Payload{Files: []string{file}, RTF: `{\rtf1 caption}`}, SourceApp{}); err != nil {
		t.Fatal(err)
	}
	item, err = db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(formatKinds(item), []database.Format{database.FormatHTML, database.FormatRTF, database.FormatText}) {
		t.Fatalf("formats after rich repeat = %v", formatKinds(item))
	}
}
