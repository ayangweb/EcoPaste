package shortcut

import "testing"

func TestCollectionNavigationLeavesEditorsAndPreviewsLocal(t *testing.T) {
	for _, action := range []Action{PreviousCollection, NextCollection, "suppress"} {
		for _, target := range []InteractionTarget{TargetComponent, TargetPreview} {
			for _, empty := range []bool{false, true} {
				for _, selected := range []bool{false, true} {
					ctx := Interaction{Target: target, SearchEmpty: empty, TextSelected: selected, EditingKey: true}
					if got := ResolveInteraction(ctx, action, "left", "ctrl"); got != RouteComponent {
						t.Fatalf("%s target %d empty=%v selection=%v route=%d", action, target, empty, selected, got)
					}
				}
			}
		}
		if got := ResolveInteraction(Interaction{Target: TargetList, Composing: true}, action, "right", "meta"); got != RouteComponent {
			t.Fatalf("composition route = %d", got)
		}
	}
}

func TestCollectionNavigationFromEmptySearch(t *testing.T) {
	for _, primary := range []string{"ctrl", "meta"} {
		for _, binding := range []struct {
			key    string
			action Action
		}{{"left", PreviousCollection}, {"right", NextCollection}} {
			for _, empty := range []bool{false, true} {
				for _, selected := range []bool{false, true} {
					for _, composing := range []bool{false, true} {
						ctx := Interaction{Target: TargetSearch, SearchEmpty: empty, TextSelected: selected, Composing: composing, EditingKey: true}
						want := RouteComponent
						if empty && !selected && !composing {
							want = RoutePanel
						}
						if got := ResolveInteraction(ctx, binding.action, binding.key, primary); got != want {
							t.Fatalf("%s/%s ctx=%+v route=%d, want %d", primary, binding.key, ctx, got, want)
						}
					}
				}
			}
			ctx := Interaction{Target: TargetSearch, SearchEmpty: true, EditingKey: true}
			for _, action := range []Action{"", "suppress", Delete} {
				if got := ResolveInteraction(ctx, action, binding.key, primary); got != RouteComponent {
					t.Fatalf("unbound arrow action %q route=%d", action, got)
				}
			}
			for _, key := range []string{"shift+" + binding.key, primary + "+" + binding.key, "alt+" + binding.key} {
				if got := ResolveInteraction(ctx, binding.action, key, primary); got != RouteComponent {
					t.Fatalf("modified arrow %s route=%d", key, got)
				}
			}
		}
	}
}

func TestResolveInteractionKeepsIndependentComponentsAndCompositionLocal(t *testing.T) {
	keys := []string{"enter", "escape", "space", "backspace", "ctrl+c", "meta+c", "alt+j"}
	for _, target := range []InteractionTarget{TargetComponent, InteractionTarget(255)} {
		for _, definition := range Definitions() {
			for _, key := range keys {
				ctx := Interaction{Target: target, TextSelected: true, SearchEmpty: true}
				if got := ResolveInteraction(ctx, definition.Action, key, "ctrl"); got != RouteComponent {
					t.Fatalf("target %d action %q key %q = %d, want component", target, definition.Action, key, got)
				}
			}
		}
	}
	for _, target := range []InteractionTarget{TargetList, TargetSearch, TargetPreview, TargetControl} {
		for _, definition := range Definitions() {
			for _, key := range keys {
				ctx := Interaction{Target: target, Composing: true, TextSelected: true, SearchEmpty: true}
				if got := ResolveInteraction(ctx, definition.Action, key, "ctrl"); got != RouteComponent {
					t.Fatalf("composing target %d action %q key %q = %d, want component", target, definition.Action, key, got)
				}
			}
		}
	}
	if got := ResolveInteraction(Interaction{}, Copy, "meta+c", "meta"); got != RouteComponent {
		t.Fatalf("zero interaction = %d, want component", got)
	}
}

func TestResolveInteractionPreservesListActions(t *testing.T) {
	for _, definition := range Definitions() {
		ctx := Interaction{Target: TargetList, EditingKey: true, ControlUsesKey: true}
		if got := ResolveInteraction(ctx, definition.Action, "enter", "ctrl"); got != RoutePanel {
			t.Errorf("list action %q = %d, want panel", definition.Action, got)
		}
	}
}

