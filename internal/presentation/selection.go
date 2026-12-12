package presentation

// SelectionIndex chooses the row to select once a list is replaced. rows is
// the new list, currentID the id selected before the change and previousIndex
// its old position (-1 when nothing was selected). selectFirst forces the top
// row for a new category, group or search. The list always keeps one row
// selected when it is not empty.
func SelectionIndex(rows []HistoryRow, currentID string, previousIndex int, selectFirst bool) int {
	if len(rows) == 0 {
		return -1
	}
	if selectFirst {
		return 0
	}
	for index, row := range rows {
		if row.ID == currentID {
			return index
		}
	}
	if previousIndex < 0 {
		return 0
	}
	if previousIndex >= len(rows) {
		return len(rows) - 1
	}
	return previousIndex
}

// NextRowIndex returns the row reached by moving delta rows from current,
// clamped to the list bounds. With nothing selected it activates the first
// row.
func NextRowIndex(current, delta, count int) int {
	if count <= 0 {
		return -1
	}
	if current < 0 {
		return 0
	}
	next := current + delta
	if next < 0 {
		return 0
	}
	if next >= count {
		return count - 1
	}
	return next
}
