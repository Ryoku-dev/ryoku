package harness

import (
	"bytes"
	"errors"
	"slices"
	"strings"
)

// Formats of Oni's part in a harness config file. Text formats fence the
// part between two marker lines; JSON has no comments, so there the part is
// one key whose value Oni wrote. Every edit is a splice that the matching
// drop undoes byte for byte.

const (
	markerBegin = "# oni:begin"
	markerEnd   = "# oni:end"
)

// jsonKeyFormat is one key at path, its value built from the endpoint.
type jsonKeyFormat struct {
	path  []string
	value func(g Endpoint, harness string) any
}

// jsonRoot parses a JSON file whose top is an object; an empty file is an
// empty object.
func jsonRoot(content []byte) ([]byte, *jnode, error) {
	if len(bytes.TrimSpace(content)) == 0 {
		content = []byte("{}")
	}
	n, err := parseJSONText(content)
	if err != nil {
		return nil, nil, err
	}
	if n.kind != '{' {
		return nil, nil, errors.New("it is not a JSON object")
	}
	return content, n, nil
}

// chain returns the objects from the root down the path; it stops early at
// a missing key.
func chain(root *jnode, path []string) ([]*jnode, error) {
	objs := []*jnode{root}
	for _, key := range path {
		_, next := objs[len(objs)-1].member(key)
		if next == nil {
			break
		}
		if next.kind != '{' {
			return nil, errors.New(strings.Join(path, ".") + " is not an object")
		}
		objs = append(objs, next)
	}
	return objs, nil
}

func (f jsonKeyFormat) leaf(content []byte) (*jnode, error) {
	_, root, err := jsonRoot(content)
	if err != nil {
		return nil, err
	}
	objs, err := chain(root, f.path[:len(f.path)-1])
	if err != nil || len(objs) < len(f.path) {
		return nil, err
	}
	_, v := objs[len(objs)-1].member(f.path[len(f.path)-1])
	return v, nil
}

func (f jsonKeyFormat) find(content []byte) ([]byte, bool, error) {
	v, err := f.leaf(content)
	if err != nil || v == nil {
		return nil, false, err
	}
	part, err := canonical(content[v.start:v.end])
	return part, err == nil, err
}

func (f jsonKeyFormat) foreign([]byte) string { return "" }

// raw is the value at the key exactly as the file spells it.
func (f jsonKeyFormat) raw(content []byte) ([]byte, bool, error) {
	v, err := f.leaf(content)
	if err != nil || v == nil {
		return nil, false, err
	}
	return bytes.Clone(content[v.start:v.end]), true, nil
}

// setRaw puts raw back as the value at the key, touching nothing else.
func (f jsonKeyFormat) setRaw(content, raw []byte) ([]byte, error) {
	v, err := f.leaf(content)
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, errors.New(strings.Join(f.path, ".") + " is gone")
	}
	return splice(content, v.start, v.end, raw), nil
}

func (f jsonKeyFormat) put(content []byte, g Endpoint, harness string) ([]byte, []byte, int, error) {
	value := f.value(g, harness)
	out, created, err := setPath(content, f.path, value)
	if err != nil {
		return nil, nil, 0, err
	}
	part, err := marshalPlain(value)
	if err == nil {
		part, err = canonical(part)
	}
	return out, part, created, err
}

// setPath sets the value at path, adding the missing objects on the way as
// one member, and reports how many objects it added.
func setPath(content []byte, path []string, value any) ([]byte, int, error) {
	fresh := len(bytes.TrimSpace(content)) == 0
	b, root, err := jsonRoot(content)
	if err != nil {
		return nil, 0, err
	}
	objs, err := chain(root, path[:len(path)-1])
	if err != nil {
		return nil, 0, err
	}
	depth := len(objs) - 1
	v := value
	for i := len(path) - 2; i >= depth; i-- {
		v = map[string]any{path[i+1]: v}
	}
	out, err := setMember(b, objs[depth], path[depth], v)
	if err != nil {
		return nil, 0, err
	}
	if fresh {
		out = newJSONFile(out)
	}
	return out, len(path) - 1 - depth, nil
}

func (f jsonKeyFormat) drop(content []byte, parents int) ([]byte, error) {
	return dropPath(content, f.path, parents)
}

// dropPath removes the key at path, then the objects Oni added for it,
// deepest first, while they are empty.
func dropPath(content []byte, path []string, parents int) ([]byte, error) {
	if len(bytes.TrimSpace(content)) == 0 {
		return content, nil
	}
	_, root, err := jsonRoot(content)
	if err != nil {
		return nil, err
	}
	objs, err := chain(root, path[:len(path)-1])
	if err != nil || len(objs) < len(path) {
		return content, err
	}
	out := deleteMember(content, objs[len(objs)-1], path[len(path)-1])
	for level := len(path) - 2; level >= 0 && parents > 0; level-- {
		_, root, err := jsonRoot(out)
		if err != nil {
			return nil, err
		}
		objs, err := chain(root, path[:level+1])
		if err != nil || len(objs) < level+2 || len(objs[level+1].members) > 0 {
			break
		}
		out = deleteMember(out, objs[level], path[level])
		parents--
	}
	return out, nil
}

