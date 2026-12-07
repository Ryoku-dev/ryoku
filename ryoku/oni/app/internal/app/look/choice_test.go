package look

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
)

// desktop writes a Ryoku desktop into a home of its own: Material, light,
// on wallpaper colours with a green seed.
func desktop(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	config, cache := filepath.Join(root, "config"), filepath.Join(root, "cache")
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_CACHE_HOME", cache)
	for _, name := range []string{"LITHIC_DESIGN", "LITHIC_PALETTE_JSON"} {
		t.Setenv(name, "")
	}
	for path, text := range map[string]string{
		filepath.Join(config, "ryoku", "shell.json"):   `{"theme":{"design":"material","colours":"wallpaper"}}`,
		filepath.Join(config, "ryoku", "matugen.json"): `{"mode":"light"}`,
		filepath.Join(cache, "ryoku", "colors.json"):   `{"surface":"#f5fbf3","onSurface":"#171d19","primary":"#2a6a47","onPrimary":"#ffffff"}`,
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAnEmptyChoiceWearsTheDesktop(t *testing.T) {
	desktop(t)
	got := Read(Choice{})
	if got.Design != design.Material || got.Colours != palette.Wallpaper || got.Roles.Dark {
		t.Fatalf("read %v on %v colours, dark %v", got.Design, got.Colours, got.Roles.Dark)
	}
}

func TestALookPinnedWholeOwesNothingToTheDesktop(t *testing.T) {
	desktop(t)
	for _, c := range []Choice{
		{Mode: "dark", Design: "lithic", Colours: "ryoku"},
		{Mode: "light", Design: "lithic", Colours: "ryoku"},
		{Mode: "dark", Design: "material", Colours: "wallpaper"},
		{Mode: "dark", Design: "adwaita", Colours: "wallpaper"},
		{Mode: "dark", Design: "fluent", Colours: "wallpaper"},
	} {
		got := Read(c)
		want, _ := design.Parse(c.Design)
		if got.Design != want || got.Colours.String() != c.Colours || got.Roles.Dark != (c.Mode == "dark") {
			t.Fatalf("%+v read as %v on %v colours, dark %v", c, got.Design, got.Colours, got.Roles.Dark)
		}
		// the machine's wallpaper is light and green; a pinned dark wallpaper look must not borrow it
		if c.Colours == "wallpaper" && got.Palette.Dark != (c.Mode == "dark") {
			t.Fatalf("%+v wears a wallpaper palette of the other tone", c)
		}
	}
	dark, light := Read(Choice{Mode: "dark", Design: "lithic", Colours: "ryoku"}), Read(Choice{Mode: "light", Design: "lithic", Colours: "ryoku"})
	if dark.Roles.Ground == light.Roles.Ground {
		t.Fatal("dark and light wear the same ground")
	}
}

func TestAPartlyPinnedLookKeepsTheRestOfTheDesktop(t *testing.T) {
	desktop(t)
	got := Read(Choice{Mode: "dark"})
	if !got.Roles.Dark || got.Design != design.Material || got.Colours != palette.Wallpaper {
		t.Fatalf("pinning the mode read %v on %v colours, dark %v", got.Design, got.Colours, got.Roles.Dark)
	}
	got = Read(Choice{Design: "fluent"})
	if got.Design != design.Fluent || got.Roles.Dark || got.Colours != palette.Wallpaper {
		t.Fatalf("pinning the design read %v on %v colours, dark %v", got.Design, got.Colours, got.Roles.Dark)
	}
}

func TestAWordTheLookDoesNotKnowIsRefused(t *testing.T) {
	for _, c := range []Choice{{Mode: "dim"}, {Design: "cupertino"}, {Colours: "rainbow"}} {
		if err := c.Validate(); err == nil {
			t.Fatalf("%+v was taken", c)
		}
	}
	if err := (Choice{Mode: "follow", Design: "adwaita", Colours: "wallpaper"}).Validate(); err != nil {
		t.Fatal(err)
	}
}
