package desktopui

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/simplifiedchinese"
)

// rtfSkipDestinations lists groups whose content is document metadata or
// binary payloads rather than visible text.
var rtfSkipDestinations = map[string]struct{}{
	"fonttbl": {}, "colortbl": {}, "stylesheet": {}, "info": {}, "pict": {}, "object": {},
	"header": {}, "headerl": {}, "headerr": {}, "headerf": {},
	"footer": {}, "footerl": {}, "footerr": {}, "footerf": {},
	"footnote": {}, "listtable": {}, "listoverridetable": {}, "listtext": {},
	"revtbl": {}, "rsidtbl": {}, "generator": {}, "xmlnstbl": {}, "themedata": {},
	"colorschememapping": {}, "latentstyles": {}, "datastore": {}, "filetbl": {},
	"pgdsctbl": {}, "wgrffmtfilter": {}, "shppict": {}, "nonshppict": {}, "mmath": {},
	"annotation": {}, "atnid": {}, "atnauthor": {}, "operator": {}, "company": {},
	"title": {}, "subject": {}, "author": {}, "manager": {}, "category": {},
	"keywords": {}, "comment": {}, "doccomm": {}, "creatim": {}, "revtim": {},
	"printim": {}, "buptim": {}, "version": {}, "edmins": {}, "nofpages": {},
	"nofwords": {}, "nofchars": {}, "id": {}, "xmlattrname": {}, "xmlattrvalue": {},
	"fchars": {}, "lchars": {}, "bkmkstart": {}, "bkmkend": {}, "fldinst": {},
	"fldpriv": {}, "passwordhash": {}, "password": {}, "userprops": {}, "propname": {},
	"staticval": {}, "listpicture": {}, "panose": {}, "falt": {}, "fname": {},
}

type rtfState struct {
	bold            bool
	italic          bool
	underline       bool
	strike          bool
	color           core.Color
	background      core.Color
	fontSize        float64
	ucSkip          int
	skipDestination bool
	ignorable       bool
	inColorTable    bool
}

type rtfPreviewParser struct {
	source  string
	state   rtfState
	stack   []rtfState
	builder richTextBuilder

	colors       []core.Color
	pendingRed   int
	pendingGreen int
	pendingBlue  int
	colorDefined bool
	ansi         string

	skipChars   int
	pendingHigh rune
}

func parseRTFPreviewRuns(source string) []richTextRun {
	if strings.TrimSpace(source) == "" || !strings.Contains(source, "\\") {
		return nil
	}
	parser := rtfPreviewParser{
		source: source,
		state:  rtfState{ucSkip: 1},
		colors: []core.Color{0},
		ansi:   "1252",
	}
	parser.parse()
	return parser.builder.finish()
}

func (p *rtfPreviewParser) skipping() bool {
	return p.state.ignorable || p.state.skipDestination || p.state.inColorTable
}

func (p *rtfPreviewParser) currentStyle() richTextStyle {
	return richTextStyle{
		Bold:       p.state.bold,
		Italic:     p.state.italic,
		Underline:  p.state.underline,
		Strike:     p.state.strike,
		Color:      p.state.color,
		Background: p.state.background,
		FontSize:   p.state.fontSize,
	}
}

func (p *rtfPreviewParser) parse() {
	index := 0
	for index < len(p.source) {
		character := p.source[index]
		if p.skipChars > 0 && character != '{' && character != '}' {
			switch character {
			case '\r', '\n':
				index++
			case '\\':
				if index+1 < len(p.source) && p.source[index+1] == '\'' && index+4 <= len(p.source) {
					index += 4
				} else if index+1 < len(p.source) {
					index += 2
				} else {
					index++
				}
				p.skipChars--
			default:
				index++
				p.skipChars--
			}
			continue
		}
		if character == '{' {
			p.stack = append(p.stack, p.state)
			p.skipChars = 0
			index++
			continue
		}
		if character == '}' {
			if len(p.stack) > 0 {
				p.state = p.stack[len(p.stack)-1]
				p.stack = p.stack[:len(p.stack)-1]
			}
			p.skipChars = 0
			index++
			continue
		}
		if character == '\\' {
			index = p.parseControl(index + 1)
			continue
		}
		if character == '\r' || character == '\n' {
			index++
			continue
		}
		if p.state.inColorTable {
			if character == ';' {
				p.commitColor()
			}
			index++
			continue
		}
		start := index
		for index < len(p.source) {
			next := p.source[index]
			if next == '\\' || next == '{' || next == '}' || next == '\r' || next == '\n' {
				break
			}
			index++
		}
		if !p.skipping() {
			p.builder.write(p.source[start:index], p.currentStyle(), false)
		}
	}
}

