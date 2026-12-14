package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/format"
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

const stylesHeader = "Written by go run ./cmd/lithic-tokens from docs/<style>/style.json. Do not edit by hand."

// styleNames is the order shell.json and package design list the styles in. Lithic comes
// first: its file names every key, and its sizes, motion, alpha and type are tokens.json.
var styleNames = []string{"lithic", "material", "adwaita", "fluent"}

// the groups every style file spells out in full, and those where it lists only what it
// changes from tokens.json
var (
	fullGroups     = []string{"corner", "look", "paint", "shadow", "spring"}
	overrideGroups = []string{"alpha", "motion", "size", "type"}
)

// paintRoles are the palette roles a paint may name, as Lithic.qml publishes them.
var paintRoles = []string{
	"ground", "stone1", "stone2", "stone3", "stone4", "slab", "field", "vein", "edge", "fg", "fg2", "fg3",
	"sel", "onSel", "onSel2", "gold", "onGold", "goldInk", "jade", "lapis", "amber", "jasper",
	"container", "containerInk", "secondary", "secondaryInk", "accentContainer", "accentContainerInk",
	"primaryContainer", "scrim", "white", "inverse", "inverseInk", "inverseAccent", "none",
}

// coloursFile holds Ryoku's own colours as Material roles, for the styles whose planes are set
// apart by tone; docs/material/palette.md says how they were computed.
var coloursFile = filepath.Join("..", "material", "colours.json")

// readColours checks that every mode names the same roles.
func readColours(root string) (document, error) {
	path := filepath.Join(root, coloursFile)
	colours, err := readTokens(path)
	if err != nil {
		return nil, err
	}
	dark, err := objectAt(colours, "dark")
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for _, mode := range []string{"light", "darkHigh", "lightHigh"} {
		roles, err := objectAt(colours, mode)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if !slices.Equal(sortedKeys(roles), sortedKeys(dark)) {
			return nil, fmt.Errorf("%s: %s and dark name different roles", path, mode)
		}
	}
	return colours, nil
}

// loadingFile holds the shapes Material's loading indicator passes through: per step, the two
// outlines cut into equal lists of cubics, so a frame only mixes their numbers.
var loadingFile = filepath.Join("..", "material", "loading.json")

func generateLoading(root string) (map[string][]byte, error) {
	path := filepath.Join(root, loadingFile)
	loading, err := readTokens(path)
	if err != nil {
		return nil, err
	}
	morphs, _ := loading["morphs"].([]any)
	if len(morphs) == 0 {
		return nil, fmt.Errorf("%s: no morphs", path)
	}
	encoded, err := compactJSON(morphs)
	if err != nil {
		return nil, err
	}
	head := "Written by go run ./cmd/lithic-tokens from docs/material/loading.json. Do not edit by hand."
	literal := strings.NewReplacer("[", "{", "]", "}").Replace(encoded)
	source, err := format.Source([]byte("// " + head + "\npackage design\n\n" +
		"// LoadingMorphs are the steps of the loading indicator. Each is a list of pairs of cubics in a\n" +
		"// unit box: x0, y0, the two handles, x1, y1 of the outline it leaves and of the one it reaches.\n" +
		"var LoadingMorphs = [][][2][8]float32" + literal + "\n"))
	if err != nil {
		return nil, err
	}
	return map[string][]byte{
		"library/go/design/loading.go":  source,
		"library/qml/Lithic/loading.js": []byte(".pragma library\n// " + head + "\nconst morphs = " + encoded + ";\n"),
		"library/web/loading-shapes.js": []byte("// " + head + "\nexport const loadingMorphs = " + encoded + ";\n"),
	}, nil
}

type style struct {
	name   string
	groups document
}

