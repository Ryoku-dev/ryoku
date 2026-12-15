package main

import (
	"encoding/json"
	"io"
	"maps"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"ryoku-hub/internal/mobile"
)

func runMobile(args []string) error {
	dir := os.Getenv("RYOKU_MOBILE_STATE_DIR")
	if dir == "" {
		dir = filepath.Join(stateHome(), "ryoku", "mobile")
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	s := mobile.Service{
		CardTool:  self,
		Dir:       dir,
		Write:     atomicWrite,
		Shell:     dialDaemon,
		Output:    readLimitedCommand,
		Look:      mobileLook,
		Wallpaper: mobileWallpaper,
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

// Ryogami publishes the painted still even for video wallpapers. Ignore the
// picker's uncommitted previews and never request a screenshot.
func mobileWallpaper() string {
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if runtime == "" {
		return currentWallpaper()
	}
	conn, err := net.DialTimeout("unix", filepath.Join(runtime, "ryogami.sock"), 120*time.Millisecond)
	if err != nil {
		return currentWallpaper()
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(150 * time.Millisecond))
	if _, err = io.WriteString(conn, "subscribe wallpaper\n"); err != nil {
		return currentWallpaper()
	}
	type entry struct {
		Path    string `json:"path"`
		Preview bool   `json:"preview"`
	}
	var frame struct {
		Default entry            `json:"default"`
		Outputs map[string]entry `json:"outputs"`
	}
	if json.NewDecoder(io.LimitReader(conn, 64<<10)).Decode(&frame) == nil {
		for _, output := range slices.Sorted(maps.Keys(frame.Outputs)) {
			if e := frame.Outputs[output]; !e.Preview && e.Path != "" {
				return e.Path
			}
		}
		if !frame.Default.Preview && frame.Default.Path != "" {
			return frame.Default.Path
		}
	}
	return currentWallpaper()
}
