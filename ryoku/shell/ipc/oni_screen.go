package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"io"
	"math"
	"os/exec"
	"time"

	wm "ryoku-wm"
)

const oniScreenCaptureLimit = 32 << 20
const oniScreenImageLimit = 2 << 20

// oniScreenImage converts a screenshot to the bounded image accepted by Oni.
func oniScreenImage(raw []byte) (string, error) {
	invalid := errors.New("Could not prepare the screen image")
	if len(raw) == 0 || len(raw) > oniScreenCaptureLimit {
		return "", invalid
	}
	config, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || config.Width < 1 || config.Height < 1 || config.Width > 8192 || config.Height > 8192 || int64(config.Width)*int64(config.Height) > 32_000_000 {
		return "", invalid
	}
	source, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", invalid
	}
	for _, maxSide := range []float64{1280, 960, 700} {
		scale := math.Min(1, math.Min(maxSide/float64(config.Width), maxSide/float64(config.Height)))
		width, height := max(1, int(math.Round(float64(config.Width)*scale))), max(1, int(math.Round(float64(config.Height)*scale)))
		var prepared image.Image = source
		if width != config.Width || height != config.Height || width < 280 || height < 280 {
			canvas := image.NewRGBA(image.Rect(0, 0, max(280, width), max(280, height)))
			if width < 280 || height < 280 {
				draw.Draw(canvas, canvas.Bounds(), image.White, image.Point{}, draw.Src)
			}
			xoff, yoff := (canvas.Bounds().Dx()-width)/2, (canvas.Bounds().Dy()-height)/2
			for y := 0; y < height; y++ {
				for x := 0; x < width; x++ {
					canvas.Set(x+xoff, y+yoff, source.At(x*config.Width/width, y*config.Height/height))
				}
			}
			prepared = canvas
		}
		var out bytes.Buffer
		if png.Encode(&out, prepared) != nil {
			return "", invalid
		}
		if out.Len() <= oniScreenImageLimit {
			return base64.StdEncoding.EncodeToString(out.Bytes()), nil
		}
	}
	return "", invalid
}

func oniCaptureScreen(output string) (string, error) {
	unavailable := errors.New("Could not capture the screen")
	if isLocked() {
		return "", unavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	client := wm.Open()
	defer client.Close()
	state, err := client.StateContext(ctx)
	if err != nil {
		return "", unavailable
	}
	found := false
	for _, display := range state.Outputs {
		if display.Name == output {
			found = true
			break
		}
	}
	if !found {
		return "", unavailable
	}
	cmd := exec.CommandContext(ctx, "grim", "-o", output, "-")
	pipe, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return "", unavailable
	}
	raw, readErr := io.ReadAll(io.LimitReader(pipe, oniScreenCaptureLimit+1))
	if len(raw) > oniScreenCaptureLimit {
		_ = cmd.Process.Kill()
	}
	waitErr := cmd.Wait()
	if readErr != nil || waitErr != nil || len(raw) > oniScreenCaptureLimit || isLocked() {
		return "", unavailable
	}
	defer clear(raw)
	return oniScreenImage(raw)
}
