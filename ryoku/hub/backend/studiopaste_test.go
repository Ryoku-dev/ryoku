package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"image"
	"image/png"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func studioTestPaste(t *testing.T, id, text string, flags ...string) (studioPasteResult, error) {
	t.Helper()
	out, err := studioCommand(append([]string{"paste", id}, flags...), strings.NewReader(text))
	if err != nil {
		return studioPasteResult{}, err
	}
	return out.(studioPasteResult), nil
}

func studioTestFixture(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "studiopaste", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func studioNear(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestStudioPasteBattlefieldSnippetsAgree(t *testing.T) {
	studioTestHome(t)
	id, _ := studioTestCreate(t, "Battlefield")
	companion := studioTestFixture(t, "emblemsbf-130360-codes.txt")
	load := studioTestFixture(t, "emblemsbf-130360-codes2.txt")
	list := regexp.MustCompile(`(?s)load\((\[.*\])\)`).FindStringSubmatch(load)[1]
	objects := `emblem.emblem.load({"objects":` + list + `});`
	var first studioPasteResult
	for i, text := range []string{companion, load, objects} {
		got, err := studioTestPaste(t, id, text, "--plane", "art0", "--mode", "layers")
		if err != nil {
			t.Fatalf("snippet %d: %v", i, err)
		}
		if got.Format != "battlefield" || got.Source != "emblemsbf.com" || len(got.Assets) != 0 {
			t.Fatalf("snippet %d: %+v", i, got)
		}
		r := got.Report
		if len(got.Layers) != 40 || r.Layers != 40 || r.Exact != 4 || r.StandIn != 36 || r.Skipped != 0 || len(r.Notes) != 1 {
			t.Fatalf("snippet %d report: %+v", i, r)
		}
		if i == 0 {
			first = got
		} else if !reflect.DeepEqual(got.Layers, first.Layers) {
			t.Fatalf("snippet %d differs from the companion snippet", i)
		}
	}
	// art0 is 1120x780: the box is 702 px square from (209, 39), 702/320 px per emblem unit
	s := 702.0 / 320
	bg := first.Layers[0]
	if bg.Kind != "shape" || bg.Src != "shape/circle" || bg.Color != "#000000" || bg.ID != "" || bg.Name != "Circle" || bg.Plane != "art0" {
		t.Fatalf("background circle: %+v", bg)
	}
	if !studioNear(bg.X, (209+132.5443786982249*s)/1120) || !studioNear(bg.Y, (39+140.5917159763314*s)/780) ||
		!studioNear(bg.W, 642.130177514793*s/0.96/1120) || !studioNear(bg.H, 642.130177514793*s/0.96/780) {
		t.Fatalf("background circle placement: %+v", bg)
	}
	stroke := first.Layers[3]
	if stroke.Src != "shape/half-ring" || !stroke.FlipX || !stroke.FlipY || stroke.Opacity != 1 ||
		!studioNear(stroke.X, (209+79.05325443786984*s)/1120) || !studioNear(stroke.W, 17.150659990896678*s/1120) {
		t.Fatalf("stand-in stroke: %+v", stroke)
	}
}

func TestStudioPasteBattlefieldCarriesEveryProperty(t *testing.T) {
	studioTestHome(t)
	id, _ := studioTestCreate(t, "Properties")
	text := `params:{data:'[` +
		`{"opacity":0.5,"angle":90,"flipX":true,"flipY":false,"top":160,"left":160,"width":100,"height":50,"asset":"Triangle","fill":"#ABC"},` +
		`{"opacity":1,"angle":390,"flipX":false,"flipY":true,"top":0,"left":320,"width":10,"height":10,"asset":"Mystery","fill":"red"},` +
		`{"opacity":0.25,"angle":0,"flipX":false,"flipY":false,"top":160,"left":160,"width":40,"height":60,"asset":"Number7","fill":"#123456"},` +
		`{"opacity":1,"angle":0,"flipX":false,"flipY":false,"top":10,"left":10,"width":0,"height":10,"asset":"Circle","fill":"#000000"}` +
		`]'}`
	got, err := studioTestPaste(t, id, text)
	if err != nil {
		t.Fatal(err)
	}
	r := got.Report
	if r.Layers != 3 || r.Exact != 1 || r.StandIn != 2 || r.Skipped != 1 || len(r.Notes) != 3 {
		t.Fatalf("report: %+v", r)
	}
	s := 702.0 / 320
	tri := got.Layers[0]
	lw, lh := 100*s*100/94, 50*s*100/82
	// the library triangle sits 3 units above its viewBox centre; turned 90 degrees that is a
	// step along x
	oy := (47.0 - 50) / 100 * lh
	if tri.Kind != "shape" || tri.Src != "shape/triangle" || tri.Color != "#aabbcc" || tri.Opacity != 0.5 || tri.Rotation != 90 || !tri.FlipX || tri.FlipY ||
		!studioNear(tri.X, (560+oy)/1120) || !studioNear(tri.Y, 390.0/780) || !studioNear(tri.W, lw/1120) || !studioNear(tri.H, lh/780) {
		t.Fatalf("triangle: %+v", tri)
	}
	mystery := got.Layers[1]
	if mystery.Src != "shape/circle" || mystery.Color != "#ffffff" || mystery.Rotation != 30 || !mystery.FlipY ||
		!studioNear(mystery.X, 911.0/1120) || !studioNear(mystery.Y, 39.0/780) || !studioNear(mystery.W, 10*s/1120) {
		t.Fatalf("unknown shape: %+v", mystery)
	}
	digit := got.Layers[2]
	if digit.Kind != "text" || digit.Text != "7" || digit.Src != "" || digit.Color != "#123456" || digit.Opacity != 0.25 {
		t.Fatalf("number: %+v", digit)
	}
	if _, err = studioTestPaste(t, id, text, "--mode", "picture"); err == nil || err.Error() != "Paste the emblem's page link to bring it in as a picture" {
		t.Fatal("picture mode without a link was not refused plainly:", err)
	}
}

func TestStudioBattlefieldTableCoversSampledShapes(t *testing.T) {
	var sample struct {
		Assets []struct {
			Name  string `json:"name"`
			Count int    `json:"count"`
		} `json:"assets"`
	}
	if err := json.Unmarshal([]byte(studioTestFixture(t, "emblemsbf-assets.json")), &sample); err != nil {
		t.Fatal(err)
	}
	if len(sample.Assets) < 100 {
		t.Fatalf("the sample names only %d shapes", len(sample.Assets))
	}
	for i, a := range sample.Assets {
		if i == 150 {
			break
		}
		if _, known := studioBFLookup(a.Name); !known {
			t.Errorf("sampled shape %q (used %d times) has no Ryoku twin", a.Name, a.Count)
		}
	}
	var manifest struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	raw, err := os.ReadFile(filepath.Join("..", "quickshell", "studio", "library", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	library := map[string]bool{}
	for _, item := range manifest.Items {
		library[item.ID] = true
	}
	shapes := []studioBFShape{studioBFStandIn("shape/circle")}
	for _, s := range studioBFShapes {
		shapes = append(shapes, s)
	}
	for _, f := range studioBFFamilies {
		shapes = append(shapes, f.Shape)
	}
	for _, s := range shapes {
		if (s.Text == "") == (s.ID == "") || (s.ID != "" && !library[s.ID]) {
			t.Errorf("shape %+v names nothing in the library", s)
		}
		if s.Exact && (s.Box[0] < 0 || s.Box[1] < 0 || s.Box[2] > 100 || s.Box[3] > 100 || s.Box[2] <= s.Box[0] || s.Box[3] <= s.Box[1]) {
			t.Errorf("exact shape %q has a bad box", s.ID)
		}
	}
}

func TestStudioPasteGTAEmblem(t *testing.T) {
	studioTestHome(t)
	id, dir := studioTestCreate(t, "GTA")
	got, err := studioTestPaste(t, id, studioTestFixture(t, "gtalogo-9149-codes.txt"), "--plane", "emblem")
	if err != nil {
		t.Fatal(err)
	}
	if got.Format != "gta" || got.Source != "gtalogo.com" || len(got.Layers) != 1 || len(got.Assets) != 1 || got.Report.Layers != 1 {
		t.Fatalf("paste: %+v", got)
	}
	l := got.Layers[0]
	info, ok := got.Assets[l.Src]
	if !ok || l.Kind != "image" || l.Color != "" || l.Plane != "emblem" || !strings.HasSuffix(l.Src, ".svg") ||
		!reflect.DeepEqual(info, studioAsset{Width: 512, Height: 512, Frames: 1, Durations: []int{0}}) ||
		!studioNear(l.X, 0.5) || !studioNear(l.W, 0.9) || !studioNear(l.H, 0.9) {
		t.Fatalf("layer %+v asset %+v", l, info)
	}
	path := filepath.Join(dir, "assets", l.Src)
	st, err := os.Stat(path)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatal("asset not stored privately", err)
	}
	stored, _ := os.ReadFile(path)
	if counts := studioTestSVGCount(t, stored); counts["path"] != 47 || counts["rect"] != 1 {
		t.Fatalf("sanitized picture lost its paths: %v", counts)
	}
	if !bytes.Contains(stored, []byte(`viewBox="0 0 512 512"`)) {
		t.Fatal("no viewBox derived from width and height")
	}
}

// studioTestSVGCount re-reads sanitized markup and counts its elements
func studioTestSVGCount(t *testing.T, data []byte) map[string]int {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(data))
	counts := map[string]int{}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return counts
		}
		if err != nil {
			t.Fatal("sanitized SVG does not parse:", err)
		}
		if el, ok := tok.(xml.StartElement); ok {
			if el.Name.Space != studioSVGNamespace {
				t.Fatalf("element %v left the SVG namespace", el.Name)
			}
			counts[el.Name.Local]++
		}
	}
}

