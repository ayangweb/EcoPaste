package logging

import (
	"io"
	"strings"
	"testing"
)

func BenchmarkAsyncWriter(b *testing.B) {
	for _, size := range []struct {
		name string
		text int
	}{
		{"256B", 256},
		{"64KiB", 64 * 1024},
	} {
		data := []byte(`{"level":"INFO","msg":"` + strings.Repeat("x", size.text) + `"}`)
		b.Run("queued/"+size.name, func(b *testing.B) {
			writer := writerWithoutWorker(1, io.Discard)
			b.ReportAllocs()
			for b.Loop() {
				writer.Write(data)
				<-writer.queue
			}
		})
		b.Run("saturated/"+size.name, func(b *testing.B) {
			writer := writerWithoutWorker(1, io.Discard)
			writer.queue <- []byte("busy")
			b.ReportAllocs()
			for b.Loop() {
				writer.Write(data)
			}
		})
		b.Run("pending-warning/"+size.name, func(b *testing.B) {
			writer := writerWithoutWorker(1, io.Discard)
			writer.dropped = 1
			b.ReportAllocs()
			for b.Loop() {
				writer.Write(data)
				<-writer.queue
			}
		})
	}
}
