package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
)

// scFake replaces the bake with a pack of tiny pictures, as the renderer would leave.
func scFake(t *testing.T, files map[string]string) {
	t.Helper()
	old := studioCardFileBake
	t.Cleanup(func() { studioCardFileBake = old })
	studioCardFileBake = func(id string) (studioBakeResult, error) {
		dir, err := studioDir(id)
		if err != nil {
			return studioBakeResult{}, err
		}
		pack := filepath.Join(dir, "pack")
		os.MkdirAll(pack, 0700)
		for name, body := range files {
			os.WriteFile(filepath.Join(pack, name), []byte(body), 0600)
		}
		return studioBakeResult{OK: true, Pack: pack}, nil
	}
}

var scPack = map[string]string{"background.png": "bg", "art0.png": "a0", "frame.png": "fr", "glow.png": "gl", "design.json": "{}"}

func scMake(t *testing.T, id string) (map[string]any, string, error) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "x.ryocard")
	got, err := studioCommand([]string{"card-file", id, out}, strings.NewReader(""))
	var j map[string]any
	if raw, ok := got.(json.RawMessage); ok {
		json.Unmarshal(raw, &j)
	}
	return j, out, err
}

// scOpen returns the files of a made card, opened with its own QR.
func scOpen(t *testing.T, made map[string]any) map[string]string {
	t.Helper()
	path, _ := made["path"].(string)
	qr, _ := made["qr"].(string)
	sealed, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	r := cardfileInspect(sealed, qr)
	if !r.OK {
		t.Fatal("the made card fails its own checks", r.Checks)
	}
	zr, _ := zip.NewReader(bytes.NewReader(r.zip), int64(len(r.zip)))
	files := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		files[f.Name] = string(b)
	}
	return files
}

func TestStudioCardFileFromLayers(t *testing.T) {
	studioTestHome(t)
	cfEnv(t)
	id, _ := studioTestCreate(t, "Night Fox")
	scFake(t, scPack)
	if _, err := studioCommand([]string{"set", id, "card.words.tagline=Quiet and quick", "card.words.epithet=Fox"}, nil); err != nil {
		t.Fatal(err)
	}
	made, _, err := scMake(t, id)
	if err != nil || made["ok"] != true {
		t.Fatal(err, made)
	}
	files := scOpen(t, made)
	for _, want := range []string{"Card.qml", "studio.json", "planes/background.png", "planes/art0.png", "planes/frame.png"} {
		if _, ok := files[want]; !ok {
			t.Fatalf("%s is missing from the card: %v", want, files)
		}
	}
	for _, not := range []string{"planes/design.json", "design.json", "planes/glow.png"} {
		if _, ok := files[not]; ok {
			t.Fatalf("%s must not travel", not)
		}
	}
	var data cardStudioData
	json.Unmarshal([]byte(files["studio.json"]), &data)
	if data.Tagline != "Quiet and quick" || data.Epithet != "Fox" || data.Loop != 2 || data.Palette.Ink == "" {
		t.Fatalf("studio.json: %+v", data)
	}
	// the receiver's word scan has nothing to flag in the generated face
	r := cardfileInspect(mustRead(t, made["path"].(string)), made["qr"].(string))
	if c := cfFind(r, "words"); c == nil || c.State != "pass" {
		t.Fatalf("the generated card trips the word scan: %+v", c)
	}
	if c := cfFind(r, "imports"); c == nil || c.State != "pass" {
		t.Fatalf("the generated card imports outside the drawing set: %+v", c)
	}
}

