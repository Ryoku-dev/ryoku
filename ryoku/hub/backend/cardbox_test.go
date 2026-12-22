package main

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// cbGate waits on the shared display gate of this PC when it exists, and skips when the box
// cannot run here: these tests start real weston and bubblewrap processes.
func cbGate(t *testing.T) cardboxTools {
	t.Helper()
	tools, err := cardboxFind()
	if err != nil {
		t.Skip("locked box integration test needs bwrap, weston and the Qt qml tool:", err)
	}
	if _, e := os.Stat("/var/tmp/sandbox-gate.sh"); e == nil {
		gate := exec.Command("/var/tmp/sandbox-gate.sh")
		gate.Env = []string{"PATH=/usr/bin:/bin"}
		if out, e := gate.CombinedOutput(); e != nil {
			t.Skip("display gate is busy:", string(out))
		}
	}
	return tools
}

// cbEnv points the box at the repo's own host QML and private data and cache folders.
func cbEnv(t *testing.T) cfAuthor {
	t.Helper()
	a := cfEnv(t)
	cardboxRenderCard = cardboxRenderStored
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "hub", "quickshell"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "shell"), 0700); err != nil {
		t.Fatal(err)
	}
	src, _ := filepath.Abs("../quickshell/cardbox")
	if err := os.Symlink(src, filepath.Join(root, "hub", "quickshell", "cardbox")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RYOKU_SHELL_DIR", filepath.Join(root, "shell"))
	return a
}

// cbStore puts a card with the given QML into the binder the way accept does.
func cbStore(t *testing.T, a cfAuthor, qml string, extra ...cfFile) string {
	t.Helper()
	sealed, qr := cfSeal(t, a, cfZip(t, append([]cfFile{
		{name: "manifest.json", body: cfManifest(a.id, 1, "Box Test")}, {name: "Card.qml", body: qml}}, extra...)...))
	dir, _ := cardfileCardsDir()
	card := filepath.Join(dir, a.id)
	os.MkdirAll(card, 0700)
	os.WriteFile(filepath.Join(card, "card.ryocard"), sealed, 0600)
	os.WriteFile(filepath.Join(card, "card.qr"), []byte(qr+"\n"), 0600)
	return card
}

// The card moves a square with the time the host gives it, so every loop frame differs.
const cbGoodQML = `import QtQuick
Item {
    property real time: 0
    property var card
    width: 630; height: 880
    Rectangle { anchors.fill: parent; color: "#2040c0" }
    Rectangle { x: 0; y: 0; width: 315; height: 440; color: "#e0a020" }
    Rectangle { x: 20 + time * 150; y: 600; width: 60; height: 60; color: "#ffffff" }
}
`

func TestCardboxRendersGoodCard(t *testing.T) {
	a := cbEnv(t)
	cbGate(t)
	card := cbStore(t, a, cbGoodQML)
	if err := cardboxRenderStored(a.id); err != nil {
		note, _ := os.ReadFile(filepath.Join(card, "render.json"))
		t.Fatal(err, string(note))
	}
	raw, err := os.ReadFile(filepath.Join(card, "poster.png"))
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil || img.Bounds().Dx() != cardboxWidth || img.Bounds().Dy() != cardboxHeight {
		t.Fatal("poster", err, img.Bounds())
	}
	// The card is drawn at design size 630x880 and scaled to the poster: the yellow quarter is the top left.
	near := func(x, y int, r, g, b uint32) bool {
		cr, cg, cb, _ := img.At(x, y).RGBA()
		d := func(a, b uint32) bool { return a>>8 > b-24 && a>>8 < b+24 }
		return d(cr, r) && d(cg, g) && d(cb, b)
	}
	if !near(40, 40, 0xe0, 0xa0, 0x20) || !near(250, 400, 0x20, 0x40, 0xc0) {
		t.Fatalf("poster pixels are not the card's colours: %v %v", img.At(40, 40), img.At(250, 400))
	}
	loop, err := os.ReadFile(filepath.Join(card, "loop.webp"))
	if err != nil {
		t.Fatal(err)
	}
	info, err := parseWebP(loop)
	if err != nil || len(info.Frames) != cardboxFrames || info.Width != cardboxWidth {
		t.Fatal("loop", err, info)
	}
	if note, _ := os.ReadFile(filepath.Join(card, "render.json")); !strings.Contains(string(note), `"ok":true`) {
		t.Fatal(string(note))
	}
	_ = binary.LittleEndian
	_ = time.Second
}
