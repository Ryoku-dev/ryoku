package main

// Every setting of a Card Studio project, reachable by name: `studio get|set|unset` walk the
// project by path (card.palette.ink, layers.l5f32.x, card.effects.foil.strength), and
// add|update|remove|order work on layers. An edit is decoded and checked exactly as a save from
// the studio's window is, under a lock, and an open studio picks it up as one Undo step.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// what a part starts as when a path first reaches into it; editor/Studio.js has the same values
var studioPartDefaults = map[string]string{
	"fill":    `{"kind":"linear","color":"accent","angle":90}`,
	"shadow":  `{"color":"#000000","x":0,"y":0.04,"blur":0.5,"strength":0.6}`,
	"adjust":  `{"brightness":0,"contrast":0,"saturation":0,"blur":0}`,
	"outline": `{"width":0.04,"color":"#000000"}`,
}

// settings whose value is always text, so `text=2026` stays words and not a number
var studioTextKeys = map[string]bool{
	"parentPart": true,
	"mood":       true,
	"foilMask":   true,
	"filter":     true, "reveal": true, "pinStyle": true,
	"id": true, "name": true, "plane": true, "kind": true, "src": true, "text": true, "font": true, "group": true,
	"color": true, "mask": true, "family": true, "align": true, "path": true, "pathTo": true, "textPath": true, "face": true, "finish": true, "blend": true, "preset": true,
	"ink": true, "accent": true, "plate": true, "rim": true, "tagline": true, "epithet": true, "title": true, "kanji": true,
}

// Lock the directory because each write replaces project.json.
func studioLock(dir string) (*os.File, error) {
	lock, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		lock.Close()
		return nil, err
	}
	// Delete may have moved the folder while we waited. An atomic save
	// must never recreate a deleted project without its assets.
	held, err := lock.Stat()
	current, statErr := os.Lstat(dir)
	if err != nil || statErr != nil || !os.SameFile(held, current) {
		lock.Close()
		return nil, errStudioGone
	}
	return lock, nil
}

// studioEdit changes one project under a lock, so two edits at once never lose one
func studioEdit(id string, change func(doc map[string]any, dir string) error) (studioProject, error) {
	return studioEditProject(id, false, change)
}

// Patch clients apply the same validated edit in memory, then save
// their draft against its own base, and a dry run answers exactly what
// the edit would store. Only a plain edit writes here.
func studioEditProject(id string, patch bool, change func(doc map[string]any, dir string) error) (studioProject, error) {
	dir, err := studioDir(id)
	if err != nil {
		return studioProject{}, err
	}
	lock, err := studioLock(dir)
	if err != nil {
		return studioProject{}, err
	}
	defer lock.Close()
	p, _, err := studioLoad(id)
	if err != nil {
		return p, err
	}
	doc, err := studioDoc(p)
	if err != nil {
		return p, err
	}
	if err = change(doc, dir); err != nil {
		return p, err
	}
	studioReleaseParts(p.Layers, doc)
	raw, err := json.Marshal(doc)
	if err != nil {
		return p, err
	}
	next, err := studioDecode(raw, dir)
	if err != nil {
		return p, err
	}
	if patch {
		return next, nil
	}
	return next, studioWrite(dir, next)
}

func studioDoc(p studioProject) (map[string]any, error) {
	raw, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	return doc, json.Unmarshal(raw, &doc)
}

// studioValue reads a setting's value as typed: JSON where it is JSON, else the words themselves.
// A colour may name one of the card's own (ink, accent, plate, rim), and a motion may be short:
// spin, or bob:0.5:2 for its amount and speed
func studioValue(doc map[string]any, key, typed string) (any, error) {
	var v any
	isJSON := json.Unmarshal([]byte(typed), &v) == nil
	switch {
	case key == "motion" && !isJSON:
		return studioShortMotion(typed)
	case studioTextKeys[key]:
		if s, ok := v.(string); isJSON && ok {
			typed = s
		}
		if key == "color" {
			if card, ok := doc["card"].(map[string]any); ok {
				if inks, ok := card["palette"].(map[string]any); ok {
					if c, ok := inks[typed].(string); ok {
						return c, nil
					}
				}
			}
		}
		return typed, nil
	case !isJSON:
		return nil, fmt.Errorf("%s: %q is not a number, true, false or JSON", key, typed)
	}
	return v, nil
}

