package shortcut

import "testing"

func TestShiftOnlyWindowShortcutsYieldToFocusedTextEditing(t *testing.T) {
	for _, primary := range []string{"ctrl", "meta"} {
		for _, key := range []string{"shift+a", "shift+c", "shift+1", "shift+;", "shift+/", "shift+space", "shift+enter", "shift+tab", "shift+backspace", "shift+delete", "shift+left", "shift+right"} {
			for _, action := range []Action{Copy, CopyPlain, Paste, Delete, Favorite, Note, Search, ShortcutHelp} {
				for _, empty := range []bool{false, true} {
					for _, selected := range []bool{false, true} {
						ctx := Interaction{Target: TargetSearch, SearchEmpty: empty, TextSelected: selected, EditingKey: true}
						if got := ResolveInteraction(ctx, action, key, primary); got != RouteComponent {
							t.Fatalf("%s search action %s key %s empty=%t selected=%t route=%d, want component", primary, action, key, empty, selected, got)
						}
					}
				}
				for _, target := range []InteractionTarget{TargetComponent, TargetList} {
					ctx := Interaction{Target: target, EditingKey: true}
					want := RouteComponent
					if target == TargetList {
						want = RoutePanel
					}
					if got := ResolveInteraction(ctx, action, key, primary); got != want {
						t.Fatalf("%s target=%d action %s key %s route=%d, want %d", primary, target, action, key, got, want)
					}
					ctx.Composing = true
					if got := ResolveInteraction(ctx, action, key, primary); got != RouteComponent {
						t.Fatalf("composing target=%d action %s key %s route=%d, want component", target, action, key, got)
					}
				}
			}
		}
	}
}

func TestShiftRangeSelectionBridgesOnlyFromEmptySearch(t *testing.T) {
	for _, primary := range []string{"ctrl", "meta"} {
		for _, key := range []string{"shift+up", "shift+down"} {
			for _, empty := range []bool{false, true} {
				for _, selected := range []bool{false, true} {
					for _, composing := range []bool{false, true} {
						ctx := Interaction{Target: TargetSearch, SearchEmpty: empty, TextSelected: selected, Composing: composing, EditingKey: true}
						want := RouteComponent
						if empty && !selected && !composing {
							want = RoutePanel
						}
						if got := ResolveInteraction(ctx, MoveDown, key, primary); got != want {
							t.Fatalf("%s %s context=%+v route=%d, want %d", primary, key, ctx, got, want)
						}
					}
				}
			}
		}
	}
}

func TestShiftOnlyPreviewCopyUsesOnlyLiveSelection(t *testing.T) {
	for _, primary := range []string{"ctrl", "meta"} {
		for _, action := range []Action{Copy, CopyPlain} {
			for _, key := range []string{"shift+c", "shift+space", "shift+enter"} {
				ctx := Interaction{Target: TargetPreview, TextSelected: true, EditingKey: true}
				if got := ResolveInteraction(ctx, action, key, primary); got != RouteSelection {
					t.Fatalf("%s preview action %s key %s route=%d, want selection", primary, action, key, got)
				}
				ctx.TextSelected = false
				if got := ResolveInteraction(ctx, action, key, primary); got != RoutePanel {
					t.Fatalf("%s preview without selection action %s key %s route=%d, want panel", primary, action, key, got)
				}
			}
		}
	}
}
