package main

import (
	"bytes"
	"math"
	"reflect"
	"testing"
)

func TestCompactSceneTemplates(t *testing.T) {
	studioCLIHome(t)
	for _, name := range []string{"pond", "city", "garden", "dragon", "tidepool", "aurora", "cosmos", "mesh", "press", "ascii"} {
		t.Run(name, func(t *testing.T) {
			p, err := studioReadTemplate(name)
			if err != nil {
				t.Fatal(err)
			}
			s := p.Card.Scene
			s.Sticker = p.Card.Sticker
			raw, err := compactScene(s)
			if err != nil || len(raw) != 21 {
				t.Fatalf("unexpected scene length %d: %v", len(raw), err)
			}
			got, err := parseCompactScene(raw)
			if err != nil || !reflect.DeepEqual(got, s) {
				t.Fatalf("scene mismatch: %+v, %v", got, err)
			}
		})
	}
}

func TestCompactSceneControls(t *testing.T) {
	s := studioScene{
		Preset: "mesh", Night: true, Yaw: -60, Pitch: 25, Zoom: 1.4, Wind: -1, Amount: .38,
		Finish: "hologram", Filter: "duotone", Mood: "signal", FoilMask: "spot", Grain: .15,
		Strength: .92, Reveal: "none", SpotX: 0, SpotY: 1, Radius: .54, PinAccent: "#00c0fe",
		Sticker: studioSticker{Enabled: true, Back: true, Hidden: true, PinMoved: true, Large: true,
			Details: true, Finish: "prism", Color: "#001cab", X: 1, Y: .64, PinX: .23, PinY: .31,
			PinSize: .6, PinStyle: "halo"},
		Mesh: []meshNode{{"#010203", .11, .2, .4, .54}, {"#c0ffee", .8, .5, .12, .47},
			{"#ffffff", 0, .9, .8, .71}, {"#000000", 1, 0, .4, .08}},
	}
	raw, err := compactScene(s)
	// Prior stickers must still play if a menu or a struct is reordered.
	wire := []byte{
		0x11, 0x77, 0x45, 0x13, 0x22, 0xff, 0, 50, 0, 140, 38, 15, 92, 0, 100, 54, 100, 64, 23, 31, 60,
		0x00, 0x1c, 0xab, 0x00, 0xc0, 0xfe,
		0x01, 0x02, 0x03, 11, 20, 40, 54,
		0xc0, 0xff, 0xee, 80, 50, 12, 47,
		0xff, 0xff, 0xff, 0, 90, 80, 71,
		0x00, 0x00, 0x00, 100, 0, 40, 8,
	}
	if err != nil || !bytes.Equal(raw, wire) {
		t.Fatalf("compact encoding changed: %x, %v", raw, err)
	}
	got, err := parseCompactScene(raw)
	if err != nil || !reflect.DeepEqual(got, s) {
		t.Fatalf("scene mismatch: %+v, %v", got, err)
	}
	for i := range raw {
		if _, err := parseCompactScene(raw[:i]); err == nil {
			t.Errorf("accepted truncated scene at %d", i)
		}
	}
	if _, err := parseCompactScene(append(raw, 0)); err == nil {
		t.Fatal("accepted trailing bytes")
	}
	// Mutations can represent another valid choice. Only canonical encodings
	// may parse. The encompassing signature authenticates the whole setting.
	for i := range raw {
		for v := range 256 {
			bad := bytes.Clone(raw)
			bad[i] = byte(v)
			decoded, err := parseCompactScene(bad)
			if err != nil {
				continue
			}
			again, err := compactScene(decoded)
			if err != nil || !bytes.Equal(bad, again) {
				t.Fatalf("noncanonical scene accepted at %d (%d)", i, v)
			}
		}
	}
}

func TestCompactSceneRejectsUnrepresentableInput(t *testing.T) {
	for _, change := range []func(*studioScene){
		func(s *studioScene) { s.Preset = "unknown" },
		func(s *studioScene) { s.Preset = "cloud"; s.Cloud = "AAAAAAAA" },
		func(s *studioScene) { s.Cloud = "AAAAAAAA" },
		func(s *studioScene) { s.LoopMS = 3000 },
		func(s *studioScene) { s.Parallax = &sceneParallax{Blend: "normal", Front: 1} },
		func(s *studioScene) { s.Sticker.Enabled = false },
		func(s *studioScene) { s.Wind = math.NaN() },
		func(s *studioScene) { s.Radius = 1.001 },
		func(s *studioScene) { s.Filter = "unknown" },
		func(s *studioScene) { s.Sticker.Color = "#abcdef00" },
	} {
		s := testScene()
		change(&s)
		if _, err := compactScene(s); err == nil {
			t.Fatalf("accepted unsupported scene %+v", s)
		}
	}
}

func TestCompactSceneVectorLoops(t *testing.T) {
	studioCLIHome(t)
	for i, name := range []string{"morph", "puppet"} {
		p, err := studioReadTemplate(name)
		if err != nil {
			t.Fatal(err)
		}
		s := studioScene{Preset: "print", Builtin: name, Sticker: p.Card.Sticker}
		for _, ms := range []int{1000, 2847, 6000} {
			s.LoopMS = ms
			raw, err := compactScene(s)
			if err != nil || len(raw) != 27 || raw[1]&15 != 8 ||
				!bytes.Equal(raw[24:], []byte{byte(i + 1), byte(ms >> 8), byte(ms)}) {
				t.Fatalf("%s %d: invalid encoding %x, %v", name, ms, raw, err)
			}
			got, err := parseCompactScene(raw)
			if err != nil || !reflect.DeepEqual(got, s) {
				t.Fatalf("%s %d: scene mismatch: %+v, %v", name, ms, got, err)
			}
			for _, tail := range [][]byte{nil, {1}, {1, 2}, {0, 4, 0}, {3, 4, 0}, {1, 3, 231}, {2, 23, 113}, {1, 4, 0, 0}} {
				if _, err := parseCompactScene(append(bytes.Clone(raw[:24]), tail...)); err == nil {
					t.Fatalf("accepted invalid vector data %x", tail)
				}
			}
		}
	}
	for _, v := range []studioScene{
		{Preset: "print", LoopMS: 1000},
		{Preset: "print", Builtin: "puppet"},
		{Preset: "print", Builtin: "morph", LoopMS: 999},
		{Preset: "print", Builtin: "morph", LoopMS: 6001},
		{Preset: "print", Builtin: "custom", LoopMS: 1000},
		{Preset: "city", Builtin: "morph", LoopMS: 1000},
	} {
		v.Sticker.Enabled = true
		if _, err := compactScene(v); err == nil {
			t.Fatalf("accepted unsupported vector %+v", v)
		}
	}
}
