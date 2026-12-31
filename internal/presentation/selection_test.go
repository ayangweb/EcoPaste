package presentation

import "testing"

func TestSelectionIndex(t *testing.T) {
	rows := []HistoryRow{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	cases := []struct {
		name          string
		currentID     string
		previousIndex int
		selectFirst   bool
		want          int
	}{
		{name: "empty list", currentID: "a", previousIndex: 0, want: -1},
		{name: "keeps current row", currentID: "b", previousIndex: 1, want: 1},
		{name: "replacement takes old position", currentID: "gone", previousIndex: 2, want: 2},
		{name: "deleting last row selects new last", currentID: "gone", previousIndex: 9, want: 2},
		{name: "nothing selected selects first", currentID: "", previousIndex: -1, want: 0},
		{name: "forced first ignores current", currentID: "c", previousIndex: 2, selectFirst: true, want: 0},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			list := rows
			if test.name == "empty list" {
				list = nil
			}
			if got := SelectionIndex(list, test.currentID, test.previousIndex, test.selectFirst); got != test.want {
				t.Fatalf("SelectionIndex = %d, want %d", got, test.want)
			}
		})
	}
}

func TestNextRowIndex(t *testing.T) {
	cases := []struct {
		current, delta, count int
		want                  int
	}{
		{current: 0, delta: 1, count: 3, want: 1},
		{current: 2, delta: 1, count: 3, want: 2},
		{current: 0, delta: -1, count: 3, want: 0},
		{current: -1, delta: 1, count: 3, want: 0},
		{current: 0, delta: 1, count: 0, want: -1},
		{current: 0, delta: 10, count: 3, want: 2},
	}
	for _, test := range cases {
		if got := NextRowIndex(test.current, test.delta, test.count); got != test.want {
			t.Errorf("NextRowIndex(%d, %d, %d) = %d, want %d",
				test.current, test.delta, test.count, got, test.want)
		}
	}
}

func TestMultiSelectionRetainRenumbersClickOrder(t *testing.T) {
	rows := []HistoryRow{
		{ID: "a", Kind: "text"}, {ID: "b", Kind: "text"}, {ID: "c", Kind: "text"},
	}
	var selection MultiSelection
	selection.Click(rows, "a", 0, false, false)
	selection.Click(rows, "a", 2, false, false)
	selection.Click(rows, "a", 1, false, false)
	if !selection.Retain(map[string]struct{}{"a": {}, "c": {}}) {
		t.Fatal("removing a checked row did not change the selection")
	}
	if selection.Position("a") != 1 || selection.Position("b") != 0 || selection.Position("c") != 2 || selection.Len() != 2 {
		t.Fatalf("positions after prune = %d, %d, %d", selection.Position("a"), selection.Position("b"), selection.Position("c"))
	}
	if selection.Retain(map[string]struct{}{"a": {}, "b": {}, "c": {}}) {
		t.Fatal("retaining every row reported a change")
	}
	// The anchor followed the click order: after clicking b it pointed at b.
	selection.Click(rows, "a", 2, false, false)
	if selection.Position("c") != 0 || selection.Position("a") != 1 {
		t.Fatalf("toggling after prune kept positions a=%d c=%d", selection.Position("a"), selection.Position("c"))
	}
}

func TestMultiSelectionRequestReverseKeepsClickOrder(t *testing.T) {
	var selection MultiSelection
	rows := []HistoryRow{
		{ID: "a", Kind: "text", CanDelete: true},
		{ID: "b", Kind: "text", CanDelete: false},
		{ID: "c", Kind: "text", CanDelete: true},
	}
	selection.Click(rows, "a", 2, false, false)
	selection.Click(rows, "a", 0, false, false)
	selection.Click(rows, "a", 1, false, false)
	normal := selection.Request(BatchPaste, "")
	reverse := selection.RequestReverse(BatchPaste, "")
	const want = "c,a,b"
	if got := joinIDs(normal.IDs); got != want || normal.Reverse || joinIDs(normal.TransferIDs()) != want {
		t.Fatalf("normal request ids=%s transfer=%s reverse=%v", got, joinIDs(normal.TransferIDs()), normal.Reverse)
	}
	if got := joinIDs(reverse.IDs); got != want || !reverse.Reverse || joinIDs(reverse.TransferIDs()) != "b,a,c" {
		t.Fatalf("reverse request ids=%s transfer=%s reverse=%v", got, joinIDs(reverse.TransferIDs()), reverse.Reverse)
	}
	if got := joinIDs(reverse.IDs); got != want {
		t.Fatalf("transfer order mutated frozen ids = %s", got)
	}
	if selection.Position("c") != 1 || selection.Position("a") != 2 || selection.Position("b") != 3 {
		t.Fatal("reverse request changed visible click order")
	}
	deleted := selection.RequestReverse(BatchDelete, "")
	if deleted.Protected != 1 || joinIDs(deleted.IDs) != "c,a" {
		t.Fatalf("reverse delete = %+v", deleted)
	}
}

func joinIDs(ids []string) string {
	out := ""
	for i, id := range ids {
		if i > 0 {
			out += ","
		}
		out += id
	}
	return out
}

func TestMultiSelectionOptionsAndBadgeSizing(t *testing.T) {
	var selection MultiSelection
	empty := selection.Options()
	if empty.Text || empty.Files || empty.Deletable != 0 || empty.GroupID != "" {
		t.Fatalf("empty selection options = %+v", empty)
	}
	selection.Start("")
	rows := []HistoryRow{
		{ID: "a", Kind: "text", GroupID: "g", CanDelete: true},
		{ID: "b", Kind: "image", GroupID: "h"},
	}
	selection.Click(rows, "a", 0, false, false)
	one := selection.Options()
	if !one.Text || one.Files || one.Deletable != 1 || one.GroupID != "g" {
		t.Fatalf("single text options = %+v", one)
	}
	selection.Click(rows, "a", 1, false, true)
	mixed := selection.Options()
	if mixed.Text || mixed.Files || mixed.GroupID != "\x00" {
		t.Fatalf("mixed options = %+v", mixed)
	}
	if SelectionBadgeFontSize(9) != 11.5 || SelectionBadgeFontSize(100) != 9 ||
		SelectionBadgeFontSize(1000) != 7.5 || SelectionBadgeFontSize(10000) != 6.5 {
		t.Fatal("badge font size does not shrink for larger click-order numbers")
	}
}
