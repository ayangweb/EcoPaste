package clipboard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

var benchmarkBuiltItem *database.Item

func BenchmarkBuildItemCaptureSelection(b *testing.B) {
	const codeLine = "func_name := fn_call(value_key, index + 1); // no credentials\n"
	code := strings.Repeat(codeLine, 4096)
	oversized := strings.Repeat(codeLine, 1024*1024/len(codeLine)+1)
	file := filepath.Join(b.TempDir(), "note.txt")
	if err := os.WriteFile(file, []byte("note"), 0o644); err != nil {
		b.Fatal(err)
	}
	pngBytes := ingestFixturePNG(b)
	for _, test := range []struct {
		name    string
		payload Payload
		collect bool
	}{
		{name: "files with plain fallback", payload: Payload{Text: code, Files: []string{file}}, collect: true},
		{name: "image with plain fallback", payload: Payload{Text: code, PNG: pngBytes}, collect: true},
		{name: "oversized text", payload: Payload{Text: oversized}, collect: true},
		{name: "accepted text", payload: Payload{Text: code}, collect: true},
		{name: "filtered text", payload: Payload{Text: code}},
		{name: "short text", payload: Payload{Text: "ordinary clipboard text"}, collect: true},
	} {
		b.Run(test.name, func(b *testing.B) {
			cfg := settings.Default().Clipboard
			if test.collect {
				cfg.Sensitive.Handling = settings.SecretHandlingMask
			} else {
				cfg.Sensitive.Handling = settings.SecretHandlingSkip
			}
			service := &Service{Images: storage.NewImageStore(b.TempDir())}
			service.policy.maxTextBytes = 1 << 20
			if _, err := service.buildItem(test.payload, SourceApp{}, cfg); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				var err error
				benchmarkBuiltItem, err = service.buildItem(test.payload, SourceApp{}, cfg)
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
