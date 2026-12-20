package desktopui

import (
	"math"
	"strings"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	// previewRichLineHeight scales with each run's font size so headings and
	// larger inline text keep proportional leading like the macOS preview.
	previewRichLineHeight   = 1.45
	previewRichCornerRadius = 2
	previewRichDarkInk      = 0x1F1A05
	previewRichLightInk     = 0xF5F5F7
)

// richTextStyle is the inline formatting state shared by the HTML and RTF
// preview parsers. Zero colors inherit the panel's light or dark ink.
type richTextStyle struct {
	Bold       bool
	Italic     bool
	Underline  bool
	Strike     bool
	Monospace  bool
	Link       bool
	Mark       bool
	Color      core.Color
	Background core.Color
	FontSize   float64
	Pre        bool
}

type richTextRun struct {
	Text  string
	Style richTextStyle
}

// richTextBuilder accumulates styled runs while normalizing clipboard
// whitespace. Consecutive runs with the same style merge so the resulting span
// list stays small.
type richTextBuilder struct {
	runs []richTextRun
}

func (b *richTextBuilder) appendText(text string, style richTextStyle) {
	if text == "" {
		return
	}
	b.runs = append(b.runs, richTextRun{Text: text, Style: style})
}

// mergeRuns joins adjacent runs that kept the same style in one linear pass.
func mergeRuns(runs []richTextRun) []richTextRun {
	if len(runs) < 2 {
		return runs
	}
	write := 0
	for i := 0; i < len(runs); {
		if runs[i].Text == "" {
			i++
			continue
		}
		style := runs[i].Style
		end := i + 1
		count := 1
		for end < len(runs) {
			if runs[end].Text == "" {
				end++
				continue
			}
			if runs[end].Style != style {
				break
			}
			count++
			end++
		}
		if count == 1 {
			runs[write] = runs[i]
		} else {
			size := 0
			for k := i; k < end; k++ {
				size += len(runs[k].Text)
			}
			var builder strings.Builder
			builder.Grow(size)
			for k := i; k < end; k++ {
				builder.WriteString(runs[k].Text)
			}
			runs[write] = richTextRun{Text: builder.String(), Style: style}
		}
		write++
		i = end
	}
	return runs[:write]
}

// write appends text, collapsing whitespace runs and dropping a leading space
// that follows another space or line break, as HTML does.
func (b *richTextBuilder) write(text string, style richTextStyle, preserve bool) {
	if text == "" {
		return
	}
	if preserve {
		b.appendText(text, style)
		return
	}
	if !strings.ContainsAny(text, " \t\n\r\f\v") {
		b.appendText(text, style)
		return
	}
	var out strings.Builder
	out.Grow(len(text))
	space := false
	for _, r := range text {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' || r == '\v' {
			space = true
			continue
		}
		if space {
			out.WriteByte(' ')
			space = false
		}
		out.WriteRune(r)
	}
	if space {
		out.WriteByte(' ')
	}
	normalized := out.String()
	if normalized == "" {
		return
	}
	if normalized[0] == ' ' {
		last, ok := b.lastRune()
		if !ok || last == ' ' || last == '\n' {
			normalized = normalized[1:]
			if normalized == "" {
				return
			}
		}
	}
	b.appendText(normalized, style)
}

func (b *richTextBuilder) lastRune() (rune, bool) {
	for i := len(b.runs) - 1; i >= 0; i-- {
		text := b.runs[i].Text
		if text == "" {
			continue
		}
		r, _ := utf8.DecodeLastRuneInString(text)
		return r, true
	}
	return 0, false
}

func (b *richTextBuilder) trimTrailingSpaces() {
	for len(b.runs) > 0 {
		last := &b.runs[len(b.runs)-1]
		last.Text = strings.TrimRight(last.Text, " \t")
		if last.Text != "" {
			return
		}
		b.runs = b.runs[:len(b.runs)-1]
	}
}

