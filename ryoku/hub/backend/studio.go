package main

// Card Studio keeps each emblem project as plain data under the user's data home: the layer
// stack in project.json, the pictures it uses in assets/, and the last baked design pack in
// pack/. The studio's own window draws and renders the layers; this file stores, checks and
// imports, and studiobake.go turns rendered planes into a design pack.

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/gif"
	"image/png"
	"io"
	"math"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

const (
	studioFPS          = 12
	studioLayerLimit   = 64
	studioAssetLimit   = 64
	studioProjectLimit = 256 << 10
	studioAssetSide    = 1024
	studioStillSide    = 2048
	studioTextLimit    = 160
	studioPathLimit    = 16 << 10
	studioQMLLimit     = 512 << 10
)

var (
	studioIDPattern      = regexp.MustCompile(`^[0-9a-f]{12}$`)
	studioLibraryPattern = regexp.MustCompile(`^[a-z0-9-]+/[a-z0-9-]+$`)
	studioAssetPattern   = regexp.MustCompile(`^[0-9a-f]{16}\.(png|webp|svg)$`)
	studioLayerIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)
	studioGroupPattern   = regexp.MustCompile(`^[A-Za-z0-9_-]{0,32}$`)
	studioQMLPattern     = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,40}\.qml$`)
	studioVersionPattern = regexp.MustCompile(`^[0-9a-f]{8}$`)
	studioPathPattern    = regexp.MustCompile(`^[Mm][MmLlHhVvCcSsQqTtAaZz0-9eE .,+-]*$`)
	studioFamilyPattern  = regexp.MustCompile(`^[\p{L}\p{N} ._+&'()-]{0,64}$`)
	studioKinds          = map[string]bool{"shape": true, "icon": true, "image": true, "text": true, "path": true, "qml": true}
	studioFills          = map[string]bool{"linear": true, "radial": true}
	studioAligns         = map[string]bool{"": true, "left": true, "center": true, "right": true}
	studioFonts          = map[string]bool{"display": true, "text": true, "mono": true}
	studioBlends         = map[string]bool{"normal": true, "screen": true, "add": true}
	studioPresets        = map[string]bool{"spin": true, "sway": true, "pulse": true, "bob": true, "drift": true, "orbit": true, "wobble": true, "flicker": true, "blink": true, "shimmer": true, "bounce": true, "float": true, "morph": true, "puppet": true}
	studioDefaultPalette = designPalette{Ink: "#f5efe6", Accent: "#ff7a1a", Plate: "#14110f", Rim: "#3a2f27"}
)

type studioProject struct {
	Version int    `json:"version"`
	Name    string `json:"name"`
	// By names the maker of a design that came out of someone's card file. It stays on every copy
	By string `json:"by,omitempty"`
	// From is who passed someone else's design on, in the copy a card file carries and nowhere else
	From   string       `json:"from,omitempty"`
	Loop   float64      `json:"loop"`
	Card   studioCard   `json:"card"`
	Planes studioPlanes `json:"planes"`
	// Face is a QML file of the project's own that draws the whole card on this machine instead
	// of Ryoku's. It never leaves this machine: a design pack holds pictures only
	Face string `json:"face,omitempty"`
	// QML holds the version of each QML file brought in, so an open card draws a new one
	QML    map[string]string      `json:"qml,omitempty"`
	Layers []studioLayer          `json:"layers"`
	Assets map[string]studioAsset `json:"assets,omitempty"`
}
type studioSticker struct {
	Back     bool    `json:"back,omitempty"`
	Hidden   bool    `json:"hidden,omitempty"`
	PinX     float64 `json:"pinX,omitempty"`
	PinY     float64 `json:"pinY,omitempty"`
	PinMoved bool    `json:"pinMoved,omitempty"`
	PinSize  float64 `json:"pinSize,omitempty"`
	PinStyle string  `json:"pinStyle,omitempty"`
	Finish   string  `json:"finish,omitempty"`
	Color    string  `json:"color,omitempty"`
	Enabled  bool    `json:"enabled"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Large    bool    `json:"large"`
	Details  bool    `json:"details"`
}
type studioCard struct {
	Scene   studioScene    `json:"scene"`
	Sticker studioSticker  `json:"sticker"`
	Palette designPalette  `json:"palette"`
	Effects []designEffect `json:"effects"`
	Words   designWords    `json:"words"`
	Badge   studioBadge    `json:"badge"`
}
type studioBadge struct {
	Title  string `json:"title"`
	Kanji  string `json:"kanji"`
	Accent string `json:"accent"`
}
type studioPlanes struct {
	Background struct{}       `json:"background"`
	Frame      struct{}       `json:"frame"`
	Emblem     struct{}       `json:"emblem"`
	Art0       studioArtPlane `json:"art0"`
	Art1       studioArtPlane `json:"art1"`
	Art2       studioArtPlane `json:"art2"`
	Art3       studioArtPlane `json:"art3"`
}
type studioArtPlane struct {
	Depth float64 `json:"depth"`
	Blend string  `json:"blend"`
}
type studioLayer struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Plane    string         `json:"plane"`
	Kind     string         `json:"kind"`
	Src      string         `json:"src"`
	Text     string         `json:"text"`
	Font     string         `json:"font"`
	X        float64        `json:"x"`
	Y        float64        `json:"y"`
	W        float64        `json:"w"`
	H        float64        `json:"h"`
	Rotation float64        `json:"rotation"`
	SkewX    float64        `json:"skewX"`
	FlipX    bool           `json:"flipX"`
	FlipY    bool           `json:"flipY"`
	Opacity  float64        `json:"opacity"`
	Color    string         `json:"color"`
	Outline  studioOutline  `json:"outline"`
	Mirror   bool           `json:"mirror"`
	Visible  bool           `json:"visible"`
	Locked   bool           `json:"locked"`
	Group    string         `json:"group"`
	Motion   []studioMotion `json:"motion"`
	// The pivot defaults to the centre. Zero explicitly anchors a part to its edge.
	PivotX     *float64 `json:"pivotX,omitempty"`
	PivotY     *float64 `json:"pivotY,omitempty"`
	ParentPart string   `json:"parentPart,omitempty"`
	// Fill runs the layer's colour into a second one; Adjust tunes and blurs it; Mask shows a
	// picture through a library shape
	Fill   *studioFill   `json:"fill,omitempty"`
	Shadow *studioShadow `json:"shadow,omitempty"`
	Adjust *studioAdjust `json:"adjust,omitempty"`
	Mask   string        `json:"mask,omitempty"`
	// text: an installed font instead of one of Ryoku's three, and how its letters are set
	Family   string  `json:"family,omitempty"`
	Weight   int     `json:"weight,omitempty"`
	Italic   bool    `json:"italic,omitempty"`
	Align    string  `json:"align,omitempty"`
	Spacing  float64 `json:"spacing,omitempty"`
	TextPath string  `json:"textPath,omitempty"`
	// Bitmap images use nearest-neighbour sampling at any size.
	PixelPerfect bool `json:"pixelPerfect,omitempty"`
	// path: SVG path data in a box of 1000 by 1000, filled, or drawn as a line Stroke wide
	Path   string  `json:"path,omitempty"`
	PathTo string  `json:"pathTo,omitempty"`
	Stroke float64 `json:"stroke,omitempty"`
}
type studioFill struct {
	Kind  string  `json:"kind"`
	Color string  `json:"color"`
	Angle float64 `json:"angle"`
}
type studioShadow struct {
	Color    string  `json:"color"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Blur     float64 `json:"blur"`
	Strength float64 `json:"strength"`
}
type studioAdjust struct {
	Brightness float64 `json:"brightness"`
	Contrast   float64 `json:"contrast"`
	Saturation float64 `json:"saturation"`
	Blur       float64 `json:"blur"`
}
type studioOutline struct {
	Width float64 `json:"width"`
	Color string  `json:"color"`
}
type studioMotion struct {
	Preset string  `json:"preset"`
	Amount float64 `json:"amount"`
	Speed  float64 `json:"speed"`
	Phase  float64 `json:"phase"`
}
type studioAsset struct {
	Width     int   `json:"width"`
	Height    int   `json:"height"`
	Frames    int   `json:"frames"`
	Durations []int `json:"durations"`
}
type studioImported struct {
	Asset string `json:"asset"`
	studioAsset
}
type studioListed struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Updated int64  `json:"updated"`
	Dir     string `json:"dir"`
	Thumb   string `json:"thumb"`
	// Damaged is a design whose project.json does not read: shown, so nobody thinks it is gone
	Damaged bool `json:"damaged,omitempty"`
}