func TestStudioPasteSVGWithGradients(t *testing.T) {
	studioTestHome(t)
	id, dir := studioTestCreate(t, "Icon")
	text := "Copied from Iconify:\n" + `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="1em" height="0.5em" viewBox="0 0 48 24" class="iconify">` +
		`<title>flag</title><desc>a flag</desc><metadata><x/></metadata>` +
		`<defs><linearGradient id="g1" x1="0" y1="0" x2="1" y2="1" gradientUnits="objectBoundingBox"><stop offset="0" stop-color="#f00"/><stop offset="1" stop-color="#00f" stop-opacity=".5"/></linearGradient>` +
		`<radialGradient id="g2" cx="12" cy="12" r="10"><stop offset="0" style="stop-color:#fff"/></radialGradient></defs>` +
		`<path id="drop-me" d="M0 0h48v24H0z" fill="url(#g1)" data-x="1"/><circle cx="12" cy="12" r="5" style="fill:url(#g2);stroke:currentColor;stroke-width:2"/>` +
		`<text x="1" y="1">hi</text></svg>`
	got, err := studioTestPaste(t, id, text, "--plane", "art2")
	if err != nil {
		t.Fatal(err)
	}
	l := got.Layers[0]
	if got.Format != "svg" || got.Source != "svg" || l.Kind != "image" || !studioNear(l.W, 702.0/1120) || !studioNear(l.H, 351.0/780) ||
		!reflect.DeepEqual(got.Assets[l.Src], studioAsset{Width: 48, Height: 24, Frames: 1, Durations: []int{0}}) {
		t.Fatalf("paste: %+v", got)
	}
	if len(got.Report.Notes) != 1 || !strings.Contains(got.Report.Notes[0], "metadata, text") {
		t.Fatalf("notes: %v", got.Report.Notes)
	}
	stored, err := os.ReadFile(filepath.Join(dir, "assets", l.Src))
	if err != nil {
		t.Fatal(err)
	}
	counts := studioTestSVGCount(t, stored)
	if counts["linearGradient"] != 1 || counts["radialGradient"] != 1 || counts["stop"] != 3 || counts["path"] != 1 || counts["circle"] != 1 ||
		counts["title"]+counts["desc"]+counts["metadata"]+counts["text"] != 0 {
		t.Fatalf("elements: %v", counts)
	}
	for _, want := range []string{`fill="url(#g1)"`, `fill="url(#g2)"`, `id="g1"`, `stop-color="#fff"`, `stroke="currentColor"`} {
		if !bytes.Contains(stored, []byte(want)) {
			t.Fatalf("sanitized picture lacks %s:\n%s", want, stored)
		}
	}
	for _, gone := range []string{"drop-me", "class", "data-x", "xlink", "style", "1em"} {
		if bytes.Contains(stored, []byte(gone)) {
			t.Fatalf("sanitized picture kept %s:\n%s", gone, stored)
		}
	}
}

