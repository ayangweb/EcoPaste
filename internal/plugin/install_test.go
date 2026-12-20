package plugin

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
		"entry": "bin/demo", "apiVersion": "1", "author": "Test", "license": "MIT",
	}))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestInstallerReleaseSelectionAndInstall(t *testing.T) {
	archive := buildPluginZip(t, map[string]string{
		ManifestFileName: testPluginManifest(t, "demo", "1.2.3"),
		"bin/demo":       "binary",
	})
	sum := sha256.Sum256(archive)
	checksum := hex.EncodeToString(sum[:]) + "  plugin-demo-1.2.3.zip\n"
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/ayangweb/EcoPaste/releases":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"tag_name": "plugins/demo/v1.0.0", "assets": []map[string]string{{"name": AssetName("demo", "1.0.0"), "browser_download_url": server.URL + "/old.zip"}, {"name": AssetName("demo", "1.0.0") + ".sha256", "browser_download_url": server.URL + "/old.sha"}}},
				{"tag_name": "plugins/demo/v1.2.3", "published_at": "2026-01-02T03:04:05Z", "assets": []map[string]string{{"name": AssetName("demo", "1.2.3"), "browser_download_url": server.URL + "/demo.zip"}, {"name": AssetName("demo", "1.2.3") + ".sha256", "browser_download_url": server.URL + "/demo.sha"}}},
				{"tag_name": "plugins/demo/v9.0.0-beta.1", "prerelease": true, "assets": []map[string]string{{"name": AssetName("demo", "9.0.0-beta.1"), "browser_download_url": server.URL + "/pre.zip"}}},
				{"tag_name": "v8.0.0", "assets": []map[string]string{{"name": AssetName("demo", "8.0.0"), "browser_download_url": server.URL + "/app.zip"}}},
			})
		case "/demo.zip":
			_, _ = w.Write(archive)
		case "/demo.sha":
			_, _ = w.Write([]byte(checksum))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	root := filepath.Join(t.TempDir(), "plugins")
	installer, err := NewInstaller(InstallerOptions{Repository: "ayangweb/EcoPaste", RootDir: root, GOOS: "darwin", GOARCH: "arm64", APIBase: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	release, err := installer.LatestRelease(context.Background(), "demo")
	if err != nil {
		t.Fatal(err)
	}
	if release.Version != "1.2.3" || release.Tag != "plugins/demo/v1.2.3" {
		t.Fatalf("latest release = %+v", release)
	}
	if err := installer.Install(context.Background(), release); err != nil {
		t.Fatal(err)
	}
	manifestData, err := os.ReadFile(filepath.Join(root, "demo", ManifestFileName))
	if err != nil {
		t.Fatal(err)
	}
	if parsed, err := ParseManifest(manifestData); err != nil || parsed.Version != "1.2.3" {
		t.Fatalf("installed manifest = %+v, %v", parsed, err)
	}
	info, err := os.Stat(filepath.Join(root, "demo", "bin", "demo"))
	if err != nil || info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("installed entry = %v, %v", info, err)
	}
	if err := installer.Uninstall("demo"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "demo")); !os.IsNotExist(err) {
		t.Fatalf("plugin directory still exists after uninstall: %v", err)
	}
}

func TestInstallerRejectsChecksumMismatchAndUnsafeArchive(t *testing.T) {
	archive := buildPluginZip(t, map[string]string{
		ManifestFileName: testPluginManifest(t, "demo", "1.0.0"),
		"bin/demo":       "binary",
	})
	var served string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/ayangweb/EcoPaste/releases":
			_ = json.NewEncoder(w).Encode([]map[string]any{{"tag_name": "plugins/demo/v1.0.0", "assets": []map[string]string{{"name": AssetName("demo", "1.0.0"), "browser_download_url": "http://" + r.Host + "/demo.zip"}, {"name": AssetName("demo", "1.0.0") + ".sha256", "browser_download_url": "http://" + r.Host + "/demo.sha"}}}})
		case "/demo.zip":
			_, _ = w.Write(archive)
		case "/demo.sha":
			_, _ = w.Write([]byte(served))
		}
	}))
	defer server.Close()
	root := filepath.Join(t.TempDir(), "plugins")
	installer, err := NewInstaller(InstallerOptions{RootDir: root, APIBase: server.URL + "/"})
	if err != nil {
		t.Fatal(err)
	}
	// Install a valid baseline first so rejection checks can prove rollback.
	sum := sha256.Sum256(archive)
	served = hex.EncodeToString(sum[:])
	release, err := installer.LatestRelease(context.Background(), "demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := installer.Install(context.Background(), release); err != nil {
		t.Fatal(err)
	}
	served = strings.Repeat("0", 64)
	if err := installer.Install(context.Background(), release); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("checksum mismatch error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "demo", ManifestFileName)); err != nil {
		t.Fatalf("existing install was not preserved: %v", err)
	}
	bad := buildPluginZip(t, map[string]string{ManifestFileName: testPluginManifest(t, "demo", "1.0.0"), "../escape": "x"})
	sum = sha256.Sum256(bad)
	served = hex.EncodeToString(sum[:])
	archive = bad
	if err := installer.Install(context.Background(), release); err == nil || !strings.Contains(err.Error(), "unsafe") {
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