// parseControl parses a backslash sequence starting just after the
// backslash and returns the next index to read.
func (p *rtfPreviewParser) parseControl(index int) int {
	if index >= len(p.source) {
		return index
	}
	next := p.source[index]
	if isASCIIAlpha(next) {
		start := index
		for index < len(p.source) && isASCIIAlpha(p.source[index]) {
			index++
		}
		word := p.source[start:index]
		paramStart := index
		if index < len(p.source) && p.source[index] == '-' {
			index++
		}
		for index < len(p.source) && p.source[index] >= '0' && p.source[index] <= '9' {
			index++
		}
		hasParam := index > paramStart
		param := 0
		if hasParam {
			param, _ = strconv.Atoi(p.source[paramStart:index])
		}
		if index < len(p.source) && p.source[index] == ' ' {
			index++
		}
		p.handleControlWord(word, param, hasParam)
		return index
	}
	if next == '\'' {
		index++
		if index+2 > len(p.source) {
			return len(p.source)
		}
		value, ok := parseHexByte(p.source[index : index+2])
		index += 2
		if !ok {
			return index
		}
		var rawStack [16]byte
		raw := rawStack[:1]
		raw[0] = value
		for index+3 < len(p.source) && p.source[index] == '\\' && p.source[index+1] == '\'' {
			nextValue, nextOK := parseHexByte(p.source[index+2 : index+4])
			if !nextOK {
				break
			}
			raw = append(raw, nextValue)
			index += 4
		}
		if !p.skipping() && p.skipChars == 0 {
			p.emitDecoded(p.decodeBytes(raw))
		}
		return index
	}
	index++
	if p.skipping() {
		return index
	}
	switch next {
	case '*':
		p.state.ignorable = true
	case '\\', '{', '}':
		p.builder.write(string(next), p.currentStyle(), true)
	case '~':
		p.builder.write("\u00a0", p.currentStyle(), true)
	case ' ':
		p.builder.write(" ", p.currentStyle(), false)
	case '_':
		p.builder.write("-", p.currentStyle(), true)
	case '-':
		// Optional hyphen: nothing to show.
	case '\r', '\n':
		p.builder.lineBreak()
	}
	return index
}

func (p *rtfPreviewParser) handleControlWord(word string, param int, hasParam bool) {
	if p.state.inColorTable {
		switch word {
		case "red":
			p.pendingRed = clampChannel(param)
			p.colorDefined = true
		case "green":
			p.pendingGreen = clampChannel(param)
			p.colorDefined = true
		case "blue":
			p.pendingBlue = clampChannel(param)
			p.colorDefined = true
		}
		return
	}
	if word == "colortbl" {
		p.state.inColorTable = true
		p.state.skipDestination = true
		p.pendingRed, p.pendingGreen, p.pendingBlue = 0, 0, 0
		p.colorDefined = false
		return
	}
	if word == "uc" {
		p.state.ucSkip = max(min(param, 10), 0)
		return
	}
	if word == "ansicpg" {
		p.ansi = strconv.Itoa(param)
		return
	}
	if _, skip := rtfSkipDestinations[word]; skip {
		p.state.skipDestination = true
		return
	}
	if p.skipping() {
		return
	}
	switch word {
	case "b":
		p.state.bold = !hasParam || param != 0
	case "i":
		p.state.italic = !hasParam || param != 0
	case "ul":
		p.state.underline = !hasParam || param != 0
	case "ulnone":
		p.state.underline = false
	case "strike":
		p.state.strike = !hasParam || param != 0
	case "strikedl":
		p.state.strike = true
	case "plain":
		p.state.bold = false
		p.state.italic = false
		p.state.underline = false
		p.state.strike = false
		p.state.color = 0
		p.state.background = 0
		p.state.fontSize = 0
	case "fs":
		if param <= 0 {
			p.state.fontSize = 0
		} else if size := float64(param) / 2; size >= 6 && size <= 48 {
			p.state.fontSize = size
		}
	case "cf":
		p.state.color = p.colorAt(param)
	case "highlight", "cb", "chcbpat":
		p.state.background = p.colorAt(param)
	case "par":
		p.builder.lineBreak()
	case "line":
		p.builder.hardBreak()
	case "tab", "cell":
		p.builder.write("\t", p.currentStyle(), true)
	case "row":
		p.builder.lineBreak()
	case "emdash":
		p.builder.write("—", p.currentStyle(), true)
	case "endash":
		p.builder.write("–", p.currentStyle(), true)
	case "bullet":
		p.builder.write("•", p.currentStyle(), true)
	case "lquote":
		p.builder.write("‘", p.currentStyle(), true)
	case "rquote":
		p.builder.write("’", p.currentStyle(), true)
	case "ldblquote":
		p.builder.write("“", p.currentStyle(), true)
	case "rdblquote":
		p.builder.write("”", p.currentStyle(), true)
	case "u":
		p.emitUnicode(param)
		p.skipChars = p.state.ucSkip
	case "bin":
		// Raw binary follows; skip its bytes.
		p.skipChars = max(param, 0)
	}
}

