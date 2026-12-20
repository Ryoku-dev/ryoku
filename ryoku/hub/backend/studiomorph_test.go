package main

import (
	"image"
	"image/png"
	"path/filepath"
	"strings"
	"testing"
)

func TestStudioMorphCLI(t *testing.T) {
	studioCLIHome(t)
	id, _ := studioTestCreate(t, "Morph")
	source := "M0 500L500 0L1000 500L500 1000Z"
	target := "M500 0C1166 0 1166 1000 500 1000C-166 1000 -166 0 500 0Z"
	studioSay(t, "add", id, "path", "path="+source, "pathTo="+target, "motion=morph:2:3:.25,spin")
	p, _, err := studioLoad(id)
	if err != nil || len(p.Layers) != 1 {
		t.Fatalf("loading morph: %v", err)
	}
	l := p.Layers[0]
	if l.Path != source || l.PathTo != target || len(l.Motion) != 2 || l.Motion[0] != (studioMotion{Preset: "morph", Amount: 1, Speed: 3, Phase: .25}) {
		t.Fatalf("morph changed on round trip: %+v", l)
	}
	for _, invalid := range []string{"", "M0 0L100 100", "M0 0L10 10ZM1 1L2 2Z", "<path/>", "M" + strings.Repeat("0 ", studioPathLimit) + "Z"} {
		broken := l
		broken.PathTo = invalid
		if studioValidateLayer(&broken, "") == nil {
			t.Fatal("accepted invalid morph target")
		}
	}
	plain := studioTestLayer("l9aa1")
	plain.Motion = l.Motion
	if studioValidateLayer(&plain, "") == nil {
		t.Fatal("accepted morph on a non-path layer")
	}
}

func TestStudioPathTextAndPixels(t *testing.T) {
	studioCLIHome(t)
	id, dir := studioTestCreate(t, "Lettering")
	line := "M0 500Q500 0 1000 500"
	studioSay(t, "add", id, "text", "text=Curved", "textPath="+line)
	file := filepath.Join(t.TempDir(), "pixel.png")
	if err := studioWritePNG(file, image.NewNRGBA(image.Rect(0, 0, 16, 16)), png.BestSpeed); err != nil {
		t.Fatal(err)
	}
	got, err := studioImport(id, file)
	if err != nil {
		t.Fatal(err)
	}
	studioSay(t, "add", id, "image", "src="+got.Asset, "pixelPerfect=true")
	p, _, err := studioLoad(id)
	if err != nil || len(p.Layers) != 2 || p.Layers[0].TextPath != line || !p.Layers[1].PixelPerfect {
		t.Fatalf("lost text path or image sampling: %v", err)
	}
	bad := p.Layers[0]
	bad.TextPath = "M0 500Q500"
	if studioValidateLayer(&bad, dir) == nil {
		t.Fatal("accepted an incomplete curve")
	}
	image := p.Layers[1]
	image.Src = "icon.svg"
	if err := studioValidateStyle(&image); err != nil || image.PixelPerfect {
		t.Fatal("vector image received a bitmap option")
	}
}