func TestStudioSanitizeSVGRefusesHostileMarkup(t *testing.T) {
	const box = `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 10 10">`
	for name, text := range map[string]string{
		"script":           box + `<script>alert(1)</script></svg>`,
		"onload":           `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10" onload="alert(1)"/>`,
		"onclick":          box + `<path d="M0 0" onClick="alert(1)"/></svg>`,
		"xlink href":       box + `<linearGradient id="g" xlink:href="http://evil.example/a.svg#g"/></svg>`,
		"href":             box + `<linearGradient id="g" href="#other"/></svg>`,
		"foreignObject":    box + `<foreignObject><div xmlns="http://www.w3.org/1999/xhtml">x</div></foreignObject></svg>`,
		"image":            box + `<image width="10" height="10"/></svg>`,
		"use":              box + `<use x="1"/></svg>`,
		"style element":    box + `<style>path{fill:red}</style></svg>`,
		"style url":        box + `<path d="M0 0" style="fill:url(http://evil.example/x)"/></svg>`,
		"fill url":         box + `<path d="M0 0" fill="url(https://evil.example/#g)"/></svg>`,
		"mask url":         box + `<path d="M0 0" mask="url(file:///etc/passwd)"/></svg>`,
		"missing gradient": box + `<path d="M0 0" fill="url(#nowhere)"/></svg>`,
		"animate":          box + `<path d="M0 0"><animate attributeName="d"/></path></svg>`,
		"set":              box + `<set attributeName="fill" to="red"/></svg>`,
		"link":             box + `<a><path d="M0 0"/></a></svg>`,
		"hidden script":    box + `<metadata><script>alert(1)</script></metadata></svg>`,
		"entity bomb":      `<?xml version="1.0"?><!DOCTYPE lolz [<!ENTITY lol "lol"><!ENTITY lol2 "&lol;&lol;&lol;&lol;">]>` + box + `<g>&lol2;</g></svg>`,
		"inner doctype":    box + `<!DOCTYPE x [<!ENTITY a "b">]><g/></svg>`,
		"entity use":       box + `<g>&lol;</g></svg>`,
		"instruction":      box + `<?xml-stylesheet href="a.css"?></svg>`,
		"infinite":         box + `<path d="M0 0L1e999 1"/></svg>`,
		"no size":          `<svg xmlns="http://www.w3.org/2000/svg"><path d="M0 0"/></svg>`,
		"percent size":     `<svg xmlns="http://www.w3.org/2000/svg" width="100%" height="100%"><path d="M0 0"/></svg>`,
		"unclosed":         box + `<path d="M0 0">`,
		"too many":         box + strings.Repeat(`<g/>`, 25000) + `</svg>`,
		"too deep":         box + strings.Repeat(`<g>`, 70) + strings.Repeat(`</g>`, 70) + `</svg>`,
	} {
		if _, err := studioSanitizeSVG(text); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	studioTestHome(t)
	id, dir := studioTestCreate(t, "Hostile")
	if _, err := studioTestPaste(t, id, box+`<script>alert(1)</script></svg>`); err == nil {
		t.Fatal("hostile paste accepted")
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "assets")); len(entries) != 0 {
		t.Fatal("a refused paste stored a file")
	}
}

