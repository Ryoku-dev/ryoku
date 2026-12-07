package tools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"ryoku/oni/internal/paths"
)

// Pictures of the screen are taken with grim and kept in a private runtime
// directory, the eight newest only. A window picture is cut from the screen
// by the window's place from the window-manager seam, and bounded the way
// Orca bounds its captures (runtime.py bounded_screenshot_payload,
// github.com/stablyai/orca, MIT): at most 1280 pixels on the long edge and
// 900 kB, scaled down in steps of 0.85 to no less than a quarter. Numbered
// marks drawn from the accessibility frames are Oni's own.
const (
	captureReadLimit  = 64 << 20
	captureFileLimit  = 8
	captureMaxEdge    = 1280
	captureMaxBytes   = 900_000
	captureMinScale   = 0.25
	captureScaleStep  = 0.85
	captureMarksLimit = 300
	captureTimeout    = 12 * time.Second
)

var desktopVisualCaptures struct {
	sync.Mutex
	dir   string
	paths []string
}

// CleanupCaptures removes the private screenshot directory. It must run after
// request dispatch has stopped and waits for any in-flight capture first.
func CleanupCaptures() error {
	desktopVisualCaptures.Lock()
	defer desktopVisualCaptures.Unlock()
	if desktopVisualCaptures.dir == "" {
		return nil
	}
	if err := os.RemoveAll(desktopVisualCaptures.dir); err != nil {
		return err
	}
	desktopVisualCaptures.dir = ""
	desktopVisualCaptures.paths = nil
	return nil
}

// captureDir prepares the runtime captures directory on first use. Whatever
// an earlier daemon left there after a crash is screen contents nobody can
// account for, so it is removed rather than kept.
func captureDir() (string, error) {
	if desktopVisualCaptures.dir != "" {
		return desktopVisualCaptures.dir, nil
	}
	dir, err := paths.Captures()
	if err != nil {
		return "", err
	}
	if err := os.RemoveAll(dir); err != nil {
		return "", fmt.Errorf("clear private screenshot directory: %w", err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return "", fmt.Errorf("create private screenshot directory: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return "", fmt.Errorf("create private screenshot directory: %w", err)
	}
	desktopVisualCaptures.dir = dir
	return dir, nil
}

// desktopVisualBuffer keeps at most limit bytes and says when more came.
type desktopVisualBuffer struct {
	buf      bytes.Buffer
	limit    int
	exceeded bool
}

func (b *desktopVisualBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.buf.Len() {
		b.exceeded = true
		return 0, errors.New("output exceeds limit")
	}
	return b.buf.Write(p)
}

// captureRegion is a box in global logical pixels; nil means every output.
type captureRegion struct {
	X, Y, Width, Height int
}

// grabScreen runs grim and decodes what it took. A region is taken at one
// pixel per logical pixel, so the picture and window coordinates agree.
func grabScreen(ctx context.Context, region *captureRegion) (image.Image, error) {
	ctx, cancel := context.WithTimeout(ctx, captureTimeout)
	defer cancel()
	args := []string{"-t", "png"}
	if region != nil {
		args = append(args, "-s", "1", "-g", fmt.Sprintf("%d,%d %dx%d", region.X, region.Y, region.Width, region.Height))
	}
	cmd := exec.CommandContext(ctx, "grim", append(args, "-")...)
	cmd.Env = childEnv()
	out := &desktopVisualBuffer{limit: captureReadLimit}
	var stderr limitedToolOutput
	cmd.Stdout, cmd.Stderr = out, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil || out.exceeded {
		fmt.Fprintf(diagnostics, "onid: tool desktop screenshot: %s (%v)\n", strings.TrimSpace(stderr.buf.String()), err)
		return nil, failDesktop(desktopScreenshotFailed)
	}
	img, err := png.Decode(bytes.NewReader(out.buf.Bytes()))
	if err != nil {
		fmt.Fprintf(diagnostics, "onid: tool desktop screenshot: %v\n", err)
		return nil, failDesktop(desktopScreenshotFailed)
	}
	return img, nil
}

// boundedPNG scales img down until it fits the edge and byte bounds and
// returns the encoded picture with the scale it was taken at.
func boundedPNG(img image.Image) ([]byte, int, int, float64, error) {
	b := img.Bounds()
	scale := 1.0
	if edge := max(b.Dx(), b.Dy()); edge > captureMaxEdge {
		scale = float64(captureMaxEdge) / float64(edge)
	}
	for {
		scaled := img
		if scale < 1 {
			scaled = scaleImage(img, scale)
		}
		var buf bytes.Buffer
		if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, scaled); err != nil {
			return nil, 0, 0, 0, err
		}
		if buf.Len() <= captureMaxBytes {
			sb := scaled.Bounds()
			return buf.Bytes(), sb.Dx(), sb.Dy(), scale, nil
		}
		if scale*captureScaleStep < captureMinScale {
			return nil, 0, 0, 0, failDesktop(desktopScreenshotFailed)
		}
		scale *= captureScaleStep
	}
}

// scaleImage shrinks img by scale, averaging the source pixels that fall in
// each target pixel.
func scaleImage(img image.Image, scale float64) *image.RGBA {
	b := img.Bounds()
	w := max(1, int(math.Round(float64(b.Dx())*scale)))
	h := max(1, int(math.Round(float64(b.Dy())*scale)))
	src := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(src, src.Bounds(), img, b.Min, draw.Src)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		y0 := y * b.Dy() / h
		y1 := max(y0+1, (y+1)*b.Dy()/h)
		for x := range w {
			x0 := x * b.Dx() / w
			x1 := max(x0+1, (x+1)*b.Dx()/w)
			var r, g, bl, a, n uint32
			for sy := y0; sy < y1; sy++ {
				row := src.Pix[sy*src.Stride:]
				for sx := x0; sx < x1; sx++ {
					p := row[sx*4 : sx*4+4]
					r += uint32(p[0])
					g += uint32(p[1])
					bl += uint32(p[2])
					a += uint32(p[3])
					n++
				}
			}
			o := dst.Pix[y*dst.Stride+x*4:]
			o[0], o[1], o[2], o[3] = uint8(r/n), uint8(g/n), uint8(bl/n), uint8(a/n)
		}
	}
	return dst
}

