package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"image/png"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

//go:embed studiodepth.py
var studioDepthProgram string

// Models are creator tools only. An incoming card can never start this worker.
func studioDepthWorker(mode string, prompts []string, png []byte) ([]byte, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	args := []string{"-EP", "-c", studioDepthProgram, filepath.Join(dir, "ryoku", "studio-models"), mode}
	cmd := exec.CommandContext(ctx, "python3", append(args, prompts...)...)
	cmd.Stdin = bytes.NewReader(png)
	var diag bytes.Buffer
	cmd.Stderr = &diag
	out, err := cmd.Output()
	if err != nil {
		if diag.Len() == 0 {
			return nil, fmt.Errorf("local depth worker: %w", err)
		}
		return nil, errors.New(studioClip(strings.TrimSpace(diag.String()), 480))
	}
	return out, nil
}

func studioDepth(args []string) (any, error) {
	if len(args) == 1 && args[0] == "install" {
		_, err := studioDepthWorker("install", nil, nil)
		return map[string]bool{"installed": err == nil}, err
	}
	patch := len(args) > 3 && args[len(args)-1] == "--patch"
	if patch {
		args = args[:len(args)-1]
	}
	if len(args) < 3 || len(args) > 515 || (len(args) > 35 && args[2] != "lasso") || !slices.Contains([]string{"cutout", "map", "parallax", "lasso"}, args[2]) {
		return nil, errors.New("usage: ryoku-hub studio depth install | <id> <layer> cutout|map|parallax|lasso [x,y,1 x,y,0 ...] [--patch]")
	}
	id, layer, mode, points := args[0], args[1], args[2], args[3:]
	if len(points) == 0 {
		points = []string{"0.5,0.5,1"}
	}
	for _, pt := range points {
		parts := strings.Split(pt, ",")
		if len(parts) != 3 || (parts[2] != "1" && parts[2] != "0") {
			return nil, errors.New("mark the subject with x,y,1 or background with x,y,0")
		}
		for _, v := range parts[:2] {
			n, err := strconv.ParseFloat(v, 64)
			if err != nil || !sceneRange(n, 0, 1) {
				return nil, errors.New("mark coordinates must be between 0 and 1")
			}
		}
	}
	p, dir, err := studioLoad(id)
	if err != nil {
		return nil, err
	}
	idx := slices.IndexFunc(p.Layers, func(l studioLayer) bool { return l.ID == layer })
	if idx < 0 {
		return nil, errors.New("select a picture first")
	}
	old := p.Layers[idx]
	if old.Kind != "image" || old.Locked || !strings.HasSuffix(old.Src, ".png") || p.Assets[old.Src].Frames != 1 {
		return nil, errors.New("select an unlocked still picture")
	}
	if mode == "parallax" && !strings.HasPrefix(old.Plane, "art") && old.Plane != "background" {
		return nil, errors.New("move the picture to the background or an art plane first")
	}
	data, err := readPictureFile(filepath.Join(dir, "assets", old.Src))
	if err != nil {
		return nil, err
	}
	media, err := inspectMedia(context.Background(), data, false)
	if err != nil {
		return nil, err
	}
	var out []byte
	if mode == "lasso" {
		out, err = studioLasso(points, media.Poster)
	} else {
		out, err = studioDepthWorker(mode, points, media.Poster)
	}
	if err != nil {
		return nil, err
	}
	var back studioImported
	if mode == "parallax" {
		if len(out) < 5 {
			return nil, errors.New("depth worker did not return both planes")
		}
		n := int(binary.BigEndian.Uint32(out))
		if n < 1 || n > len(out)-5 {
			return nil, errors.New("invalid background size")
		}
		back, err = studioImportBytes(dir, out[4:4+n])
		if err != nil {
			return nil, err
		}
		out = out[4+n:]
	}
	got, err := studioImportBytes(dir, out)
	if err != nil {
		return nil, err
	}
	made, err := studioNewID()
	if err != nil {
		return nil, err
	}
	next := "l" + made[:4]
	var additions []any
	pictures := map[string]studioAsset{got.Asset: got.studioAsset}
	_, err = studioEditProject(id, patch, func(doc map[string]any, _ string) error {
		layers, _ := doc["layers"].([]any)
		i := studioIndex(layers, layer)
		if i < 0 || studioIndex(layers, next) >= 0 {
			return errors.New("the picture changed, try again")
		}
		src := layers[i].(map[string]any)
		if src["src"] != old.Src || src["plane"] != old.Plane || src["locked"] == true {
			return errors.New("the picture changed during depth extraction")
		}
		top := maps.Clone(src)
		top["id"], top["src"], top["name"], top["visible"] = next, got.Asset, "Subject", true
		if mode == "map" {
			top["name"] = "Depth map"
		}
		src["visible"] = false
		additions = []any{top}
		if mode == "parallax" {
			pictures[back.Asset] = back.studioAsset
			far := maps.Clone(src)
			far["id"], far["src"], far["name"], far["visible"] = "l"+made[4:8], back.Asset, "Backdrop", true
			if studioIndex(layers, far["id"].(string)) >= 0 {
				return errors.New("layer id collision, try again")
			}
			far["plane"], top["plane"] = "art0", "art3"
			// Keep the two different overscan factors registered at neutral tilt.
			parts := p.Planes.art()
			base := 1.
			aspect := 1.
			if old.Plane == "background" {
				far["plane"] = "background"
				aspect = (630. / 880) / (560. / 390)
			} else {
				base = 1.025 + parts[int(old.Plane[3]-'0')].Depth*.12
			}
			for _, piece := range []map[string]any{far, top} {
				plane := piece["plane"].(string)
				if plane == "background" {
					continue
				}
				factor := base / (1.025 + parts[int(plane[3]-'0')].Depth*.12)
				for k, f := range map[string]float64{"x": aspect * factor, "w": aspect * factor, "y": factor, "h": factor} {
					origin := 0.
					if k == "x" || k == "y" {
						origin = .5
					}
					piece[k] = math.Round((origin+(src[k].(float64)-origin)*f)*1e6) / 1e6
				}
			}
			additions = []any{far, top}
		}
		studioKeep(doc, pictures)
		doc["layers"] = slices.Insert(layers, i+1, additions...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if patch {
		return map[string]any{"layers": additions, "hide": layer, "assets": pictures}, nil
	}
	return map[string]string{"layer": next, "asset": got.Asset, "original": layer}, nil
}

// studioLasso traces one even-odd selection on the canonical still. Four
// vertical samples and analytic horizontal coverage keep fine strokes smooth.
func studioLasso(points []string, poster []byte) ([]byte, error) {
	if len(points) < 3 || len(points) > 512 {
		return nil, errors.New("mark at least three points around the outline")
	}
	raw, err := decodePictureLocal(poster)
	if err != nil {
		return nil, err
	}
	img := studioNRGBA(raw)
	w, h := img.Rect.Dx(), img.Rect.Dy()
	type point struct{ x, y float64 }
	var outline []point
	for _, s := range points {
		mark := strings.Split(s, ",")
		x, _ := strconv.ParseFloat(mark[0], 64)
		y, _ := strconv.ParseFloat(mark[1], 64)
		outline = append(outline, point{x * float64(w), y * float64(h)})
	}
	coverage := make([]float64, w)
	spans := make([]float64, 0, len(outline))
	for row := range h {
		clear(coverage)
		for sample := range 4 {
			y := float64(row) + (float64(sample)+.5)/4
			spans = spans[:0]
			a := outline[len(outline)-1]
			for _, b := range outline {
				if (a.y <= y) != (b.y <= y) {
					spans = append(spans, a.x+(y-a.y)*(b.x-a.x)/(b.y-a.y))
				}
				a = b
			}
			slices.Sort(spans)
			for i := 1; i < len(spans); i += 2 {
				lo, hi := spans[i-1], spans[i]
				for col := max(0, int(lo)); col < min(w, int(math.Ceil(hi))); col++ {
					coverage[col] += (min(hi, float64(col+1)) - max(lo, float64(col))) * .25
				}
			}
		}
		for col, f := range coverage {
			off := img.PixOffset(col, row)
			img.Pix[off+3] = uint8(math.Round(float64(img.Pix[off+3]) * min(f, 1)))
			if img.Pix[off+3] == 0 {
				clear(img.Pix[off : off+3])
			}
		}
	}
	return studioPNG(img, png.BestSpeed)
}
