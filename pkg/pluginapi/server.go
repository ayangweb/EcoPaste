package pluginapi

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"sync"
	"sync/atomic"
)

// ErrNotInitialized is returned when a plugin calls a host method before the
// initialize handshake completed.
var ErrNotInitialized = errors.New("pluginapi: plugin is not initialized")

// ErrServerClosed is returned for calls made after the server stopped.
var ErrServerClosed = errors.New("pluginapi: server is closed")

// Handler handles one custom request method.
type Handler func(ctx context.Context, params json.RawMessage) (any, error)

// Handlers are the methods a plugin implements. Nil handlers disable the
// corresponding method with a method-not-found error, except Initialize and
// Shutdown which have sensible defaults.
type Handlers struct {
	Initialize         func(ctx context.Context, params InitializeParams) (InitializeResult, error)
	Shutdown           func(ctx context.Context) error
	Command            func(ctx context.Context, name string, input map[string]any) (CommandResult, error)
	OCRRecognize       func(ctx context.Context, params OCRRecognizeParams) (OCRRecognizeResult, error)
	OnClipboardChanged func(ctx context.Context, params ClipboardChangedParams)
	OnConfigChanged    func(ctx context.Context, config map[string]any)
	// Methods registers additional request methods for future capabilities.
	Methods map[string]Handler
}

// Server is the plugin-side endpoint. It reads host requests and
// notifications from stdin and writes calls and responses to stdout.
//
// Request and notification handlers run concurrently and must be safe for
// concurrent use. Notification handlers are invoked in arrival order and must
// not block; queue work onto the plugin's own goroutines instead.
type Server struct {
	name     string
	version  string
	handlers Handlers
	in       io.Reader
	out      io.Writer
	logger   *log.Logger

	writeMu sync.Mutex

	pendingMu sync.Mutex
	pending   map[uint64]chan rpcMessage
	nextID    atomic.Uint64

	stateMu     sync.RWMutex
	initialized bool
	host        HostInfo
	plugin      PluginContext
	locale      string
	runCtx      context.Context
	cancel      context.CancelFunc

	closeOnce sync.Once
	ctxDone   chan struct{}
}

// NewServer creates a plugin server using the process's stdin and stdout.
func NewServer(name, version string, handlers Handlers) *Server {
	return NewServerIO(name, version, handlers, os.Stdin, os.Stdout)
}

// NewServerIO creates a plugin server on explicit streams. It is used by
// tests and embedders that manage the pipes themselves.
func NewServerIO(name, version string, handlers Handlers, in io.Reader, out io.Writer) *Server {
	return &Server{
		name:     name,
		version:  version,
		handlers: handlers,
		in:       in,
		out:      out,
		logger:   log.New(os.Stderr, "pluginapi: ", log.LstdFlags),
		pending:  map[uint64]chan rpcMessage{},
		ctxDone:  make(chan struct{}),
	}
}

// Run serves requests until the host sends plugin.exit, closes stdin, or ctx
// is canceled. It returns nil for a normal shutdown.
func (s *Server) Run(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	s.stateMu.Lock()
	s.runCtx = runCtx
	s.cancel = cancel
	s.stateMu.Unlock()
	defer func() {
		cancel()
		s.closeOnce.Do(func() { close(s.ctxDone) })
		s.failPending()
	}()

	lines := make(chan []byte, 16)
	readErr := make(chan error, 1)
	go s.readLines(lines, readErr)

	notifications := make(chan rpcMessage, 256)
	var notifyWG sync.WaitGroup
	notifyWG.Add(1)
	go func() {
		defer notifyWG.Done()
		for message := range notifications {
			s.dispatchNotification(runCtx, message)
		}
	}()

	var requestWG sync.WaitGroup
	var loopErr error
	// notifications must be closed before waiting on notifyWG; readDone tells
	// the reader goroutine has stopped sending.
	readDone := false
	for !readDone {
		select {
		case <-runCtx.Done():
			readDone = true
		case line, ok := <-lines:
			if !ok {
				readDone = true
				if err := <-readErr; err != nil {
					loopErr = err
				}
				continue
			}
			if len(line) == 0 {
				continue
			}
			s.handleLine(runCtx, line, &requestWG, notifications)
		}
	}
	close(notifications)
	cancel()
	notifyWG.Wait()
	requestWG.Wait()
	if loopErr != nil && ctx.Err() == nil {
		return loopErr
	}
	return nil
}