// mark is one numbered box: an element's frame in picture pixels.
type mark struct {
	Index int
	Rect  image.Rectangle
}

var (
	markLine  = color.RGBA{R: 0xff, G: 0x3b, B: 0x1f, A: 0xff}
	markPlate = color.RGBA{R: 0xff, G: 0x3b, B: 0x1f, A: 0xff}
	markInk   = color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
)

// digitGlyphs are 3x5 bitmaps of 0-9, one row per three bits.
var digitGlyphs = [10][5]uint8{
	{7, 5, 5, 5, 7}, {2, 6, 2, 2, 7}, {7, 1, 7, 4, 7}, {7, 1, 7, 1, 7}, {5, 5, 7, 1, 1},
	{7, 4, 7, 1, 7}, {7, 4, 7, 5, 7}, {7, 1, 2, 2, 2}, {7, 5, 7, 5, 7}, {7, 5, 7, 1, 7},
}

// drawMarks outlines each mark and writes its index on a plate at its top
// left corner, inside the picture.
func drawMarks(img image.Image, marks []mark) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
	const px = 2 // glyph pixel size
	for _, m := range marks {
		r := m.Rect.Intersect(out.Bounds())
		if r.Empty() {
			continue
		}
		outline(out, r, markLine)
		label := strconv.Itoa(m.Index)
		w := len(label)*4*px + px
		h := 5*px + 2*px
		plate := image.Rect(r.Min.X, r.Min.Y, r.Min.X+w, r.Min.Y+h)
		if plate.Max.X > out.Bounds().Max.X {
			plate = plate.Add(image.Pt(out.Bounds().Max.X-plate.Max.X, 0))
		}
		if plate.Max.Y > out.Bounds().Max.Y {
			plate = plate.Add(image.Pt(0, out.Bounds().Max.Y-plate.Max.Y))
		}
		draw.Draw(out, plate, &image.Uniform{markPlate}, image.Point{}, draw.Src)
		for i, ch := range label {
			glyph := digitGlyphs[ch-'0']
			x0 := plate.Min.X + px + i*4*px
			y0 := plate.Min.Y + px
			for row := range 5 {
				for col := range 3 {
					if glyph[row]&(4>>col) != 0 {
						draw.Draw(out, image.Rect(x0+col*px, y0+row*px, x0+(col+1)*px, y0+(row+1)*px), &image.Uniform{markInk}, image.Point{}, draw.Src)
					}
				}
			}
		}
	}
	return out
}

func outline(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	for x := r.Min.X; x < r.Max.X; x++ {
		img.SetRGBA(x, r.Min.Y, c)
		img.SetRGBA(x, r.Max.Y-1, c)
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		img.SetRGBA(r.Min.X, y, c)
		img.SetRGBA(r.Max.X-1, y, c)
	}
}

