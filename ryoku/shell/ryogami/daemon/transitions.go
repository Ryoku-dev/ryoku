package main

import (
	"encoding/json"
	"math/rand/v2"
	"os"
	"path/filepath"
)

// The original Ryoku masks share a duration. Shader timings live in the catalog.
const transitionDurationMs = 2200

// transitionKinds is the closed set of reveal geometries the backdrop's shader
// understands. The first seven are recovered from the daemon's --transition-type
// values; the rest are the expressive set ported from the upstream ii transitions,
// which warp the sample coordinates rather than sweep a mask (see reveal.frag).
var transitionKinds = map[string]bool{
	"fade": true, "wipe": true, "wave": true,
	"center": true, "grow": true, "any": true, "outer": true,
	"pixelate": true, "dissolve": true, "ripple": true, "shatter": true, "glitch": true,
	"crt": true, "stripes": true, "melt": true, "peel": true,
}

// transitionPreset is one named wallpaper reveal. The in-shell backdrop reveals the
// new image over the old through a GPU mask whose geometry is `kind`, whose timing
// is the cubic-bezier `bezier`, and whose boundary is feathered by `edgeSoftness`,
// all over the shared transitionDurationMs. The 22 presets below are 13 recovered
// from the wallpaper daemon (re-typed from its --transition-* flags) plus 9 ports
// of the upstream ii expressive set; the recovered flag mapping is:
//
//	--transition-type  -> kind        --transition-wave "<w>,<h>" -> waveAmp (h/500)
//	--transition-angle -> angle       --transition-pos            -> pos
//	--transition-bezier -> bezier     --transition-step           -> edgeSoftness
//
// where the daemon's step is edge softness only (low = feathered band, high =
// crisp), so it maps inversely as edgeSoftness = (120 - step) / 300; 'fade' ignored
// step, so its edgeSoftness stays 0.
type transitionPreset struct {
	name string
	// kind is the reveal geometry: one of fade, wipe, wave, center, grow, any,
	// outer, or an expressive kind (pixelate, dissolve, ripple, shatter, glitch,
	// crt, stripes, melt, peel); see transitionKinds.
	kind string
	// angle is the sweep direction in degrees for wipe / wave (0 sweeps left to
	// right, 90 top to bottom). Unused by the radial and fade kinds.
	angle float64
	// waveAmp is the wave-boundary amplitude as a fraction of the sweep extent, for
	// the wave kind only (0 otherwise).
	waveAmp float64
	// pos is the origin anchor for the grow kind, one of the eight compass points;
	// "" means the surface centre. center / any resolve their own origin, so they
	// leave it empty.
	pos string
	// bezier is the cubic-bezier easing (x1,y1,x2,y2) shaping the reveal's timing:
	// recovered verbatim for the daemon set, reused from that same vocabulary for the
	// expressive ports. All 22 stay monotonic (y in [0,1]) so no reveal wraps.
	bezier [4]float64
	// edgeSoftness is the feathered width of the reveal boundary as a fraction of
	// the reveal coordinate: 0 = crisp, larger = a softer band.
	edgeSoftness float64
}

