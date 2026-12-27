package desktopui

import (
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"golang.org/x/net/html"
)

// parseHTMLPreviewRuns flattens clipboard HTML into styled runs. It keeps the
// formatting the macOS attributed preview shows: emphasis, headings, lists,
// links, preformatted code, inline colors and highlight backgrounds.
func parseHTMLPreviewRuns(source string) []richTextRun {
	if strings.TrimSpace(source) == "" {
		return nil
	}
	document, err := html.Parse(strings.NewReader(source))
	if err != nil {
		return nil
	}
	root := findHTMLBody(document)
	if root == nil {
		root = document
	}
	walker := htmlPreviewWalker{}
	walker.walkChildren(root, richTextStyle{})
	return walker.builder.finish()
}

func findHTMLBody(node *html.Node) *html.Node {
	if node.Type == html.ElementNode && node.Data == "body" {
		return node
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if found := findHTMLBody(child); found != nil {
			return found
		}
	}
	return nil
}

type htmlPreviewList struct {
	ordered bool
	counter int
}

type htmlPreviewWalker struct {
	builder richTextBuilder
	lists   []htmlPreviewList
}

func (w *htmlPreviewWalker) walkChildren(node *html.Node, style richTextStyle) {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		w.walk(child, style)
	}
}

func (w *htmlPreviewWalker) walk(node *html.Node, style richTextStyle) {
	if node.Type == html.TextNode {
		w.builder.write(node.Data, style, style.Pre)
		return
	}
	if node.Type != html.ElementNode {
		w.walkChildren(node, style)
		return
	}
	tag := strings.ToLower(node.Data)
	switch tag {
	case "script", "style", "head", "title", "meta", "link", "noscript", "template", "svg", "canvas", "iframe", "object", "audio", "video", "img":
		return
	case "br":
		w.builder.hardBreak()
		return
	case "hr":
		w.builder.lineBreak()
		return
	}
	switch tag {
	case "p", "div", "section", "article", "header", "footer", "aside", "main", "nav",
		"figure", "figcaption", "blockquote", "dl", "dt", "dd", "address", "center":
		next := htmlElementStyle(node, style)
		w.builder.lineBreak()
		w.walkChildren(node, next)
		w.builder.lineBreak()
		return
	case "h1", "h2", "h3", "h4", "h5", "h6":
		next := style
		next.Bold = true
		next.FontSize = htmlHeadingSize(tag, style.FontSize)
		next = htmlElementStyle(node, next)
		w.builder.lineBreak()
		w.walkChildren(node, next)
		w.builder.lineBreak()
		return
	case "ul", "ol":
		next := htmlElementStyle(node, style)
		w.builder.lineBreak()
		w.lists = append(w.lists, htmlPreviewList{ordered: tag == "ol"})
		w.walkChildren(node, next)
		w.lists = w.lists[:len(w.lists)-1]
		w.builder.lineBreak()
		return
	case "li":
		next := htmlElementStyle(node, style)
		w.builder.lineBreak()
		marker := "• "
		if n := len(w.lists); n > 0 {
			list := &w.lists[n-1]
			if list.ordered {
				list.counter++
				marker = strconv.Itoa(list.counter) + ". "
			}
		}
		indent := strings.Repeat("  ", max(len(w.lists)-1, 0))
		w.builder.write(indent+marker, next, true)
		w.walkChildren(node, next)
		w.builder.lineBreak()
		return
	case "pre":
		next := style
		next.Pre = true
		next.Monospace = true
		next = htmlElementStyle(node, next)
		w.builder.lineBreak()
		w.walkChildren(node, next)
		w.builder.lineBreak()
		return
	case "table", "tr":
		next := htmlElementStyle(node, style)
		w.builder.lineBreak()
		w.walkChildren(node, next)
		w.builder.lineBreak()
		return
	case "td", "th":
		next := htmlElementStyle(node, style)
		if tag == "th" {
			next.Bold = true
		}
		w.walkChildren(node, next)
		w.builder.write("  ", style, false)
		return
	}
	next := style
	switch tag {
	case "b", "strong":
		next.Bold = true
	case "i", "em", "cite", "var", "dfn":
		next.Italic = true
	case "u", "ins":
		next.Underline = true
	case "s", "strike", "del":
		next.Strike = true
	case "code", "kbd", "samp", "tt":
		next.Monospace = true
	case "mark":
		next.Mark = true
		next.Background = 0
	case "a":
		if strings.TrimSpace(htmlAttr(node, "href")) != "" {
			next.Link = true
		}
	}
	next = htmlElementStyle(node, next)
	w.walkChildren(node, next)
}