func mustRead(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// What travels is the project's own. Nothing about this machine does.
func TestStudioCardFileCarriesNoMachineDetails(t *testing.T) {
	studioTestHome(t)
	cfEnv(t)
	id, _ := studioTestCreate(t, "Plain")
	scFake(t, scPack)
	made, _, err := scMake(t, id)
	if err != nil {
		t.Fatal(err)
	}
	files := scOpen(t, made)
	var all strings.Builder
	for n, b := range files {
		all.WriteString(n + "\n" + b + "\n")
	}
	secrets := []string{}
	if h, e := os.Hostname(); e == nil {
		secrets = append(secrets, h)
	}
	if u, e := user.Current(); e == nil {
		secrets = append(secrets, u.Username, u.HomeDir)
	}
	for _, p := range []string{"/etc/machine-id", "/sys/class/dmi/id/product_serial", "/sys/class/dmi/id/board_serial"} {
		if b, e := os.ReadFile(p); e == nil && len(strings.TrimSpace(string(b))) > 3 {
			secrets = append(secrets, strings.TrimSpace(string(b)))
		}
	}
	secrets = append(secrets, os.Getenv("HOME"), os.Getenv("XDG_DATA_HOME"))
	for _, s := range secrets {
		if len(s) > 3 && strings.Contains(all.String(), s) {
			t.Fatalf("the card holds %q", s)
		}
	}
	var m cardManifest
	json.Unmarshal([]byte(files["manifest.json"]), &m)
	if m.Name != "Plain" {
		t.Fatalf("the card is named after the project, not the staging folder: %q", m.Name)
	}
}

func TestStudioCardFileFaceShadersMusicAndBadge(t *testing.T) {
	if _, err := os.Stat(studioQSB); err != nil {
		t.Skip("qsb is not installed")
	}
	studioTestHome(t)
	a := cfEnv(t)
	id, dir := studioTestCreate(t, "Own Face")
	scFake(t, scPack)
	src := t.TempDir()
	face := "import QtQuick\nItem {\n property real time: 0\n property var planes: ({})\n Rain { }\n}\n"
	os.WriteFile(filepath.Join(src, "MyCard.qml"), []byte(face), 0600)
	os.WriteFile(filepath.Join(src, "Rain.qml"), []byte("import QtQuick\nRectangle { width: 4; height: 4 }\n"), 0600)
	for _, f := range []string{"MyCard.qml", "Rain.qml"} {
		if _, err := studioImportQML(id, filepath.Join(src, f)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := studioCommand([]string{"set", id, "face=MyCard.qml"}, nil); err != nil {
		t.Fatal(err)
	}
	frag := "#version 440\nlayout(location = 0) in vec2 qt_TexCoord0;\nlayout(location = 0) out vec4 fragColor;\nvoid main() { fragColor = vec4(qt_TexCoord0, 0.0, 1.0); }\n"
	os.WriteFile(filepath.Join(dir, "qml", "glow.frag"), []byte(frag), 0600)
	os.WriteFile(filepath.Join(dir, "music.opus"), []byte("OggS"), 0600)
	owner, _, _ := badgeTestKeys(t)
	code := badgeTestCode(t, 1, 3, owner, a.seed, "carlos")
	if err := badgeActivate(code); err != nil {
		t.Fatal(err)
	}

	made, _, err := scMake(t, id)
	if err != nil || made["ok"] != true {
		t.Fatal(err, made)
	}
	files := scOpen(t, made)
	if files["Card.qml"] != face {
		t.Fatalf("the face must go in as written: %q", files["Card.qml"])
	}
	if files["Rain.qml"] == "" || len(files["glow.frag.qsb"]) < 16 {
		t.Fatalf("the face's files and compiled shader must go in: %v", files)
	}
	if _, ok := files["glow.frag"]; ok {
		t.Fatal("shader source must not travel")
	}
	var m cardManifest
	json.Unmarshal([]byte(files["manifest.json"]), &m)
	if m.Music != "music.opus" || files["badge.txt"] != code {
		t.Fatalf("music %q badge %q", m.Music, files["badge.txt"])
	}
}

func TestStudioCardFileShaderErrorIsPlain(t *testing.T) {
	if _, err := os.Stat(studioQSB); err != nil {
		t.Skip("qsb is not installed")
	}
	studioTestHome(t)
	cfEnv(t)
	id, dir := studioTestCreate(t, "Bad Shader")
	scFake(t, scPack)
	src := filepath.Join(t.TempDir(), "Face.qml")
	os.WriteFile(src, []byte("import QtQuick\nItem { }\n"), 0600)
	studioImportQML(id, src)
	studioCommand([]string{"set", id, "face=Face.qml"}, nil)
	os.WriteFile(filepath.Join(dir, "qml", "bad.frag"), []byte("void main( {"), 0600)
	_, _, err := scMake(t, id)
	if err == nil || !strings.Contains(err.Error(), "bad.frag did not compile") {
		t.Fatal("want a plain compile message, got", err)
	}
}

func TestStudioCardFileMissingQsbIsPlain(t *testing.T) {
	studioTestHome(t)
	cfEnv(t)
	id, dir := studioTestCreate(t, "No Qsb")
	scFake(t, scPack)
	src := filepath.Join(t.TempDir(), "Face.qml")
	os.WriteFile(src, []byte("import QtQuick\nItem { }\n"), 0600)
	studioImportQML(id, src)
	studioCommand([]string{"set", id, "face=Face.qml"}, nil)
	os.WriteFile(filepath.Join(dir, "qml", "a.frag"), []byte("x"), 0600)
	old := studioQSBPath
	studioQSBPath = "/nonexistent/qsb"
	t.Cleanup(func() { studioQSBPath = old })
	if _, _, err := scMake(t, id); err == nil || !strings.Contains(err.Error(), "shader compiler is not at") {
		t.Fatal(err)
	}
}

func TestStudioCardFileRefusesABrokenVideoAndFailedBake(t *testing.T) {
	studioTestHome(t)
	cfEnv(t)
	id, dir := studioTestCreate(t, "Refusals")
	old := studioCardFileBake
	t.Cleanup(func() { studioCardFileBake = old })
	studioCardFileBake = func(string) (studioBakeResult, error) {
		return studioBakeResult{Error: "This design is too heavy to keep: the background weighs the most."}, nil
	}
	if _, _, err := scMake(t, id); err == nil || !strings.Contains(err.Error(), "too heavy") {
		t.Fatal(err)
	}
	os.Mkdir(filepath.Join(dir, "video"), 0700)
	if _, _, err := scMake(t, id); err == nil || !strings.Contains(err.Error(), "video changed") {
		t.Fatal(err)
	}
}

// The whole way a Studio project takes: frames baked into a real pack, made into a card file,
// added, and drawn by the locked box. The only stand-in is the renderer's frames, which need a
// running desktop to draw; the bake of those frames, the card file and the box are the real code.
func TestStudioCardFileDrawsBakedPlanesInTheBox(t *testing.T) {
	if _, err := exec.LookPath("img2webp"); err != nil {
		t.Skip("img2webp is not installed")
	}
	cbEnv(t)
	cbGate(t)
	id, _ := studioTestCreate(t, "Baked Fox")
	p, _, _ := studioLoad(id)
	p.Loop = 2
	if err := studioTestSave(id, p); err != nil {
		t.Fatal(err)
	}
	framesDir, err := studioFrames(id)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 24 {
		studioTestFrame(t, framesDir, "background", i, 630, 880, image.Rect(10*i, 0, 10*i+120, 120))
		studioTestFrame(t, framesDir, "art0", i, 560, 390, image.Rect(20*i, 0, 20*i+60, 60))
	}
	studioTestFrame(t, framesDir, "emblem", 0, 512, 512, image.Rect(100, 100, 400, 400))
	bake := `{"fps":12,"planes":{"background":{"frames":24,"width":630,"height":880},"art0":{"frames":24,"width":560,"height":390},"emblem":{"frames":1}}}`
	if err = os.WriteFile(filepath.Join(framesDir, "bake.json"), []byte(bake), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := studioBakeProject(context.Background(), id, false)
	if err != nil || !res.OK {
		t.Fatal(err, res)
	}
	old := studioCardFileBake
	t.Cleanup(func() { studioCardFileBake = old })
	studioCardFileBake = func(string) (studioBakeResult, error) { return res, nil }

	made, out, err := scMake(t, id)
	if err != nil || made["ok"] != true {
		t.Fatal(err, made)
	}
	files := scOpen(t, made)
	if len(files["planes/background.webp"]) < 100 || len(files["planes/art0.webp"]) < 100 {
		t.Fatalf("the moving planes must travel as animated WebP: %v", len(files))
	}
	if _, e := cfRun(t, made["qr"].(string), "accept", out); e != nil {
		t.Fatal(e)
	}
	dir, _ := cardfileCardsDir()
	var card string
	for _, e := range mustDir(t, dir) {
		if e.IsDir() {
			card = filepath.Join(dir, e.Name())
		}
	}
	if note, _ := os.ReadFile(filepath.Join(card, "render.json")); !strings.Contains(string(note), `"ok":true`) {
		t.Fatalf("the box could not draw the card: %s", note)
	}
	img, err := png.Decode(bytes.NewReader(mustRead(t, filepath.Join(card, "poster.png"))))
	if err != nil {
		t.Fatal(err)
	}
	// the poster is half size. The background plane's square is at the card's top left; the
	// moving art plane's square sits at the top left of the card's window, at (35,112)
	near := func(x, y int, r, g, b uint32) bool {
		cr, cg, cb, _ := img.At(x, y).RGBA()
		d := func(got, want uint32) bool { return got>>8+30 > want && got>>8 < want+30 }
		return d(cr, r) && d(cg, g) && d(cb, b)
	}
	if !near(30, 30, 255, 122, 26) {
		t.Errorf("background plane not drawn: %v", img.At(30, 30))
	}
	if !near(30, 70, 255, 122, 26) {
		t.Errorf("art plane not drawn in the window: %v", img.At(30, 70))
	}
	if !near(250, 420, 0x14, 0x11, 0x0f) {
		t.Errorf("the plate shows where no plane draws: %v", img.At(250, 420))
	}
}

func mustDir(t *testing.T, dir string) []os.DirEntry {
	t.Helper()
	e, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return e
}