func TestStudioPasteLinks(t *testing.T) {
	for _, c := range []struct{ text, host, base, emblem string }{
		{"https://en.emblemsbf.com/emblem-130277.html", "en.emblemsbf.com", "emblemsbf.com", "130277"},
		{"  https://emblemsbf.com/emblem-7.html\n", "emblemsbf.com", "emblemsbf.com", "7"},
		{"https://de.gtalogo.com/emblem-9149.html#codes", "de.gtalogo.com", "gtalogo.com", "9149"},
		{"en.gtalogo.com/emblem-9149.html", "en.gtalogo.com", "gtalogo.com", "9149"},
	} {
		host, base, emblem, isLink, err := studioPasteLink(c.text)
		if !isLink || err != nil || host != c.host || base != c.base || emblem != c.emblem {
			t.Errorf("%q: %q %q %q %v %v", c.text, host, base, emblem, isLink, err)
		}
	}
	for _, text := range []string{
		"https://evil.example/emblem-1.html",
		"https://en.emblemsbf.com.evil.example/emblem-1.html",
		"https://user@en.emblemsbf.com/emblem-1.html",
		"http://en.emblemsbf.com/emblem-1.html",
		"https://en.emblemsbf.com/img/1.webp",
		"https://eng.gtalogo.com/emblem-1.html",
		"https://en.emblemsbf.com/emblem-1.html/../../x",
	} {
		if _, _, _, isLink, err := studioPasteLink(text); !isLink || err == nil {
			t.Errorf("%q was not refused", text)
		}
	}
	if _, _, _, isLink, _ := studioPasteLink("var svgData='abc'"); isLink {
		t.Error("a snippet was taken for a link")
	}
}

