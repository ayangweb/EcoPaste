package presentation

import (
	"strconv"
	"strings"
)

// IsWhitespaceOnly distinguishes copied whitespace from an empty clipboard.
func IsWhitespaceOnly(text string) bool {
	return text != "" && strings.TrimSpace(text) == ""
}

// VisibleWhitespace gives whitespace-only summaries readable labels without
// changing the content used for copying or pasting.
func VisibleWhitespace(text string) string {
	if !IsWhitespaceOnly(text) {
		return text
	}
	var label strings.Builder
	for _, character := range text {
		switch character {
		case ' ':
			label.WriteRune('␠')
		case '\t':
			label.WriteRune('␉')
		case '\n':
			label.WriteRune('␊')
		case '\r':
			label.WriteRune('␍')
		case '\v':
			label.WriteRune('␋')
		case '\f':
			label.WriteRune('␌')
		default:
			quoted := strconv.QuoteRune(character)
			label.WriteString(quoted[1 : len(quoted)-1])
		}
	}
	return label.String()
}
