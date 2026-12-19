package pluginapi

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

type hostHarness struct {
	t       *testing.T
	server  *Server
	toPlug  *io.PipeWriter
	fromPlg *io.PipeReader

	mu       sync.Mutex
	nextID   uint64
	pending  map[uint64]chan rpcMessage
	requests chan rpcMessage
	notes    chan rpcMessage
	handler  func(rpcMessage) (any, *RPCError)
	closed   chan struct{}
	runDone  chan error
}

func startHarness(t *testing.T, handlers Handlers) *hostHarness {
	t.Helper()
	pluginInR, hostOutW := io.Pipe()
	hostInR, pluginOutW := io.Pipe()
	server := NewServerIO("test-plugin", "0.1.0", handlers, pluginInR, pluginOutW)
	h := &hostHarness{
		t:        t,
		server:   server,
		toPlug:   hostOutW,
		fromPlg:  hostInR,
		pending:  map[uint64]chan rpcMessage{},
		requests: make(chan rpcMessage, 16),
		notes:    make(chan rpcMessage, 64),
		closed:   make(chan struct{}),
		runDone:  make(chan error, 1),
	}
	go func() {
		h.runDone <- server.Run(context.Background())
	}()
	go h.readLoop()
	t.Cleanup(func() {
		_ = hostOutW.Close()
		_ = hostInR.Close()
	})
	return h
}

func (h *hostHarness) readLoop() {
	defer close(h.closed)
	scanner := bufio.NewScanner(h.fromPlg)
	scanner.Buffer(make([]byte, 64*1024), MaxMessageBytes)
	for scanner.Scan() {
		var message rpcMessage
		if err := json.Unmarshal(scanner.Bytes(), &message); err != nil {
			h.t.Errorf("plugin sent invalid JSON: %v", err)
			continue
		}
		switch {
		case message.Method != "" && len(message.ID) > 0:
			go func(request rpcMessage) {
				var result any
				var reply *RPCError
				if h.handler != nil {
					result, reply = h.handler(request)
				}
				response := rpcMessage{JSONRPC: JSONRPCVersion, ID: request.ID}
				if reply != nil {
					response.Error = reply
				} else {
					raw, err := json.Marshal(result)
					if err != nil || len(raw) == 0 || string(raw) == "null" {
						raw = []byte(`{}`)
					}
					response.Result = raw
				}
				h.write(response)
			}(message)
		case message.Method != "":
			h.notes <- message
		default:
			id, err := decodeID(message.ID)
			if err != nil {
				h.t.Errorf("invalid response id: %v", err)
				continue
			}
			h.mu.Lock()
			ch := h.pending[id]
			delete(h.pending, id)
			h.mu.Unlock()
			if ch != nil {
				ch <- message
			}
		}
	}
}

func (h *hostHarness) write(message rpcMessage) {
	message.JSONRPC = JSONRPCVersion
	data, err := json.Marshal(message)
	if err != nil {
		h.t.Errorf("marshal host message: %v", err)
		return
	}
	if _, err := h.toPlug.Write(append(data, '\n')); err != nil {
		h.t.Errorf("write host message: %v", err)
	}
}

func (h *hostHarness) request(method string, params any, result any) *RPCError {
	h.t.Helper()
	h.mu.Lock()
	h.nextID++
	id := h.nextID
	ch := make(chan rpcMessage, 1)
	h.pending[id] = ch
	h.mu.Unlock()
	rawParams, _ := marshalParams(params)
	idRaw, _ := json.Marshal(id)
	h.write(rpcMessage{ID: idRaw, Method: method, Params: rawParams})
	select {
	case response := <-ch:
		if response.Error != nil {
			return response.Error
		}
		if result != nil && len(response.Result) > 0 {
			if err := json.Unmarshal(response.Result, result); err != nil {
				h.t.Fatalf("decode %s result: %v", method, err)
			}
		}
		return nil
	case <-time.After(3 * time.Second):
		h.t.Fatalf("timeout waiting for %s response", method)
		return nil
	}
}

