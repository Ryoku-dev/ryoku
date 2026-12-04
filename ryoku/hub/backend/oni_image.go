package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/png"
	"io"
	"math"
	"strings"
)

const oniImageByteLimit = 2 * 1024 * 1024

func oniPrepareImage(input *oniImage) (*oniImage, error) {
	invalid := errors.New("Select a valid image")
	if input == nil || input.MIME != "image/png" || len(input.Data) > ((oniImageByteLimit+2)/3)*4 {
		return nil, invalid
	}
	decoded := base64.NewDecoder(base64.StdEncoding, strings.NewReader(input.Data))
	original, err := io.ReadAll(io.LimitReader(decoded, oniImageByteLimit+1))
	if err != nil || len(original) > oniImageByteLimit {
		return nil, invalid
	}
	defer clear(original)
	config, err := png.DecodeConfig(bytes.NewReader(original))
	if err != nil || config.Width < 1 || config.Height < 1 || config.Width > 4096 || config.Height > 4096 || config.Width*config.Height > 12_000_000 {
		return nil, invalid
	}
	source, err := png.Decode(bytes.NewReader(original))
	if err != nil {
		return nil, invalid
	}
	scale := math.Min(math.Min(1568/float64(config.Width), 1568/float64(config.Height)), math.Max(1, math.Max(280/float64(config.Width), 280/float64(config.Height))))
	width, height := max(1, int(math.Round(float64(config.Width)*scale))), max(1, int(math.Round(float64(config.Height)*scale)))
	canvas := image.NewRGBA(image.Rect(0, 0, max(280, width), max(280, height)))
	xoff, yoff := (canvas.Bounds().Dx()-width)/2, (canvas.Bounds().Dy()-height)/2
	for y := range height {
		for x := range width {
			canvas.Set(x+xoff, y+yoff, source.At(x*config.Width/width, y*config.Height/height))
		}
	}
	var out bytes.Buffer
	if png.Encode(&out, canvas) != nil || out.Len() > oniImageByteLimit {
		return nil, invalid
	}
	return &oniImage{MIME: "image/png", Data: base64.StdEncoding.EncodeToString(out.Bytes())}, nil
}