// transitionPresets is the 22-preset table: the recovered 13 (one crossfade, three
// directional sweeps, five circle reveals, and four Material 3 expressive-motion
// ports) plus nine coordinate-warping ports of the upstream ii set (block, noise,
// wave, shatter, glitch, scanline, stripe, melt, peel). The per-preset intent
// comments are the recovered originals; the ii ports carry fresh one-line intents.
var transitionPresets = []transitionPreset{
	// crossfade
	{name: "silk_fade", kind: "fade", // crossfade, easeInOutCubic
		bezier: [4]float64{0.65, 0, 0.35, 1}},
	// directional sweeps (wipe / wave)
	{name: "diagonal_silk", kind: "wipe", angle: 30, // 30deg wipe, fast launch then glide, easeOutExpo
		bezier: [4]float64{0.16, 1, 0.3, 1}, edgeSoftness: (120 - 110) / 300.0},
	{name: "dream_curtain", kind: "wipe", angle: 90, // top-down curtain, soft feathered edge, easeInOutQuint
		bezier: [4]float64{0.83, 0, 0.17, 1}, edgeSoftness: (120 - 35) / 300.0},
	{name: "liquid_ribbon", kind: "wave", angle: 45, waveAmp: 35 / 500.0, // diagonal rolling waves, easeInOutQuart
		bezier: [4]float64{0.76, 0, 0.24, 1}, edgeSoftness: (120 - 90) / 300.0},
	// circle reveals (center / grow / outer / any)
	{name: "iris_open", kind: "center", // iris bloom from dead center, easeOutQuint
		bezier: [4]float64{0.22, 1, 0.36, 1}, edgeSoftness: (120 - 100) / 300.0},
	{name: "corner_bloom", kind: "grow", pos: "bottom-left", // blooms from bottom-left, easeOutExpo
		bezier: [4]float64{0.16, 1, 0.3, 1}, edgeSoftness: (120 - 90) / 300.0},
	{name: "spotlight_rise", kind: "grow", pos: "bottom", // swells up from bottom-center, easeOutCirc
		bezier: [4]float64{0, 0.55, 0.45, 1}, edgeSoftness: (120 - 90) / 300.0},
	{name: "wander_iris", kind: "any", // bloom from a random on-screen point, easeOutQuart
		bezier: [4]float64{0.25, 1, 0.5, 1}, edgeSoftness: (120 - 100) / 300.0},
	{name: "vignette_close", kind: "outer", // new image seals from edges to center, easeInOutCubic
		bezier: [4]float64{0.65, 0, 0.35, 1}, edgeSoftness: (120 - 90) / 300.0},
	// Material 3 expressive-motion ports: the daemon rode these signature curves
	// on its sweeps; celeste_veil is the wallpaper crossfade itself. The springy
	// overshoot (y>1) and two-segment emphasized curves were left out because a
	// single monotonic bezier cannot carry them.
	{name: "celeste_veil", kind: "fade", // expressive slow-effects wallpaper crossfade
		bezier: [4]float64{0.34, 0.88, 0.34, 1}},
	{name: "comet_streak", kind: "wipe", angle: 135, // fast-launch, long-glide sweep, emphasizedDecel
		bezier: [4]float64{0.05, 0.7, 0.1, 1}, edgeSoftness: (120 - 100) / 300.0},
	{name: "aurora_ripple", kind: "wave", angle: 120, waveAmp: 30 / 500.0, // snappy front-loaded wavy sweep, expressiveFastEffects
		bezier: [4]float64{0.31, 0.94, 0.34, 1}, edgeSoftness: (120 - 80) / 300.0},
	{name: "starfall_bloom", kind: "grow", pos: "top", // iris blooming down from the top, M3 standard
		bezier: [4]float64{0.2, 0, 0, 1}, edgeSoftness: (120 - 100) / 300.0},
	// coordinate-warping ports of the upstream ii set: these distort how the two
	// frames are sampled (mosaics, ripples, flying shards, screen melt) rather than
	// sweep a mask, so the five that draw their own hard edge leave edgeSoftness 0,
	// exactly as fade does.
	{name: "mosaic_swell", kind: "pixelate", // block grid swells to a mosaic at the midpoint then resolves, easeInOutCubic
		bezier: [4]float64{0.65, 0, 0.35, 1}},
	{name: "ember_burn", kind: "dissolve", // noise threshold burns through behind a warm edge, easeInOutQuart
		bezier: [4]float64{0.76, 0, 0.24, 1}, edgeSoftness: (120 - 60) / 300.0},
	{name: "pond_wake", kind: "ripple", // a wave front wells the new image up from the centre, easeOutQuint
		bezier: [4]float64{0.22, 1, 0.36, 1}, edgeSoftness: (120 - 85) / 300.0},
	{name: "glass_scatter", kind: "shatter", // old frame breaks into shards that spin and fly off, emphasizedDecel
		bezier: [4]float64{0.05, 0.7, 0.1, 1}},
	{name: "signal_tear", kind: "glitch", // scanline tears and RGB split peak mid-switch, easeInOutCubic
		bezier: [4]float64{0.65, 0, 0.35, 1}},
	{name: "cathode_wink", kind: "crt", // old frame collapses to a bright line, new frame reopens, easeInOutQuint
		bezier: [4]float64{0.83, 0, 0.17, 1}},
	{name: "shutter_sweep", kind: "stripes", angle: 24, // angled stripes comb in from alternating sides, easeOutQuart
		bezier: [4]float64{0.25, 1, 0.5, 1}, edgeSoftness: (120 - 90) / 300.0},
	{name: "wax_descent", kind: "melt", // old frame melts downward in ragged columns (Doom melt), easeInOutQuint
		bezier: [4]float64{0.83, 0, 0.17, 1}},
	{name: "page_turn", kind: "peel", // diagonal front peels the old sheet away to the new, easeOutExpo
		bezier: [4]float64{0.16, 1, 0.3, 1}, edgeSoftness: (120 - 100) / 300.0},
}

// pickedTransition is a preset resolved for one switch: the preset fields plus a
// concrete origin (the pos anchor, or a fresh random point for the `any` kind), the
// shared duration, and a fresh 0..1 seed the noise kinds (dissolve / shatter /
// glitch / melt) vary their pattern on. It is what the daemon publishes on the
// wallpaper topic for the backdrop's reveal shader to consume; the json tags match
// the QML frame.
type pickedTransition struct {
	Name         string     `json:"name"`
	Kind         string     `json:"kind"`
	Angle        float64    `json:"angle"`
	WaveAmp      float64    `json:"waveAmp"`
	OriginX      float64    `json:"originX"`
	OriginY      float64    `json:"originY"`
	Bezier       [4]float64 `json:"bezier"`
	EdgeSoftness float64    `json:"edgeSoftness"`
	DurationMs   int        `json:"durationMs"`
	Seed         float64    `json:"seed"`
	// Sand styles share a base pass. Other shaders have their own bundle.
	Shader  string          `json:"shader,omitempty"`
	Sand    *sandTransition `json:"sand,omitempty"`
	Primary string          `json:"primary,omitempty"`
	FPS     int             `json:"fps,omitempty"`
}

