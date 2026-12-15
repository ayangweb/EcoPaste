package clipboard

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestDecodeFilesPreservesPaths(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
		want    []string
	}{
		{name: "empty"},
		{name: "only separators", content: "\n\n\n"},
		{name: "single path", content: "/tmp/file", want: []string{"/tmp/file"}},
		{name: "multiple paths", content: "/tmp/a\n/tmp/b", want: []string{"/tmp/a", "/tmp/b"}},
		{name: "empty lines", content: "\n/tmp/a\n\n/tmp/b\n", want: []string{"/tmp/a", "/tmp/b"}},
		{name: "whitespace", content: " /tmp/a \n\t\n/tmp/b\r", want: []string{" /tmp/a ", "\t", "/tmp/b\r"}},
		{name: "unicode", content: "/tmp/文件\n/tmp/🙂", want: []string{"/tmp/文件", "/tmp/🙂"}},
		{name: "invalid UTF-8", content: "/tmp/\xff\n\xfe", want: []string{"/tmp/\xff", "\xfe"}},
		{name: "duplicate paths", content: "/tmp/a\n/tmp/a", want: []string{"/tmp/a", "/tmp/a"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := DecodeFiles(tc.content); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("DecodeFiles(%q) = %q, want %q", tc.content, got, tc.want)
			}
		})
	}
}

func TestDecodeFilesMatchesReference(t *testing.T) {
	for _, line := range []string{"", "/tmp/file", " ", "/tmp/文件", "\xff", "\r"} {
		for _, prefix := range []string{"", "\n", "\n\n"} {
			for _, middle := range []string{"\n", "\n\n", "\n\n\n"} {
				for _, suffix := range []string{"", "\n", "\n\n"} {
					content := prefix + line + middle + "/tmp/other" + suffix
					if got, want := DecodeFiles(content), referenceDecodeFiles(content); !reflect.DeepEqual(got, want) {
						t.Fatalf("DecodeFiles(%q) = %q, want %q", content, got, want)
					}
				}
			}
		}
	}
}

func TestDecodeFilesDiscardsEmptySlots(t *testing.T) {
	for _, separators := range []int{2, 64, 65536} {
		content := "/tmp/a" + strings.Repeat("\n", separators) + "/tmp/b"
		got := DecodeFiles(content)
		if want := []string{"/tmp/a", "/tmp/b"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("%d separators: got %q, want %q", separators, got, want)
		}
		if cap(got) > 2*len(got) {
			t.Errorf("%d separators: retained %d slots for %d paths", separators, cap(got), len(got))
		}
	}
}

func referenceDecodeFiles(content string) []string {
	var paths []string
	for _, line := range strings.Split(content, "\n") {
		if line != "" {
			paths = append(paths, line)
		}
	}
	return paths
}

func BenchmarkDecodeFiles(b *testing.B) {
	for _, count := range []int{1, 3, 100, 1000} {
		b.Run(fmt.Sprintf("paths=%d", count), func(b *testing.B) {
			content := strings.TrimSuffix(strings.Repeat("/tmp/selected file\n", count), "\n")
			b.ReportAllocs()
			for b.Loop() {
				if got := DecodeFiles(content); len(got) != count {
					b.Fatalf("decoded %d paths, want %d", len(got), count)
				}
			}
		})
	}
}