// lineBreak ends the current block without stacking empty lines.
func (b *richTextBuilder) lineBreak() {
	b.trimTrailingSpaces()
	if len(b.runs) == 0 {
		return
	}
	if r, ok := b.lastRune(); !ok || r == '\n' {
		return
	}
	b.appendText("\n", richTextStyle{})
}

func (b *richTextBuilder) hardBreak() {
	b.trimTrailingSpaces()
	if len(b.runs) == 0 {
		return
	}
	b.appendText("\n", richTextStyle{})
}

// finish trims surrounding line breaks and returns the surviving runs.
func (b *richTextBuilder) finish() []richTextRun {
	b.trimTrailingSpaces()
	for len(b.runs) > 0 {
		trimmed := strings.TrimLeft(b.runs[0].Text, "\n")
		b.runs[0].Text = trimmed
		if trimmed != "" {
			break
		}
		b.runs = b.runs[1:]
	}
	for len(b.runs) > 0 {
		last := &b.runs[len(b.runs)-1]
		last.Text = strings.TrimRight(last.Text, "\n")
		if last.Text != "" {
			break
		}
		b.runs = b.runs[:len(b.runs)-1]
	}
	return mergeRuns(b.runs)
}

// richSpanStyle is the comparable resolved style used to merge adjacent runs
// after theme-aware color filtering.
type richSpanStyle struct {
	bold       bool
	italic     bool
	underline  bool
	strike     bool
	monospace  bool
	color      core.Color
	background core.Color
	fontSize   float64
}

// richPreviewSpans renders clipboard HTML or RTF into NSGo text spans. It
// mirrors the macOS attributed preview: explicit colors survive except
// near-black or near-white neutral ink that would vanish in the current
// appearance, and background highlights keep readable contrast.
func richPreviewSpans(format, source string, dark bool, ink, accent core.Color) []core.Span {
	spans, _ := richPreviewSpansAndText(format, source, dark, ink, accent)
	return spans
}

func richPreviewSpansAndText(format, source string, dark bool, ink, accent core.Color) ([]core.Span, string) {
	normalized := strings.ToLower(strings.TrimSpace(format))
	if normalized != "html" && normalized != "rtf" {
		return nil, ""
	}
	key := richPreviewSpanKey{format: normalized, source: source, dark: dark, ink: ink, accent: accent}
	if spans, text, ok := richPreviewSpansCache.get(key); ok {
		return spans, text
	}
	var runs []richTextRun
	if normalized == "html" {
		runs = parseHTMLPreviewRuns(source)
	} else {
		runs = parseRTFPreviewRuns(source)
	}
	spans := resolveRichPreviewSpans(runs, dark, ink, accent)
	var text strings.Builder
	for _, span := range spans {
		text.WriteString(span.Content)
	}
	body := text.String()
	richPreviewSpansCache.put(key, spans, body)
	return spans, body
}

func resolveRichPreviewSpans(runs []richTextRun, dark bool, ink, accent core.Color) []core.Span {
	if len(runs) == 0 {
		return nil
	}
	spans := make([]core.Span, 0, len(runs))
	for i := 0; i < len(runs); {
		if runs[i].Text == "" {
			i++
			continue
		}
		style := richResolveStyle(runs[i].Style, dark, ink, accent)
		end := i + 1
		var parts []string
		for end < len(runs) {
			if runs[end].Text == "" {
				end++
				continue
			}
			next := richResolveStyle(runs[end].Style, dark, ink, accent)
			if next != style {
				break
			}
			if parts == nil {
				parts = []string{runs[i].Text}
			}
			parts = append(parts, runs[end].Text)
			end++
		}
		content := runs[i].Text
		if len(parts) > 0 {
			content = strings.Join(parts, "")
		}
		spans = append(spans, core.Span{Content: content, Style: richCoreStyle(style)})
		i = end
	}
	if len(spans) == 0 {
		return nil
	}
	return spans
}