func studioShortMotion(typed string) (any, error) {
	out := []any{}
	if typed == "" || typed == "none" {
		return out, nil
	}
	for _, one := range strings.Split(typed, ",") {
		m := map[string]any{"amount": 1.0, "speed": 1.0, "phase": 0.0}
		for i, part := range strings.Split(strings.TrimSpace(one), ":") {
			if i == 0 {
				m["preset"] = part
				continue
			}
			n, err := strconv.ParseFloat(part, 64)
			if err != nil || i > 3 {
				return nil, fmt.Errorf("motion %q: write preset:amount:speed:phase", one)
			}
			m[[]string{"", "amount", "speed", "phase"}[i]] = n
		}
		out = append(out, m)
	}
	return out, nil
}

// studioStep is one name of a path: a field, or an entry of a list by its id or its place
func studioStep(at any, name string) (any, bool) {
	switch v := at.(type) {
	case map[string]any:
		next, ok := v[name]
		return next, ok
	case []any:
		if i := studioIndex(v, name); i >= 0 {
			return v[i], true
		}
	}
	return nil, false
}

func studioIndex(list []any, name string) int {
	for i, entry := range list {
		if m, ok := entry.(map[string]any); ok && m["id"] == name {
			return i
		}
	}
	if i, err := strconv.Atoi(name); err == nil && i >= 0 && i < len(list) {
		return i
	}
	return -1
}

func studioGet(id, path string) (any, error) {
	p, _, err := studioLoad(id)
	if err != nil || path == "" {
		return p, err
	}
	doc, err := studioDoc(p)
	if err != nil {
		return nil, err
	}
	var at any = doc
	for _, name := range strings.Split(path, ".") {
		next, ok := studioStep(at, name)
		if !ok {
			return nil, studioNoSetting(path, at)
		}
		at = next
	}
	return at, nil
}

// studioNoSetting names what there is where a path went wrong
func studioNoSetting(path string, at any) error {
	have := []string{}
	switch v := at.(type) {
	case map[string]any:
		for name := range v {
			have = append(have, name)
		}
	case []any:
		for i, entry := range v {
			if m, ok := entry.(map[string]any); ok && m["id"] != nil {
				have = append(have, fmt.Sprint(m["id"]))
			} else {
				have = append(have, strconv.Itoa(i))
			}
		}
	}
	slices.Sort(have)
	if len(have) == 0 {
		return fmt.Errorf("there is no setting %q", path)
	}
	return fmt.Errorf("there is no setting %q; here there is %s", path, strings.Join(have, ", "))
}

// studioPut sets one path of a project
func studioPut(doc map[string]any, path, typed string) error {
	names := strings.Split(path, ".")
	last := names[len(names)-1]
	value, err := studioValue(doc, last, typed)
	if err != nil {
		return err
	}
	var at any = doc
	for i, name := range names[:len(names)-1] {
		next, ok := studioStep(at, name)
		if !ok || next == nil {
			if next, err = studioStart(doc, names[:i+1], at); err != nil {
				return err
			}
		}
		at = next
	}
	switch v := at.(type) {
	case map[string]any:
		v[last] = value
		return nil
	case []any:
		if i := studioIndex(v, last); i >= 0 {
			v[i] = value
			return nil
		}
	}
	return studioNoSetting(path, at)
}

// studioStart makes a part the path reaches into but the project does not have yet: a layer's
// gradient, shadow or tuning, or a card effect, which starts in the card's accent
func studioStart(doc map[string]any, names []string, at any) (any, error) {
	last := names[len(names)-1]
	if holder, ok := at.(map[string]any); ok && len(names) == 3 && names[0] == "layers" && studioPartDefaults[last] != "" {
		part := map[string]any{}
		if err := json.Unmarshal([]byte(studioPartDefaults[last]), &part); err != nil {
			return nil, err
		}
		if c, ok := part["color"].(string); ok {
			part["color"], _ = studioValue(doc, "color", c)
		}
		holder[last] = part
		return part, nil
	}
	if len(names) == 3 && names[0] == "card" && names[1] == "effects" && submissionEffects[last] {
		card := doc["card"].(map[string]any)
		color, _ := studioValue(doc, "color", "accent")
		effect := map[string]any{"id": last, "strength": 0.4, "speed": 0.3, "color": color}
		list, _ := card["effects"].([]any)
		card["effects"] = append(list, effect)
		return effect, nil
	}
	return nil, studioNoSetting(strings.Join(names, "."), at)
}

