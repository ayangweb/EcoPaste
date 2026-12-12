package backup

import (
	"context"
	"io"
)

// writeOnly prevents file ReaderFrom methods from bypassing a shared copy buffer.
type writeOnly struct{ io.Writer }

// contextReader keeps io.Copy from bypassing cancellation through a file's
// WriterTo implementation, and checks between compression/copy buffers.
type contextReader struct {
	ctx    context.Context
	source io.Reader
}

func (r contextReader) Read(buffer []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.source.Read(buffer[:min(len(buffer), 32*1024)])
}