func richResolveStyle(style richTextStyle, dark bool, ink, accent core.Color) richSpanStyle {
	out := richSpanStyle{
		bold:      style.Bold,
		italic:    style.Italic,
		underline: style.Underline,
		strike:    style.Strike,
		monospace: style.Monospace,
		fontSize:  style.FontSize,
	}
	color := style.Color
	if style.Link {
		color = accent
	} else if color != 0 && richInkNeedsLabel(color, dark) {
		color = 0
	}
	background := style.Background
	if style.Mark && background == 0 {
		background = core.RGB(highlightBackgroundLight)
		if dark {
			background = core.RGB(highlightBackgroundDark)
		}
	}
	if background != 0 && background&0xff < 0x40 {
		background = 0
	}
	if background != 0 {
		effective := color
		if effective == 0 {
			effective = ink
		}
		if richContrast(effective, background) < 3 {
			switch {
			case richContrast(core.RGB(previewRichDarkInk), background) >= 3:
				color = core.RGB(previewRichDarkInk)
			case richContrast(core.RGB(previewRichLightInk), background) >= 3:
				color = core.RGB(previewRichLightInk)
			default:
				background = 0
			}
		}
	}
	out.color = color
	out.background = background
	return out
}

func richCoreStyle(style richSpanStyle) core.Style {
	out := core.Style{Color: style.color, Background: style.background}
	if style.bold {
		out.FontWeight = core.FontWeightBold
	}
	if style.italic {
		out.FontStyle = core.FontStyleItalic
	}
	var decoration core.TextDecoration
	if style.underline {
		decoration |= core.TextDecorationUnderline
	}
	if style.strike {
		decoration |= core.TextDecorationLineThrough
	}
	out.TextDecoration = decoration
	if style.monospace {
		out.FontFamily = core.FontMonospace
	}
	if style.fontSize > 0 && style.fontSize != previewTextFontSize {
		out.FontSize = core.Points(style.fontSize)
	}
	if style.background != 0 {
		out.CornerRadius = previewRichCornerRadius
	}
	return out
}

// richParseColor parses a CSS color, rejecting transparent or nearly
// transparent values that would make copied text disappear.
func richParseColor(value string) (core.Color, bool) {
	value = strings.TrimSpace(value)
	if index := strings.Index(value, "!"); index >= 0 {
		value = strings.TrimSpace(value[:index])
	}
	if value == "" || strings.EqualFold(value, "transparent") {
		return 0, false
	}
	color, err := core.ParseColor(strings.ToLower(value))
	if err != nil || color&0xff < 0x40 {
		return 0, false
	}
	return color, true
}

func richColorChannels(color core.Color) (red, green, blue float64) {
	return float64(color>>24&0xff) / 255, float64(color>>16&0xff) / 255, float64(color>>8&0xff) / 255
}

// richInkNeedsLabel mirrors the macOS preview: neutral near-black ink is
// unreadable in dark appearance and neutral near-white ink in light
// appearance, so both fall back to the panel's label color. Saturated colors
// are kept as copied.
func richInkNeedsLabel(color core.Color, dark bool) bool {
	red, green, blue := richColorChannels(color)
	low := math.Min(red, math.Min(green, blue))
	high := math.Max(red, math.Max(green, blue))
	if high-low > 0.03 {
		return false
	}
	if dark {
		return high < 0.22
	}
	return low > 0.92
}

func richContrast(first, second core.Color) float64 {
	firstLuminance, secondLuminance := richRelativeLuminance(first), richRelativeLuminance(second)
	if firstLuminance < secondLuminance {
		firstLuminance, secondLuminance = secondLuminance, firstLuminance
	}
	return (firstLuminance + 0.05) / (secondLuminance + 0.05)
}

func richRelativeLuminance(color core.Color) float64 {
	return 0.2126*richLinearChannelTable[color>>24&0xff] +
		0.7152*richLinearChannelTable[color>>16&0xff] +
		0.0722*richLinearChannelTable[color>>8&0xff]
}

var richLinearChannelTable = func() [256]float64 {
	var table [256]float64
	for value := range table {
		table[value] = richLinearChannel(float64(value) / 255)
	}
	return table
}()

func richLinearChannel(value float64) float64 {
	if value <= 0.03928 {
		return value / 12.92
	}
	return math.Pow((value+0.055)/1.055, 2.4)
}
