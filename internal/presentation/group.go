package presentation

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/ayangweb/EcoPaste/internal/i18n"
)

// GroupNameMaxChars is the longest group name accepted from the panel.
const GroupNameMaxChars = 32

// GroupDotPaletteSize is the number of rotating colors used for group dots.
// macOS and the shared desktop UI keep their system-color tables in this order.
const GroupDotPaletteSize = 7

// GroupDotPaletteIndex returns the palette slot for a group at its position in
// the creation-ordered group list, cycling once every group has a color.
func GroupDotPaletteIndex(position int) int {
	if position < 0 {
		return 0
	}
	return position % GroupDotPaletteSize
}

// NormalizeGroupName trims a user-supplied group name and validates its length.
func NormalizeGroupName(value string) (string, error) {
	name := strings.TrimSpace(value)
	if name == "" {
		return "", i18n.Error(i18n.ErrorGroupNameEmpty)
	}
	if utf8.RuneCountInString(name) > GroupNameMaxChars {
		return "", fmt.Errorf(i18n.T(i18n.ErrorGroupNameLong), GroupNameMaxChars)
	}
	return name, nil
}
