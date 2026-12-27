package presentation

import (
	"strconv"
	"unicode/utf8"
)

// NoteMaxChars is the longest history note preserved by the panel.
const NoteMaxChars = 256

var byteUnits = [...]string{"KB", "MB", "GB", "TB"}

// TruncateRunes limits text to at most limit Unicode code points. Valid UTF-8
// prefixes are returned in place without allocating a rune slice.
func TruncateRunes(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	count := 0
	invalid := false
	for offset, character := range text {
		if count == limit {
			if !invalid || utf8.ValidString(text[:offset]) {
				return text[:offset]
			}
			// Preserve replacement-rune semantics for malformed input.
			return string([]rune(text)[:limit])
		}
		if character == utf8.RuneError {
			invalid = true
		}
		count++
	}
	return text
}

// FormatBytes formats a byte count with binary units as file metadata shows it.
func FormatBytes(size int64) string {
	if size < 1024 {
		return strconv.FormatInt(size, 10) + " B"
	}
	value := float64(size)
	for _, unit := range byteUnits {
		value /= 1024
		if value < 1024 {
			return strconv.FormatFloat(value, 'f', 1, 64) + " " + unit
		}
	}
	return strconv.FormatFloat(value/1024, 'f', 1, 64) + " PB"
}
