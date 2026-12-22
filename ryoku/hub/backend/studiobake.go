package main

// A bake turns the planes the studio rendered into an ordinary design pack: each plane a still
// PNG or a lossless animated WebP at the plane's baked size, the badge emblem, the glow mask the
// atmosphere effects read, and design.json. The pack goes through the same design checks and
// stored-size estimate as a submission, so what bakes can be worn and submitted.
//
// Stills bake at twice the card's scale and moving planes at the card's own: the decoded-pixel
// budget counts every frame, and the card cover-fits design images, so a moving plane only
// looks softer.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

var studioPlaneSizes = map[string][2]int{
	"background": {1260, 1760},
	"frame":      {1260, 1760},
	"emblem":     {512, 512},
	"art0":       {1120, 780},
	"art1":       {1120, 780},
	"art2":       {1120, 780},
	"art3":       {1120, 780},
}

// the smallest sizes the design checks accept for a frame and an emblem
var studioMovingSizes = map[string][2]int{
	"background": {630, 880},
	"frame":      {630, 880},
	"emblem":     {256, 256},
	"art0":       {560, 390},
	"art1":       {560, 390},
	"art2":       {560, 390},
	"art3":       {560, 390},
}

func studioPlaneSize(plane string, frames int) [2]int {
	if frames > 1 {
		return studioMovingSizes[plane]
	}
	return studioPlaneSizes[plane]
}

var studioArtPlanes = []string{"art0", "art1", "art2", "art3"}

// the effects DesignEffects draws through the glow mask
var studioGlowEffects = map[string]bool{"hexgrid": true, "circuit": true, "scan": true, "embers": true, "aurora": true}

const (
	studioGlowWidth  = 560
	studioGlowHeight = 390
	studioFrameBytes = 32 << 20
)

type studioBakePlane struct {
	Bytes  int64 `json:"bytes"`
	Frames int   `json:"frames"`
}
type studioBakeResult struct {
	OK       bool                       `json:"ok"`
	Pack     string                     `json:"pack,omitzero"`
	Bytes    int64                      `json:"bytes,omitzero"`
	Stored   int64                      `json:"stored,omitzero"`
	Limit    int64                      `json:"limit,omitzero"`
	Planes   map[string]studioBakePlane `json:"planes,omitzero"`
	Heaviest string                     `json:"heaviest,omitempty"`
	Error    string                     `json:"error"`
}
type studioBakeRequest struct {
	FPS    int                               `json:"fps"`
	Planes map[string]studioBakePlaneRequest `json:"planes"`
}
type studioBakePlaneRequest struct {
	Frames int `json:"frames"`
	Width  int `json:"width"`
	Height int `json:"height"`
}
type studioBaked struct {
	file   string
	data   []byte
	frames int
}

func studioPlaneTitle(plane string) string {
	if n, ok := strings.CutPrefix(plane, "art"); ok {
		i, _ := strconv.Atoi(n)
		return fmt.Sprintf("art plane %d", i+1)
	}
	return "the " + plane
}

func studioTooHeavy(r *studioBakeResult, plane string) {
	r.OK = false
	r.Heaviest = plane
	r.Error = fmt.Sprintf("This design is too heavy to keep: %s weighs the most. Use fewer moving layers or a shorter loop.", studioPlaneTitle(plane))
}

func studioTooMuchMotion(r *studioBakeResult, plane string) {
	r.OK = false
	r.Heaviest = plane
	r.Error = fmt.Sprintf("This design has too much motion: %s moves the most. Use fewer moving layers or a shorter loop.", studioPlaneTitle(plane))
}

func studioReadBakeRequest(dir string, loop float64) (studioBakeRequest, error) {
	var req studioBakeRequest
	raw, err := readBoundedFile(filepath.Join(dir, "bake.json"), 64<<10)
	if err != nil {
		return req, err
	}
	if err = json.Unmarshal(raw, &req); err != nil {
		return req, fmt.Errorf("bake.json: %w", err)
	}
	if req.FPS != studioFPS {
		return req, fmt.Errorf("bake.json: frames must be rendered at %d per second", studioFPS)
	}
	frames := int(math.Round(loop * studioFPS))
	for name, plane := range req.Planes {
		if _, ok := studioPlaneSizes[name]; !ok {
			return req, fmt.Errorf("bake.json: unknown plane %q", name)
		}
		if plane.Frames != 1 && (plane.Frames < 2 || plane.Frames > frames) {
			return req, fmt.Errorf("bake.json: %s needs 1 or 2 to %d frames", name, frames)
		}
		size := studioPlaneSize(name, plane.Frames)
		if (plane.Width != 0 || plane.Height != 0) && (plane.Width != size[0] || plane.Height != size[1]) {
			return req, fmt.Errorf("bake.json: %s bakes at %dx%d, not %dx%d", name, size[0], size[1], plane.Width, plane.Height)
		}
	}
	return req, nil
}

