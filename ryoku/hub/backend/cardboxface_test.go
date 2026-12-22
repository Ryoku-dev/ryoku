package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func cbSolidPNG(t *testing.T, w, h int, c color.RGBA) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

const cbFaceQML = `import QtQuick
Item {
    property real time: 0
    property real loop: 2
    property bool playing: false
    property var colors: ({})
    property var planes: ({})
    property var card: ({})
    width: 630; height: 880
    Rectangle { anchors.fill: parent; color: colors.plate }
    ShaderEffectSource { x: 0; y: 0; width: 630; height: 300; sourceItem: planes.background }
    Rectangle { x: 0; y: 300; width: 210; height: 300; color: colors.accent }
    Rectangle { x: 210; y: 300; width: 210; height: 300; color: colors.ink }
    Rectangle { x: 420; y: 300; width: 210; height: 300; color: colors.rim }
    Rectangle { x: 0; y: 600; width: 315; height: 280; color: card.tagline === "Quiet" && card.epithet === "Fox" && card.name === "Face Test" ? "#00ff00" : "#ff00ff" }
    Rectangle { x: 315; y: 600; width: 315; height: 280
        color: card.power === 0 && card.threads === 0 && card.ramGb === 0 && card.typeLine === "" && card.tier.name === "" ? "#00ffff" : "#ff00ff" }
}
`

// A Studio face draws in the box from the data names Studio gives it.
func TestCardboxFaceGetsStudioData(t *testing.T) {
	a := cbEnv(t)
	cbGate(t)
	studio := `{"loop":2,"tagline":"Quiet","epithet":"Fox","palette":{"ink":"#00ff80","accent":"#ff8000","plate":"#101010","rim":"#8000ff"}}`
	card := cbStoreWith(t, a, strings.Replace(cfManifest(a.id, 1, "Face Test"), "Box Test", "Face Test", 1), cbFaceQML,
		cfFile{name: "planes/background.png", body: cbSolidPNG(t, 1260, 600, color.RGBA{255, 0, 0, 255})},
		cfFile{name: "studio.json", body: studio})
	if err := cardboxRenderStored(filepath.Base(card)); err != nil {
		note, _ := os.ReadFile(filepath.Join(card, "render.json"))
		t.Fatal(err, string(note))
	}
	img, err := png.Decode(bytes.NewReader(mustRead(t, filepath.Join(card, "poster.png"))))
	if err != nil {
		t.Fatal(err)
	}
	// the poster is the card at half size
	for name, probe := range map[string]struct {
		x, y    int
		r, g, b uint32
	}{
		"plane":   {100, 60, 255, 0, 0},
		"accent":  {50, 225, 255, 128, 0},
		"ink":     {160, 225, 0, 255, 128},
		"rim":     {260, 225, 128, 0, 255},
		"words":   {50, 370, 0, 255, 0},
		"nothing": {260, 370, 0, 255, 255},
	} {
		cr, cg, cb, _ := img.At(probe.x, probe.y).RGBA()
		near := func(got, want uint32) bool { return got>>8+30 > want && got>>8 < want+30 }
		if !near(cr, probe.r) || !near(cg, probe.g) || !near(cb, probe.b) {
			t.Errorf("%s: pixel %d,%d is %d %d %d, want %d %d %d", name, probe.x, probe.y, cr>>8, cg>>8, cb>>8, probe.r, probe.g, probe.b)
		}
	}
}

