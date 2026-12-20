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

// foldPrefixGroups stores prefixes indexed by their lowercase ASCII first
// byte so scanning text only compares prefixes sharing the current first rune.
type foldPrefixGroups [utf8.RuneSelf][]string

func newFoldPrefixGroups(prefixes ...string) *foldPrefixGroups {
	var groups foldPrefixGroups
	for _, prefix := range prefixes {
		if prefix != "" {
			groups[prefix[0]] = append(groups[prefix[0]], prefix)
		}
	}
	return &groups
}

// containsFoldPrefix checks whether value contains any prefix from groups.
func containsFoldPrefix(value string, groups *foldPrefixGroups) bool {
	if groups == nil {
		return false
	}
	for offset := 0; offset < len(value); {
		c := value[offset]
		if c < utf8.RuneSelf {
			first := c
			if first >= 'A' && first <= 'Z' {
				first += 'a' - 'A'
			}
			for _, prefix := range groups[first] {
				if foldPrefixAt(value[offset:], prefix) {
					return true
				}
			}
			offset++
			continue
		}
		r, size := utf8.DecodeRuneInString(value[offset:])
		for _, prefix := range groups[foldedASCIIFirst(r)] {
			if foldPrefixAt(value[offset:], prefix) {
				return true
			}
		}
		offset += size
	}
	return false
}