func studioTestOrigin(t *testing.T, handler http.HandlerFunc) *[]string {
	t.Helper()
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Host+" "+r.URL.Path)
		handler(w, r)
	}))
	t.Cleanup(srv.Close)
	saved := studioPasteOrigin
	studioPasteOrigin = func(string) string { return srv.URL }
	t.Cleanup(func() { studioPasteOrigin = saved })
	return &seen
}

func TestStudioFetchEmblemStaysOnItsHost(t *testing.T) {
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("elsewhere")) }))
	defer elsewhere.Close()
	seen := studioTestOrigin(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/img/1.webp":
			_, _ = w.Write([]byte("picture"))
		case "/img/2.webp":
			http.Redirect(w, r, "/img/1.webp", http.StatusFound)
		case "/img/3.webp":
			http.Redirect(w, r, elsewhere.URL+"/img/1.webp", http.StatusFound)
		case "/img/4.webp":
			_, _ = w.Write(make([]byte, studioLinkLimit+1))
		default:
			http.NotFound(w, r)
		}
	})
	if raw, err := studioFetchEmblem("en.emblemsbf.com", "emblemsbf.com", "1"); err != nil || string(raw) != "picture" {
		t.Fatal(string(raw), err)
	}
	if raw, err := studioFetchEmblem("en.emblemsbf.com", "emblemsbf.com", "2"); err != nil || string(raw) != "picture" {
		t.Fatal("same-host redirect", string(raw), err)
	}
	if _, err := studioFetchEmblem("en.emblemsbf.com", "emblemsbf.com", "3"); err == nil {
		t.Fatal("followed a redirect off the emblem's host")
	}
	if _, err := studioFetchEmblem("en.emblemsbf.com", "emblemsbf.com", "4"); err == nil || err.Error() != "This emblem's picture is larger than 8 MB" {
		t.Fatal("oversized picture", err)
	}
	if _, err := studioFetchEmblem("en.emblemsbf.com", "emblemsbf.com", "5"); err == nil || err.Error() != "emblemsbf.com has no picture for this emblem" {
		t.Fatal("missing picture", err)
	}
	for _, s := range *seen {
		if !strings.Contains(s, " /img/") {
			t.Fatalf("asked the site for %q", s)
		}
	}
}