// readStyles loads the four style files beside docs/lithic, checks that they answer the same
// questions, and lays each one's changes over the tokens.
func readStyles(root string, tokens document) ([]style, error) {
	styles := make([]style, 0, len(styleNames))
	for _, name := range styleNames {
		path := filepath.Join(root, "style.json")
		if name != "lithic" {
			path = filepath.Join(root, "..", name, "style.json")
		}
		groups, err := readTokens(path)
		if err != nil {
			return nil, err
		}
		if groups["id"] != name {
			return nil, fmt.Errorf("%s: id is %v, want %s", path, groups["id"], name)
		}
		styles = append(styles, style{name: name, groups: groups})
	}
	var problems []error
	for index, current := range styles {
		problems = append(problems, checkStyle(current, styles[0], styles[min(index, 1)])...)
	}
	if err := errors.Join(problems...); err != nil {
		return nil, err
	}
	for _, current := range styles {
		for _, group := range overrideGroups {
			merged, err := mergeGroup(tokens, current, group)
			if err != nil {
				return nil, err
			}
			current.groups[group] = merged
		}
	}
	return styles, nil
}

// checkStyle compares a file with Lithic's, which names every key, and its changes with those
// of the first file that has any, so a number decided for one style is decided for all.
func checkStyle(current, lithic, first style) []error {
	var problems []error
	fail := func(format string, args ...any) {
		problems = append(problems, fmt.Errorf("%s: "+format, append([]any{current.name}, args...)...))
	}
	sameKeys := func(group string, want, got map[string]any) {
		for _, key := range sortedKeys(want) {
			if _, ok := got[key]; !ok {
				fail("%s.%s is missing", group, key)
			}
		}
		for _, key := range sortedKeys(got) {
			if _, ok := want[key]; !ok {
				fail("%s.%s is not in the other style files", group, key)
			}
		}
	}
	if shape := current.groups["shape"]; shape != "cut" && shape != "round" {
		fail("shape is %v, want cut or round", shape)
	}
	if palette := current.groups["palette"]; palette != "own" && palette != "desktop" {
		fail("palette is %v, want own or desktop", palette)
	}
	for _, group := range fullGroups {
		want, err := objectAt(lithic.groups, group)
		if err != nil {
			fail("%v", err)
			continue
		}
		got, err := objectAt(current.groups, group)
		if err != nil {
			fail("%v", err)
			continue
		}
		sameKeys(group, want, got)
		if group != "paint" {
			continue
		}
		for _, key := range sortedKeys(got) {
			value, _ := got[key].(string)
			for _, half := range strings.SplitN(value, "|", 2) {
				role, _, _ := strings.Cut(half, "@")
				if !slices.Contains(paintRoles, role) {
					fail("paint.%s names no role: %q", key, value)
				}
			}
		}
	}
	for _, group := range overrideGroups {
		if current.name == lithic.name {
			if _, ok := current.groups[group]; ok {
				fail("%s belongs in tokens.json", group)
			}
			continue
		}
		want, _ := first.groups[group].(map[string]any)
		got, _ := current.groups[group].(map[string]any)
		sameKeys(group, want, got)
	}
	return problems
}

func mergeGroup(tokens document, current style, group string) (map[string]any, error) {
	base, err := objectAt(tokens, group)
	if err != nil {
		return nil, err
	}
	merged := maps.Clone(base)
	changes, _ := current.groups[group].(map[string]any)
	for _, key := range sortedKeys(changes) {
		old, ok := base[key]
		if !ok {
			return nil, fmt.Errorf("%s: %s.%s is not in tokens.json", current.name, group, key)
		}
		entry, nested := old.(map[string]any)
		change, isObject := changes[key].(map[string]any)
		if nested != isObject {
			return nil, fmt.Errorf("%s: %s.%s has another shape in tokens.json", current.name, group, key)
		}
		if !nested {
			merged[key] = changes[key]
			continue
		}
		entry = maps.Clone(entry)
		for _, field := range sortedKeys(change) {
			if _, ok := entry[field]; !ok {
				return nil, fmt.Errorf("%s: %s.%s.%s is not in tokens.json", current.name, group, key, field)
			}
			entry[field] = change[field]
		}
		merged[key] = entry
	}
	return merged, nil
}