func (s *Server) readLines(lines chan<- []byte, readErr chan<- error) {
	defer close(lines)
	scanner := bufio.NewScanner(s.in)
	scanner.Buffer(make([]byte, 64*1024), MaxMessageBytes)
	for scanner.Scan() {
		line := append([]byte(nil), scanner.Bytes()...)
		select {
		case lines <- line:
		case <-s.ctxDone:
			readErr <- nil
			return
		}
	}
	readErr <- scanner.Err()
}

func (s *Server) handleLine(runCtx context.Context, line []byte, requestWG *sync.WaitGroup, notifications chan<- rpcMessage) {
	var message rpcMessage
	if err := json.Unmarshal(line, &message); err != nil {
		_ = s.writeMessage(rpcMessage{
			JSONRPC: JSONRPCVersion,
			ID:      json.RawMessage("null"),
			Error:   NewError(CodeParseError, "invalid JSON message"),
		})
		return
	}
	if message.JSONRPC != JSONRPCVersion {
		if message.Method != "" {
			s.respondError(message.ID, CodeInvalidRequest, "unsupported JSON-RPC version")
		}
		return
	}
	switch {
	case message.Method != "" && len(message.ID) > 0:
		requestWG.Add(1)
		go func() {
			defer requestWG.Done()
			s.handleRequest(runCtx, message)
		}()
	case message.Method != "":
		if message.Method == MethodExit {
			s.cancelRun()
			return
		}
		select {
		case notifications <- message:
		case <-runCtx.Done():
		}
	default:
		s.handleResponse(message)
	}
}

func (s *Server) cancelRun() {
	s.stateMu.RLock()
	cancel := s.cancel
	s.stateMu.RUnlock()
	if cancel != nil {
		cancel()
	}
}

func (s *Server) handleResponse(message rpcMessage) {
	id, err := decodeID(message.ID)
	if err != nil {
		return
	}
	s.pendingMu.Lock()
	ch := s.pending[id]
	delete(s.pending, id)
	s.pendingMu.Unlock()
	if ch != nil {
		select {
		case ch <- message:
		default:
		}
	}
}

func (s *Server) handleRequest(runCtx context.Context, message rpcMessage) {
	result, err := s.dispatchRequest(runCtx, message.Method, message.Params)
	if err != nil {
		code := errorCode(err)
		text := err.Error()
		var rpcErr *RPCError
		if errors.As(err, &rpcErr) {
			text = rpcErr.Message
		}
		s.respondError(message.ID, code, text)
		return
	}
	raw, marshalErr := json.Marshal(result)
	if marshalErr != nil {
		s.respondError(message.ID, CodeInternalError, "encode result: "+marshalErr.Error())
		return
	}
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	_ = s.writeMessage(rpcMessage{JSONRPC: JSONRPCVersion, ID: message.ID, Result: raw})
}

func (s *Server) dispatchRequest(ctx context.Context, method string, params json.RawMessage) (result any, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			s.logger.Printf("handler panic in %s: %v", method, recovered)
			result, err = nil, NewError(CodeInternalError, "plugin handler panicked")
		}
	}()
	switch method {
	case MethodInitialize:
		return s.handleInitialize(ctx, params)
	case MethodPing:
		return struct{}{}, nil
	case MethodShutdown:
		if s.handlers.Shutdown != nil {
			if err := s.handlers.Shutdown(ctx); err != nil {
				return nil, err
			}
		}
		return struct{}{}, nil
	case MethodCommand:
		var request CommandParams
		if err := decodeParams(params, &request); err != nil {
			return nil, NewError(CodeInvalidParams, "invalid command params")
		}
		if request.Name == "" {
			return nil, NewError(CodeInvalidParams, "command name is required")
		}
		if s.handlers.Command == nil {
			return nil, NewError(CodeMethodNotFound, "command handler is not registered")
		}
		return s.handlers.Command(ctx, request.Name, request.Input)
	case MethodOCRRecognize:
		var request OCRRecognizeParams
		if err := decodeParams(params, &request); err != nil {
			return nil, NewError(CodeInvalidParams, "invalid ocr params")
		}
		if request.ImagePath == "" {
			return nil, NewError(CodeInvalidParams, "imagePath is required")
		}
		if s.handlers.OCRRecognize == nil {
			return nil, NewError(CodeMethodNotFound, "ocr handler is not registered")
		}
		return s.handlers.OCRRecognize(ctx, request)
	}
	if handler := s.handlers.Methods[method]; handler != nil {
		return handler(ctx, params)
	}
	return nil, NewError(CodeMethodNotFound, fmt.Sprintf("method %q not found", method))
}