func (h *hostHarness) notify(method string, params any) {
	h.t.Helper()
	rawParams, _ := marshalParams(params)
	h.write(rpcMessage{Method: method, Params: rawParams})
}

func (h *hostHarness) initialize() InitializeResult {
	h.t.Helper()
	var result InitializeResult
	if rpcErr := h.request(MethodInitialize, InitializeParams{
		ProtocolVersion: ProtocolVersion,
		Host:            HostInfo{Name: "EcoPaste", Version: "2.0.0", OS: "darwin", Arch: "arm64"},
		Plugin:          PluginContext{ID: "test.plugin", Version: "0.1.0", Dir: "/tmp/p", DataDir: "/tmp/p/data"},
		Permissions:     []string{PermissionClipboardWrite},
		Config:          map[string]any{"enabled": true},
		Locale:          "en-US",
	}, &result); rpcErr != nil {
		h.t.Fatalf("initialize failed: %v", rpcErr)
	}
	return result
}

func TestInitializeCommandPingAndShutdown(t *testing.T) {
	shutdown := make(chan bool, 1)
	var gotInit InitializeParams
	h := startHarness(t, Handlers{
		Initialize: func(_ context.Context, params InitializeParams) (InitializeResult, error) {
			gotInit = params
			return InitializeResult{Name: "Test Plugin", Version: "1.2.3"}, nil
		},
		Shutdown: func(context.Context) error {
			shutdown <- true
			return nil
		},
		Command: func(_ context.Context, name string, input map[string]any) (CommandResult, error) {
			if name != "pair" {
				return CommandResult{}, NewError(CodeInvalidParams, "unknown command")
			}
			return CommandResult{Message: "paired", Data: map[string]any{"code": input["code"]}}, nil
		},
	})

	init := h.initialize()
	if init.ProtocolVersion != ProtocolVersion || init.Name != "Test Plugin" || init.Version != "1.2.3" {
		t.Fatalf("initialize result = %+v", init)
	}
	if gotInit.Host.Name != "EcoPaste" || gotInit.Plugin.ID != "test.plugin" || gotInit.Config["enabled"] != true {
		t.Fatalf("initialize params = %+v", gotInit)
	}
	if h.server.Locale() != "en-US" || h.server.PluginContext().DataDir != "/tmp/p/data" {
		t.Fatalf("context accessors not populated: %q %+v", h.server.Locale(), h.server.PluginContext())
	}
	if rpcErr := h.request(MethodPing, struct{}{}, nil); rpcErr != nil {
		t.Fatalf("ping failed: %v", rpcErr)
	}
	var command CommandResult
	if rpcErr := h.request(MethodCommand, CommandParams{Name: "pair", Input: map[string]any{"code": "123456"}}, &command); rpcErr != nil {
		t.Fatalf("command failed: %v", rpcErr)
	}
	if command.Message != "paired" || command.Data["code"] != "123456" {
		t.Fatalf("command result = %+v", command)
	}
	if rpcErr := h.request(MethodCommand, CommandParams{Name: "nope"}, nil); rpcErr == nil || rpcErr.Code != CodeInvalidParams {
		t.Fatalf("unknown command error = %v", rpcErr)
	}
	if rpcErr := h.request(MethodShutdown, struct{}{}, nil); rpcErr != nil {
		t.Fatalf("shutdown failed: %v", rpcErr)
	}
	select {
	case <-shutdown:
	case <-time.After(time.Second):
		t.Fatal("shutdown handler not called")
	}
	h.notify(MethodExit, nil)
	select {
	case err := <-h.runDone:
		if err != nil {
			t.Fatalf("Run returned %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("server did not exit after plugin.exit")
	}
}

func TestInitializeRejectsProtocolMismatch(t *testing.T) {
	h := startHarness(t, Handlers{})
	rpcErr := h.request(MethodInitialize, InitializeParams{ProtocolVersion: "2"}, nil)
	if rpcErr == nil || rpcErr.Code != CodeInvalidParams {
		t.Fatalf("mismatch error = %v", rpcErr)
	}
}

func TestPluginHostCallsAndPermissionErrors(t *testing.T) {
	var calls []string
	var mu sync.Mutex
	var server *Server
	h := startHarness(t, Handlers{
		Command: func(ctx context.Context, name string, input map[string]any) (CommandResult, error) {
			switch name {
			case "write":
				result, err := server.WriteClipboard(ctx, ClipboardWriteParams{Text: "hello"})
				if err != nil {
					return CommandResult{}, err
				}
				return CommandResult{Data: map[string]any{"itemId": result.ItemID}}, nil
			case "notify":
				return CommandResult{}, server.Notify(ctx, NotifyParams{Kind: NoticeInfo, Title: "hi"})
			case "storage":
				if err := server.StorageSet(ctx, "k", map[string]any{"n": 1}); err != nil {
					return CommandResult{}, err
				}
				raw, found, err := server.StorageGet(ctx, "k")
				if err != nil {
					return CommandResult{}, err
				}
				return CommandResult{Data: map[string]any{"value": string(raw), "found": found}}, nil
			case "config":
				cfg, err := server.GetConfig(ctx)
				if err != nil {
					return CommandResult{}, err
				}
				return CommandResult{Data: cfg}, nil
			}
			return CommandResult{}, errors.New("unknown")
		},
	})
	server = h.server
	h.handler = func(request rpcMessage) (any, *RPCError) {
		mu.Lock()
		calls = append(calls, request.Method)
		mu.Unlock()
		switch request.Method {
		case MethodClipboardWrite:
			return ClipboardWriteResult{ItemID: "item-1"}, nil
		case MethodStorageGet:
			return StorageGetResult{Value: json.RawMessage(`{"n":1}`), Found: true}, nil
		case MethodConfigGet:
			return ConfigParams{Config: map[string]any{"enabled": true}}, nil
		case MethodStorageSet, MethodNotify:
			return nil, nil
		}
		return nil, NewError(CodeMethodNotFound, "unknown")
	}
	h.initialize()

	var result CommandResult
	if rpcErr := h.request(MethodCommand, CommandParams{Name: "write"}, &result); rpcErr != nil {
		t.Fatalf("write command failed: %v", rpcErr)
	}
	if result.Data["itemId"] != "item-1" {
		t.Fatalf("write result = %+v", result)
	}
	if rpcErr := h.request(MethodCommand, CommandParams{Name: "notify"}, nil); rpcErr != nil {
		t.Fatalf("notify command failed: %v", rpcErr)
	}
	if rpcErr := h.request(MethodCommand, CommandParams{Name: "storage"}, &result); rpcErr != nil {
		t.Fatalf("storage command failed: %v", rpcErr)
	}
	if result.Data["found"] != true {
		t.Fatalf("storage result = %+v", result)
	}
	if rpcErr := h.request(MethodCommand, CommandParams{Name: "config"}, &result); rpcErr != nil || result.Data["enabled"] != true {
		t.Fatalf("config result = %+v err=%v", result, rpcErr)
	}
	mu.Lock()
	if len(calls) < 4 {
		t.Fatalf("host calls = %v", calls)
	}
	mu.Unlock()
}

func TestPermissionDeniedErrorPropagates(t *testing.T) {
	h := startHarness(t, Handlers{})
	h.handler = func(rpcMessage) (any, *RPCError) {
		return nil, NewError(CodePermissionDenied, "permission denied: clipboard.write")
	}
	h.initialize()
	_, err := h.server.WriteClipboard(context.Background(), ClipboardWriteParams{Text: "x"})
	if err == nil {
		t.Fatal("expected permission error")
	}
	{
		var rpcErr *RPCError
		if !errors.As(err, &rpcErr) || rpcErr.Code != CodePermissionDenied {
			t.Fatalf("error = %v", err)
		}
	}
}

func TestBeforeInitializeHostCallFails(t *testing.T) {
	server := NewServerIO("p", "1", Handlers{}, strings.NewReader(""), io.Discard)
	if err := server.Notify(context.Background(), NotifyParams{Title: "x"}); !errors.Is(err, ErrNotInitialized) {
		t.Fatalf("error = %v, want ErrNotInitialized", err)
	}
}

func TestNotificationsArriveInOrder(t *testing.T) {
	got := make(chan string, 8)
	h := startHarness(t, Handlers{
		OnClipboardChanged: func(_ context.Context, params ClipboardChangedParams) {
			got <- "clip:" + params.Text
		},
		OnConfigChanged: func(_ context.Context, config map[string]any) {
			got <- "config:" + config["engine"].(string)
		},
	})
	h.initialize()
	for _, text := range []string{"one", "two", "three"} {
		h.notify(MethodClipboardChanged, ClipboardChangedParams{Kind: ClipboardKindText, Text: text})
	}
	h.notify(MethodConfigChanged, ConfigParams{Config: map[string]any{"engine": "system"}})
	want := []string{"clip:one", "clip:two", "clip:three", "config:system"}
	for _, expected := range want {
		select {
		case actual := <-got:
			if actual != expected {
				t.Fatalf("notification = %q, want %q", actual, expected)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for %q", expected)
		}
	}
}

func TestPanicInHandlerIsRecovered(t *testing.T) {
	h := startHarness(t, Handlers{
		Command: func(context.Context, string, map[string]any) (CommandResult, error) {
			panic("boom")
		},
		Methods: map[string]Handler{
			"custom.echo": func(_ context.Context, params json.RawMessage) (any, error) {
				var in map[string]any
				_ = json.Unmarshal(params, &in)
				return in, nil
			},
		},
	})
	h.initialize()
	rpcErr := h.request(MethodCommand, CommandParams{Name: "x"}, nil)
	if rpcErr == nil || rpcErr.Code != CodeInternalError {
		t.Fatalf("panic error = %v", rpcErr)
	}
	if rpcErr := h.request(MethodPing, struct{}{}, nil); rpcErr != nil {
		t.Fatalf("server unusable after panic: %v", rpcErr)
	}
	var custom map[string]any
	if rpcErr := h.request("custom.echo", map[string]any{"v": "ok"}, &custom); rpcErr != nil || custom["v"] != "ok" {
		t.Fatalf("custom method result = %v err=%v", custom, rpcErr)
	}
	if rpcErr := h.request("custom.missing", struct{}{}, nil); rpcErr == nil || rpcErr.Code != CodeMethodNotFound {
		t.Fatalf("missing method error = %v", rpcErr)
	}
}

func TestOCRRecognizeRequest(t *testing.T) {
	h := startHarness(t, Handlers{
		OCRRecognize: func(_ context.Context, params OCRRecognizeParams) (OCRRecognizeResult, error) {
			return OCRRecognizeResult{Text: "hello " + params.ImagePath, Provider: "test"}, nil
		},
	})
	h.initialize()
	var result OCRRecognizeResult
	if rpcErr := h.request(MethodOCRRecognize, OCRRecognizeParams{ImagePath: "/tmp/a.png"}, &result); rpcErr != nil {
		t.Fatalf("ocr failed: %v", rpcErr)
	}
	if result.Text != "hello /tmp/a.png" || result.Provider != "test" {
		t.Fatalf("ocr result = %+v", result)
	}
}

func TestInvalidJSONGetsParseError(t *testing.T) {
	pluginInR, hostOutW := io.Pipe()
	hostInR, pluginOutW := io.Pipe()
	server := NewServerIO("p", "1", Handlers{}, pluginInR, pluginOutW)
	done := make(chan error, 1)
	go func() { done <- server.Run(context.Background()) }()
	defer hostOutW.Close()
	defer hostInR.Close()
	if _, err := hostOutW.Write([]byte("not json\n")); err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(hostInR)
	if !scanner.Scan() {
		t.Fatal("no response to invalid JSON")
	}
	var response rpcMessage
	if err := json.Unmarshal(scanner.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Error == nil || response.Error.Code != CodeParseError {
		t.Fatalf("response = %+v", response)
	}
	_ = hostOutW.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("server did not stop after EOF")
	}
}
