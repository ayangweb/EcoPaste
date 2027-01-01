package presentation

import (
	"strings"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestRelativeTimeBuckets(t *testing.T) {
	now := time.Date(2026, 11, 13, 12, 0, 0, 0, time.Local)
	cases := []struct {
		then time.Time
		want string
	}{
		{now.Add(-20 * time.Second), "刚刚"},
		{now.Add(-8 * time.Minute), "8 分钟前"},
		{now.Add(-3 * time.Hour), "3 小时前"},
		{now.Add(-30 * time.Hour), "昨天"},
		{now.Add(-4 * 24 * time.Hour), "4 天前"},
		{time.Date(2026, 10, 1, 9, 0, 0, 0, time.Local), "10-01"},
	}
	for _, tc := range cases {
		if got := RelativeTime(now, tc.then); got != tc.want {
			t.Errorf("RelativeTime(%v) = %q, want %q", tc.then, got, tc.want)
		}
	}
}

func TestHistoryRowUsesAbsoluteTimeFormat(t *testing.T) {
	created := time.Date(2026, 3, 4, 5, 6, 7, 0, time.Local)
	_, offset := created.Zone()
	label := TypeName("text", "")
	for _, tc := range []struct {
		name    string
		created time.Time
		want    string
	}{
		{"local time", created, label + " · 2026-03-04 05:06:07"},
		{"different time zone", created.In(time.FixedZone("other", offset+3600)), label + " · 2026-03-04 05:06:07"},
		{"zero timestamp", time.Time{}, label},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := HistoryRowAt(HistoryItem{
				ID:         "1",
				Kind:       "text",
				Title:      "hello",
				CreatedAt:  tc.created,
				TimeFormat: settings.TimeFormatAbsolute,
			}, created.Add(time.Minute))
			if row.Detail != tc.want {
				t.Errorf("detail = %q, want %q", row.Detail, tc.want)
			}
		})
	}
}

func TestHistoryRowIncludesMetadata(t *testing.T) {
	row := historyRow(HistoryItem{
		ID:            "1",
		Kind:          "text",
		Title:         "hello",
		SourceApp:     "Safari",
		SourceAppIcon: "/tmp/safari.png",
		CreatedAt:     time.Now().Add(-2 * time.Minute),
		Note:          "greeting",
		Favorite:      true,
		Pinned:        true,
	})
	if row.Title != "hello" || row.Detail != "文本 · 2 分钟前" {
		t.Errorf("row = %+v", row)
	}
	if row.SourceIconPath != "/tmp/safari.png" {
		t.Errorf("source icon = %q", row.SourceIconPath)
	}
	if row.Note != "greeting" {
		t.Errorf("note = %q", row.Note)
	}
}

func TestHistoryRowSplitsTextPreview(t *testing.T) {
	row := historyRow(HistoryItem{
		ID:    "1",
		Kind:  "text",
		Title: "first line\nsecond line\nthird line",
	})
	if row.Title != "first line" || row.Preview != "second line\nthird line" {
		t.Errorf("title = %q, preview = %q", row.Title, row.Preview)
	}
	if row.Detail != "文本" {
		t.Errorf("detail = %q", row.Detail)
	}

	single := historyRow(HistoryItem{ID: "2", Kind: "text", Title: "single line"})
	if single.Title != "single line" || single.Preview != "" {
		t.Errorf("single title = %q, preview = %q", single.Title, single.Preview)
	}
}

// historyRow builds one row at the current time. Production reads rows
// through historyRows, which shares one clock for a page.
func historyRow(item HistoryItem) HistoryRow {
	return HistoryRowAt(item, time.Now())
}

func TestHistoryRowTitlePreviewSpacing(t *testing.T) {
	cases := []struct {
		name, title, wantTitle, wantPreview string
	}{
		{"leading whitespace", " \n body ", "body", ""},
		{"blank body", "first\n \n", "first", ""},
		{"trimmed body", " first \n second ", "first", "second"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotTitle, gotPreview := HistoryRowTitlePreview(HistoryItem{Kind: "text", Title: tc.title})
			if gotTitle != tc.wantTitle || gotPreview != tc.wantPreview {
				t.Errorf("HistoryRowTitlePreview() = %q, %q; want %q, %q",
					gotTitle, gotPreview, tc.wantTitle, tc.wantPreview)
			}
		})
	}
}

func TestHistoryRowMakesWhitespaceOnlyTextVisible(t *testing.T) {
	for _, test := range []struct {
		name, text, want string
	}{
		{"space", " ", "␠"},
		{"tab", "\t", "␉"},
		{"newline", "\n", "␊"},
		{"CRLF", "\r\n", "␍␊"},
		{"mixed", " \t\n\r\v\f", "␠␉␊␍␋␌"},
		{"unicode", "\u0085\u00a0\u2003\u2028\u2029\u3000", `\u0085\u00a0\u2003\u2028\u2029\u3000`},
		{"literal escapes", `a[\n\t]a`, `a[\n\t]a`},
		{"ordinary text", " \t body \n", "body"},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, note := range []string{"", "note"} {
				row := historyRow(HistoryItem{Kind: "text", Title: test.text, Note: note})
				if row.Title != test.want || row.Preview != "" || row.Note != note {
					t.Errorf("row = %+v, want title %q with note %q", row, test.want, note)
				}
			}
		})
	}
}

