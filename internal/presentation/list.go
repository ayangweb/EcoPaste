package presentation

// RowsExtend reports whether previous is a prefix of rows by row identity,
// which is how a paginated list appends its next page without rebuilding the
// rows already on screen.
func RowsExtend(previous, rows []HistoryRow) bool {
	if len(rows) < len(previous) {
		return false
	}
	for index := range previous {
		if previous[index].ID != rows[index].ID {
			return false
		}
	}
	return true
}
