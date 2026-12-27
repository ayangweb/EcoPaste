package app

import (
	"context"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/pluginservice"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

func (r *clipboardRuntime) pluginCatalog() []presentation.SettingsPluginCatalogItem {
	service := r.pluginService()
	if service == nil {
		return nil
	}
	return service.PluginCatalog()
}

func (r *clipboardRuntime) installOfficialPlugin(ctx context.Context, id string) (string, error) {
	service := r.pluginService()
	if service == nil {
		return "", i18n.Error(i18n.ClipboardServiceDown)
	}
	return service.Install(ctx, id)
}

func (r *clipboardRuntime) uninstallOfficialPlugin(ctx context.Context, id string) (string, error) {
	service := r.pluginService()
	if service == nil {
		return "", i18n.Error(i18n.ClipboardServiceDown)
	}
	return service.Uninstall(ctx, id)
}

func formatPluginCommandResult(result pluginapi.CommandResult) string {
	return pluginservice.FormatCommandResult(result)
}
