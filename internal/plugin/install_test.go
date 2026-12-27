package plugin

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func buildPluginZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for name, content := range files {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		if name != ManifestFileName {
			header.SetMode(0o755)
		}
		part, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func testPluginManifest(t *testing.T, id, version string) string {
	t.Helper()
	raw, err := json.Marshal(simpleManifest(map[string]any{
		"id": id, "name": "Demo", "description": "Test plugin", "version": version,
		"entry":      map[string]string{"darwin/arm64": "bin/darwin/arm64/demo", "darwin/amd64": "bin/darwin/amd64/demo"},
		"apiVersion": "1", "author": "Test", "license": "MIT",
	}))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func writeLocalPackage(t *testing.T, dir, id, version, entryContent string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	archive := buildPluginZip(t, map[string]string{
		ManifestFileName:        testPluginManifest(t, id, version),
		"bin/darwin/arm64/demo": entryContent,
		"bin/darwin/amd64/demo": entryContent,
	})
	path := filepath.Join(dir, PackageArchiveName(id, version))
	if err := os.WriteFile(path, archive, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(archive)
	checksum := hex.EncodeToString(sum[:]) + "  " + filepath.Base(path) + "\n"
	if err := os.WriteFile(path+".sha256", []byte(checksum), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestScanPackagesSelectsLatestCompatiblePackage(t *testing.T) {
	packagesDir := filepath.Join(t.TempDir(), "packages")
	writeLocalPackage(t, packagesDir, "demo", "1.0.0", "old")
	writeLocalPackage(t, packagesDir, "demo", "1.2.3", "new")
	writeLocalPackage(t, packagesDir, "other", "0.1.0", "other")
	if err := os.WriteFile(filepath.Join(packagesDir, "broken.zip"), []byte("not a zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	installer, err := NewInstaller(InstallerOptions{RootDir: filepath.Join(t.TempDir(), "plugins"), GOOS: "darwin", GOARCH: "arm64"})
	if err != nil {
		t.Fatal(err)
	}
	packages, err := installer.ScanPackages(packagesDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(packages) != 2 || packages[0].PluginID != "demo" || packages[0].Version != "1.2.3" || packages[1].PluginID != "other" {
		t.Fatalf("packages = %+v", packages)
	}
	// An incompatible platform package is ignored instead of breaking the catalog.
	amd64OnlyDir := filepath.Join(t.TempDir(), "amd64")
	_ = os.MkdirAll(amd64OnlyDir, 0o755)
	archive := buildPluginZip(t, map[string]string{
		ManifestFileName: `{"id":"amd64-only","name":"AMD","version":"1.0.0","apiVersion":"1","entry":{"darwin/amd64":"bin/demo"}}`,
		"bin/demo":       "binary",
	})
	_ = os.WriteFile(filepath.Join(amd64OnlyDir, "plugin-amd64-only-1.0.0.zip"), archive, 0o644)
	packages, err = installer.ScanPackages(amd64OnlyDir)
	if err != nil || len(packages) != 0 {
		t.Fatalf("incompatible packages = %+v, err=%v", packages, err)
	}
}

func TestInstallerInstallAndReinstallLocalPackage(t *testing.T) {
	packagesDir := filepath.Join(t.TempDir(), "packages")
	archivePath := writeLocalPackage(t, packagesDir, "demo", "1.0.0", "binary-v1")
	root := filepath.Join(t.TempDir(), "plugins")
	installer, err := NewInstaller(InstallerOptions{RootDir: root, GOOS: "darwin", GOARCH: "arm64"})
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := installer.InstallArchive(context.Background(), archivePath)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.ID != "demo" || manifest.Version != "1.0.0" {
		t.Fatalf("installed manifest = %+v", manifest)
	}
	entry := filepath.Join(root, "demo", "bin", "darwin", "arm64", "demo")
	info, err := os.Stat(entry)
	if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0) {
		t.Fatalf("installed entry = %v, %v", info, err)
	}
	data, _ := os.ReadFile(entry)
	if string(data) != "binary-v1" {
		t.Fatalf("entry content = %q", data)
	}

	// Rebuilding the same version is the normal local development flow.
	rebuilt := writeLocalPackage(t, packagesDir, "demo", "1.0.0", "binary-v2")
	if _, err := installer.InstallArchive(context.Background(), rebuilt); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(entry)
	if string(data) != "binary-v2" {
		t.Fatalf("reinstalled entry content = %q", data)
	}

	if err := installer.Uninstall("demo"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "demo")); !os.IsNotExist(err) {
		t.Fatalf("plugin directory still exists after uninstall: %v", err)
	}
}

func TestInstallerRejectsChecksumMismatchAndUnsafeArchive(t *testing.T) {
	packagesDir := filepath.Join(t.TempDir(), "packages")
	archivePath := writeLocalPackage(t, packagesDir, "demo", "1.0.0", "baseline")
	root := filepath.Join(t.TempDir(), "plugins")
	installer, err := NewInstaller(InstallerOptions{RootDir: root, GOOS: "darwin", GOARCH: "arm64"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := installer.InstallArchive(context.Background(), archivePath); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(archivePath+".sha256", []byte(strings.Repeat("0", 64)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := installer.InstallArchive(context.Background(), archivePath); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("checksum mismatch error = %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(root, "demo", "bin", "darwin", "arm64", "demo")); err != nil || string(data) != "baseline" {
		t.Fatalf("existing install was not preserved: %q, %v", data, err)
	}

	bad := buildPluginZip(t, map[string]string{
		ManifestFileName:        testPluginManifest(t, "demo", "1.0.0"),
		"bin/darwin/arm64/demo": "escape",
		"../escape":             "x",
	})
	badPath := filepath.Join(packagesDir, PackageArchiveName("demo", "1.0.0"))
	if err := os.WriteFile(badPath, bad, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(bad)
	if err := os.WriteFile(badPath+".sha256", []byte(hex.EncodeToString(sum[:])+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := installer.InstallArchive(context.Background(), badPath); err == nil || !strings.Contains(err.Error(), "unsafe") {
		t.Fatalf("unsafe archive error = %v", err)
	}
}

func TestManagerRefreshDiscoversNewPlugin(t *testing.T) {
	env := newTestEnv(t)
	manager := env.manager(nil)
	if _, ok := manager.Get("demo"); ok {
		t.Fatal("demo unexpectedly present before install")
	}
	env.install(env.user, "demo", simpleManifest(nil), nil)
	if err := manager.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	info, ok := manager.Get("demo")
	if !ok || info.ID != "demo" || info.State != StateDisabled {
		t.Fatalf("refreshed info = %+v, present=%v", info, ok)
	}
	requireNoError(t, manager.SetEnabled(context.Background(), "demo", true), "enable after refresh")
	waitState(t, manager, "demo", StateRunning)
	if err := manager.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	info = waitState(t, manager, "demo", StateRunning)
	if !info.Enabled {
		t.Fatalf("enabled plugin did not restart after refresh: %+v", info)
	}
	closeManager(t, manager)
}

func TestRefreshRejectsClosedManager(t *testing.T) {
	env := newTestEnv(t)
	manager := env.manager(nil)
	closeManager(t, manager)
	if err := manager.Refresh(context.Background()); !errors.Is(err, ErrClosed) {
		t.Fatalf("Refresh after Close = %v, want ErrClosed", err)
	}
}

func TestDiscoverySkipsHiddenPluginDirectories(t *testing.T) {
	env := newTestEnv(t)
	env.install(env.user, ".backup-ghost", map[string]any{"id": "ghost"}, nil)
	env.install(env.user, "demo", nil, nil)
	manager := env.manager(nil)
	if _, ok := manager.Get("ghost"); ok {
		t.Fatal("hidden directory was discovered as a plugin")
	}
	if info, ok := manager.Get("demo"); !ok || info.State != StateDisabled {
		t.Fatalf("real plugin info = %+v, present=%v", info, ok)
	}
}

func TestInstallerRejectsDuplicateArchiveEntries(t *testing.T) {
	packagesDir := filepath.Join(t.TempDir(), "packages")
	if err := os.MkdirAll(packagesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	write := func(name, content string) {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		if name != ManifestFileName {
			header.SetMode(0o755)
		}
		part, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	write(ManifestFileName, testPluginManifest(t, "demo", "1.0.0"))
	write("bin/darwin/arm64/demo", "first")
	write("./bin/darwin/arm64/demo", "second")
	write("bin/darwin/amd64/demo", "binary")
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(packagesDir, PackageArchiveName("demo", "1.0.0"))
	if err := os.WriteFile(archivePath, buffer.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(buffer.Bytes())
	if err := os.WriteFile(archivePath+".sha256", []byte(hex.EncodeToString(sum[:])+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	installer, err := NewInstaller(InstallerOptions{RootDir: filepath.Join(t.TempDir(), "plugins"), GOOS: "darwin", GOARCH: "arm64"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := installer.InstallArchive(context.Background(), archivePath); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("duplicate archive entry error = %v", err)
	}
}

func TestScanPackagesSkipsOversizedArchive(t *testing.T) {
	packagesDir := filepath.Join(t.TempDir(), "packages")
	if err := os.MkdirAll(packagesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	oversized := filepath.Join(packagesDir, "plugin-huge-1.0.0.zip")
	file, err := os.Create(oversized)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(maxPluginArchiveBytes + 1); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	installer, err := NewInstaller(InstallerOptions{RootDir: filepath.Join(t.TempDir(), "plugins"), GOOS: "darwin", GOARCH: "arm64"})
	if err != nil {
		t.Fatal(err)
	}
	packages, err := installer.ScanPackages(packagesDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(packages) != 0 {
		t.Fatalf("oversized archive was accepted: %+v", packages)
	}
}
