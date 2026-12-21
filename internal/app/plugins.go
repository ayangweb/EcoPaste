package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/plugin"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
	"github.com/nsgo-dev/nsgo/core"
)

const maxPluginImageBytes = 16 << 20

// officialPlugins lists the official plugins shown in production. Online
// distribution is intentionally not wired yet; production builds only expose
// this catalog placeholder until the download source is designed separately.
var officialPlugins = []string{"wechat-ime", "ocr"}

const localPluginPackagesEnv = "ECOPASTE_LOCAL_PLUGIN_DIR"

// pluginStorageMode is a seam for tests to verify development and production
// plugin sources never mix.
var pluginStorageMode = storage.Mode

func (r *clipboardRuntime) pluginInstaller() (*plugin.Installer, error) {
	if r == nil || r.paths == nil {
		return nil, clipboardServiceDown()
	}
	return plugin.NewInstaller(plugin.InstallerOptions{
		RootDir: filepath.Join(r.paths.Root, "plugins"),
		GOOS:    runtime.GOOS,
		GOARCH:  runtime.GOARCH,
	})
}

// pluginCatalog returns installable plugins for the current distribution mode.
// Development builds only read locally built packages; production builds never
// fall back to local files and will use the future online source instead.
func (r *clipboardRuntime) pluginCatalog() []presentation.SettingsPluginCatalogItem {
	if pluginStorageMode() != storage.Dev {
		return officialPluginCatalog(r.pluginManager())
	}
	return r.localPluginCatalog()
}

