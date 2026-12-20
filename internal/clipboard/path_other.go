//go:build !windows

package clipboard

// isExistingQuotedPathPlatform leaves Explorer's quoted copied paths to
// Windows; other platforms copy bare paths.
func isExistingQuotedPathPlatform(string) bool {
	return false
}
