package main

import (
	"context"
	"log"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

func main() {
	plugin := newOCRPlugin()
	server := pluginapi.NewServer(pluginName, pluginVersion, pluginapi.Handlers{
		Initialize: plugin.initialize,
		Command: func(ctx context.Context, name string, input map[string]any) (pluginapi.CommandResult, error) {
			return plugin.command(ctx, name, input)
		},
		OCRRecognize: func(ctx context.Context, params pluginapi.OCRRecognizeParams) (pluginapi.OCRRecognizeResult, error) {
			return plugin.recognize(ctx, params.ImagePath, params.Languages)
		},
		OnConfigChanged: func(_ context.Context, config map[string]any) {
			plugin.onConfigChanged(config)
		},
	})
	plugin.server = server
	if err := server.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
}
