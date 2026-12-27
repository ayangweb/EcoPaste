package plugin

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

// TestMain lets the test binary act as a real plugin executable: when the host
// spawns it with ECOPASTE_PLUGIN_DIR pointing at a package that contains
// testplugin.json, it runs the plugin server instead of the test suite. This
// exercises real process spawning, pipes, crashes and signals without building
// separate binaries.
func TestMain(m *testing.M) {
	if dir := os.Getenv("ECOPASTE_PLUGIN_DIR"); dir != "" {
		if _, err := os.Stat(filepath.Join(dir, "testplugin.json")); err == nil {
			if loadBehavior(dir).Mode == "raw_bad_protocol" {
				os.Exit(runRawBadProtocol())
			}
			os.Exit(runTestPlugin())
		}
	}
	os.Exit(m.Run())
}

type testBehavior struct {
	Mode         string `json:"mode,omitempty"`
	CrashDelayMS int    `json:"crashDelayMs,omitempty"`
}

var (
	tpMu           sync.Mutex
	tpConfig       = map[string]any{}
	tpEvents       []pluginapi.ClipboardChangedParams
	tpConfigEvents int
	tpServer       *pluginapi.Server
)

// runRawBadProtocol speaks just enough JSON-RPC to negotiate an unsupported
// protocol version, bypassing pluginapi's own validation so the host-side
// compatibility check is exercised.
func runRawBadProtocol() int {
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		var message struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &message); err != nil || len(message.ID) == 0 {
			continue
		}
		result := `{}`
		if message.Method == "plugin.initialize" {
			result = `{"protocolVersion":"2"}`
		}
		fmt.Fprintf(os.Stdout, `{"jsonrpc":"2.0","id":%s,"result":%s}`+"\n", message.ID, result)
	}
	return 0
}

