package pluginservice

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/plugin"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

func pluginTestPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestClipboardPayloadFromPluginTextAndImages(t *testing.T) {
	payload, err := clipboardPayloadFromPlugin(pluginapi.ClipboardWriteParams{Text: "hello"})
	if err != nil || payload.Text != "hello" || len(payload.PNG) != 0 {
		t.Fatalf("text payload = %+v err=%v", payload, err)
	}

	pngBytes := pluginTestPNG(t)
	payload, err = clipboardPayloadFromPlugin(pluginapi.ClipboardWriteParams{ImageBase64: base64.StdEncoding.EncodeToString(pngBytes)})
	if err != nil || !bytes.Equal(payload.PNG, pngBytes) {
		t.Fatalf("png payload mismatch: err=%v len=%d", err, len(payload.PNG))
	}

	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	var jpegBuffer bytes.Buffer
	if err := jpeg.Encode(&jpegBuffer, img, nil); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "photo.jpg")
	if err := os.WriteFile(path, jpegBuffer.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	payload, err = clipboardPayloadFromPlugin(pluginapi.ClipboardWriteParams{ImagePath: path})
	if err != nil || len(payload.PNG) == 0 {
		t.Fatalf("jpeg path payload: err=%v len=%d", err, len(payload.PNG))
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(payload.PNG))
	if err != nil || format != "png" || config.Width != 3 || config.Height != 2 {
		t.Fatalf("converted image = %+v format=%s err=%v", config, format, err)
	}

	for name, params := range map[string]pluginapi.ClipboardWriteParams{
		"empty":      {},
		"bad base64": {ImageBase64: "!!!"},
		"not image":  {ImageBase64: base64.StdEncoding.EncodeToString([]byte("plain text"))},
		"bad path":   {ImagePath: filepath.Join(t.TempDir(), "missing.png")},
		"directory":  {ImagePath: t.TempDir()},
	} {
		if _, err := clipboardPayloadFromPlugin(params); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestLocalPluginPackageDirPrefersEnvironmentOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ECOPASTE_LOCAL_PLUGIN_DIR", dir)
	if got := localPluginPackageDir(); got != dir {
		t.Fatalf("localPluginPackageDir = %q, want %q", got, dir)
	}
}

func TestLocalPluginPackageDirFindsRepositoryPackagesFromWorkingDir(t *testing.T) {
	root := t.TempDir()
	packages := filepath.Join(root, "build", "plugins", "packages")
	if err := os.MkdirAll(packages, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ECOPASTE_LOCAL_PLUGIN_DIR", "")
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(previous) })
	resolved, err := filepath.EvalSymlinks(packages)
	if err != nil {
		t.Fatal(err)
	}
	if got := localPluginPackageDir(); got != packages && got != resolved {
		t.Fatalf("localPluginPackageDir = %q, want %q", got, packages)
	}
}