func TestStudioPasteLinkImportsPicture(t *testing.T) {
	for _, tool := range []string{"bwrap", "img2webp", "dwebp", "cwebp"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
	}
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewNRGBA(image.Rect(0, 0, 30, 20))); err != nil {
		t.Fatal(err)
	}
	seen := studioTestOrigin(t, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(picture.Bytes()) })
	studioTestHome(t)
	id, _ := studioTestCreate(t, "Linked")
	if _, err := studioTestPaste(t, id, "https://en.emblemsbf.com/emblem-42.html", "--mode", "layers"); err == nil {
		t.Fatal("a link was turned into layers")
	}
	got, err := studioTestPaste(t, id, "https://en.emblemsbf.com/emblem-42.html", "--mode", "picture")
	if err != nil {
		t.Fatal(err)
	}
	l := got.Layers[0]
	if got.Format != "link" || got.Source != "emblemsbf.com" || l.Kind != "image" || !strings.HasSuffix(l.Src, ".png") ||
		got.Assets[l.Src].Width != 30 || !studioNear(l.W, 702.0/1120) || !studioNear(l.H, 468.0/780) {
		t.Fatalf("paste: %+v", got)
	}
	if len(*seen) != 1 || !strings.HasSuffix((*seen)[0], " /img/42.webp") {
		t.Fatalf("requests: %v", *seen)
	}
}

func TestStudioPasteRefusesTheUnknown(t *testing.T) {
	studioTestHome(t)
	id, _ := studioTestCreate(t, "Unknown")
	for _, text := range []string{"", "hello there", `{"objects":"none"}`, "data:'[not json'"} {
		if _, err := studioTestPaste(t, id, text); !errors.Is(err, errStudioPasteUnknown) {
			t.Errorf("%q: %v", text, err)
		}
	}
	if _, err := studioTestPaste(t, id, strings.Repeat("a", studioPasteLimit+1)); err == nil || !strings.Contains(err.Error(), "4 MB") {
		t.Fatal("oversized paste", err)
	}
	if _, err := studioTestPaste(t, id, "<svg/>", "--plane", "nowhere"); err == nil {
		t.Fatal("unknown plane accepted")
	}
	if _, err := studioTestPaste(t, "000000000000", "<svg/>"); err == nil {
		t.Fatal("missing project accepted")
	}
}

func TestStudioSaveKeepsSVGPictures(t *testing.T) {
	studioTestHome(t)
	id, _ := studioTestCreate(t, "Vector")
	got, err := studioTestPaste(t, id, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 2000 1000"><rect width="2000" height="1000" fill="#f80"/></svg>`)
	if err != nil {
		t.Fatal(err)
	}
	p, _, err := studioLoad(id)
	if err != nil {
		t.Fatal(err)
	}
	l := got.Layers[0]
	l.ID, l.Group = "lsvg1", "g0001"
	p.Layers = append(p.Layers, l)
	p.Assets = got.Assets
	if err = studioTestSave(id, p); err != nil {
		t.Fatal(err)
	}
	loaded, _, err := studioLoad(id)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded.Layers, p.Layers) || !reflect.DeepEqual(loaded.Assets[l.Src], studioAsset{Width: 1024, Height: 512, Frames: 1, Durations: []int{0}}) {
		t.Fatalf("svg layer did not round trip: %+v %+v", loaded.Layers, loaded.Assets)
	}
	dup, err := studioDuplicate(id)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = studioLoad(dup); err != nil {
		t.Fatal("duplicate lost the svg picture:", err)
	}
}
