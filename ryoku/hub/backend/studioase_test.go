package main

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func aseTestChunk(kind uint16, data []byte) []byte {
	b := binary.LittleEndian.AppendUint32(nil, uint32(len(data)+6))
	return append(binary.LittleEndian.AppendUint16(b, kind), data...)
}

func aseTestCel(layer, kind uint16, x int16, pixels []byte) []byte {
	p := make([]byte, 16)
	binary.LittleEndian.PutUint16(p, layer)
	binary.LittleEndian.PutUint16(p[2:], uint16(x))
	p[6] = 255
	binary.LittleEndian.PutUint16(p[7:], kind)
	if kind != 1 {
		p = append(p, 2, 0, 1, 0)
	}
	if kind == 2 {
		var buf bytes.Buffer
		z := zlib.NewWriter(&buf)
		_, _ = z.Write(pixels)
		_ = z.Close()
		pixels = buf.Bytes()
	}
	return aseTestChunk(0x2005, append(p, pixels...))
}

func aseTestFrame(ms uint16, chunks ...[]byte) []byte {
	p := make([]byte, 16)
	binary.LittleEndian.PutUint16(p[4:], 0xf1fa)
	binary.LittleEndian.PutUint16(p[6:], uint16(len(chunks)))
	binary.LittleEndian.PutUint16(p[8:], ms)
	binary.LittleEndian.PutUint32(p[12:], uint32(len(chunks)))
	for _, chunk := range chunks {
		p = append(p, chunk...)
	}
	binary.LittleEndian.PutUint32(p, uint32(len(p)))
	return p
}

func aseTestSprite(frames ...[]byte) []byte {
	p := make([]byte, 128)
	binary.LittleEndian.PutUint16(p[4:], 0xa5e0)
	binary.LittleEndian.PutUint16(p[6:], uint16(len(frames)))
	p[8], p[10], p[12], p[14] = 4, 3, 32, 1
	for _, f := range frames {
		p = append(p, f...)
	}
	binary.LittleEndian.PutUint32(p, uint32(len(p)))
	return p
}

func aseTestLayer(visible, opacity byte) []byte {
	layer := make([]byte, 18)
	layer[0], layer[12] = visible, opacity
	return aseTestChunk(0x2004, layer)
}

func aseTestAnimation() []byte {
	c := []byte{255, 0, 0, 255, 0, 255, 0, 255}
	return aseTestSprite(
		aseTestFrame(70, aseTestLayer(1, 255), aseTestLayer(1, 128), aseTestLayer(0, 255), aseTestCel(0, 0, -1, c), aseTestCel(1, 2, 0, c), aseTestCel(2, 0, 0, c)),
		aseTestFrame(115, aseTestCel(0, 1, 1, []byte{0, 0})),
		aseTestFrame(50, aseTestCel(0, 1, 2, []byte{1, 0})))
}

func TestAseFrameComposite(t *testing.T) {
	m, err := inspectAseprite(aseTestAnimation())
	if err != nil {
		t.Fatal(err)
	}
	want := []color.NRGBA{{128, 127, 0, 255}, {255, 0, 0, 255}, {255, 0, 0, 255}}
	for i, c := range want {
		if got := aseFrame(m, i).NRGBAAt(i, 0); got != c {
			t.Fatalf("frame %d: got %v, want %v", i, got, c)
		}
	}
	if got := aseFrame(m, 0).NRGBAAt(1, 0); got != (color.NRGBA{G: 255, A: 128}) {
		t.Fatal(got)
	}
}

func TestAseRefusesMalformedOrUnsupported(t *testing.T) {
	sprite := func(c []byte) []byte { return aseTestSprite(aseTestFrame(80, aseTestLayer(1, 255), c)) }
	badSize := aseTestCel(0, 2, 0, make([]byte, 8))
	badSize[22], badSize[23] = 255, 255
	group := aseTestLayer(1, 255)
	group[8] = 1
	tooMany := aseTestAnimation()
	tooMany[6] = mediaFrameLimit + 1
	indexed := aseTestAnimation()
	indexed[12] = 8
	badChunk := aseTestAnimation()
	binary.LittleEndian.PutUint32(badChunk[144:], 0xffffffff)
	for name, p := range map[string][]byte{
		"future link":       sprite(aseTestCel(0, 1, 0, []byte{1, 0})),
		"bad zlib length":   sprite(aseTestCel(0, 2, 0, make([]byte, 9))),
		"unknown layer":     sprite(aseTestCel(1, 0, 0, make([]byte, 8))),
		"truncated raw":     sprite(aseTestCel(0, 0, 0, make([]byte, 7))),
		"oversized cel":     sprite(badSize),
		"unsupported group": sprite(group),
		"too many frames":   tooMany,
		"indexed colors":    indexed,
		"chunk overflow":    badChunk,
	} {
		if _, err := inspectAseprite(p); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestStudioImportAseprite(t *testing.T) {
	for _, tool := range []string{"bwrap", "img2webp"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
	}
	studioTestHome(t)
	id, dir := studioTestCreate(t, "Sprites")
	importSprite := func(name string, p []byte) studioImported {
		t.Helper()
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, p, 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := studioImport(id, path)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	got := importSprite("pixel.ASEPRITE", aseTestAnimation())
	if got.Frames != 3 || !reflect.DeepEqual(got.Durations, []int{70, 115, 50}) || got.Width != 4 || got.Height != 3 || !strings.HasSuffix(got.Asset, ".webp") {
		t.Fatalf("import: %+v", got)
	}
	stored, err := os.ReadFile(filepath.Join(dir, "assets", got.Asset))
	if err != nil || !submissionAnimatedWebP(stored) {
		t.Fatal("stored asset is not an animated WebP", err)
	}
	still := importSprite("still.ase", aseTestSprite(aseTestFrame(0, aseTestLayer(1, 255), aseTestCel(0, 2, 0, make([]byte, 8)))))
	if still.Frames != 1 || !strings.HasSuffix(still.Asset, ".png") || !studioHasAsset(dir, still.Asset) {
		t.Fatalf("still: %+v", still)
	}
}