func generateStyles(styles []style, colours document) (map[string][]byte, error) {
	goSource, err := goStyles(styles, colours)
	if err != nil {
		return nil, err
	}
	css, err := cssStyles(styles)
	if err != nil {
		return nil, err
	}
	qml, err := scriptStyles(styles, colours, "pragma Singleton\nimport QtQuick\n\nQtObject {\n", "    readonly property var %s: (%s)\n", "}\n")
	if err != nil {
		return nil, err
	}
	javascript, err := scriptStyles(styles, colours, "export default {\n", "  %s: %s,\n", "};\n")
	if err != nil {
		return nil, err
	}
	return map[string][]byte{
		"library/go/design/styles.go":         goSource,
		"library/qml/Lithic/LithicStyles.qml": qml,
		"library/web/styles.css":              css,
		"library/web/styles.js":               javascript,
	}, nil
}

func scriptStyles(styles []style, colours document, head, line, tail string) ([]byte, error) {
	var out bytes.Buffer
	fmt.Fprintf(&out, "// %s\n%s", stylesHeader, head)
	for _, current := range styles {
		encoded, err := compactJSON(map[string]any(current.groups))
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&out, line, current.name, encoded)
	}
	encoded, err := compactJSON(map[string]any(colours))
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(&out, line, "colours", encoded)
	out.WriteString(tail)
	return out.Bytes(), nil
}

// cssStyles writes each style's values as the same custom properties tokens.css declares, so a
// rule that reads --lithic-size-toggle-width needs no word about the style. Lithic's are the
// root's; another style states its own values in full, so it also holds inside a page drawn
// in a third one.
func cssStyles(styles []style) ([]byte, error) {
	var out bytes.Buffer
	fmt.Fprintf(&out, "/* %s */\n", stylesHeader)
	overrides := styles[1].groups
	tokens := styles[0].groups
	for _, current := range styles {
		selector := `[data-lithic-design="` + current.name + `"]`
		if current.name == "lithic" {
			selector = ":root, " + selector
		}
		fmt.Fprintf(&out, "%s {\n", selector)
		corners, _ := objectAt(current.groups, "corner")
		for _, key := range sortedKeys(corners) {
			fmt.Fprintf(&out, "  --lithic-corner-%s: %vpx;\n", kebab(key), corners[key])
		}
		looks, _ := objectAt(current.groups, "look")
		for _, key := range sortedKeys(looks) {
			fmt.Fprintf(&out, "  --l-look-%s: %v;\n", kebab(key), looks[key])
		}
		paints, _ := objectAt(current.groups, "paint")
		for _, key := range sortedKeys(paints) {
			fmt.Fprintf(&out, "  --lithic-paint-%s: %s;\n", kebab(key), cssPaint(paints[key].(string)))
		}
		shadows, _ := objectAt(current.groups, "shadow")
		for _, key := range sortedKeys(shadows) {
			parts, _ := shadows[key].([]any)
			if len(parts) != 3 {
				return nil, fmt.Errorf("%s: shadow.%s must be offset, blur and alpha", current.name, key)
			}
			value := "none"
			if parts[2].(json.Number).String() != "0" {
				value = fmt.Sprintf("0 %vpx %vpx rgb(0 0 0 / %v)", parts[0], parts[1], parts[2])
			}
			fmt.Fprintf(&out, "  --lithic-shadow-%s: %s;\n", kebab(key), value)
		}
		for _, group := range overrideGroups {
			values, _ := objectAt(current.groups, group)
			changed, _ := objectAt(overrides, group)
			base, _ := objectAt(tokens, group)
			for _, key := range sortedKeys(changed) {
				if !changedAnywhere(styles, group, key, base[key]) {
					continue
				}
				if err := writeCSSValue(&out, group, key, values[key]); err != nil {
					return nil, fmt.Errorf("%s: %w", current.name, err)
				}
			}
		}
		out.WriteString("}\n")
	}
	return out.Bytes(), nil
}

func changedAnywhere(styles []style, group, key string, base any) bool {
	want, _ := compactJSON(base)
	for _, current := range styles {
		values, _ := objectAt(current.groups, group)
		if got, _ := compactJSON(values[key]); got != want {
			return true
		}
	}
	return false
}

