package main

// Pasted SVG is untrusted text: it is read as an XML token stream, checked element by
// element against a short list of drawing parts, and written out again as a fresh minimal
// SVG. Anything that could run code, load a file or reach the network is refused outright
// rather than stripped, so a reader never wears a picture that silently differs from what
// they pasted for a reason they can't see.

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	studioSVGOutputLimit  = 1 << 20
	studioSVGElementLimit = 20000
	studioSVGDepthLimit   = 64
	studioSVGNamespace    = "http://www.w3.org/2000/svg"
)

var (
	studioSVGElements = map[string]bool{
		"svg": true, "g": true, "defs": true, "path": true, "rect": true, "circle": true, "ellipse": true,
		"line": true, "polyline": true, "polygon": true, "linearGradient": true, "radialGradient": true, "stop": true,
	}
	studioSVGDropped = map[string]bool{"title": true, "desc": true}
	studioSVGRefused = map[string]bool{
		"script": true, "foreignobject": true, "image": true, "use": true, "style": true, "set": true, "a": true,
		"iframe": true, "object": true, "embed": true, "audio": true, "video": true, "feimage": true, "handler": true,
		"listener": true,
	}
	// attributes whose value is made of numbers; each one must be finite
	studioSVGNumeric = map[string]bool{
		"d": true, "x": true, "y": true, "x1": true, "y1": true, "x2": true, "y2": true, "cx": true, "cy": true,
		"r": true, "rx": true, "ry": true, "width": true, "height": true, "points": true, "viewBox": true,
		"transform": true, "fill-opacity": true, "stroke-width": true, "stroke-opacity": true,
		"stroke-miterlimit": true, "opacity": true, "offset": true, "stop-opacity": true, "gradientTransform": true,
	}
	studioSVGPaint = map[string]bool{
		"fill": true, "fill-rule": true, "stroke": true, "stroke-linecap": true, "stroke-linejoin": true,
		"stop-color": true, "gradientUnits": true, "clip-rule": true, "version": true,
	}
	studioSVGNumber  = regexp.MustCompile(`[-+]?(?:\d+\.?\d*|\.\d+)(?:[eE][-+]?\d+)?`)
	studioSVGLocal   = regexp.MustCompile(`^url\(\s*#([A-Za-z_][A-Za-z0-9_.:-]{0,63})\s*\)$`)
	studioSVGIDValue = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.:-]{0,63}$`)
	studioSVGLength  = regexp.MustCompile(`^\s*([0-9]*\.?[0-9]+(?:[eE][-+]?[0-9]+)?)\s*(px)?\s*$`)
	studioSVGPlain   = regexp.MustCompile(`^[#A-Za-z0-9 ,.()%_:-]*$`)
)

// studioSVG is a sanitized picture: its markup and its own size taken from the viewBox
type studioSVG struct {
	Data          []byte
	Width, Height float64
	Dropped       []string
}

type studioSVGNode struct {
	name     string
	attrs    [][2]string
	children []*studioSVGNode
}

var errStudioSVGBroken = errors.New("This SVG isn't complete or well-formed, so Ryoku can't read it")

func studioSVGRefuse(what string) error {
	return fmt.Errorf("Ryoku won't bring in this SVG because it %s", what)
}

