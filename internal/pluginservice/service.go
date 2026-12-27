// Package pluginservice owns EcoPaste's plugin lifecycle, configuration,
// command execution, clipboard bridge and OCR indexing for every desktop
// platform. Platform layers provide storage, clipboard, notification and UI
// seams through Options.
package pluginservice

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/plugin"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

const localPluginPackagesEnv = "ECOPASTE_LOCAL_PLUGIN_DIR"

// Options carries the host services and platform facts used by a Service.
type Options struct {
	Paths       *storage.Paths
	DB          *database.DB
	Images      *storage.ImageStore
	Clipboard   *clipboard.Service
	Signal      func()
	Notify      func(pluginID string, notice pluginapi.NotifyParams)
	HostVersion string
	Locale      func() string
	Logf        func(format string, args ...any)
	Mode        func() string
	OS          string
	Arch        string
}

// Service coordinates plugin runtime operations for the desktop hosts.
type Service struct {
	opts Options

	clipboardRef atomic.Pointer[clipboard.Service]

	mu              sync.Mutex
	manager         *plugin.Manager
	ocr             *ocrIndexer
	ctx             context.Context
	cancel          context.CancelFunc
	started         bool
	closed          bool
	ocrReadyPending atomic.Bool
}

// New creates a plugin service. Start must be called before the manager exists.
func New(opts Options) *Service {
	if opts.DB == nil && opts.Clipboard != nil {
		opts.DB = opts.Clipboard.DB
	}
	if opts.Images == nil && opts.Clipboard != nil {
		opts.Images = opts.Clipboard.Images
	}
	if opts.Locale == nil {
		opts.Locale = func() string { return string(i18n.Current()) }
	}
	if opts.Logf == nil {
		opts.Logf = func(format string, args ...any) {
			slog.Warn(fmt.Sprintf(format, args...), "module", "plugins")
		}
	}
	if opts.Mode == nil {
		opts.Mode = storage.Mode
	}
	if opts.OS == "" {
		opts.OS = runtime.GOOS
	}
	if opts.Arch == "" {
		opts.Arch = runtime.GOARCH
	}
	service := &Service{opts: opts}
	service.clipboardRef.Store(opts.Clipboard)
	return service
}

// Start creates the plugin directories, loads installed plugins and starts
// background OCR indexing. Failures are returned to the caller; the service
// remains safe to inspect and Close afterwards.
func (s *Service) Start(parent context.Context) error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return fmt.Errorf("plugin service is closed")
	}
	if s.started {
		s.mu.Unlock()
		return nil
	}
	if s.opts.Paths == nil {
		s.mu.Unlock()
		return fmt.Errorf("plugin service: storage paths are unavailable")
	}
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	s.started = true
	s.ctx = ctx
	s.cancel = cancel
	userDir := filepath.Join(s.opts.Paths.Root, "plugins")
	if err := os.MkdirAll(userDir, 0o755); err != nil {
		s.opts.Logf("create user plugin directory: %v", err)
	}
	s.ocr = newOCRIndexer(ctx, s)
	s.mu.Unlock()

	manager := plugin.NewManager(plugin.Options{
		Roots:       []plugin.Root{{Dir: userDir, Source: plugin.SourceUser}},
		ConfigDir:   filepath.Join(s.opts.Paths.Config, "plugins"),
		StateDir:    filepath.Join(s.opts.Paths.State, "plugins"),
		LogDir:      filepath.Join(s.opts.Paths.Logs, "plugins"),
		HostVersion: s.opts.HostVersion,
		Host:        s,
		Locale:      s.opts.Locale,
		Logf:        s.opts.Logf,
		OS:          s.opts.OS,
		Arch:        s.opts.Arch,
	})
	if err := manager.Load(ctx); err != nil {
		s.opts.Logf("load plugins: %v", err)
		return err
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		closeManager(manager, s.opts.Logf)
		return fmt.Errorf("plugin service is closed")
	}
	s.manager = manager
	s.mu.Unlock()
	s.TriggerOCRBackfillWhenReady()
	return nil
}

// Close cancels background OCR work and stops all plugin processes. It is
// idempotent and safe on a nil service.
func (s *Service) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	cancel := s.cancel
	manager := s.manager
	ocr := s.ocr
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if ocr != nil {
		select {
		case <-ocr.done:
		case <-time.After(time.Second):
		}
	}
	if manager == nil {
		return nil
	}
	ctx, cancelManager := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelManager()
	return manager.Close(ctx)
}

func closeManager(manager *plugin.Manager, logf func(string, ...any)) {
	if manager == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := manager.Close(ctx); err != nil && logf != nil {
		logf("close plugins: %v", err)
	}
}