func (p *studioPlanes) art() []*studioArtPlane {
	return []*studioArtPlane{&p.Art0, &p.Art1, &p.Art2, &p.Art3}
}

func studioRoot() string { return filepath.Join(dataHome(), "ryoku", "card-studio", "projects") }

var errStudioGone = errors.New("this project no longer exists")

// studioDir names an existing project's folder; an id is never a path and the folder is never a link
func studioDir(id string) (string, error) {
	if !studioIDPattern.MatchString(id) {
		return "", fmt.Errorf("invalid project id %q", id)
	}
	dir := filepath.Join(studioRoot(), id)
	st, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return "", errStudioGone
	}
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		return "", errors.New("unsafe project folder")
	}
	return dir, nil
}

func studioClamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

func studioClip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func studioNewProject(name string) studioProject {
	p := studioProject{Version: 1, Name: name, Loop: 2, Layers: []studioLayer{}}
	p.Card = studioCard{Palette: studioDefaultPalette, Effects: []designEffect{}, Badge: studioBadge{Accent: studioDefaultPalette.Accent}}
	for i, plane := range p.Planes.art() {
		plane.Depth = float64(i) / 3
		plane.Blend = "normal"
	}
	p.Planes.Art3.Blend = "screen"
	return p
}

// studioValidate checks a project against the schema and normalizes it in place: text cleaned,
// colours lower case, numbers held to their ranges
func studioValidate(p *studioProject, dir string) error {
	if p.Version != 1 {
		return errors.New("unsupported project version")
	}
	if err := designText(&p.Name, 1, 24); err != nil {
		return fmt.Errorf("name: %w", err)
	}
	for _, who := range []*string{&p.By, &p.From} {
		if err := designText(who, 0, 24); err != nil {
			return fmt.Errorf("maker: %w", err)
		}
	}
	if p.Loop < 1-1e-9 || p.Loop > 6+1e-9 {
		return errors.New("the loop must last 1 to 6 seconds")
	}
	p.Loop = studioClamp(p.Loop, 1, 6)
	c := &p.Card
	for _, s := range []*string{&c.Palette.Ink, &c.Palette.Accent, &c.Palette.Plate, &c.Palette.Rim, &c.Badge.Accent} {
		if err := designColor(s); err != nil {
			return err
		}
	}
	if len(c.Effects) > 6 {
		return errors.New("a card can have at most 6 effects")
	}
	seen := map[string]bool{}
	for i := range c.Effects {
		e := &c.Effects[i]
		if !designEffectIDs[e.ID] || seen[e.ID] {
			return fmt.Errorf("invalid or duplicate card effect %q", e.ID)
		}
		seen[e.ID] = true
		if err := designColor(&e.Color); err != nil {
			return err
		}
		e.Strength = designClamp(e.Strength)
		e.Speed = designClamp(e.Speed)
	}
	if c.Effects == nil {
		c.Effects = []designEffect{}
	}
	for _, t := range []struct {
		s    *string
		max  int
		what string
	}{{&c.Words.Tagline, 36, "tagline"}, {&c.Words.Epithet, 12, "epithet"}, {&c.Badge.Title, 12, "badge title"}, {&c.Badge.Kanji, 4, "badge kanji"}} {
		if err := designText(t.s, 0, t.max); err != nil {
			return fmt.Errorf("%s: %w", t.what, err)
		}
	}
	for _, plane := range p.Planes.art() {
		if plane.Blend == "" {
			plane.Blend = "normal"
		}
		if !studioBlends[plane.Blend] {
			return fmt.Errorf("invalid art blend %q", plane.Blend)
		}
		plane.Depth = designClamp(plane.Depth)
	}
	if err := validateSticker(c.Sticker); err != nil {
		return err
	}
	if err := validateStudioScene(c.Scene); err != nil {
		return err
	}
	if c.Scene.LoopMS != 0 || c.Scene.Builtin != "" || c.Scene.Parallax != nil || c.Scene.PinAccent != "" {
		return errors.New("playback and pin metadata belong to a shared print")
	}
	if c.Scene.Sticker != (studioSticker{}) {
		return errors.New("set sticker placement on card.sticker")
	}
	if p.Face != "" && !studioHasQML(dir, p.Face) {
		return fmt.Errorf("card face %q is not in this project; bring it in with studio import", p.Face)
	}
	for name, version := range p.QML {
		if !studioHasQML(dir, name) || !studioVersionPattern.MatchString(version) {
			return fmt.Errorf("unknown QML file %q", name)
		}
	}
	if len(p.Assets) > studioAssetLimit {
		return fmt.Errorf("a project can describe at most %d pictures", studioAssetLimit)
	}
	for name, asset := range p.Assets {
		if !studioAssetPattern.MatchString(name) || !studioHasAsset(dir, name) {
			return fmt.Errorf("unknown picture %q", name)
		}
		if asset.Width < 1 || asset.Height < 1 || asset.Width > studioImportLimit(asset.Frames) || asset.Height > studioImportLimit(asset.Frames) || asset.Frames < 1 || asset.Frames > mediaFrameLimit || len(asset.Durations) != asset.Frames {
			return fmt.Errorf("picture %q has an invalid description", name)
		}
		for _, ms := range asset.Durations {
			// a still's single frame has no duration
			if (asset.Frames > 1 || ms != 0) && (ms < 10 || ms > 10000) {
				return fmt.Errorf("picture %q has an invalid frame duration", name)
			}
		}
	}
	if len(p.Layers) > studioLayerLimit {
		return fmt.Errorf("a project can have at most %d layers", studioLayerLimit)
	}
	ids := map[string]bool{}
	for i := range p.Layers {
		if err := studioValidateLayer(&p.Layers[i], dir); err != nil {
			return fmt.Errorf("layer %d: %w", i+1, err)
		}
		if ids[p.Layers[i].ID] {
			return fmt.Errorf("layer id %q is used twice", p.Layers[i].ID)
		}
		ids[p.Layers[i].ID] = true
	}
	if p.Layers == nil {
		p.Layers = []studioLayer{}
	}
	return studioCheckRig(p.Layers)
}