func runTestPlugin() int {
	dir := os.Getenv("ECOPASTE_PLUGIN_DIR")
	dataDir := os.Getenv("ECOPASTE_PLUGIN_DATA_DIR")
	behavior := loadBehavior(dir)
	initParams := pluginapi.InitializeParams{}

	writeMarker := func(name string) {
		_ = os.WriteFile(filepath.Join(dataDir, name), []byte(time.Now().Format(time.RFC3339Nano)), 0o600)
	}

	handlers := pluginapi.Handlers{
		Initialize: func(ctx context.Context, params pluginapi.InitializeParams) (pluginapi.InitializeResult, error) {
			raw, _ := json.MarshalIndent(params, "", "  ")
			_ = os.WriteFile(filepath.Join(dataDir, "init.json"), raw, 0o600)
			tpMu.Lock()
			initParams = params
			tpConfig = cloneMap(params.Config)
			tpMu.Unlock()
			switch behavior.Mode {
			case "hang_init":
				select {}
			case "bad_protocol":
				return pluginapi.InitializeResult{ProtocolVersion: "2"}, nil
			case "init_error":
				return pluginapi.InitializeResult{}, pluginapi.NewError(pluginapi.CodeInternalError, "init exploded")
			case "crash_always":
				delay := behavior.CrashDelayMS
				if delay <= 0 {
					delay = 10
				}
				go func() {
					time.Sleep(time.Duration(delay) * time.Millisecond)
					os.Exit(8)
				}()
			case "crash_once":
				marker := filepath.Join(dataDir, "crashed-once")
				file, err := os.OpenFile(marker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
				if err == nil {
					_ = file.Close()
					go func() {
						time.Sleep(30 * time.Millisecond)
						os.Exit(9)
					}()
				}
			}
			return pluginapi.InitializeResult{Name: "Test Plugin", Version: "1.0.0"}, nil
		},
		Shutdown: func(ctx context.Context) error {
			if behavior.Mode == "stall_shutdown" {
				time.Sleep(10 * time.Second)
				return nil
			}
			writeMarker("shutdown.marker")
			return nil
		},
		Command: func(ctx context.Context, name string, input map[string]any) (pluginapi.CommandResult, error) {
			switch name {
			case "echo":
				return pluginapi.CommandResult{
					Message: fmt.Sprint(input["value"]),
					Data: map[string]any{
						"greeting": tpConfigString("greeting"),
						"id":       tpServer.PluginContext().ID,
						"locale":   tpServer.Locale(),
					},
				}, nil
			case "config":
				tpMu.Lock()
				cfg := cloneMap(tpConfig)
				tpMu.Unlock()
				return pluginapi.CommandResult{Data: map[string]any{"config": cfg}}, nil
			case "config-events":
				tpMu.Lock()
				count := tpConfigEvents
				tpMu.Unlock()
				return pluginapi.CommandResult{Data: map[string]any{"count": count}}, nil
			case "get-config-rpc":
				cfg, err := tpServer.GetConfig(ctx)
				if err != nil {
					return pluginapi.CommandResult{}, err
				}
				return pluginapi.CommandResult{Data: map[string]any{"config": cfg}}, nil
			case "events":
				tpMu.Lock()
				events := append([]pluginapi.ClipboardChangedParams(nil), tpEvents...)
				tpMu.Unlock()
				return pluginapi.CommandResult{Data: map[string]any{"events": events}}, nil
			case "crash":
				os.Exit(7)
			case "panic":
				panic("boom")
			case "fail":
				return pluginapi.CommandResult{}, pluginapi.NewError(pluginapi.CodeInvalidParams, "command failed deliberately")
			case "write":
				text, _ := input["text"].(string)
				result, err := tpServer.WriteClipboard(ctx, pluginapi.ClipboardWriteParams{Text: text})
				if err != nil {
					return pluginapi.CommandResult{}, err
				}
				return pluginapi.CommandResult{Data: map[string]any{"itemId": result.ItemID}}, nil
			case "notify":
				kind, _ := input["kind"].(string)
				title, _ := input["title"].(string)
				message, _ := input["message"].(string)
				if err := tpServer.Notify(ctx, pluginapi.NotifyParams{Kind: kind, Title: title, Message: message}); err != nil {
					return pluginapi.CommandResult{}, err
				}
				return pluginapi.CommandResult{}, nil
			case "storage-set":
				key, _ := input["key"].(string)
				if err := tpServer.StorageSet(ctx, key, input["value"]); err != nil {
					return pluginapi.CommandResult{}, err
				}
				return pluginapi.CommandResult{}, nil
			case "storage-get":
				key, _ := input["key"].(string)
				raw, found, err := tpServer.StorageGet(ctx, key)
				if err != nil {
					return pluginapi.CommandResult{}, err
				}
				return pluginapi.CommandResult{Data: map[string]any{"found": found, "value": string(raw)}}, nil
			case "storage-delete":
				key, _ := input["key"].(string)
				if err := tpServer.StorageDelete(ctx, key); err != nil {
					return pluginapi.CommandResult{}, err
				}
				return pluginapi.CommandResult{}, nil
			case "sleep":
				ms := 0.0
				if v, ok := input["ms"].(float64); ok {
					ms = v
				}
				time.Sleep(time.Duration(ms) * time.Millisecond)
				return pluginapi.CommandResult{Message: "done"}, nil
			case "init-id":
				tpMu.Lock()
				id := initParams.Plugin.ID
				perms := append([]string(nil), initParams.Permissions...)
				tpMu.Unlock()
				return pluginapi.CommandResult{Data: map[string]any{"id": id, "permissions": perms}}, nil
			}
			return pluginapi.CommandResult{}, pluginapi.NewError(pluginapi.CodeMethodNotFound, "unknown command "+name)
		},
		OCRRecognize: func(ctx context.Context, params pluginapi.OCRRecognizeParams) (pluginapi.OCRRecognizeResult, error) {
			return pluginapi.OCRRecognizeResult{Text: "ocr:" + params.ImagePath, Provider: "test-plugin"}, nil
		},
		OnClipboardChanged: func(ctx context.Context, params pluginapi.ClipboardChangedParams) {
			tpMu.Lock()
			tpEvents = append(tpEvents, params)
			tpMu.Unlock()
		},
		OnConfigChanged: func(ctx context.Context, config map[string]any) {
			tpMu.Lock()
			tpConfig = cloneMap(config)
			tpConfigEvents++
			tpMu.Unlock()
		},
	}
	tpServer = pluginapi.NewServer("Test Plugin", "1.0.0", handlers)
	if err := tpServer.Run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "test plugin error:", err)
		return 1
	}
	return 0
}

func loadBehavior(dir string) testBehavior {
	var behavior testBehavior
	data, err := os.ReadFile(filepath.Join(dir, "testplugin.json"))
	if err != nil {
		return behavior
	}
	_ = json.Unmarshal(data, &behavior)
	return behavior
}

