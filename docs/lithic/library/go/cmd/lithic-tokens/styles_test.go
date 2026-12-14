package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Each broken file must be refused with a message that names the style and the key.
func TestStyleFilesMustAnswerTheSameQuestions(t *testing.T) {
	for _, test := range []struct{ name, style, from, to, want string }{
		{"missing part", "material", `"tooltip": 4`, `"tooltop": 4`, "material: corner.tooltip is missing"},
		{"unknown role", "fluent", `"switchOn": "sel"`, `"switchOn": "blue"`, `fluent: paint.switchOn names no role: "blue"`},
		{"unmatched change", "adwaita", `"toggleWidth"`, `"toggleWidht"`, "adwaita: size.toggleWidht is not in the other style files"},
		{"unknown shape", "material", `"shape": "round"`, `"shape": "oval"`, "material: shape is oval"},
		{"wrong id", "fluent", `"id": "fluent"`, `"id": "lithic"`, "id is lithic, want fluent"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := tempRoot(t)
			path := filepath.Join(root, "..", test.style, "style.json")
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			broken := bytes.Replace(data, []byte(test.from), []byte(test.to), 1)
			if bytes.Equal(data, broken) {
				t.Fatalf("%s holds no %s", path, test.from)
			}
			if err := os.WriteFile(path, broken, 0o644); err != nil {
				t.Fatal(err)
			}
			if err := run(root, false); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want one holding %q", err, test.want)
			}
		})
	}
}

func TestLithicStyleIsTheTokens(t *testing.T) {
	tokens, err := readTokens(filepath.Join(sourceRoot(), "tokens.json"))
	if err != nil {
		t.Fatal(err)
	}
	styles, err := readStyles(sourceRoot(), tokens)
	if err != nil {
		t.Fatal(err)
	}
	for _, group := range overrideGroups {
		want, _ := compactJSON(tokens[group])
		if got, _ := compactJSON(styles[0].groups[group]); got != want {
			t.Errorf("lithic %s differs from tokens.json", group)
		}
	}
	if width := styles[1].groups["size"].(map[string]any)["toggleWidth"]; width == tokens["size"].(map[string]any)["toggleWidth"] {
		t.Errorf("material toggleWidth is still Lithic's %v", width)
	}
}
