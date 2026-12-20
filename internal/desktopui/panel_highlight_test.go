package desktopui

import (
	"strings"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestHighlightMatcherEqualityIgnoresCaseOnlyChanges(t *testing.T) {
	first := compileHighlightQuery("Hello WORLD")
	second := compileHighlightQuery("hello world")
	if !equalHighlightMatchers(first, second) {
		t.Fatal("case-only query change should keep the compiled matcher")
	}
	if equalHighlightMatchers(first, compileHighlightQuery("hello")) {
		t.Fatal("different query tokens should replace the compiled matcher")
	}
	if !equalHighlightMatchers(nil, nil) || equalHighlightMatchers(first, nil) {
		t.Fatal("empty matchers should only equal other empty matchers")
	}
}

func TestHighlightTokensDedupesAndSplits(t *testing.T) {
	tokens := highlightTokens("  Hello   hello WORLD  ")
	if len(tokens) != 2 {
		t.Fatalf("tokens = %#v, want 2 unique tokens", tokens)
	}
	if tokens[0] != "Hello" || tokens[1] != "WORLD" {
		t.Fatalf("tokens = %#v", tokens)
	}
	if got := highlightTokens("   "); got != nil {
		t.Fatalf("blank query tokens = %#v, want nil", got)
	}
}

func TestHighlightRanges(t *testing.T) {
	tests := []struct {
		name   string
		text   string
		tokens []string
		want   [][2]int
	}{
		{
			name:   "case insensitive",
			text:   "Hello World",
			tokens: []string{"WORLD"},
			want:   [][2]int{{6, 11}},
		},
		{
			name:   "all occurrences",
			text:   "ab AB ab",
			tokens: []string{"ab"},
			want:   [][2]int{{0, 2}, {3, 5}, {6, 8}},
		},
		{
			name:   "multiple tokens merge into one run",
			text:   "abc",
			tokens: []string{"ab", "bc"},
			want:   [][2]int{{0, 3}},
		},
		{
			name:   "cjk rune offsets",
			text:   "你好世界",
			tokens: []string{"世界"},
			want:   [][2]int{{2, 4}},
		},
		{
			name:   "emoji counts as one rune",
			text:   "a😀b",
			tokens: []string{"b"},
			want:   [][2]int{{2, 3}},
		},
		{
			name:   "overlapping occurrences of one token",
			text:   "ababa",
			tokens: []string{"aba"},
			want:   [][2]int{{0, 5}},
		},
		{
			name:   "case mapping changes width",
			text:   "K😀𐐀k",
			tokens: []string{"k", "𐐨"},
			want:   [][2]int{{0, 1}, {2, 4}},
		},
		{
			name:   "empty tokens are ignored",
			text:   "hello",
			tokens: []string{""},
			want:   nil,
		},
		{
			name:   "no match",
			text:   "hello",
			tokens: []string{"zzz"},
			want:   nil,
		},
		{
			name:   "token longer than text",
			text:   "hi",
			tokens: []string{"hello"},
			want:   nil,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := highlightRanges(tc.text, tc.tokens)
			if len(got) != len(tc.want) {
				t.Fatalf("ranges = %#v, want %#v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("range[%d] = %#v, want %#v", i, got[i], tc.want[i])
				}
			}
		})
	}
}

func TestHighlightedSpansPaintMatchesAndKeepFullText(t *testing.T) {
	spans := highlightedSpans("Hello World", []string{"World"}, false)
	if len(spans) == 0 {
		t.Fatal("highlightedSpans returned no spans")
	}
	var text strings.Builder
	highlighted := 0
	for _, span := range spans {
		text.WriteString(span.Content)
		if span.Style.Background != 0 {
			highlighted++
			if span.Content != "World" {
				t.Fatalf("highlighted content = %q, want World", span.Content)
			}
			if span.Style.Background != core.RGB(highlightBackgroundLight) {
				t.Fatalf("light background = %#x", span.Style.Background)
			}
			if span.Style.Color != core.RGB(highlightForeground) {
				t.Fatalf("highlight ink = %#x", span.Style.Color)
			}
		}
	}
	if text.String() != "Hello World" {
		t.Fatalf("spans text = %q, want full label", text.String())
	}
	if highlighted != 1 {
		t.Fatalf("highlighted spans = %d, want 1", highlighted)
	}
	if got := highlightedSpans("Hello", []string{"zzz"}, false); got != nil {
		t.Fatalf("no-match spans = %#v, want nil", got)
	}
	dark := highlightedSpans("Hello World", []string{"World"}, true)
	for _, span := range dark {
		if span.Style.Background != 0 && span.Style.Background != core.RGB(highlightBackgroundDark) {
			t.Fatalf("dark background = %#x", span.Style.Background)
		}
	}
}

func highlightAt(app *nsgotest.App, selector, match string) (background, ink core.Color, ok bool) {
	views := app.Query(selector)
	if len(views) != 1 {
		return 0, 0, false
	}
	view := views[0]
	at := strings.Index(view.Text, match)
	if at < 0 {
		return 0, 0, false
	}
	for _, span := range view.Spans {
		if at >= span.Start && at < span.End {
			return span.Background.Color, span.Style.Color, true
		}
	}
	return 0, 0, true
}

