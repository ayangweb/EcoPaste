package backup

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func BenchmarkWriteEncrypted(b *testing.B) {
	for _, size := range []int{8 * 1024 * 1024, 64 * 1024 * 1024} {
		b.Run(fmt.Sprintf("MiB%d", size/(1024*1024)), func(b *testing.B) {
			path := filepath.Join(b.TempDir(), "payload.zip")
			if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
				b.Fatal(err)
			}
			ctx := context.Background()
			b.SetBytes(int64(size))
			b.ReportAllocs()
			for b.Loop() {
				if err := writeEncrypted(ctx, io.Discard, path, "synthetic benchmark password"); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
