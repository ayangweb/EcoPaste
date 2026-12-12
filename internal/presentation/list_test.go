package presentation

import (
	"slices"
	"testing"
)

func TestSettingsAppsEqual(t *testing.T) {
	a := []SettingsApp{{ID: "a", Name: "Alpha", Mode: "allowed"}}
	if !SettingsAppsEqual(a, slices.Clone(a)) {
		t.Error("identical lists compare different")
	}
	b := slices.Clone(a)
	b[0].Mode = "blockWake"
	if SettingsAppsEqual(a, b) {
		t.Error("mode change compared equal")
	}
	if SettingsAppsEqual(a, nil) {
		t.Error("different lengths compared equal")
	}
}

func TestSettingsAppsSameIdentity(t *testing.T) {
	a := []SettingsApp{{ID: "a", Name: "Alpha", IconPath: "/a.png", Mode: "allowed"}}
	b := slices.Clone(a)
	b[0].Mode = "blockCapture"
	if !SettingsAppsSameIdentity(a, b) {
		t.Error("mode change should keep identity")
	}
	b[0].Name = "Renamed"
	if SettingsAppsSameIdentity(a, b) {
		t.Error("name change should break identity")
	}
	if SettingsAppsSameIdentity(a, nil) {
		t.Error("different lengths compared same identity")
	}
}

func TestSettingsAppChangedRows(t *testing.T) {
	current := []SettingsApp{{ID: "a", Mode: "allowed"}, {ID: "b", Mode: "allowed"}, {ID: "c", Mode: "allowed"}}
	next := slices.Clone(current)
	next[1].Mode = "blockWake"
	next[2].Mode = "blockCapture"
	if got := SettingsAppChangedRows(current, next); !slices.Equal(got, []int{1, 2}) {
		t.Errorf("changed rows = %v, want [1 2]", got)
	}
}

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