// SetClipboard binds or replaces the clipboard service used by plugin writes
// and history capture. Linux creates its clipboard runtime after the app scope
// exists and calls this once the runtime is ready.
func (s *Service) SetClipboard(service *clipboard.Service) {
	if s == nil {
		return
	}
	s.clipboardRef.Store(service)
}

// Clipboard returns the currently bound clipboard service.
func (s *Service) Clipboard() *clipboard.Service {
	if s == nil {
		return nil
	}
	return s.clipboardRef.Load()
}

// Manager returns the running plugin manager, or nil before Start succeeds.
func (s *Service) Manager() *plugin.Manager {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.manager
}

// PluginChanges exposes the manager change channel for settings refreshes.
func (s *Service) PluginChanges() <-chan struct{} {
	manager := s.Manager()
	if manager == nil {
		return nil
	}
	return manager.Changes()
}

func (s *Service) context() context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx != nil {
		return s.ctx
	}
	return context.Background()
}

func (s *Service) unavailable() error {
	return i18n.Error(i18n.ClipboardServiceDown)
}

func (s *Service) installer() (*plugin.Installer, error) {
	if s == nil || s.opts.Paths == nil {
		return nil, s.unavailable()
	}
	return plugin.NewInstaller(plugin.InstallerOptions{
		RootDir: filepath.Join(s.opts.Paths.Root, "plugins"),
		GOOS:    s.opts.OS,
		GOARCH:  s.opts.Arch,
	})
}

// officialPluginIDs lists the official plugins offered in production builds
// for the target platform. wechat-ime is macOS-only because its SDK requires
// darwin cgo and its manifest declares only a darwin entry.
func officialPluginIDs(goos string) []string {
	if goos == "darwin" {
		return []string{"wechat-ime", "ocr"}
	}
	return []string{"ocr"}
}

// PluginCatalog returns installable plugins for the current distribution mode.
func (s *Service) PluginCatalog() []presentation.SettingsPluginCatalogItem {
	if s == nil {
		return nil
	}
	if s.opts.Mode() != storage.Dev {
		return s.OfficialPluginCatalog()
	}
	return s.LocalPluginCatalog()
}

// OfficialPluginCatalog returns the built-in official plugin listing.
func (s *Service) OfficialPluginCatalog() []presentation.SettingsPluginCatalogItem {
	if s == nil {
		return nil
	}
	ids := officialPluginIDs(s.opts.OS)
	manager := s.Manager()
	items := make([]presentation.SettingsPluginCatalogItem, 0, len(ids))
	for _, id := range ids {
		item := presentation.SettingsPluginCatalogItem{ID: id}
		switch id {
		case "wechat-ime":
			item.Name = i18n.T(i18n.PluginCatalogWechatIMEName)
			item.Description = i18n.T(i18n.PluginCatalogWechatIMEDescription)
		case "ocr":
			item.Name = i18n.T(i18n.PluginCatalogOCRName)
			item.Description = i18n.T(i18n.PluginCatalogOCRDescription)
		}
		if manager != nil {
			if info, ok := manager.Get(id); ok {
				item.Installed = true
				item.InstalledVersion = info.Version
			}
		}
		items = append(items, item)
	}
	return items
}

// LocalPluginCatalog scans locally built plugin packages for development
// installs and keeps installed user plugins visible for uninstall.
func (s *Service) LocalPluginCatalog() []presentation.SettingsPluginCatalogItem {
	if s == nil {
		return nil
	}
	installer, err := s.installer()
	if err != nil {
		return nil
	}
	dir := localPluginPackageDir()
	packages, err := installer.ScanPackages(dir)
	if err != nil {
		s.opts.Logf("scan local plugin packages in %s: %v", dir, err)
		return nil
	}
	manager := s.Manager()
	locale := s.opts.Locale()
	items := make([]presentation.SettingsPluginCatalogItem, 0, len(packages))
	seen := map[string]bool{}
	for _, pkg := range packages {
		seen[pkg.PluginID] = true
		item := presentation.SettingsPluginCatalogItem{
			ID:               pkg.PluginID,
			Name:             pkg.Manifest.Name.Resolve(locale),
			Description:      pkg.Manifest.Description.Resolve(locale),
			AvailableVersion: pkg.Version,
		}
		if item.Name == "" {
			item.Name = pkg.PluginID
		}
		if manager != nil {
			if info, ok := manager.Get(pkg.PluginID); ok {
				item.Installed = true
				item.InstalledVersion = info.Version
				item.UpdateAvailable = pluginPackageNewer(pkg.Version, info.Version)
			}
		}
		items = append(items, item)
	}
	if manager != nil {
		for _, info := range manager.List() {
			if seen[info.ID] || info.Source != plugin.SourceUser {
				continue
			}
			name := info.Name
			if name == "" {
				name = info.ID
			}
			items = append(items, presentation.SettingsPluginCatalogItem{
				ID:               info.ID,
				Name:             name,
				Description:      info.Description,
				Installed:        true,
				InstalledVersion: info.Version,
			})
		}
	}
	return items
}