func studioValidateLayer(l *studioLayer, dir string) error {
	if !studioLayerIDPattern.MatchString(l.ID) || !studioGroupPattern.MatchString(l.Group) {
		return errors.New("invalid layer or group id")
	}
	if _, ok := studioPlaneSizes[l.Plane]; !ok {
		return fmt.Errorf("unknown plane %q", l.Plane)
	}
	if !studioKinds[l.Kind] {
		return fmt.Errorf("unknown layer kind %q", l.Kind)
	}
	if err := designText(&l.Name, 0, 32); err != nil {
		return fmt.Errorf("name: %w", err)
	}
	// each line is cleaned on its own, so line breaks are the only control that stays
	lines := strings.Split(strings.ReplaceAll(l.Text, "\r\n", "\n"), "\n")
	for i := range lines {
		if err := designText(&lines[i], 0, studioTextLimit); err != nil {
			return fmt.Errorf("text: %w", err)
		}
	}
	l.Text = strings.Join(lines, "\n")
	if utf8.RuneCountInString(l.Text) > studioTextLimit {
		return fmt.Errorf("text: length must be 0..%d", studioTextLimit)
	}
	if l.Font == "" {
		l.Font = "display"
	}
	if !studioFonts[l.Font] {
		return fmt.Errorf("unknown font %q", l.Font)
	}
	switch l.Kind {
	case "shape", "icon":
		if !studioLibraryPattern.MatchString(l.Src) {
			return fmt.Errorf("unknown library item %q", l.Src)
		}
	case "image":
		if !studioAssetPattern.MatchString(l.Src) || !studioHasAsset(dir, l.Src) {
			return fmt.Errorf("picture %q is not in this project", l.Src)
		}
	case "text":
		if l.Src != "" {
			return errors.New("a text layer names no source")
		}
	case "path":
		if l.Src != "" {
			return errors.New("a path layer names no source")
		}
		if len(l.Path) > studioPathLimit || !studioPathPattern.MatchString(l.Path) {
			return errors.New("a path needs SVG path data starting with M, up to 16 KB")
		}
	case "qml":
		if !studioHasQML(dir, l.Src) {
			return fmt.Errorf("QML file %q is not in this project; bring it in with studio import", l.Src)
		}
	}
	if l.PathTo != "" && (l.Kind != "path" || !studioMorphContour(l.PathTo) || !studioMorphContour(l.Path) || studioMorphClosed(l.Path) != studioMorphClosed(l.PathTo)) {
		return errors.New("path and pathTo need single SVG contours, both open or both closed, up to 16 KB each")
	}
	if err := studioValidateStyle(l); err != nil {
		return err
	}
	if l.Color != "" || l.Kind != "image" && l.Kind != "qml" {
		if err := designColor(&l.Color); err != nil {
			return err
		}
	}
	if err := designColor(&l.Outline.Color); err != nil {
		return err
	}
	l.X = studioClamp(l.X, -4, 5)
	l.Y = studioClamp(l.Y, -4, 5)
	l.W = studioClamp(l.W, 0.01, 4)
	l.H = studioClamp(l.H, 0.01, 4)
	l.Rotation = studioClamp(l.Rotation, -3600, 3600)
	l.SkewX = studioClamp(l.SkewX, -60, 60)
	l.Opacity = designClamp(l.Opacity)
	l.Outline.Width = studioClamp(l.Outline.Width, 0, 0.2)
	if len(l.Motion) > 3 {
		return errors.New("a layer can have at most 3 motions")
	}
	morph := false
	for i := range l.Motion {
		m := &l.Motion[i]
		if !studioPresets[m.Preset] {
			return fmt.Errorf("unknown motion %q", m.Preset)
		}
		m.Amount = studioClamp(m.Amount, 0, 2)
		if m.Preset == "morph" {
			if l.PathTo == "" || morph {
				return errors.New("use morph once on a path layer with a pathTo target")
			}
			morph = true
			m.Amount = designClamp(m.Amount)
		}
		// whole cycles per loop keep the loop seamless
		m.Speed = studioClamp(math.Round(m.Speed), 1, 4)
		m.Phase = designClamp(m.Phase)
	}
	if l.Motion == nil {
		l.Motion = []studioMotion{}
	}
	return nil
}

