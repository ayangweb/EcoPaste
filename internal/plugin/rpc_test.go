package plugin

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRPCConnMalformedLineClosesAndFailsCalls(t *testing.T) {
	hostInR, hostInW := io.Pipe()
	pluginOutR, pluginOutW := io.Pipe()
	defer hostInR.Close()
	defer hostInW.Close()
	defer pluginOutR.Close()
	defer pluginOutW.Close()

	closed := make(chan error, 1)
	conn := newRPCConn(pluginOutR, hostInW, nil, nil, func(err error) { closed <- err })
	go func() {
		_, _ = pluginOutW.Write([]byte("this is not json\n"))
	}()
	select {
	case err := <-closed:
		if err == nil || !strings.Contains(err.Error(), "invalid message") {
			t.Fatalf("close error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("connection did not close on malformed input")
	}
	if err := conn.call(context.Background(), "x", nil, nil); err == nil {
		t.Fatal("call after close should fail")
	}
	conn.Close()
	_ = pluginOutW.Close()
	conn.Wait()
}

func TestRPCConnCallTimeoutIgnoresLateResponseAndReusesConnection(t *testing.T) {
	hostInR, hostInW := io.Pipe()
	pluginOutR, pluginOutW := io.Pipe()
	defer hostInR.Close()
	defer hostInW.Close()
	defer pluginOutR.Close()
	defer pluginOutW.Close()

	conn := newRPCConn(pluginOutR, hostInW, nil, nil, nil)
	defer func() {
		conn.Close()
		_ = pluginOutW.Close()
		conn.Wait()
	}()

	respond := func(writer *bufio.Writer, id json.RawMessage) {
		_, _ = fmt.Fprintf(writer, `{"jsonrpc":"2.0","id":%s,"result":{"ok":true}}`+"\n", id)
		_ = writer.Flush()
	}
	go func() {
		scanner := bufio.NewScanner(hostInR)
		writer := bufio.NewWriter(pluginOutW)
		if !scanner.Scan() {
			return
		}
		var first rpcMessage
		_ = json.Unmarshal(scanner.Bytes(), &first)
		// Answer after the caller's deadline so the late response is dropped.
		time.Sleep(120 * time.Millisecond)
		respond(writer, first.ID)
		if !scanner.Scan() {
			return
		}
		var second rpcMessage
		_ = json.Unmarshal(scanner.Bytes(), &second)
		respond(writer, second.ID)
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	err := conn.call(ctx, "slow", nil, nil)
	cancel()
	if err != context.DeadlineExceeded {
		t.Fatalf("first call error = %v, want deadline exceeded", err)
	}
	time.Sleep(150 * time.Millisecond) // let the late response arrive and be ignored
	var result map[string]any
	if err := conn.call(context.Background(), "second", nil, &result); err != nil {
		t.Fatalf("second call failed: %v", err)
	}
	if result["ok"] != true {
		t.Fatalf("second result = %#v", result)
	}
}

func TestRPCConnHandlesPluginRequestsAndNotifications(t *testing.T) {
	hostInR, hostInW := io.Pipe()
	pluginOutR, pluginOutW := io.Pipe()
	defer hostInR.Close()
	defer hostInW.Close()
	defer pluginOutR.Close()
	defer pluginOutW.Close()

	var mu sync.Mutex
	var methods []string
	conn := newRPCConn(
		pluginOutR, hostInW,
		func(_ context.Context, method string, params json.RawMessage) (any, error) {
			mu.Lock()
			methods = append(methods, method)
			mu.Unlock()
			return map[string]any{"echo": true}, nil
		},
		func(method string, _ json.RawMessage) {
			mu.Lock()
			methods = append(methods, method)
			mu.Unlock()
		},
		nil,
	)
	defer func() {
		conn.Close()
		_ = pluginOutW.Close()
		conn.Wait()
	}()

	if _, err := pluginOutW.Write([]byte(`{"jsonrpc":"2.0","id":7,"method":"host.config.get","params":{}}` + "\n")); err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(hostInR)
	if !scanner.Scan() {
		t.Fatal("no response from host")
	}
	var response map[string]any
	if err := json.Unmarshal(scanner.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	result, _ := response["result"].(map[string]any)
	if result["echo"] != true || response["id"] != float64(7) {
		t.Fatalf("host response = %#v", response)
	}
	if _, err := pluginOutW.Write([]byte(`{"jsonrpc":"2.0","method":"host.unknown","params":{}}` + "\n")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 2*time.Second, "notification to be dispatched", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(methods) >= 2
	})
	mu.Lock()
	defer mu.Unlock()
	if methods[0] != "host.config.get" || methods[1] != "host.unknown" {
		t.Fatalf("methods = %v", methods)
	}
}

type blockingWriter struct {
	release chan struct{}
}

func (w *blockingWriter) Write(data []byte) (int, error) {
	<-w.release
	return len(data), nil
}

func TestRPCConnCallRespectsContextWhenSendQueueIsFull(t *testing.T) {
	hostInR, hostInW := io.Pipe()
	writer := &blockingWriter{release: make(chan struct{})}
	conn := newRPCConn(hostInR, writer, nil, nil, nil)
	defer func() {
		close(writer.release)
		_ = hostInW.Close()
		_ = hostInR.Close()
		conn.Close()
		conn.Wait()
	}()
	for i := 0; ; i++ {
		err := conn.tryNotify("test.notification", struct{}{})
		if errors.Is(err, ErrQueueFull) {
			break
		}
		if err != nil {
			t.Fatalf("fill queue: %v", err)
		}
		if i > 1000 {
			t.Fatal("send queue never filled")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := conn.call(ctx, "test.method", nil, nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("call error = %v, want deadline exceeded", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("call ignored context for %s", elapsed)
	}
}
