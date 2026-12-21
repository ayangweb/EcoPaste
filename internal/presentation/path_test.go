package presentation

import "testing"

func TestPathValueUnquotesCopiedPaths(t *testing.T) {
	for _, test := range []struct {
		in   string
		want string
	}{
		{in: `  "C:\Users\demo\file.txt"  `, want: `C:\Users\demo\file.txt`},
		{in: `"C:\Users\demo\file.txt"`, want: `C:\Users\demo\file.txt`},
		{in: ` C:\Users\demo\file.txt `, want: `C:\Users\demo\file.txt`},
		{in: `""`, want: ``},
		{in: `"C:\only-one`, want: `"C:\only-one`},
	} {
		if got := PathValue(test.in); got != test.want {
			t.Fatalf("PathValue(%q) = %q, want %q", test.in, got, test.want)
		}
	}
}
