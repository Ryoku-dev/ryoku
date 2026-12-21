package main

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"os"
	"path/filepath"
)

// Local Aseprite imports only. The project gets a regular PNG or lossless
// animated WebP, never the source file, scripts, linked resources or metadata.
// Layout: https://github.com/aseprite/aseprite/blob/main/docs/ase-file-specs.md
var errAseFile = errors.New("invalid or truncated Aseprite file")

type aseLayer struct {
	visible bool
	opacity byte
}

type aseCel struct {
	img     *image.NRGBA
	pos     image.Point
	opacity byte
}

func aseWord(p []byte) int { return int(binary.LittleEndian.Uint16(p)) }

func aseCelImage(p []byte, history [][]aseCel, budget *int) (*image.NRGBA, error) {
	switch kind := aseWord(p[7:]); kind {
	case 1: // Link to the same layer of an earlier frame.
		frame, layer := aseWord(p[16:]), aseWord(p)
		if len(p) != 18 || frame >= len(history) || history[frame][layer].img == nil {
			return nil, errAseFile
		}
		return history[frame][layer].img, nil
	case 0, 2:
		if len(p) < 20 {
			return nil, errAseFile
		}
		w, h := aseWord(p[16:]), aseWord(p[18:])
		if w == 0 || h == 0 || w > studioAssetSide || h > studioAssetSide || w*h > *budget {
			return nil, errors.New("Aseprite cel size or layer budget exceeded")
		}
		*budget -= w * h
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		if kind == 0 {
			if len(p[20:]) != len(img.Pix) {
				return nil, errAseFile
			}
			copy(img.Pix, p[20:])
			return img, nil
		}
		// Read only the declared pixels, require the checksum and reject extra data.
		r := bytes.NewReader(p[20:])
		z, err := zlib.NewReader(r)
		if err != nil {
			return nil, errAseFile
		}
		defer z.Close()
		if _, err = io.ReadFull(z, img.Pix); err != nil {
			return nil, errAseFile
		}
		var tail [1]byte
		if n, err := z.Read(tail[:]); n != 0 || err != io.EOF || r.Len() != 0 {
			return nil, errAseFile
		}
		return img, nil
	default:
		return nil, errors.New("flatten tilemaps before importing Aseprite art")
	}
}

// Check lengths on both sides of the worker boundary before allocating frames.
func aseSizeOK(w, h, n int) bool {
	return w > 0 && h > 0 && w <= studioAssetSide && h <= studioAssetSide && n > 0 && n <= mediaFrameLimit && w*h*n*4 <= mediaOutputLimit
}

func aseTimingOK(ms []int) bool {
	total := 0
	for _, d := range ms {
		if d < 10 || d > 10000 {
			return false
		}
		total += d
	}
	return total <= wornMovingSeconds*1000
}

