package plugin

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

var (
	// ErrConnClosed is returned when the plugin connection is no longer usable.
	ErrConnClosed = errors.New("plugin rpc connection closed")
	// ErrQueueFull is returned by tryNotify when the outgoing queue is full.
	ErrQueueFull = errors.New("plugin rpc send queue is full")
)

type rpcRequestHandler func(ctx context.Context, method string, params json.RawMessage) (any, error)
type rpcNotificationHandler func(method string, params json.RawMessage)

// rpcConn is the host-side endpoint of a plugin's JSON-RPC connection. It
// multiplexes outgoing calls and notifications through a bounded send queue so
// that a slow or stuck plugin can never block the host indefinitely.
type rpcConn struct {
	in  io.Reader
	out io.Writer

	writeCh chan []byte
	closeCh chan struct{}

	closeOnce sync.Once
	closeErr  error // guarded by mu

	mu      sync.Mutex
	pending map[uint64]chan rpcMessage
	closed  bool

	nextID atomic.Uint64

	onRequest      rpcRequestHandler
	onNotification rpcNotificationHandler
	onClose        func(error)

	loops sync.WaitGroup
}

func newRPCConn(in io.Reader, out io.Writer, onRequest rpcRequestHandler, onNotification rpcNotificationHandler, onClose func(error)) *rpcConn {
	conn := &rpcConn{
		in:             in,
		out:            out,
		writeCh:        make(chan []byte, 128),
		closeCh:        make(chan struct{}),
		pending:        map[uint64]chan rpcMessage{},
		onRequest:      onRequest,
		onNotification: onNotification,
		onClose:        onClose,
	}
	conn.loops.Add(2)
	go conn.writeLoop()
	go conn.readLoop()
	return conn
}

func (c *rpcConn) writeLoop() {
	defer c.loops.Done()
	for {
		select {
		case <-c.closeCh:
			return
		case data := <-c.writeCh:
			if _, err := c.out.Write(data); err != nil {
				c.shutdown(fmt.Errorf("write to plugin: %w", err))
				return
			}
		}
	}
}

func (c *rpcConn) readLoop() {
	defer c.loops.Done()
	scanner := bufio.NewScanner(c.in)
	scanner.Buffer(make([]byte, 64*1024), pluginapi.MaxMessageBytes)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var message rpcMessage
		if err := json.Unmarshal(line, &message); err != nil {
			// A plugin that prints arbitrary text to stdout corrupts the
			// protocol stream; close the connection so the supervisor can
			// restart it cleanly.
			c.shutdown(fmt.Errorf("invalid message from plugin: %w", err))
			return
		}
		switch {
		case message.Method != "" && len(message.ID) > 0:
			go c.handlePluginRequest(message)
		case message.Method != "":
			if c.onNotification != nil {
				go c.onNotification(message.Method, message.Params)
			}
		default:
			c.handleResponse(message)
		}
	}
	if err := scanner.Err(); err != nil {
		c.shutdown(fmt.Errorf("read from plugin: %w", err))
		return
	}
	c.shutdown(io.EOF)
}

func (c *rpcConn) handlePluginRequest(message rpcMessage) {
	var result any
	var err error
	if c.onRequest != nil {
		func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					err = pluginapi.NewError(pluginapi.CodeInternalError, "host handler panicked")
				}
			}()
			result, err = c.onRequest(context.Background(), message.Method, message.Params)
		}()
	} else {
		err = pluginapi.NewError(pluginapi.CodeMethodNotFound, "method not found")
	}
	response := rpcMessage{JSONRPC: pluginapi.JSONRPCVersion, ID: message.ID}
	if err != nil {
		var rpcErr *pluginapi.RPCError
		if !errors.As(err, &rpcErr) {
			rpcErr = pluginapi.NewError(pluginapi.CodeInternalError, err.Error())
		}
		response.Error = rpcErr
	} else {
		raw, marshalErr := json.Marshal(result)
		if marshalErr != nil {
			response.Error = pluginapi.NewError(pluginapi.CodeInternalError, "encode result: "+marshalErr.Error())
		} else {
			if len(raw) == 0 || string(raw) == "null" {
				raw = []byte("{}")
			}
			response.Result = raw
		}
	}
	c.sendMessage(response)
}

