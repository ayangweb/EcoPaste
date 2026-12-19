package plugin

import "testing"

func TestParseVersion(t *testing.T) {
	valid := map[string]Version{
		"0.1.0":        {Minor: 1},
		"1.2.3":        {Major: 1, Minor: 2, Patch: 3},
		"1.2.3-beta.1": {Major: 1, Minor: 2, Patch: 3, Pre: []string{"beta", "1"}},
		"1.2.3+meta":   {Major: 1, Minor: 2, Patch: 3, Build: "meta"},
		"10.20.30":     {Major: 10, Minor: 20, Patch: 30},
	}
	for input, want := range valid {
		got, err := ParseVersion(input)
		if err != nil {
			t.Errorf("ParseVersion(%q): %v", input, err)
			continue
		}
		if got.Major != want.Major || got.Minor != want.Minor || got.Patch != want.Patch || len(got.Pre) != len(want.Pre) {
			t.Errorf("ParseVersion(%q) = %+v, want %+v", input, got, want)
		}
	}
	for _, input := range []string{"", "1", "1.2", "v1.2.3", "1.2.3.4", "01.2.3", "1.2.3-", "1.2.3+", "1.2.x", "1.2.3-beta..1"} {
		if _, err := ParseVersion(input); err == nil {
			t.Errorf("ParseVersion(%q) succeeded, want error", input)
		}
	}
}

func TestCompareVersion(t *testing.T) {
	ordered := []string{
		"0.0.1", "0.1.0", "0.1.1", "0.2.0", "1.0.0-alpha", "1.0.0-alpha.1",
		"1.0.0-alpha.beta", "1.0.0-beta", "1.0.0-beta.2", "1.0.0-beta.11",
		"1.0.0-rc.1", "1.0.0", "1.0.1", "2.0.0",
	}
	versions := make([]Version, len(ordered))
	for i, input := range ordered {
		version, err := ParseVersion(input)
		if err != nil {
			t.Fatal(err)
		}
		versions[i] = version
	}
	for i := 0; i < len(versions); i++ {
		for j := 0; j < len(versions); j++ {
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got := Compare(versions[i], versions[j]); got != want {
				t.Errorf("Compare(%s, %s) = %d, want %d", ordered[i], ordered[j], got, want)
			}
		}
	}
	a, _ := ParseVersion("1.2.3+build1")
	b, _ := ParseVersion("1.2.3+build2")
	if Compare(a, b) != 0 {
		t.Error("build metadata must be ignored")
	}
}

func TestConstraintMatch(t *testing.T) {
	cases := []struct {
		constraint string
		version    string
		want       bool
	}{
		{"", "1.0.0", true},
		{"*", "0.0.1", true},
		{"1.2.3", "1.2.3", true},
		{"=1.2.3", "1.2.4", false},
		{">=1.0.0 <2.0.0", "1.5.0", true},
		{">=1.0.0 <2.0.0", "2.0.0", false},
		{">=1.0.0, <2.0.0", "0.9.9", false},
		{">1.0.0", "1.0.0", false},
		{"<=1.0.0", "1.0.0", true},
		{"^1.2.3", "1.9.0", true},
		{"^1.2.3", "2.0.0", false},
		{"^1.2.3", "1.2.2", false},
		{"^0.2.3", "0.2.9", true},
		{"^0.2.3", "0.3.0", false},
		{"^0.0.3", "0.0.3", true},
		{"^0.0.3", "0.0.4", false},
		{"~1.2.3", "1.2.9", true},
		{"~1.2.3", "1.3.0", false},
		{"1.0.0 || >=2.0.0", "2.1.0", true},
		{"1.0.0 || >=2.0.0", "1.5.0", false},
		{">=1.0.0 <2.0.0 || >=3.0.0", "3.0.0", true},
		{">=1.0.0 <2.0.0 || >=3.0.0", "2.5.0", false},
		{">=1.0.0", "1.0.0-beta", false},
		{">=1.0.0-beta", "1.0.0-beta", true},
	}
	for _, tc := range cases {
		constraint, err := ParseConstraint(tc.constraint)
		if err != nil {
			t.Errorf("ParseConstraint(%q): %v", tc.constraint, err)
			continue
		}
		version, err := ParseVersion(tc.version)
		if err != nil {
			t.Fatal(err)
		}
		if got := constraint.Match(version); got != tc.want {
			t.Errorf("Constraint(%q).Match(%s) = %v, want %v", tc.constraint, tc.version, got, tc.want)
		}
	}
	for _, bad := range []string{"abc", ">=", ">=" + "x", "1.2", "^", "1.0.0 ||", "|| 1.0.0"} {
		if _, err := ParseConstraint(bad); err == nil {
			t.Errorf("ParseConstraint(%q) succeeded, want error", bad)
		}
	}
}
