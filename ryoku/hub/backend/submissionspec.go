package main

// design.json as the inspector reads it (policy.py loads, spec_validate,
// composition_text). designValidate cleans text and clamps numbers so a worn pack
// still shows; the inspector refuses instead and keeps typed text byte-exact for
// its reviewer, so a submission must already be in the form it will be read in.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// composition_text(): the typed words a reviewer reads beside the card poster,
// with spec_validate()'s length limits in characters.
var submissionTextFields = []struct {
	path     []string
	label    string
	min, max int
}{
	{[]string{"name"}, "name", 1, 24},
	{[]string{"badge", "title"}, "badge title", 1, 12},
	{[]string{"badge", "kanji"}, "badge kanji", 0, 4},
	{[]string{"card", "words", "tagline"}, "card tagline", 0, 36},
	{[]string{"card", "words", "epithet"}, "card epithet", 0, 12},
}

var submissionEffects = map[string]bool{"foil": true, "sweep": true, "diamond": true, "hexgrid": true, "circuit": true, "scan": true, "glitch": true, "embers": true, "aurora": true}

// submissionJSON parses like loads(): strict UTF-8, no repeated keys at any depth.
// Go would otherwise keep the last of two keys while Python refuses the pack.
func submissionJSON(raw []byte) (any, string) {
	if !utf8.Valid(raw) {
		return nil, "invalid JSON"
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	// one frame per open object (keys seen, whether the next string is a key) or array
	type frame struct {
		keys    map[string]bool
		wantKey bool
	}
	var stack []*frame
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, "invalid JSON"
		}
		var top *frame
		if len(stack) > 0 {
			top = stack[len(stack)-1]
		}
		if s, ok := tok.(string); ok && top != nil && top.keys != nil && top.wantKey {
			if top.keys[s] {
				return nil, "duplicate JSON key"
			}
			top.keys[s] = true
			top.wantKey = false
			continue
		}
		if tok == json.Delim('}') || tok == json.Delim(']') {
			stack = stack[:len(stack)-1]
			continue
		}
		// any other token is a value, so an object's next string is its next key
		if top != nil && top.keys != nil {
			top.wantKey = true
		}
		switch tok {
		case json.Delim('{'):
			stack = append(stack, &frame{keys: map[string]bool{}, wantKey: true})
		case json.Delim('['):
			stack = append(stack, &frame{})
		}
	}
	var value any
	dec = json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if dec.Decode(&value) != nil || dec.Decode(new(any)) != io.EOF {
		return nil, "invalid JSON"
	}
	return value, ""
}

// submissionObject is exact(): an object with every required key and no others.
func submissionObject(v any, required []string, optional ...string) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, false
	}
	allowed := 0
	for _, k := range required {
		if _, ok := m[k]; !ok {
			return nil, false
		}
		allowed++
	}
	for _, k := range optional {
		if _, ok := m[k]; ok {
			allowed++
		}
	}
	return m, allowed == len(m)
}

// The inspector forbids every Unicode "other" character, including unassigned
// ones, so a newer Unicode table never lets a hidden character through here.
func submissionTextOK(s string, min, max int) bool {
	n := utf8.RuneCountInString(s)
	if n < min || n > max || strings.TrimSpace(s) != s || !norm.NFC.IsNormalString(s) {
		return false
	}
	for _, r := range s {
		// Go turns a lone surrogate escape into U+FFFD; Python keeps and refuses it.
		if r == utf8.RuneError || r == '<' || r == '>' || r == '&' || !unicode.In(r, unicode.L, unicode.M, unicode.N, unicode.P, unicode.S, unicode.Z) {
			return false
		}
	}
	return true
}

func submissionUnit(v any) bool {
	n, ok := v.(json.Number)
	if !ok {
		return false
	}
	f, err := strconv.ParseFloat(string(n), 64)
	return err == nil && !math.IsInf(f, 0) && f >= 0 && f <= 1
}

func submissionColor(v any) bool {
	s, ok := v.(string)
	return ok && designColorPattern.MatchString(s)
}