func (f jsonKeyFormat) empty(content []byte) bool { return jsonEmpty(content) }

func jsonEmpty(content []byte) bool {
	if len(bytes.TrimSpace(content)) == 0 {
		return true
	}
	_, root, err := jsonRoot(content)
	return err == nil && len(root.members) == 0
}

// textLine is one line of a text file with its byte range, terminator
// included.
type textLine struct {
	start, end int
	text       string
}

func splitLines(content []byte) []textLine {
	var lines []textLine
	for start := 0; start < len(content); {
		end := bytes.IndexByte(content[start:], '\n')
		if end < 0 {
			end = len(content)
		} else {
			end += start + 1
		}
		lines = append(lines, textLine{start, end, strings.TrimRight(string(content[start:end]), "\r\n")})
		start = end
	}
	return lines
}

// findBlock locates the lines between Oni's markers.
func findBlock(content []byte) (start, end int, found bool, err error) {
	begin, finish := -1, -1
	for _, l := range splitLines(content) {
		switch strings.TrimSpace(l.text) {
		case markerBegin:
			if begin >= 0 {
				return 0, 0, false, errors.New("Oni's markers appear twice")
			}
			begin = l.start
		case markerEnd:
			if begin < 0 || finish >= 0 {
				return 0, 0, false, errors.New("Oni's markers are out of order")
			}
			finish = l.end
		}
	}
	if begin < 0 && finish < 0 {
		return 0, 0, false, nil
	}
	if begin < 0 || finish < 0 {
		return 0, 0, false, errors.New("one of Oni's markers is missing")
	}
	return begin, finish, true, nil
}

// blockSpan is the bytes that are Oni's block. A block that ends the file
// without a newline took the newline before it, and that newline is part of
// it.
func blockSpan(content []byte) (start, end int, found bool, err error) {
	start, end, found, err = findBlock(content)
	if err != nil || !found {
		return start, end, found, err
	}
	if end == len(content) && !bytes.HasSuffix(content, []byte("\n")) && start > 0 && content[start-1] == '\n' {
		start--
		if start > 0 && content[start-1] == '\r' {
			start--
		}
	}
	return start, end, true, nil
}

func dropBlock(content []byte) ([]byte, error) {
	start, end, found, err := blockSpan(content)
	if err != nil || !found {
		return content, err
	}
	return slices.Concat(content[:start], content[end:]), nil
}

func blockEmpty(content []byte) bool { return len(bytes.TrimSpace(content)) == 0 }

// render indents an entry's lines and fences them with the markers.
func render(lines []string, indent int, eol string) []byte {
	pad := strings.Repeat(" ", indent)
	out := make([]string, 0, len(lines)+2)
	out = append(out, pad+markerBegin)
	for _, l := range lines {
		out = append(out, pad+l)
	}
	out = append(out, pad+markerEnd)
	return []byte(joinLines(out, eol))
}

// spliceBlock puts block where the old one was, or at pos in base when
// there was none.
func spliceBlock(content, base, block []byte, pos int) ([]byte, error) {
	start, end, found, err := blockSpan(content)
	if err != nil {
		return nil, err
	}
	if found {
		return slices.Concat(content[:start], block, content[end:]), nil
	}
	return slices.Concat(base[:pos], block, base[pos:]), nil
}

// yamlProviderFormat puts one entry named oni inside the top-level
// providers mapping, at the mapping's own indentation; with no such mapping
// the block brings its own providers key.
type yamlProviderFormat struct {
	entry func(g Endpoint, harness string) []string
}

// providersAt finds the top-level providers key in content and returns the
// offset after its line, the indentation of its entries, and whether it is
// there.
func providersAt(content []byte) (pos, indent int, found bool, err error) {
	lines := splitLines(content)
	for i, l := range lines {
		key, rest, ok := strings.Cut(l.text, ":")
		if !ok || (key != "providers" && key != `"providers"` && key != `'providers'`) {
			continue
		}
		if rest = strings.TrimSpace(rest); rest != "" && !strings.HasPrefix(rest, "#") {
			return 0, 0, false, errors.New("its providers section is written on one line; write it as a block to let Oni add its entry")
		}
		indent = 2
		for _, next := range lines[i+1:] {
			t := strings.TrimSpace(next.text)
			if t == "" || strings.HasPrefix(t, "#") {
				continue
			}
			if strings.HasPrefix(next.text, "\t") {
				return 0, 0, false, errors.New("it is indented with tabs")
			}
			if n := len(next.text) - len(strings.TrimLeft(next.text, " ")); n > 0 {
				indent = n
			}
			break
		}
		return l.end, indent, true, nil
	}
	return 0, 0, false, nil
}

func (f yamlProviderFormat) find(content []byte) ([]byte, bool, error) {
	start, end, found, err := findBlock(content)
	if err != nil || !found {
		return nil, false, err
	}
	return content[start:end], true, nil
}