func tpConfigString(key string) string {
	tpMu.Lock()
	defer tpMu.Unlock()
	value, _ := tpConfig[key].(string)
	return value
}

type stubHost struct {
	mu          sync.Mutex
	writes      []stubWrite
	writeResult pluginapi.ClipboardWriteResult
	writeErr    error
	notices     []stubNotice
}

type stubWrite struct {
	pluginID string
	params   pluginapi.ClipboardWriteParams
}

type stubNotice struct {
	pluginID string
	notice   pluginapi.NotifyParams
}

func (h *stubHost) WriteClipboard(_ context.Context, pluginID string, params pluginapi.ClipboardWriteParams) (pluginapi.ClipboardWriteResult, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.writes = append(h.writes, stubWrite{pluginID: pluginID, params: params})
	return h.writeResult, h.writeErr
}

func (h *stubHost) Notify(pluginID string, notice pluginapi.NotifyParams) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.notices = append(h.notices, stubNotice{pluginID: pluginID, notice: notice})
}

func (h *stubHost) writeCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.writes)
}

func (h *stubHost) lastWrite() stubWrite {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.writes[len(h.writes)-1]
}

func (h *stubHost) noticeCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.notices)
}

func (h *stubHost) lastNotice() stubNotice {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.notices[len(h.notices)-1]
}

type testEnv struct {
	t       *testing.T
	base    string
	bundled string
	user    string
	config  string
	state   string
	logs    string
	host    *stubHost
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	base := t.TempDir()
	env := &testEnv{
		t:       t,
		base:    base,
		bundled: filepath.Join(base, "bundled"),
		user:    filepath.Join(base, "user"),
		config:  filepath.Join(base, "config", "plugins"),
		state:   filepath.Join(base, "state", "plugins"),
		logs:    filepath.Join(base, "logs", "plugins"),
		host:    &stubHost{writeResult: pluginapi.ClipboardWriteResult{ItemID: "item-1"}},
	}
	for _, dir := range []string{env.bundled, env.user} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return env
}

func (env *testEnv) install(root, dirName string, manifest, behavior map[string]any) string {
	env.t.Helper()
	full := map[string]any{
		"id":         dirName,
		"name":       "Test Plugin",
		"version":    "1.0.0",
		"apiVersion": "1",
		"entry":      testPluginEntry(),
	}
	for key, value := range manifest {
		if value == nil {
			delete(full, key)
		} else {
			full[key] = value
		}
	}
	dir := filepath.Join(root, dirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		env.t.Fatal(err)
	}
	manifestData, err := json.MarshalIndent(full, "", "  ")
	if err != nil {
		env.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ManifestFileName), manifestData, 0o644); err != nil {
		env.t.Fatal(err)
	}
	if behavior == nil {
		behavior = map[string]any{}
	}
	behaviorData, err := json.Marshal(behavior)
	if err != nil {
		env.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "testplugin.json"), behaviorData, 0o644); err != nil {
		env.t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		env.t.Fatal(err)
	}
	binary := filepath.Join(dir, testPluginEntry())
	if err := os.Symlink(exe, binary); err != nil {
		copyExecutable(env.t, exe, binary)
	}
	return dir
}

// writeManifest writes a complete manifest into an existing plugin directory,
// filling the standard fields from simpleManifest and using dirName as ID.
func (env *testEnv) writeManifest(dir, id string, manifest map[string]any) {
	env.t.Helper()
	full := simpleManifest(map[string]any{
		"id": id, "name": "Test Plugin", "version": "1.0.0", "apiVersion": "1", "entry": testPluginEntry(),
		"commands": testCommands(), "permissions": []string{},
	})
	for key, value := range manifest {
		if value == nil {
			delete(full, key)
		} else {
			full[key] = value
		}
	}
	data, err := json.MarshalIndent(full, "", "  ")
	if err != nil {
		env.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ManifestFileName), data, 0o644); err != nil {
		env.t.Fatal(err)
	}
}

func testPluginEntry() string {
	if runtime.GOOS == "windows" {
		return "plugin-bin.exe"
	}
	return "plugin-bin"
}

func copyExecutable(t *testing.T, source, target string) {
	t.Helper()
	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, data, 0o755); err != nil {
		t.Fatal(err)
	}
}

