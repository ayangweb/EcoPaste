//go:build windows

package windows

import (
	"fmt"
	"strings"
)

const (
	htmlPrefix = "Version:0.9\r\nStartHTML:%010d\r\nEndHTML:%010d\r\nStartFragment:%010d\r\nEndFragment:%010d\r\n"
	htmlOpen   = "<html><body><!--StartFragment-->"
	htmlClose  = "<!--EndFragment--></body></html>"
	// Each %010d field replaces five format characters with ten digits.
	htmlHeaderLen = len(htmlPrefix) + 4*(10-5)
)

// wrapHTML encodes fragment in the CF_HTML byte-offset header Windows apps expect.
func wrapHTML(fragment string) string {
	startHTML := htmlHeaderLen
	startFragment := startHTML + len(htmlOpen)
	endFragment := startFragment + len(fragment)
	endHTML := endFragment + len(htmlClose)
	buf := make([]byte, 0, endHTML)
	buf = fmt.Appendf(buf, htmlPrefix, startHTML, endHTML, startFragment, endFragment)
	buf = append(buf, htmlOpen...)
	buf = append(buf, fragment...)
	buf = append(buf, htmlClose...)
	return string(buf)
}

const (
	htmlFieldNone = iota
	htmlFieldStartFragment
	htmlFieldEndFragment
	htmlFieldStartHTML
	htmlFieldEndHTML
)

func htmlHeaderFieldAt(raw []byte) (int, int) {
	if len(raw) == 0 {
		return htmlFieldNone, 0
	}
	switch raw[0] {
	case 's', 'S':
		if len(raw) >= len("StartFragment") && equalFoldASCII(raw[:len("StartFragment")], "startfragment") {
			return htmlFieldStartFragment, len("StartFragment")
		}
		if len(raw) >= len("StartHTML") && equalFoldASCII(raw[:len("StartHTML")], "starthtml") {
			return htmlFieldStartHTML, len("StartHTML")
		}
	case 'e', 'E':
		if len(raw) >= len("EndFragment") && equalFoldASCII(raw[:len("EndFragment")], "endfragment") {
			return htmlFieldEndFragment, len("EndFragment")
		}
		if len(raw) >= len("EndHTML") && equalFoldASCII(raw[:len("EndHTML")], "endhtml") {
			return htmlFieldEndHTML, len("EndHTML")
		}
	}
	return htmlFieldNone, 0
}

func equalFoldASCII(raw []byte, lower string) bool {
	for i := 0; i < len(lower); i++ {
		c := raw[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != lower[i] {
			return false
		}
	}
	return true
}

func isHTMLHeaderSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\f' || c == '\r'
}

// extractHTMLFragment reads the fragment offsets from a CF_HTML payload,
// falling back to the full document or raw text when offsets are unusable.
func extractHTMLFragment(raw []byte) string {
	var startFragment, endFragment, startHTML, endHTML int
	var hasStartFragment, hasEndFragment, hasStartHTML, hasEndHTML bool
	maxInt := int(^uint(0) >> 1)
	for i := 0; i < len(raw); i++ {
		field, nameLen := htmlHeaderFieldAt(raw[i:])
		if field == htmlFieldNone {
			continue
		}
		j := i + nameLen
		if j >= len(raw) || raw[j] != ':' {
			continue
		}
		j++
		for j < len(raw) && isHTMLHeaderSpace(raw[j]) {
			j++
		}
		start := j
		number := 0
		overflow := false
		for ; j < len(raw) && raw[j] >= '0' && raw[j] <= '9'; j++ {
			digit := int(raw[j] - '0')
			if overflow || number > (maxInt-digit)/10 {
				overflow = true
				continue
			}
			number = number*10 + digit
		}
		if j == start {
			continue
		}
		i = j - 1
		if overflow {
			continue
		}
		switch field {
		case htmlFieldStartFragment:
			startFragment, hasStartFragment = number, true
		case htmlFieldEndFragment:
			endFragment, hasEndFragment = number, true
		case htmlFieldStartHTML:
			startHTML, hasStartHTML = number, true
		case htmlFieldEndHTML:
			endHTML, hasEndHTML = number, true
		}
	}
	if hasStartFragment && hasEndFragment && 0 <= startFragment && startFragment <= endFragment && endFragment <= len(raw) {
		return string(raw[startFragment:endFragment])
	}
	if hasStartHTML && hasEndHTML && 0 <= startHTML && startHTML <= endHTML && endHTML <= len(raw) {
		return string(raw[startHTML:endHTML])
	}
	return strings.TrimRight(string(raw), "\x00")
}