// studioSanitizeSVG reads the first <svg> element of text and writes it out again with only
// the drawing parts Ryoku allows
func studioSanitizeSVG(text string) (studioSVG, error) {
	var out studioSVG
	start := strings.Index(text, "<svg")
	if start < 0 {
		return out, errStudioSVGBroken
	}
	head := strings.ToUpper(text[:start])
	if strings.Contains(head, "<!DOCTYPE") || strings.Contains(head, "<!ENTITY") {
		return out, studioSVGRefuse("declares its own document type or entities")
	}
	dec := xml.NewDecoder(strings.NewReader(text[start:]))
	dec.Strict = true
	var (
		stack    []*studioSVGNode
		root     *studioSVGNode
		skip     int
		elements int
	)
	dropped, gradient, refs := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for root == nil || len(stack) > 0 {
		tok, err := dec.Token()
		if err == io.EOF {
			return out, errStudioSVGBroken
		}
		if err != nil {
			if strings.Contains(err.Error(), "entity") {
				return out, studioSVGRefuse("uses entities")
			}
			return out, errStudioSVGBroken
		}
		switch t := tok.(type) {
		case xml.Directive:
			return out, studioSVGRefuse("declares its own document type or entities")
		case xml.ProcInst:
			return out, studioSVGRefuse("carries processing instructions")
		case xml.StartElement:
			elements++
			if elements > studioSVGElementLimit {
				return out, studioSVGRefuse(fmt.Sprintf("has more than %d parts", studioSVGElementLimit))
			}
			if len(stack)+skip >= studioSVGDepthLimit {
				return out, studioSVGRefuse(fmt.Sprintf("nests deeper than %d levels", studioSVGDepthLimit))
			}
			local := t.Name.Local
			lower := strings.ToLower(local)
			if studioSVGRefused[lower] || strings.HasPrefix(lower, "animate") {
				return out, studioSVGRefuse("contains a <" + local + "> element")
			}
			node := &studioSVGNode{name: local}
			if err := studioSVGAttrs(t, node, refs); err != nil {
				return out, err
			}
			if root == nil && (local != "svg" || (t.Name.Space != "" && t.Name.Space != studioSVGNamespace)) {
				return out, errStudioSVGBroken
			}
			keep := skip == 0 && (t.Name.Space == "" || t.Name.Space == studioSVGNamespace) && studioSVGElements[local]
			if !keep {
				if skip == 0 && !studioSVGDropped[local] {
					dropped[local] = true
				}
				skip++
				continue
			}
			if local == "linearGradient" || local == "radialGradient" {
				for _, a := range node.attrs {
					if a[0] == "id" {
						gradient[a[1]] = true
					}
				}
			} else {
				node.attrs = studioSVGWithout(node.attrs, "id")
			}
			if root == nil {
				root = node
			} else {
				parent := stack[len(stack)-1]
				parent.children = append(parent.children, node)
			}
			stack = append(stack, node)
		case xml.EndElement:
			if skip > 0 {
				skip--
				continue
			}
			stack = stack[:len(stack)-1]
		}
	}
	for id := range refs {
		if !gradient[id] {
			return out, studioSVGRefuse("points at #" + id + ", which is not one of its own gradients")
		}
	}
	box, err := studioSVGViewBox(root)
	if err != nil {
		return out, err
	}
	out.Width, out.Height = box[2], box[3]
	root.attrs = studioSVGWithout(root.attrs, "viewBox", "width", "height", "x", "y", "version", "xmlns")
	var b bytes.Buffer
	fmt.Fprintf(&b, `<svg xmlns="%s" viewBox="%s" width="%s" height="%s"`, studioSVGNamespace,
		studioSVGFloats(box[:]), studioSVGFloat(box[2]), studioSVGFloat(box[3]))
	studioSVGWriteAttrs(&b, root.attrs)
	b.WriteByte('>')
	for _, c := range root.children {
		studioSVGWrite(&b, c)
	}
	b.WriteString("</svg>")
	if b.Len() > studioSVGOutputLimit {
		return out, studioSVGRefuse("is larger than 1 MB")
	}
	out.Data = b.Bytes()
	for name := range dropped {
		out.Dropped = append(out.Dropped, name)
	}
	sort.Strings(out.Dropped)
	return out, nil
}

// studioSVGAttrs checks every attribute of an element, kept or not, and keeps the allowed ones
func studioSVGAttrs(t xml.StartElement, node *studioSVGNode, refs map[string]bool) error {
	for _, a := range t.Attr {
		local := a.Name.Local
		lower := strings.ToLower(local)
		if lower == "href" || strings.HasSuffix(lower, ":href") {
			return studioSVGRefuse("links to another file or address")
		}
		if strings.HasPrefix(lower, "on") {
			return studioSVGRefuse("carries an event handler (" + local + ")")
		}
		if a.Name.Space == "xmlns" || (a.Name.Space == "" && local == "xmlns") {
			continue
		}
		svg := a.Name.Space == "" || a.Name.Space == studioSVGNamespace
		if svg && local == "style" {
			for _, decl := range strings.Split(a.Value, ";") {
				name, value, _ := strings.Cut(decl, ":")
				name, value = strings.TrimSpace(name), strings.TrimSpace(value)
				if err := studioSVGValue(name, value, refs); err != nil {
					return err
				}
				if err := studioSVGKeep(node, name, value); err != nil {
					return err
				}
			}
			continue
		}
		if err := studioSVGValue(local, a.Value, refs); err != nil {
			return err
		}
		if svg {
			if err := studioSVGKeep(node, local, a.Value); err != nil {
				return err
			}
		}
	}
	return nil
}

