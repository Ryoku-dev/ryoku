package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
)

// A picture a person picks from their own disk may be larger than a card takes: it is scaled
// down in the media sandbox instead of refused. What comes out is treated like any other
// picture, so every later check still runs on it. Cards and designs other people made never
// come this way.
const (
	maxOwnPictureBytes     = mediaOutputLimit
	maxOwnPictureDimension = 16384
	maxOwnPicturePixels    = 100_000_000
	// what a published card takes
	shrunkPictureBytes = 8 << 20
	shrinkMode         = "shrink"
	shrinkUnneeded     = "fits"
)

var shrinkSides = []int{2560, 1600}

func validOwnPictureSize(w, h int) bool {
	return w > 0 && h > 0 && w <= maxOwnPictureDimension && h <= maxOwnPictureDimension && int64(w)*int64(h) <= maxOwnPicturePixels
}

// readOwnPicture reads the picture at path, smaller when it is over a card's limits
func readOwnPicture(path string) ([]byte, error) {
	// a link in the person's own folder stands for the picture it leads to
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	raw, err := readChosenFile(path, maxOwnPictureBytes, "a picture")
	if err != nil {
		return nil, err
	}
	kind, err := sniffPicture(raw)
	if errors.Is(err, errPictureTooLarge) && len(raw) > 20 && string(raw[12:16]) == "VP8X" && raw[20]&0x02 == 0 {
		return shrinkPicture(raw)
	}
	if err != nil {
		return nil, err
	}
	if kind.moving || kind.ext == "gif" {
		if len(raw) > maxPictureBytes {
			return nil, fmt.Errorf("this file is %s; a moving picture can be up to %s", sizeText(int64(len(raw))), sizeText(maxMovingBytes))
		}
		return raw, nil
	}
	if len(raw) <= maxPictureBytes && stillFits(raw, kind) {
		return raw, nil
	}
	return shrinkPicture(raw)
}

// stillFits reads a still picture's size from its header
func stillFits(raw []byte, kind pictureKind) bool {
	switch kind.ext {
	case "png", "jpg":
		cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
		return err != nil || validPictureSize(cfg.Width, cfg.Height)
	case "webp":
		// a WebP canvas is held to less than other pictures
		w, h := webpCanvas(raw)
		return w <= 2048 && h <= 2048
	}
	// no header Go reads: the sandbox measures it, and hands back one that fits as it was
	return false
}

func webpCanvas(raw []byte) (int, int) {
	chunks, err := webpChunks(raw[12:])
	if err != nil || len(chunks) == 0 {
		return 0, 0
	}
	if c := chunks[0]; c.kind == "VP8X" && len(c.body) == 10 {
		return webp24(c.body[4:7]) + 1, webp24(c.body[7:10]) + 1
	}
	w, h, _ := webpImageSize(chunks[0])
	return w, h
}

func shrinkPicture(raw []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), mediaDeadline)
	defer cancel()
	out, err := sandboxMedia(ctx, raw, []string{"ffmpeg", "ffprobe"}, shrinkMode)
	if err != nil {
		return nil, err
	}
	if out.Extension == shrinkUnneeded && len(raw) <= maxPictureBytes {
		return raw, nil
	}
	if len(out.Data) == 0 || len(out.Data) > shrunkPictureBytes {
		return nil, errPictureTooLarge
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(out.Data))
	if err != nil || (format != "png" && format != "jpeg") || cfg.Width > shrinkSides[0] || cfg.Height > shrinkSides[0] {
		return nil, fmt.Errorf("this picture could not be made smaller")
	}
	return out.Data, nil
}

// shrinkStill runs only inside the media worker
func shrinkStill(raw []byte) (inspectedMedia, error) {
	var out inspectedMedia
	if err := os.WriteFile("/tmp/input", raw, 0600); err != nil {
		return out, err
	}
	if err := probeStill("/tmp/input", validOwnPictureSize); err != nil {
		return out, err
	}
	kind, err := sniffPicture(raw)
	if err == nil && (kind.ext == "bmp" || kind.ext == "avif") && len(raw) <= maxPictureBytes && probeStill("/tmp/input", validPictureSize) == nil {
		out.Extension = shrinkUnneeded
		return out, nil
	}
	for _, side := range shrinkSides {
		scale := fmt.Sprintf("scale=w='min(%[1]d,iw)':h='min(%[1]d,ih)':force_original_aspect_ratio=decrease:flags=area,format=rgba", side)
		if err := workerTool("ffmpeg", "-nostdin", "-v", "error", "-y", "-threads", "1", "-filter_threads", "1", "-protocol_whitelist", "file", "-i", "/tmp/input", "-map", "0:v:0", "-frames:v", "1", "-an", "-sn", "-dn", "-map_metadata", "-1", "-vf", scale, "-f", "image2", "-c:v", "png", "-threads", "1", "/tmp/small.png"); err != nil {
			return out, err
		}
		file, err := readBoundedFile("/tmp/small.png", mediaOutputLimit)
		if err != nil {
			return out, err
		}
		img, _, err := image.Decode(bytes.NewReader(file))
		if err != nil {
			return out, err
		}
		if o, ok := img.(interface{ Opaque() bool }); ok && o.Opaque() {
			var b mediaBuffer
			err = jpeg.Encode(&b, img, &jpeg.Options{Quality: 92})
			out.Data = b.Bytes()
		} else {
			out.Data, err = pngBytes(img)
		}
		if err != nil {
			return out, err
		}
		if len(out.Data) <= shrunkPictureBytes {
			return out, nil
		}
	}
	return out, errPictureTooLarge
}
