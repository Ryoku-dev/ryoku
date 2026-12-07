package knowledge

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestKnowledgeProvidesCompleteUserTaskInstructions(t *testing.T) {
	root, err := filepath.Abs("../../../../vault")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("RYOKU_VAULT_SHARE", root)
	for _, tc := range []struct {
		query string
		want  []string
	}{
		{"open ryotunes windowed, my browser and obsidian in a new workspace", []string{"workspace.focus", "window.moveToWorkspace", "window.float"}},
		{"start ryotunes and play kanye west", []string{"ryotunes-cli search", "ryotunes-cli play", "ryotunes-cli get_playback"}},
	} {
		t.Run(tc.query, func(t *testing.T) {
			hits, err := searchKnowledge(tc.query)
			if err != nil {
				t.Fatal(err)
			}
			var text strings.Builder
			for _, h := range hits {
				text.WriteString(h.Text)
				text.WriteByte('\n')
			}
			for _, want := range tc.want {
				if !strings.Contains(text.String(), want) {
					t.Errorf("retrieved guidance omitted %q: %s", want, text.String())
				}
			}
		})
	}
}
