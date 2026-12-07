package harness

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
)

// Oni edits a harness's JSON files as text: it splices its own member or
// array element in and cuts exactly those bytes out again, so every other
// byte of the file keeps the spelling, order and layout its owner gave it.

// jnode is one JSON value with its byte span. Objects keep their members
// and arrays their elements, each with its own span.
type jnode struct {
	kind       byte // '{', '[' or 'v'
	start, end int
	members    []jmember
	elems      []*jnode
}

type jmember struct {
	key      string
	keyStart int
	val      *jnode
}

var errBadJSON = errors.New("it is not valid JSON")

// parseJSONText reads one JSON value that must be the whole document.
func parseJSONText(b []byte) (*jnode, error) {
	if !json.Valid(b) {
		return nil, errBadJSON
	}
	p := &jparser{b: b}
	n, err := p.value()
	if err != nil {
		return nil, err
	}
	return n, nil
}

type jparser struct {
	b []byte
	i int
}

func (p *jparser) space() {
	for p.i < len(p.b) && strings.IndexByte(" \t\r\n", p.b[p.i]) >= 0 {
		p.i++
	}
}

func (p *jparser) value() (*jnode, error) {
	p.space()
	if p.i >= len(p.b) {
		return nil, errBadJSON
	}
	n := &jnode{kind: 'v', start: p.i}
	switch p.b[p.i] {
	case '{':
		n.kind = '{'
		p.i++
		for {
			p.space()
			if p.b[p.i] == '}' {
				p.i++
				break
			}
			keyStart := p.i
			if err := p.str(); err != nil {
				return nil, err
			}
			var key string
			if err := json.Unmarshal(p.b[keyStart:p.i], &key); err != nil {
				return nil, errBadJSON
			}
			p.space()
			p.i++ // ':'
			v, err := p.value()
			if err != nil {
				return nil, err
			}
			n.members = append(n.members, jmember{key, keyStart, v})
			p.space()
			if p.b[p.i] == ',' {
				p.i++
			}
		}
	case '[':
		n.kind = '['
		p.i++
		for {
			p.space()
			if p.b[p.i] == ']' {
				p.i++
				break
			}
			v, err := p.value()
			if err != nil {
				return nil, err
			}
			n.elems = append(n.elems, v)
			p.space()
			if p.b[p.i] == ',' {
				p.i++
			}
		}
	case '"':
		if err := p.str(); err != nil {
			return nil, err
		}
	default:
		for p.i < len(p.b) && strings.IndexByte(",}] \t\r\n", p.b[p.i]) < 0 {
			p.i++
		}
	}
	n.end = p.i
	return n, nil
}

func (p *jparser) str() error {
	if p.b[p.i] != '"' {
		return errBadJSON
	}
	for p.i++; p.i < len(p.b); p.i++ {
		switch p.b[p.i] {
		case '\\':
			p.i++
		case '"':
			p.i++
			return nil
		}
	}
	return errBadJSON
}

func (n *jnode) member(key string) (int, *jnode) {
	for i, m := range n.members {
		if m.key == key {
			return i, m.val
		}
	}
	return -1, nil
}

func splice(b []byte, start, end int, ins []byte) []byte {
	out := make([]byte, 0, len(b)-(end-start)+len(ins))
	out = append(out, b[:start]...)
	out = append(out, ins...)
	return append(out, b[end:]...)
}

// layout is the whitespace that leads the last item of a container, which
// a new item copies so it sits like its neighbours.
func layout(b []byte, open int, starts []int) []byte {
	if len(starts) == 0 {
		return nil
	}
	from := open + 1
	if len(starts) > 1 {
		from = bytes.LastIndexByte(b[:starts[len(starts)-1]], ',') + 1
	}
	return b[from:starts[len(starts)-1]]
}

