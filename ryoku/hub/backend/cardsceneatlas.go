package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"path/filepath"
	"slices"
)

// A fixed grid keeps the recipient's GPU cost bounded. A single trusted Image
// displays one tile at a time without parsing an animation or fetching assets.
const sceneCols, sceneRows = 8, 6

var sceneTiles = [...]image.Point{{252, 352}, {189, 264}, {126, 176}, {90, 126}}

func sceneArtSize(w, h int, scene studioScene) bool {
	if scene.Parallax != nil {
		return slices.Contains(depthSheets, image.Pt(w, h))
	}
	if scene.LoopMS == 0 {
		return w > 0 && h > 0 && w <= 630 && h <= 880
	}
	for _, tile := range sceneTiles {
		if w == tile.X*sceneCols && h == tile.Y*sceneRows {
			return true
		}
	}
	return false
}

// Qt grabToImage multiplies the requested logical size by the window's
// (sometimes fractional) scale factor. Normalize once, before embedding.
// These limits apply only to the owner's local captures, never to a received sheet.
func sceneCaptureSize(w, h int, tile image.Point) bool {
	if w < tile.X || h < tile.Y || w > 3*tile.X || h > 3*tile.Y {
		return false
	}
	delta := w*tile.Y - h*tile.X
	return delta >= -tile.X-tile.Y && delta <= tile.X+tile.Y
}

// Only the local exporter opens a directory. Capture uses just the visible
// planes, without the UI, a badge, private project data or a scene backdrop.
func publicSceneArt(layer string, scene *studioScene) ([]byte, error) {
	if scene.Parallax != nil {
		return publicDepthPair(layer)
	}
	if scene.LoopMS == 0 {
		return publicOverlay(layer)
	}
	frames := make([]*image.NRGBA, sceneCols*sceneRows)
	moving := false
	for i := range frames {
		path := filepath.Join(layer, fmt.Sprintf("frame-%03d.png", i))
		raw, err := readBoundedFile(path, 4<<20)
		if err != nil {
			return nil, err
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(raw))
		if err != nil || !sceneCaptureSize(cfg.Width, cfg.Height, sceneTiles[0]) {
			return nil, fmt.Errorf("expected a 252 by 352 PNG for scene frame %d", i+1)
		}
		img, err := decodePicture(raw)
		if err != nil {
			return nil, err
		}
		frames[i] = studioScale(studioNRGBA(img), sceneTiles[0].X, sceneTiles[0].Y)
		if !moving && !bytes.Equal(frames[i].Pix, frames[0].Pix) {
			moving = true
		}
	}
	if moving {
		atlas, err := makeSceneAtlas(frames)
		if err != nil || atlas != nil {
			return atlas, err
		}
	}
	// Identical frames or an overly complex loop: retain the full still.
	scene.LoopMS = 0
	scene.Builtin = ""
	if scene.Preset == "print" {
		return nil, nil
	}
	return publicOverlay(filepath.Join(layer, "still.png"))
}

func makeSceneAtlas(frames []*image.NRGBA) ([]byte, error) {
	for _, tile := range sceneTiles {
		sheet := image.NewNRGBA(image.Rect(0, 0, tile.X*sceneCols, tile.Y*sceneRows))
		for i, src := range frames {
			dst := image.Pt(i%sceneCols*tile.X, i/sceneCols*tile.Y)
			img := studioScale(src, tile.X, tile.Y)
			draw.Draw(sheet, img.Bounds().Add(dst), img, image.Point{}, draw.Src)
		}
		raw, err := pngBytes(sheet)
		if err != nil {
			return nil, err
		}
		if len(raw) <= maxSceneArtBytes {
			return raw, nil
		}
		// Prefer a consistent palette across all frames over cutting the
		// resolution of detailed sprites. Never dither transparent edges.
		raw, err = pngBytes(scenePalette(sheet))
		if err != nil {
			return nil, err
		}
		if len(raw) <= maxSceneArtBytes {
			return raw, nil
		}
	}
	return nil, nil
}

// Four bits per channel bound the histogram independent of image content.
// The most frequent bins represent the sprite. Use premultiplied distance
// when mapping rarer colours so semitransparent edges retain their coverage.
func scenePalette(sheet *image.NRGBA) *image.Paletted {
	type bin struct {
		r, g, b, a, n uint32
		index         byte
	}
	bins := make([]bin, 65536)
	var used []int
	key := func(p []byte) int { return int(p[0]>>4)<<12 | int(p[1]>>4)<<8 | int(p[2]>>4)<<4 | int(p[3]>>4) }
	for i := 0; i < len(sheet.Pix); i += 4 {
		p := sheet.Pix[i : i+4]
		if p[3] == 0 {
			continue
		}
		k := key(p)
		v := &bins[k]
		if v.n == 0 {
			used = append(used, k)
		}
		v.r += uint32(p[0])
		v.g += uint32(p[1])
		v.b += uint32(p[2])
		v.a += uint32(p[3])
		v.n++
	}
	slices.SortStableFunc(used, func(i, j int) int { return int(bins[j].n) - int(bins[i].n) })
	palette := color.Palette{color.NRGBA{}}
	for _, k := range used {
		v := &bins[k]
		c := color.NRGBA{R: byte(v.r / v.n), G: byte(v.g / v.n), B: byte(v.b / v.n), A: byte(v.a / v.n)}
		if len(palette) < 256 {
			v.index = byte(len(palette))
			palette = append(palette, c)
		} else {
			v.index = byte(palette.Index(c))
		}
	}
	indexed := image.NewPaletted(sheet.Rect, palette)
	for i := range indexed.Pix {
		p := sheet.Pix[4*i : 4*i+4]
		if p[3] != 0 {
			indexed.Pix[i] = bins[key(p)].index
		}
	}
	return indexed
}
