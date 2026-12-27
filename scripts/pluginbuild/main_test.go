package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveEntry(t *testing.T) {
	raw := func(value any) json.RawMessage {
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	cases := []struct {
		name     string
		entry    json.RawMessage
		platform string
		want     string
		wantErr  error
	}{
		{name: "string entry", entry: raw("bin/demo"), platform: "linux/amd64", want: "bin/demo"},
		{name: "exact platform", entry: raw(map[string]string{"linux/amd64": "bin/linux/amd64/demo"}), platform: "linux/amd64", want: "bin/linux/amd64/demo"},
		{name: "goos fallback", entry: raw(map[string]string{"windows": "bin/windows/demo.exe"}), platform: "windows/arm64", want: "bin/windows/demo.exe"},
		{name: "default fallback", entry: raw(map[string]string{"default": "bin/demo"}), platform: "linux/arm64", want: "bin/demo"},
		{name: "missing platform", entry: raw(map[string]string{"darwin/arm64": "bin/darwin/arm64/demo"}), platform: "windows/amd64", wantErr: errNoEntry},
		{name: "empty entry", entry: raw(""), platform: "linux/amd64", wantErr: errNoEntry},
		{name: "absolute entry", entry: raw("/usr/bin/demo"), platform: "linux/amd64"},
		{name: "traversal entry", entry: raw(map[string]string{"linux/amd64": "../escape"}), platform: "linux/amd64"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolveEntry(tc.entry, tc.platform)
			if tc.wantErr != nil {
				if err != tc.wantErr {
					t.Fatalf("resolveEntry error = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if tc.want == "" {
				if err == nil {
					t.Fatalf("resolveEntry = %q, wanted an unsafe path error", got)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("resolveEntry = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

func TestPackagePluginCreatesArchiveAndChecksum(t *testing.T) {
	root := t.TempDir()
	pluginDir := filepath.Join(root, pluginRootDir, "demo")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifestData := []byte(`{"id":"demo","version":"1.2.3","entry":{"linux/amd64":"bin/linux/amd64/demo","windows/amd64":"bin/windows/amd64/demo.exe"}}`)
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), manifestData, 0o644); err != nil {
		t.Fatal(err)
	}
	stage := filepath.Join(root, "stage")
	binaryPath := filepath.Join(stage, "bin", "linux", "amd64", "demo")
	if err := os.MkdirAll(filepath.Dir(binaryPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binaryPath, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, ".hidden"), []byte("skip"), 0o644); err != nil {
		t.Fatal(err)
	}
	dist := filepath.Join(root, "dist")
	if err := packagePlugin(root, "demo", "1.2.3", stage, dist, "linux/amd64", &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(dist, "plugin-demo-1.2.3.zip")
	reader, err := zip.OpenReader(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	names := map[string]bool{}
	for _, file := range reader.File {
		names[file.Name] = true
		if file.Name == "bin/linux/amd64/demo" {
			if file.Mode().Perm()&0o111 == 0 {
				t.Fatalf("binary mode = %v, want executable", file.Mode())
			}
		}
		if file.Name == "plugin.json" {
			if file.Mode().Perm() != 0o644 {
				t.Fatalf("manifest mode = %v, want 0644", file.Mode())
			}
		}
	}
	if !names["plugin.json"] || !names["bin/linux/amd64/demo"] || names[".hidden"] || len(names) != 2 {
		t.Fatalf("archive entries = %v", names)
	}
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	checksumData, err := os.ReadFile(archive + ".sha256")
	if err != nil {
		t.Fatal(err)
	}
	wantChecksum := hex.EncodeToString(sum[:]) + "  plugin-demo-1.2.3.zip\n"
	if string(checksumData) != wantChecksum {
		t.Fatalf("checksum = %q, want %q", checksumData, wantChecksum)
	}
}

func TestPackagePluginRejectsMissingPlatformOrMismatchedVersion(t *testing.T) {
	root := t.TempDir()
	pluginDir := filepath.Join(root, pluginRootDir, "demo")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifestData := []byte(`{"id":"demo","version":"1.2.3","entry":{"linux/amd64":"bin/linux/amd64/demo"}}`)
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), manifestData, 0o644); err != nil {
		t.Fatal(err)
	}
	stage := filepath.Join(root, "stage")
	dist := filepath.Join(root, "dist")
	if err := packagePlugin(root, "demo", "1.2.3", stage, dist, "linux/amd64", &strings.Builder{}); err == nil {
		t.Fatal("packaging without a built entry succeeded")
	}
	if err := packagePlugin(root, "demo", "9.9.9", stage, dist, "linux/amd64", &strings.Builder{}); err == nil {
		t.Fatal("packaging with a mismatched version succeeded")
	}
	if err := packagePlugin(root, "demo", "1.2.3", stage, dist, "windows/amd64", &strings.Builder{}); err == nil || !strings.Contains(err.Error(), "no entry") {
		t.Fatalf("packaging for an undeclared platform error = %v", err)
	}
}

func TestLoadPluginsSortsAndValidatesIDs(t *testing.T) {
	root := t.TempDir()
	for _, id := range []string{"zeta", "alpha"} {
		dir := filepath.Join(root, pluginRootDir, id)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		data := []byte(`{"id":"` + id + `","version":"0.1.0","entry":"bin/demo"}`)
		if err := os.WriteFile(filepath.Join(dir, "plugin.json"), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	plugins, err := loadPlugins(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(plugins) != 2 || plugins[0].ID != "alpha" || plugins[1].ID != "zeta" {
		t.Fatalf("plugins = %+v", plugins)
	}
	bad := filepath.Join(root, pluginRootDir, "bad")
	if err := os.MkdirAll(bad, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bad, "plugin.json"), []byte(`{"id":"other","version":"0.1.0","entry":"bin/demo"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadPlugins(root); err == nil {
		t.Fatal("mismatched manifest id was accepted")
	}
}
