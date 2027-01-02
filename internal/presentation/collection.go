package presentation

// AdjacentCollection follows the capsule order: all, favorites, then custom
// groups. Wrapping keeps every collection reachable with either arrow. A
// deleted or unavailable group starts from all rather than retaining a stale ID.
func AdjacentCollection(groups []GroupOption, groupID string, favorite bool, direction int) (string, bool) {
	index := 0
	if groupID == "" && favorite {
		index = 1
	}
	for i, group := range groups {
		if groupID != "" && group.ID == groupID {
			index = i + 2
			break
		}
	}
	count := len(groups) + 2
	index = (index + direction%count + count) % count
	if index < 2 {
		return "", index == 1
	}
	return groups[index-2].ID, false
}
