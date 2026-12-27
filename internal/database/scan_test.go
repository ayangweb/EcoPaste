package database

import (
	"context"
	"reflect"
	"testing"
	"time"
)

func TestFindByIDAndPageNullableFields(t *testing.T) {
	for _, populated := range []bool{false, true} {
		name := "null"
		if populated {
			name = "populated"
		}
		t.Run(name, func(t *testing.T) {
			db := openTestDB(t)
			item := insertScanFixture(t, db, name, populated)
			found, err := db.FindByID(context.Background(), item.ID)
			if err != nil {
				t.Fatal(err)
			}
			assertScannedItem(t, "FindByID", found, item)

			page, err := db.Page(context.Background(), Query{})
			if err != nil {
				t.Fatal(err)
			}
			if len(page.Items) != 1 {
				t.Fatalf("Page returned %d items, want 1", len(page.Items))
			}
			assertScannedItem(t, "Page", &page.Items[0], scanPageItem(item))
		})
	}
}

func TestScannedItemsKeepIndependentNullableValues(t *testing.T) {
	db := openTestDB(t)
	first := insertScanFixture(t, db, "first", true)
	second := insertScanFixture(t, db, "second", true)
	ctx := context.Background()
	firstFound, err := db.FindByID(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	secondFound, err := db.FindByID(ctx, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertScannedItem(t, "first FindByID after another scan", firstFound, first)
	assertScannedItem(t, "second FindByID", secondFound, second)
	assertIndependentScanPointers(t, firstFound, secondFound)

	page, err := db.Page(ctx, Query{})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 {
		t.Fatalf("Page returned %d items, want 2", len(page.Items))
	}
	expected := map[string]Item{first.ID: scanPageItem(first), second.ID: scanPageItem(second)}
	for index := range page.Items {
		item := &page.Items[index]
		want, ok := expected[item.ID]
		if !ok {
			t.Fatal("Page returned an unexpected item")
		}
		assertScannedItem(t, "Page row after scanning subsequent rows", item, want)
	}
	assertIndependentScanPointers(t, &page.Items[0], &page.Items[1])
	assertScannedItem(t, "first FindByID after Page", firstFound, first)
	assertScannedItem(t, "second FindByID after Page", secondFound, second)
}

func insertScanFixture(t testing.TB, db *DB, name string, populated bool) Item {
	t.Helper()
	item := Item{ID: "scan-" + name, Kind: KindText, Content: "synthetic content " + name}
	if populated {
		group, err := db.CreateGroup(context.Background(), "scan group "+name)
		if err != nil {
			t.Fatal(err)
		}
		appID, icon := "com.example.scan."+name, "scan-"+name+".png"
		if err := db.EnsureApp(context.Background(), appID, "scan app "+name, &icon); err != nil {
			t.Fatal(err)
		}
		subKind := SubHTML
		search, summary, fileTypes, note := "search "+name, "summary "+name, "f", "note "+name
		size, width, height := int64(10), int64(20), int64(30)
		item.SubKind, item.GroupID, item.SourceAppID = &subKind, &group.ID, &appID
		item.SearchText, item.Summary, item.FileTypes, item.Note = &search, &summary, &fileTypes, &note
		item.Size, item.Width, item.Height = &size, &width, &height
		item.IsFavorite, item.IsPinned, item.IsSensitive = true, true, true
		item.Shortcut = "Alt+" + name
		item.UseCount = 7
	}
	item.CreatedAt = time.Date(2026, time.November, 30, 0, 0, 0, 0, time.UTC)
	item.UpdatedAt = item.CreatedAt.Add(time.Minute)
	if _, _, err := db.Upsert(context.Background(), &item); err != nil {
		t.Fatal(err)
	}
	return item
}

func scanPageItem(item Item) Item {
	item.Content, item.SearchText = "", nil
	if item.SourceAppID != nil {
		name := "scan app " + item.ID[len("scan-"):]
		icon := item.ID + ".png"
		item.SourceAppName, item.SourceAppIcon = &name, &icon
	}
	return item
}

func assertScannedItem(t *testing.T, label string, got *Item, want Item) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s returned nil", label)
	}
	actual, expected := reflect.ValueOf(*got), reflect.ValueOf(want)
	for index := range actual.NumField() {
		if !reflect.DeepEqual(actual.Field(index).Interface(), expected.Field(index).Interface()) {
			t.Errorf("%s: field %s did not match", label, actual.Type().Field(index).Name)
		}
	}
}

func assertIndependentScanPointers(t *testing.T, first, second *Item) {
	t.Helper()
	left, right := reflect.ValueOf(*first), reflect.ValueOf(*second)
	for index := range left.NumField() {
		firstField, secondField := left.Field(index), right.Field(index)
		if firstField.Kind() == reflect.Pointer && !firstField.IsNil() && !secondField.IsNil() &&
			firstField.Pointer() == secondField.Pointer() {
			t.Errorf("field %s shares storage between scanned rows", left.Type().Field(index).Name)
		}
	}
}

var scanItemBenchmarkResult *Item

func BenchmarkScanItemRow(b *testing.B) {
	for _, populated := range []bool{false, true} {
		name := "null"
		if populated {
			name = "populated"
		}
		b.Run(name, func(b *testing.B) {
			db := openBenchmarkDB(b, "scan")
			item := insertScanFixture(b, db, name, populated)
			statement, err := db.sql.PrepareContext(context.Background(), "SELECT "+itemColumns+
				", 'scan app', 'scan-icon.png' FROM clipboard_items WHERE id = ?")
			if err != nil {
				b.Fatal(err)
			}
			defer statement.Close()
			b.ReportAllocs()
			for b.Loop() {
				scanItemBenchmarkResult, err = scanListItem(statement.QueryRowContext(context.Background(), item.ID))
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