// submissionSpec follows spec_validate() and reports each refused field, not
// only the first, so one round of fixes is enough.
func submissionSpec(raw []byte, names []string, infos map[string]submissionImage) submissionFindings {
	const file = "design.json"
	value, reason := submissionJSON(raw)
	if reason != "" {
		return submissionFindings{submissionFail(file, "", reason)}
	}
	fields := func(field string) submissionFindings {
		return submissionFindings{submissionFail(file, field, "unexpected or missing fields")}
	}
	spec, ok := submissionObject(value, []string{"version", "name", "badge", "card"})
	if !ok {
		return fields("")
	}
	var findings submissionFindings
	if v, ok := spec["version"].(json.Number); !ok || v != "1" {
		findings = append(findings, submissionFail(file, "version", "design version"))
	}
	badge, ok := submissionObject(spec["badge"], []string{"emblem", "title", "accent"}, "kanji")
	if !ok {
		return append(findings, fields("badge")...)
	}
	card, ok := submissionObject(spec["card"], []string{"palette", "art", "effects", "words"}, "background", "frame", "glow")
	if !ok {
		return append(findings, fields("card")...)
	}
	palette, ok := submissionObject(card["palette"], []string{"ink", "accent", "plate", "rim"})
	if !ok {
		return append(findings, fields("card palette")...)
	}
	if _, ok = submissionObject(card["words"], []string{"tagline", "epithet"}); !ok {
		return append(findings, fields("card words")...)
	}
	for _, t := range submissionTextFields {
		// every object on the path passed exact() above; only the kanji may be absent
		var v any = spec
		present := true
		for _, k := range t.path {
			v, present = v.(map[string]any)[k]
		}
		if !present {
			v = ""
		}
		if s, ok := v.(string); !ok || !submissionTextOK(s, t.min, t.max) {
			f := submissionFail(file, t.label, "design text")
			f.Rule = "must be " + strconv.Itoa(t.min) + " to " + strconv.Itoa(t.max) + " characters, without spaces at either end, invisible or control characters, or < > &, in composed (NFC) form"
			findings = append(findings, f)
		}
	}
	colorsOK := true
	for _, c := range []struct {
		label string
		value any
	}{{"badge accent", badge["accent"]}, {"palette ink", palette["ink"]}, {"palette accent", palette["accent"]}, {"palette plate", palette["plate"]}, {"palette rim", palette["rim"]}} {
		if !submissionColor(c.value) {
			colorsOK = false
			findings = append(findings, submissionFail(file, c.label, "design color"))
		}
	}
	if colorsOK {
		a, b := designLuminance(palette["ink"].(string)), designLuminance(palette["plate"].(string))
		if a < b {
			a, b = b, a
		}
		if (a+0.05)/(b+0.05) < 4.5 {
			findings = append(findings, submissionFail(file, "palette ink and plate", "design contrast"))
		}
	}
	present := map[string]bool{}
	for _, name := range names {
		present[name] = name != "design.json"
	}
	ref := func(field string, v any, kind string) {
		name, ok := v.(string)
		if !ok || !present[name] {
			findings = append(findings, submissionFail(file, field, "missing image"))
			return
		}
		info, decoded := infos[name]
		if !decoded {
			return // the picture's own finding already explains it
		}
		w, h := float64(info.width), float64(info.height)
		switch {
		case kind == "emblem" && (w < 256 || h < 256 || w > 1024 || h > 1024 || math.Abs(w/h-1) > 0.1):
			findings = append(findings, submissionFail(file, field, "emblem shape"))
		case kind == "frame" && (w < 630 || h < 880 || math.Abs(w/h/(630.0/880)-1) > 0.02):
			findings = append(findings, submissionFail(file, field, "frame shape"))
		case kind == "glow" && math.Abs(w/h/(560.0/390)-1) > 0.02:
			findings = append(findings, submissionFail(file, field, "glow shape"))
		}
	}
	ref("badge emblem", badge["emblem"], "emblem")
	for _, key := range []string{"background", "frame", "glow"} {
		// spec_validate() skips any empty value; only a named picture is checked.
		if v, set := card[key]; set && v != nil && v != "" {
			ref("card "+key, v, key)
		}
	}
	art, ok := card["art"].([]any)
	if !ok || len(art) < 1 || len(art) > 4 {
		findings = append(findings, submissionFail(file, "card art", "art count"))
	}
	for i, layer := range art {
		field := "art layer " + strconv.Itoa(i+1)
		m, ok := submissionObject(layer, []string{"image", "depth", "blend"})
		if !ok {
			findings = append(findings, fields(field)...)
			continue
		}
		ref(field, m["image"], "art")
		if !submissionUnit(m["depth"]) {
			findings = append(findings, submissionFail(file, field+" depth", "design unit number"))
		}
		if b, _ := m["blend"].(string); b != "normal" && b != "screen" && b != "add" {
			findings = append(findings, submissionFail(file, field+" blend", "blend"))
		}
	}
	effects, ok := card["effects"].([]any)
	if !ok || len(effects) > 6 {
		findings = append(findings, submissionFail(file, "card effects", "effect count"))
	}
	seen := map[string]bool{}
	for i, effect := range effects {
		field := "effect " + strconv.Itoa(i+1)
		m, ok := submissionObject(effect, []string{"id", "strength", "speed", "color"})
		if !ok {
			findings = append(findings, fields(field)...)
			continue
		}
		if id, _ := m["id"].(string); !submissionEffects[id] || seen[id] {
			findings = append(findings, submissionFail(file, field+" id", "effect id"))
		} else {
			seen[id] = true
		}
		for _, k := range []string{"strength", "speed"} {
			if !submissionUnit(m[k]) {
				findings = append(findings, submissionFail(file, field+" "+k, "design unit number"))
			}
		}
		if !submissionColor(m["color"]) {
			findings = append(findings, submissionFail(file, field+" color", "design color"))
		}
	}
	return findings
}
