package look

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"os"
	"path/filepath"

	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
)

// Choice pins parts of the look for one run. It exists for renders and
// tests: a window with an empty Choice follows the desktop and nothing else.
type Choice struct {
	// Mode is dark or light; empty or follow keeps the desktop's.
	Mode string
	// Design is lithic, material, adwaita or fluent; empty keeps the desktop's.
	Design string
	// Colours is ryoku or wallpaper; empty keeps the desktop's.
	Colours string
}

// Validate refuses a word the look does not know.
func (c Choice) Validate() error {
	switch c.Mode {
	case "", "dark", "light", "follow":
	default:
		return errors.New(i18n.Tf("The mode %q is not dark, light or follow.", c.Mode))
	}
	if c.Design != "" {
		if _, ok := design.Parse(c.Design); !ok {
			return errors.New(i18n.Tf("The design %q is not lithic, material, adwaita or fluent.", c.Design))
		}
	}
	switch c.Colours {
	case "", "ryoku", "wallpaper":
	default:
		return errors.New(i18n.Tf("The colours %q are not ryoku or wallpaper.", c.Colours))
	}
	return nil
}

// Pinned reports whether any part of the look is fixed for this run.
func (c Choice) Pinned() bool {
	return c.Mode == "dark" || c.Mode == "light" || c.Design != "" || c.Colours != ""
}

// whole reports whether every part of the look is pinned, so nothing of the
// machine's own look is needed.
func (c Choice) whole() bool {
	return (c.Mode == "dark" || c.Mode == "light") && c.Design != "" && c.Colours != ""
}

// Read returns the look to wear now: the desktop's, with the pinned parts of
// c over it. A look pinned whole reads nothing of the desktop, so a render
// is the same on every machine.
func Read(c Choice) palette.Desktop {
	if !c.Pinned() {
		return palette.ReadDesktop()
	}
	live := palette.Desktop{Gloss: true}
	if !c.whole() {
		live = palette.ReadDesktop()
	}
	style, colours, dark := c.Design, c.Colours, live.Roles.Dark
	if style == "" {
		style = live.Design.String()
	}
	if colours == "" {
		colours = live.Colours.String()
	}
	switch c.Mode {
	case "dark":
		dark = true
	case "light":
		dark = false
	}
	pinned, err := pinnedReading(style, colours, dark, live)
	if err != nil {
		return live
	}
	return pinned
}

// Watch follows the desktop for the life of ctx and hands every new look to
// offer, on the watcher's goroutine. A pinned look never changes, so it
// watches nothing.
func Watch(ctx context.Context, c Choice, offer func(palette.Desktop)) {
	if c.Pinned() {
		return
	}
	_ = palette.WatchDesktop(ctx, offer)
}

// pinnedReading asks the library for the look a desktop with exactly these
// settings would have, by reading a private copy of the files it reads.
func pinnedReading(style, colours string, dark bool, live palette.Desktop) (palette.Desktop, error) {
	root, err := os.MkdirTemp("", "ryoni-look-")
	if err != nil {
		return palette.Desktop{}, err
	}
	defer os.RemoveAll(root)
	config, cache := filepath.Join(root, "config"), filepath.Join(root, "cache")
	mode := "light"
	if dark {
		mode = "dark"
	}
	contrast, tint := "standard", "off"
	if live.Look.Contrast == palette.High {
		contrast = "high"
	}
	switch live.Look.Tint {
	case palette.TintLow:
		tint = "low"
	case palette.TintMedium:
		tint = "medium"
	}
	files := map[string]any{
		filepath.Join(config, "ryoku", "shell.json"): map[string]any{
			"theme": map[string]any{
				"design": style, "colours": colours, "contrast": contrast, "tint": tint,
				"motion": map[string]any{"reduce": live.ReduceMotion},
			},
			"showJapaneseGloss": live.Gloss,
		},
		filepath.Join(config, "ryoku", "matugen.json"): map[string]any{"mode": mode},
	}
	if colours == "wallpaper" {
		files[filepath.Join(cache, "ryoku", "colors.json")] = wallpaperRoles(dark, live)
	}
	for path, value := range files {
		data, err := json.Marshal(value)
		if err != nil {
			return palette.Desktop{}, err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return palette.Desktop{}, err
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			return palette.Desktop{}, err
		}
	}
	// an os-release that is not there keeps the signature's own accent instead of this machine's edition
	return palette.ReadDesktop(palette.WithEnv(false), palette.WithDirs(config, cache, filepath.Join(root, "os-release"))), nil
}

// wallpaperRoles is the desktop's own wallpaper palette when it has one of
// the wanted tone, and otherwise a stock one so a render never depends on
// the wallpaper of the machine it runs on.
func wallpaperRoles(dark bool, live palette.Desktop) map[string]string {
	if _, ok := live.Palette.Roles["surface"]; ok && live.Colours == palette.Wallpaper && live.Palette.Dark == dark {
		roles := make(map[string]string, len(live.Palette.Roles))
		for name, ink := range live.Palette.Roles {
			roles[name] = hex(ink)
		}
		return roles
	}
	if dark {
		return stockDark
	}
	return stockLight
}

func hex(c color.NRGBA) string {
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}
