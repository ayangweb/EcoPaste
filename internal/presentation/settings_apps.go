package presentation

// SettingsAppsEqual reports whether two source-app lists are identical,
// including each row's mode.
func SettingsAppsEqual(a, b []SettingsApp) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// SettingsAppsSameIdentity reports whether two source-app lists describe the
// same rows in the same order, ignoring their mode.
func SettingsAppsSameIdentity(a, b []SettingsApp) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].Name != b[i].Name || a[i].IconPath != b[i].IconPath {
			return false
		}
	}
	return true
}

// SettingsAppChangedRows returns the rows whose mode differs.
func SettingsAppChangedRows(current, next []SettingsApp) []int {
	rows := make([]int, 0, len(current))
	for i := 0; i < len(current) && i < len(next); i++ {
		if current[i].Mode != next[i].Mode {
			rows = append(rows, i)
		}
	}
	return rows
}
