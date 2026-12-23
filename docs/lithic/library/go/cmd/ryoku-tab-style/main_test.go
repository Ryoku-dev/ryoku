package main

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
)

func TestNativeTabStyle(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "ryoku"), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(file, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "ryoku", file), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	style := func(design, colours, contrast, tint, scheme string) string {
		t.Helper()
		write("shell.json", fmt.Sprintf(`{"theme":{"design":%q,"colours":%q,"contrast":%q,"tint":%q,"theme":"Named"},"themePalette":%s}`,
			design, colours, contrast, tint, scheme))
		return tabStyle(palette.ReadDesktop(palette.WithDirs(dir, dir, filepath.Join(dir, "os-release")), palette.WithEnv(false)))
	}
	write("matugen.json", `{"mode":"dark"}`)
	write("colors.json", `{"surface":"#f0f0f0","surfaceContainer":"#eeddcc"}`)
	write("theme.json", `{"followWallpaper":false}`)
	const named = `{"surface":"#002749","surfaceContainer":"#112233","onSurface":"#f5f7ff","onSurfaceVariant":"#b6c3dc",
		"secondaryContainer":"#33476c","onSecondaryContainer":"#f6f1ff"}`
	record := regexp.MustCompile(`^(?:[0-9A-F]{6} ){4}[0-9]+$`)
	for design, corner := range map[string]string{"lithic": "4", "material": "0", "adwaita": "9", "fluent": "4"} {
		ryoku := style(design, "ryoku", "standard", "off", "{}")
		if got := style(design, "ryoku", "standard", "medium", named); got != ryoku {
			t.Fatalf("%s: a named scheme or tint changed Ryoku colours: %q != %q", design, got, ryoku)
		}
		off := style(design, "wallpaper", "standard", "off", named)
		if !record.MatchString(off) || !strings.HasSuffix(off, " "+corner) || off == ryoku {
			t.Fatalf("%s: unexpected native style %q (Ryoku: %q)", design, off, ryoku)
		}
		medium := style(design, "wallpaper", "standard", "medium", named)
		low := style(design, "wallpaper", "standard", "low", named)
		if design == "lithic" && (off == low || low == medium || off == medium) {
			t.Fatalf("Lithic tints did not reach the plate: %q / %q / %q", off, low, medium)
		}
		if design == "material" && (off != "33476C 112233 F6F1FF B6C3DC 0" || medium != off) {
			t.Fatalf("Material did not wear the named roles unchanged: %q / %q", off, medium)
		}
	}
	const grey = `{"surface":"#333333","surfaceContainer":"#333333","onSurface":"#333333","onSurfaceVariant":"#333333",
		"secondaryContainer":"#333333","onSecondaryContainer":"#333333"}`
	got := strings.Fields(style("material", "wallpaper", "standard", "off", grey))
	if got[0] == got[1] || got[2] != "FFFFFF" || got[3] != "FFFFFF" {
		t.Fatalf("equal scheme colours hid the selection or label: %v", got)
	}
	if got := style("material", "wallpaper", "high", "off", grey); got != "FFFFFF 333333 333333 FFFFFF 0" {
		t.Fatalf("high contrast: %q", got)
	}
	// #747474 on #ffffff is 4.66:1 and #767676 is 4.54:1, either side of 4.6.
	const near = `{"surface":"#ffffff","surfaceContainer":"#ffffff","onSurface":"#000000","onSurfaceVariant":"#767676",
		"secondaryContainer":"#ffffff","onSecondaryContainer":"#747474"}`
	if got := strings.Fields(style("material", "wallpaper", "standard", "off", near)); got[3] == "767676" {
		t.Fatalf("tab text below 4.6:1 was kept: %v", got)
	}
	black := palette.InkOn(color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	for _, c := range []struct {
		ink   uint8
		floor float64
		keep  bool
	}{{0x74, 4.6, true}, {0x76, 4.6, false}, {0x74, 5, false}, {0x6e, 5, true}} {
		ink := color.NRGBA{R: c.ink, G: c.ink, B: c.ink, A: 255}
		got := readable(ink, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, c.floor)
		if (got == ink) != c.keep || (!c.keep && got != black) {
			t.Fatalf("grey %02x at %.1f: %v", c.ink, c.floor, got)
		}
	}
	write("theme.json", `{"followWallpaper":true}`)
	if got := strings.Fields(style("material", "wallpaper", "standard", "off", "{}")); got[1] != "EEDDCC" {
		t.Fatalf("wallpaper cache did not reach the plate: %v", got)
	}
	write("matugen.json", `{"mode":"light"}`)
	light := style("material", "ryoku", "standard", "off", named)
	write("matugen.json", `{"mode":"dark"}`)
	if dark := style("material", "ryoku", "standard", "off", named); light == dark {
		t.Fatalf("edition mode did not change the native plate: %q", light)
	}
}