func (c *rpcConn) handleResponse(message rpcMessage) {
	var id uint64
	if err := json.Unmarshal(message.ID, &id); err != nil {
		return
	}
	c.mu.Lock()
	ch := c.pending[id]
	delete(c.pending, id)
	c.mu.Unlock()
	if ch != nil {
		ch <- message
	}
}

func (c *rpcConn) sendMessage(message rpcMessage) error {
	message.JSONRPC = pluginapi.JSONRPCVersion
	data, err := json.Marshal(message)
	if err != nil {
		return err
	}
	if len(data) > pluginapi.MaxMessageBytes {
		return fmt.Errorf("message exceeds %d bytes", pluginapi.MaxMessageBytes)
	}
	data = append(data, '\n')
	select {
	case c.writeCh <- data:
		return nil
	case <-c.closeCh:
		return c.err()
	}
}

// call sends a request to the plugin and waits for its response. The caller's
// context bounds the wait; a late response is ignored.
func (c *rpcConn) call(ctx context.Context, method string, params any, result any) error {
	rawParams, err := marshalJSON(params)
	if err != nil {
		return err
	}
	id := c.nextID.Add(1)
	ch := make(chan rpcMessage, 1)
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return c.err()
	}
	c.pending[id] = ch
	c.mu.Unlock()
	idRaw, _ := json.Marshal(id)
	if err := c.sendMessage(rpcMessage{ID: idRaw, Method: method, Params: rawParams}); err != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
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
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return ctx.Err()
	case <-c.closeCh:
		return c.err()
	}
}

// notify sends a notification, waiting for queue space until ctx is done.
func (c *rpcConn) notify(ctx context.Context, method string, params any) error {
	rawParams, err := marshalJSON(params)
	if err != nil {
		return err
	}
	data, err := json.Marshal(rpcMessage{JSONRPC: pluginapi.JSONRPCVersion, Method: method, Params: rawParams})
	if err != nil {
		return err
	}
	if len(data) > pluginapi.MaxMessageBytes {
		return fmt.Errorf("message exceeds %d bytes", pluginapi.MaxMessageBytes)
	}
	data = append(data, '\n')
	select {
	case c.writeCh <- data:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-c.closeCh:
		return c.err()
	}
}

// tryNotify enqueues a notification without blocking. It returns ErrQueueFull
// when the plugin is not draining its stdin.
func (c *rpcConn) tryNotify(method string, params any) error {
	rawParams, err := marshalJSON(params)
	if err != nil {
		return err
	}
	data, err := json.Marshal(rpcMessage{JSONRPC: pluginapi.JSONRPCVersion, Method: method, Params: rawParams})
	if err != nil {
		return err
	}
	if len(data) > pluginapi.MaxMessageBytes {
		return fmt.Errorf("message exceeds %d bytes", pluginapi.MaxMessageBytes)
	}
	data = append(data, '\n')
	select {
	case c.writeCh <- data:
		return nil
	case <-c.closeCh:
		return c.err()
	default:
		return ErrQueueFull
	}
}

func (c *rpcConn) shutdown(err error) {
	c.closeOnce.Do(func() {
		c.mu.Lock()
		c.closed = true
		c.closeErr = err
		pending := c.pending
		c.pending = map[uint64]chan rpcMessage{}
		c.mu.Unlock()
		close(c.closeCh)
		for _, ch := range pending {
			select {
			case ch <- rpcMessage{Error: pluginapi.NewError(pluginapi.CodeUnavailable, err.Error())}:
			default:
			}
		}
		if c.onClose != nil {
			go c.onClose(err)
		}
	})
}

func (c *rpcConn) err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closeErr != nil {
		return fmt.Errorf("%w: %v", ErrConnClosed, c.closeErr)
	}
	return ErrConnClosed
}

// Close closes the connection without waiting for the underlying streams.
func (c *rpcConn) Close() {
	c.shutdown(ErrConnClosed)
}

// Wait blocks until the read and write loops exit.
func (c *rpcConn) Wait() { c.loops.Wait() }

func marshalJSON(params any) (json.RawMessage, error) {
	if params == nil {
		return nil, nil
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	return raw, nil
}

type rpcMessage struct {
	JSONRPC string              `json:"jsonrpc"`
	ID      json.RawMessage     `json:"id,omitempty"`
	Method  string              `json:"method,omitempty"`
	Params  json.RawMessage     `json:"params,omitempty"`
	Result  json.RawMessage     `json:"result,omitempty"`
	Error   *pluginapi.RPCError `json:"error,omitempty"`
}