func studioBakeFrames(ctx context.Context, dir, framesDir, base string, p studioProject) (studioBakeResult, error) {
	result := studioBakeResult{Limit: submissionStoredLimit, Planes: map[string]studioBakePlane{}}
	req, err := studioReadBakeRequest(framesDir, p.Loop)
	if err != nil {
		return result, err
	}
	glow := false
	for _, e := range p.Card.Effects {
		glow = glow || studioGlowEffects[e.ID]
	}
	hasArt := false
	for _, name := range studioArtPlanes {
		_, baked := req.Planes[name]
		hasArt = hasArt || baked
	}
	glow = glow && hasArt
	// the decoded-pixel budget is known before anything is encoded
	var pixels int64
	heaviest, heaviestPixels := "", int64(0)
	for name, plane := range req.Planes {
		size := studioPlaneSize(name, plane.Frames)
		n := int64(size[0]) * int64(size[1]) * int64(plane.Frames)
		pixels += n
		if n > heaviestPixels || (n == heaviestPixels && name < heaviest) {
			heaviest, heaviestPixels = name, n
		}
	}
	if _, ok := req.Planes["emblem"]; !ok {
		pixels += 512 * 512
	}
	if !hasArt {
		pixels += 1120 * 780
	}
	if glow {
		pixels += studioGlowWidth * studioGlowHeight
	}
	if pixels > designPixelLimit {
		studioTooMuchMotion(&result, heaviest)
		return result, nil
	}
	baked, err := studioBakePlanes(ctx, framesDir, req)
	if err != nil {
		return result, err
	}
	if _, ok := baked["emblem"]; !ok {
		data, err := studioPNG(studioEmblemMark(p.Card.Badge.Accent), png.BestCompression)
		if err != nil {
			return result, err
		}
		baked["emblem"] = studioBaked{file: "emblem.png", data: data, frames: 1}
	}
	if !hasArt {
		// the card's window is never left empty while there is an emblem to show in it
		window := image.NewNRGBA(image.Rect(0, 0, 1120, 780))
		if _, drawn := req.Planes["emblem"]; drawn {
			emblem, err := studioDecodeFrame(filepath.Join(framesDir, "emblem", "0000.png"))
			if err != nil {
				return result, err
			}
			draw.Draw(window, image.Rect(304, 134, 816, 646), studioScale(emblem, 512, 512), image.Point{}, draw.Src)
		}
		data, err := studioPNG(window, png.BestCompression)
		if err != nil {
			return result, err
		}
		baked["art0"] = studioBaked{file: "art0.png", data: data, frames: 1}
	}
	pack := filepath.Join(dir, "pack")
	spec := studioPackSpec(p, baked)
	files := map[string][]byte{}
	for name, b := range baked {
		files[b.file] = b.data
		result.Planes[name] = studioBakePlane{Bytes: int64(len(b.data)), Frames: b.frames}
	}
	if glow {
		mask, err := studioGlowMask(framesDir, req)
		if err != nil {
			return result, err
		}
		if files["glow.png"], err = studioPNG(mask, png.BestCompression); err != nil {
			return result, err
		}
		spec.Card.Glow = "glow.png"
	}
	if files["design.json"], err = json.Marshal(spec); err != nil {
		return result, err
	}
	d := designPack{files: files, root: pack}
	for name, data := range files {
		d.names = append(d.names, name)
		d.bytes += int64(len(data))
	}
	sort.Strings(d.names)
	result.Bytes = d.bytes
	stored, heaviest := studioStored(d, baked)
	result.Stored = int64(math.Ceil(stored))
	if _, err = designValidate(d); err != nil {
		result.Error = "This design can't be baked: " + err.Error()
		return result, nil
	}
	if d.bytes > designZipLimit || submissionStoredPrecheck(d) != nil {
		studioTooHeavy(&result, heaviest)
		return result, nil
	}
	lock, err := studioLock(dir)
	if err != nil {
		return result, err
	}
	defer lock.Close()
	disk, err := studioMD5(dir)
	if err != nil {
		return result, err
	}
	if disk != base {
		return studioBakeResult{Error: "changed"}, nil
	}
	if err = ctx.Err(); err != nil {
		return result, err
	}
	if err = studioInstallPack(d); err != nil {
		return result, err
	}
	result.OK = true
	result.Pack = pack
	return result, nil
}

