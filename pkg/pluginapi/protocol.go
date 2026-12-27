// Package pluginapi defines the wire protocol between EcoPaste and its
// out-of-process plugins.
//
// The protocol is JSON-RPC 2.0 over newline-delimited JSON on the plugin's
// stdin/stdout. Standard error and diagnostics go to stderr; nothing else may
// be written to stdout.
package pluginapi

import (
	"encoding/json"
	"fmt"
)

// ProtocolVersion is the plugin protocol version implemented by this package.
// The major component is the compatibility boundary: a host and plugin with
// different major versions must refuse to connect. Backward-compatible method
// additions keep the same major version.
const ProtocolVersion = "1"

// JSONRPCVersion is the only JSON-RPC envelope version accepted.
const JSONRPCVersion = "2.0"

// MaxMessageBytes is the maximum size of one newline-delimited JSON message.
const MaxMessageBytes = 32 << 20

// JSON-RPC 2.0 standard and protocol-specific error codes.
const (
	CodeParseError     = -32700
	CodeInvalidRequest = -32600
	CodeMethodNotFound = -32601
	CodeInvalidParams  = -32602
	CodeInternalError  = -32603

	CodePermissionDenied = -32001
	CodeUnavailable      = -32002
	CodeConflict         = -32003
)

// Method names for requests and notifications exchanged over the protocol.
const (
	// Host to plugin requests.
	MethodInitialize   = "plugin.initialize"
	MethodShutdown     = "plugin.shutdown"
	MethodPing         = "plugin.ping"
	MethodCommand      = "plugin.command"
	MethodOCRRecognize = "ocr.recognize"

	// Host to plugin notifications.
	MethodExit             = "plugin.exit"
	MethodConfigChanged    = "config.changed"
	MethodClipboardChanged = "clipboard.changed"

	// Plugin to host requests.
	MethodClipboardWrite = "host.clipboard.write"
	MethodNotify         = "host.notify"
	MethodConfigGet      = "host.config.get"
	MethodStorageGet     = "host.storage.get"
	MethodStorageSet     = "host.storage.set"
	MethodStorageDelete  = "host.storage.delete"
)

// Permissions a plugin may declare in its manifest. Host APIs are enforced
// against the granted permissions; network and storage declarations are also
// shown to the user before a plugin is enabled.
const (
	PermissionClipboardRead  = "clipboard.read"
	PermissionClipboardWrite = "clipboard.write"
	PermissionStorage        = "storage"
	PermissionNotifications  = "notifications"
	PermissionNetwork        = "network"
)

// KnownPermissions lists every permission the host understands.
func KnownPermissions() []string {
	return []string{
		PermissionClipboardRead,
		PermissionClipboardWrite,
		PermissionStorage,
		PermissionNotifications,
		PermissionNetwork,
	}
}

// Capabilities are optional extension points a plugin can provide.
const (
	// CapabilityOCR provides the ocr.recognize method (see OCRRecognizeParams).
	CapabilityOCR = "ocr"
)

// Configuration field types.
const (
	ConfigTypeString   = "string"
	ConfigTypePassword = "password"
	ConfigTypeText     = "text"
	ConfigTypeBoolean  = "boolean"
	ConfigTypeNumber   = "number"
	ConfigTypeSelect   = "select"
)

// Clipboard content kinds and event origins.
const (
	ClipboardKindText  = "text"
	ClipboardKindImage = "image"
	ClipboardKindFiles = "files"

	OriginHost = "host"
)

// PluginOrigin returns the clipboard event origin used for writes made by a
// plugin, so that plugin can ignore its own echo.
func PluginOrigin(pluginID string) string { return "plugin:" + pluginID }

// Notice kinds accepted by host.notify.
const (
	NoticeInfo    = "info"
	NoticeSuccess = "success"
	NoticeWarning = "warning"
	NoticeError   = "error"
)

// RPCError is a JSON-RPC error object. It implements error.
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func (e *RPCError) Error() string {
	if e == nil {
		return "<nil>"
	}
	return fmt.Sprintf("plugin rpc error %d: %s", e.Code, e.Message)
}

// NewError builds an RPCError with a message.
func NewError(code int, message string) *RPCError {
	return &RPCError{Code: code, Message: message}
}

// Errorf builds an RPCError with a formatted message.
func Errorf(code int, format string, args ...any) *RPCError {
	return &RPCError{Code: code, Message: fmt.Sprintf(format, args...)}
}

// HostInfo identifies the host application in the initialize handshake.
type HostInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
}