func BenchmarkHistoryRowTitlePreview(b *testing.B) {
	items := []HistoryItem{
		{Kind: "text", Title: "A short copied title"},
		{Kind: "text", Title: "A headline\nwith a preview body\nand another line"},
	}
	b.ReportAllocs()
	for range b.N {
		for _, item := range items {
			HistoryRowTitlePreview(item)
		}
	}
}

func TestFileTitleLimitsNames(t *testing.T) {
	got := FileTitle([]string{"/tmp/a.txt", "/tmp/b.txt", "/tmp/c.txt"}, 2)
	if got != "a.txt、b.txt 等 3 项" {
		t.Errorf("title = %q", got)
	}
}

func TestHistoryRowDetailOmitsFileSummary(t *testing.T) {
	row := historyRow(HistoryItem{
		ID:          "1",
		Kind:        "files",
		Title:       "report.pdf",
		FileSummary: "PDF · 2.0 KB",
		CreatedAt:   time.Now(),
	})
	if row.Detail != "文件 · 刚刚" {
		t.Errorf("detail = %q", row.Detail)
	}
}

func TestHistoryRowTypeLabels(t *testing.T) {
	cases := []struct {
		kind, subKind, want string
	}{
		{"text", "", "文本"},
		{"text", "html", "HTML"},
		{"text", "rtf", "RTF"},
		{"text", "url", "链接"},
		{"text", "email", "邮箱"},
		{"text", "color", "颜色"},
		{"text", "path", "路径"},
		{"image", "", "图片"},
		{"files", "", "文件"},
	}
	for _, tc := range cases {
		row := historyRow(HistoryItem{Kind: tc.kind, SubKind: tc.subKind, Title: "content"})
		if !strings.HasPrefix(row.Detail, tc.want) {
			t.Errorf("type label for %s/%s = %q, want prefix %q",
				tc.kind, tc.subKind, row.Detail, tc.want)
		}
	}
}

func TestHistoryPresentationFollowsLanguage(t *testing.T) {
	i18n.SetLanguage("en-US")
	t.Cleanup(func() { i18n.SetLanguage("zh-CN") })

	row := historyRow(HistoryItem{
		ID:        "1",
		Kind:      "text",
		Title:     "hello",
		CreatedAt: time.Now(),
		Pinned:    true,
	})
	if row.Detail != "Text · Just now" {
		t.Errorf("detail = %q", row.Detail)
	}
	if got := FileTitle([]string{"/tmp/a.txt", "/tmp/b.txt", "/tmp/c.txt"}, 2); got != "a.txt, b.txt … (3 total)" {
		t.Errorf("file title = %q", got)
	}
}

func TestHideAfterActionRespectsPinnedPanel(t *testing.T) {
	if HideAfterAction(false, true) != true {
		t.Error("unpinned panel ignored hide request")
	}
	if HideAfterAction(true, true) {
		t.Error("pinned panel hid after action")
	}
	if HideAfterAction(false, false) {
		t.Error("hide request was invented")
	}
}

func TestOpenBehaviorResetsView(t *testing.T) {
	if !(HistoryOpenBehavior{}).ResetsView() {
		t.Error("empty behavior should reset the view")
	}
	if (HistoryOpenBehavior{Filter: "preserve", GroupID: "preserve"}).ResetsView() {
		t.Error("preserve behavior should keep the view")
	}
}

func TestOpenSelectionAppliesCategoryAndGroup(t *testing.T) {
	cases := []struct {
		name    string
		opening HistoryOpenBehavior
		filter  string
		group   string
		want    [2]string
	}{
		{"category only", HistoryOpenBehavior{Filter: "image", GroupID: "preserve"}, "", "", [2]string{"image", ""}},
		{"all groups keeps category", HistoryOpenBehavior{Filter: "image", GroupID: ""}, "", "work", [2]string{"image", ""}},
		{"group keeps category", HistoryOpenBehavior{Filter: "image", GroupID: "work"}, "", "", [2]string{"image", "work"}},
		{"all groups clears group", HistoryOpenBehavior{Filter: "preserve", GroupID: ""}, "text", "work", [2]string{"text", ""}},
		{"preserve keeps both", HistoryOpenBehavior{Filter: "preserve", GroupID: "preserve"}, "files", "work", [2]string{"files", "work"}},
		{"all category clears filter", HistoryOpenBehavior{Filter: "", GroupID: "preserve"}, "image", "", [2]string{"", ""}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			filter, group := OpenSelection(tc.opening, tc.filter, tc.group)
			if [2]string{filter, group} != tc.want {
				t.Errorf("open selection = %q, %q; want %q, %q", filter, group, tc.want[0], tc.want[1])
			}
		})
	}
}