// studioUnset takes a layer, an effect or an optional part away
func studioUnset(doc map[string]any, path string) error {
	names := strings.Split(path, ".")
	var parent, at any = nil, doc
	for _, name := range names[:len(names)-1] {
		next, ok := studioStep(at, name)
		if !ok {
			return studioNoSetting(path, at)
		}
		parent, at = at, next
	}
	last := names[len(names)-1]
	switch v := at.(type) {
	case map[string]any:
		if _, ok := v[last]; !ok {
			return studioNoSetting(path, at)
		}
		delete(v, last)
	case []any:
		i := studioIndex(v, last)
		if i < 0 {
			return studioNoSetting(path, at)
		}
		parent.(map[string]any)[names[len(names)-2]] = slices.Delete(v, i, i+1)
	default:
		return studioNoSetting(path, at)
	}
	return nil
}

// studioPairs sets key=value pairs on one layer
func studioPairs(doc map[string]any, id string, pairs []string) error {
	for _, pair := range pairs {
		key, value, ok := strings.Cut(pair, "=")
		if !ok || key == "" || key == "id" || key == "kind" {
			return fmt.Errorf("%q: write settings as key=value, as in color=accent or shadow.blur=0.4", pair)
		}
		if err := studioPut(doc, "layers."+id+"."+key, value); err != nil {
			return err
		}
	}
	return nil
}

// studioAdd puts a new layer on top of its plane
func studioAdd(id, kind string, pairs []string) (studioLayer, error) {
	if !studioKinds[kind] {
		return studioLayer{}, fmt.Errorf("unknown layer kind %q; use shape, icon, image, text, path or qml", kind)
	}
	layerID := ""
	p, err := studioEdit(id, func(doc map[string]any, _ string) (err error) {
		layerID, err = studioAddLayer(doc, kind, pairs)
		return err
	})
	if err != nil {
		return studioLayer{}, err
	}
	i := slices.IndexFunc(p.Layers, func(l studioLayer) bool { return l.ID == layerID })
	return p.Layers[i], nil
}

// studioAddLayer is studioAdd on a project already open for an edit; it answers the new layer's id
func studioAddLayer(doc map[string]any, kind string, pairs []string) (string, error) {
	layers, _ := doc["layers"].([]any)
	if len(layers) >= studioLayerLimit {
		return "", fmt.Errorf("a project can have at most %d layers", studioLayerLimit)
	}
	layerID := ""
	for layerID == "" || studioIndex(layers, layerID) >= 0 {
		made, err := studioNewID()
		if err != nil {
			return "", err
		}
		layerID = "l" + made[:4]
	}
	color := any("")
	if kind != "image" && kind != "qml" {
		color, _ = studioValue(doc, "color", "ink")
	}
	w, h := 0.4, 0.4
	switch kind {
	case "text":
		w, h = 0.6, 0.16
	case "path", "qml":
		w, h = 1, 1
	}
	text := ""
	if kind == "text" {
		text = "RYOKU"
	}
	doc["layers"] = append(layers, map[string]any{
		"id": layerID, "name": strings.ToUpper(kind[:1]) + kind[1:], "plane": "art0", "kind": kind, "src": "", "text": text, "font": "display",
		"x": 0.5, "y": 0.5, "w": w, "h": h, "rotation": 0.0, "skewX": 0.0, "flipX": false, "flipY": false, "opacity": 1.0,
		"color": color, "outline": map[string]any{"width": 0.0, "color": "#000000"}, "mirror": false, "visible": true,
		"locked": false, "group": "", "motion": []any{},
	})
	if err := studioPairs(doc, layerID, pairs); err != nil {
		return "", err
	}
	if err := studioKnownSources(doc); err != nil {
		return "", err
	}
	layer, _ := studioStep(doc["layers"], layerID)
	return layerID, studioFitNew(doc, layer.(map[string]any), pairs)
}

func studioKeep(doc map[string]any, pictures map[string]studioAsset) {
	assets, _ := doc["assets"].(map[string]any)
	if assets == nil {
		assets = map[string]any{}
		doc["assets"] = assets
	}
	for name, about := range pictures {
		assets[name] = about
	}
}