func htmlHeadingSize(tag string, base float64) float64 {
	switch tag {
	case "h1":
		return 20
	case "h2":
		return 18
	case "h3":
		return 16
	case "h4":
		return 15
	case "h5":
		return 14
	case "h6":
		return 13
	}
	if base > 0 {
		return base
	}
	return previewTextFontSize
}

func htmlAttr(node *html.Node, key string) string {
	for _, attr := range node.Attr {
		if strings.EqualFold(attr.Key, key) {
			return attr.Val
		}
	}
	return ""
}

func htmlElementStyle(node *html.Node, style richTextStyle) richTextStyle {
	if strings.EqualFold(node.Data, "font") {
		if color := htmlAttr(node, "color"); color != "" {
			if parsed, ok := richParseColor(color); ok {
				style.Color = parsed
			}
		}
		if isMonospaceFontFamily(htmlAttr(node, "face")) {
			style.Monospace = true
		}
	}
	if declaration := htmlAttr(node, "style"); declaration != "" {
		applyHTMLStyleDeclaration(&style, declaration)
	}
	return style
}

func applyHTMLStyleDeclaration(style *richTextStyle, declaration string) {
	for part := range strings.SplitSeq(declaration, ";") {
		key, value, ok := strings.Cut(part, ":")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if index := strings.Index(value, "!"); index >= 0 {
			value = strings.TrimSpace(value[:index])
		}
		switch key {
		case "font-weight":
			applyHTMLFontWeight(style, value)
		case "font-style":
			lower := strings.ToLower(value)
			if lower == "italic" || lower == "oblique" {
				style.Italic = true
			} else if lower == "normal" {
				style.Italic = false
			}
		case "text-decoration", "text-decoration-line":
			lower := strings.ToLower(value)
			if strings.Contains(lower, "none") {
				style.Underline, style.Strike = false, false
			}
			if strings.Contains(lower, "underline") {
				style.Underline = true
			}
			if strings.Contains(lower, "line-through") {
				style.Strike = true
			}
		case "color":
			if parsed, ok := richParseColor(value); ok {
				style.Color = parsed
			}
		case "background", "background-color":
			if parsed, ok := htmlBackgroundColor(value); ok {
				style.Background = parsed
				style.Mark = false
			}
		case "font-size":
			base := style.FontSize
			if base <= 0 {
				base = previewTextFontSize
			}
			if size, ok := parseHTMLFontSize(value, base); ok {
				style.FontSize = size
			}
		case "font-family":
			if isMonospaceFontFamily(value) {
				style.Monospace = true
			}
		}
	}
}

func applyHTMLFontWeight(style *richTextStyle, value string) {
	lower := strings.ToLower(value)
	switch lower {
	case "bold", "bolder":
		style.Bold = true
	case "normal", "lighter":
		style.Bold = false
	default:
		if weight, err := strconv.Atoi(lower); err == nil {
			style.Bold = weight >= 600
		}
	}
}

func htmlBackgroundColor(value string) (core.Color, bool) {
	if parsed, ok := richParseColor(value); ok {
		return parsed, true
	}
	for field := range strings.FieldsSeq(value) {
		if parsed, ok := richParseColor(field); ok {
			return parsed, true
		}
	}
	return 0, false
}

func parseHTMLFontSize(value string, base float64) (float64, bool) {
	lower := strings.ToLower(strings.TrimSpace(value))
	var unit string
	switch {
	case strings.HasSuffix(lower, "px"):
		unit = "px"
	case strings.HasSuffix(lower, "pt"):
		unit = "pt"
	case strings.HasSuffix(lower, "em"):
		unit = "em"
	case strings.HasSuffix(lower, "%"):
		unit = "%"
	default:
		return 0, false
	}
	number, err := strconv.ParseFloat(strings.TrimSpace(lower[:len(lower)-len(unit)]), 64)
	if err != nil {
		return 0, false
	}
	var size float64
	switch unit {
	case "px":
		size = number
	case "pt":
		size = number * 4 / 3
	case "em":
		size = number * base
	case "%":
		size = number / 100 * base
	}
	if size < 9 || size > 32 {
		return 0, false
	}
	return size, true
}

var monospaceFontFamilies = [...]string{
	"monospace", "mono", "courier", "consolas", "menlo", "monaco", "lucida console",
}

func isMonospaceFontFamily(value string) bool {
	lower := strings.ToLower(value)
	for _, family := range monospaceFontFamilies {
		if strings.Contains(lower, family) {
			return true
		}
	}
	return false
}
