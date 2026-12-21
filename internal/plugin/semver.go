package plugin

import (
	"fmt"
	"strconv"
	"strings"
)

// Version is a semantic version MAJOR.MINOR.PATCH with optional prerelease and
// build metadata. Build metadata is ignored when comparing versions.
type Version struct {
	Major int
	Minor int
	Patch int
	Pre   []string
	Build string
}

// ParseVersion parses a semantic version such as 1.2.3, 1.2.3-beta.1 or
// 1.2.3+build.5. A leading "v" is not accepted.
func ParseVersion(input string) (Version, error) {
	if input == "" {
		return Version{}, fmt.Errorf("version is empty")
	}
	core := input
	var build string
	if i := strings.IndexByte(core, '+'); i >= 0 {
		build = core[i+1:]
		core = core[:i]
		if build == "" {
			return Version{}, fmt.Errorf("invalid version %q: empty build metadata", input)
		}
	}
	var pre []string
	if i := strings.IndexByte(core, '-'); i >= 0 {
		prePart := core[i+1:]
		core = core[:i]
		if prePart == "" {
			return Version{}, fmt.Errorf("invalid version %q: empty prerelease", input)
		}
		pre = strings.Split(prePart, ".")
		for _, id := range pre {
			if id == "" || !isValidPrereleaseID(id) {
				return Version{}, fmt.Errorf("invalid version %q: bad prerelease identifier %q", input, id)
			}
		}
	}
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return Version{}, fmt.Errorf("invalid version %q: expected MAJOR.MINOR.PATCH", input)
	}
	numbers := make([]int, 3)
	for i, part := range parts {
		if part == "" || (len(part) > 1 && part[0] == '0') {
			return Version{}, fmt.Errorf("invalid version %q: bad numeric component %q", input, part)
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return Version{}, fmt.Errorf("invalid version %q: bad numeric component %q", input, part)
		}
		numbers[i] = n
	}
	return Version{Major: numbers[0], Minor: numbers[1], Patch: numbers[2], Pre: pre, Build: build}, nil
}

func isValidPrereleaseID(id string) bool {
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '-') {
			return false
		}
	}
	return true
}

// String renders the version without build metadata.
func (v Version) String() string {
	out := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	if len(v.Pre) > 0 {
		out += "-" + strings.Join(v.Pre, ".")
	}
	return out
}

// Compare returns -1, 0 or 1 when a is lower, equal or higher than b.
func Compare(a, b Version) int {
	if c := compareInt(a.Major, b.Major); c != 0 {
		return c
	}
	if c := compareInt(a.Minor, b.Minor); c != 0 {
		return c
	}
	if c := compareInt(a.Patch, b.Patch); c != 0 {
		return c
	}
	if len(a.Pre) == 0 && len(b.Pre) == 0 {
		return 0
	}
	if len(a.Pre) == 0 {
		return 1
	}
	if len(b.Pre) == 0 {
		return -1
	}
	for i := 0; i < len(a.Pre) && i < len(b.Pre); i++ {
		if c := comparePrereleaseID(a.Pre[i], b.Pre[i]); c != 0 {
			return c
		}
	}
	return compareInt(len(a.Pre), len(b.Pre))
}

func compareInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func comparePrereleaseID(a, b string) int {
	aNum, aErr := strconv.Atoi(a)
	bNum, bErr := strconv.Atoi(b)
	switch {
	case aErr == nil && bErr == nil:
		return compareInt(aNum, bNum)
	case aErr == nil:
		return -1
	case bErr == nil:
		return 1
	default:
		return strings.Compare(a, b)
	}
}

// Constraint is a parsed version requirement. Empty constraints and "*" match
// every version. Multiple comparators are combined with AND (separated by
// whitespace or commas); "||" separates OR groups.
//
// Supported operators: >=, <=, >, <, =, ^ (compatible minor) and ~ (compatible
// patch). A bare version means equality.
type Constraint struct {
	raw    string
	groups [][]comparator
}

type comparator struct {
	op      string
	version Version
}

// ParseConstraint parses a version constraint expression.
func ParseConstraint(input string) (Constraint, error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" || trimmed == "*" {
		return Constraint{raw: trimmed}, nil
	}
	orParts := strings.Split(trimmed, "||")
	groups := make([][]comparator, 0, len(orParts))
	for _, orPart := range orParts {
		orPart = strings.TrimSpace(orPart)
		if orPart == "" {
			return Constraint{}, fmt.Errorf("invalid constraint %q: empty alternative", input)
		}
		tokens := strings.Fields(strings.ReplaceAll(orPart, ",", " "))
		if len(tokens) == 0 {
			return Constraint{}, fmt.Errorf("invalid constraint %q", input)
		}
		group := make([]comparator, 0, len(tokens))
		for _, token := range tokens {
			comp, err := parseComparator(token)
			if err != nil {
				return Constraint{}, fmt.Errorf("invalid constraint %q: %w", input, err)
			}
			group = append(group, comp)
		}
		groups = append(groups, group)
	}
	return Constraint{raw: trimmed, groups: groups}, nil
}

func parseComparator(token string) (comparator, error) {
	op := "="
	rest := token
	for _, candidate := range []string{">=", "<=", ">", "<", "=", "^", "~"} {
		if strings.HasPrefix(token, candidate) {
			op = candidate
			rest = strings.TrimSpace(token[len(candidate):])
			break
		}
	}
	if rest == "" || rest == "*" {
		if op != "=" {
			return comparator{}, fmt.Errorf("operator %q requires a version", op)
		}
		return comparator{op: "*"}, nil
	}
	version, err := ParseVersion(rest)
	if err != nil {
		return comparator{}, err
	}
	return comparator{op: op, version: version}, nil
}

// Match reports whether version satisfies the constraint.
func (c Constraint) Match(version Version) bool {
	if len(c.groups) == 0 {
		return true
	}
	for _, group := range c.groups {
		matched := true
		for _, comp := range group {
			if !comp.match(version) {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

func (comp comparator) match(v Version) bool {
	switch comp.op {
	case "*":
		return true
	case "=":
		return Compare(v, comp.version) == 0
	case ">":
		return Compare(v, comp.version) > 0
	case ">=":
		return Compare(v, comp.version) >= 0
	case "<":
		return Compare(v, comp.version) < 0
	case "<=":
		return Compare(v, comp.version) <= 0
	case "^":
		if Compare(v, comp.version) < 0 {
			return false
		}
		upper := comp.version
		switch {
		case upper.Major > 0:
			upper = Version{Major: upper.Major + 1}
		case upper.Minor > 0:
			upper = Version{Minor: upper.Minor + 1}
		default:
			upper = Version{Patch: upper.Patch + 1}
		}
		return Compare(v, upper) < 0
	case "~":
		if Compare(v, comp.version) < 0 {
			return false
		}
		upper := Version{Major: comp.version.Major, Minor: comp.version.Minor + 1}
		return Compare(v, upper) < 0
	default:
		return false
	}
}

// String returns the original constraint text.
func (c Constraint) String() string { return c.raw }
