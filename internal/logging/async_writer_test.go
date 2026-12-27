package logging

import (
	"bytes"
	"encoding/json"
	"io"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func writerWithoutWorker(capacity int, output io.Writer) *asyncWriter {
	return &asyncWriter{queue: make(chan []byte, capacity), output: &redactingWriter{dst: output}}
}

func TestAsyncWriterCopiesQueuedBytes(t *testing.T) {
	writer := writerWithoutWorker(1, io.Discard)
	data := []byte(`{"level":"INFO","msg":"queued"}`)
	want := string(data)
	if n, err := writer.Write(data); n != len(data) || err != nil {
		t.Fatalf("Write = %d, %v", n, err)
	}
	for i := range data {
		data[i] = 'x'
	}
	if got := string(<-writer.queue); got != want {
		t.Fatalf("queued = %q, want %q", got, want)
	}
}

func TestAsyncWriterSaturationAndWarnings(t *testing.T) {
	var output bytes.Buffer
	writer := writerWithoutWorker(2, &output)
	writer.queue <- []byte("first")
	writer.queue <- []byte("second")
	secret := strings.Repeat("x", 24)
	for _, level := range []string{"INFO", "DEBUG", "WARN", "ERROR"} {
		data := []byte(`{"level":"` + level + `","msg":"password=` + secret + `"}`)
		if n, err := writer.Write(data); n != len(data) || err != nil {
			t.Fatalf("Write %s = %d, %v", level, n, err)
		}
	}
	if writer.dropped != 4 || len(writer.queue) != 2 {
		t.Fatalf("dropped = %d, queue size = %d", writer.dropped, len(writer.queue))
	}
	text := output.String()
	if strings.Contains(text, secret) || strings.Count(text, "***") != 2 {
		t.Fatalf("fallback output = %q", text)
	}
	for _, level := range []string{"INFO", "DEBUG"} {
		if strings.Contains(text, `"level":"`+level+`"`) {
			t.Fatalf("low level record reached output: %q", text)
		}
	}
	<-writer.queue
	<-writer.queue
	resumed := []byte(`{"level":"INFO","msg":"resumed"}`)
	writer.Write(resumed)
	if got := string(<-writer.queue); got != string(resumed) {
		t.Fatalf("resumed = %q", got)
	}
	var warning struct {
		Level  string
		Msg    string
		Module string
		Count  uint64
	}
	if err := json.Unmarshal(<-writer.queue, &warning); err != nil {
		t.Fatal(err)
	}
	if warning.Count != 4 || warning.Level != "WARN" || warning.Module != "logging" || warning.Msg != "dropped log records" {
		t.Fatalf("warning = %+v", warning)
	}
	if writer.dropped != 0 {
		t.Fatalf("dropped not reset: %d", writer.dropped)
	}
}

func TestAsyncWriterRetainsWarningUntilQueueHasRoom(t *testing.T) {
	writer := writerWithoutWorker(1, io.Discard)
	writer.queue <- []byte("busy")
	writer.Write([]byte(`{"level":"INFO"}`))
	<-writer.queue
	writer.Write([]byte(`{"level":"INFO","msg":"resumed"}`))
	if writer.dropped != 1 || len(writer.queue) != 1 {
		t.Fatalf("pending drops = %d, queue size = %d", writer.dropped, len(writer.queue))
	}
}

func TestAsyncWriterUnbufferedQueue(t *testing.T) {
	writer := writerWithoutWorker(0, io.Discard)
	data := []byte(`{"level":"INFO","msg":"unbuffered"}`)
	writer.Write(data)
	if writer.dropped != 1 {
		t.Fatalf("drops without receiver = %d", writer.dropped)
	}
	received := make(chan []byte, 1)
	cancel, done := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { close(cancel); <-done })
	go func() {
		defer close(done)
		select {
		case record := <-writer.queue:
			received <- record
		case <-cancel:
		}
	}()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		writer.Write(data)
		select {
		case got := <-received:
			if !bytes.Equal(got, data) {
				t.Fatalf("received = %q", got)
			}
			return
		default:
			runtime.Gosched()
		}
	}
	t.Fatal("unbuffered queue never accepted a record")
}

