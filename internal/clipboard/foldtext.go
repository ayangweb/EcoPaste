package clipboard

import (
	"unicode"
	"unicode/utf8"
)

// foldByteEqual reports whether r matches one lowercase ASCII byte under
// Unicode simple case folding.
func foldByteEqual(r rune, target byte) bool {
	if target >= 'a' && target <= 'z' {
		if r == rune(target) || r == rune(target-'a'+'A') {
			return true
		}
	}
	if r < utf8.RuneSelf || target < 'a' || target > 'z' {
		return r == rune(target)
	}
	for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
		if f == rune(target) {
			return true
		}
	}
	return false
}

// foldPrefixEnd reports whether value starts with an ASCII prefix, matching
// letters case-insensitively the same way regexp's (?i) flag does, and returns
// the byte offset just past the matched prefix.
func foldPrefixEnd(value, prefix string) (int, bool) {
	offset := 0
	for i := 0; i < len(prefix); i++ {
		if offset >= len(value) {
			return 0, false
		}
		if c := value[offset]; c < utf8.RuneSelf {
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			if c != prefix[i] {
				return 0, false
			}
			offset++
			continue
		}
		r, size := utf8.DecodeRuneInString(value[offset:])
		if !foldByteEqual(r, prefix[i]) {
			return 0, false
		}
		offset += size
	}
	return offset, true
}

func foldPrefixAt(value, prefix string) bool {
	_, ok := foldPrefixEnd(value, prefix)
	return ok
}

// foldPrefixEndsAt reports whether value[:end] ends with an ASCII prefix,
// matching foldPrefixEnd's case folding, and returns the prefix start offset.
func foldPrefixEndsAt(value string, end int, prefix string) (int, bool) {
	for i := len(prefix) - 1; i >= 0; i-- {
		if end <= 0 {
			return 0, false
		}
		if c := value[end-1]; c < utf8.RuneSelf {
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			if c != prefix[i] {
				return 0, false
			}
			end--
			continue
		}
		r, size := utf8.DecodeLastRuneInString(value[:end])
		if !foldByteEqual(r, prefix[i]) {
			return 0, false
		}
		end -= size
	}
	return end, true
}

// foldedASCIILast returns the lowercase ASCII letter the last rune of
// value[:end] folds to, if any.
func foldedASCIILast(value string, end int) byte {
	if end <= 0 {
		return 0
	}
	if c := value[end-1]; c < utf8.RuneSelf {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		return c
	}
	r, _ := utf8.DecodeLastRuneInString(value[:end])
	return foldedASCIIFirst(r)
}

// foldedASCIIFirst returns the lowercase ASCII letter r folds to, if any.
func foldedASCIIFirst(r rune) byte {
	if r < utf8.RuneSelf {
		if r >= 'A' && r <= 'Z' {
			return byte(r + ('a' - 'A'))
		}
		return byte(r)
	}
	for target := byte('a'); target <= 'z'; target++ {
		if foldByteEqual(r, target) {
			return target
		}
	}
	return 0
}

// foldPrefixEndGroups indexes lowercase ASCII prefixes by their final byte so
// backward scans only compare prefixes that can end at the current rune.
type foldPrefixEndGroups [utf8.RuneSelf][]string

func newFoldPrefixEndGroups(prefixes ...string) *foldPrefixEndGroups {
	var groups foldPrefixEndGroups
	for _, prefix := range prefixes {
		if n := len(prefix); n > 0 && prefix[n-1] < utf8.RuneSelf {
			groups[prefix[n-1]] = append(groups[prefix[n-1]], prefix)
		}
	}
	return &groups
}

// endsWith reports whether value[:end] ends with one of the prefixes and
// returns the matched prefix start offset.
func (g *foldPrefixEndGroups) endsWith(value string, end int) (int, bool) {
	if g == nil || end <= 0 {
		return 0, false
	}
	for _, prefix := range g[foldedASCIILast(value, end)] {
		if start, ok := foldPrefixEndsAt(value, end, prefix); ok {
			return start, true
		}
	}
	return 0, false
}

// foldPrefixDelimiterGroups indexes lowercase ASCII prefixes that end with a
// one-byte delimiter by the letter preceding that delimiter. A scan over
// delimiter positions can then reject most prefixes from one character.
type foldPrefixDelimiterGroups [utf8.RuneSelf][]string

func newFoldPrefixDelimiterGroups(prefixes ...string) *foldPrefixDelimiterGroups {
	var groups foldPrefixDelimiterGroups
	for _, prefix := range prefixes {
		if len(prefix) < 2 {
			continue
		}
		key := prefix[len(prefix)-2]
		groups[key] = append(groups[key], prefix)
	}
	return &groups
}

// endsWith reports whether value[:end] ends with a prefix whose delimiter is
// value[end-1], matching letters case-insensitively.
func (g *foldPrefixDelimiterGroups) endsWith(value string, end int) bool {
	if g == nil || end < 2 {
		return false
	}
	delimiter := value[end-1]
	for _, prefix := range g[foldedASCIILast(value, end-1)] {
		if delimiter == prefix[len(prefix)-1] {
			if _, ok := foldPrefixEndsAt(value, end, prefix); ok {
				return true
			}
		}
	}
	return false
}
