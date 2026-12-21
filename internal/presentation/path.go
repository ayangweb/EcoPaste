package presentation

import "strings"

// PathValue trims surrounding whitespace and one matching pair of double
// quotes, as produced by Explorer's "Copy as path".
func PathValue(text string) string {
	value := strings.TrimSpace(text)
	if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
		return strings.TrimSpace(value[1 : len(value)-1])
	}
	return value
}