// studioValidateStyle checks what a layer wears beyond its colour, and drops what says nothing
func studioValidateStyle(l *studioLayer) error {
	if l.Kind != "path" {
		l.Path, l.Stroke = "", 0
	}
	l.Stroke = studioClamp(l.Stroke, 0, 400)
	if l.Kind != "image" || strings.HasSuffix(l.Src, ".svg") {
		l.PixelPerfect = false
	}
	if l.Kind != "text" {
		l.TextPath = ""
		l.Family, l.Weight, l.Italic, l.Align, l.Spacing = "", 0, false, "", 0
	}
	if l.TextPath != "" && !studioMorphContour(l.TextPath) {
		return errors.New("textPath needs one SVG contour, up to 16 KB")
	}
	if !studioFamilyPattern.MatchString(l.Family) {
		return errors.New("invalid font family name")
	}
	if l.Weight != 0 {
		l.Weight = int(studioClamp(math.Round(float64(l.Weight)/100)*100, 100, 900))
	}
	if !studioAligns[l.Align] {
		return fmt.Errorf("unknown alignment %q", l.Align)
	}
	l.Spacing = studioClamp(l.Spacing, -0.2, 1)
	if l.Mask != "" && !studioLibraryPattern.MatchString(l.Mask) {
		return fmt.Errorf("unknown library shape %q", l.Mask)
	}
	if f := l.Fill; f != nil {
		if !studioFills[f.Kind] {
			return fmt.Errorf("unknown fill %q; use linear or radial", f.Kind)
		}
		if err := designColor(&f.Color); err != nil {
			return err
		}
		f.Angle = studioClamp(f.Angle, -360, 360)
	}
	if s := l.Shadow; s != nil {
		if err := designColor(&s.Color); err != nil {
			return err
		}
		s.X, s.Y = studioClamp(s.X, -0.5, 0.5), studioClamp(s.Y, -0.5, 0.5)
		s.Blur, s.Strength = designClamp(s.Blur), designClamp(s.Strength)
		if s.Strength == 0 {
			l.Shadow = nil
		}
	}
	if a := l.Adjust; a != nil {
		for _, v := range []*float64{&a.Brightness, &a.Contrast, &a.Saturation} {
			*v = studioClamp(*v, -1, 1)
		}
		a.Blur = designClamp(a.Blur)
		if *a == (studioAdjust{}) {
			l.Adjust = nil
		}
	}
	return nil
}

func studioHasQML(dir, name string) bool {
	return studioQMLPattern.MatchString(name) && studioRegular(filepath.Join(dir, "qml", name))
}

func studioHasAsset(dir, name string) bool {
	st, err := os.Lstat(filepath.Join(dir, "assets", name))
	return err == nil && st.Mode().IsRegular()
}

func studioParse(raw []byte) (studioProject, error) {
	var p studioProject
	if len(raw) > studioProjectLimit {
		return p, errors.New("project.json exceeds 256 KB")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return p, fmt.Errorf("project.json: %w", err)
	}
	if dec.More() {
		return p, errors.New("project.json: trailing data")
	}
	return p, nil
}

func studioDecode(raw []byte, dir string) (studioProject, error) {
	p, err := studioParse(raw)
	if err != nil {
		return p, err
	}
	return p, studioValidate(&p, dir)
}

func studioLoad(id string) (studioProject, string, error) {
	p, dir, _, err := studioLoadRevision(id)
	return p, dir, err
}

func studioLoadRevision(id string) (studioProject, string, string, error) {
	dir, err := studioDir(id)
	if err != nil {
		return studioProject{}, "", "", err
	}
	raw, err := readBoundedFile(filepath.Join(dir, "project.json"), studioProjectLimit)
	if err != nil {
		return studioProject{}, "", "", err
	}
	p, err := studioDecode(raw, dir)
	return p, dir, fmt.Sprintf("%x", md5.Sum(raw)), err
}

func studioWrite(dir string, p studioProject) error {
	_, err := studioWriteDigest(dir, p)
	return err
}

