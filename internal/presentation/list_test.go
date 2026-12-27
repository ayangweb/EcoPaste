package presentation

import "testing"

func TestRowsExtend(t *testing.T) {
	previous := []HistoryRow{{ID: "a"}, {ID: "b"}}
	if !RowsExtend(previous, []HistoryRow{{ID: "a"}, {ID: "b"}, {ID: "c"}}) {
		t.Error("appended page was not recognized")
	}
	if RowsExtend(previous, []HistoryRow{{ID: "a"}, {ID: "x"}, {ID: "c"}}) {
		t.Error("changed prefix was treated as an extension")
	}
	if RowsExtend(previous, []HistoryRow{{ID: "a"}}) {
		t.Error("short list was treated as an extension")
	}
	if !RowsExtend(nil, previous) {
		t.Error("first page should extend an empty list")
	}
}