// studioStored weighs the pack the way submissionStoredPrecheck does and names the plane that
// weighs the most
func studioStored(d designPack, baked map[string]studioBaked) (float64, string) {
	weight := func(name string, data []byte) float64 {
		factor := 1.05
		if strings.HasSuffix(name, ".webp") && !submissionAnimatedWebP(data) {
			factor = 1.6
		}
		return float64(len(data))*factor + 128
	}
	var stored float64
	for _, name := range d.names {
		stored += weight(name, d.files[name])
	}
	heaviest, most := "", -1.0
	for plane, b := range baked {
		if w := weight(b.file, b.data); w > most || (w == most && plane < heaviest) {
			heaviest, most = plane, w
		}
	}
	return stored, heaviest
}

func studioPackSpec(p studioProject, baked map[string]studioBaked) designSpec {
	title := p.Card.Badge.Title
	if title == "" {
		title = studioClip(p.Name, 12)
	}
	s := designSpec{Version: 1, Name: p.Name}
	s.Badge = designBadge{Emblem: baked["emblem"].file, Title: title, Kanji: p.Card.Badge.Kanji, Accent: p.Card.Badge.Accent}
	s.Card = designCard{Palette: p.Card.Palette, Effects: p.Card.Effects, Words: p.Card.Words, Art: []designArt{}}
	s.Card.Background = baked["background"].file
	s.Card.Frame = baked["frame"].file
	for i, plane := range p.Planes.art() {
		if b, ok := baked[studioArtPlanes[i]]; ok {
			s.Card.Art = append(s.Card.Art, designArt{Image: b.file, Depth: plane.Depth, Blend: plane.Blend})
		}
	}
	return s
}

// studioBakePlanes encodes every requested plane, each on its own: img2webp works one frame at
// a time, so planes are what run side by side
func studioBakePlanes(parent context.Context, framesDir string, req studioBakeRequest) (map[string]studioBaked, error) {
	scratch, err := os.MkdirTemp("", "ryoku-studio-bake-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(scratch)
	ctx, cancel := context.WithTimeout(parent, 5*time.Minute)
	defer cancel()
	var mu sync.Mutex
	var wg sync.WaitGroup
	out := map[string]studioBaked{}
	var first error
	for name, plane := range req.Planes {
		wg.Go(func() {
			b, err := studioEncodePlane(ctx, framesDir, scratch, name, plane.Frames)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if first == nil {
					first = err
					cancel()
				}
				return
			}
			out[name] = b
		})
	}
	wg.Wait()
	return out, first
}

