package desktopui

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
)

// highlightPalette mirrors macOS historyRowHighlightColors: an opaque cream
// marker in light appearance and a warm gold in dark appearance, both paired
// with near-black ink. Being opaque keeps the marker readable on the
// accent-colored selected card instead of blending into it.
const (
	highlightBackgroundLight = 0xFFF1A8
	highlightBackgroundDark  = 0xCCAD47
	highlightForeground      = 0x1F1A05
	highlightCornerRadius    = 2
)

// highlightTokens splits a search query into the terms to highlight. The
// backend matches every whitespace token independently, so the visible text
// is highlighted the same way.
func highlightTokens(query string) []string {
	fields := strings.Fields(query)
	if len(fields) == 0 {
		return nil
	}
	if len(fields) == 1 {
		return fields
	}
	seen := make(map[string]struct{}, len(fields))
	tokens := make([]string, 0, len(fields))
	for _, field := range fields {
		key := strings.ToLower(field)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		tokens = append(tokens, field)
	}
	return tokens
}

type highlightToken struct {
	runes  []rune
	ascii  []byte
	prefix []int
}

// highlightMatcher holds query tokens in the form every text node needs, so
// row rendering reuses normalized runes and KMP tables instead of rebuilding
// them for each title, preview and file name.
type highlightMatcher struct {
	tokens    []highlightToken
	keys      []string
	asciiOnly bool
}

func newHighlightMatcher(tokens []string) *highlightMatcher {
	if len(tokens) == 0 {
		return nil
	}
	matcher := &highlightMatcher{asciiOnly: true}
	for _, token := range tokens {
		runes := []rune(token)
		if len(runes) == 0 {
			continue
		}
		for i, character := range runes {
			runes[i] = unicode.ToLower(character)
		}
		entry := highlightToken{
			runes:  runes,
			prefix: highlightPrefix(runes),
		}
		if matcher.asciiOnly {
			entry.ascii = make([]byte, len(runes))
			for i, character := range runes {
				if character >= utf8.RuneSelf {
					matcher.asciiOnly = false
					entry.ascii = nil
					break
				}
				entry.ascii[i] = byte(character)
			}
		}
		matcher.tokens = append(matcher.tokens, entry)
		matcher.keys = append(matcher.keys, string(runes))
	}
	if len(matcher.tokens) == 0 {
		return nil
	}
	return matcher
}

func compileHighlightQuery(query string) *highlightMatcher {
	return newHighlightMatcher(highlightTokens(query))
}

func equalHighlightMatchers(first, second *highlightMatcher) bool {
	if first == nil || second == nil {
		return first == second
	}
	return slices.Equal(first.keys, second.keys)
}

func highlightPrefix(needle []rune) []int {
	prefix := make([]int, len(needle))
	for i, length := 1, 0; i < len(needle); i++ {
		for length > 0 && needle[i] != needle[length] {
			length = prefix[length-1]
		}
		if needle[i] == needle[length] {
			length++
		}
		prefix[i] = length
	}
	return prefix
}

// highlightRanges returns the rune ranges of text that match any token,
// merging overlapping matches so adjacent highlights read as one run.
func highlightRanges(text string, tokens []string) [][2]int {
	if text == "" || len(tokens) == 0 {
		return nil
	}
	return newHighlightMatcher(tokens).rangesInRunes([]rune(text))
}

func (m *highlightMatcher) rangesInRunes(runes []rune) [][2]int {
	if m == nil || len(m.tokens) == 0 || len(runes) == 0 {
		return nil
	}
	lower := make([]rune, len(runes))
	for i, character := range runes {
		lower[i] = unicode.ToLower(character)
	}
	if len(m.tokens) == 1 {
		token := m.tokens[0]
		if len(token.runes) > len(lower) {
			return nil
		}
		return singleTokenRanges(lower, token.runes, token.prefix)
	}
	matched := make([]bool, len(runes))
	for _, token := range m.tokens {
		if len(token.runes) > len(lower) {
			continue
		}
		markHighlightMatches(lower, token.runes, token.prefix, matched)
	}

	var ranges [][2]int
	for start := 0; start < len(runes); {
		if !matched[start] {
			start++
			continue
		}
		end := start + 1
		for end < len(runes) && matched[end] {
			end++
		}
		ranges = append(ranges, [2]int{start, end})
		start = end
	}
	return ranges
}

