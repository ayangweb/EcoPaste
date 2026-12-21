package presentation

import "testing"

func TestFormatBytes(t *testing.T) {
	cases := map[int64]string{
		512:                    "512 B",
		2048:                   "2.0 KB",
		1536 * 1024:            "1.5 MB",
		3 * 1024 * 1024 * 1024: "3.0 GB",
	}
	for size, want := range cases {
		if got := FormatBytes(size); got != want {
			t.Errorf("FormatBytes(%d) = %q, want %q", size, got, want)
		}
	}
}

func TestTruncateRunes(t *testing.T) {
	cases := []struct {
		text  string
		limit int
		want  string
	}{
		{"hello", 5, "hello"},
		{"hello", 10, "hello"},
		{"你好世界", 2, "你好"},
		{"a😀b", 2, "a😀"},
		{"hello", 0, ""},
		{"", 3, ""},
		{"\xffabc", 1, string([]rune("\xffabc")[:1])},
		{"ab\xffcd", 3, string([]rune("ab\xffcd")[:3])},
	}
	for _, tc := range cases {
		if got := TruncateRunes(tc.text, tc.limit); got != tc.want {
			t.Errorf("TruncateRunes(%q, %d) = %q, want %q", tc.text, tc.limit, got, tc.want)
		}
	}
}
