package desktopui

import (
	"net/url"
	"path/filepath"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	kubai "github.com/nsgo-dev/nsgo-icons-kubai"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type settingsTab struct {
	id    string
	icon  func() *kubai.Symbol
	title i18n.Key
}

func settingsTabs() []settingsTab {
	return []settingsTab{
		{id: "general", icon: kubai.Settings, title: i18n.SettingsTabGeneral},
		{id: "appearance", icon: kubai.Palette, title: i18n.SettingsTabAppearance},
		{id: "clipboard", icon: kubai.Clipboard, title: i18n.SettingsTabClipboard},
		{id: "interaction", icon: kubai.Mouse, title: i18n.SettingsTabInteraction},
		{id: "data", icon: kubai.Database, title: i18n.SettingsTabData},
		{id: "about", icon: kubai.Info, title: i18n.SettingsTabAbout},
	}
}

func settingsTabID(tab settingsTab) string {
	return strings.TrimPrefix(tab.id, "_")
}

type filterSpec struct {
	value    string
	icon     func() *kubai.Symbol
	menuIcon functionalIcon
	tint     func(bool) core.Color
	label    func() string
}

func filterSpecs() []filterSpec {
	return []filterSpec{
		{value: "", icon: kubai.Clipboard, menuIcon: iconClipboard, tint: neutralTint, label: func() string { return i18n.T(i18n.PanelAll) }},
		{value: "text", icon: kubai.FileText, menuIcon: iconFileText, tint: blueTint, label: func() string { return i18n.T(i18n.PanelTextCategory) }},
		{value: "image", icon: kubai.Image, menuIcon: iconPhoto, tint: orangeTint, label: func() string { return i18n.T(i18n.PanelImageCategory) }},
		{value: "files", icon: kubai.Folders, menuIcon: iconFiles, tint: tealTint, label: func() string { return i18n.T(i18n.PanelFilesCategory) }},
		{value: "url", icon: kubai.Link, menuIcon: iconExternalLink, tint: purpleTint, label: func() string { return presentation.TypeName("text", "url") }},
		{value: "email", icon: kubai.Mail, menuIcon: iconMail, tint: greenTint, label: func() string { return presentation.TypeName("text", "email") }},
		{value: "color", icon: kubai.Palette, menuIcon: iconPalette, tint: pinkTint, label: func() string { return presentation.TypeName("text", "color") }},
		{value: "path", icon: kubai.FolderOpen, menuIcon: iconFolderOpen, tint: amberTint, label: func() string { return presentation.TypeName("text", "path") }},
		{value: "favorite", icon: kubai.Star, menuIcon: iconStar, tint: starTint, label: func() string { return i18n.T(i18n.PanelFavorites) }},
	}
}

func emptyStateIcon(filter string, favoriteOnly, query bool) func() *kubai.Symbol {
	if query {
		return kubai.Search
	}
	if favoriteOnly {
		return kubai.Star
	}
	for _, spec := range filterSpecs() {
		if spec.value == filter {
			return spec.icon
		}
	}
	return kubai.Clipboard
}

func kindSymbol(kind, subKind string) func() *kubai.Symbol {
	switch subKind {
	case "url":
		return kubai.Link
	case "email":
		return kubai.Mail
	case "color":
		return kubai.Palette
	case "path":
		return kubai.FolderOpen
	}
	switch kind {
	case "image":
		return kubai.Image
	case "files":
		return kubai.Folders
	default:
		return kubai.FileText
	}
}

func kindTint(kind, subKind string) func(bool) core.Color {
	switch subKind {
	case "url":
		return purpleTint
	case "email":
		return greenTint
	case "color":
		return pinkTint
	case "path":
		return amberTint
	}
	switch kind {
	case "image":
		return orangeTint
	case "files":
		return tealTint
	default:
		return blueTint
	}
}

func neutralTint(bool) core.Color     { return core.RGBA(0x64748B, 1) }
func blueTint(dark bool) core.Color   { return pick(dark, 0x60A5FA, 0x3B82F6) }
func orangeTint(dark bool) core.Color { return pick(dark, 0xFBBF24, 0xF59E0B) }
func tealTint(dark bool) core.Color   { return pick(dark, 0x2DD4BF, 0x0D9488) }
func purpleTint(dark bool) core.Color { return pick(dark, 0xA78BFA, 0x7C3AED) }
func greenTint(dark bool) core.Color  { return pick(dark, 0x4ADE80, 0x16A34A) }
func pinkTint(dark bool) core.Color   { return pick(dark, 0xF472B6, 0xDB2777) }
func amberTint(dark bool) core.Color  { return pick(dark, 0xF59E0B, 0xB45309) }
func starTint(dark bool) core.Color   { return pick(dark, 0xFACC15, 0xEAB308) }
func dangerTint(dark bool) core.Color { return pick(dark, 0xF87171, 0xDC2626) }

func pick(dark bool, darkColor, lightColor uint32) core.Color {
	if dark {
		return core.RGBA(darkColor, 1)
	}
	return core.RGBA(lightColor, 1)
}

func tintFill(tint core.Color, dark bool) core.Color {
	if dark {
		return ui.Alpha(tint, 0.22)
	}
	return ui.Alpha(tint, 0.13)
}

func fileURI(path string) string {
	clean := filepath.ToSlash(path)
	if !strings.HasPrefix(clean, "/") {
		clean = "/" + clean
	}
	return (&url.URL{Scheme: "file", Path: clean}).String()
}
