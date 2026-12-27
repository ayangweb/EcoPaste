package plugin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

const (
	maxClipboardTextBytes  = 1 << 20
	maxClipboardImageBytes = 16 << 20
	maxStorageKeyBytes     = 128
	maxStorageValueBytes   = 1 << 20
	maxStorageKeys         = 1024
	maxNotifyTitleRunes    = 200
	maxNotifyMessageRunes  = 2000
)

var storageKeyPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

func permissionDenied(permission string) error {
	return pluginapi.Errorf(pluginapi.CodePermissionDenied, "permission %q is not granted", permission)
}

func (inst *instance) hasPermission(permission string) bool {
	return inst.permissions[permission]
}

// handleHostRequest dispatches a plugin-to-host RPC request. Every host API is
// gated by the permissions snapshot captured when the plugin started.
func (m *Manager) handleHostRequest(inst *instance, method string, params json.RawMessage) (any, error) {
	if !inst.initialized.Load() {
		return nil, pluginapi.NewError(pluginapi.CodeUnavailable, "host API is unavailable before initialize completes")
	}
	switch method {
	case pluginapi.MethodClipboardWrite:
		return m.handleClipboardWrite(inst, params)
	case pluginapi.MethodNotify:
		return m.handleNotify(inst, params)
	case pluginapi.MethodConfigGet:
		return m.handleConfigGet(inst), nil
	case pluginapi.MethodStorageGet:
		return m.handleStorageGet(inst, params)
	case pluginapi.MethodStorageSet:
		return m.handleStorageSet(inst, params)
	case pluginapi.MethodStorageDelete:
		return m.handleStorageDelete(inst, params)
	default:
		return nil, pluginapi.Errorf(pluginapi.CodeMethodNotFound, "method %q not found", method)
	}
}