// studioSVGValue lets a value point only inside the picture; fill and stroke may name one of
// its own gradients, and other local references go with the attribute that is not kept
func studioSVGValue(name, value string, refs map[string]bool) error {
	lower := strings.ToLower(value)
	if !strings.Contains(lower, "url(") && !strings.Contains(lower, "javascript:") {
		return nil
	}
	m := studioSVGLocal.FindStringSubmatch(strings.TrimSpace(value))
	if m == nil {
		return studioSVGRefuse("points at something outside the picture")
	}
	if name == "fill" || name == "stroke" {
		refs[m[1]] = true
	}
	return nil
}

// studioSVGKeep adds one allowed attribute, checking that its numbers are finite and its
// words plain
func studioSVGKeep(node *studioSVGNode, name, value string) error {
	value = strings.TrimSpace(value)
	switch {
	case studioSVGNumeric[name]:
		for _, n := range studioSVGNumber.FindAllString(value, -1) {
			if f, err := strconv.ParseFloat(n, 64); err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
				return studioSVGRefuse("has a number too large to draw")
			}
		}
	case studioSVGPaint[name]:
		if !studioSVGPlain.MatchString(value) {
			return studioSVGRefuse("has an attribute Ryoku can't read safely")
		}
	case name != "id" || !studioSVGIDValue.MatchString(value):
		return nil
	}
	node.attrs = append(studioSVGWithout(node.attrs, name), [2]string{name, value})
	return nil
}

func studioSVGWithout(attrs [][2]string, names ...string) [][2]string {
	out := attrs[:0:0]
	for _, a := range attrs {
		drop := false
		for _, n := range names {
			drop = drop || a[0] == n
		}
		if !drop {
			out = append(out, a)
		}
	}
	return out
}

// studioSVGViewBox reads the root's viewBox, or makes one from its width and height
func studioSVGViewBox(root *studioSVGNode) ([4]float64, error) {
	var box [4]float64
	get := func(name string) (string, bool) {
		for _, a := range root.attrs {
			if a[0] == name {
				return a[1], true
			}
		}
		return "", false
	}
	if v, ok := get("viewBox"); ok {
		nums := studioSVGNumber.FindAllString(v, -1)
		if len(nums) == 4 {
			for i, n := range nums {
				box[i], _ = strconv.ParseFloat(n, 64)
			}
			if box[2] > 0 && box[3] > 0 {
				return box, nil
			}
		}
		return box, studioSVGRefuse("has an unreadable viewBox")
	}
	w, wok := get("width")
	h, hok := get("height")
	if wok && hok {
		mw, mh := studioSVGLength.FindStringSubmatch(w), studioSVGLength.FindStringSubmatch(h)
		if mw != nil && mh != nil {
			box[2], _ = strconv.ParseFloat(mw[1], 64)
			box[3], _ = strconv.ParseFloat(mh[1], 64)
			if box[2] > 0 && box[3] > 0 {
				return box, nil
			}
		}
	}
	return box, studioSVGRefuse("has neither a viewBox nor a width and height in pixels")
}

func studioSVGWrite(b *bytes.Buffer, n *studioSVGNode) {
	b.WriteByte('<')
	b.WriteString(n.name)
	studioSVGWriteAttrs(b, n.attrs)
	if len(n.children) == 0 {
		b.WriteString("/>")
		return
	}
	b.WriteByte('>')
	for _, c := range n.children {
		studioSVGWrite(b, c)
	}
	b.WriteString("</")
	b.WriteString(n.name)
	b.WriteByte('>')
}

func studioSVGWriteAttrs(b *bytes.Buffer, attrs [][2]string) {
	for _, a := range attrs {
		b.WriteByte(' ')
		b.WriteString(a[0])
		b.WriteString(`="`)
		_ = xml.EscapeText(b, []byte(a[1]))
		b.WriteByte('"')
	}
}

func studioSVGFloat(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func studioSVGFloats(fs []float64) string {
	parts := make([]string, len(fs))
	for i, f := range fs {
		parts[i] = studioSVGFloat(f)
	}
	return strings.Join(parts, " ")
}
