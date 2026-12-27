package desktopui

import (
	"reflect"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func TestHistoryRowCellEqualTracksEveryField(t *testing.T) {
	base := historyRowCell{
		valid: true,
		row: presentation.HistoryRow{
			ID:             "row",
			GroupID:        "group",
			Kind:           "files",
			SubKind:        "path",
			Title:          "title",
			Preview:        "preview",
			Detail:         "detail",
			SourceIconPath: "icon",
			ImagePath:      "image",
			ImageWidth:     64,
			ImageHeight:    32,
			Files:          []presentation.HistoryFile{{Name: "file"}},
			Note:           "note",
			Favorite:       true,
			Pinned:         true,
			CanDelete:      true,
			DeleteConfirm:  true,
		},
	}
	if !historyRowCellEqual(base, base) {
		t.Fatal("identical row cells should compare equal")
	}
	if !historyRowCellEqual(historyRowCell{}, historyRowCell{}) {
		t.Fatal("identical invalid row cells should compare equal")
	}
	if historyRowCellEqual(base, historyRowCell{}) {
		t.Fatal("valid and invalid row cells should differ")
	}
	value := reflect.ValueOf(&base.row).Elem()
	for i := 0; i < value.NumField(); i++ {
		field := value.Field(i)
		changed := base
		target := reflect.ValueOf(&changed.row).Elem().Field(i)
		switch field.Kind() {
		case reflect.String:
			target.SetString(field.String() + " changed")
		case reflect.Int:
			target.SetInt(field.Int() + 1)
		case reflect.Bool:
			target.SetBool(!field.Bool())
		case reflect.Slice:
			files := append([]presentation.HistoryFile(nil), base.row.Files...)
			files[0].Name = "changed"
			target.Set(reflect.ValueOf(files))
		default:
			t.Fatalf("unhandled HistoryRow field %s kind %s", value.Type().Field(i).Name, field.Kind())
		}
		if historyRowCellEqual(base, changed) {
			t.Fatalf("field %s change should rebuild the row", value.Type().Field(i).Name)
		}
	}
}