// singleTokenRanges finds and merges overlapping matches without allocating a
// per-rune boolean mask, covering the common one-keyword search path.
func singleTokenRanges(text, needle []rune, prefix []int) [][2]int {
	var ranges [][2]int
	length := 0
	for i, character := range text {
		for length > 0 && character != needle[length] {
			length = prefix[length-1]
		}
		if character == needle[length] {
			length++
		}
		if length != len(needle) {
			continue
		}
		end := i + 1
		start := end - length
		if count := len(ranges); count > 0 && start <= ranges[count-1][1] {
			if end > ranges[count-1][1] {
				ranges[count-1][1] = end
			}
		} else {
			ranges = append(ranges, [2]int{start, end})
		}
		length = prefix[length-1]
	}
	return ranges
}

func markHighlightMatches(text, needle []rune, prefix []int, matched []bool) {
	// KMP reuses the matched prefix after a mismatch, keeping long repeated
	// queries from doing quadratic work on the main thread.
	length, markedEnd := 0, 0
	for i, character := range text {
		for length > 0 && character != needle[length] {
			length = prefix[length-1]
		}
		if character == needle[length] {
			length++
		}
		if length != len(needle) {
			continue
		}
		end := i + 1
		// Overlapping matches only need to mark their newly covered suffix.
		for start := max(end-length, markedEnd); start < end; start++ {
			matched[start] = true
		}
		markedEnd = end
		length = prefix[length-1]
	}
}

// spans splits text into spans that paint the matched keyword ranges with the
// highlighter background. It returns nil when nothing matches, so callers keep
// a plain Content text node and the label's own ink and font handling.
func (m *highlightMatcher) spans(text string, dark bool) []core.Span {
	if m == nil || text == "" {
		return nil
	}
	if m.asciiOnly && isASCIIString(text) {
		return m.asciiSpans(text, dark)
	}
	if utf8.ValidString(text) {
		return m.utf8Spans(text, dark)
	}
	// Malformed UTF-8 is normalized through runes so spans keep replacing
	// each invalid byte with U+FFFD like the original renderer did.
	runes := []rune(text)
	ranges := m.rangesInRunes(runes)
	if len(ranges) == 0 {
		return nil
	}
	style := highlightSpanStyle(dark)
	spans := make([]core.Span, 0, len(ranges)*2+1)
	start := 0
	for _, r := range ranges {
		if r[0] > start {
			spans = append(spans, core.Span{Content: string(runes[start:r[0]])})
		}
		spans = append(spans, core.Span{Content: string(runes[r[0]:r[1]]), Style: style})
		start = r[1]
	}
	if start < len(runes) {
		spans = append(spans, core.Span{Content: string(runes[start:])})
	}
	return spans
}

func highlightSpanStyle(dark bool) core.Style {
	background := core.RGB(highlightBackgroundLight)
	if dark {
		background = core.RGB(highlightBackgroundDark)
	}
	return core.Style{
		Background:   background,
		Color:        core.RGB(highlightForeground),
		CornerRadius: highlightCornerRadius,
	}
}

