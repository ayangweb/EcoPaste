package settings

import "testing"

func TestSortRefreshesOnReuse(t *testing.T) {
	for _, tc := range []struct {
		sort Sort
		want bool
	}{
		{SortUpdatedAt, true},
		{SortUseCount, true},
		{SortCreatedAt, false},
	} {
		if got := tc.sort.RefreshesOnReuse(); got != tc.want {
			t.Errorf("%q.RefreshesOnReuse() = %t, want %t", tc.sort, got, tc.want)
		}
	}
}
