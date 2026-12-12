//go:build darwin

package macos

import (
	"slices"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/capture"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func TestSettingsCaptureOrderUsesSharedVocabulary(t *testing.T) {
	input := []string{"unknown", "text", "text", "rtf"}
	original := slices.Clone(input)
	got := normalizedCaptureOrder(presentation.SettingsValues{CaptureOrder: input})
	want := []string{"text", "rtf", "files", "image", "html"}
	if !slices.Equal(got, want) {
		t.Fatalf("native order = %v, want %v", got, want)
	}
	got[0] = "changed"
	if !slices.Equal(input, original) {
		t.Fatal("normalization modified the settings snapshot")
	}
	for _, kind := range capture.DefaultOrder() {
		if title, ok := settingsCaptureTitle(string(kind)); !ok || title == "" {
			t.Errorf("capture kind %q has no native display label", kind)
		}
	}
	if _, ok := settingsCaptureTitle("unknown"); ok {
		t.Fatal("unsupported kind has a native display label")
	}
}

func TestSettingsCaptureOrderKeepsSelectionAndEmitsReorder(t *testing.T) {
	onMain(func() {
		view, changes := newTestSettingsView(t)
		view.applyCaptureOrder(presentation.SettingsValues{CaptureOrder: []string{"text"}})
		view.selectCaptureOrder(0)
		view.moveCaptureOrder(1)
		want := []string{"files", "text", "image", "html", "rtf"}
		if !slices.Equal(view.captureOrder, want) {
			t.Fatalf("reordered kinds = %v, want %v", view.captureOrder, want)
		}
		if selected := view.selectedCaptureKey(); selected != "text" {
			t.Fatalf("selected kind = %q", selected)
		}
		if len(*changes) != 1 || (*changes)[0].Path != "capture.updateOrder" {
			t.Fatalf("reorder events = %+v", *changes)
		}
		emitted, ok := (*changes)[0].Value.([]string)
		if !ok || !slices.Equal(emitted, want) {
			t.Fatalf("emitted order = %v", (*changes)[0].Value)
		}
		view.applyCaptureOrder(presentation.SettingsValues{CaptureOrder: emitted})
		if selected := view.selectedCaptureKey(); selected != "text" {
			t.Fatalf("refresh lost the reordered selection: %q", selected)
		}
	})
}