func TestResolveInteractionSearchReservesEditingKeys(t *testing.T) {
	for _, primary := range []string{"ctrl", "meta"} {
		t.Run(primary, func(t *testing.T) {
			keys := []string{
				primary + "+c", primary + "+v", primary + "+x", primary + "+a",
				primary + "+z", primary + "+y", primary + "+shift+z", primary + "+shift+v",
				primary + "+alt+shift+v", primary + "+backspace", primary + "+delete",
				"alt+backspace", "alt+delete", "backspace", "delete", "space", "tab",
				"left", "right", "home", "end", "shift+left", "shift+right",
				"shift+up", "shift+down", primary + "+shift+up", primary + "+shift+down",
				"alt+shift+left", "alt+shift+right", "shift+enter", primary + "+enter",
			}
			for _, action := range []Action{Copy, CopyPlain, Paste, Delete, Favorite, ""} {
				for _, key := range keys {
					ctx := Interaction{Target: TargetSearch, EditingKey: true}
					if got := ResolveInteraction(ctx, action, key, primary); got != RouteComponent {
						t.Errorf("query action %q key %q = %d, want component", action, key, got)
					}
				}
			}
			// Empty text does not turn word deletion or shifted navigation into
			// item operations, even if an item action is bound to those keys.
			for _, key := range []string{"alt+backspace", primary + "+delete", primary + "+shift+up", "shift+left"} {
				ctx := Interaction{Target: TargetSearch, EditingKey: true, SearchEmpty: true}
				if got := ResolveInteraction(ctx, Delete, key, primary); got != RouteComponent {
					t.Errorf("empty search key %q = %d, want component", key, got)
				}
			}
		})
	}
}

func TestResolveInteractionSearchBridgesExplicitListKeys(t *testing.T) {
	for _, primary := range []string{"ctrl", "meta"} {
		t.Run(primary, func(t *testing.T) {
			for _, selected := range []bool{false, true} {
				for _, key := range []string{"enter", "escape", "pageup", "pagedown", primary + "+up", primary + "+down"} {
					ctx := Interaction{Target: TargetSearch, TextSelected: selected, EditingKey: true}
					// Custom Enter still bridges to an item action, except when
					// copying would take the key from a local search selection.
					for _, action := range []Action{Paste, Copy, CopyPlain, ""} {
						want := RoutePanel
						if selected && (action == Copy || action == CopyPlain) {
							want = RouteComponent
						}
						if got := ResolveInteraction(ctx, action, key, primary); got != want {
							t.Errorf("selected %v action %q key %q = %d, want %d", selected, action, key, got, want)
						}
					}
				}
				for _, tc := range []struct {
					action Action
					key    string
				}{{MoveUp, "up"}, {MoveDown, "down"}, {"", "up"}, {"", "down"}, {"suppress", "up"}, {"suppress", "down"}} {
					ctx := Interaction{Target: TargetSearch, TextSelected: selected, EditingKey: true}
					if got := ResolveInteraction(ctx, tc.action, tc.key, primary); got != RoutePanel {
						t.Errorf("selected %v action %q key %q = %d, want panel", selected, tc.action, tc.key, got)
					}
				}
				// Arrow keys only bridge when they are still the navigation bindings;
				// another action assigned to an arrow stays local to the search field.
				for _, action := range []Action{Paste, Copy, CopyPlain} {
					ctx := Interaction{Target: TargetSearch, TextSelected: selected, EditingKey: true}
					if got := ResolveInteraction(ctx, action, "up", primary); got != RouteComponent {
						t.Errorf("selected %v action %q up = %d, want component", selected, action, got)
					}
				}
			}
			for _, key := range []string{"backspace", "delete", "shift+up", "shift+down", "space", primary + "+a"} {
				ctx := Interaction{Target: TargetSearch, SearchEmpty: true, EditingKey: true}
				if got := ResolveInteraction(ctx, Delete, key, primary); got != RoutePanel {
					t.Errorf("empty search key %q = %d, want panel", key, got)
				}
				ctx.TextSelected = true
				if got := ResolveInteraction(ctx, Delete, key, primary); got != RouteComponent {
					t.Errorf("empty search with local selection key %q = %d, want component", key, got)
				}
			}
			for _, key := range []string{"alt+j", "f5", primary + "+e", primary + "+d"} {
				if got := ResolveInteraction(Interaction{Target: TargetSearch}, Paste, key, primary); got != RoutePanel {
					t.Errorf("non-editing custom key %q = %d, want panel", key, got)
				}
			}
		})
	}
}