// wallMu serializes picks. Map a repeat to one of the other slots uniformly.
func (d *daemon) nextTransitionIndex(n int) int {
	i := rand.IntN(n)
	if n > 1 && i == d.lastTransition {
		i = (i + 1 + rand.IntN(n-1)) % n
	}
	d.lastTransition = i
	return i
}

// Pick once per switch so all targeted displays share a seed, timing and scope.
func (d *daemon) transitionFor(mode string, targets ...string) *pickedTransition {
	if mode == "init" || mode == "live-reload" {
		return nil
	}
	prefs, _ := currentRyogamiTree()["transition"].(map[string]any)
	if !boolParam(prefs, "enabled", true) {
		// A null frame asks the shell for its short startup fade.
		return &pickedTransition{Name: "cut", Kind: "cut"}
	}
	id := strParam(prefs, "shader", transitionRandom)
	if id == "" || id == transitionRandom {
		i := d.nextTransitionIndex(len(transitionCatalog))
		return transitionCatalog[i].pick(prefs, targets)
	}
	if opt, ok := transitionByID(id); ok {
		return opt.pick(prefs, targets)
	}
	// Older configurations can still pin a reveal in shell.json.
	if p, ok := lookupTransitionPreset(wallpaperTransitionPreset()); ok {
		return resolveTransition(p)
	}
	return resolveTransition(transitionPresets[d.nextTransitionIndex(len(transitionPresets))])
}

// transitionRandom is the sentinel wallpaper.transition_preset value: a fresh
// no-repeat pick per switch, the shipped default and the behaviour from before
// the preference existed.
const transitionRandom = "random"

// lookupTransitionPreset resolves a stored preference to a preset. The random
// sentinel, the empty string (no key), and any name absent from the table all
// return ok=false, so transitionFor falls back to the no-repeat picker.
func lookupTransitionPreset(name string) (transitionPreset, bool) {
	if name == "" || name == transitionRandom {
		return transitionPreset{}, false
	}
	for i := range transitionPresets {
		if transitionPresets[i].name == name {
			return transitionPresets[i], true
		}
	}
	return transitionPreset{}, false
}

// wallpaperTransitionPreset reads wallpaper.transition_preset from shell.json,
// mirroring wallpaperContentFit: the key is formalised in settings.go, but the
// switch reads it per apply so a changed preference takes effect on the next
// switch with no live plumbing. A missing file, key, or unreadable value is the
// random sentinel, so a switch always resolves.
func wallpaperTransitionPreset() string {
	dir := ryokuConfigDir()
	if dir == "" {
		return transitionRandom
	}
	b, err := os.ReadFile(filepath.Join(dir, "shell.json"))
	if err != nil {
		return transitionRandom
	}
	var m struct {
		Wallpaper struct {
			TransitionPreset string `json:"transition_preset"`
		} `json:"wallpaper"`
	}
	if json.Unmarshal(b, &m) != nil {
		return transitionRandom
	}
	if m.Wallpaper.TransitionPreset == "" {
		return transitionRandom
	}
	return m.Wallpaper.TransitionPreset
}

// resolveTransition binds a preset to a concrete origin, a fresh per-switch seed,
// and the shared duration.
func resolveTransition(p transitionPreset) *pickedTransition {
	ox, oy := originForPreset(p)
	if p.kind == "any" {
		ox, oy = rand.Float64(), rand.Float64()
	}
	return transitionFrame(p, ox, oy, rand.Float64())
}

func transitionFrame(p transitionPreset, ox, oy, seed float64) *pickedTransition {
	return &pickedTransition{
		Name:         p.name,
		Kind:         p.kind,
		Angle:        p.angle,
		WaveAmp:      p.waveAmp,
		OriginX:      ox,
		OriginY:      oy,
		Bezier:       p.bezier,
		EdgeSoftness: p.edgeSoftness,
		DurationMs:   transitionDurationMs,
		Seed:         seed,
	}
}

// Positions run from the top-left (0,0) to the bottom-right (1,1).
func originForPreset(p transitionPreset) (x, y float64) {
	switch p.pos {
	case "top":
		return 0.5, 0.0
	case "bottom":
		return 0.5, 1.0
	case "left":
		return 0.0, 0.5
	case "right":
		return 1.0, 0.5
	case "top-left":
		return 0.0, 0.0
	case "top-right":
		return 1.0, 0.0
	case "bottom-left":
		return 0.0, 1.0
	case "bottom-right":
		return 1.0, 1.0
	}
	return 0.5, 0.5
}
