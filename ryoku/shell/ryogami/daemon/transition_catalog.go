package main

import (
	"math/rand/v2"
	"slices"
)

// The settings schema carries the same catalog used to resolve a wallpaper
// switch. Only IDs from here can become shader paths in the shell or picker.
type transitionOption struct {
	ID        string            `json:"id"`
	Family    string            `json:"family"`
	PresetMs  int               `json:"presetMs,omitempty"`
	SandStyle int               `json:"sandStyle,omitempty"`
	Reveal    *pickedTransition `json:"reveal,omitempty"`
}

var transitionCatalog = buildTransitionCatalog()

func buildTransitionCatalog() []transitionOption {
	var catalog []transitionOption
	add := func(family string, names ...string) {
		for _, name := range names {
			catalog = append(catalog, transitionOption{ID: name, Family: family})
		}
	}
	add("fade", "crossfade", "fadecolor", "static-fade", "colour-distance", "chromatic-bloom",
		"overexposure", "soft-warp-fade", "smoke", "ink-splash", "inkwell-drop", "plasma-flow")
	add("wipe", "directional", "directional-wipe", "directional-scaled", "edge-transition", "circle-crop",
		"iris", "polka-dots-curtain", "crosshatch", "polar-function", "puzzle-right")
	add("warp", "wave-warp", "liquid-ripple", "crazy-parametric", "parametric-glitch", "zoom-blur-pull",
		"morph", "bounce", "perlin", "flyeye", "pixelfade-wave", "heat-melt", "crosswarp")
	add("break", "pixelate", "voronoi-shatter", "glitch", "glitch-displace", "mosaic-tumble", "randomsquares")
	// skwd-paper beta.29: the Studio timings and Sand vertex program's style numbers.
	catalog = append(catalog,
		transitionOption{ID: "photo-cutout", Family: "studio", PresetMs: 3400},
		transitionOption{ID: "slat-turn", Family: "studio", PresetMs: 3400},
		transitionOption{ID: "crop-relay", Family: "studio", PresetMs: 3000},
		transitionOption{ID: "sunlit-arcade", Family: "studio", PresetMs: 3100},
		transitionOption{ID: "paper-heart", Family: "studio", PresetMs: 3900},
		transitionOption{ID: "sand-bloom", Family: "sand", SandStyle: 0},
		transitionOption{ID: "sand-maelstrom", Family: "sand", SandStyle: 4},
		transitionOption{ID: "sand-murmuration", Family: "sand", SandStyle: 7},
		transitionOption{ID: "sand-donut", Family: "sand", SandStyle: 8},
		transitionOption{ID: "sand-globe", Family: "sand", SandStyle: 10},
		transitionOption{ID: "sand-helix", Family: "sand", SandStyle: 11},
		transitionOption{ID: "sand-galaxy", Family: "sand", SandStyle: 12},
		transitionOption{ID: "sand-mobius", Family: "sand", SandStyle: 13},
		transitionOption{ID: "sand-tornado", Family: "sand", SandStyle: 14},
	)
	for _, p := range transitionPresets {
		// Schema revisions must be stable. Use a fixed seed and origin for
		// the preview only. Actual switches still roll both independently.
		x, y := originForPreset(p)
		catalog = append(catalog, transitionOption{ID: p.name, Family: "ryoku", Reveal: transitionFrame(p, x, y, 0.5)})
	}
	return catalog
}

func transitionByID(id string) (transitionOption, bool) {
	// Early pickers wrote only the family.
	if id == "sand" {
		id = "sand-bloom"
	}
	for _, opt := range transitionCatalog {
		if opt.ID == id {
			return opt, true
		}
	}
	return transitionOption{}, false
}

// Choosing a family must immediately select a member, especially when going
// back to Random. A concrete selection from a CLI or a batch wins over the tab.
func pairTransitionSettings(values map[string]any) {
	if id, has := values["transition.shader"]; has {
		if id == nil {
			values["transition.family"] = nil
		} else if name, ok := id.(string); ok {
			if opt, found := transitionByID(name); found {
				values["transition.family"], values["transition.shader"] = opt.Family, opt.ID
			} else if name == transitionRandom {
				values["transition.family"] = transitionRandom
			}
		}
		return
	}
	if family, has := values["transition.family"]; has {
		if family == nil || family == transitionRandom {
			values["transition.shader"] = family
			return
		}
		for _, opt := range transitionCatalog {
			if opt.Family == family {
				values["transition.shader"] = opt.ID
				return
			}
		}
	}
}

type sandTransition struct {
	Style   int    `json:"style"`
	Quality string `json:"quality"`
	Sharp   bool   `json:"sharp"`
}

func (opt transitionOption) pick(prefs map[string]any, targets []string) *pickedTransition {
	var tr *pickedTransition
	if opt.Reveal != nil {
		preset, _ := lookupTransitionPreset(opt.ID)
		tr = resolveTransition(preset)
	} else {
		ms := int(intParam(prefs, "durationMs", 900))
		if ms < 50 || ms > 10000 {
			ms = 900
		}
		if opt.PresetMs > 0 && boolParam(prefs, "presetTiming", true) {
			ms = opt.PresetMs
		}
		tr = &pickedTransition{Name: "skwd", Kind: "skwd", Shader: opt.ID, DurationMs: ms, Seed: rand.Float64()}
	}
	if fps := int(intParam(prefs, "fps", 0)); fps > 0 && fps <= 1000 {
		tr.FPS = fps
	}
	scopes, _ := prefs["shaderScopes"].(map[string]any)
	scope := strParam(scopes, opt.ID, "")
	if opt.Family == "sand" {
		if scope == "" {
			scope = strParam(prefs, "sandScope", "all")
		}
		if limit := int(intParam(prefs, "sandFps", 0)); limit > 0 && limit <= 240 && (tr.FPS == 0 || limit < tr.FPS) {
			tr.FPS = limit
		}
		tr.Sand = &sandTransition{Style: opt.SandStyle, Quality: strParam(prefs, "sandQuality", "auto"), Sharp: boolParam(prefs, "sandSharp", false)}
		tr.DurationMs = max(4000, tr.DurationMs)
	}
	if scope == "primary" {
		if len(targets) == 0 || slices.Contains(targets, "*") {
			targets = connectedOutputNames()
		}
		if len(targets) > 0 {
			tr.Primary = strParam(prefs, "sandPrimary", "")
			if !slices.Contains(targets, tr.Primary) {
				tr.Primary = targets[0]
			}
		}
	}
	return tr
}
