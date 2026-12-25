//go:build darwin

package macos

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

// shortcutModifierGlyph is the menu-style symbol shown for one modifier.
func shortcutModifierGlyph(name string) string {
	switch name {
	case "command":
		return "⌘"
	case "control":
		return "⌃"
	case "alt":
		return "⌥"
	case "shift":
		return "⇧"
	}
	return ""
}

// shortcutKeyGlyph returns the symbol shown for one recorded key. Keys
// without a single-character symbol render their stored name.
func shortcutKeyGlyph(name string) string {
	switch strings.ToLower(name) {
	case "enter", "return":
		return "↩"
	case "tab":
		return "⇥"
	case "space":
		return "␣"
	case "backspace":
		return "⌫"
	case "delete":
		return "⌦"
	case "esc", "escape":
		return "⎋"
	case "arrowup", "up":
		return "↑"
	case "arrowdown", "down":
		return "↓"
	case "arrowleft", "left":
		return "←"
	case "arrowright", "right":
		return "→"
	case "home":
		return "Home"
	case "end":
		return "End"
	case "pageup":
		return "⇞"
	case "pagedown":
		return "⇟"
	}
	if name == "" {
		return ""
	}
	return strings.ToUpper(name)
}

// formatShortcutGlyphs renders a stored shortcut like "Alt+Shift+C" as
// "⌥ ⇧ C". Unknown fragments are shown verbatim so a hand-edited value
// never hides what is stored.
func formatShortcutGlyphs(value string) string {
	parts := strings.Split(strings.TrimSpace(value), "+")
	modifiers := make([]string, 0, len(parts))
	key := ""
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if modifier := shortcutModifierGlyph(strings.ToLower(part)); modifier != "" {
			modifiers = append(modifiers, modifier)
			continue
		}
		key = shortcutKeyGlyph(part)
	}
	text := strings.Join(modifiers, "")
	if key == "" {
		return text
	}
	if text == "" {
		return key
	}
	return text + " " + key
}

// shortcutRecording is one capture in progress. The key sequence and stored
// form live in shortcut.Recording; this wrapper adds the macOS glyph display.
type shortcutRecording struct {
	shortcut.Recording
}

// modifierGlyph builds the display text for the held modifiers.
func (r *shortcutRecording) modifierGlyph() string {
	glyphs := make([]string, 0, len(r.Modifiers()))
	for _, name := range r.Modifiers() {
		glyphs = append(glyphs, shortcutModifierGlyph(name))
	}
	return strings.Join(glyphs, "")
}

// display returns what the recorder shows while capturing. Modifiers are
// displayed as soon as they go down; a key appends its symbol.
func (r *shortcutRecording) display() string {
	text := r.modifierGlyph()
	key := r.Key()
	if key == "" {
		return text
	}
	key = shortcutKeyGlyph(key)
	if text == "" {
		return key
	}
	return text + " " + key
}

func (r *shortcutRecording) updateModifiers(held []string) { r.UpdateModifiers(held) }
func (r *shortcutRecording) press(name string)             { r.Press(name) }
func (r *shortcutRecording) holdsKey(name string) bool     { return r.HoldsKey(name) }
func (r *shortcutRecording) release(name string)           { r.Release(name) }
func (r *shortcutRecording) complete() string              { return r.Complete() }
func (r *shortcutRecording) completeFor(scope shortcut.Scope) string {
	return r.CompleteFor(scope)
}
