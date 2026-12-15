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