// shaped writes a value for a container whose items lead with sep: on its
// own lines with their indentation when the container is multi-line, or
// compact when it sits on one line.
func shaped(v any, sep []byte) ([]byte, error) {
	raw, err := marshalPlain(v)
	if err != nil {
		return nil, err
	}
	nl := bytes.LastIndexByte(sep, '\n')
	if nl < 0 {
		return raw, nil
	}
	indent := string(sep[nl+1:])
	unit := "  "
	if strings.HasPrefix(indent, "\t") {
		unit = "\t"
	}
	var out bytes.Buffer
	if err := json.Indent(&out, raw, indent, unit); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// insertItem adds item as the last member or element of container n.
func insertItem(b []byte, n *jnode, starts []int, ends []int, item func(sep []byte) ([]byte, error)) ([]byte, error) {
	sep := layout(b, n.start, starts)
	text, err := item(sep)
	if err != nil {
		return nil, err
	}
	if len(starts) == 0 {
		return splice(b, n.start+1, n.start+1, text), nil
	}
	ins := append([]byte{','}, sep...)
	return splice(b, ends[len(ends)-1], ends[len(ends)-1], append(ins, text...)), nil
}

// removeItem cuts item i out of a container with its separator, the exact
// inverse of insertItem for the last item.
func removeItem(b []byte, starts, ends []int, i int) []byte {
	switch {
	case i > 0:
		return splice(b, ends[i-1], ends[i], nil)
	case len(starts) > 1:
		return splice(b, starts[0], starts[1], nil)
	}
	return splice(b, starts[0], ends[0], nil)
}

func memberSpans(n *jnode) (starts, ends []int) {
	for _, m := range n.members {
		starts = append(starts, m.keyStart)
		ends = append(ends, m.val.end)
	}
	return starts, ends
}

func elemSpans(n *jnode) (starts, ends []int) {
	for _, e := range n.elems {
		starts = append(starts, e.start)
		ends = append(ends, e.end)
	}
	return starts, ends
}

// setMember gives key the value v in object n, replacing the old value in
// place or adding the member last.
func setMember(b []byte, n *jnode, key string, v any) ([]byte, error) {
	if _, old := n.member(key); old != nil {
		text, err := marshalPlain(v)
		if err != nil {
			return nil, err
		}
		was, err := canonical(b[old.start:old.end])
		if err != nil {
			return nil, err
		}
		if now, _ := canonical(text); string(now) == string(was) {
			return b, nil
		}
		return splice(b, old.start, old.end, text), nil
	}
	starts, ends := memberSpans(n)
	return insertItem(b, n, starts, ends, func(sep []byte) ([]byte, error) {
		val, err := shaped(v, sep)
		if err != nil {
			return nil, err
		}
		return append([]byte(quote(key)+": "), val...), nil
	})
}

func deleteMember(b []byte, n *jnode, key string) []byte {
	i, _ := n.member(key)
	if i < 0 {
		return b
	}
	starts, ends := memberSpans(n)
	return removeItem(b, starts, ends, i)
}

// canonical re-encodes a JSON value with sorted keys and no spacing, so two
// spellings of the same value compare equal.
func canonical(raw []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return marshalPlain(v)
}

// marshalPlain encodes without HTML escaping, so URLs read as written.
func marshalPlain(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

// quote is a JSON string literal, which is also a valid YAML double-quoted
// and TOML basic string for the ASCII text Oni writes.
func quote(s string) string {
	b, _ := marshalPlain(s)
	return string(b)
}

// newJSONFile is the file Oni creates when there was none, laid out the way
// people write JSON by hand.
func newJSONFile(b []byte) []byte {
	var out bytes.Buffer
	if json.Indent(&out, b, "", "  ") != nil {
		return b
	}
	return append(out.Bytes(), '\n')
}

// lineEnding is the line ending a text file already uses.
func lineEnding(content []byte) string {
	if bytes.Contains(content, []byte("\r\n")) {
		return "\r\n"
	}
	return "\n"
}

// joinLines ends every line with eol.
func joinLines(lines []string, eol string) string {
	return strings.Join(lines, eol) + eol
}
