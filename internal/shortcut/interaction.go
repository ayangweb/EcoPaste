package shortcut

import "strings"

// InteractionTarget identifies the surface that currently owns keyboard input.
// Independent popups, dialogs and inputs use TargetComponent; only the panel's
// own search field opts into TargetSearch and its list navigation contract.
type InteractionTarget uint8

const (
	TargetComponent InteractionTarget = iota
	TargetList
	TargetSearch
	TargetPreview
	TargetControl
)

// Interaction contains facts collected from the current focus and component
// lifecycle. TextSelected must describe a live selection owned by that target,
// rather than text retained by a hidden or previously focused component.
type Interaction struct {
	Target         InteractionTarget
	Composing      bool
	TextSelected   bool
	SearchEmpty    bool
	EditingKey     bool // The platform's text editor uses the current key.
	ControlUsesKey bool // The focused non-text control uses the current key.
}

// Route determines whether an event belongs to a component, the clipboard
// panel, or the live text selection. Its zero value leaves the event local.
type Route uint8

const (
	RouteComponent Route = iota
	RoutePanel
	RouteSelection
)

// ResolveInteraction chooses the event owner before a panel action executes.
// key and primary use the platform's normalized vocabulary, such as "ctrl+c"
// and "ctrl" or "meta+shift+left" and "meta". action may be empty when
// checking a native key independently of enabled or customized panel bindings.
//
// Callers must leave RouteComponent events to normal component dispatch, not
// consume them in a shortcut callback. RouteSelection must never fall back to
// a whole-entry action, including when copying the selection fails.
func ResolveInteraction(ctx Interaction, action Action, key, primary string) Route {
	if ctx.Composing {
		return RouteComponent
	}
	switch ctx.Target {
	case TargetList:
		return RoutePanel
	case TargetControl:
		if ctx.ControlUsesKey {
			return RouteComponent
		}
		return RoutePanel
	case TargetSearch:
		if IsHorizontalArrowKey(key) {
			navigatesCollection := action == PreviousCollection || action == NextCollection
			if ctx.SearchEmpty && !ctx.TextSelected && navigatesCollection &&
				(key == "left" || key == "right") {
				return RoutePanel
			}
			return RouteComponent
		}
		if ctx.TextSelected && (action == Copy || action == CopyPlain) {
			return RouteComponent
		}
		if searchBridgesKey(ctx, action, key, primary) {
			return RoutePanel
		}
		if navigationBridgesSearch(action, key) {
			return RoutePanel
		}
		if ctx.EditingKey {
			return RouteComponent
		}
		return RoutePanel
	case TargetPreview:
		if IsHorizontalArrowKey(key) {
			return RouteComponent
		}
		if key == primary+"+a" || selectionNavigationKey(key) {
			return RouteComponent
		}
		if ctx.TextSelected && (action == Copy || action == CopyPlain || key == primary+"+c") {
			return RouteSelection
		}
		if ctx.TextSelected && ctx.EditingKey && key != "enter" && key != "escape" && key != "space" {
			return RouteComponent
		}
		return RoutePanel
	default:
		return RouteComponent
	}
}

func searchBridgesKey(ctx Interaction, action Action, key, primary string) bool {
	switch key {
	case "enter", "escape", "pageup", "pagedown":
		return true
	case "up":
		return action == MoveUp || action == "" || action == "suppress"
	case "down":
		return action == MoveDown || action == "" || action == "suppress"
	}
	if key == primary+"+up" || key == primary+"+down" {
		return true
	}
	if !ctx.SearchEmpty || ctx.TextSelected {
		return false
	}
	switch key {
	case "backspace", "delete", "shift+up", "shift+down", "space":
		return true
	}
	return key == primary+"+a"
}

// navigationBridgesSearch lets configured collection or item navigation keys
// that the text editor does not own (such as Ctrl+PageDown or Ctrl+Tab) keep
// working while the search field is focused. Arrows, backspace/delete, typing
// keys and shift-only combinations stay with the editor.
func navigationBridgesSearch(action Action, key string) bool {
	if !isNavigationAction(action) {
		return false
	}
	index := strings.LastIndexByte(key, '+')
	if index < 0 {
		return false
	}
	name := key[index+1:]
	if len(name) <= 1 {
		return false
	}
	switch name {
	case "left", "right", "up", "down", "backspace", "delete":
		return false
	}
	for _, modifier := range strings.Split(key[:index], "+") {
		switch modifier {
		case "ctrl", "meta", "alt":
			return true
		}
	}
	return false
}

func isNavigationAction(action Action) bool {
	switch action {
	case MoveUp, MoveDown, PreviousCollection, NextCollection:
		return true
	}
	return false
}

// IsHorizontalArrowKey reports whether the normalized shortcut ends in a
// left/right arrow, including modified forms such as "meta+shift+left".
func IsHorizontalArrowKey(key string) bool {
	name := key[strings.LastIndexByte(key, '+')+1:]
	return name == "left" || name == "right"
}

func selectionNavigationKey(key string) bool {
	if !strings.HasPrefix(key, "shift+") && !strings.Contains(key, "+shift+") {
		return false
	}
	// The final token is the key; modifier ordering belongs to the platform.
	name := key[strings.LastIndex(key, "+")+1:]
	switch name {
	case "left", "right", "up", "down", "home", "end", "pageup", "pagedown":
		return true
	}
	return false
}