// cssPaint writes one paint; "a|b" is a on dark and b on light.
func cssPaint(paint string) string {
	if dark, light, both := strings.Cut(paint, "|"); both {
		return fmt.Sprintf("light-dark(%s, %s)", cssPaint(light), cssPaint(dark))
	}
	role, alpha, mixed := strings.Cut(paint, "@")
	if role == "none" {
		return "transparent"
	}
	value := "var(--lithic-" + kebab(role) + ")"
	if !mixed {
		return value
	}
	return fmt.Sprintf("color-mix(in srgb, %s calc(%s * 100%%), transparent)", value, alpha)
}

func writeCSSValue(out *bytes.Buffer, group, key string, value any) error {
	name := "--lithic-" + group + "-" + kebab(key)
	switch value := value.(type) {
	case json.Number:
		unit := ""
		if group == "motion" {
			unit = "ms"
		} else if group == "size" && !unitlessSize(key) {
			unit = "px"
		}
		fmt.Fprintf(out, "  %s: %s%s;\n", name, value, unit)
	case []any:
		parts, err := curveParts(value)
		if err != nil {
			return fmt.Errorf("%s.%s %w", group, key, err)
		}
		fmt.Fprintf(out, "  %s: cubic-bezier(%s);\n", name, strings.Join(parts, ", "))
	case map[string]any:
		for _, field := range sortedKeys(value) {
			unit := "px"
			if field == "family" {
				fmt.Fprintf(out, "  %s-family: var(--lithic-font-%s);\n", name, value[field])
				continue
			}
			if field == "weight" {
				unit = ""
			}
			fmt.Fprintf(out, "  %s-%s: %v%s;\n", name, field, value[field], unit)
		}
	}
	return nil
}

