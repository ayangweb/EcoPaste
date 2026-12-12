package app

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/capture"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestSettingsModelAppliesCaptureOrder(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	if err := model.Apply("capture.updateOrder", []string{"text", "files"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"text", "files", "image", "html", "rtf"}
	if got := model.Load().CaptureOrder; !reflect.DeepEqual(got, want) {
		t.Fatalf("loaded order = %v, want %v", got, want)
	}
	if got := store.Snapshot().Clipboard.Capture.Order; !reflect.DeepEqual(got, []capture.Kind{
		capture.Text, capture.Files, capture.Image, capture.HTML, capture.RTF,
	}) {
		t.Fatalf("persisted order = %v", got)
	}
	if err := model.Apply("capture.updateOrder", []string{"text", "unknown"}); err == nil {
		t.Fatal("invalid capture kind was accepted")
	}
}