func (f yamlProviderFormat) foreign(content []byte) string {
	pos, indent, found, err := providersAt(content)
	if err != nil || !found {
		return ""
	}
	pad := strings.Repeat(" ", indent)
	for _, l := range splitLines(content[pos:]) {
		t := strings.TrimSpace(l.text)
		if t != "" && !strings.HasPrefix(t, "#") && !strings.HasPrefix(l.text, " ") {
			break
		}
		key, _, ok := strings.Cut(l.text, ":")
		if ok && strings.HasPrefix(key, pad) && !strings.HasPrefix(key, pad+" ") {
			if k := strings.Trim(strings.TrimSpace(key), `"'`); k == "oni" {
				return "providers.oni"
			}
		}
	}
	return ""
}

func (f yamlProviderFormat) put(content []byte, g Endpoint, harness string) ([]byte, []byte, int, error) {
	base, err := dropBlock(content)
	if err != nil {
		return nil, nil, 0, err
	}
	eol := lineEnding(content)
	pos, indent, found, err := providersAt(base)
	if err != nil {
		return nil, nil, 0, err
	}
	lines := f.entry(g, harness)
	if !found {
		nested := make([]string, 0, len(lines)+1)
		nested = append(nested, "providers:")
		for _, l := range lines {
			nested = append(nested, "  "+l)
		}
		lines, indent, pos = nested, 0, len(base)
	}
	block := render(lines, indent, eol)
	if pos == len(base) && len(base) > 0 && base[len(base)-1] != '\n' {
		// The file ends without a newline: the block brings the newline
		// before it and none after, so dropping it gives the file back.
		block = append([]byte(eol), bytes.TrimSuffix(block, []byte(eol))...)
	}
	out, err := spliceBlock(content, base, block, pos)
	if err != nil {
		return nil, nil, 0, err
	}
	part, _, err := f.find(out)
	return out, part, 0, err
}

func (f yamlProviderFormat) drop(content []byte, _ int) ([]byte, error) { return dropBlock(content) }
func (f yamlProviderFormat) empty(content []byte) bool                  { return blockEmpty(content) }

// tomlRootFormat puts root keys at the very top of a TOML file, before any
// table, where root keys must live.
type tomlRootFormat struct {
	lines func(g Endpoint, harness string) []string
	// keys are the root keys and table names Oni's block defines.
	keys []string
}

func (f tomlRootFormat) find(content []byte) ([]byte, bool, error) {
	start, end, found, err := findBlock(content)
	if err != nil || !found {
		return nil, false, err
	}
	return content[start:end], true, nil
}

func (f tomlRootFormat) foreign(content []byte) string {
	root := true
	for _, l := range splitLines(content) {
		t := strings.TrimSpace(l.text)
		if strings.HasPrefix(t, "[") {
			root = false
			name := strings.TrimSpace(strings.Trim(t, "[]"))
			for _, k := range f.keys {
				if name == k || strings.HasPrefix(k, name+".") {
					return "[" + name + "]"
				}
			}
			continue
		}
		key, _, ok := strings.Cut(t, "=")
		if !root || !ok {
			continue
		}
		key = strings.TrimSpace(key)
		for _, k := range f.keys {
			if key == k || strings.HasPrefix(key, k+".") {
				return key
			}
		}
	}
	return ""
}

func (f tomlRootFormat) put(content []byte, g Endpoint, harness string) ([]byte, []byte, int, error) {
	base, err := dropBlock(content)
	if err != nil {
		return nil, nil, 0, err
	}
	out, err := spliceBlock(content, base, render(f.lines(g, harness), 0, lineEnding(content)), 0)
	if err != nil {
		return nil, nil, 0, err
	}
	part, _, err := f.find(out)
	return out, part, 0, err
}

func (f tomlRootFormat) drop(content []byte, _ int) ([]byte, error) { return dropBlock(content) }
func (f tomlRootFormat) empty(content []byte) bool                  { return blockEmpty(content) }

// gateModels is what a wired harness may pick: Oni's routes, then the
// user's favourite exact models.
func gateModels(g Endpoint) []string {
	var out []string
	for _, r := range g.Routes {
		if r != "" && !slices.Contains(out, "oni/"+r) {
			out = append(out, "oni/"+r)
		}
	}
	for _, m := range g.Favourites {
		if m != "" && !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	if len(out) == 0 {
		out = []string{"oni/auto"}
	}
	return out
}

// defaultGateModel is the route a wired harness starts on.
func defaultGateModel(g Endpoint) string {
	if slices.Contains(g.Routes, "auto") || len(g.Routes) == 0 {
		return "oni/auto"
	}
	return "oni/" + g.Routes[0]
}

// gateBase is the endpoint with the client's token in the path, which every
// harness sends whatever its own auth settings do.
func gateBase(g Endpoint) string {
	return strings.TrimRight(g.URL, "/") + "/s/" + g.Token
}

func modelName(id string) string {
	if route, ok := strings.CutPrefix(id, "oni/"); ok {
		return "Oni " + route
	}
	return id
}
