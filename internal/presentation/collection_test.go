package presentation

import "testing"

func TestAdjacentCollectionFollowsCapsuleOrder(t *testing.T) {
	groups := []GroupOption{{ID: "work"}, {ID: "home"}}
	for _, tc := range []struct {
		name         string
		groups       []GroupOption
		group        string
		favorite     bool
		direction    int
		wantGroup    string
		wantFavorite bool
	}{
		{"all to favorites", groups, "", false, 1, "", true},
		{"favorites to first group", groups, "", true, 1, "work", false},
		{"groups retain order", groups, "work", false, 1, "home", false},
		{"last wraps to all", groups, "home", false, 1, "", false},
		{"all wraps to last", groups, "", false, -1, "home", false},
		{"first group to favorites", groups, "work", false, -1, "", true},
		{"favorites to all", groups, "", true, -1, "", false},
		{"no groups forward", nil, "", false, 1, "", true},
		{"no groups backward", nil, "", false, -1, "", true},
		{"no groups wraps", nil, "", true, 1, "", false},
		{"deleted group starts from all", groups, "deleted", false, 1, "", true},
		{"zero step", groups, "work", false, 0, "work", false},
		{"multiple cycles", groups, "home", false, 9, "", false},
		{"multiple reverse cycles", groups, "work", false, -9, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			group, favorite := AdjacentCollection(tc.groups, tc.group, tc.favorite, tc.direction)
			if group != tc.wantGroup || favorite != tc.wantFavorite {
				t.Fatalf("selection = %q/%v, want %q/%v", group, favorite, tc.wantGroup, tc.wantFavorite)
			}
		})
	}
}
