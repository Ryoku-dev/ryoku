package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cdTrade makes a card file of the project here and accepts it in another person's home, which stays
// the test's home. It returns the accepted card as the binder lists it.
func cdTrade(t *testing.T, id string) (binderCard, map[string]any) {
	t.Helper()
	made, path, err := scMake(t, id)
	if err != nil || made["ok"] != true {
		t.Fatal(err, made)
	}
	studioTestHome(t)
	return cdAccept(t, path, made["qr"].(string))
}

func cdAccept(t *testing.T, path, qr string) (binderCard, map[string]any) {
	t.Helper()
	var out strings.Builder
	if err := cardfileCommand([]string{"check", path}, strings.NewReader(qr), &out); err != nil {
		t.Fatal(err)
	}
	var checked map[string]any
	json.Unmarshal([]byte(out.String()), &checked)
	out.Reset()
	if err := cardfileCommand([]string{"accept", "--hash", checked["sha256"].(string), path}, strings.NewReader(qr), &out); err != nil {
		t.Fatal(err, out.String())
	}
	cards := sealedCards(teamVerifiedList{}, true)
	if len(cards) != 1 {
		t.Fatalf("the binder holds %d card files: %s", len(cards), out.String())
	}
	return cards[0], checked
}

func cdWriteName(t *testing.T, name string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(profileConfigPath()), 0700)
	if err := os.WriteFile(profileConfigPath(), []byte(`{"text":{"name":"`+name+`"}}`), 0600); err != nil {
		t.Fatal(err)
	}
}

