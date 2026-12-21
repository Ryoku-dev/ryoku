package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"slices"
)

// A scene selects shipped renderers. An imported print cannot specify paths,
// shader source, meshes, code, or a role. Zero zoom and pin size mean 1.
type meshNode struct {
	Color string  `json:"color"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	ToX   float64 `json:"toX"`
	ToY   float64 `json:"toY"`
}
type studioScene struct {
	PinAccent string         `json:"pinAccent,omitempty"`
	Parallax  *sceneParallax `json:"parallax,omitempty"`
	Builtin   string         `json:"builtin,omitempty"`
	Mood      string         `json:"mood,omitempty"`
	Cloud     string         `json:"cloud,omitempty"`
	FoilMask  string         `json:"foilMask,omitempty"`
	SpotX     float64        `json:"spotX,omitempty"`
	SpotY     float64        `json:"spotY,omitempty"`
	Radius    float64        `json:"radius,omitempty"`
	Mesh      []meshNode     `json:"mesh,omitempty"`
	LoopMS    int            `json:"loopMs,omitempty"` // portable artwork only
	Preset    string         `json:"preset"`
	Night     bool           `json:"night"`
	Yaw       float64        `json:"yaw"`
	Pitch     float64        `json:"pitch"`
	Zoom      float64        `json:"zoom"`
	Wind      float64        `json:"wind"`
	Amount    float64        `json:"amount"`
	Finish    string         `json:"finish"`
	Filter    string         `json:"filter"`
	Grain     float64        `json:"grain"`
	Strength  float64        `json:"strength"`
	Reveal    string         `json:"reveal"`
	Sticker   studioSticker  `json:"sticker,omitzero"`
}

var scenePresets = []string{"pond", "city", "garden", "dragon", "tidepool", "aurora", "cosmos", "cloud", "mesh", "print"}
var sceneFinishes = []string{"spectrum", "shatter", "emboss", "silk", "radial", "glass", "hologram"}
var sceneFilters = []string{"ascii", "pixel", "dither", "press", "duotone"}

func sceneRange(v, lo, hi float64) bool { return !math.IsNaN(v) && v >= lo && v <= hi }
func validateSticker(s studioSticker) error {
	switch s.Finish {
	case "", "foil", "prism", "orbit", "plain":
	default:
		return errors.New("sticker finish must be foil, prism, orbit or plain")
	}
	if s.Color != "" {
		if err := designColor(&s.Color); err != nil {
			return fmt.Errorf("sticker colour: %w", err)
		}
	}
	if !sceneRange(s.X, 0, 1) || !sceneRange(s.Y, 0, 1) || !sceneRange(s.PinX, 0, 1) || !sceneRange(s.PinY, 0, 1) {
		return errors.New("sticker positions must be between 0 and 1")
	}
	if s.PinSize != 0 && !sceneRange(s.PinSize, .6, 1.4) {
		return errors.New("pin size must be 0.6 to 1.4")
	}
	switch s.PinStyle {
	case "", "seal", "halo", "crest":
	default:
		return errors.New("choose seal, halo or crest for the pin")
	}
	return nil
}

func validateStudioScene(s studioScene) error {
	if s.PinAccent != "" && designColor(&s.PinAccent) != nil {
		return errors.New("invalid pin colour")
	}
	if s.Parallax != nil {
		if err := s.Parallax.validate(s); err != nil {
			return err
		}
	}
	if s.Builtin != "" && (s.Preset != "print" || s.LoopMS == 0 || (s.Builtin != "morph" && s.Builtin != "puppet")) {
		return errors.New("unknown vector loop")
	}
	if !slices.Contains([]string{"", "noir", "tide", "ember", "signal"}, s.Mood) {
		return errors.New("choose noir, tide, ember or signal for the light")
	}
	if err := validateSceneCloud(s.Cloud); err != nil {
		return err
	}
	if s.Preset == "cloud" && s.Cloud == "" {
		return errors.New("select a PLY point cloud first")
	}
	if !slices.Contains([]string{"", "spot", "rim", "ink"}, s.FoilMask) || !sceneRange(s.SpotX, 0, 1) || !sceneRange(s.SpotY, 0, 1) || !sceneRange(s.Radius, 0, 1) {
		return errors.New("unknown foil mask or position outside the card")
	}
	if len(s.Mesh) != 0 && len(s.Mesh) != 4 {
		return errors.New("a gradient needs four colour stops")
	}
	for _, m := range s.Mesh {
		if designColor(&m.Color) != nil || !sceneRange(m.X, 0, 1) || !sceneRange(m.Y, 0, 1) || !sceneRange(m.ToX, 0, 1) || !sceneRange(m.ToY, 0, 1) {
			return errors.New("use a hex colour and positions from 0 to 1 for each gradient stop")
		}
	}
	if s.LoopMS != 0 && (s.LoopMS < 1000 || s.LoopMS > 6000) {
		return errors.New("scene animation must last 1 to 6 seconds")
	}
	if s.Preset != "" && !slices.Contains(scenePresets, s.Preset) {
		return errors.New("unknown card scene")
	}
	if (s.Finish != "" && !slices.Contains(sceneFinishes, s.Finish)) || (s.Filter != "" && !slices.Contains(sceneFilters, s.Filter)) {
		return errors.New("unknown scene finish or filter")
	}
	if !sceneRange(s.Yaw, -60, 60) || !sceneRange(s.Pitch, -25, 25) || s.Zoom != 0 && !sceneRange(s.Zoom, .75, 1.4) {
		return errors.New("camera outside the supported range")
	}
	if !sceneRange(s.Wind, -1, 1) || !sceneRange(s.Amount, 0, 1) || !sceneRange(s.Strength, 0, 1) || !sceneRange(s.Grain, 0, 1) {
		return errors.New("wind must be -1 to 1, other scene controls 0 to 1")
	}
	if s.Reveal != "" && s.Reveal != "rise" && s.Reveal != "turn" && s.Reveal != "none" {
		return errors.New("unknown scene reveal")
	}
	return validateSticker(s.Sticker)
}

// Rendered overlays are composited public layers. Never include a project,
// QML sources, imported originals, or unexposed pixels from a cutout.
func publicOverlay(path string) ([]byte, error) {
	if path == "-" {
		return nil, nil
	}
	raw, err := readPictureFile(path)
	if err != nil {
		return nil, err
	}
	img, err := decodePicture(raw)
	if err != nil {
		return nil, err
	}
	if img.Bounds().Dx() > 630 || img.Bounds().Dy() > 880 {
		if !sceneCaptureSize(img.Bounds().Dx(), img.Bounds().Dy(), image.Pt(630, 880)) {
			return nil, errors.New("scene art exceeds the canvas")
		}
		img = studioScale(studioNRGBA(img), 630, 880)
	}
	for {
		var clean bytes.Buffer
		if err := png.Encode(&clean, img); err != nil {
			return nil, err
		}
		if clean.Len() <= maxSceneArtBytes {
			return clean.Bytes(), nil
		}
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		small := image.NewRGBA(image.Rect(0, 0, w*3/4, h*3/4))
		for y := range small.Bounds().Dy() {
			for x := range small.Bounds().Dx() {
				a, b := x*4/3, y*4/3
				var r, g, bl, alpha uint32
				for j := range 2 {
					for i := range 2 {
						red, green, blue, o := img.At(min(w-1, a+i), min(h-1, b+j)).RGBA()
						r += red
						g += green
						bl += blue
						alpha += o
					}
				}
				small.SetRGBA(x, y, color.RGBA{uint8(r >> 10), uint8(g >> 10), uint8(bl >> 10), uint8(alpha >> 10)})
			}
		}
		img = small
	}
}

func writeSceneCard(rendered, dst, settings, code, layer string) error {
	return writeSceneImage(rendered, dst, settings, code, layer, false, cardMedia{})
}

func writeSceneImage(rendered, dst, settings, code, layer string, signed bool, media cardMedia) error {
	var scene studioScene
	var levels [][]int
	if len(settings) > maxSceneSettingsBytes || len(code) > 4096 || json.Unmarshal([]byte(settings), &scene) != nil || json.Unmarshal([]byte(code), &levels) != nil || scene.Preset == "" || !scene.Sticker.Enabled {
		return errors.New("invalid scene settings or system code")
	}
	if scene.Preset != "cloud" {
		scene.Cloud = ""
	}
	if scene.Preset != "mesh" {
		scene.Mesh = nil
	}
	if err := validateStudioScene(scene); err != nil {
		return err
	}
	d, edition, err := decodeEditionLevels(levels)
	if err != nil {
		return err
	}
	id, err := ownCardID()
	if err != nil {
		return err
	}
	if d.cardID != id {
		return errors.New("the scene code belongs to another machine")
	}
	if media.kind == videoChunk && (!signed || layer != "-" || !videoScene(&scene)) {
		return errScenePrint
	}
	overlay, err := publicSceneArt(layer, &scene)
	if err != nil {
		return err
	}
	raw, err := readPictureFile(rendered)
	if err != nil {
		return err
	}
	img, err := decodePicture(raw)
	if err != nil {
		return err
	}
	badge, err := badgeActive()
	mount := err == nil && cardID(badge.device) == id
	if !mount {
		scene.PinAccent = ""
	}
	if signed {
		if edition != "" {
			return errScenePrint
		}
		badgeID := ""
		if mount {
			badgeID = badge.ID
		}
		embedded, err := signPlayableImage(img, levels, scene, overlay, badgeID)
		if err != nil {
			return err
		}
		return writePlayablePNG(embedded, dst, media)
	}
	embedded, err := attachScenePrint(img, levels, scene, overlay)
	if err == nil && (mount || edition != "") {
		badgeID := ""
		if mount {
			badgeID = badge.ID
		}
		signScenePrint(embedded, badgeID)
	}
	if err != nil {
		return err
	}
	if dst == rendered {
		// The linked export stages its playable PNG in the private capture file.
		body, err := pngBytes(embedded)
		if err != nil {
			return err
		}
		return atomicWrite(dst, body, 0600)
	}
	return writeCardPixels(embedded, dst)
}