// PluginContext carries host-assigned locations and identity to the plugin.
type PluginContext struct {
	ID       string `json:"id"`
	Version  string `json:"version"`
	Dir      string `json:"dir"`
	DataDir  string `json:"dataDir"`
	Platform string `json:"platform,omitempty"`
}

// InitializeParams is the first request the host sends to a plugin process.
type InitializeParams struct {
	ProtocolVersion string         `json:"protocolVersion"`
	Host            HostInfo       `json:"host"`
	Plugin          PluginContext  `json:"plugin"`
	Permissions     []string       `json:"permissions"`
	Config          map[string]any `json:"config"`
	Locale          string         `json:"locale"`
}

// InitializeResult is the plugin's answer to plugin.initialize.
type InitializeResult struct {
	ProtocolVersion string `json:"protocolVersion"`
	Name            string `json:"name,omitempty"`
	Version         string `json:"version,omitempty"`
}

// CommandParams invokes a user-facing command declared in the manifest.
type CommandParams struct {
	Name  string         `json:"name"`
	Input map[string]any `json:"input,omitempty"`
}

// CommandResult is returned by plugin.command.
type CommandResult struct {
	Message string         `json:"message,omitempty"`
	Data    map[string]any `json:"data,omitempty"`
}

// ClipboardChangedParams notifies a plugin about new clipboard content. Text
// is only populated for text items, ImagePath for image items and Files for
// file items. Origin is empty for external copies, "host" for EcoPaste's own
// copies and "plugin:<id>" for writes made through a plugin.
type ClipboardChangedParams struct {
	Kind      string   `json:"kind"`
	Text      string   `json:"text,omitempty"`
	ImagePath string   `json:"imagePath,omitempty"`
	Files     []string `json:"files,omitempty"`
	Origin    string   `json:"origin,omitempty"`
}

// ClipboardWriteParams asks the host to put text or an image on the system
// clipboard and record it in EcoPaste's history. Exactly one of Text,
// ImageBase64 (PNG bytes) or ImagePath (a readable image file) must be set.
type ClipboardWriteParams struct {
	Text        string `json:"text,omitempty"`
	ImageBase64 string `json:"imageBase64,omitempty"`
	ImagePath   string `json:"imagePath,omitempty"`
}

// ClipboardWriteResult reports the history item created by a clipboard write.
type ClipboardWriteResult struct {
	ItemID string `json:"itemId,omitempty"`
}

// NotifyParams asks the host to show a user-facing notice.
type NotifyParams struct {
	Kind    string `json:"kind,omitempty"`
	Title   string `json:"title"`
	Message string `json:"message,omitempty"`
}

// ConfigParams carries the plugin's full configuration values. It is the
// result of host.config.get and the payload of config.changed.
type ConfigParams struct {
	Config map[string]any `json:"config"`
}

// StorageGetResult is the result of host.storage.get.
type StorageGetResult struct {
	Value json.RawMessage `json:"value,omitempty"`
	Found bool            `json:"found"`
}

// StorageSetParams writes one JSON value into the plugin's key-value store.
type StorageSetParams struct {
	Key   string          `json:"key"`
	Value json.RawMessage `json:"value"`
}

// OCRRecognizeParams is the request payload of the ocr capability.
type OCRRecognizeParams struct {
	ImagePath string   `json:"imagePath"`
	Languages []string `json:"languages,omitempty"`
}

// OCRBlock is one recognized text fragment. Bounds are normalized to the
// image size (0..1) with the origin at the top-left corner when present.
type OCRBlock struct {
	Text       string      `json:"text"`
	Confidence float64     `json:"confidence,omitempty"`
	Bounds     *[4]float64 `json:"bounds,omitempty"`
}

// OCRRecognizeResult is the result of ocr.recognize. Text is always set.
type OCRRecognizeResult struct {
	Text     string     `json:"text"`
	Blocks   []OCRBlock `json:"blocks,omitempty"`
	Provider string     `json:"provider,omitempty"`
}

// rpcMessage is the union envelope used in both directions.
type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

// majorVersion extracts the leading numeric component of a protocol version
// such as "1" or "1.2".
func majorVersion(version string) string {
	for i := 0; i < len(version); i++ {
		if version[i] == '.' {
			return version[:i]
		}
	}
	return version
}

// CompatibleProtocol reports whether two protocol versions share a major
// version and are therefore wire-compatible.
func CompatibleProtocol(a, b string) bool {
	return a != "" && b != "" && majorVersion(a) == majorVersion(b)
}
