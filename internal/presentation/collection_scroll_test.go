package presentation

import "testing"

func TestCollectionRevealSpan(t *testing.T) {
	items := []CollectionSpan{{0, 60}, {68, 140}, {148, 220}, {228, 370}, {378, 440}, {448, 510}}
	for _, tc := range []struct {
		name     string
		selected int
		viewport float64
		want     CollectionSpan
	}{
		{"one neighbor on each side", 1, 400, CollectionSpan{0, 220}},
		{"exact fit", 1, 220, CollectionSpan{0, 220}},
		{"partial neighbors", 1, 200, CollectionSpan{4, 204}},
		{"long next collection", 2, 120, CollectionSpan{124, 244}},
		{"oversized selected collection", 3, 100, CollectionSpan{228, 370}},
		{"exact selected width", 3, 142, CollectionSpan{228, 370}},
		{"first collection has no leading space", 0, 400, CollectionSpan{0, 140}},
		{"first collection uses remaining width on right", 0, 100, CollectionSpan{0, 100}},
		{"last collection has no trailing space", 5, 400, CollectionSpan{378, 510}},
		{"last collection uses remaining width on left", 5, 100, CollectionSpan{410, 510}},
		{"short right neighbor leaves more width on left", 4, 220, CollectionSpan{290, 510}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := CollectionRevealSpan(items, tc.selected, tc.viewport)
			if !ok || got != tc.want {
				t.Fatalf("reveal = %+v, %v; want %+v", got, ok, tc.want)
			}
			// Mirroring the rail must preserve the same rule when navigating
			// toward earlier collections, including unequal label widths.
			mirrored := make([]CollectionSpan, len(items))
			for i, item := range items {
				mirrored[len(items)-1-i] = CollectionSpan{-item.End, -item.Start}
			}
			got, ok = CollectionRevealSpan(mirrored, len(items)-1-tc.selected, tc.viewport)
			want := CollectionSpan{-tc.want.End, -tc.want.Start}
			if !ok || got != want {
				t.Fatalf("mirrored reveal = %+v, %v; want %+v", got, ok, want)
			}
		})
	}
	for _, tc := range []struct {
		items    []CollectionSpan
		selected int
		viewport float64
	}{{nil, 0, 400}, {items, -1, 400}, {items, len(items), 400}, {items, 1, 0}} {
		if span, ok := CollectionRevealSpan(tc.items, tc.selected, tc.viewport); ok {
			t.Fatalf("unavailable layout returned %+v", span)
		}
	}
}