func clampChannel(value int) int {
	return max(min(value, 255), 0)
}

func (p *rtfPreviewParser) commitColor() {
	if p.colorDefined {
		p.colors = append(p.colors, core.RGB(uint32(p.pendingRed)<<16|uint32(p.pendingGreen)<<8|uint32(p.pendingBlue)))
	} else {
		p.colors = append(p.colors, 0)
	}
	p.pendingRed, p.pendingGreen, p.pendingBlue = 0, 0, 0
	p.colorDefined = false
}

func (p *rtfPreviewParser) colorAt(index int) core.Color {
	if index >= 0 && index < len(p.colors) {
		return p.colors[index]
	}
	return 0
}

func (p *rtfPreviewParser) emitUnicode(value int) {
	if value < 0 {
		value += 65536
	}
	code := rune(value)
	if code >= 0xd800 && code <= 0xdbff {
		p.pendingHigh = code
		return
	}
	if code >= 0xdc00 && code <= 0xdfff && p.pendingHigh != 0 {
		combined := 0x10000 + (p.pendingHigh-0xd800)<<10 + (code - 0xdc00)
		p.pendingHigh = 0
		p.builder.write(string(combined), p.currentStyle(), false)
		return
	}
	p.pendingHigh = 0
	p.builder.write(string(code), p.currentStyle(), false)
}

func (p *rtfPreviewParser) emitDecoded(text string) {
	if text == "" {
		return
	}
	p.builder.write(text, p.currentStyle(), false)
}

func (p *rtfPreviewParser) decodeBytes(raw []byte) string {
	switch p.ansi {
	case "936", "gbk", "gb2312":
		if decoded, err := simplifiedchinese.GBK.NewDecoder().Bytes(raw); err == nil {
			return string(decoded)
		}
	case "65001", "utf8":
		return string(raw)
	}
	// Windows-1252 is the RTF default; most escapes are a single byte, so a
	// small stack buffer avoids a decoder allocation for the common case.
	var stack [32]byte
	out := stack[:0]
	for _, value := range raw {
		if value < utf8.RuneSelf {
			out = append(out, value)
			continue
		}
		out = utf8.AppendRune(out, charmap.Windows1252.DecodeByte(value))
	}
	return string(out)
}

func parseHexByte(encoded string) (byte, bool) {
	high, ok := hexNibble(encoded[0])
	if !ok {
		return 0, false
	}
	low, ok := hexNibble(encoded[1])
	if !ok {
		return 0, false
	}
	return high<<4 | low, true
}

func hexNibble(character byte) (byte, bool) {
	switch {
	case character >= '0' && character <= '9':
		return character - '0', true
	case character >= 'a' && character <= 'f':
		return character - 'a' + 10, true
	case character >= 'A' && character <= 'F':
		return character - 'A' + 10, true
	default:
		return 0, false
	}
}

func isASCIIAlpha(value byte) bool {
	return value >= 'a' && value <= 'z' || value >= 'A' && value <= 'Z'
}
