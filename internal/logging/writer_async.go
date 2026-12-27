package logging

import (
	"bytes"
	"fmt"
	"sync"
	"time"
)

type asyncWriter struct {
	queue   chan []byte
	done    chan struct{}
	output  *redactingWriter
	mu      sync.Mutex
	closed  bool
	dropped uint64
}

func newAsyncWriter(capacity int, output *redactingWriter) *asyncWriter {
	w := &asyncWriter{queue: make(chan []byte, capacity), done: make(chan struct{}), output: output}
	go func() {
		for record := range w.queue {
			_, _ = w.output.Write(record)
		}
		close(w.done)
	}()
	return w
}

func (w *asyncWriter) Write(data []byte) (int, error) {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return len(data), nil
	}
	// Producers hold mu; the worker can only free buffered queue slots.
	if cap(w.queue) == 0 || len(w.queue) < cap(w.queue) {
		copyOfData := append([]byte(nil), data...)
		select {
		case w.queue <- copyOfData:
			if w.dropped > 0 && (cap(w.queue) == 0 || len(w.queue) < cap(w.queue)) {
				select {
				case w.queue <- dropWarning(w.dropped):
					w.dropped = 0
				default:
				}
			}
			w.mu.Unlock()
			return len(data), nil
		default:
		}
	}
	w.dropped++
	urgent := bytes.Contains(data, []byte(`"level":"ERROR"`)) || bytes.Contains(data, []byte(`"level":"WARN"`))
	w.mu.Unlock()
	if urgent {
		// Write outside the producer lock so slow disks do not stall other loggers.
		_, _ = w.output.Write(data)
	}
	return len(data), nil
}

func (w *asyncWriter) close() error {
	w.mu.Lock()
	dropped := w.dropped
	w.dropped = 0
	if !w.closed {
		w.closed = true
		close(w.queue)
	}
	done := w.done
	w.mu.Unlock()
	<-done
	if dropped > 0 {
		_, _ = w.output.Write(dropWarning(dropped))
	}
	return nil
}

// dropWarning builds the structured record that reports how many log lines
// the bounded queue discarded.
func dropWarning(count uint64) []byte {
	return []byte(fmt.Sprintf("{\"time\":%q,\"level\":\"WARN\",\"msg\":\"dropped log records\",\"module\":\"logging\",\"count\":%d}\n",
		time.Now().Format(time.RFC3339Nano), count))
}
