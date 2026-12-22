package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// A face gets in the box the data names Card Studio gives it: time, loop, playing, colors, planes
// and card. These are the only values that travel, and all of them come from the card file or are
// fixed here. Nothing is read from this machine: no user name, host name, serial, hardware or path.
//
//	colors: ink, accent, plate, rim            the author's palette (studio.json)
//	loop:   seconds                            the author's loop (studio.json)
//	card:   name, tagline, epithet             the manifest and studio.json
//	        width, height                      630 and 880
//	        power, threads, ramGb, foil        0: a card file never shows this machine's hardware
//	        typeLine, tier.name                empty for the same reason
//	planes: background frame emblem art0..art3 the pictures under planes/ in the card
//
// cardboxFaceFields is the list the tests hold the host argument to.
var cardboxFaceFields = struct{ Top, Card, Colors []string }{
	Top:    []string{"mode", "entry", "width", "height", "loop", "frames", "settle", "colors", "card", "planes"},
	Card:   []string{"name", "tagline", "epithet", "width", "height"},
	Colors: []string{"ink", "accent", "plate", "rim"},
}

var (
	cardboxPlaneNames = map[string]bool{"background": true, "frame": true, "emblem": true, "art0": true, "art1": true, "art2": true, "art3": true}
	cardboxPlaneFile  = regexp.MustCompile(`^([a-z0-9]+)\.(png|webp)$`)
	cardboxHexColor   = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// cardStudioData is studio.json in a card made by Card Studio. It is read as plain data.
type cardStudioData struct {
	Loop    float64 `json:"loop"`
	Tagline string  `json:"tagline"`
	Epithet string  `json:"epithet"`
	Palette struct {
		Ink    string `json:"ink"`
		Accent string `json:"accent"`
		Plate  string `json:"plate"`
		Rim    string `json:"rim"`
	} `json:"palette"`
}

func cardboxStudioData(zipb []byte) cardStudioData {
	var d cardStudioData
	if raw := cardfileZipFile(zipb, "studio.json", 4<<10); raw != nil {
		if json.Unmarshal(raw, &d) != nil {
			d = cardStudioData{}
		}
	}
	return d
}

// cardboxFaceData fills the host argument with the face's data. cardDir is the unpacked card.
func cardboxFaceData(a *cardboxHostArg, zipb []byte, cardDir string) {
	d := cardboxStudioData(zipb)
	a.Loop = cardboxLoopSeconds
	if d.Loop >= 1 && d.Loop <= 6 {
		a.Loop = d.Loop
	}
	a.Card.Tagline, a.Card.Epithet = cardfileCap(d.Tagline, 80), cardfileCap(d.Epithet, 80)
	pick := func(c, fallback string) string {
		if cardboxHexColor.MatchString(c) {
			return strings.ToLower(c)
		}
		return fallback
	}
	a.Colors = map[string]string{
		"ink": pick(d.Palette.Ink, studioDefaultPalette.Ink), "accent": pick(d.Palette.Accent, studioDefaultPalette.Accent),
		"plate": pick(d.Palette.Plate, studioDefaultPalette.Plate), "rim": pick(d.Palette.Rim, studioDefaultPalette.Rim),
	}
	a.Planes = map[string]string{}
	entries, _ := os.ReadDir(filepath.Join(cardDir, "planes"))
	for _, e := range entries {
		m := cardboxPlaneFile.FindStringSubmatch(e.Name())
		if m == nil || !cardboxPlaneNames[m[1]] || !e.Type().IsRegular() {
			continue
		}
		a.Planes[m[1]] = "planes/" + e.Name()
	}
}