// Install installs, updates or reinstalls a plugin from locally built
// packages. Production builds do not yet have an online distribution source.
func (s *Service) Install(ctx context.Context, id string) (string, error) {
	if s.opts.Mode() != storage.Dev {
		return "", i18n.Error(i18n.PluginOnlineUnavailable)
	}
	installer, err := s.installer()
	if err != nil {
		return "", err
	}
	packages, err := installer.ScanPackages(localPluginPackageDir())
	if err != nil {
		return "", err
	}
	var selected *plugin.LocalPackage
	for index := range packages {
		if packages[index].PluginID == id {
			selected = &packages[index]
			break
		}
	}
	if selected == nil {
		return "", i18n.Error(i18n.PluginInstallLocalMissing)
	}
	manager := s.Manager()
	updating := false
	reinstalling := false
	if manager != nil {
		if info, ok := manager.Get(id); ok {
			reinstalling = true
			if pluginPackageNewer(selected.Version, info.Version) {
				updating = true
				reinstalling = false
			}
		}
	}
	manifest, err := installer.InstallArchive(ctx, selected.ArchivePath)
	if err != nil {
		return "", err
	}
	if manager != nil {
		if err := manager.Refresh(ctx); err != nil {
			return "", err
		}
		s.TriggerOCRBackfillWhenReady()
	}
	name := manifest.Name.Resolve(s.opts.Locale())
	if name == "" {
		name = manifest.ID
	}
	switch {
	case updating:
		return i18n.Tf(i18n.PluginUpdateDone, name, manifest.Version), nil
	case reinstalling:
		return i18n.Tf(i18n.PluginReinstalled, name, manifest.Version), nil
	default:
		return i18n.Tf(i18n.PluginInstallDone, name, manifest.Version), nil
	}
}

// pluginPackageNewer reports whether the local package version is a strict
// semver upgrade over the installed version.
func pluginPackageNewer(packageVersion, installedVersion string) bool {
	parsedPackage, err := plugin.ParseVersion(packageVersion)
	if err != nil {
		return false
	}
	parsedInstalled, err := plugin.ParseVersion(installedVersion)
	if err != nil {
		return false
	}
	return plugin.Compare(parsedPackage, parsedInstalled) > 0
}

// Uninstall disables and removes an installed plugin and its private data.
func (s *Service) Uninstall(ctx context.Context, id string) (string, error) {
	installer, err := s.installer()
	if err != nil {
		return "", err
	}
	manager := s.Manager()
	name := id
	if manager != nil {
		if info, ok := manager.Get(id); ok {
			if info.Name != "" {
				name = info.Name
			}
			if info.Enabled {
				if err := manager.SetEnabled(ctx, id, false); err != nil {
					return "", err
				}
			}
		}
	}
	if err := installer.Uninstall(id); err != nil {
		return "", err
	}
	if manager != nil {
		if err := manager.Refresh(ctx); err != nil {
			return "", err
		}
		if err := manager.RemoveData(id); err != nil {
			s.opts.Logf("remove plugin data after uninstall for %s: %v", id, err)
		}
	}
	return i18n.Tf(i18n.PluginUninstalled, name), nil
}

// SetEnabled enables or disables a plugin and starts OCR backfill after an
// enable so an OCR plugin can index the existing image history.
func (s *Service) SetEnabled(ctx context.Context, id string, enabled bool) error {
	manager := s.Manager()
	if manager == nil {
		return s.unavailable()
	}
	if err := manager.SetEnabled(ctx, id, enabled); err != nil {
		return err
	}
	if enabled {
		s.TriggerOCRBackfillWhenReady()
	}
	return nil
}

// UpdatePluginConfig validates and applies one plugin configuration field.
func (s *Service) UpdatePluginConfig(ctx context.Context, id, key string, value any) error {
	manager := s.Manager()
	if manager == nil {
		return s.unavailable()
	}
	info, ok := manager.Get(id)
	if !ok {
		return fmt.Errorf("plugin %s not found", id)
	}
	for _, field := range info.Config {
		if field.Key != key {
			continue
		}
		if field.Type == "number" {
			if text, ok := value.(string); ok {
				number, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
				if err != nil {
					return fmt.Errorf("plugin config %s/%s: %w", id, key, err)
				}
				value = number
			}
		}
		if err := manager.UpdateConfig(ctx, id, map[string]any{key: value}); err != nil {
			return err
		}
		if manager.HasCapability(pluginapi.CapabilityOCR) {
			s.TriggerOCRBackfillWhenReady()
		}
		return nil
	}
	return fmt.Errorf("plugin %s has no config field %q", id, key)
}