type blockingLogOutput struct {
	mu      sync.Mutex
	buffer  bytes.Buffer
	once    sync.Once
	started chan struct{}
	release chan struct{}
}

func (o *blockingLogOutput) Write(data []byte) (int, error) {
	o.once.Do(func() { close(o.started); <-o.release })
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buffer.Write(data)
}

type gatedLogOutput struct {
	mu      sync.Mutex
	buffer  bytes.Buffer
	calls   chan struct{}
	release chan struct{}
}

func (o *gatedLogOutput) Write(data []byte) (int, error) {
	select {
	case o.calls <- struct{}{}:
	default:
	}
	<-o.release
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buffer.Write(data)
}

func TestAsyncWriterUrgentFallbackDoesNotHoldProducerLock(t *testing.T) {
	output := &gatedLogOutput{calls: make(chan struct{}, 8), release: make(chan struct{})}
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(output.release) }) }
	writer := newAsyncWriter(1, &redactingWriter{dst: output})
	t.Cleanup(func() {
		release()
		_ = writer.close()
	})
	writer.Write([]byte(`{"level":"INFO","msg":"first"}`))
	select {
	case <-output.calls:
	case <-time.After(time.Second):
		t.Fatal("worker did not reach output")
	}
	writer.Write([]byte(`{"level":"INFO","msg":"second"}`))
	urgentDone := make(chan struct{})
	go func() {
		writer.Write([]byte(`{"level":"WARN","msg":"urgent"}`))
		close(urgentDone)
	}()
	select {
	case <-output.calls:
	case <-time.After(time.Second):
		t.Fatal("urgent record did not reach output")
	}
	producerDone := make(chan struct{})
	go func() {
		writer.Write([]byte(`{"level":"INFO","msg":"dropped"}`))
		close(producerDone)
	}()
	select {
	case <-producerDone:
	case <-time.After(time.Second):
		t.Fatal("producer blocked behind synchronous fallback write")
	}
	release()
	select {
	case <-urgentDone:
	case <-time.After(time.Second):
		t.Fatal("urgent record did not finish")
	}
}

func TestAsyncWriterCloseDrainsAndReportsDrops(t *testing.T) {
	output := &blockingLogOutput{started: make(chan struct{}), release: make(chan struct{})}
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(output.release) }) }
	writer := newAsyncWriter(2, &redactingWriter{dst: output})
	t.Cleanup(func() { release(); writer.close() })
	first := []byte("{\"level\":\"INFO\",\"msg\":\"first\"}\n")
	second := []byte("{\"level\":\"INFO\",\"msg\":\"second\"}\n")
	third := []byte("{\"level\":\"INFO\",\"msg\":\"third\"}\n")
	writer.Write(first)
	select {
	case <-output.started:
	case <-time.After(time.Second):
		t.Fatal("worker not started")
	}
	writer.Write(second)
	writer.Write(third)
	writer.Write([]byte("{\"level\":\"INFO\",\"msg\":\"dropped\"}\n"))
	closed := make(chan error, 1)
	go func() { closed <- writer.close() }()
	select {
	case err := <-closed:
		t.Fatalf("closed before drain: %v", err)
	default:
	}
	release()
	select {
	case err := <-closed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("close did not drain")
	}
	output.mu.Lock()
	got := output.buffer.String()
	output.mu.Unlock()
	if !strings.HasPrefix(got, string(first)+string(second)+string(third)) ||
		!strings.Contains(got, `"msg":"dropped log records"`) || !strings.Contains(got, `"count":1`) {
		t.Fatalf("drained output = %q", got)
	}
	writer.Write([]byte("after-close"))
	if err := writer.close(); err != nil {
		t.Fatal(err)
	}
	output.mu.Lock()
	after := output.buffer.String()
	output.mu.Unlock()
	if after != got {
		t.Fatalf("write after close changed output: %q", after)
	}
}
