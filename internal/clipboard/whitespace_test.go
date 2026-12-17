package clipboard

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
)

func TestCaptureWhitespaceRoundTrip(t *testing.T) {
	for _, test := range []struct {
		name string
		text string
	}{
		{name: "newline", text: "\n"},
		{name: "tab", text: "\t"},
		{name: "space", text: " "},
		{name: "carriage return and newline", text: "\r\n"},
		{name: "mixed whitespace", text: " \n\t\r\n  \t"},
		{name: "unicode whitespace", text: "\u00a0\u2003\u3000\u2028\u2029"},
		{name: "padded text", text: " \n\tcode\t\r\n "},
		{name: "embedded whitespace", text: "a[\n\t]a"},
		{name: "literal escape sequences", text: `\n\t`},
	} {
		t.Run(test.name, func(t *testing.T) {
			svc, db, _ := testService(t, settings.Default().Clipboard)
			ctx := context.Background()
			id, changed, duplicate, err := svc.CaptureDetailed(ctx, Payload{Text: test.text}, SourceApp{})
			if err != nil || !changed || duplicate || id == "" {
				t.Fatalf("capture id=%q changed=%t duplicate=%t err=%v", id, changed, duplicate, err)
			}
			item, err := db.FindByID(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if item.Kind != database.KindText || item.Content != test.text || item.SearchText == nil || *item.SearchText != test.text {
				t.Fatal("stored text differs from the copied content")
			}
			if item.ContentHash != database.Hash(database.KindText, test.text) || item.Size == nil || *item.Size != int64(len(test.text)) {
				t.Fatal("stored hash or byte count does not describe the original text")
			}
			for _, plain := range []bool{false, true} {
				write, err := svc.BuildWrite(item, plain)
				if err != nil || write.Text != test.text || write.HTML != "" || write.RTF != "" {
					t.Fatalf("plain=%t: write did not preserve the copied text, err=%v", plain, err)
				}
			}
			page, err := db.Page(ctx, database.Query{})
			if err != nil || len(page.Items) != 1 {
				t.Fatalf("list count=%d err=%v", len(page.Items), err)
			}
			wantSummary := strings.TrimSpace(test.text)
			if wantSummary == "" {
				wantSummary = test.text
			}
			if page.Items[0].Summary == nil || *page.Items[0].Summary != wantSummary {
				t.Fatal("list summary lost the copied text")
			}
			repeatedID, changed, duplicate, err := svc.CaptureDetailed(ctx, Payload{Text: test.text}, SourceApp{})
			if err != nil || !changed || !duplicate || repeatedID != id {
				t.Fatalf("repeat changed=%t duplicate=%t err=%v", changed, duplicate, err)
			}
			item, err = db.FindByID(ctx, id)
			if err != nil || item.UseCount != 2 {
				t.Fatalf("repeat did not reuse the original item, err=%v", err)
			}
		})
	}
}

func TestCaptureWhitespaceDistinguishesDifferentContent(t *testing.T) {
	svc, db, _ := testService(t, settings.Default().Clipboard)
	ctx := context.Background()
	ids := make(map[string]bool)
	for _, text := range []string{"code", " code", "code ", "\ncode", "code\t", "\n", "\t", " "} {
		id, changed, duplicate, err := svc.CaptureDetailed(ctx, Payload{Text: text}, SourceApp{})
		if err != nil || !changed || duplicate || ids[id] {
			t.Fatalf("distinct content reused another item: changed=%t duplicate=%t err=%v", changed, duplicate, err)
		}
		ids[id] = true
	}
	page, err := db.Page(ctx, database.Query{})
	if err != nil || page.Total != int64(len(ids)) {
		t.Fatalf("distinct item count=%d want=%d err=%v", page.Total, len(ids), err)
	}
}

func TestCaptureEmptyTextRemainsExcluded(t *testing.T) {
	svc, db, _ := testService(t, settings.Default().Clipboard)
	ctx := context.Background()
	id, changed, err := svc.Capture(ctx, Payload{}, SourceApp{})
	if err != nil || changed || id != "" {
		t.Fatalf("empty capture id=%q changed=%t err=%v", id, changed, err)
	}
	page, err := db.Page(ctx, database.Query{})
	if err != nil || page.Total != 0 {
		t.Fatalf("empty capture created history, err=%v", err)
	}
}

func TestCaptureRichTextPreservesWhitespaceFallback(t *testing.T) {
	for _, format := range []database.SubKind{database.SubHTML, database.SubRTF} {
		for _, mode := range []sourceapp.Mode{sourceapp.ModeAllowed, sourceapp.ModeCopyPlain} {
			for _, text := range []string{" \n\t ", " \n\tcode\t\r\n "} {
				t.Run(fmt.Sprintf("%s/copyPlain=%t/blank=%t", format, mode.Has(sourceapp.ModeCopyPlain), strings.TrimSpace(text) == ""), func(t *testing.T) {
					svc, db, _ := testService(t, settings.Default().Clipboard)
					ctx := context.Background()
					source := SourceApp{ID: "com.example.editor"}
					svc.SourceApps.Apply(sourceapp.Permission{AppID: source.ID, Mode: mode, Origin: sourceapp.OriginUser})
					payload := Payload{Text: text}
					if format == database.SubHTML {
						payload.HTML = "<pre>" + text + "</pre>"
					} else {
						payload.RTF = `{\rtf1\ansi \tab\par }`
					}
					id, changed, err := svc.Capture(ctx, payload, source)
					if err != nil || !changed {
						t.Fatalf("capture changed=%t err=%v", changed, err)
					}
					item, err := db.FindByID(ctx, id)
					if err != nil {
						t.Fatal(err)
					}
					if item.SearchText == nil || *item.SearchText != text {
						t.Fatal("rich text lost its original plain fallback")
					}
					for _, plain := range []bool{false, true} {
						write, err := svc.BuildWrite(item, plain)
						if err != nil || write.Text != text {
							t.Fatalf("write lost its original plain fallback, err=%v", err)
						}
						expectRich := !plain && mode == sourceapp.ModeAllowed
						if expectRich && (write.HTML != payload.HTML || write.RTF != payload.RTF) {
							t.Fatal("normal paste lost its rich representation")
						}
						if !expectRich && (write.HTML != "" || write.RTF != "") {
							t.Fatal("plain text rule retained a rich representation")
						}
					}
				})
			}
		}
	}
}

func TestCaptureWhitespaceCountsTowardsTextLimit(t *testing.T) {
	for _, test := range []struct {
		name string
		text string
		want bool
	}{
		{name: "whitespace at limit", text: " \n\t ", want: true},
		{name: "whitespace over limit", text: " \n\t  "},
		{name: "padded text at limit", text: " a\n ", want: true},
		{name: "padded text over limit", text: " a\n  "},
		{name: "unicode bytes at limit", text: "\u3000 ", want: true},
		{name: "unicode bytes over limit", text: "\u3000  "},
	} {
		t.Run(test.name, func(t *testing.T) {
			svc, _, _ := testService(t, settings.Default().Clipboard)
			svc.policy.maxTextBytes = 4
			_, changed, err := svc.Capture(context.Background(), Payload{Text: test.text}, SourceApp{})
			if err != nil || changed != test.want {
				t.Fatalf("capture changed=%t want=%t err=%v", changed, test.want, err)
			}
		})
	}
}
