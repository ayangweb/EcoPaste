package storage

import "testing"

func BenchmarkResolvePaths(b *testing.B) {
	for _, location := range []string{"default", "custom"} {
		b.Run(location, func(b *testing.B) {
			base := b.TempDir()
			if location == "custom" {
				if err := SetRoot(base, Dev, b.TempDir()); err != nil {
					b.Fatal(err)
				}
			}
			paths, err := Resolve(base, Dev)
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				resolved, err := Resolve(base, Dev)
				if err != nil || resolved.Root != paths.Root {
					b.Fatalf("resolve error = %v, want root %q", err, paths.Root)
				}
			}
		})
	}
}
