package main

import (
	"math"
	"strconv"
	"strings"

	wm "ryoku-wm"
)

const customGlass = "custom"

// glassLook is one ready-made glass material. Blur works on every backdrop;
// the optics only exist on presets built from Umbriel's liquid glass.
type glassLook struct {
	blur, passes, refraction, bezel int64
	dispersion, highlight, outline  float64
	tint                            string
}

var glassLooks = map[string]glassLook{
	"clear":         {0, 3, 24, 24, 0.1, 0.5, 0.5, "#FFFFFF08"},
	"subtle":        {5, 2, 16, 20, 0.05, 0.3, 0.3, "#FFFFFF0F"},
	"high_contrast": {8, 3, 24, 24, 0.1, 0.8, 0.9, "#00000059"},
	"frosted":       {16, 3, 32, 28, 0.1, 0.5, 0.5, "#8899AA22"},
}

// effectTuning is what the user changed about the presets they selected.
type effectTuning struct {
	glass                                      *glassLook
	borderSpeed, glow, glowSpread, cursorScale float64
}

func readEffectTuning(store map[string]any) (effectTuning, []wm.Unhonored, map[string]bool) {
	t := effectTuning{}
	mapped := map[string]bool{}
	var unhonored []wm.Unhonored
	bad := func(key string) {
		unhonored = append(unhonored, wm.Unhonored{Key: effectKeyPrefix + key, Reason: "Umbriel cannot express the saved value for this effect setting."})
	}
	number := func(key string, fallback, lo, hi float64) float64 {
		v, ok := storeGet(store, effectKeyPrefix+key)
		if !ok {
			return fallback
		}
		mapped[effectKeyPrefix+key] = true
		f, isNum := v.(float64)
		if !isNum || math.IsNaN(f) || f < lo || f > hi {
			bad(key)
			return fallback
		}
		return f
	}
	t.borderSpeed = number("borderSpeed", 1, 0, 3)
	t.glow = number("borderGlow", 1, 0, 3)
	t.glowSpread = number("borderGlowSpread", 1, 0.25, 3)
	t.cursorScale = number("cursorSize", 1, 0.25, 4)

	// Read even when unused, so the saved custom values are not reported.
	custom := glassLook{
		blur:       int64(number("glass.blur", 8, 0, 16)),
		passes:     int64(number("glass.passes", 3, 1, 5)),
		refraction: int64(number("glass.refraction", 24, -128, 128)),
		bezel:      int64(number("glass.bezel", 24, 1, 256)),
		dispersion: number("glass.dispersion", 0.1, 0, 1),
		highlight:  number("glass.highlight", 0.5, 0, 1),
		outline:    number("glass.outline", 0.5, 0, 1),
	}
	tint := "#ffffff"
	if v, ok := storeGet(store, effectKeyPrefix+"glass.tint"); ok {
		mapped[effectKeyPrefix+"glass.tint"] = true
		if c, err := strconv.Unquote(tomlColor(v)); err == nil {
			tint = c[:7]
		} else {
			bad("glass.tint")
		}
	}
	alpha := strconv.FormatInt(0x100+int64(math.Round(number("glass.tintStrength", 0.06, 0, 1)*255)), 16)
	custom.tint = strings.ToUpper(tint + alpha[1:])

	if v, ok := storeGet(store, effectKeyPrefix+"glassLook"); ok {
		mapped[effectKeyPrefix+"glassLook"] = true
		name, _ := v.(string)
		if look, known := glassLooks[name]; known {
			t.glass = &look
		} else if name == customGlass {
			t.glass = &custom
		} else if v != "" {
			bad("glassLook")
		}
	}
	return t, unhonored, mapped
}

// apply returns the preset with the user's changes, or nil when it is used as
// shipped. Umbriel has no way to override part of an included preset, so a
// changed one is written out whole.
func (t effectTuning) apply(e effect) map[string]any {
	out := map[string]any{}
	for k, v := range e.preset {
		out[k] = v
	}
	changed := false
	set := func(table, key string, value any) {
		if table == "" {
			out[key] = value
		} else {
			next := map[string]any{}
			old, _ := out[table].(map[string]any)
			for k, v := range old {
				next[k] = v
			}
			next[key] = value
			out[table] = next
		}
		changed = true
	}
	scale := func(table, key string, by, fallback, hi float64, whole bool) {
		source := out
		if table != "" {
			source, _ = out[table].(map[string]any)
			if source == nil {
				return
			}
		}
		if by == 1 {
			return
		}
		was := fallback
		switch n := source[key].(type) {
		case int64:
			was = float64(n)
		case float64:
			was = n
		}
		v := math.Min(was*by, hi)
		if whole {
			set(table, key, int64(math.Max(1, math.Round(v))))
		} else {
			set(table, key, math.Round(v*1000)/1000)
		}
	}
	switch e.kind {
	case "border":
		scale("", "speed", t.borderSpeed, 1, 10, false)
		scale("light", "intensity", t.glow, 1, 4, false)
		scale("light", "spread", t.glowSpread, 48, 256, true)
	case "cursor":
		scale("", "radius", t.cursorScale, 24, 4096, true)
	case "backdrop":
		if t.glass == nil {
			break
		}
		set("backdrop_input", "blur_radius", t.glass.blur)
		set("backdrop_input", "blur_passes", t.glass.passes)
		if _, optics := e.preset["glass"]; optics {
			set("glass", "refraction", t.glass.refraction)
			set("glass", "bezel", t.glass.bezel)
			set("glass", "dispersion", t.glass.dispersion)
			set("glass", "highlight", t.glass.highlight)
			set("glass", "outline", t.glass.outline)
			set("glass", "tint", t.glass.tint)
		}
	}
	if !changed {
		return nil
	}
	return out
}