func goStyles(styles []style, colours document) ([]byte, error) {
	var out bytes.Buffer
	fmt.Fprintf(&out, "// %s\npackage design\n\nimport \"time\"\n\n", stylesHeader)
	out.WriteString("// Shadow is a soft shadow: its drop, its blur and its strength.\ntype Shadow struct{ Drop, Blur, Alpha float32 }\n\n")
	out.WriteString("// Spring is a damping ratio and a stiffness at mass 1; a stiffness of 0 means the style has a curve there instead.\ntype Spring struct{ Damping, Stiffness float32 }\n\n")
	out.WriteString("// TypeStyle is one type role as a style sets it.\ntype TypeStyle struct {\nFamily string\nWeight int\nSize, Line float32\n}\n\n")
	kinds := map[string]func(key string, value any) (kind, literal string, err error){
		"corner": goNumber, "size": goNumber, "alpha": goNumber,
		"paint": func(_ string, value any) (string, string, error) { return "string", fmt.Sprintf("%q", value), nil },
		"look": func(key string, value any) (string, string, error) {
			switch value.(type) {
			case bool:
				return "bool", fmt.Sprint(value), nil
			case string:
				return "string", fmt.Sprintf("%q", value), nil
			}
			return "", "", fmt.Errorf("look.%s is neither a word nor true or false", key)
		},
		"shadow": func(key string, value any) (string, string, error) {
			parts, _ := value.([]any)
			if len(parts) != 3 {
				return "", "", fmt.Errorf("shadow.%s must be offset, blur and alpha", key)
			}
			return "Shadow", fmt.Sprintf("Shadow{%v, %v, %v}", parts[0], parts[1], parts[2]), nil
		},
		"spring": func(key string, value any) (string, string, error) {
			parts, _ := value.([]any)
			if len(parts) != 2 {
				return "", "", fmt.Errorf("spring.%s must be damping and stiffness", key)
			}
			return "Spring", fmt.Sprintf("Spring{%v, %v}", parts[0], parts[1]), nil
		},
		"motion": func(key string, value any) (string, string, error) {
			if curve, ok := value.([]any); ok {
				parts, err := curveParts(curve)
				return "[4]float32", "[4]float32{" + strings.Join(parts, ", ") + "}", err
			}
			return "time.Duration", fmt.Sprintf("%v * time.Millisecond", value), nil
		},
		"type": func(_ string, value any) (string, string, error) {
			entry, _ := value.(map[string]any)
			return "TypeStyle", fmt.Sprintf("TypeStyle{%q, %v, %v, %v}", entry["family"], entry["weight"], entry["size"], entry["line"]), nil
		},
	}
	structs := map[string]string{
		"alpha": "Alphas", "corner": "Corners", "look": "Looks", "motion": "Motions", "paint": "Paints",
		"shadow": "Shadows", "spring": "Springs", "size": "Sizes", "type": "Types",
	}
	groups := append(slices.Clone(fullGroups), overrideGroups...)
	slices.Sort(groups)
	for _, group := range groups {
		values, err := objectAt(styles[0].groups, group)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&out, "// %s is the %s group of a style file.\ntype %s struct {\n", structs[group], group, structs[group])
		for _, key := range sortedKeys(values) {
			kind, _, err := kinds[group](key, values[key])
			if err != nil {
				return nil, err
			}
			fmt.Fprintf(&out, "%s %s\n", pascal(key), kind)
		}
		out.WriteString("}\n\n")
	}
	out.WriteString("// Spec is everything a style file says.\ntype Spec struct {\nRound, Desktop bool\nSteps [][2]float32\n")
	for _, group := range groups {
		fmt.Fprintf(&out, "%s %s\n", pascal(group), structs[group])
	}
	out.WriteString("}\n\nvar specs = [...]Spec{\n")
	for _, current := range styles {
		fmt.Fprintf(&out, "%s: {\nRound: %t,\nDesktop: %t,\nSteps: [][2]float32{", pascal(current.name),
			current.groups["shape"] == "round", current.groups["palette"] == "desktop")
		steps, _ := current.groups["steps"].([]any)
		for _, step := range steps {
			pair, _ := step.([]any)
			if len(pair) != 2 {
				return nil, fmt.Errorf("%s: a step is a cut and its radius", current.name)
			}
			fmt.Fprintf(&out, "{%v, %v},", pair[0], pair[1])
		}
		out.WriteString("},\n")
		for _, group := range groups {
			values, _ := objectAt(current.groups, group)
			fmt.Fprintf(&out, "%s: %s{\n", pascal(group), structs[group])
			for _, key := range sortedKeys(values) {
				_, literal, err := kinds[group](key, values[key])
				if err != nil {
					return nil, fmt.Errorf("%s: %w", current.name, err)
				}
				fmt.Fprintf(&out, "%s: %s,\n", pascal(key), literal)
			}
			out.WriteString("},\n")
		}
		out.WriteString("},\n")
	}
	out.WriteString("}\n\n// Colours is Ryoku's own palette as Material roles, by mode.\nvar Colours = map[string]map[string]string{\n")
	writeRoles := func(prefix string, modes map[string]any) {
		for _, mode := range sortedKeys(modes) {
			roles, _ := modes[mode].(map[string]any)
			if mode == "edition" {
				continue
			}
			fmt.Fprintf(&out, "%q: {\n", prefix+mode)
			for _, role := range sortedKeys(roles) {
				fmt.Fprintf(&out, "%q: %q,\n", role, roles[role])
			}
			out.WriteString("},\n")
		}
	}
	writeRoles("", colours)
	out.WriteString("}\n\n// EditionColours is what an edition's accent changes in Colours, by \"edition mode\".\nvar EditionColours = map[string]map[string]string{\n")
	editions, _ := colours["edition"].(map[string]any)
	for _, edition := range sortedKeys(editions) {
		modes, _ := editions[edition].(map[string]any)
		writeRoles(edition+" ", modes)
	}
	out.WriteString("}\n")
	formatted, err := format.Source(out.Bytes())
	if err != nil {
		return nil, fmt.Errorf("format generated styles: %w", err)
	}
	return formatted, nil
}

func goNumber(key string, value any) (string, string, error) {
	number, ok := value.(json.Number)
	if !ok {
		return "", "", fmt.Errorf("%s is not a number", key)
	}
	return "float32", number.String(), nil
}
