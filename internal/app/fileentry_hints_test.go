package app

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestDescribeFileEntriesLimitedTypeHints(t *testing.T) {
	root := t.TempDir()
	paths := make([]string, 66)
	for index := range paths {
		paths[index] = filepath.Join(root, strconv.Itoa(index))
	}
	hint := func(value string) *string { return &value }
	preview := make([]bool, filePreviewEntryLimit)
	preview[len(preview)-1] = true
	tail := strings.Repeat("f,d,", 2500)
	for _, test := range []struct {
		name  string
		paths int
		limit int
		hints *string
		dirs  []bool
	}{
		{"one", 66, 1, hint("d," + tail), []bool{true}},
		{"five", 66, 5, hint("f,d,f,f,d," + tail), []bool{false, true, false, false, true}},
		{"preview", 66, filePreviewEntryLimit, hint(strings.Repeat("f,", filePreviewEntryLimit-1) + "d," + tail), preview},
		{"nil", 3, 3, nil, []bool{false, false, false}},
		{"empty", 3, 3, hint(""), []bool{false, false, false}},
		{"short", 3, 3, hint("d"), []bool{true, false, false}},
		{"empty-segment", 3, 3, hint("d,,d,"), []bool{true, false, true}},
		{"invalid-utf8", 3, 3, hint("d,\xff,d"), []bool{true, false, true}},
		{"limited-nil", 66, 3, nil, []bool{false, false, false}},
		{"limited-empty", 66, 3, hint(""), []bool{false, false, false}},
		{"limited-short", 66, 3, hint("d"), []bool{true, false, false}},
		{"limited-empty-segment", 66, 3, hint("d,,d,"), []bool{true, false, true}},
		{"limited-invalid-utf8", 66, 3, hint("d,\xff,d"), []bool{true, false, true}},
		{"unlimited", 3, 0, hint("d,f,d," + tail), []bool{true, false, true}},
		{"negative-limit", 3, -1, hint("d,f,d," + tail), []bool{true, false, true}},
		{"large-limit", 3, 100, hint("d,f,d," + tail), []bool{true, false, true}},
		{"no-paths", 0, 0, hint(tail), nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			entries := describeFileEntries(paths[:test.paths], test.hints, test.limit)
			if len(entries) != len(test.dirs) {
				t.Fatalf("entries = %d, want %d", len(entries), len(test.dirs))
			}
			for index, entry := range entries {
				if entry.Exists || entry.IsDir != test.dirs[index] {
					t.Errorf("entry %d: exists=%t, directory=%t; want missing, directory=%t", index, entry.Exists, entry.IsDir, test.dirs[index])
				}
			}
		})
	}
}

func TestDescribeFileEntriesTypeHintsKeepOriginalIndices(t *testing.T) {
	root := t.TempDir()
	file, folder := filepath.Join(root, "file"), filepath.Join(root, "folder")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	paths := []string{file, folder, filepath.Join(root, "missing-folder"), filepath.Join(root, "missing-file"), filepath.Join(root, "undisplayed")}
	types := "d,f,d,f," + strings.Repeat("d,", 10000)
	entries := describeFileEntries(paths, &types, 4)
	wantDirs := []bool{false, true, true, false}
	if len(entries) != len(wantDirs) {
		t.Fatalf("entries = %d, want %d", len(entries), len(wantDirs))
	}
	for index, entry := range entries {
		if entry.Exists != (index < 2) || entry.IsDir != wantDirs[index] {
			t.Errorf("entry %d: exists=%t, directory=%t", index, entry.Exists, entry.IsDir)
		}
	}
}

func BenchmarkDescribeFileEntriesLimited(b *testing.B) {
	root := b.TempDir()
	existing := filepath.Join(root, "existing")
	if err := os.WriteFile(existing, nil, 0o600); err != nil {
		b.Fatal(err)
	}
	missing, present := make([]string, 10000), make([]string, 10000)
	for index := range missing {
		missing[index] = filepath.Join(root, "missing", strconv.Itoa(index))
		present[index] = existing
	}
	types := strings.TrimSuffix(strings.Repeat("f,d,", 5000), ",")
	for _, scenario := range []struct {
		name  string
		paths []string
	}{
		{"missing", missing},
		{"existing", present},
	} {
		for _, limit := range []int{5, filePreviewEntryLimit} {
			b.Run(scenario.name+"/limit"+strconv.Itoa(limit), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					describeFileEntries(scenario.paths, &types, limit)
				}
			})
		}
	}
}