func (r *clipboardRuntime) localPluginCatalog() []presentation.SettingsPluginCatalogItem {
	installer, err := r.pluginInstaller()
	if err != nil {
		return nil
	}
	dir := localPluginPackageDir()
	packages, err := installer.ScanPackages(dir)
	if err != nil {
		slog.Warn("scan local plugin packages", "module", "app.plugins", "dir", dir, "error", err)
		return nil
	}
	manager := r.pluginManager()
	locale := string(i18n.Current())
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
	// Keep installed user plugins visible for uninstall even if their local
	// package was removed after installation.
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

func officialPluginCatalog(manager *plugin.Manager) []presentation.SettingsPluginCatalogItem {
	items := make([]presentation.SettingsPluginCatalogItem, 0, len(officialPlugins))
	for _, id := range officialPlugins {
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

func (r *clipboardRuntime) installOfficialPlugin(ctx context.Context, id string) (string, error) {
	if pluginStorageMode() != storage.Dev {
		return "", i18n.Error(i18n.PluginOnlineUnavailable)
	}
	installer, err := r.pluginInstaller()
	if err != nil {
		return "", err
	}
	dir := localPluginPackageDir()
	packages, err := installer.ScanPackages(dir)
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
	manager := r.pluginManager()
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
	}
	if r.ocr != nil {
		r.triggerOCRBackfillWhenReady()
	}
	name := manifest.Name.Resolve(string(i18n.Current()))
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
// semver upgrade over the installed version. Same-version reinstall and
// downgrades are not treated as updates.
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

func (r *clipboardRuntime) uninstallOfficialPlugin(ctx context.Context, id string) (string, error) {
	installer, err := r.pluginInstaller()
	if err != nil {
		return "", err
	}
	manager := r.pluginManager()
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
			slog.Warn("remove plugin data after uninstall", "module", "app.plugins", "id", id, "error", err)
		}
	}
	return i18n.Tf(i18n.PluginUninstalled, name), nil
}

// localPluginPackageDir resolves the directory holding locally built plugin
// packages. ECOPASTE_LOCAL_PLUGIN_DIR overrides the repository default
// build/plugins/packages, which is discovered from the working directory or
// from development app builds under build/.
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

// pluginHost bridges plugin RPC calls to EcoPaste's clipboard service and
// native notices. It lives in the app layer so the plugin runtime stays free
// of platform dependencies.
type pluginHost struct {
	runtime *clipboardRuntime
}

func (h *pluginHost) WriteClipboard(ctx context.Context, pluginID string, params pluginapi.ClipboardWriteParams) (pluginapi.ClipboardWriteResult, error) {
	if h.runtime == nil || h.runtime.service == nil {
		return pluginapi.ClipboardWriteResult{}, pluginapi.NewError(pluginapi.CodeUnavailable, "clipboard service is unavailable")
	}
	payload, err := clipboardPayloadFromPlugin(params)
	if err != nil {
		return pluginapi.ClipboardWriteResult{}, pluginapi.NewError(pluginapi.CodeInvalidParams, err.Error())
	}
	runtime := h.runtime
	if runtime.service.Writer == nil {
		return pluginapi.ClipboardWriteResult{}, pluginapi.NewError(pluginapi.CodeUnavailable, "pasteboard writer is unavailable")
	}
	write := func() (int, bool, error) {
		return runtime.service.Writer.Write(clipboard.WritePayload{Text: payload.Text, PNG: payload.PNG})
	}
	var writeErr error
	if runtime.service.Guard != nil {
		writeErr = runtime.service.Guard.Write(write)
	} else {
		_, _, writeErr = write()
	}
	if writeErr != nil {
		return pluginapi.ClipboardWriteResult{}, pluginapi.NewError(pluginapi.CodeUnavailable, "write pasteboard: "+writeErr.Error())
	}
	id, captured, _, err := runtime.service.CaptureDetailed(ctx, payload, clipboard.SourceApp{})
	if err != nil {
		return pluginapi.ClipboardWriteResult{}, pluginapi.NewError(pluginapi.CodeUnavailable, "record clipboard item: "+err.Error())
	}
	if !captured {
		return pluginapi.ClipboardWriteResult{}, pluginapi.NewError(pluginapi.CodeUnavailable, "clipboard content was not accepted by history policy")
	}
	runtime.Signal()
	runtime.publishClipboardEvent(payload, pluginapi.PluginOrigin(pluginID), id)
	if len(payload.PNG) > 0 {
		runtime.ocr.Enqueue(id)
	}
	return pluginapi.ClipboardWriteResult{ItemID: id}, nil
}

func (h *pluginHost) Notify(_ string, notice pluginapi.NotifyParams) {
	kind := macos.NoticeInfo
	switch notice.Kind {
	case pluginapi.NoticeSuccess:
		kind = macos.NoticeSuccess
	case pluginapi.NoticeWarning:
		kind = macos.NoticeWarning
	case pluginapi.NoticeError:
		kind = macos.NoticeError
	}
	showNotice(macos.Notice{Kind: kind, Title: notice.Title, Message: notice.Message})
}

func clipboardPayloadFromPlugin(params pluginapi.ClipboardWriteParams) (clipboard.Payload, error) {
	switch {
	case params.Text != "":
		return clipboard.Payload{Text: params.Text}, nil
	case params.ImageBase64 != "":
		data, err := base64.StdEncoding.DecodeString(params.ImageBase64)
		if err != nil {
			return clipboard.Payload{}, fmt.Errorf("imageBase64 is not valid base64")
		}
		pngBytes, err := normalizePluginPNG(data)
		if err != nil {
			return clipboard.Payload{}, err
		}
		return clipboard.Payload{PNG: pngBytes}, nil
	case params.ImagePath != "":
		data, err := readPluginImageFile(params.ImagePath)
		if err != nil {
			return clipboard.Payload{}, err
		}
		pngBytes, err := normalizePluginPNG(data)
		if err != nil {
			return clipboard.Payload{}, err
		}
		return clipboard.Payload{PNG: pngBytes}, nil
	}
	return clipboard.Payload{}, fmt.Errorf("text, imageBase64 or imagePath is required")
}

func readPluginImageFile(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("read imagePath: %w", err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("imagePath is a directory")
	}
	if info.Size() > maxPluginImageBytes {
		return nil, fmt.Errorf("image exceeds %d bytes", maxPluginImageBytes)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("read imagePath: %w", err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxPluginImageBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read imagePath: %w", err)
	}
	if len(data) > maxPluginImageBytes {
		return nil, fmt.Errorf("image exceeds %d bytes", maxPluginImageBytes)
	}
	return data, nil
}

// normalizePluginPNG validates that data is a decodable image and converts
// non-PNG formats (JPEG, GIF) to PNG so the pasteboard always receives PNG.
func normalizePluginPNG(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("image is empty")
	}
	if len(data) > maxPluginImageBytes {
		return nil, fmt.Errorf("image exceeds %d bytes", maxPluginImageBytes)
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("image is not decodable: %w", err)
	}
	if config.Width <= 0 || config.Height <= 0 {
		return nil, fmt.Errorf("image has invalid dimensions")
	}
	if format == "png" {
		if _, err := png.DecodeConfig(bytes.NewReader(data)); err != nil {
			return nil, fmt.Errorf("image is not decodable: %w", err)
		}
		return data, nil
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("image is not decodable: %w", err)
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, decoded); err != nil {
		return nil, fmt.Errorf("encode png: %w", err)
	}
	if buffer.Len() > maxPluginImageBytes {
		return nil, fmt.Errorf("image exceeds %d bytes after conversion", maxPluginImageBytes)
	}
	return buffer.Bytes(), nil
}

// publishClipboardEvent forwards a clipboard change to plugins holding
// clipboard.read. origin is empty for external copies and plugin:<id> for
// writes made through a plugin.
func (r *clipboardRuntime) publishClipboardEvent(payload clipboard.Payload, origin, itemID string) {
	plugins := r.pluginManager()
	if plugins == nil {
		return
	}
	event := pluginapi.ClipboardChangedParams{Origin: origin}
	switch {
	case len(payload.Files) > 0:
		event.Kind = pluginapi.ClipboardKindFiles
		event.Files = append([]string(nil), payload.Files...)
	case len(payload.PNG) > 0:
		event.Kind = pluginapi.ClipboardKindImage
		event.ImagePath = r.itemImagePath(context.Background(), itemID)
	case payload.Text != "" || payload.HTML != "" || payload.RTF != "":
		event.Kind = pluginapi.ClipboardKindText
		event.Text = payload.Text
	default:
		return
	}
	plugins.PublishClipboardChanged(event)
}

// itemImagePath resolves the stored file of a captured image item so plugins
// that need a file path (rather than bytes) can read it without the host
// copying the image again.
func (r *clipboardRuntime) itemImagePath(ctx context.Context, itemID string) string {
	if r == nil || itemID == "" || r.db == nil || r.images == nil {
		return ""
	}
	item, err := r.db.FindByID(ctx, itemID)
	if err != nil || item == nil || item.Kind != database.KindImage || item.Content == "" {
		return ""
	}
	return r.images.OriginPath(item.Content)
}

// startPlugins discovers and starts enabled plugins. Failures are logged and
// never prevent EcoPaste from running.
func startPlugins(paths *storage.Paths, runtime *clipboardRuntime) *plugin.Manager {
	if paths == nil {
		return nil
	}
	userDir := filepath.Join(paths.Root, "plugins")
	if err := os.MkdirAll(userDir, 0o755); err != nil {
		slog.Warn("create user plugin directory", "module", "app.plugins", "error", err)
	}
	roots := []plugin.Root{{Dir: userDir, Source: plugin.SourceUser}}
	manager := plugin.NewManager(plugin.Options{
		Roots:       roots,
		ConfigDir:   filepath.Join(paths.Config, "plugins"),
		StateDir:    filepath.Join(paths.State, "plugins"),
		LogDir:      filepath.Join(paths.Logs, "plugins"),
		HostVersion: core.App().Version,
		Host:        &pluginHost{runtime: runtime},
		Locale:      func() string { return string(i18n.Current()) },
		Logf: func(format string, args ...any) {
			slog.Warn(fmt.Sprintf(format, args...), "module", "app.plugins")
		},
	})
	if err := manager.Load(context.Background()); err != nil {
		slog.Error("load plugins", "module", "app.plugins", "error", err)
		return nil
	}
	if runtime != nil {
		runtime.setPluginManager(manager)
		runtime.triggerOCRBackfillWhenReady()
	}
	return manager
}

func closePlugins(manager *plugin.Manager) {
	if manager == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := manager.Close(ctx); err != nil {
		slog.Warn("close plugins", "module", "app.plugins", "error", err)
	}
}