func (env *testEnv) setBehavior(dir string, behavior map[string]any) {
	env.t.Helper()
	data, err := json.Marshal(behavior)
	if err != nil {
		env.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "testplugin.json"), data, 0o644); err != nil {
		env.t.Fatal(err)
	}
}

func (env *testEnv) manager(configure func(*Options)) *Manager {
	env.t.Helper()
	opts := Options{
		Roots: []Root{
			{Dir: env.bundled, Source: SourceBundled},
			{Dir: env.user, Source: SourceUser},
		},
		ConfigDir:         env.config,
		StateDir:          env.state,
		LogDir:            env.logs,
		HostVersion:       "2.0.0",
		Host:              env.host,
		Locale:            func() string { return "zh-CN" },
		Logf:              env.t.Logf,
		InitializeTimeout: 2 * time.Second,
		ShutdownTimeout:   500 * time.Millisecond,
		CallTimeout:       2 * time.Second,
		MaxRestarts:       3,
		RestartBackoff:    20 * time.Millisecond,
		MaxRestartBackoff: 100 * time.Millisecond,
		StableUptime:      5 * time.Second,
		PingInterval:      0,
	}
	if configure != nil {
		configure(&opts)
	}
	manager := NewManager(opts)
	if err := manager.Load(context.Background()); err != nil {
		env.t.Fatalf("Load: %v", err)
	}
	env.t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := manager.Close(ctx); err != nil {
			env.t.Errorf("Close: %v", err)
		}
	})
	return manager
}

func waitFor(t *testing.T, timeout time.Duration, description string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out after %s waiting for %s", timeout, description)
}

func waitState(t *testing.T, manager *Manager, id, state string) Info {
	t.Helper()
	var info Info
	waitFor(t, 5*time.Second, fmt.Sprintf("%s to become %s", id, state), func() bool {
		var ok bool
		info, ok = manager.Get(id)
		return ok && info.State == state
	})
	return info
}

func requireNoError(t *testing.T, err error, context string) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", context, err)
	}
}

func requireErrorContains(t *testing.T, err error, substring string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error containing %q, got nil", substring)
	}
	if !strings.Contains(err.Error(), substring) {
		t.Fatalf("error %q does not contain %q", err.Error(), substring)
	}
}

// testCommands declares every command the test plugin implements so host-side
// input validation and command lookup are exercised for real.
func testCommands() []any {
	field := func(key, kind string, required bool) map[string]any {
		return map[string]any{"key": key, "type": kind, "title": key, "required": required}
	}
	command := func(id string, inputs ...any) map[string]any {
		return map[string]any{"id": id, "title": id, "inputs": inputs}
	}
	return []any{
		command("echo", field("value", "string", false)),
		command("config"),
		command("config-events"),
		command("get-config-rpc"),
		command("events"),
		command("crash"),
		command("panic"),
		command("fail"),
		command("write", field("text", "string", true)),
		command("notify", field("kind", "string", false), field("title", "string", false), field("message", "string", false)),
		command("storage-set", field("key", "string", true), field("value", "string", true)),
		command("storage-get", field("key", "string", true)),
		command("storage-delete", field("key", "string", true)),
		command("sleep", field("ms", "number", true)),
		command("init-id"),
	}
}

func readInitParams(t *testing.T, dataDir string) pluginapi.InitializeParams {
	t.Helper()
	var params pluginapi.InitializeParams
	waitFor(t, 3*time.Second, "init.json to exist", func() bool {
		data, err := os.ReadFile(filepath.Join(dataDir, "init.json"))
		if err != nil {
			return false
		}
		return json.Unmarshal(data, &params) == nil
	})
	return params
}

func runCommand(t *testing.T, manager *Manager, id, command string, input map[string]any) pluginapi.CommandResult {
	t.Helper()
	result, err := manager.RunCommand(context.Background(), id, command, input)
	if err != nil {
		t.Fatalf("RunCommand(%s, %s): %v", id, command, err)
	}
	return result
}

func asRPCError(t *testing.T, err error) *pluginapi.RPCError {
	t.Helper()
	var rpcErr *pluginapi.RPCError
	if !errors.As(err, &rpcErr) {
		t.Fatalf("expected *pluginapi.RPCError, got %T: %v", err, err)
	}
	return rpcErr
}