func studioWriteDigest(dir string, p studioProject) (string, error) {
	if err := studioValidate(&p, dir); err != nil {
		return "", err
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	if len(raw) > studioProjectLimit {
		return "", errors.New("project.json exceeds 256 KB")
	}
	if err := atomicWrite(filepath.Join(dir, "project.json"), raw, 0o600); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", md5.Sum(raw)), nil
}

// the first name in a project.json, as the design's own is
var studioNamePattern = regexp.MustCompile(`"name"\s*:\s*("(?:[^"\\]|\\.)*")`)

func studioList() ([]studioListed, error) {
	out := []studioListed{}
	entries, err := os.ReadDir(studioRoot())
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !entry.IsDir() || !studioIDPattern.MatchString(entry.Name()) {
			continue
		}
		dir := filepath.Join(studioRoot(), entry.Name())
		path := filepath.Join(dir, "project.json")
		st, err := os.Lstat(path)
		if err != nil {
			continue
		}
		raw, err := readBoundedFile(path, studioProjectLimit)
		var head struct {
			Name string `json:"name"`
		}
		damaged := err != nil || json.Unmarshal(raw, &head) != nil
		if damaged {
			// the name stands near the start of the file, so a cut one mostly still has it
			if m := studioNamePattern.FindSubmatch(raw); m != nil {
				_ = json.Unmarshal(m[1], &head.Name)
			}
		}
		item := studioListed{ID: entry.Name(), Name: head.Name, Updated: st.ModTime().Unix(), Dir: dir, Damaged: damaged}
		if thumb := filepath.Join(dir, "thumb.png"); studioRegular(thumb) {
			item.Thumb = thumb
		}
		out = append(out, item)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Damaged != out[j].Damaged {
			return out[j].Damaged
		}
		if out[i].Updated != out[j].Updated {
			return out[i].Updated > out[j].Updated
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func studioRegular(path string) bool {
	st, err := os.Lstat(path)
	return err == nil && st.Mode().IsRegular()
}

func studioNewID() (string, error) {
	for range 8 {
		b := make([]byte, 6)
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
		id := hex.EncodeToString(b)
		if _, err := os.Lstat(filepath.Join(studioRoot(), id)); os.IsNotExist(err) {
			return id, nil
		}
	}
	return "", errors.New("no free project id")
}

func studioMakeRoot() error {
	root := studioRoot()
	if err := os.MkdirAll(root, 0o700); err != nil {
		return err
	}
	if st, err := os.Lstat(root); err != nil || !st.IsDir() {
		return errors.New("unsafe card studio folder")
	}
	return nil
}

// studioInstall lays a project folder built in a temporary folder at its id, so a project is
// either whole or absent
func studioInstall(build func(tmp string) error) (string, string, error) {
	if err := studioMakeRoot(); err != nil {
		return "", "", err
	}
	tmp, err := os.MkdirTemp(studioRoot(), ".new-")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(tmp)
	if err = os.Mkdir(filepath.Join(tmp, "assets"), 0o700); err != nil {
		return "", "", err
	}
	if err = build(tmp); err != nil {
		return "", "", err
	}
	id, err := studioNewID()
	if err != nil {
		return "", "", err
	}
	dir := filepath.Join(studioRoot(), id)
	return id, dir, os.Rename(tmp, dir)
}

func studioCreate(name, template string, fromWorn bool) (string, string, error) {
	id, dir, _, err := studioCreateFrom(name, template, fromWorn, "")
	return id, dir, err
}

// studioCreateFrom takes the picture in before the design exists, so a file that cannot be read
// leaves none behind. A drawing is only tried: it goes in as a paste, like every SVG
func studioCreateFrom(name, template string, fromWorn bool, picture string) (string, string, *studioImported, error) {
	p := studioNewProject("Untitled")
	if template != "" {
		made, err := studioReadTemplate(template)
		if err != nil {
			return "", "", nil, err
		}
		p = made
	}
	if name != "" {
		p.Name = name
	}
	if fromWorn {
		studioSeed(&p)
	} else if p.Card.Words == (designWords{}) {
		studioSeedWords(&p)
	}
	var got *studioImported
	id, dir, err := studioInstall(func(tmp string) error {
		if err := studioWrite(tmp, p); err != nil || picture == "" {
			return err
		}
		if strings.EqualFold(filepath.Ext(picture), ".svg") {
			raw, err := readBoundedFile(picture, studioPasteLimit)
			if err == nil {
				out := studioPasteResult{Assets: map[string]studioAsset{}}
				err = studioPasteInto(&out, tmp, studioPasteBoxFor("background"), "background", "picture", string(raw))
			}
			return err
		}
		in, err := studioImportInto(tmp, picture)
		got = &in
		return err
	})
	return id, dir, got, err
}

// studioSeed starts a project from the card as it is worn: the worn design's palette, effects,
// words and badge, else the profile's own words on Ryoku's colours
func studioSeed(p *studioProject) {
	if worn, err := designWorn(); err == nil && worn != nil {
		s := worn.Spec
		p.Card.Palette = s.Card.Palette
		p.Card.Effects = append([]designEffect{}, s.Card.Effects...)
		p.Card.Words = s.Card.Words
		p.Card.Badge = studioBadge{Title: s.Badge.Title, Kanji: s.Badge.Kanji, Accent: s.Badge.Accent}
		return
	}
	studioSeedWords(p)
}

// studioSeedWords gives the card the line and the big word it already has on Home
func studioSeedWords(p *studioProject) {
	p.Card.Words = designWords{Tagline: "For the sake of power and beauty.", Epithet: "Ryoku"}
	raw, err := readProfileFile(profileConfigPath(), maxProfileBytes)
	if err != nil {
		return
	}
	var profile struct {
		Text struct {
			Tagline  string   `json:"tagline"`
			Epithets []string `json:"epithets"`
		} `json:"text"`
	}
	if json.Unmarshal(raw, &profile) != nil {
		return
	}
	if line := studioClip(cleanCardText(profile.Text.Tagline), 36); line != "" {
		p.Card.Words.Tagline = line
	}
	if len(profile.Text.Epithets) > 0 {
		p.Card.Words.Epithet = studioClip(cleanCardText(profile.Text.Epithets[0]), 12)
	}
}

func studioRename(id, name string) error {
	_, err := studioEdit(id, func(doc map[string]any, _ string) error {
		doc["name"] = name
		return nil
	})
	return err
}

func studioDuplicate(id string) (string, error) {
	p, dir, err := studioLoad(id)
	if err != nil {
		return "", err
	}
	p.Name = studioClip(p.Name, 19) + " copy"
	newID, _, err := studioInstall(func(tmp string) error {
		if err := studioCopyFiles(dir, tmp, nil); err != nil {
			return err
		}
		return studioWrite(tmp, p)
	})
	return newID, err
}

// studioCopyFiles copies a project's files. With lost, a file that cannot be
// copied is named there and left out, so a recovered draft keeps the rest.
func studioCopyFiles(dir, tmp string, lost func(name string)) error {
	keepUpTo := func(src, dst string, limit int64) error {
		err := studioCopy(src, dst, limit)
		if err != nil && lost != nil {
			lost(filepath.Base(src))
			return os.RemoveAll(dst)
		}
		return err
	}
	keep := func(src, dst string) error { return keepUpTo(src, dst, maxPictureBytes) }
	entries, err := os.ReadDir(filepath.Join(dir, "assets"))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !studioAssetPattern.MatchString(entry.Name()) {
			continue
		}
		if err = keep(filepath.Join(dir, "assets", entry.Name()), filepath.Join(tmp, "assets", entry.Name())); err != nil {
			return err
		}
	}
	if music := filepath.Join(dir, "music.opus"); studioRegular(music) {
		if err = keepUpTo(music, filepath.Join(tmp, "music.opus"), maxMusicBytes); err != nil {
			return err
		}
	}
	if err = duplicateStudioVideo(dir, tmp); err != nil && lost != nil {
		lost("video")
		err = os.RemoveAll(filepath.Join(tmp, "video"))
	}
	if err != nil {
		return err
	}
	if thumb := filepath.Join(dir, "thumb.png"); studioRegular(thumb) {
		if err := keep(thumb, filepath.Join(tmp, "thumb.png")); err != nil {
			return err
		}
	}
	return studioCopyQML(dir, tmp, keep)
}

// studioCopyQML keeps the project's own QML and the plain files beside it, one folder deep
func studioCopyQML(src, dst string, keep func(src, dst string) error) error {
	entries, err := os.ReadDir(filepath.Join(src, "qml"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Join(dst, "qml"), 0o700); err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		if err = keep(filepath.Join(src, "qml", entry.Name()), filepath.Join(dst, "qml", entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

func studioCopy(src, dst string, limit int64) error {
	raw, err := readBoundedFile(src, limit)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, raw, 0o600)
}

// studioDiscard moves a folder aside before removing it, so nothing reads a half-deleted one
func studioDiscard(path string) error {
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return nil
	}
	trash, err := os.MkdirTemp(filepath.Dir(path), ".trash-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(trash)
	return os.Rename(path, filepath.Join(trash, filepath.Base(path)))
}

// studioTrash moves a design to the desktop's Trash, named after the design. Restored there, it
// lands at its own path again and is back in the list.
func studioTrash(dir string) error {
	var head struct {
		Name string `json:"name"`
	}
	if raw, err := readBoundedFile(filepath.Join(dir, "project.json"), studioProjectLimit); err == nil {
		_ = json.Unmarshal(raw, &head)
	}
	base := strings.TrimLeft(strings.TrimSpace(strings.ReplaceAll(head.Name, "/", "_")), ".")
	if base == "" {
		base = filepath.Base(dir)
	}
	root := filepath.Join(dataHome(), "Trash")
	for _, sub := range []string{"info", "files"} {
		if err := os.MkdirAll(filepath.Join(root, sub), 0o700); err != nil {
			return err
		}
	}
	text := fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n", (&url.URL{Path: dir}).EscapedPath(), time.Now().Format("2006-01-02T15:04:05"))
	for n := 1; n <= 10000; n++ {
		name := base
		if n > 1 {
			name = fmt.Sprintf("%s %d", base, n)
		}
		info, file := filepath.Join(root, "info", name+".trashinfo"), filepath.Join(root, "files", name)
		if _, err := os.Lstat(file); err == nil {
			continue
		}
		f, err := os.OpenFile(info, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		_, err = f.WriteString(text)
		if closed := f.Close(); err == nil {
			err = closed
		}
		if err == nil {
			err = os.Rename(dir, file)
		}
		// designs kept on another disk than the Trash: copied whole first, removed only then
		if errors.Is(err, syscall.EXDEV) {
			if err = os.CopyFS(file, os.DirFS(dir)); err == nil {
				return os.RemoveAll(dir)
			}
			os.RemoveAll(file)
		}
		if err != nil {
			os.Remove(info)
		}
		return err
	}
	return errors.New("the Trash has no free name for this design")
}

func studioDelete(id string) error {
	dir, err := studioDir(id)
	if err != nil {
		return err
	}
	// the music lock is its own; taking it inside the save lock would wait forever
	if _, err = runStudioMusic([]string{"cancel", id}); err != nil {
		return err
	}
	if err = studioDiscard(videoPreviewDir(id)); err != nil {
		return err
	}
	lock, err := studioLock(dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	return studioTrash(dir)
}

var errStudioNotPicture = errors.New("Pick a picture or a GIF")

// studioImportFile passes the file through the media sandbox once, then works only on the sandbox's
// canonical output: it plays every frame onto a full canvas, scales it to the Studio limit, and keeps
// a still as PNG and an animation as lossless animated WebP, named by their content
func studioImportFile(id, path string) (studioImported, error) {
	dir, err := studioDir(id)
	if err != nil {
		return studioImported{}, err
	}
	return studioImportInto(dir, path)
}

func studioImportInto(dir, path string) (got studioImported, err error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".ase", ".aseprite":
		got, err = studioImportAse(dir, path)
	default:
		var raw []byte
		if raw, err = readOwnPicture(path); err == nil {
			got, err = studioImportBytes(dir, raw)
		}
	}
	return got, err
}

func studioImport(id, path string) (studioImported, error) {
	got, err := studioImportFile(id, path)
	if err != nil {
		return got, err
	}
	// the project describes every picture it holds, so a layer can name this one from now on
	_, err = studioEdit(id, func(doc map[string]any, _ string) error {
		studioKeep(doc, map[string]studioAsset{got.Asset: got.studioAsset})
		return nil
	})
	return got, err
}

// studioImportQML lays a QML file of the reader's own in the project, where a qml layer or the
// card's face names it. It runs on this machine with the reader's own rights, like any program
// of theirs, so nothing but this command ever brings one in
func studioImportQML(id, path string) (map[string]string, error) {
	name := filepath.Base(path)
	if !studioQMLPattern.MatchString(name) {
		return nil, errors.New("name the QML file with letters and digits, starting with a letter, as in Rain.qml")
	}
	raw, err := readBoundedFile(path, studioQMLLimit)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	version := hex.EncodeToString(sum[:4])
	dir, err := studioDir(id)
	if err != nil {
		return nil, err
	}
	lock, err := studioLock(dir)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	p, _, base, err := studioLoadRevision(id)
	if err != nil {
		return nil, err
	}
	if err := atomicWrite(filepath.Join(dir, "qml", name), raw, 0o600); err != nil {
		return nil, err
	}
	if p.QML == nil {
		p.QML = map[string]string{}
	}
	p.QML[name] = version
	digest, err := studioWriteDigest(dir, p)
	return map[string]string{"qml": name, "version": version, "base": base, "md5": digest}, err
}

func studioImportBytes(dir string, raw []byte) (studioImported, error) {
	var out studioImported
	kind, err := sniffPicture(raw)
	if err != nil || kind.video {
		return out, errStudioNotPicture
	}
	ctx, cancel := context.WithTimeout(context.Background(), mediaDeadline)
	defer cancel()
	media, err := inspectMedia(ctx, raw, false)
	if err != nil {
		return out, err
	}
	scratch, err := os.MkdirTemp("", "ryoku-studio-import-")
	if err != nil {
		return out, err
	}
	defer os.RemoveAll(scratch)
	w, h := studioFit(media.Width, media.Height, studioImportLimit(media.Frames))
	var files []string
	var durations []int
	var still *image.NRGBA
	emit := func(frame *image.NRGBA, ms int) error {
		scaled := studioScale(frame, w, h)
		if media.Frames == 1 {
			still = scaled
			return nil
		}
		file := filepath.Join(scratch, fmt.Sprintf("%04d.png", len(files)))
		if err := studioWritePNG(file, scaled, png.BestSpeed); err != nil {
			return err
		}
		files = append(files, file)
		// browsers play a near-zero delay as 100 ms, and so does the card
		if ms < 20 {
			ms = 100
		}
		durations = append(durations, min(ms, 10000))
		return nil
	}
	switch {
	case media.Frames == 1:
		img, e := decodePictureLocal(media.Poster)
		if e != nil {
			return out, e
		}
		err = emit(studioNRGBA(img), 0)
	case media.Extension == "gif":
		err = studioGIFFrames(media.Data, emit)
	case media.Extension == "webp":
		err = studioWebPFrames(ctx, media.Data, scratch, emit)
	default:
		err = errStudioNotPicture
	}
	if err != nil {
		return out, err
	}
	var data []byte
	ext := "png"
	if still != nil {
		data, err = studioPNG(still, png.DefaultCompression)
		out.studioAsset = studioAsset{Width: w, Height: h, Frames: 1, Durations: []int{0}}
	} else {
		ext = "webp"
		data, err = studioAnimatedWebP(ctx, files, durations, filepath.Join(scratch, "out.webp"), maxPictureBytes, false)
		if err == nil {
			out.studioAsset, err = studioWebPAsset(data)
		}
	}
	if err != nil {
		return out, err
	}
	out.Asset, err = studioKeepAsset(dir, data, ext)
	return out, err
}

// studioKeepAsset stores a picture in the project under the name of its content
func studioKeepAsset(dir string, data []byte, ext string) (string, error) {
	sum := sha256.Sum256(data)
	name := hex.EncodeToString(sum[:8]) + "." + ext
	target := filepath.Join(dir, "assets", name)
	if studioRegular(target) {
		return name, nil
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return "", err
	}
	return name, atomicWrite(target, data, 0o600)
}

func studioImportLimit(frames int) int {
	if frames == 1 {
		return studioStillSide
	}
	return studioAssetSide
}

func studioFit(w, h, side int) (int, int) {
	if w <= side && h <= side {
		return w, h
	}
	if w >= h {
		return side, max(1, int(math.Round(float64(h)*float64(side)/float64(w))))
	}
	return max(1, int(math.Round(float64(w)*float64(side)/float64(h)))), side
}

func studioNRGBA(img image.Image) *image.NRGBA {
	if n, ok := img.(*image.NRGBA); ok && n.Rect.Min == (image.Point{}) {
		return n
	}
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Rect, img, b.Min, draw.Src)
	return out
}

// studioScale shrinks by averaging every source pixel a target pixel covers, weighting colour
// by alpha so transparent edges don't darken
func studioScale(src *image.NRGBA, w, h int) *image.NRGBA {
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	if sw == w && sh == h {
		return src
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		y0 := y * sh / h
		y1 := max((y+1)*sh/h, y0+1)
		for x := range w {
			x0 := x * sw / w
			x1 := max((x+1)*sw/w, x0+1)
			var r, g, b, a, n uint64
			for sy := y0; sy < y1; sy++ {
				i := src.PixOffset(src.Rect.Min.X+x0, src.Rect.Min.Y+sy)
				for sx := x0; sx < x1; sx++ {
					pa := uint64(src.Pix[i+3])
					r += uint64(src.Pix[i]) * pa
					g += uint64(src.Pix[i+1]) * pa
					b += uint64(src.Pix[i+2]) * pa
					a += pa
					n++
					i += 4
				}
			}
			if a == 0 {
				continue
			}
			o := dst.PixOffset(x, y)
			dst.Pix[o] = uint8(r / a)
			dst.Pix[o+1] = uint8(g / a)
			dst.Pix[o+2] = uint8(b / a)
			dst.Pix[o+3] = uint8(a / n)
		}
	}
	return dst
}

func studioPNG(img image.Image, level png.CompressionLevel) ([]byte, error) {
	var b mediaBuffer
	err := (&png.Encoder{CompressionLevel: level}).Encode(&b, img)
	return b.Bytes(), err
}

func studioWritePNG(path string, img image.Image, level png.CompressionLevel) error {
	raw, err := studioPNG(img, level)
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

// studioGIFFrames plays the sandbox's canonical GIF frame by frame onto one canvas
func studioGIFFrames(data []byte, emit func(*image.NRGBA, int) error) error {
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		return err
	}
	canvas := image.NewNRGBA(image.Rect(0, 0, g.Config.Width, g.Config.Height))
	for i, frame := range g.Image {
		var saved []byte
		disposal := byte(0)
		if i < len(g.Disposal) {
			disposal = g.Disposal[i]
		}
		if disposal == gif.DisposalPrevious {
			saved = append([]byte(nil), canvas.Pix...)
		}
		draw.Draw(canvas, frame.Bounds(), frame, frame.Bounds().Min, draw.Over)
		if err = emit(canvas, g.Delay[i]*10); err != nil {
			return err
		}
		switch disposal {
		case gif.DisposalBackground:
			draw.Draw(canvas, frame.Bounds(), image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			copy(canvas.Pix, saved)
		}
	}
	return nil
}

// studioWebPFrames plays the sandbox's canonical WebP frame by frame onto one canvas. Its frames
// are the sandbox's own lossless re-encodes, the same bytes Qt decodes when the card shows them.
func studioWebPFrames(ctx context.Context, data []byte, scratch string, emit func(*image.NRGBA, int) error) error {
	info, err := parseWebP(data)
	if err != nil {
		return err
	}
	chunks, err := webpChunks(data[12:])
	if err != nil {
		return err
	}
	tool, err := exec.LookPath("dwebp")
	if err != nil {
		return errors.New("Card Studio needs dwebp; update Ryoku")
	}
	canvas := image.NewNRGBA(image.Rect(0, 0, info.Width, info.Height))
	index := 0
	for _, c := range chunks {
		if c.kind != "ANMF" {
			continue
		}
		rect := info.Frames[index]
		index++
		src, dst := filepath.Join(scratch, "frame.webp"), filepath.Join(scratch, "frame.png")
		if err = os.WriteFile(src, webpContainer(append(webpExtended(rect.Dx(), rect.Dy(), 0x10), c.body[16:]...)), 0o600); err != nil {
			return err
		}
		if msg, e := exec.CommandContext(ctx, tool, "-quiet", src, "-o", dst).CombinedOutput(); e != nil {
			return fmt.Errorf("dwebp: %v: %s", e, bytes.TrimSpace(msg))
		}
		raw, err := readBoundedFile(dst, mediaOutputLimit)
		if err != nil {
			return err
		}
		img, err := decodePictureLocal(raw)
		if err != nil {
			return err
		}
		if img.Bounds().Dx() != rect.Dx() || img.Bounds().Dy() != rect.Dy() {
			return errors.New("WebP frame changed size")
		}
		op := draw.Over
		if c.body[15]&2 != 0 {
			op = draw.Src
		}
		draw.Draw(canvas, rect, img, img.Bounds().Min, op)
		if err = emit(canvas, webp24(c.body[12:15])); err != nil {
			return err
		}
		if c.body[15]&1 != 0 {
			draw.Draw(canvas, rect, image.Transparent, image.Point{}, draw.Src)
		}
	}
	return nil
}

// studioAnimatedWebP encodes our own PNG frames as one animated WebP, lossless unless lossy is
// set (a long loop of a whole card would not fit a picture otherwise); img2webp also
// stores only what changed between frames and merges frames that repeat
func studioAnimatedWebP(ctx context.Context, files []string, durations []int, out string, limit int64, lossy bool) ([]byte, error) {
	tool, err := exec.LookPath("img2webp")
	if err != nil {
		return nil, errors.New("Card Studio needs img2webp; update Ryoku")
	}
	args := []string{"-loop", "0", "-lossless"}
	if lossy {
		args = []string{"-loop", "0", "-lossy", "-q", "85"}
	}
	for i, file := range files {
		args = append(args, "-d", strconv.Itoa(durations[i]), file)
	}
	args = append(args, "-o", out)
	if msg, e := exec.CommandContext(ctx, tool, args...).CombinedOutput(); e != nil {
		return nil, fmt.Errorf("img2webp: %v: %s", e, bytes.TrimSpace(msg))
	}
	data, err := readBoundedFile(out, limit)
	if err != nil {
		return nil, err
	}
	// img2webp writes an opaque white background colour; a viewer that clears to it shows white
	// where the frames are clear. Transparent black is what a plane means.
	if i := bytes.Index(data[:min(len(data), 64)], []byte("ANIM")); i >= 0 && i+12 <= len(data) {
		copy(data[i+8:i+12], []byte{0, 0, 0, 0})
	}
	if _, err = parseWebP(data); err != nil {
		return nil, err
	}
	return data, nil
}

// studioWebPAsset describes an animated WebP from its own chunks: frames and their durations
func studioWebPAsset(data []byte) (studioAsset, error) {
	info, err := parseWebP(data)
	if err != nil {
		return studioAsset{}, err
	}
	a := studioAsset{Width: info.Width, Height: info.Height, Durations: []int{}}
	chunks, _ := webpChunks(data[12:])
	for _, c := range chunks {
		if c.kind == "ANMF" {
			a.Durations = append(a.Durations, webp24(c.body[12:15]))
		}
	}
	a.Frames = len(a.Durations)
	if a.Frames == 0 {
		a.Frames, a.Durations = 1, []int{0}
	}
	return a, nil
}

func runStudio(args []string) error {
	// the MCP session owns stdout until stdin closes, so it prints no answer of its own
	if len(args) > 0 && args[0] == "mcp" {
		return runStudioMCP(args[1:], os.Stdin, os.Stdout)
	}
	out, err := studioCommand(args, os.Stdin)
	enc := json.NewEncoder(os.Stdout)
	if err != nil {
		answer := map[string]string{"error": err.Error()}
		if disk, ok := err.(studioConflict); ok {
			answer["md5"] = disk.md5
		}
		_ = enc.Encode(answer)
		return err
	}
	if text, ok := out.(studioText); ok {
		fmt.Println(strings.TrimSpace(string(text)))
		return nil
	}
	return enc.Encode(out)
}

func studioCommand(args []string, stdin io.Reader) (any, error) {
	if len(args) == 0 {
		args = []string{"help"}
	}
	need := func(n int, usage string) error {
		if len(args) != n {
			return errors.New("usage: studio " + usage)
		}
		return nil
	}
	ok := map[string]bool{"ok": true}
	switch args[0] {
	case "card-file":
		if err := need(3, "card-file <project> <out.ryocard>"); err != nil {
			return nil, err
		}
		var reply bytes.Buffer
		err := studioCardFile(args[1], args[2], &reply)
		if reply.Len() > 0 {
			// a card that failed its checks answers with the rows, so the person sees why
			return json.RawMessage(bytes.TrimSpace(reply.Bytes())), nil
		}
		return nil, err
	case "video":
		return runStudioVideo(args[1:])
	case "music":
		return runStudioMusic(args[1:])
	case "list":
		if err := need(1, "list"); err != nil {
			return nil, err
		}
		return studioList()
	case "create":
		fs := flag.NewFlagSet("studio create", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		name := fs.String("name", "", "")
		fromWorn := fs.Bool("from-worn", false, "")
		template := fs.String("template", "", "")
		picture := fs.String("picture", "", "")
		if err := fs.Parse(args[1:]); err != nil {
			return nil, err
		}
		if fs.NArg() != 0 || *fromWorn && *template != "" {
			return nil, errors.New("usage: studio create [--name N] [--template T | --from-worn] [--picture FILE]")
		}
		id, dir, in, err := studioCreateFrom(*name, *template, *fromWorn, *picture)
		if err != nil {
			return nil, err
		}
		if in != nil {
			return map[string]any{"id": id, "dir": dir, "picture": *in}, nil
		}
		return map[string]any{"id": id, "dir": dir}, nil
	case "load":
		if len(args) == 3 && args[2] == "--with-base" {
			p, _, digest, err := studioLoadRevision(args[1])
			return map[string]any{"project": p, "md5": digest}, err
		}
		if err := need(2, "load <id> [--with-base]"); err != nil {
			return nil, err
		}
		p, _, err := studioLoad(args[1])
		return p, err
	case "save", "validate":
		return studioSave(args, stdin)
	case "rename":
		if err := need(3, "rename <id> <name>"); err != nil {
			return nil, err
		}
		return ok, studioRename(args[1], args[2])
	case "duplicate":
		if err := need(2, "duplicate <id>"); err != nil {
			return nil, err
		}
		id, err := studioDuplicate(args[1])
		return map[string]string{"id": id}, err
	case "rescue":
		if err := need(3, "rescue <id> <name>"); err != nil {
			return nil, err
		}
		return studioRescue(args[1], args[2])
	case "delete":
		if err := need(2, "delete <id>"); err != nil {
			return nil, err
		}
		return ok, studioDelete(args[1])
	case "import":
		fileOnly := len(args) == 4 && args[3] == "--file-only"
		if len(args) != 3 && !fileOnly {
			return nil, errors.New("usage: studio import <id> <file> [--file-only]")
		}
		switch strings.ToLower(filepath.Ext(args[2])) {
		case ".qml":
			if fileOnly {
				return nil, errStudioNotPicture
			}
			return studioImportQML(args[1], args[2])
		case ".svg":
			// File-only callers save the project themselves, so paste must not write it.
			add := " --add"
			if fileOnly {
				add = ""
			}
			return nil, fmt.Errorf("an SVG goes in with: ryoku-hub studio paste %s%s < %s", args[1], add, args[2])
		}
		if fileOnly {
			return studioImportFile(args[1], args[2])
		}
		return studioImport(args[1], args[2])
	case "paste":
		if len(args) < 2 {
			return nil, errors.New("usage: studio paste <id> [--plane NAME] [--mode auto|layers|picture] [--add]")
		}
		fs := flag.NewFlagSet("studio paste", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		plane := fs.String("plane", "art0", "")
		mode := fs.String("mode", "auto", "")
		add := fs.Bool("add", false, "")
		if err := fs.Parse(args[2:]); err != nil {
			return nil, err
		}
		if fs.NArg() != 0 {
			return nil, errors.New("usage: studio paste <id> [--plane NAME] [--mode auto|layers|picture] [--add]")
		}
		got, err := studioPaste(args[1], *plane, *mode, stdin)
		if err == nil && *add {
			err = studioPasteKeep(args[1], &got)
		}
		return got, err
	case "frames":
		if err := need(2, "frames <id>"); err != nil {
			return nil, err
		}
		dir, err := studioFrames(args[1])
		return map[string]string{"dir": dir}, err
	case "bake":
		if err := need(2, "bake <id>"); err != nil {
			return nil, err
		}
		return studioBake(args[1])
	}
	return studioCLI(args, stdin)
}