// RunPluginCommand converts declared numeric inputs and executes one plugin
// command, returning its formatted result message.
func (s *Service) RunPluginCommand(ctx context.Context, id, command string, input map[string]any) (string, error) {
	manager := s.Manager()
	if manager == nil {
		return "", s.unavailable()
	}
	info, ok := manager.Get(id)
	if !ok {
		return "", fmt.Errorf("plugin %s not found", id)
	}
	values := make(map[string]any, len(input))
	for key, value := range input {
		values[key] = value
	}
	for _, declared := range info.Commands {
		if declared.ID != command {
			continue
		}
		for _, field := range declared.Inputs {
			value, exists := values[field.Key]
			if !exists || field.Type != "number" {
				continue
			}
			if text, ok := value.(string); ok {
				number, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
				if err != nil {
					return "", fmt.Errorf("plugin command %s/%s input %s: %w", id, command, field.Key, err)
				}
				values[field.Key] = number
			}
		}
		break
	}
	result, err := manager.RunCommand(ctx, id, command, values)
	if err != nil {
		return "", err
	}
	return FormatCommandResult(result), nil
}

// FormatCommandResult renders a plugin command result as the trimmed message
// followed by indented JSON data when present.
func FormatCommandResult(result pluginapi.CommandResult) string {
	message := strings.TrimSpace(result.Message)
	if len(result.Data) == 0 {
		return message
	}
	data, err := json.MarshalIndent(result.Data, "", "  ")
	if err != nil {
		return message
	}
	if message == "" {
		return string(data)
	}
	return message + "\n" + string(data)
}

// SettingsPlugins converts the manager listing for the shared settings UI.
func (s *Service) SettingsPlugins() []presentation.SettingsPlugin {
	manager := s.Manager()
	if manager == nil {
		return nil
	}
	infos := manager.List()
	items := make([]presentation.SettingsPlugin, 0, len(infos))
	for _, info := range infos {
		items = append(items, s.SettingsPlugin(info))
	}
	return items
}

// SettingsPlugin converts plugin metadata into a presentation row.
func (s *Service) SettingsPlugin(info plugin.Info) presentation.SettingsPlugin {
	pluginInfo := presentation.SettingsPlugin{
		ID:          info.ID,
		Name:        info.Name,
		Author:      info.Author,
		Description: info.Description,
		Version:     info.Version,
		State:       info.State,
		Error:       info.Error,
		Enabled:     info.Enabled,
		Permissions: info.Permissions,
	}
	for _, field := range info.Config {
		pluginInfo.Config = append(pluginInfo.Config, s.SettingsPluginField(field))
	}
	for _, command := range info.Commands {
		converted := presentation.SettingsPluginCommand{ID: command.ID, Title: command.Title, Description: command.Description}
		for _, input := range command.Inputs {
			converted.Inputs = append(converted.Inputs, s.SettingsPluginField(input))
		}
		pluginInfo.Commands = append(pluginInfo.Commands, converted)
	}
	return pluginInfo
}

// SettingsPluginField converts plugin field metadata for the shared UI.
func (s *Service) SettingsPluginField(field plugin.FieldInfo) presentation.SettingsPluginField {
	converted := presentation.SettingsPluginField{
		Key: field.Key, Type: field.Type, Title: field.Title, Description: field.Description,
		Placeholder: field.Placeholder, Value: field.Value, Required: field.Required,
		Min: field.Min, Max: field.Max,
	}
	for _, option := range field.Options {
		converted.Options = append(converted.Options, presentation.SettingsPluginOption{Value: option.Value, Label: option.Label})
	}
	return converted
}

// localPluginPackageDir resolves the directory holding locally built plugin
// packages. ECOPASTE_LOCAL_PLUGIN_DIR overrides the repository default
// build/plugins/packages, discovered from the working directory or from
// development app builds under build/.
func localPluginPackageDir() string {
	if dir := strings.TrimSpace(os.Getenv(localPluginPackagesEnv)); dir != "" {
		return dir
	}
	if cwd, err := os.Getwd(); err == nil {
		if dir := existingPluginPackageDir(filepath.Join(cwd, "build", "plugins", "packages")); dir != "" {
			return dir
		}
	}
	executable, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(executable); err == nil {
		executable = resolved
	}
	dir := filepath.Dir(executable)
	for range 8 {
		if candidate := existingPluginPackageDir(filepath.Join(dir, "build", "plugins", "packages")); candidate != "" {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

func existingPluginPackageDir(dir string) string {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return ""
	}
	return dir
}