func (s *Server) handleInitialize(ctx context.Context, params json.RawMessage) (any, error) {
	var request InitializeParams
	if err := decodeParams(params, &request); err != nil {
		return nil, NewError(CodeInvalidParams, "invalid initialize params")
	}
	if !CompatibleProtocol(request.ProtocolVersion, ProtocolVersion) {
		return nil, Errorf(CodeInvalidParams, "unsupported protocol version %q (plugin supports %s)", request.ProtocolVersion, ProtocolVersion)
	}
	result := InitializeResult{ProtocolVersion: ProtocolVersion, Name: s.name, Version: s.version}
	if s.handlers.Initialize != nil {
		next, err := s.handlers.Initialize(ctx, request)
		if err != nil {
			return nil, err
		}
		if next.ProtocolVersion == "" {
			next.ProtocolVersion = ProtocolVersion
		}
		if !CompatibleProtocol(next.ProtocolVersion, ProtocolVersion) {
			return nil, Errorf(CodeInvalidParams, "plugin selected unsupported protocol version %q", next.ProtocolVersion)
		}
		if next.Name == "" {
			next.Name = result.Name
		}
		if next.Version == "" {
			next.Version = result.Version
		}
		result = next
	}
	s.stateMu.Lock()
	s.host = request.Host
	s.plugin = request.Plugin
	s.locale = request.Locale
	s.initialized = true
	s.stateMu.Unlock()
	return result, nil
}

func (s *Server) dispatchNotification(ctx context.Context, message rpcMessage) {
	defer func() {
		if recovered := recover(); recovered != nil {
			s.logger.Printf("notification panic in %s: %v", message.Method, recovered)
		}
	}()
	switch message.Method {
	case MethodClipboardChanged:
		if s.handlers.OnClipboardChanged == nil {
			return
		}
		var params ClipboardChangedParams
		if err := decodeParams(message.Params, &params); err != nil {
			return
		}
		s.handlers.OnClipboardChanged(ctx, params)
	case MethodConfigChanged:
		if s.handlers.OnConfigChanged == nil {
			return
		}
		var params ConfigParams
		if err := decodeParams(message.Params, &params); err != nil {
			return
		}
		s.handlers.OnConfigChanged(ctx, params.Config)
	}
}

func (s *Server) respondError(id json.RawMessage, code int, message string) {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	_ = s.writeMessage(rpcMessage{
		JSONRPC: JSONRPCVersion,
		ID:      id,
		Error:   NewError(code, message),
	})
}

func (s *Server) writeMessage(message rpcMessage) error {
	message.JSONRPC = JSONRPCVersion
	data, err := json.Marshal(message)
	if err != nil {
		return err
	}
	if len(data) > MaxMessageBytes {
		return errors.New("pluginapi: message exceeds maximum size")
	}
	data = append(data, '\n')
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, err = s.out.Write(data)
	return err
}

func (s *Server) failPending() {
	s.pendingMu.Lock()
	pending := s.pending
	s.pending = map[uint64]chan rpcMessage{}
	s.pendingMu.Unlock()
	for _, ch := range pending {
		select {
		case ch <- rpcMessage{Error: NewError(CodeUnavailable, ErrServerClosed.Error())}:
		default:
		}
	}
}