func TestResolveInteractionSearchSelectionOwnsCustomCopy(t *testing.T) {
	for _, primary := range []string{"ctrl", "meta"} {
		for _, action := range []Action{Copy, CopyPlain} {
			for _, key := range []string{"alt+j", "f5", "enter", primary + "+shift+c", "alt+" + primary + "+c"} {
				ctx := Interaction{Target: TargetSearch, TextSelected: true}
				if got := ResolveInteraction(ctx, action, key, primary); got != RouteComponent {
					t.Errorf("search selection action %q key %q = %d, want component", action, key, got)
				}
				ctx.TextSelected = false
				if got := ResolveInteraction(ctx, action, key, primary); got != RoutePanel {
					t.Errorf("search without selection action %q key %q = %d, want panel", action, key, got)
				}
			}
		}
	}
}

func TestResolveInteractionPreviewCopiesLiveSelection(t *testing.T) {
	for _, primary := range []string{"ctrl", "meta"} {
		t.Run(primary, func(t *testing.T) {
			ctx := Interaction{Target: TargetPreview, TextSelected: true, EditingKey: true}
			for _, action := range []Action{Copy, CopyPlain} {
				for _, key := range []string{primary + "+c", primary + "+alt+c", "alt+j", "enter"} {
					if got := ResolveInteraction(ctx, action, key, primary); got != RouteSelection {
						t.Errorf("action %q key %q = %d, want selection", action, key, got)
					}
				}
			}
			// Standard copy belongs to the selection even if whole-entry Copy
			// is disabled, customized, or another action uses its former key.
			for _, action := range []Action{"", Delete, Paste} {
				if got := ResolveInteraction(ctx, action, primary+"+c", primary); got != RouteSelection {
					t.Errorf("native copy with action %q = %d, want selection", action, got)
				}
			}
			ctx.TextSelected = false
			for _, action := range []Action{"", Copy, CopyPlain} {
				if got := ResolveInteraction(ctx, action, primary+"+c", primary); got != RoutePanel {
					t.Errorf("expired selection action %q = %d, want panel", action, got)
				}
			}
		})
	}
}

func TestResolveInteractionPreviewKeepsSelectionCommandsLocal(t *testing.T) {
	for _, primary := range []string{"ctrl", "meta"} {
		t.Run(primary, func(t *testing.T) {
			for _, selected := range []bool{false, true} {
				keys := []string{
					primary + "+a", "shift+left", "shift+right", "shift+up", "shift+down",
					"shift+home", "shift+end", "shift+pageup", "shift+pagedown",
					primary + "+shift+left", primary + "+shift+down", "alt+shift+right",
				}
				for _, key := range keys {
					ctx := Interaction{Target: TargetPreview, TextSelected: selected}
					for _, action := range []Action{Delete, Copy, CopyPlain} {
						if got := ResolveInteraction(ctx, action, key, primary); got != RouteComponent {
							t.Errorf("selected %v action %q key %q = %d, want component", selected, action, key, got)
						}
					}
				}
			}
			for _, key := range []string{"left", "right", "up", "down", "home", "backspace", primary + "+v", "shift+enter", primary + "+enter"} {
				ctx := Interaction{Target: TargetPreview, TextSelected: true, EditingKey: true}
				if got := ResolveInteraction(ctx, Paste, key, primary); got != RouteComponent {
					t.Errorf("selected key %q = %d, want component", key, got)
				}
				ctx.TextSelected = false
				want := RoutePanel
				if key == "left" || key == "right" {
					want = RouteComponent
				}
				if got := ResolveInteraction(ctx, Paste, key, primary); got != want {
					t.Errorf("unselected key %q = %d, want %d", key, got, want)
				}
			}
			for _, key := range []string{"enter", "escape", "space"} {
				ctx := Interaction{Target: TargetPreview, TextSelected: true, EditingKey: true}
				if got := ResolveInteraction(ctx, Paste, key, primary); got != RoutePanel {
					t.Errorf("preview activation key %q = %d, want panel", key, got)
				}
			}
			ctx := Interaction{Target: TargetPreview, TextSelected: true}
			if got := ResolveInteraction(ctx, Favorite, primary+"+d", primary); got != RoutePanel {
				t.Errorf("non-editing preview action = %d, want panel", got)
			}
		})
	}
}

