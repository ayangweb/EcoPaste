package database

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func BenchmarkPageTextItems(b *testing.B) {
	db, err := Open(filepath.Join(b.TempDir(), "clipboard.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	for i := range 80 {
		if _, _, err := db.Upsert(ctx, testItem(KindText, fmt.Sprintf("text %d", i), "summary")); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		page, err := db.Page(ctx, Query{Limit: 80})
		if err != nil || len(page.Items) != 80 {
			b.Fatalf("page length = %d, err = %v", len(page.Items), err)
		}
	}
}

func BenchmarkUpsertRepeatedRichText(b *testing.B) {
	db, err := Open(filepath.Join(b.TempDir(), "clipboard.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	item := testItem(KindText, strings.Repeat("<b>formatted</b>", 16*1024), "formatted")
	ctx := context.Background()
	if _, _, err := db.Upsert(ctx, item); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, deduplicated, err := db.Upsert(ctx, item); err != nil || !deduplicated {
			b.Fatalf("deduplicated = %v, err = %v", deduplicated, err)
		}
	}
}

func BenchmarkMetadataUpdateLargeText(b *testing.B) {
	for _, operation := range []string{"reuse", "favorite", "same-note"} {
		b.Run(operation, func(b *testing.B) {
			db, err := Open(filepath.Join(b.TempDir(), "clipboard.db"))
			if err != nil {
				b.Fatal(err)
			}
			defer db.Close()
			ctx := context.Background()
			text := strings.Repeat("searchable text ", 16*1024)
			summary, note := "searchable text", "reusable note"
			item := &Item{Kind: KindText, Content: text, SearchText: &text, Summary: &summary, Note: &note}
			id, _, err := db.Upsert(ctx, item)
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				switch operation {
				case "reuse":
					_, _, err = db.Upsert(ctx, item)
				case "favorite":
					_, err = db.ToggleFavorite(ctx, id)
				case "same-note":
					err = db.SetNote(ctx, id, &note)
				}
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