// marksFor numbers the elements a reader can act on: those with an action,
// that take text or a value, or that are focused; the frames are window
// pixels and come out as picture pixels at scale.
func marksFor(snap *snapshot, scale float64) []mark {
	var marks []mark
	for _, e := range snap.Elements {
		if e.Frame == nil || e.Frame.Width < 2 || e.Frame.Height < 2 || e.Depth == 0 {
			continue
		}
		if len(e.Actions) == 0 && !containsAny(e.States, "editable", "focused", "selected", "checked") {
			continue
		}
		r := image.Rect(int(math.Floor(e.Frame.X*scale)), int(math.Floor(e.Frame.Y*scale)),
			int(math.Ceil((e.Frame.X+e.Frame.Width)*scale)), int(math.Ceil((e.Frame.Y+e.Frame.Height)*scale)))
		marks = append(marks, mark{Index: e.Index, Rect: r})
		if len(marks) == captureMarksLimit {
			break
		}
	}
	return marks
}

func containsAny(list []string, words ...string) bool {
	for _, item := range list {
		for _, w := range words {
			if item == w {
				return true
			}
		}
	}
	return false
}

// savePicture writes a capture into the private directory and retires the
// oldest beyond the eight kept. The caller holds desktopVisualCaptures.
func savePicture(data []byte) (string, error) {
	dir, err := captureDir()
	if err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "capture-*.png")
	if err != nil {
		return "", fmt.Errorf("create private screenshot: %w", err)
	}
	path := f.Name()
	if _, err = f.Write(data); err != nil {
		f.Close()
		os.Remove(path)
		return "", fmt.Errorf("write screenshot: %w", err)
	}
	if err = f.Close(); err != nil {
		os.Remove(path)
		return "", fmt.Errorf("close screenshot: %w", err)
	}
	desktopVisualCaptures.paths = append(desktopVisualCaptures.paths, path)
	if len(desktopVisualCaptures.paths) > captureFileLimit {
		old := desktopVisualCaptures.paths[0]
		if err := os.Remove(old); err != nil && !os.IsNotExist(err) {
			os.Remove(path)
			desktopVisualCaptures.paths = desktopVisualCaptures.paths[:len(desktopVisualCaptures.paths)-1]
			return "", fmt.Errorf("remove old screenshot: %w", err)
		}
		desktopVisualCaptures.paths = desktopVisualCaptures.paths[1:]
	}
	return path, nil
}

// pictureView is a capture as the caller reads it. Scale is picture pixels
// per window pixel: a point in the picture divided by it is a window-local
// point that click --x --y takes.
type pictureView struct {
	MediaType string            `json:"media_type"`
	Path      string            `json:"path"`
	Width     int               `json:"width"`
	Height    int               `json:"height"`
	Scale     float64           `json:"scale"`
	Scope     string            `json:"scope"`
	Marks     int               `json:"marks,omitempty"`
	State     *desktopStateView `json:"state,omitempty"`
	Notice    string            `json:"notice"`
}

const pictureNotice = "This image contains screen contents and may be sent to the harness model. The harness must be able to read this host path; a sandbox may not have access. Only the eight newest captures are kept and they are removed on graceful daemon shutdown."

// capture takes, bounds, marks and saves one picture.
func capture(ctx context.Context, region *captureRegion, snap *snapshot) (pictureView, error) {
	desktopVisualCaptures.Lock()
	defer desktopVisualCaptures.Unlock()
	img, err := grabScreen(ctx, region)
	if err != nil {
		return pictureView{}, err
	}
	b := img.Bounds()
	var marks []mark
	if snap != nil {
		// Marks are drawn at full size, so the numbers stay as legible as the
		// picture once it is scaled.
		marks = marksFor(snap, 1)
		img = drawMarks(img, marks)
	}
	data, w, h, scale, err := boundedPNG(img)
	if err != nil {
		return pictureView{}, err
	}
	if region != nil && b.Dx() > 0 {
		// grim took one pixel per logical pixel; any difference is its own
		// rounding, which the scale carries.
		scale *= float64(b.Dx()) / float64(region.Width)
	}
	path, err := savePicture(data)
	if err != nil {
		return pictureView{}, err
	}
	scope := "entire visible desktop"
	if region != nil {
		scope = "window"
	}
	return pictureView{MediaType: "image/png", Path: path, Width: w, Height: h, Scale: math.Round(scale*1000) / 1000, Scope: scope, Marks: len(marks), Notice: pictureNotice}, nil
}