func TestResolveInteractionYieldsOnlyKeysUsedByFocusedControl(t *testing.T) {
	for _, key := range []string{"enter", "space", "up", "home", "ctrl+e", "meta+d"} {
		for _, definition := range Definitions() {
			ctx := Interaction{Target: TargetControl, ControlUsesKey: true}
			if got := ResolveInteraction(ctx, definition.Action, key, "ctrl"); got != RouteComponent {
				t.Errorf("control action %q key %q = %d, want component", definition.Action, key, got)
			}
			ctx.ControlUsesKey = false
			if got := ResolveInteraction(ctx, definition.Action, key, "ctrl"); got != RoutePanel {
				t.Errorf("unused control key %q action %q = %d, want panel", key, definition.Action, got)
			}
		}
	}
}

func TestCustomNavigationShortcutsBridgeModifiedKeysButKeepTypingAndArrowsLocal(t *testing.T) {
	for _, primary := range []string{"ctrl", "meta"} {
		for _, action := range []Action{MoveUp, MoveDown, PreviousCollection, NextCollection} {
			ctx := Interaction{Target: TargetSearch, EditingKey: true}
			for _, key := range []string{"ctrl+pagedown", "ctrl+pageup", "meta+pagedown", primary + "+tab", "alt+pagedown"} {
				if got := ResolveInteraction(ctx, action, key, primary); got != RoutePanel {
					t.Errorf("%s custom key %q = %d, want panel", action, key, got)
				}
				ctx.TextSelected = true
				if got := ResolveInteraction(ctx, action, key, primary); got != RoutePanel {
					t.Errorf("%s selected custom key %q = %d, want panel", action, key, got)
				}
				ctx.TextSelected = false
			}
			for _, key := range []string{"j", "w", "alt+j", primary + "+left", primary + "+right", "alt+left", "ctrl+backspace", "ctrl+delete", "shift+pagedown"} {
				if got := ResolveInteraction(ctx, action, key, primary); got != RouteComponent {
					t.Errorf("%s text-owned key %q = %d, want component", action, key, got)
				}
			}
		}
	}
	// A primary-letter or F-key custom binding is already non-editing and still
	// reaches the panel through the normal EditingKey fallback.
	for _, action := range []Action{MoveUp, MoveDown, PreviousCollection, NextCollection} {
		for _, key := range []string{"ctrl+j", "meta+pagedown", "f5"} {
			if got := ResolveInteraction(Interaction{Target: TargetSearch}, action, key, "ctrl"); got != RoutePanel {
				t.Errorf("%s non-editing key %q = %d, want panel", action, key, got)
			}
		}
	}
}

func TestCustomCollectionShortcutWorksInPreviewOnlyWithoutTextSelection(t *testing.T) {
	for _, action := range []Action{PreviousCollection, NextCollection} {
		if got := ResolveInteraction(Interaction{Target: TargetPreview, EditingKey: true}, action, "ctrl+pagedown", "ctrl"); got != RoutePanel {
			t.Errorf("%s preview without selection = %d, want panel", action, got)
		}
		if got := ResolveInteraction(Interaction{Target: TargetPreview, EditingKey: true, TextSelected: true}, action, "ctrl+pagedown", "ctrl"); got != RouteComponent {
			t.Errorf("%s preview with selection = %d, want component", action, got)
		}
		for _, key := range []string{"left", "right", "shift+left", "meta+shift+left"} {
			if got := ResolveInteraction(Interaction{Target: TargetPreview}, action, key, "meta"); got != RouteComponent {
				t.Errorf("%s preview arrow %q = %d, want component", action, key, got)
			}
		}
	}
}