// call sends a request to the host and waits for its response.
func (s *Server) call(ctx context.Context, method string, params any, result any) error {
	s.stateMu.RLock()
	initialized := s.initialized
	runCtx := s.runCtx
	s.stateMu.RUnlock()
	if !initialized {
		return ErrNotInitialized
	}
	if runCtx != nil && runCtx.Err() != nil {
		return ErrServerClosed
	}
	rawParams, err := marshalParams(params)
	if err != nil {
		return err
	}
	id := s.nextID.Add(1)
	ch := make(chan rpcMessage, 1)
	s.pendingMu.Lock()
	s.pending[id] = ch
	s.pendingMu.Unlock()
	idRaw, _ := json.Marshal(id)
	if err := s.writeMessage(rpcMessage{JSONRPC: JSONRPCVersion, ID: idRaw, Method: method, Params: rawParams}); err != nil {
		s.pendingMu.Lock()
		delete(s.pending, id)
		s.pendingMu.Unlock()
		return err
	}
	select {
	case response := <-ch:
		if response.Error != nil {
			return response.Error
		}
		if result != nil && len(response.Result) > 0 {
			return json.Unmarshal(response.Result, result)
		}
		return nil
	case <-ctx.Done():
		s.pendingMu.Lock()
		delete(s.pending, id)
		s.pendingMu.Unlock()
		return ctx.Err()
	case <-s.ctxDone:
		return ErrServerClosed
	}
}

// CallHost invokes an arbitrary host method. It is the low-level escape hatch
// for future protocol additions.
func (s *Server) CallHost(ctx context.Context, method string, params any, result any) error {
	return s.call(ctx, method, params, result)
}

// WriteClipboard asks the host to place text or an image on the system
// clipboard and into EcoPaste's history.
func (s *Server) WriteClipboard(ctx context.Context, params ClipboardWriteParams) (ClipboardWriteResult, error) {
	var result ClipboardWriteResult
	err := s.call(ctx, MethodClipboardWrite, params, &result)
	return result, err
}

// Notify asks the host to show a notice to the user.
func (s *Server) Notify(ctx context.Context, params NotifyParams) error {
	return s.call(ctx, MethodNotify, params, nil)
}

// GetConfig reads the plugin's current configuration from the host.
func (s *Server) GetConfig(ctx context.Context) (map[string]any, error) {
	var result ConfigParams
	if err := s.call(ctx, MethodConfigGet, struct{}{}, &result); err != nil {
		return nil, err
	}
	if result.Config == nil {
		result.Config = map[string]any{}
	}
	return result.Config, nil
}

// StorageGet reads one value from the host-managed key-value store.
func (s *Server) StorageGet(ctx context.Context, key string) (json.RawMessage, bool, error) {
	var result StorageGetResult
	if err := s.call(ctx, MethodStorageGet, map[string]string{"key": key}, &result); err != nil {
		return nil, false, err
	}
	return result.Value, result.Found, nil
}

// StorageSet writes one JSON value into the host-managed key-value store.
func (s *Server) StorageSet(ctx context.Context, key string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return s.call(ctx, MethodStorageSet, StorageSetParams{Key: key, Value: raw}, nil)
}

// StorageDelete removes one key from the host-managed key-value store.
func (s *Server) StorageDelete(ctx context.Context, key string) error {
	return s.call(ctx, MethodStorageDelete, map[string]string{"key": key}, nil)
}

// Locale returns the host UI locale reported during initialize.
func (s *Server) Locale() string {
	s.stateMu.RLock()
	defer s.stateMu.RUnlock()
	return s.locale
}

// HostInfo returns the host identity reported during initialize.
func (s *Server) HostInfo() HostInfo {
	s.stateMu.RLock()
	defer s.stateMu.RUnlock()
	return s.host
}

// PluginContext returns the host-assigned plugin identity and paths.
func (s *Server) PluginContext() PluginContext {
	s.stateMu.RLock()
	defer s.stateMu.RUnlock()
	return s.plugin
}

func decodeParams(raw json.RawMessage, target any) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return json.Unmarshal(raw, target)
}

func marshalParams(params any) (json.RawMessage, error) {
	if params == nil {
		return nil, nil
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	return raw, nil
}

func decodeID(raw json.RawMessage) (uint64, error) {
	var id uint64
	if err := json.Unmarshal(raw, &id); err != nil {
		return 0, fmt.Errorf("invalid request id: %w", err)
	}
	return id, nil
}

func errorCode(err error) int {
	var rpcErr *RPCError
	if errors.As(err, &rpcErr) {
		return rpcErr.Code
	}
	return CodeInternalError
}
