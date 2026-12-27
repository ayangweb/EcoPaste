//go:build darwin

package macos

import "github.com/ebitengine/purego/objc"

// firstVisibleRow returns the first row intersecting the viewport. Quick-paste
// digits are numbered from here, so they follow the scroll position.
func firstVisibleRow(table objc.ID) int {
	if table == 0 {
		return 0
	}
	visible := send[CGRect](table, sel("visibleRect"))
	if visible.Size.Height <= 0 {
		return 0
	}
	rows := send[NSRange](table, sel("rowsInRect:"), visible)
	if rows.Length == 0 {
		return 0
	}
	return int(rows.Location)
}
