package main

import (
	"os"
	"path/filepath"
	"strconv"

	"ryoku-hub/internal/mobile"
)

func runMobile(args []string) error {
	s := mobile.Service{
		Dir:    filepath.Join(stateHome(), "ryoku", "mobile"),
		Write:  atomicWrite,
		Output: readLimitedCommand,
		Look:   mobileLook,
	}
	return s.Run(args, os.Stdout)
}

func mobileLook() mobile.Look {
	shell := readJSONMap(shellStorePath())
	theme, _ := shell["theme"].(map[string]any)
	style, _ := theme["design"].(string)
	switch style {
	case "material", "adwaita", "fluent":
	default:
		style = "lithic"
	}
	mode := readJSONMap(filepath.Join(ryokuConfigDir(), "matugen.json"))["mode"]
	colors := readPalette(fastfetchPalettePath())
	accent := "#ce5e32"
	if theme["colours"] == "wallpaper" {
		if readJSONMap(themeStatePath())["followWallpaper"] == false {
			colors = nil
		}
		if fixed, ok := shell["themePalette"].(map[string]any); ok {
			if colors == nil {
				colors = map[string]string{}
			}
			for _, key := range []string{"surface", "primary"} {
				if value, ok := fixed[key].(string); ok && ffHexColor.MatchString(value) {
					colors[key] = value
				}
			}
		}
		if primary := colors["primary"]; ffHexColor.MatchString(primary) {
			accent = primary
		}
		mode = nil
	}
	dark := mode != "light"
	if surface := colors["surface"]; mode != "dark" && mode != "light" && ffHexColor.MatchString(surface) {
		rgb, _ := strconv.ParseUint(surface[1:], 16, 32)
		dark = 299*(rgb>>16)+587*(rgb>>8&255)+114*(rgb&255) <= 127500
	}
	return mobile.Look{Style: style, Accent: accent, Dark: dark}
}