// Runs inside the media worker. Bound retained cels separately from flattened
// frames, including hidden layers. Unknown metadata never leaves the sandbox.
func inspectAseprite(raw []byte) (inspectedMedia, error) {
	var out inspectedMedia
	if len(raw) < 128 || int(binary.LittleEndian.Uint32(raw)) != len(raw) || aseWord(raw[4:]) != 0xa5e0 {
		return out, errAseFile
	}
	if aseWord(raw[12:]) != 32 {
		return out, errors.New("convert the Aseprite sprite to RGB color mode before import")
	}
	n, w, h := aseWord(raw[6:]), aseWord(raw[8:]), aseWord(raw[10:])
	if !aseSizeOK(w, h, n) {
		return out, fmt.Errorf("use up to %d frames, %d pixels per side and %d flattened pixels", mediaFrameLimit, studioAssetSide, mediaOutputLimit/4)
	}
	opacityFlag := raw[14]&1 != 0
	speed := aseWord(raw[18:])
	out = inspectedMedia{Extension: "aseprite", Width: w, Height: h, Frames: n, Durations: make([]int, n), Data: make([]byte, w*h*4*n)}
	var layers []aseLayer
	var history [][]aseCel
	budget := mediaOutputLimit / 2 // 16 Mi pixels of uniquely decoded cels
	raw = raw[128:]
	for i := range n {
		if len(raw) < 16 || aseWord(raw[4:]) != 0xf1fa {
			return out, errAseFile
		}
		size := int(binary.LittleEndian.Uint32(raw))
		if size < 16 || size > len(raw) {
			return out, errAseFile
		}
		count := int(binary.LittleEndian.Uint32(raw[12:]))
		if count == 0 {
			count = aseWord(raw[6:])
		}
		ms := aseWord(raw[8:])
		if ms == 0 {
			ms = speed
		}
		if n == 1 {
			ms = 100
		}
		out.Durations[i] = ms
		frame := raw[16:size]
		raw = raw[size:]
		cels := make([]aseCel, len(layers))
		for range count {
			if len(frame) < 6 {
				return out, errAseFile
			}
			s := int(binary.LittleEndian.Uint32(frame))
			if s < 6 || s > len(frame) {
				return out, errAseFile
			}
			p := frame[6:s]
			switch aseWord(frame[4:]) {
			case 0x2004:
				if i != 0 || len(p) < 18 || aseWord(p[16:]) > len(p)-18 {
					return out, errAseFile
				}
				if len(layers) >= 64 || aseWord(p[2:]) != 0 || aseWord(p[4:]) != 0 || aseWord(p[10:]) != 0 || aseWord(p)&64 != 0 {
					return out, errors.New("use up to 64 ungrouped normal Aseprite layers without reference layers or special blends")
				}
				l := aseLayer{visible: p[0]&1 != 0, opacity: 255}
				if opacityFlag {
					l.opacity = p[12]
				}
				layers = append(layers, l)
				cels = append(cels, aseCel{})
			case 0x2005:
				if len(p) < 18 || aseWord(p) >= len(cels) || cels[aseWord(p)].img != nil {
					return out, errAseFile
				}
				if aseWord(p[9:]) != 0 {
					return out, errors.New("flatten Aseprite layers with custom cel Z-index before import")
				}
				img, err := aseCelImage(p, history, &budget)
				if err != nil {
					return out, err
				}
				cels[aseWord(p)] = aseCel{img: img, pos: image.Pt(int(int16(aseWord(p[2:]))), int(int16(aseWord(p[4:])))), opacity: p[6]}
			}
			frame = frame[s:]
		}
		if len(frame) != 0 || len(layers) == 0 {
			return out, errAseFile
		}
		history = append(history, cels)
		dst := aseFrame(out, i)
		for j, c := range cels {
			l := layers[j]
			if c.img == nil || !l.visible {
				continue
			}
			mask := image.NewUniform(color.Alpha{A: byte((int(l.opacity)*int(c.opacity) + 127) / 255)})
			draw.DrawMask(dst, c.img.Bounds().Add(c.pos), c.img, image.Point{}, mask, image.Point{}, draw.Over)
		}
	}
	if len(raw) != 0 {
		return out, errAseFile
	}
	if !aseTimingOK(out.Durations) {
		return out, fmt.Errorf("use frame times of 10–10000 ms and at most %d seconds of animation", wornMovingSeconds)
	}
	return out, nil
}

func aseFrame(m inspectedMedia, i int) *image.NRGBA {
	length := m.Width * m.Height * 4
	return &image.NRGBA{Pix: m.Data[i*length : (i+1)*length], Stride: m.Width * 4, Rect: image.Rect(0, 0, m.Width, m.Height)}
}

func studioImportAse(dir, path string) (studioImported, error) {
	var out studioImported
	raw, err := readBoundedFile(path, maxPictureBytes)
	if err != nil {
		return out, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), mediaDeadline)
	defer cancel()
	m, err := sandboxMedia(ctx, raw, nil, "aseprite")
	if err != nil {
		return out, err
	}
	if m.Extension != "aseprite" || !aseSizeOK(m.Width, m.Height, m.Frames) || len(m.Data) != m.Width*m.Height*m.Frames*4 || len(m.Durations) != m.Frames || !aseTimingOK(m.Durations) {
		return out, errAseFile
	}
	if m.Frames == 1 {
		data, err := studioPNG(aseFrame(m, 0), png.BestCompression)
		if err != nil {
			return out, err
		}
		out.studioAsset = studioAsset{Width: m.Width, Height: m.Height, Frames: 1, Durations: []int{0}}
		out.Asset, err = studioKeepAsset(dir, data, "png")
		return out, err
	}
	scratch, err := os.MkdirTemp("", "ryoku-aseprite-")
	if err != nil {
		return out, err
	}
	defer os.RemoveAll(scratch)
	files := make([]string, m.Frames)
	for i := range files {
		files[i] = filepath.Join(scratch, fmt.Sprintf("%04d.png", i))
		if err := studioWritePNG(files[i], aseFrame(m, i), png.BestSpeed); err != nil {
			return out, err
		}
	}
	data, err := studioAnimatedWebP(ctx, files, m.Durations, filepath.Join(scratch, "out.webp"), maxPictureBytes, false)
	if err != nil {
		return out, err
	}
	if out.studioAsset, err = studioWebPAsset(data); err != nil {
		return out, err
	}
	out.Asset, err = studioKeepAsset(dir, data, "webp")
	return out, err
}
