package main

import (
	"context"
	"log"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

const (
	pluginVersion = "0.1.0"
	pluginName    = "WeChat IME Sync"
)

func main() {
	plugin := newWeChatPlugin()
	var server *pluginapi.Server
	server = pluginapi.NewServer(pluginName, pluginVersion, pluginapi.Handlers{
		Initialize: plugin.initialize,
		Shutdown:   plugin.shutdown,
		Command:    plugin.command,
		OnClipboardChanged: func(ctx context.Context, event pluginapi.ClipboardChangedParams) {
			plugin.onClipboardChanged(event)
		},
		OnConfigChanged: func(ctx context.Context, config map[string]any) {
			plugin.onConfigChanged(config)
		},
	})
	plugin.server = server
	if err := server.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
}
