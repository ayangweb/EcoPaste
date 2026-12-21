package plugin

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

// TestRepositoryPluginManifests keeps bundled plugin manifests in sync with
// the runtime's manifest validation and protocol version.
func TestRepositoryPluginManifests(t *testing.T) {
	matches, err := filepath.Glob(filepath.Join("..", "..", "plugins", "*", ManifestFileName))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) == 0 {
		t.Fatal("no plugin manifests found under plugins/*/plugin.json")
	}
	for _, path := range matches {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		manifest, err := ParseManifest(data)
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		if manifest.APIVersion != pluginapi.ProtocolVersion {
			t.Errorf("%s: apiVersion = %q, want %q", path, manifest.APIVersion, pluginapi.ProtocolVersion)
		}
		if _, err := resolveConfig(manifest.Config, nil); err != nil {
			t.Errorf("%s: default config is invalid: %v", path, err)
		}
	}
}