// The host argument holds exactly the listed fields, and nothing from this machine.
func TestCardboxHostArgumentHoldsOnlyListedFields(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "planes"), 0700)
	for _, n := range []string{"background.png", "art0.webp", "glow.png", "evil.png", "../x.png"} {
		os.WriteFile(filepath.Join(dir, "planes", filepath.Base(n)), []byte("x"), 0600)
	}
	zipb := cfZip(t, cfFile{name: "studio.json", body: `{"loop":9,"tagline":"Hi","epithet":"","palette":{"ink":"red","accent":"#FFAA00"}}`})
	var a cardboxHostArg
	a.Card.Name = "Card"
	cardboxFaceData(&a, zipb, dir)
	raw, _ := json.Marshal(a)
	var top map[string]json.RawMessage
	json.Unmarshal(raw, &top)
	keys := func(m map[string]json.RawMessage) []string {
		var out []string
		for k := range m {
			out = append(out, k)
		}
		slices.Sort(out)
		return out
	}
	want := func(l []string) []string { c := slices.Clone(l); slices.Sort(c); return c }
	if !slices.Equal(keys(top), want(cardboxFaceFields.Top)) {
		t.Fatalf("host argument fields %v, listed %v", keys(top), cardboxFaceFields.Top)
	}
	var card, colors map[string]json.RawMessage
	json.Unmarshal(top["card"], &card)
	json.Unmarshal(top["colors"], &colors)
	if !slices.Equal(keys(card), want(cardboxFaceFields.Card)) || !slices.Equal(keys(colors), want(cardboxFaceFields.Colors)) {
		t.Fatalf("card %v colors %v", keys(card), keys(colors))
	}
	if a.Loop != cardboxLoopSeconds || a.Colors["ink"] != studioDefaultPalette.Ink || a.Colors["accent"] != "#ffaa00" {
		t.Fatalf("a loop out of range and a bad colour fall back: %v %v", a.Loop, a.Colors)
	}
	if len(a.Planes) != 2 || a.Planes["background"] != "planes/background.png" || a.Planes["art0"] != "planes/art0.webp" {
		t.Fatalf("only named planes travel: %v", a.Planes)
	}
	// nothing of this machine is in it
	host, _ := os.Hostname()
	me, _ := user.Current()
	for _, secret := range []string{host, me.Username, me.HomeDir, os.Getenv("HOME")} {
		if len(secret) > 3 && strings.Contains(string(raw), secret) {
			t.Fatalf("the host argument holds %q", secret)
		}
	}
	for _, f := range []string{"/etc/machine-id", "/sys/class/dmi/id/product_serial"} {
		if b, e := os.ReadFile(f); e == nil && len(strings.TrimSpace(string(b))) > 3 && strings.Contains(string(raw), strings.TrimSpace(string(b))) {
			t.Fatalf("the host argument holds the contents of %s", f)
		}
	}
}

// A moving plane is an animated WebP; the face sees the frame for its time.
func TestCardboxFaceMovingPlane(t *testing.T) {
	a := cbEnv(t)
	cbGate(t)
	dir := t.TempDir()
	var files []string
	for i, c := range []color.RGBA{{255, 0, 0, 255}, {0, 0, 255, 255}} {
		p := filepath.Join(dir, string(rune('a'+i))+".png")
		os.WriteFile(p, []byte(cbSolidPNG(t, 560, 390, c)), 0600)
		files = append(files, p)
	}
	webp, err := studioAnimatedWebP(t.Context(), files, []int{500, 500}, filepath.Join(dir, "m.webp"), maxMovingBytes, true)
	if err != nil {
		t.Skip("cannot build an animated WebP here:", err)
	}
	face := strings.Replace(cbFaceQML, "sourceItem: planes.background", "sourceItem: planes.art0", 1)
	card := cbStoreWith(t, a, strings.Replace(cfManifest(a.id, 1, "Face Test"), "Box Test", "Face Test", 1), face,
		cfFile{name: "planes/art0.webp", body: string(webp)}, cfFile{name: "studio.json", body: `{"loop":2}`})
	if err := cardboxRenderStored(filepath.Base(card)); err != nil {
		note, _ := os.ReadFile(filepath.Join(card, "render.json"))
		t.Fatal(err, string(note))
	}
	img, err := png.Decode(bytes.NewReader(mustRead(t, filepath.Join(card, "poster.png"))))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := img.At(100, 60).RGBA()
	if r>>8 < 200 || g>>8 > 60 || b>>8 > 60 {
		t.Fatalf("the poster is the plane's first frame, red: got %d %d %d", r>>8, g>>8, b>>8)
	}
}

// A plane is transparent where nothing was drawn: what is behind it shows through.
func TestCardboxFacePlaneIsTransparent(t *testing.T) {
	a := cbEnv(t)
	cbGate(t)
	img := image.NewNRGBA(image.Rect(0, 0, 1260, 600))
	for y := 0; y < 300; y++ {
		for x := 0; x < 1260; x++ {
			img.SetNRGBA(x, y, color.NRGBA{255, 0, 0, 255})
		}
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	card := cbStoreWith(t, a, strings.Replace(cfManifest(a.id, 1, "Face Test"), "Box Test", "Face Test", 1), cbFaceQML,
		cfFile{name: "planes/background.png", body: b.String()}, cfFile{name: "studio.json", body: `{"palette":{"plate":"#101010"}}`})
	if err := cardboxRenderStored(filepath.Base(card)); err != nil {
		t.Fatal(err)
	}
	out, err := png.Decode(bytes.NewReader(mustRead(t, filepath.Join(card, "poster.png"))))
	if err != nil {
		t.Fatal(err)
	}
	// the plane's top half is red; its bottom half is clear, so the plate shows: design y 200 to 300
	r1, _, _, _ := out.At(100, 40).RGBA()
	r2, g2, b2, _ := out.At(100, 120).RGBA()
	if r1>>8 < 200 || r2>>8 > 60 || g2>>8 > 60 || b2>>8 > 60 {
		t.Fatalf("red where drawn, plate where clear: got %d then %d %d %d", r1>>8, r2>>8, g2>>8, b2>>8)
	}
}