func TestPanelSearchHighlightsRowKeywords(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{{
		ID: "one", Kind: "text", Title: "Hello World", CreatedAt: time.Now(),
	}}}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Hello World", 2*time.Second)

	app.Type("id:history-search", "world")
	app.WaitUntil(2*time.Second, func() bool {
		bg, _, ok := highlightAt(app, "text:Hello World", "World")
		return ok && bg == core.RGB(highlightBackgroundLight)
	})
	background, ink, _ := highlightAt(app, "text:Hello World", "World")
	if background != core.RGB(highlightBackgroundLight) {
		t.Fatalf("matched background = %#x", background)
	}
	if ink != core.RGB(highlightForeground) {
		t.Fatalf("matched ink = %#x", ink)
	}
	unmatched, _, _ := highlightAt(app, "text:Hello World", "Hello")
	if unmatched != 0 {
		t.Fatalf("unmatched background = %#x, want none", unmatched)
	}

	app.Press("id:history-search-clear")
	app.WaitUntil(2*time.Second, func() bool {
		bg, _, ok := highlightAt(app, "text:Hello World", "World")
		return ok && bg == 0
	})
}

func TestPanelSearchHighlightsFileNames(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{{
		ID: "files", Kind: "files", Title: "report.pdf", CreatedAt: time.Now(),
		Files: []presentation.HistoryFile{{Name: "report.pdf"}},
	}}}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:report.pdf", 2*time.Second)

	app.Type("id:history-search", "report")
	app.WaitUntil(2*time.Second, func() bool {
		views := app.Query("text:report.pdf")
		if len(views) != 1 {
			return false
		}
		bg, _, ok := highlightAt(app, "text:report.pdf", "report")
		return ok && bg == core.RGB(highlightBackgroundLight)
	})
}

func TestHighlightASCIISpansMatchRunePath(t *testing.T) {
	tests := []struct {
		text   string
		tokens []string
	}{
		{text: "Hello World", tokens: []string{"WORLD"}},
		{text: "ababa", tokens: []string{"aba"}},
		{text: "abc", tokens: []string{"ab", "bc"}},
		{text: "EcoPaste clipboard manager", tokens: []string{"eco", "paste", "manager"}},
		{text: "no match here", tokens: []string{"zzz"}},
	}
	for _, tc := range tests {
		matcher := newHighlightMatcher(tc.tokens)
		if matcher == nil || !matcher.asciiOnly {
			t.Fatalf("matcher for %q should use the ASCII fast path", tc.tokens)
		}
		got := matcher.spans(tc.text, false)
		fallback := *matcher
		fallback.asciiOnly = false
		want := fallback.spans(tc.text, false)
		if len(got) != len(want) {
			t.Fatalf("spans(%q) = %d spans, rune path = %d", tc.text, len(got), len(want))
		}
		for i := range got {
			if got[i].Content != want[i].Content ||
				got[i].Style.Background != want[i].Style.Background ||
				got[i].Style.Color != want[i].Style.Color ||
				got[i].Style.CornerRadius != want[i].Style.CornerRadius {
				t.Fatalf("span[%d] = %#v, rune path = %#v", i, got[i], want[i])
			}
		}
	}
}

func TestHighlightUnicodeSpansMatchRunePath(t *testing.T) {
	tests := []struct {
		text   string
		tokens []string
	}{
		{text: "复制的文本内容可以通过搜索关键词高亮显示", tokens: []string{"搜索"}},
		{text: "Hello 世界 Hello", tokens: []string{"hello", "世界"}},
		{text: "K😀𐐀k", tokens: []string{"k", "𐐨"}},
		{text: "abab世界ababa", tokens: []string{"aba"}},
		{text: "坏\xff字节", tokens: []string{"坏"}},
	}
	for _, tc := range tests {
		matcher := newHighlightMatcher(tc.tokens)
		got := matcher.spans(tc.text, false)
		want := runeHighlightSpans(tc.text, matcher, false)
		if len(got) != len(want) {
			t.Fatalf("spans(%q) = %d spans, rune path = %d", tc.text, len(got), len(want))
		}
		for i := range got {
			if got[i].Content != want[i].Content ||
				got[i].Style.Background != want[i].Style.Background ||
				got[i].Style.Color != want[i].Style.Color ||
				got[i].Style.CornerRadius != want[i].Style.CornerRadius {
				t.Fatalf("span[%d] = %#v, rune path = %#v", i, got[i], want[i])
			}
		}
	}
}

func runeHighlightSpans(text string, matcher *highlightMatcher, dark bool) []core.Span {
	runes := []rune(text)
	ranges := matcher.rangesInRunes(runes)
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

func BenchmarkHighlightSpans(b *testing.B) {
	cases := []struct {
		name   string
		text   string
		tokens []string
	}{
		{name: "ascii-single", text: "EcoPaste clipboard manager keeps copied text searchable", tokens: []string{"paste"}},
		{name: "ascii-multiple", text: "EcoPaste clipboard manager keeps copied text searchable", tokens: []string{"eco", "manager", "text"}},
		{name: "unicode", text: "复制的文本内容可以通过搜索关键词高亮显示", tokens: []string{"搜索"}},
	}
	for _, tc := range cases {
		matcher := newHighlightMatcher(tc.tokens)
		b.Run(tc.name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				if matcher.spans(tc.text, false) == nil {
					b.Fatal("expected matching spans")
				}
			}
		})
	}
}
