package desktopui

import "testing"

func TestFunctionalIconsResolve(t *testing.T) {
	icons := map[string]functionalIcon{
		"pin":           iconPin,
		"pin-filled":    iconPinFilled,
		"filter":        iconFilter,
		"settings":      iconSettings,
		"trash":         iconTrash,
		"keyboard":      iconKeyboard,
		"plus":          iconPlus,
		"star":          iconStar,
		"star-filled":   iconStarFilled,
		"copy":          iconCopy,
		"clipboard":     iconClipboard,
		"file-text":     iconFileText,
		"folder":        iconFolder,
		"folder-open":   iconFolderOpen,
		"external-link": iconExternalLink,
		"mail":          iconMail,
		"photo":         iconPhoto,
		"photo-down":    iconPhotoDown,
		"files":         iconFiles,
		"palette":       iconPalette,
		"note":          iconNote,
		"pencil":        iconPencil,
		"help-circle":   iconHelp,
		"arrow-right":   iconArrowRight,
		"square-check":  iconSquareCheck,
		"list-check":    iconListCheck,
		"switch":        iconSwitch,
		"x":             iconX,
		"dots":          iconDots,
	}
	for name, source := range icons {
		if source == nil {
			t.Fatalf("functional icon %q has no source", name)
		}
		svg := source()
		if svg == nil {
			t.Fatalf("functional icon %q returned nil SVG", name)
		}
		if width, height := svg.Size(); width != 24 || height != 24 {
			t.Errorf("functional icon %q size = %vx%v, want 24x24", name, width, height)
		}
	}
}

func TestFilterSpecsHaveFunctionalMenuIcons(t *testing.T) {
	seen := make(map[string]bool)
	for _, spec := range filterSpecs() {
		if spec.menuIcon == nil || spec.menuIcon() == nil {
			t.Errorf("filter %q has no functional menu icon", spec.value)
		}
		seen[spec.value] = true
	}
	for _, value := range []string{"", "text", "image", "files", "url", "email", "color", "path", "favorite"} {
		if !seen[value] {
			t.Errorf("filter specs missing %q", value)
		}
	}
}
