package main

import (
	"encoding/binary"
	"encoding/hex"
	"math"
	"slices"
)

// VectorLoop draws these two installed templates without an image atlas.
var compactVectors = []string{"morph", "puppet"}

// A sticker carries an app-owned world and its controls. Only the enclosing
// signed format may authorize playback. Layer artwork uses the full print.
const (
	compactVersion = 0x10
	compactMesh    = 1
	compactBase    = 21
	compactStop    = 7
	compactColor   = 1 << 6
	compactPin     = 1 << 7
)

// Order is part of the format, independent of the Studio menus. Pairs of
// choices share one byte. There are no paths, user strings or program data.
type compactChoice struct {
	field  *string
	values []string
}

func compactChoices(s *studioScene) [8]compactChoice {
	return [8]compactChoice{
		{&s.Preset, []string{"pond", "city", "garden", "dragon", "tidepool", "aurora", "cosmos", "mesh", "print"}},
		{&s.Finish, []string{"", "spectrum", "shatter", "emboss", "silk", "radial", "glass", "hologram"}},
		{&s.Filter, []string{"", "ascii", "pixel", "dither", "press", "duotone"}},
		{&s.Mood, []string{"", "noir", "tide", "ember", "signal"}},
		{&s.Reveal, []string{"", "rise", "turn", "none"}},
		{&s.FoilMask, []string{"", "spot", "rim", "ink"}},
		{&s.Sticker.Finish, []string{"", "foil", "prism", "orbit", "plain"}},
		{&s.Sticker.PinStyle, []string{"", "seal", "halo", "crest"}},
	}
}

func compactFlags(s *studioScene) [6]*bool {
	p := &s.Sticker
	return [6]*bool{&s.Night, &p.Back, &p.Hidden, &p.PinMoved, &p.Large, &p.Details}
}

func compactSliders(s *studioScene) [12]*float64 {
	p := &s.Sticker
	return [12]*float64{&s.Zoom, &s.Amount, &s.Grain, &s.Strength, &s.SpotX, &s.SpotY, &s.Radius,
		&p.X, &p.Y, &p.PinX, &p.PinY, &p.PinSize}
}

func compactPercent(x float64) byte { return byte(math.Round(x * 100)) }

func compactScene(s studioScene) ([]byte, error) {
	if !s.Sticker.Enabled || s.Cloud != "" || s.Parallax != nil || s.LoopMS != 0 && s.Builtin == "" ||
		len(s.Mesh) != 0 && s.Preset != "mesh" || validateStudioScene(s) != nil {
		return nil, errScenePrint
	}
	b := make([]byte, compactBase, compactBase+6+4*compactStop)
	b[0] = compactVersion
	for i, pick := range compactChoices(&s) {
		id := slices.Index(pick.values, *pick.field)
		if id < 0 {
			return nil, errScenePrint
		}
		b[1+i/2] |= byte(id) << (4 * (i % 2))
	}
	for i, flag := range compactFlags(&s) {
		if *flag {
			b[5] |= 1 << i
		}
	}
	// Match the editor's one-degree and one-percent steps.
	b[6], b[7], b[8] = byte(math.Round(s.Yaw)+60), byte(math.Round(s.Pitch)+25), byte(math.Round(s.Wind*100)+100)
	for i, v := range compactSliders(&s) {
		b[9+i] = compactPercent(*v)
	}
	addRGB := func(c string) {
		// validateStudioScene has checked every #RRGGBB value.
		b, _ = hex.AppendDecode(b, []byte(c[1:]))
	}
	if s.Sticker.Color != "" {
		b[5] |= compactColor
		addRGB(s.Sticker.Color)
	}
	if s.PinAccent != "" {
		b[5] |= compactPin
		addRGB(s.PinAccent)
	}
	if s.Preset == "print" {
		id := slices.Index(compactVectors, s.Builtin)
		// Selector zero is the photograph in the pasted frame. A positive
		// selector identifies a bundled vector animation.
		if id < 0 && s.Builtin != "" {
			return nil, errScenePrint
		}
		b = binary.BigEndian.AppendUint16(append(b, byte(id+1)), uint16(s.LoopMS))
	}
	for _, m := range s.Mesh {
		b[0] |= compactMesh
		addRGB(m.Color)
		b = append(b, compactPercent(m.X), compactPercent(m.Y), compactPercent(m.ToX), compactPercent(m.ToY))
	}
	return b, nil
}

func parseCompactScene(b []byte) (studioScene, error) {
	var s studioScene
	if len(b) < compactBase || b[0]&^compactMesh != compactVersion {
		return s, errScenePrint
	}
	for i, pick := range compactChoices(&s) {
		id := int(b[1+i/2] >> (4 * (i % 2)) & 15)
		if id >= len(pick.values) {
			return studioScene{}, errScenePrint
		}
		*pick.field = pick.values[id]
	}
	s.Sticker.Enabled = true
	for i, flag := range compactFlags(&s) {
		*flag = b[5]&(1<<i) != 0
	}
	s.Yaw, s.Pitch, s.Wind = float64(b[6])-60, float64(b[7])-25, (float64(b[8])-100)/100
	for i, v := range compactSliders(&s) {
		*v = float64(b[9+i]) / 100
	}
	rest := b[compactBase:]
	for i, field := range []*string{&s.Sticker.Color, &s.PinAccent} {
		if b[5]&(compactColor<<i) != 0 {
			if len(rest) < 3 {
				return studioScene{}, errScenePrint
			}
			*field = "#" + hex.EncodeToString(rest[:3])
			rest = rest[3:]
		}
	}
	if s.Preset == "print" {
		if len(rest) != 3 || int(rest[0]) > len(compactVectors) {
			return studioScene{}, errScenePrint
		}
		s.LoopMS = int(binary.BigEndian.Uint16(rest[1:]))
		if rest[0] != 0 {
			s.Builtin = compactVectors[rest[0]-1]
		} else if s.LoopMS != 0 {
			return studioScene{}, errScenePrint
		}
		rest = rest[3:]
	}
	if b[0]&compactMesh != 0 {
		if s.Preset != "mesh" || len(rest) != 4*compactStop {
			return studioScene{}, errScenePrint
		}
		for range 4 {
			s.Mesh = append(s.Mesh, meshNode{
				Color: "#" + hex.EncodeToString(rest[:3]),
				X:     float64(rest[3]) / 100, Y: float64(rest[4]) / 100,
				ToX: float64(rest[5]) / 100, ToY: float64(rest[6]) / 100,
			})
			rest = rest[compactStop:]
		}
	}
	if len(rest) != 0 || validateStudioScene(s) != nil {
		return studioScene{}, errScenePrint
	}
	return s, nil
}
