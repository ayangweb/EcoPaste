//go:build windows

package windows

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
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

var htmlHeaderPattern = regexp.MustCompile(`(?i)(StartFragment|EndFragment|StartHTML|EndHTML):\s*(\d+)`)

// extractHTMLFragment reads the fragment offsets from a CF_HTML payload,
// falling back to the full document or raw text when offsets are unusable.
func extractHTMLFragment(raw []byte) string {
	var startFragment, endFragment, startHTML, endHTML int
	var hasStartFragment, hasEndFragment, hasStartHTML, hasEndHTML bool
	for _, match := range htmlHeaderPattern.FindAllSubmatch(raw, -1) {
		number, err := strconv.Atoi(string(match[2]))
		if err != nil {
			continue
		}
		switch {
		case bytes.EqualFold(match[1], []byte("StartFragment")):
			startFragment, hasStartFragment = number, true
		case bytes.EqualFold(match[1], []byte("EndFragment")):
			endFragment, hasEndFragment = number, true
		case bytes.EqualFold(match[1], []byte("StartHTML")):
			startHTML, hasStartHTML = number, true
		case bytes.EqualFold(match[1], []byte("EndHTML")):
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
