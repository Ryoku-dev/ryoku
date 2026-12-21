package main

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
)

// value is what a web renderer accepts from the exporter (Card Studio's use-ryoku-native.ts)
var value = regexp.MustCompile(`^(#[0-9a-f]{8}|-?[0-9.]+(px|%|ms)|cubic-bezier\((-?[0-9.]+, ){3}-?[0-9.]+\))$`)

func TestExportEveryStyleAndMode(t *testing.T) {
	for _, style := range []string{"lithic", "material", "adwaita", "fluent"} {
		for _, mode := range []string{"dark", "light"} {
			dir := t.TempDir()
			write := func(name, body string) {
				path := filepath.Join(dir, "ryoku", name)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			write("shell.json", `{"theme":{"design":"`+style+`","motion":{"reduce":true}}}`)
			write("matugen.json", `{"mode":"`+mode+`"}`)
			got := export(palette.ReadDesktop(palette.WithEnv(false), palette.WithDirs(dir, dir, filepath.Join(dir, "os-release"))))
			if got.Design != style || got.Dark != (mode == "dark") || !got.ReduceMotion {
				t.Fatalf("%s %s: design %q dark %v reduce %v", style, mode, got.Design, got.Dark, got.ReduceMotion)
			}
			for _, name := range []string{"--paper", "--ink", "--surface", "--line", "--action", "--on-action", "--focus",
				"--success", "--danger", "--gold", "--lapis", "--stone1", "--stone4",
				"--control-radius", "--native-panel-radius", "--lithic-corner-button",
				"--lithic-alpha-hover-ink", "--lithic-paint-focus", "--lithic-motion-press", "--lithic-motion-curve-tint"} {
				if got.Variables[name] == "" {
					t.Errorf("%s %s: %s missing", style, mode, name)
				}
			}
			for name, v := range got.Variables {
				if !value.MatchString(v) {
					t.Errorf("%s %s: %s = %q is not a value a renderer takes", style, mode, name, v)
				}
			}
		}
	}
}
