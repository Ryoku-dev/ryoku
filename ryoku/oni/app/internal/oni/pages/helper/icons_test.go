package helper

import "testing"

// Every icon name onid gives a built-in action has its own icon, and a name
// nobody knows still draws one.
func TestActionIcons(t *testing.T) {
	seen := map[any]string{}
	for _, name := range []string{"translate", "explain", "summarize", "answer", "code", "improve", "grammar", "shorter", "longer", "reply", "ask"} {
		icon := actionIcon(name)
		if icon == actionIconFallback {
			t.Errorf("%s has no icon", name)
		}
		if other, dup := seen[icon]; dup {
			t.Errorf("%s and %s share an icon", name, other)
		}
		seen[icon] = name
	}
	if actionIcon("bolt") != actionIconFallback || actionIcon("") != actionIconFallback {
		t.Error("an unknown name has no fallback")
	}
}