// studioPasteKeep puts pasted layers on the card as one group, as the window does itself
func studioPasteKeep(id string, got *studioPasteResult) error {
	made, err := studioNewID()
	if err != nil {
		return err
	}
	_, err = studioEdit(id, func(doc map[string]any, _ string) error {
		layers, _ := doc["layers"].([]any)
		if len(layers)+len(got.Layers) > studioLayerLimit {
			return fmt.Errorf("this brings %d layers and a project can have at most %d; use --mode picture to bring it as one", len(got.Layers), studioLayerLimit)
		}
		for i := range got.Layers {
			l := &got.Layers[i]
			l.ID = fmt.Sprintf("l%s%d", made[:4], i)
			if len(got.Layers) > 1 {
				l.Group = "g" + made[:4]
			}
			layers = append(layers, *l)
		}
		doc["layers"] = layers
		studioKeep(doc, got.Assets)
		return nil
	})
	return err
}

// studioFitNew gives a new layer a size that keeps its own proportions unless the caller set one:
// a shape is square on the card, a picture keeps its own shape
func studioFitNew(doc, layer map[string]any, pairs []string) error {
	set := func(key string) bool {
		return slices.ContainsFunc(pairs, func(p string) bool { return strings.HasPrefix(p, key+"=") })
	}
	if !set("name") {
		if src, _ := layer["src"].(string); src != "" && layer["kind"] != "image" {
			name := strings.TrimSuffix(filepath.Base(src), ".qml")
			layer["name"] = studioClip(strings.ReplaceAll(strings.ToUpper(name[:1])+name[1:], "-", " "), 24)
		} else if text, _ := layer["text"].(string); text != "" {
			layer["name"] = studioClip(strings.ReplaceAll(text, "\n", " "), 24)
		}
	}
	plane, ok := studioPlaneSizes[fmt.Sprint(layer["plane"])]
	if !ok {
		return fmt.Errorf("unknown plane %q; use background, art0, art1, art2, art3, frame or emblem", layer["plane"])
	}
	if set("w") && set("h") {
		return nil
	}
	aspect := 1.0
	switch layer["kind"] {
	case "text":
		// each line gets the height one line starts with
		if text, _ := layer["text"].(string); !set("h") {
			layer["h"] = min(0.9, layer["h"].(float64)*float64(1+strings.Count(text, "\n")))
		}
		return nil
	case "path", "qml":
		return nil
	case "image":
		info, ok := studioStep(doc["assets"], fmt.Sprint(layer["src"]))
		if !ok {
			return errors.New("bring the picture in first with studio import, then use the name it answers with as src")
		}
		m := info.(map[string]any)
		aspect = m["width"].(float64) / m["height"].(float64)
	}
	ratio := aspect * float64(plane[1]) / float64(plane[0])
	if w, ok := layer["w"].(float64); ok && set("w") {
		layer["h"] = w / ratio
		return nil
	}
	h, _ := layer["h"].(float64)
	if !set("h") {
		h = min(0.6, 0.8/ratio)
	}
	layer["h"], layer["w"] = h, h*ratio
	return nil
}

// studioLayerIDs reads a list of layers: ids with commas between them, or all
func studioLayerIDs(doc map[string]any, typed string) ([]string, error) {
	layers, _ := doc["layers"].([]any)
	if typed == "all" {
		ids := []string{}
		for _, l := range layers {
			ids = append(ids, fmt.Sprint(l.(map[string]any)["id"]))
		}
		return ids, nil
	}
	ids := strings.Split(typed, ",")
	for _, id := range ids {
		if studioIndex(layers, id) < 0 {
			return nil, studioNoSetting("layers."+id, doc["layers"])
		}
	}
	return ids, nil
}

// studioOrder restacks a layer among those on its own plane; later in the list is nearer the front
func studioOrder(doc map[string]any, id, to string) error {
	layers, _ := doc["layers"].([]any)
	from := studioIndex(layers, id)
	if from < 0 {
		return studioNoSetting("layers."+id, doc["layers"])
	}
	moved := layers[from]
	plane := moved.(map[string]any)["plane"]
	mine := []int{}
	for i, l := range layers {
		if l.(map[string]any)["plane"] == plane {
			mine = append(mine, i)
		}
	}
	at := slices.Index(mine, from)
	switch to {
	case "front":
		at = len(mine) - 1
	case "back":
		at = 0
	case "forward":
		at = min(at+1, len(mine)-1)
	case "backward":
		at = max(at-1, 0)
	default:
		return errors.New("order takes front, back, forward or backward")
	}
	target := mine[at]
	doc["layers"] = slices.Insert(slices.Delete(layers, from, from+1), target, moved)
	return nil
}