func isASCIIString(text string) bool {
	for i := 0; i < len(text); i++ {
		if text[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func asciiLowerByte(value byte) byte {
	if value >= 'A' && value <= 'Z' {
		return value + ('a' - 'A')
	}
	return value
}

// asciiSpans runs the same KMP matcher directly on bytes. ASCII-only text and
// tokens lower-case one byte at a time, so spans slice the original string
// without allocating rune copies.
func (m *highlightMatcher) asciiSpans(text string, dark bool) []core.Span {
	var ranges [][2]int
	if len(m.tokens) == 1 {
		token := m.tokens[0]
		if len(token.ascii) > len(text) {
			return nil
		}
		ranges = singleTokenByteRanges(text, token.ascii, token.prefix)
	} else {
		matched := make([]bool, len(text))
		for _, token := range m.tokens {
			if len(token.ascii) > len(text) {
				continue
			}
			markHighlightByteMatches(text, token.ascii, token.prefix, matched)
		}
		ranges = matchedByteRanges(matched)
	}
	return highlightByteSpans(text, ranges, dark)
}

// utf8Spans walks valid UTF-8 text rune by rune while keeping byte offsets, so
// highlight ranges can slice the original string without allocating rune and
// lower-case copies.
func (m *highlightMatcher) utf8Spans(text string, dark bool) []core.Span {
	var ranges [][2]int
	if len(m.tokens) == 1 {
		token := m.tokens[0]
		ranges = singleTokenUTF8Ranges(text, token.runes, token.prefix)
	} else {
		matched := make([]bool, len(text))
		for _, token := range m.tokens {
			markHighlightUTF8Matches(text, token.runes, token.prefix, matched)
		}
		ranges = matchedByteRanges(matched)
	}
	return highlightByteSpans(text, ranges, dark)
}

func matchedByteRanges(matched []bool) [][2]int {
	var ranges [][2]int
	for start := 0; start < len(matched); {
		if !matched[start] {
			start++
			continue
		}
		end := start + 1
		for end < len(matched) && matched[end] {
			end++
		}
		ranges = append(ranges, [2]int{start, end})
		start = end
	}
	return ranges
}

func highlightByteSpans(text string, ranges [][2]int, dark bool) []core.Span {
	if len(ranges) == 0 {
		return nil
	}
	style := highlightSpanStyle(dark)
	spans := make([]core.Span, 0, len(ranges)*2+1)
	start := 0
	for _, r := range ranges {
		if r[0] > start {
			spans = append(spans, core.Span{Content: text[start:r[0]]})
		}
		spans = append(spans, core.Span{Content: text[r[0]:r[1]], Style: style})
		start = r[1]
	}
	if start < len(text) {
		spans = append(spans, core.Span{Content: text[start:]})
	}
	return spans
}

func singleTokenUTF8Ranges(text string, needle []rune, prefix []int) [][2]int {
	var ranges [][2]int
	length := 0
	for offset := 0; offset < len(text); {
		character, size := utf8.DecodeRuneInString(text[offset:])
		character = unicode.ToLower(character)
		for length > 0 && character != needle[length] {
			length = prefix[length-1]
		}
		if character == needle[length] {
			length++
		}
		next := offset + size
		if length == len(needle) {
			start := utf8RangeStart(text, next, len(needle))
			if count := len(ranges); count > 0 && start <= ranges[count-1][1] {
				if next > ranges[count-1][1] {
					ranges[count-1][1] = next
				}
			} else {
				ranges = append(ranges, [2]int{start, next})
			}
			length = prefix[length-1]
		}
		offset = next
	}
	return ranges
}

func markHighlightUTF8Matches(text string, needle []rune, prefix []int, matched []bool) {
	length, markedEnd := 0, 0
	for offset := 0; offset < len(text); {
		character, size := utf8.DecodeRuneInString(text[offset:])
		character = unicode.ToLower(character)
		for length > 0 && character != needle[length] {
			length = prefix[length-1]
		}
		if character == needle[length] {
			length++
		}
		next := offset + size
		if length == len(needle) {
			start := max(utf8RangeStart(text, next, len(needle)), markedEnd)
			for index := start; index < next; index++ {
				matched[index] = true
			}
			markedEnd = next
			length = prefix[length-1]
		}
		offset = next
	}
}

// utf8RangeStart walks back runeCount runes from the end of a matched valid
// UTF-8 range to find its starting byte offset.
func utf8RangeStart(text string, end, runeCount int) int {
	start := end
	for range runeCount {
		_, size := utf8.DecodeLastRuneInString(text[:start])
		start -= size
	}
	return start
}

func singleTokenByteRanges(text string, needle []byte, prefix []int) [][2]int {
	var ranges [][2]int
	length := 0
	for i := 0; i < len(text); i++ {
		character := asciiLowerByte(text[i])
		for length > 0 && character != needle[length] {
			length = prefix[length-1]
		}
		if character == needle[length] {
			length++
		}
		if length != len(needle) {
			continue
		}
		end := i + 1
		start := end - length
		if count := len(ranges); count > 0 && start <= ranges[count-1][1] {
			if end > ranges[count-1][1] {
				ranges[count-1][1] = end
			}
		} else {
			ranges = append(ranges, [2]int{start, end})
		}
		length = prefix[length-1]
	}
	return ranges
}

func markHighlightByteMatches(text string, needle []byte, prefix []int, matched []bool) {
	length, markedEnd := 0, 0
	for i := 0; i < len(text); i++ {
		character := asciiLowerByte(text[i])
		for length > 0 && character != needle[length] {
			length = prefix[length-1]
		}
		if character == needle[length] {
			length++
		}
		if length != len(needle) {
			continue
		}
		end := i + 1
		for start := max(end-length, markedEnd); start < end; start++ {
			matched[start] = true
		}
		markedEnd = end
		length = prefix[length-1]
	}
}

// highlightedSpans paints matches for standalone callers that have raw query
// tokens rather than a compiled matcher.
func highlightedSpans(text string, tokens []string, dark bool) []core.Span {
	return newHighlightMatcher(tokens).spans(text, dark)
}

// highlightRowText builds a text node that highlights query keywords in its
// content while keeping the shared label style and selection ink.
func highlightRowText(state *panelState, text string, dark bool, maxLines int, style core.Style, styleFunc func() core.Style) core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		highlight := state.queryHighlight.Get()
		var spans []core.Span
		if highlight != nil {
			spans = highlight.spans(text, dark)
		}
		return core.Text{
			Content:   text,
			Spans:     spans,
			MaxLines:  maxLines,
			Style:     style,
			StyleFunc: styleFunc,
		}
	})
}
