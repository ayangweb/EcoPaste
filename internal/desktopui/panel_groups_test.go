package desktopui

import "testing"

func TestGroupCapsuleLabel(t *testing.T) {
	for _, test := range []struct {
		name string
		in   string
		want string
	}{
		{name: "short", in: "  work  ", want: "work"},
		{name: "max", in: "1234567890", want: "1234567890"},
		{name: "truncated ascii", in: "12345678901", want: "123456789…"},
		{name: "truncated unicode", in: "一二三四五六七八九十十一", want: "一二三四五六七八九…"},
		{name: "blank", in: "   ", want: ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := groupCapsuleLabel(test.in); got != test.want {
				t.Fatalf("groupCapsuleLabel(%q) = %q, want %q", test.in, got, test.want)
			}
		})
	}
}
