//go:build windows

package windows

import (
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
	values := map[string]int{}
	for _, match := range htmlHeaderPattern.FindAllSubmatch(raw, -1) {
		number, err := strconv.Atoi(string(match[2]))
		if err != nil {
			continue
		}
		values[strings.ToLower(string(match[1]))] = number
	}
	if start, okStart := values["startfragment"]; okStart {
		end, okEnd := values["endfragment"]
		if okEnd && 0 <= start && start <= end && end <= len(raw) {
			return string(raw[start:end])
		}
	}
	if start, okStart := values["starthtml"]; okStart {
		end, okEnd := values["endhtml"]
		if okEnd && 0 <= start && start <= end && end <= len(raw) {
			return string(raw[start:end])
		}
	}
	return strings.TrimRight(string(raw), "\x00")
}