func (m *Manager) handleClipboardWrite(inst *instance, params json.RawMessage) (any, error) {
	if !inst.hasPermission(pluginapi.PermissionClipboardWrite) {
		return nil, permissionDenied(pluginapi.PermissionClipboardWrite)
	}
	var request pluginapi.ClipboardWriteParams
	if err := json.Unmarshal(params, &request); err != nil {
		return nil, pluginapi.NewError(pluginapi.CodeInvalidParams, "invalid clipboard write params")
	}
	hasText := request.Text != ""
	hasBase64 := request.ImageBase64 != ""
	hasPath := request.ImagePath != ""
	switch {
	case !hasText && !hasBase64 && !hasPath:
		return nil, pluginapi.NewError(pluginapi.CodeInvalidParams, "text, imageBase64 or imagePath is required")
	case hasText && (hasBase64 || hasPath):
		return nil, pluginapi.NewError(pluginapi.CodeInvalidParams, "text and image cannot be written together")
	case hasBase64 && hasPath:
		return nil, pluginapi.NewError(pluginapi.CodeInvalidParams, "imageBase64 and imagePath cannot be used together")
	case hasText && len(request.Text) > maxClipboardTextBytes:
		return nil, pluginapi.Errorf(pluginapi.CodeInvalidParams, "text exceeds %d bytes", maxClipboardTextBytes)
	}
	if hasBase64 {
		decoded, err := base64.StdEncoding.DecodeString(request.ImageBase64)
		if err != nil {
			return nil, pluginapi.NewError(pluginapi.CodeInvalidParams, "imageBase64 is not valid base64")
		}
		if len(decoded) == 0 {
			return nil, pluginapi.NewError(pluginapi.CodeInvalidParams, "imageBase64 is empty")
		}
		if len(decoded) > maxClipboardImageBytes {
			return nil, pluginapi.Errorf(pluginapi.CodeInvalidParams, "image exceeds %d bytes", maxClipboardImageBytes)
		}
	}
	if hasPath && (len(request.ImagePath) > 4096 || strings.TrimSpace(request.ImagePath) == "") {
		return nil, pluginapi.NewError(pluginapi.CodeInvalidParams, "invalid imagePath")
	}
	if m.host == nil {
		return nil, pluginapi.NewError(pluginapi.CodeUnavailable, "host clipboard service is unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), m.callTimeout())
	defer cancel()
	result, err := m.host.WriteClipboard(ctx, inst.entry.id, request)
	if err != nil {
		return nil, hostError(err, "clipboard write failed")
	}
	return result, nil
}

func (m *Manager) handleNotify(inst *instance, params json.RawMessage) (any, error) {
	if !inst.hasPermission(pluginapi.PermissionNotifications) {
		return nil, permissionDenied(pluginapi.PermissionNotifications)
	}
	var request pluginapi.NotifyParams
	if err := json.Unmarshal(params, &request); err != nil {
		return nil, pluginapi.NewError(pluginapi.CodeInvalidParams, "invalid notify params")
	}
	notice := pluginapi.NotifyParams{
		Kind:    normalizeNoticeKind(request.Kind),
		Title:   truncateRunes(strings.TrimSpace(request.Title), maxNotifyTitleRunes),
		Message: truncateRunes(strings.TrimSpace(request.Message), maxNotifyMessageRunes),
	}
	if notice.Title == "" && notice.Message == "" {
		return nil, pluginapi.NewError(pluginapi.CodeInvalidParams, "title or message is required")
	}
	if m.host != nil {
		m.host.Notify(inst.entry.id, notice)
	}
	return struct{}{}, nil
}

func normalizeNoticeKind(kind string) string {
	switch kind {
	case pluginapi.NoticeSuccess, pluginapi.NoticeWarning, pluginapi.NoticeError:
		return kind
	default:
		return pluginapi.NoticeInfo
	}
}

func truncateRunes(value string, limit int) string {
	if limit <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

func (m *Manager) handleConfigGet(inst *instance) any {
	m.mu.Lock()
	values := cloneMap(inst.entry.configValues)
	m.mu.Unlock()
	return pluginapi.ConfigParams{Config: values}
}

func decodeStorageKey(params json.RawMessage) (string, error) {
	var request struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(params, &request); err != nil {
		return "", pluginapi.NewError(pluginapi.CodeInvalidParams, "invalid storage params")
	}
	if !storageKeyPattern.MatchString(request.Key) {
		return "", pluginapi.NewError(pluginapi.CodeInvalidParams, "invalid storage key")
	}
	return request.Key, nil
}

func (m *Manager) handleStorageGet(inst *instance, params json.RawMessage) (any, error) {
	if !inst.hasPermission(pluginapi.PermissionStorage) {
		return nil, permissionDenied(pluginapi.PermissionStorage)
	}
	key, err := decodeStorageKey(params)
	if err != nil {
		return nil, err
	}
	inst.entry.kvMu.Lock()
	value, ok := inst.entry.kv[key]
	var copied json.RawMessage
	if ok {
		copied = append(json.RawMessage(nil), value...)
	}
	inst.entry.kvMu.Unlock()
	if !ok {
		return pluginapi.StorageGetResult{Found: false}, nil
	}
	return pluginapi.StorageGetResult{Value: copied, Found: true}, nil
}

func (m *Manager) handleStorageSet(inst *instance, params json.RawMessage) (any, error) {
	if !inst.hasPermission(pluginapi.PermissionStorage) {
		return nil, permissionDenied(pluginapi.PermissionStorage)
	}
	var request pluginapi.StorageSetParams
	if err := json.Unmarshal(params, &request); err != nil {
		return nil, pluginapi.NewError(pluginapi.CodeInvalidParams, "invalid storage params")
	}
	if !storageKeyPattern.MatchString(request.Key) {
		return nil, pluginapi.NewError(pluginapi.CodeInvalidParams, "invalid storage key")
	}
	if len(request.Value) == 0 || !json.Valid(request.Value) {
		return nil, pluginapi.NewError(pluginapi.CodeInvalidParams, "storage value must be valid JSON")
	}
	if len(request.Value) > maxStorageValueBytes {
		return nil, pluginapi.Errorf(pluginapi.CodeInvalidParams, "storage value exceeds %d bytes", maxStorageValueBytes)
	}
	value := append(json.RawMessage(nil), request.Value...)
	entry := inst.entry
	entry.kvMu.Lock()
	defer entry.kvMu.Unlock()
	if entry.kv == nil {
		entry.kv = map[string]json.RawMessage{}
	}
	previous, existed := entry.kv[request.Key]
	if !existed && len(entry.kv) >= maxStorageKeys {
		return nil, pluginapi.Errorf(pluginapi.CodeInvalidParams, "storage key limit (%d) reached", maxStorageKeys)
	}
	entry.kv[request.Key] = value
	if err := m.store.saveStorage(inst.entry.id, entry.kv); err != nil {
		if existed {
			entry.kv[request.Key] = previous
		} else {
			delete(entry.kv, request.Key)
		}
		return nil, pluginapi.Errorf(pluginapi.CodeInternalError, "persist storage: %v", err)
	}
	return struct{}{}, nil
}

func (m *Manager) handleStorageDelete(inst *instance, params json.RawMessage) (any, error) {
	if !inst.hasPermission(pluginapi.PermissionStorage) {
		return nil, permissionDenied(pluginapi.PermissionStorage)
	}
	key, err := decodeStorageKey(params)
	if err != nil {
		return nil, err
	}
	entry := inst.entry
	entry.kvMu.Lock()
	defer entry.kvMu.Unlock()
	previous, existed := entry.kv[key]
	if !existed {
		return struct{}{}, nil
	}
	delete(entry.kv, key)
	if err := m.store.saveStorage(inst.entry.id, entry.kv); err != nil {
		entry.kv[key] = previous
		return nil, pluginapi.Errorf(pluginapi.CodeInternalError, "persist storage: %v", err)
	}
	return struct{}{}, nil
}

func hostError(err error, prefix string) error {
	if err == nil {
		return nil
	}
	var rpcErr *pluginapi.RPCError
	if errors.As(err, &rpcErr) {
		return rpcErr
	}
	return pluginapi.NewError(pluginapi.CodeUnavailable, fmt.Sprintf("%s: %v", prefix, err))
}
