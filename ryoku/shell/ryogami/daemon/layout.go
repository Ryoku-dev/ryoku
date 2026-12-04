package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// wallpaperLayout is independent of the current image: changing wallpaper or
// previewing a candidate must not destroy an output's layout.
type wallpaperLayout struct {
	Mode           string      `json:"mode"`
	Tree           *layoutNode `json:"tree,omitempty"`
	Gap            int         `json:"gap,omitempty"`
	PrimaryID      int         `json:"primaryId,omitempty"`
	Margin         int         `json:"margin,omitempty"`
	Radius         int         `json:"radius,omitempty"`
	Size           int         `json:"size,omitempty"`
	Shape          string      `json:"shape,omitempty"`
	OnlyWhenLocked bool        `json:"onlyWhenLocked,omitempty"`
	Color          string      `json:"color,omitempty"`
}

type layoutNode struct {
	Type      string      `json:"t"`
	ID        int         `json:"id,omitempty"`
	Image     string      `json:"img,omitempty"`
	Direction string      `json:"d,omitempty"`
	Ratio     float64     `json:"r,omitempty"`
	A         *layoutNode `json:"a,omitempty"`
	B         *layoutNode `json:"b,omitempty"`
}

func validateLayout(l wallpaperLayout) error {
	if l.Mode != "off" && l.Mode != "collage" && l.Mode != "centered" {
		return fmt.Errorf("invalid layout mode")
	}
	switch l.Shape {
	case "", "circle", "square", "rounded", "Circle", "Square", "Slanted", "Arch", "Fan", "Arrow", "SemiCircle", "Oval", "Pill", "Triangle", "Diamond", "ClamShell", "Pentagon", "Gem", "Sunny", "VerySunny", "Cookie4Sided", "Cookie6Sided", "Cookie7Sided", "Cookie9Sided", "Cookie12Sided", "Ghostish", "Clover4Leaf", "Clover8Leaf", "Burst", "SoftBurst", "Boom", "SoftBoom", "Flower", "Puffy", "PuffyDiamond", "PixelCircle", "PixelTriangle", "Bun", "Heart":
	default:
		return fmt.Errorf("invalid centered shape")
	}
	if l.Gap < 0 || l.Gap > 200 || l.Margin < 0 || l.Margin > 400 || l.Radius < 0 || l.Radius > 400 || l.Size < 0 || l.Size > 4096 {
		return fmt.Errorf("layout dimensions out of range")
	}
	if len(l.Color) > 32 {
		return fmt.Errorf("invalid color")
	}
	if l.Mode != "collage" {
		return nil
	}
	count := 0
	ids := map[int]bool{}
	var walk func(*layoutNode, int) error
	walk = func(n *layoutNode, depth int) error {
		if n == nil || depth > 6 {
			return fmt.Errorf("invalid layout tree")
		}
		if n.Type == "leaf" {
			count++
			if count > 6 || n.ID < 1 || ids[n.ID] || len(n.Image) > 4096 || n.A != nil || n.B != nil {
				return fmt.Errorf("invalid layout tile")
			}
			ids[n.ID] = true
			return nil
		}
		if n.Type != "split" || (n.Direction != "v" && n.Direction != "h") || n.Ratio < 0.15 || n.Ratio > 0.85 {
			return fmt.Errorf("invalid layout split")
		}
		if err := walk(n.A, depth+1); err != nil {
			return err
		}
		return walk(n.B, depth+1)
	}
	return walk(l.Tree, 0)
}

func layoutPath() string { return filepath.Join(ryokuConfigDir(), "wallpaper-layouts.json") }

func loadLayouts() map[string]wallpaperLayout {
	layouts := map[string]wallpaperLayout{}
	b, err := os.ReadFile(layoutPath())
	if err != nil || json.Unmarshal(b, &layouts) != nil {
		return map[string]wallpaperLayout{}
	}
	for output, layout := range layouts {
		if output == "" || validateLayout(layout) != nil {
			delete(layouts, output)
		}
	}
	return layouts
}

// Persist before publishing: a successful response always survives restart.
func saveLayouts(layouts map[string]wallpaperLayout) error {
	b, err := json.MarshalIndent(layouts, "", "  ")
	if err != nil {
		return err
	}
	path := layoutPath()
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".wallpaper-layouts-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func (w *wallSurface) setLayout(output string, layout wallpaperLayout) error {
	if output == "" || len(output) > 256 {
		return fmt.Errorf("missing output")
	}
	if err := validateLayout(layout); err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	next := make(map[string]wallpaperLayout, len(w.layouts)+1)
	for k, v := range w.layouts {
		next[k] = v
	}
	next[output] = layout
	if err := saveLayouts(next); err != nil {
		return err
	}
	w.layouts = next
	w.publishLocked()
	return nil
}