// The trade: the friend gets the design itself, may start one of their own from it, and the first
// maker's name stays on it when it is passed on again.
func TestCardFileTradesTheDesign(t *testing.T) {
	studioTestHome(t)
	cfEnv(t)
	scFake(t, scPack)
	cdWriteName(t, "Mia")
	id, dir := studioTestCreate(t, "Deer")
	p, _, _ := studioLoad(id)
	p.Card.Scene.Preset, p.Card.Sticker.Enabled, p.Card.Words.Tagline = "pond", true, "Forest keeper"
	art, err := studioImportBytes(dir, testPNGBytes(t, 48, 64))
	if err != nil {
		t.Fatal(err)
	}
	layer := studioTestLayer("art")
	layer.Kind, layer.Src, layer.Motion = "image", art.Asset, []studioMotion{{Preset: "bob", Amount: .3, Speed: 1}}
	p.Layers, p.Assets = []studioLayer{layer}, map[string]studioAsset{art.Asset: art.studioAsset}
	if err = studioWrite(dir, p); err != nil {
		t.Fatal(err)
	}

	card, checked := cdTrade(t, id)
	if checked["program"] != false || checked["design"] != true || checked["by"] != "Mia" {
		t.Fatalf("the check must say what the file is: %v", checked)
	}
	if !card.Design || card.Program || card.By != "Mia" || card.Name != "Deer" {
		t.Fatalf("binder: %+v", card)
	}
	got, err := studioImportCard(card.ID)
	if err != nil {
		t.Fatal(err)
	}
	mine, _, err := studioLoad(got["id"])
	if err != nil {
		t.Fatal(err)
	}
	if mine.By != "Mia" || mine.Card.Scene.Preset != "pond" || len(mine.Layers) != 1 || len(mine.Layers[0].Motion) != 1 || mine.Card.Words.Tagline != "Forest keeper" {
		t.Fatalf("the copy is not the design: %+v", mine)
	}
	if !studioRegular(filepath.Join(got["dir"], "assets", mine.Layers[0].Src)) {
		t.Fatal("the picture did not come along")
	}

	cdWriteName(t, "Sam")
	passed, _ := cdTrade(t, got["id"])
	if passed.By != "Mia" || passed.From != "Sam" || card.From != "" {
		t.Fatalf("a card passed on must name its first maker and who sent it: %q, %q", passed.By, passed.From)
	}
	again, err := studioImportCard(passed.ID)
	if err != nil {
		t.Fatal(err)
	}
	if mine, _, err = studioLoad(again["id"]); err != nil || mine.From != "" || mine.By != "Mia" {
		t.Fatalf("a copy of one's own keeps the maker and not the sender: %v %+v", err, mine)
	}
	if err := removeSealedCard(passed.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := studioImportCard(passed.ID); err == nil {
		t.Fatal("a removed card still gives its design")
	}
}

// Code stays in the locked box: a card with QML of its maker's never becomes a design.
func TestCardFileWithProgramCarriesNoDesign(t *testing.T) {
	studioTestHome(t)
	cfEnv(t)
	scFake(t, scPack)
	id, _ := studioTestCreate(t, "Own Face")
	src := filepath.Join(t.TempDir(), "Mine.qml")
	os.WriteFile(src, []byte("import QtQuick\nItem { }\n"), 0600)
	if _, err := studioImportQML(id, src); err != nil {
		t.Fatal(err)
	}
	if _, err := studioCommand([]string{"set", id, "face=Mine.qml"}, nil); err != nil {
		t.Fatal(err)
	}
	cdWriteName(t, "Nova")
	made, path, err := scMake(t, id)
	if err != nil || made["by"] != "Nova" {
		t.Fatalf("the sender's name must reach the file name and the key picture: %v %v", err, made)
	}
	studioTestHome(t)
	card, checked := cdAccept(t, path, made["qr"].(string))
	if checked["program"] != true || checked["design"] != false || !card.Program || card.Design {
		t.Fatalf("checked %v card %+v", checked, card)
	}
	if _, err := studioImportCard(card.ID); err == nil || !strings.Contains(err.Error(), "without its design") {
		t.Fatal(err)
	}
}

// What someone puts under design/ by hand is refused by the same strict reader as a .ryokuproject,
// and the card is still a card.
func TestCardFileRefusesAForgedDesign(t *testing.T) {
	project := func(change func(*studioProject)) string {
		p := studioNewProject("Forged")
		change(&p)
		raw, _ := json.Marshal(p)
		return string(raw)
	}
	image := studioTestLayer("art")
	image.Kind, image.Src = "image", "../../../etc/passwd"
	for name, files := range map[string][]cfFile{
		"a face":          {{name: "design/project.json", body: project(func(p *studioProject) { p.Face = "Card.qml" })}},
		"a QML layer":     {{name: "design/project.json", body: project(func(p *studioProject) { l := image; l.Kind, l.Src = "qml", "Card.qml"; p.Layers = []studioLayer{l} })}},
		"a path outside":  {{name: "design/project.json", body: project(func(p *studioProject) { p.Layers = []studioLayer{image} })}},
		"unknown fields":  {{name: "design/project.json", body: `{"version":1,"name":"x","run":"sh"}`}},
		"a stray file":    {{name: "design/project.json", body: project(func(*studioProject) {})}, {name: "design/assets/evil.svg", body: "<svg/>"}},
		"no project":      {{name: "design/assets/0123456789abcdef.png", body: "x"}},
		"a broken poster": {{name: "design/project.json", body: project(func(*studioProject) {})}, {name: "design/video.json", body: `{"posterMs":-1}`}},
	} {
		t.Run(name, func(t *testing.T) {
			studioTestHome(t)
			a := cfEnv(t)
			sealed, qr := cfSeal(t, a, cfGood(t, a, files...))
			path := filepath.Join(t.TempDir(), "x.ryocard")
			os.WriteFile(path, sealed, 0600)
			card, checked := cdAccept(t, path, qr)
			if checked["design"] != false || card.Design {
				t.Fatalf("accepted a forged design: %v", checked)
			}
		})
	}
}

// Only the exact faces Studio writes count as no program, and one more code file makes it one.
func TestCardFileProgramIsAnyCodeOfTheMakers(t *testing.T) {
	studioTestHome(t)
	a := cfEnv(t)
	for name, c := range map[string]struct {
		face    string
		extra   []cfFile
		program bool
	}{
		"studio's face":   {studioCardQML, nil, false},
		"the bare face":   {studioCardBareQML, nil, false},
		"one byte more":   {studioCardQML + "\n", nil, true},
		"a second file":   {studioCardQML, []cfFile{{name: "Rain.qml", body: "import QtQuick\nItem { }\n"}}, true},
		"a script":        {studioCardBareQML, []cfFile{{name: "a.js", body: "1"}}, true},
		"a shader":        {studioCardBareQML, []cfFile{{name: "a.frag.qsb", body: "x"}}, true},
		"pictures beside": {studioCardBareQML, []cfFile{{name: "planes/art0.png", body: "x"}}, false},
	} {
		zipb := cfZip(t, append([]cfFile{{name: "manifest.json", body: cfManifest(a.id, 1, "Ember")}, {name: "Card.qml", body: c.face}}, c.extra...)...)
		sealed, qr := cfSeal(t, a, zipb)
		r := cardfileInspect(sealed, qr)
		if !r.OK || r.Program != c.program {
			t.Errorf("%s: program=%v ok=%v", name, r.Program, r.OK)
		}
	}
	if strings.Contains(studioCardBareQML, "Text {") || !strings.HasSuffix(studioCardBareQML, "880 }\n}\n") {
		t.Fatalf("the bare face is not the card without its words:\n%s", studioCardBareQML)
	}
}

// A design without a scene of its own keeps its words; a full-art one has none written across it.
func TestStudioCardFileWritesNoWordsOnFullArt(t *testing.T) {
	studioTestHome(t)
	cfEnv(t)
	scFake(t, scPack)
	id, _ := studioTestCreate(t, "Full Art")
	for enabled, want := range map[string]string{"false": studioCardQML, "true": studioCardBareQML} {
		if _, err := studioCommand([]string{"set", id, "card.sticker.enabled=" + enabled}, nil); err != nil {
			t.Fatal(err)
		}
		made, _, err := scMake(t, id)
		if err != nil {
			t.Fatal(err)
		}
		if scOpen(t, made)["Card.qml"] != want {
			t.Fatalf("full art %s: wrong face", enabled)
		}
	}
}

// A video card trades too: the clip is encoded anew on the receiver's machine, and the song of a
// design comes along the same way.
func TestCardFileTradesVideoAndMusic(t *testing.T) {
	studioTestHome(t)
	cfEnv(t)
	scFake(t, scPack)
	id, dir := studioTestCreate(t, "Clip")
	source := movieFixture(t, "clip.mp4", "testsrc2=s=128x240:r=30", "-f", "lavfi", "-i", "sine=frequency=400", "-c:v", "libx264", "-c:a", "aac", "-t", "2")
	clip, info, err := prepareVideo(source)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = storeStudioVideo(filepath.Join(dir, "video"), info, clip, 200); err != nil {
		t.Fatal(err)
	}
	card, checked := cdTrade(t, id)
	if checked["program"] != false || !card.Design {
		t.Fatalf("checked %v", checked)
	}
	got, err := studioImportCard(card.ID)
	if err != nil {
		t.Fatal(err)
	}
	video, _, err := readStudioVideo(filepath.Join(got["dir"], "video"))
	if err != nil || video == nil || video.PosterMS != 200 {
		t.Fatal("the video did not come along", video, err)
	}

	song, _ := studioTestCreate(t, "Song")
	path := musicTestSource(t, "6")
	musicTestCall(t, "inspect", song, path)
	musicTestCall(t, "set", song, "0", "5000")
	heard, _ := cdTrade(t, song)
	mine, err := studioImportCard(heard.ID)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := studioMusicBytes(mine["id"])
	if err != nil || len(raw) == 0 {
		t.Fatal("the song did not come along", err)
	}
}