// studioFramePaths checks every rendered frame of a plane is a PNG at the plane's exact size
func studioFramePaths(framesDir, plane string, frames int) ([]string, error) {
	size := studioPlaneSize(plane, frames)
	paths := make([]string, frames)
	for i := range frames {
		paths[i] = filepath.Join(framesDir, plane, fmt.Sprintf("%04d.png", i))
		raw, err := readBoundedFile(paths[i], studioFrameBytes)
		if err != nil {
			return nil, fmt.Errorf("%s frame %d: %w", plane, i, err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(raw))
		if err != nil {
			return nil, fmt.Errorf("%s frame %d: %w", plane, i, err)
		}
		if cfg.Width != size[0] || cfg.Height != size[1] {
			if err := studioScaledFrame(paths[i], raw, cfg, size[0], size[1]); errors.Is(err, errFrameShape) {
				return nil, fmt.Errorf("%s frame %d is %dx%d, not %dx%d", plane, i, cfg.Width, cfg.Height, size[0], size[1])
			} else if err != nil {
				return nil, fmt.Errorf("%s frame %d: %w", plane, i, err)
			}
		}
	}
	return paths, nil
}

var errFrameShape = errors.New("a frame of another shape")

// studioScaledFrame writes a rendered frame again at w x h. Qt's grabToImage multiplies the
// asked size by the window's scale (630x880 came back 840x1173 on a 4/3 screen), so a frame of
// the same shape is scaled back, as sceneCaptureSize allows for scene captures.
func studioScaledFrame(path string, raw []byte, cfg image.Config, w, h int) error {
	if !sceneCaptureSize(cfg.Width, cfg.Height, image.Pt(w, h)) {
		return errFrameShape
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	return studioWritePNG(path, studioScale(studioNRGBA(img), w, h), png.BestSpeed)
}

func studioEncodePlane(ctx context.Context, framesDir, scratch, plane string, frames int) (studioBaked, error) {
	paths, err := studioFramePaths(framesDir, plane, frames)
	if err != nil {
		return studioBaked{}, err
	}
	if frames == 1 {
		img, err := studioDecodeFrame(paths[0])
		if err != nil {
			return studioBaked{}, err
		}
		data, err := studioPNG(img, png.BestCompression)
		return studioBaked{file: plane + ".png", data: data, frames: 1}, err
	}
	durations := make([]int, frames)
	for i := range durations {
		durations[i] = 1000 / studioFPS
	}
	data, err := studioAnimatedWebP(ctx, paths, durations, filepath.Join(scratch, plane+".webp"), designTotalLimit, false)
	if err != nil {
		return studioBaked{}, err
	}
	asset, err := studioWebPAsset(data)
	if err != nil {
		return studioBaked{}, err
	}
	return studioBaked{file: plane + ".webp", data: data, frames: asset.Frames}, nil
}

func studioDecodeFrame(path string) (*image.NRGBA, error) {
	raw, err := readBoundedFile(path, studioFrameBytes)
	if err != nil {
		return nil, err
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	return studioNRGBA(img), nil
}

// studioGlowMask is where the art is: the union of every art plane's first-frame alpha, as grey
// at the glow's size, whichever size each plane baked at
func studioGlowMask(framesDir string, req studioBakeRequest) (*image.Gray, error) {
	clearness := make([]float64, studioGlowWidth*studioGlowHeight)
	for i := range clearness {
		clearness[i] = 1
	}
	for _, name := range studioArtPlanes {
		if _, ok := req.Planes[name]; !ok {
			continue
		}
		img, err := studioDecodeFrame(filepath.Join(framesDir, name, "0000.png"))
		if err != nil {
			return nil, err
		}
		img = studioScale(img, studioGlowWidth, studioGlowHeight)
		for i := range clearness {
			clearness[i] *= 1 - float64(img.Pix[i*4+3])/255
		}
	}
	mask := image.NewGray(image.Rect(0, 0, studioGlowWidth, studioGlowHeight))
	for i, c := range clearness {
		mask.Pix[i] = uint8(math.Round((1 - c) * 255))
	}
	return mask, nil
}

// studioEmblemMark draws Ryoku's mark, the kanji 力, as two brush strokes in the accent colour
func studioEmblemMark(accent string) *image.NRGBA {
	n, _ := strconv.ParseUint(accent[1:], 16, 24)
	ink := color.NRGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 0}
	strokes := [][][2]float64{
		{{120, 175}, {392, 175}, {372, 420}, {318, 392}},
		{{262, 62}, {256, 232}, {214, 350}, {112, 452}},
	}
	const radius = 30.0
	img := image.NewNRGBA(image.Rect(0, 0, 512, 512))
	for y := range 512 {
		for x := range 512 {
			px, py := float64(x)+0.5, float64(y)+0.5
			d := math.Inf(1)
			for _, s := range strokes {
				for i := 1; i < len(s); i++ {
					d = math.Min(d, studioSegmentDistance(px, py, s[i-1], s[i]))
				}
			}
			if a := studioClamp(radius+0.5-d, 0, 1); a > 0 {
				c := ink
				c.A = uint8(math.Round(a * 255))
				img.SetNRGBA(x, y, c)
			}
		}
	}
	return img
}

func studioSegmentDistance(px, py float64, a, b [2]float64) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	t := studioClamp(((px-a[0])*dx+(py-a[1])*dy)/(dx*dx+dy*dy), 0, 1)
	return math.Hypot(px-a[0]-t*dx, py-a[1]-t*dy)
}

var studioExchange = unix.Renameat2

// studioInstallPack replaces pack/ whole: the new pack is laid beside it and swapped in
func studioInstallPack(d designPack) error {
	tmp, err := os.MkdirTemp(filepath.Dir(d.root), ".pack-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	for _, name := range d.names {
		if err = os.WriteFile(filepath.Join(tmp, name), d.files[name], 0o600); err != nil {
			return err
		}
	}
	// A cancellation must leave either the old pack or the complete new one.
	err = studioExchange(unix.AT_FDCWD, tmp, unix.AT_FDCWD, d.root, unix.RENAME_EXCHANGE)
	if err == unix.EINVAL || err == unix.ENOSYS || err == unix.EOPNOTSUPP {
		if err := studioDiscard(d.root); err != nil {
			return err
		}
		return os.Rename(tmp, d.root)
	}
	if os.IsNotExist(err) {
		return os.Rename(tmp, d.root)
	}
	return err
}