func writeLocalTestPluginPackage(t *testing.T, dir, id, version, content string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	entry := "bin/" + runtime.GOOS + "/" + runtime.GOARCH + "/demo"
	manifest, err := json.Marshal(map[string]any{
		"id": id, "name": map[string]string{"zh-CN": "本地测试插件", "en-US": "Local Test Plugin"},
		"description": map[string]string{"zh-CN": "本地插件包", "en-US": "Local package"},
		"version":     version, "apiVersion": "1", "minHostVersion": ">=2.0.0",
		"entry": map[string]string{runtime.GOOS + "/" + runtime.GOARCH: entry},
	})
	if err != nil {
		t.Fatal(err)
	}
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for name, data := range map[string]string{"plugin.json": string(manifest), entry: content} {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		if name != "plugin.json" {
			header.SetMode(0o755)
		}
		part, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(dir, plugin.PackageArchiveName(id, version))
	if err := os.WriteFile(archivePath, buffer.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(buffer.Bytes())
	if err := os.WriteFile(archivePath+".sha256", []byte(hex.EncodeToString(sum[:])+"  "+filepath.Base(archivePath)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return archivePath
}

func testPluginService(t *testing.T, mode string) (*Service, *plugin.Manager, *storage.Paths) {
	t.Helper()
	root := t.TempDir()
	paths := &storage.Paths{
		Root:   root,
		Config: filepath.Join(root, "config"),
		State:  filepath.Join(root, "state"),
		Logs:   filepath.Join(root, "logs"),
	}
	for _, dir := range []string{paths.Config, paths.State, paths.Logs, filepath.Join(root, "plugins")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	service := New(Options{
		Paths:       paths,
		HostVersion: "2.0.0",
		Locale:      func() string { return "zh-CN" },
		Mode:        func() string { return mode },
	})
	if err := service.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = service.Close()
	})
	manager := service.Manager()
	if manager == nil {
		t.Fatal("plugin manager did not start")
	}
	return service, manager, paths
}

func TestLocalPluginCatalogAndInstallFlow(t *testing.T) {
	packages := filepath.Join(t.TempDir(), "packages")
	writeLocalTestPluginPackage(t, packages, "demo", "1.0.0", "binary-one")
	t.Setenv("ECOPASTE_LOCAL_PLUGIN_DIR", packages)
	service, manager, paths := testPluginService(t, storage.Dev)

	catalog := service.PluginCatalog()
	if len(catalog) != 1 || catalog[0].ID != "demo" || catalog[0].Installed || catalog[0].AvailableVersion != "1.0.0" {
		t.Fatalf("initial local catalog = %+v", catalog)
	}
	result, err := service.Install(context.Background(), "demo")
	if err != nil || !strings.Contains(result, "1.0.0") {
		t.Fatalf("install result = %q, err=%v", result, err)
	}
	info, ok := manager.Get("demo")
	if !ok || info.Version != "1.0.0" || info.State != plugin.StateDisabled {
		t.Fatalf("installed plugin = %+v, ok=%v", info, ok)
	}
	entryPath := filepath.Join(paths.Root, "plugins", "demo", "bin", runtime.GOOS, runtime.GOARCH, "demo")
	if data, err := os.ReadFile(entryPath); err != nil || string(data) != "binary-one" {
		t.Fatalf("installed entry = %q, err=%v", data, err)
	}
	catalog = service.PluginCatalog()
	if len(catalog) != 1 || !catalog[0].Installed || catalog[0].InstalledVersion != "1.0.0" {
		t.Fatalf("installed catalog = %+v", catalog)
	}

	// Rebuilding the same version locally must reinstall the new binary.
	writeLocalTestPluginPackage(t, packages, "demo", "1.0.0", "binary-two")
	if result, err := service.Install(context.Background(), "demo"); err != nil || !strings.Contains(result, "1.0.0") {
		t.Fatalf("reinstall result = %q, err=%v", result, err)
	}
	if data, err := os.ReadFile(entryPath); err != nil || string(data) != "binary-two" {
		t.Fatalf("reinstalled entry = %q, err=%v", data, err)
	}

	// Installed plugins stay uninstallable even if the package file disappears.
	if err := os.Remove(filepath.Join(packages, plugin.PackageArchiveName("demo", "1.0.0"))); err != nil {
		t.Fatal(err)
	}
	catalog = service.PluginCatalog()
	if len(catalog) != 1 || !catalog[0].Installed || catalog[0].AvailableVersion != "" {
		t.Fatalf("catalog after removing package = %+v", catalog)
	}
	pluginConfigDir := filepath.Join(paths.Config, "plugins")
	if err := os.MkdirAll(pluginConfigDir, 0o700); err != nil {
		t.Fatal(err)
	}
	configFile := filepath.Join(pluginConfigDir, "demo.json")
	if err := os.WriteFile(configFile, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pluginDataDir := filepath.Join(paths.State, "plugins", "demo")
	if err := os.MkdirAll(pluginDataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDataDir, "storage.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Uninstall(context.Background(), "demo"); err != nil {
		t.Fatal(err)
	}
	if _, ok := manager.Get("demo"); ok {
		t.Fatal("plugin still present after uninstall")
	}
	if _, err := os.Stat(configFile); !os.IsNotExist(err) {
		t.Fatalf("plugin config still exists after uninstall: %v", err)
	}
	if _, err := os.Stat(pluginDataDir); !os.IsNotExist(err) {
		t.Fatalf("plugin data still exists after uninstall: %v", err)
	}
}

func TestProductionCatalogNeverUsesLocalPackages(t *testing.T) {
	packages := filepath.Join(t.TempDir(), "packages")
	writeLocalTestPluginPackage(t, packages, "demo", "1.0.0", "binary")
	t.Setenv("ECOPASTE_LOCAL_PLUGIN_DIR", packages)
	service := New(Options{
		Paths:  &storage.Paths{Root: t.TempDir()},
		Mode:   func() string { return storage.Prod },
		Locale: func() string { return "zh-CN" },
		OS:     runtime.GOOS,
		Arch:   runtime.GOARCH,
	})

	catalog := service.PluginCatalog()
	want := officialPluginIDs(runtime.GOOS)
	if len(catalog) != len(want) {
		t.Fatalf("production catalog = %+v, want %d entries", catalog, len(want))
	}
	for _, item := range catalog {
		if item.ID == "demo" || item.AvailableVersion != "" {
			t.Fatalf("production catalog leaked local package: %+v", item)
		}
	}
	if _, err := service.Install(context.Background(), "ocr"); err == nil || !strings.Contains(err.Error(), "线上") {
		t.Fatalf("production install error = %v", err)
	}
}

func TestOfficialPluginCatalogFiltersByPlatform(t *testing.T) {
	for _, test := range []struct {
		goos string
		want []string
	}{
		{goos: "darwin", want: []string{"wechat-ime", "ocr"}},
		{goos: "windows", want: []string{"ocr"}},
		{goos: "linux", want: []string{"ocr"}},
	} {
		service := New(Options{OS: test.goos, Arch: "amd64", Mode: func() string { return storage.Prod }})
		catalog := service.PluginCatalog()
		if len(catalog) != len(test.want) {
			t.Fatalf("%s catalog = %+v, want ids %v", test.goos, catalog, test.want)
		}
		for index, id := range test.want {
			if catalog[index].ID != id {
				t.Fatalf("%s catalog[%d] = %q, want %q", test.goos, index, catalog[index].ID, id)
			}
		}
	}
}

func TestUninstallPropagatesDisableFailure(t *testing.T) {
	packages := filepath.Join(t.TempDir(), "packages")
	writeLocalTestPluginPackage(t, packages, "demo", "1.0.0", "not-an-executable")
	t.Setenv("ECOPASTE_LOCAL_PLUGIN_DIR", packages)
	service, manager, paths := testPluginService(t, storage.Dev)
	ctx := context.Background()
	if _, err := service.Install(ctx, "demo"); err != nil {
		t.Fatal(err)
	}
	entryRel := "bin/" + runtime.GOOS + "/" + runtime.GOARCH + "/plugin"
	otherDir := filepath.Join(paths.Root, "plugins", "other")
	entryPath := filepath.Join(otherDir, filepath.FromSlash(entryRel))
	if err := os.MkdirAll(filepath.Dir(entryPath), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest, err := json.Marshal(map[string]any{
		"id": "other", "name": "Other", "version": "1.0.0", "apiVersion": "1", "minHostVersion": ">=2.0.0",
		"entry": map[string]string{runtime.GOOS + "/" + runtime.GOARCH: entryRel}, "dependencies": map[string]string{"demo": "^1.0.0"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(otherDir, "plugin.json"), manifest, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(entryPath, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := manager.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if err := manager.SetEnabled(ctx, "demo", true); err != nil {
		t.Fatal(err)
	}
	if err := manager.SetEnabled(ctx, "other", true); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Uninstall(ctx, "demo"); err == nil || !strings.Contains(err.Error(), "required by other") {
		t.Fatalf("uninstall with dependent enabled error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.Root, "plugins", "demo")); err != nil {
		t.Fatalf("plugin directory removed despite disable failure: %v", err)
	}
}

func TestLocalPluginCatalogMarksUpdateAvailableOnlyForNewerVersions(t *testing.T) {
	packages := filepath.Join(t.TempDir(), "packages")
	writeLocalTestPluginPackage(t, packages, "demo", "1.0.0", "binary-one")
	t.Setenv("ECOPASTE_LOCAL_PLUGIN_DIR", packages)
	service, _, _ := testPluginService(t, storage.Dev)
	ctx := context.Background()
	if _, err := service.Install(ctx, "demo"); err != nil {
		t.Fatal(err)
	}
	catalog := service.PluginCatalog()
	if len(catalog) != 1 || catalog[0].UpdateAvailable {
		t.Fatalf("fresh install marked update: %+v", catalog)
	}

	writeLocalTestPluginPackage(t, packages, "demo", "2.0.0", "binary-two")
	catalog = service.PluginCatalog()
	if len(catalog) != 1 || !catalog[0].UpdateAvailable || catalog[0].InstalledVersion != "1.0.0" || catalog[0].AvailableVersion != "2.0.0" {
		t.Fatalf("newer package not marked update: %+v", catalog)
	}
	if _, err := service.Install(ctx, "demo"); err != nil {
		t.Fatal(err)
	}
	catalog = service.PluginCatalog()
	if len(catalog) != 1 || catalog[0].UpdateAvailable || catalog[0].InstalledVersion != "2.0.0" {
		t.Fatalf("updated install still marked update: %+v", catalog)
	}

	// A local package older than the installed plugin is a reinstall choice,
	// not an update.
	for _, suffix := range []string{".zip", ".zip.sha256"} {
		if err := os.Remove(filepath.Join(packages, plugin.PackageArchiveName("demo", "2.0.0")) + strings.TrimPrefix(suffix, ".zip")); err != nil {
			t.Fatal(err)
		}
	}
	catalog = service.PluginCatalog()
	if len(catalog) != 1 || catalog[0].UpdateAvailable || catalog[0].AvailableVersion != "1.0.0" || catalog[0].InstalledVersion != "2.0.0" {
		t.Fatalf("downgrade package marked update: %+v", catalog)
	}
}
