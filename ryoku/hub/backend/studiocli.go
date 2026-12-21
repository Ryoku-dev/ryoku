package main

// Card Studio without its window: every command a person at a terminal or an agent needs to
// design a card. studio.go keeps the ones the window itself calls.

import (
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

//go:embed studioguide/*.md
var studioGuides embed.FS

var studioGuideOrder = []string{"start", "interactive", "agent", "layers", "motion", "qml", "share", "submit", "card"}

const studioUsage = `Card Studio: design the system card. Answers are JSON; a failed command answers {"error": "..."}.

  ryoku-hub studio guide [start|interactive|agent|layers|motion|qml|share|submit|card]   how to use all of this
  ryoku-hub studio schema                        every setting, its range and its choices
  ryoku-hub studio mcp [--project ID] [--private] [--scope card|selection|ask] [--selected id,id]   serve these as tools over MCP on stdio

Designs
  ryoku-hub studio list
  ryoku-hub studio templates
  ryoku-hub studio create [--name N] [--template T | --from-worn]
  ryoku-hub studio export-project <id> <file.ryokuproject>     save editable layers and art, without QML
  ryoku-hub studio import-project <file.ryokuproject>          open a new editable copy
  ryoku-hub studio load <id> [--with-base]
  ryoku-hub studio duplicate|delete <id>
  ryoku-hub studio rename <id> <name>
  ryoku-hub studio save <id> [--base md5] < project.json   refuse a changed base
  ryoku-hub studio save <id> --copy [--name N] < project.json   recover a draft with its assets

Settings and layers
  ryoku-hub studio get <id> [path]               as in card.palette.ink or layers.l5f32.x
  ryoku-hub studio set <id> <path>=<value>...
  ryoku-hub studio unset <id> <path>
  ryoku-hub studio library [--search WORDS] [--category C] [--animated] [--limit N]
  ryoku-hub studio add <id> shape|icon|image|text|path|qml [key=value...]
  ryoku-hub studio update <id> <layer,layer|all> key=value...
  ryoku-hub studio remove <id> <layer,layer|all>
  ryoku-hub studio order <id> <layer> front|back|forward|backward
  ryoku-hub studio import <id> <picture or .qml file> [--file-only]   file only for pictures
  ryoku-hub studio video inspect <id> <local-video>           prepare a private preview, up to 60 seconds
  ryoku-hub studio video set <id> <poster-ms> <revision>      use this video and cover frame
  ryoku-hub studio video get <id>                             read its dimensions, sound and size
  ryoku-hub studio video remove|cancel <id> <revision>        restore the design or discard a preview
  ryoku-hub studio music inspect <id> <local-song>            preview the waveform privately
  ryoku-hub studio music set <id> <start-ms> <length-ms> [revision]   attach a 5 to 60 second clip
  ryoku-hub studio music get <id>                             read a saved clip
  ryoku-hub studio music remove|cancel <id> [revision]        remove a clip or discard a preview
  ryoku-hub studio depth install | <id> <layer> cutout|map|parallax|lasso [x,y,1 x,y,0 ...] [--patch]
  ryoku-hub studio cloud <id> <points.ply> [--patch]   import up to 4096 XYZ or XYZRGB points
  ryoku-hub studio paste <id> --add [--plane NAME] [--mode auto|layers|picture] < pasted text

Look and use
  ryoku-hub studio check <id>                    can it be submitted, and what to change
  ryoku-hub studio render <id> <file.png|file.gif|file.webp|file.ryokucard> [--at SECONDS] [--front] [--plane NAME|sticker] [--base md5] [--copy]
  ryoku-hub studio render <id> <file.png|file.gif> --linked   upload the playable Free canvas scene
  ryoku-hub studio render <id> <file.webp> [--plane NAME] [--base md5]   one loop of the face (or one plane) as a lossy animated WebP
  ryoku-hub studio wear <id>                     this machine's card draws the design, live
  ryoku-hub studio unwear
  ryoku-hub studio worn
  ryoku-hub studio open <id> [section]           open it in Card Studio
  ryoku-hub studio pack <id>                     the design pack a submission sends
  ryoku-hub studio submit <id>                   pack it and open Submit, where a person confirms`

func studioCLI(args []string, stdin io.Reader) (any, error) {
	ok := map[string]bool{"ok": true}
	usage := func(text string) (any, error) { return nil, errors.New("usage: ryoku-hub studio " + text) }
	rest := args[1:]
	switch args[0] {
	case "help", "--help", "-h":
		return studioText(studioUsage), nil
	case "export-project":
		if len(rest) != 2 {
			return usage("export-project <id> <file.ryokuproject>")
		}
		return studioExportProject(rest[0], rest[1])
	case "import-project":
		if len(rest) != 1 {
			return usage("import-project <file.ryokuproject>")
		}
		return studioImportProject(rest[0])
	case "cloud":
		patch := len(rest) == 3 && rest[2] == "--patch"
		if len(rest) != 2 && !patch {
			return usage("cloud <id> <points.ply> [--patch]")
		}
		return studioCloud(rest[0], rest[1], patch)
	case "depth":
		return studioDepth(rest)
	case "guide":
		topic := studioGuideOrder[0]
		if len(rest) > 0 {
			topic = rest[0]
		}
		text, err := studioGuides.ReadFile("studioguide/" + topic + ".md")
		if err != nil || len(rest) > 1 {
			return usage("guide [" + strings.Join(studioGuideOrder, "|") + "]")
		}
		return studioText(text), nil
	case "schema":
		return studioSchema(), nil
	case "templates":
		return studioTemplates()
	case "library":
		return studioLibraryCommand(rest)
	case "get":
		if len(rest) < 1 || len(rest) > 2 {
			return usage("get <id> [path]")
		}
		return studioGet(rest[0], strings.Join(rest[1:], ""))
	case "set":
		if len(rest) == 3 && !strings.Contains(rest[1], "=") {
			rest = []string{rest[0], rest[1] + "=" + rest[2]}
		}
		if len(rest) < 2 {
			return usage("set <id> <path>=<value>...")
		}
		_, err := studioEdit(rest[0], func(doc map[string]any, _ string) error {
			for _, pair := range rest[1:] {
				path, value, ok := strings.Cut(pair, "=")
				if !ok || path == "" {
					return fmt.Errorf("%q: write settings as path=value, as in card.palette.ink=#f5efe6", pair)
				}
				if err := studioPut(doc, path, value); err != nil {
					return err
				}
			}
			return studioKnownSources(doc)
		})
		return ok, err
	case "unset":
		if len(rest) != 2 {
			return usage("unset <id> <path>")
		}
		_, err := studioEdit(rest[0], func(doc map[string]any, _ string) error { return studioUnset(doc, rest[1]) })
		return ok, err
	case "add":
		if len(rest) < 2 {
			return usage("add <id> shape|icon|image|text|path|qml [key=value...]")
		}
		return studioAdd(rest[0], rest[1], rest[2:])
	case "update":
		if len(rest) < 3 {
			return usage("update <id> <layer,layer|all> key=value...")
		}
		_, err := studioEdit(rest[0], func(doc map[string]any, _ string) error {
			ids, err := studioLayerIDs(doc, rest[1])
			if err != nil {
				return err
			}
			for _, layer := range ids {
				if err = studioPairs(doc, layer, rest[2:]); err != nil {
					return err
				}
			}
			return studioKnownSources(doc)
		})
		return ok, err
	case "remove":
		if len(rest) != 2 {
			return usage("remove <id> <layer,layer|all>")
		}
		_, err := studioEdit(rest[0], func(doc map[string]any, _ string) error {
			ids, err := studioLayerIDs(doc, rest[1])
			if err != nil {
				return err
			}
			doc["layers"] = slices.DeleteFunc(doc["layers"].([]any), func(l any) bool {
				return slices.Contains(ids, fmt.Sprint(l.(map[string]any)["id"]))
			})
			return nil
		})
		return ok, err
	case "order":
		if len(rest) != 3 {
			return usage("order <id> <layer> front|back|forward|backward")
		}
		_, err := studioEdit(rest[0], func(doc map[string]any, _ string) error { return studioOrder(doc, rest[1], rest[2]) })
		return ok, err
	case "check":
		if len(rest) != 1 {
			return usage("check <id>")
		}
		return studioCheck(rest[0])
	case "render":
		const renderUsage = "render <id> <file.png|file.gif|file.webp|file.ryokucard> [--at SECONDS] [--front] [--plane NAME|--linked] [--base md5] [--copy]"
		if len(rest) < 2 {
			return usage(renderUsage)
		}
		fs := flag.NewFlagSet("studio render", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		at, plane := fs.Float64("at", 0, ""), fs.String("plane", "", "")
		front := fs.Bool("front", false, "")
		linked := fs.Bool("linked", false, "")
		copyFile := fs.Bool("copy", false, "")
		var base string
		fs.Func("base", "", func(value string) error {
			var err error
			base, err = studioBase(value)
			return err
		})
		if err := fs.Parse(rest[2:]); err != nil || fs.NArg() != 0 {
			return usage(renderUsage)
		}
		return studioExport(rest[0], rest[1], *plane, *at, *front, *linked, base, *copyFile)
	case "pack":
		if len(rest) != 1 {
			return usage("pack <id>")
		}
		return studioPack(rest[0])
	case "wear":
		if len(rest) != 1 {
			return usage("wear <id>")
		}
		return ok, studioWearLive(rest[0])
	case "unwear":
		return ok, studioUnwearLive()
	case "worn":
		return map[string]any{"live": studioWornLive()}, nil
	case "open":
		if len(rest) < 1 || len(rest) > 2 {
			return usage("open <id> [section]")
		}
		return ok, studioOpenWindow(rest[0], append(rest[1:], "design")[0])
	case "submit":
		if len(rest) != 1 {
			return usage("submit <id>")
		}
		return studioSubmit(rest[0])
	}
	return nil, fmt.Errorf("unknown studio command %q; ryoku-hub studio help lists them", args[0])
}

// studioText is answered as it is, not as JSON
type studioText string

func studioOpenWindow(id, section string) error {
	if _, err := studioDir(id); err != nil {
		return err
	}
	out, err := exec.Command("ryoku-shell", "studio", "open", section, id).CombinedOutput()
	if err != nil {
		return fmt.Errorf("Card Studio did not open: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

// studioSubmit goes as far as a program may: the pack is drawn and checked, then the studio opens
// at Submit, where the person signs in and confirms the rights, the rules and the review
func studioSubmit(id string) (any, error) {
	check, err := studioCheck(id)
	if err != nil {
		return nil, err
	}
	if !check.CanSubmit {
		return check, nil
	}
	packed, err := studioPack(id)
	if err != nil {
		return nil, err
	}
	if !packed.OK {
		return packed, nil
	}
	if err = studioOpenWindow(id, "submit"); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "pack": packed.Pack, "stored": packed.Stored, "limit": packed.Limit,
		"next": "Card Studio is open at Submit. The person whose card this is signs in there, confirms the three statements and sends it; nothing has been sent yet."}, nil
}

type studioLibraryItem struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Category string         `json:"category,omitempty"`
	Tags     []string       `json:"tags,omitempty"`
	Item     string         `json:"item,omitempty"`
	Motion   []studioMotion `json:"motion,omitempty"`
}
type studioLibraryFile struct {
	Categories []studioLibraryItem `json:"categories"`
	Items      []studioLibraryItem `json:"items"`
	Animated   []studioLibraryItem `json:"animated"`
}

func studioLibrary() (studioLibraryFile, error) {
	var lib studioLibraryFile
	app, err := studioAppDir()
	if err != nil {
		return lib, err
	}
	raw, err := readBoundedFile(filepath.Join(app, "library", "manifest.json"), 4<<20)
	if err != nil {
		return lib, err
	}
	return lib, json.Unmarshal(raw, &lib)
}

// search keeps the items every word is found in, those whose name has the words first
func (lib studioLibraryFile) search(words, category string) []studioLibraryItem {
	named, tagged := []studioLibraryItem{}, []studioLibraryItem{}
	want := strings.Fields(strings.ToLower(words))
	for _, item := range lib.Items {
		if category != "" && item.Category != category {
			continue
		}
		name := strings.ToLower(item.ID + " " + item.Name)
		all := name + " " + item.Category + " " + strings.ToLower(strings.Join(item.Tags, " "))
		missing := func(in string) bool {
			return slices.ContainsFunc(want, func(w string) bool { return !strings.Contains(in, w) })
		}
		if !missing(name) {
			named = append(named, item)
		} else if !missing(all) {
			tagged = append(tagged, item)
		}
	}
	return append(named, tagged...)
}

func studioLibraryCommand(args []string) (any, error) {
	fs := flag.NewFlagSet("studio library", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	words, category := fs.String("search", "", ""), fs.String("category", "", "")
	animated, limit := fs.Bool("animated", false, ""), fs.Int("limit", 60, "")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return nil, errors.New("usage: ryoku-hub studio library [--search WORDS] [--category C] [--animated] [--limit N]")
	}
	lib, err := studioLibrary()
	if err != nil {
		return nil, err
	}
	if *animated {
		return map[string]any{"animated": lib.Animated}, nil
	}
	found := lib.search(*words, *category)
	names := []string{}
	for _, c := range lib.Categories {
		names = append(names, c.ID)
	}
	return map[string]any{"found": len(found), "items": found[:min(len(found), max(*limit, 1))], "categories": names}, nil
}

// studioKnownSources catches a library id nothing is drawn for, with the nearest ones there are.
// Without the studio's own files to ask, a well-formed id stands
func studioKnownSources(doc map[string]any) error {
	lib, err := studioLibrary()
	if err != nil {
		return nil
	}
	known := map[string]bool{}
	for _, item := range lib.Items {
		known[item.ID] = true
	}
	layers, _ := doc["layers"].([]any)
	for _, l := range layers {
		layer := l.(map[string]any)
		ids := []string{}
		if layer["kind"] == "shape" || layer["kind"] == "icon" {
			src, _ := layer["src"].(string)
			ids = append(ids, src)
		}
		if mask, _ := layer["mask"].(string); mask != "" {
			ids = append(ids, mask)
		}
		for _, id := range ids {
			if known[id] {
				continue
			}
			near := []string{}
			_, name, _ := strings.Cut(id, "/")
			for _, item := range lib.search(strings.ReplaceAll(name, "-", " "), "") {
				near = append(near, item.ID)
			}
			if len(near) == 0 {
				return fmt.Errorf("the library has no %q; find one with studio library --search", id)
			}
			return fmt.Errorf("the library has no %q; it has %s", id, strings.Join(near[:min(len(near), 8)], ", "))
		}
	}
	return nil
}

type studioTemplate struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Moves bool   `json:"moves"`
	Thumb string `json:"thumb"`
}

func studioTemplates() ([]studioTemplate, error) {
	app, err := studioAppDir()
	if err != nil {
		return nil, err
	}
	out := []studioTemplate{}
	files, _ := filepath.Glob(filepath.Join(app, "templates", "*.json"))
	for _, file := range files {
		id := strings.TrimSuffix(filepath.Base(file), ".json")
		p, err := studioReadTemplate(id)
		if err != nil {
			return nil, err
		}
		moves := p.Card.Scene.Preset != "" || slices.ContainsFunc(p.Layers, func(l studioLayer) bool { return len(l.Motion) > 0 })
		out = append(out, studioTemplate{ID: id, Name: p.Name, Moves: moves, Thumb: strings.TrimSuffix(file, ".json") + ".png"})
	}
	return out, nil
}

// studioReadTemplate reads a ready-made design. Templates hold library shapes and words only, so
// nothing has to be copied with them and any of them can be submitted
func studioReadTemplate(id string) (studioProject, error) {
	if !studioGroupPattern.MatchString(id) || id == "" {
		return studioProject{}, fmt.Errorf("unknown template %q", id)
	}
	app, err := studioAppDir()
	if err != nil {
		return studioProject{}, err
	}
	raw, err := readBoundedFile(filepath.Join(app, "templates", id+".json"), studioProjectLimit)
	if err != nil {
		return studioProject{}, fmt.Errorf("unknown template %q; ryoku-hub studio templates lists them", id)
	}
	p, err := studioDecode(raw, app)
	if err != nil {
		return p, fmt.Errorf("template %s: %w", id, err)
	}
	return p, nil
}

type studioProblem struct {
	Problem string `json:"problem"`
	Fix     string `json:"fix"`
}
type studioCheckResult struct {
	CanSubmit  bool            `json:"canSubmit"`
	Problems   []studioProblem `json:"problems"`
	Notes      []string        `json:"notes"`
	Pixels     int64           `json:"pixels"`
	PixelLimit int64           `json:"pixelLimit"`
	Frames     map[string]int  `json:"frames"`
	Heaviest   string          `json:"heaviest,omitempty"`
}

// studioMoves says whether a plane bakes as frames; editor/Studio.js planeAnimated agrees. QML
// may move on its own, so it always counts
func studioMoves(p studioProject, plane string) (drawn, moves bool) {
	for _, l := range p.Layers {
		if l.Plane != plane || !l.Visible {
			continue
		}
		drawn = true
		moves = moves || len(l.Motion) > 0 || l.Kind == "qml" || l.Kind == "image" && p.Assets[l.Src].Frames > 1
	}
	return drawn, moves
}

// studioCheck says before anything is drawn whether a project can become a submission. The pack
// itself is checked again when it is made, by the same checks the server runs
func studioCheck(id string) (studioCheckResult, error) {
	r := studioCheckResult{Problems: []studioProblem{}, Notes: []string{}, PixelLimit: designPixelLimit, Frames: map[string]int{}}
	p, _, err := studioLoad(id)
	if err != nil {
		return r, err
	}
	problem := func(what, fix string) { r.Problems = append(r.Problems, studioProblem{what, fix}) }
	most, art := int64(0), false
	for _, plane := range slices.Sorted(maps.Keys(studioPlaneSizes)) {
		drawn, moves := studioMoves(p, plane)
		if !drawn && !(plane == "background" && p.Face == "" && p.Card.Sticker.Enabled && p.Card.Scene.Preset != "" && p.Card.Scene.Preset != "print") {
			continue
		}
		frames := 1
		if moves {
			frames = int(p.Loop*studioFPS + 0.5)
		}
		size := studioPlaneSize(plane, frames)
		pixels := int64(size[0] * size[1] * frames)
		r.Frames[plane] = frames
		r.Pixels += pixels
		if pixels > most {
			most, r.Heaviest = pixels, plane
		}
		art = art || strings.HasPrefix(plane, "art")
	}
	// what a bake adds itself: the drawn emblem, a blank picture, the mask the effects glow through
	if r.Frames["emblem"] == 0 {
		r.Pixels += 512 * 512
	}
	if !art {
		r.Pixels += 1120 * 780
	} else if slices.ContainsFunc(p.Card.Effects, func(e designEffect) bool { return studioGlowEffects[e.ID] }) {
		r.Pixels += studioGlowWidth * studioGlowHeight
	}
	if r.Pixels > r.PixelLimit {
		problem(fmt.Sprintf("the moving planes hold %d million pixels and %d million is the most", r.Pixels/1e6, r.PixelLimit/1e6),
			fmt.Sprintf("shorten loop, or take the motion off %s, the heaviest plane", r.Heaviest))
	}
	if c := studioContrast(p.Card.Palette); c < 4.5 {
		problem(fmt.Sprintf("ink on plate has a contrast of %.1f and 4.5 is the least", c), "lighten or darken card.palette.ink or card.palette.plate")
	}
	if len(r.Frames) == 0 {
		problem("nothing is drawn on any plane", "add a layer with studio add, or start from a template")
	}
	if p.Card.Sticker.Enabled {
		r.Notes = append(r.Notes, "share the original PNG or .ryokucard for interaction. Creator review uses Classic and a static scene backdrop when the background plane is empty")
	}
	if p.Face != "" {
		r.Notes = append(r.Notes, "the card's own QML face stays on this machine; a submission uses Ryoku's card with these planes, colours and words")
	}
	if slices.ContainsFunc(p.Layers, func(l studioLayer) bool { return l.Kind == "qml" && l.Visible }) {
		r.Notes = append(r.Notes, "QML layers are sent as the pictures they draw over one loop; the QML itself never leaves this machine")
	}
	r.Notes = append(r.Notes, "a person must hold the rights to every picture, font and word, keep it safe for work, and confirm that themselves")
	r.CanSubmit = len(r.Problems) == 0
	return r, nil
}

func studioContrast(p designPalette) float64 {
	a, b := designLuminance(p.Ink), designLuminance(p.Plate)
	return (max(a, b) + 0.05) / (min(a, b) + 0.05)
}

// studioSchema is the whole of what a project holds, for a program to read
func studioSchema() any {
	planes := map[string]any{}
	for name, about := range map[string]string{
		"background": "behind everything, the whole card", "art0": "the picture window, farthest back",
		"art1": "the picture window", "art2": "the picture window", "art3": "the picture window, nearest; starts with blend screen",
		"frame": "over the picture and under the words, the whole card", "emblem": "the round seal at the top right",
	} {
		still, moving := studioPlaneSizes[name], studioMovingSizes[name]
		planes[name] = map[string]any{"about": about, "size": still, "movingSize": moving}
	}
	keys := func(m map[string]bool) []string { return slices.Sorted(maps.Keys(m)) }
	return map[string]any{
		"capabilities": []string{"save-base", "save-copy", "save-copy-missing", "import-file-only", "render-base", "render-copy", "pack-lease", "depth-patch", "cloud-patch", "render-webp"},
		"project": map[string]string{
			"name": "1..24 characters", "loop": "1..6 seconds, what every motion repeats in", "face": "a .qml file of the project that draws the whole card on this machine; unset to go back",
			"card.scene.preset": strings.Join(scenePresets, " | ") + " (enable Free canvas first)",
			"card.scene.finish": strings.Join(sceneFinishes, " | "), "card.scene.filter": strings.Join(sceneFilters, " | "),
			"card.scene.yaw": "-60..60 degrees", "card.scene.pitch": "-25..25 degrees", "card.scene.zoom": "0.75..1.4, ignored in dragon (fixed camera distance, drag to orbit 360 degrees)",
			"card.scene.night": "true for night lighting", "card.scene.wind": "-1..1, zero is automatic",
			"card.scene.amount": "0..1 motion", "card.scene.strength": "0..1 surface intensity", "card.scene.grain": "0..1 cell size",
			"card.scene.mood": "noir, tide, ember or signal",
			"card.scene.mesh": "four {color,x,y,toX,toY} stops in 0..1", "card.scene.foilMask": "spot, rim or ink",
			"card.scene.spotX": "0..1", "card.scene.spotY": "0..1", "card.scene.radius": "0..1",
			"card.scene.reveal": "rise, turn or none", "card.sticker.back": "put the code on the reverse",
			"card.sticker.pinX": "0..1", "card.sticker.pinY": "0..1", "card.sticker.pinMoved": "use the custom pin location",
			"card.sticker.pinStyle": "seal, halo, crest", "card.sticker.pinSize": "0.6..1.4",
			"card.sticker.finish": "foil (default), prism, orbit or plain",
			"card.sticker.color":  "#rrggbb, optional trim colour", "card.sticker.enabled": "true for a free layout with a movable system code", "card.sticker.x": "0..1, left to right", "card.sticker.y": "0..1, top to bottom", "card.sticker.large": "true for larger cells", "card.sticker.details": "true for name and hardware",
			"card.palette.ink": "#rrggbb, words", "card.palette.accent": "#rrggbb", "card.palette.plate": "#rrggbb, the card itself", "card.palette.rim": "#rrggbb, edges",
			"card.words.tagline": "0..36 characters", "card.words.epithet": "0..12 characters",
			"card.badge.title": "0..12 characters", "card.badge.kanji": "0..4 characters", "card.badge.accent": "#rrggbb",
			"card.effects.<effect>.strength": "0..1", "card.effects.<effect>.speed": "0..1", "card.effects.<effect>.color": "#rrggbb",
			"planes.art0.depth": "0..1, how far the plane leans when the card tilts; art0 to art3", "planes.art0.blend": strings.Join(keys(studioBlends), "|"),
		},
		"layer": map[string]string{
			"plane": "one of planes", "kind": "set when it is added", "src": "shape and icon: a library id; image: an imported picture's name; qml: an imported .qml file",
			"x": "-4..5, the middle as a share of the plane, 0.5 is centred", "y": "-4..5", "w": "0.01..4, a share of the plane's width", "h": "0.01..4, a share of its height",
			"rotation": "degrees", "skewX": "-60..60 degrees", "flipX": "true|false", "flipY": "true|false", "mirror": "true|false, a second copy across the plane's middle",
			"opacity": "0..1", "color": "#rrggbb or ink|accent|plate|rim; an image keeps its own when empty", "name": "0..32 characters", "group": "layers that select together",
			"visible": "true|false", "locked": "true|false", "outline.width": "0..0.2, a share of the layer", "outline.color": "#rrggbb",
			"fill.kind": "linear|radial, from color into fill.color", "fill.color": "#rrggbb", "fill.angle": "-360..360 degrees",
			"shadow.color": "#rrggbb", "shadow.x": "-0.5..0.5", "shadow.y": "-0.5..0.5", "shadow.blur": "0..1", "shadow.strength": "0..1",
			"adjust.brightness": "-1..1", "adjust.contrast": "-1..1", "adjust.saturation": "-1..1", "adjust.blur": "0..1",
			"mask": "a library shape an image or qml layer shows through", "motion": "up to 3, as preset:amount:speed:phase with commas between, or JSON; none clears",
			"text": "0..160 characters, line breaks allowed", "font": strings.Join(keys(studioFonts), "|"), "family": "an installed font's name instead", "weight": "100..900",
			"italic": "true|false", "align": "left|center|right", "spacing": "-0.2..1, between letters as a share of their size",
			"textPath":     "lay words along one SVG contour in 1000 by 1000, empty for a straight line",
			"pivotX":       "0..1, horizontal rotation anchor, defaults to 0.5",
			"pivotY":       "0..1, vertical anchor for motion=puppet or another rotation, defaults to 0.5",
			"parentPart":   "layer ID on the same plane whose rotation and travel this part follows, empty to release",
			"pixelPerfect": "true for nearest-neighbour scaling of bitmap images and pixel animations",
			"pathTo":       "single SVG contour for motion=morph:1:1:0, same open or closed form as path, amount 0..1",
			"path":         "SVG path data starting with M, in a box of 1000 by 1000", "stroke": "0 fills the path, else a line 1..400 thousandths of the plane wide",
		},
		"planes": planes, "kinds": keys(studioKinds), "motions": keys(studioPresets),
		"motionRanges": map[string]string{"amount": "0..2", "speed": "1..4 whole turns a loop", "phase": "0..1"},
		"effects":      keys(submissionEffects),
		"limits": map[string]any{"layers": studioLayerLimit, "pictures": studioAssetLimit, "qmlBytes": studioQMLLimit, "framesPerSecond": studioFPS,
			"submission": map[string]any{"pixels": designPixelLimit, "storedBytes": designZipLimit, "contrast": 4.5}},
	}
}
