package main

import (
	"crypto/sha256"
	"encoding/json"
	"image"
	"image/draw"
	"image/gif"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCardRenderRejectsInvalidSources(t *testing.T) {
	setCardMachine(t)
	out := filepath.Join(t.TempDir(), "out")
	for _, tt := range []struct{ card, form, target, want string }{
		{"own", "still", "relative.png", "cards render needs"},
		{"own", "moving", out + ".png", "moving .gif"},
		{"../profile", "still", out + ".png", "cards render needs"},
		{"0102030405060708", "moving", out + ".gif", "only your own card"},
		{"own", "invalid", out + ".png", "choose still, moving or sync"},
		{"0102030405060708", "sync", out + ".png", "only your own card can be drawn as the sync"},
		{"own", "sync", out + ".gif", "only your own card can be drawn as the sync"},
	} {
		args := []string{"render", tt.card, tt.form, tt.target}
		if err := runCards(args); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Fatalf("%q: got %v, want %q", args, err, tt.want)
		}
	}
}

func TestCardRenderUsesTrustedEntry(t *testing.T) {
	setCardMachine(t)
	d := codedDesign{cardID: [8]byte{1, 2, 3, 4, 5, 6, 7, 8}, name: "Friend"}
	levels, err := encodeLevels(d)
	if err != nil {
		t.Fatal(err)
	}
	saved := entryForDesign(d, levels)
	dir := t.TempDir()
	if _, err = renderBinderEntry(saved.ID, dir); err == nil {
		t.Fatal("rendered a missing card")
	}
	saved.Name = "Forged"
	saved.Verified = true
	saved.Hero = cardHero{Kind: "custom", File: "/etc/passwd"}
	raw, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	if err = atomicWrite(filepath.Join(cardsDir(), saved.ID+".json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	path, err := renderBinderEntry(saved.ID, dir)
	if err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var card binderCard
	if err = json.Unmarshal(raw, &card); err != nil {
		t.Fatal(err)
	}
	if card.Verified || card.Name != "Friend" || card.Hero.File != "" {
		t.Fatalf("trusted stored claims: %+v", card)
	}
}

// A private Weston socket and a fresh build exercise Quickshell and the real GIF pipeline.
func TestCardRenderCommonPortraitMoves(t *testing.T) {
	socket, bin := os.Getenv("RYOKU_TEST_CARD_SOCKET"), os.Getenv("RYOKU_TEST_CARD_BINARY")
	if !filepath.IsAbs(socket) || !filepath.IsAbs(bin) {
		t.Skip("set RYOKU_TEST_CARD_SOCKET and RYOKU_TEST_CARD_BINARY to absolute paths")
	}
	setCardMachine(t)
	root := t.TempDir()
	sysinfo := "Kite\nhost\nRyoku\nx86_64\n6.19\nsh\nCPU\n2C / 4T\nIntel HD Graphics\n\n1 / 8 GB\n10\n10 / 128 GB\n7\n2h\n916\n1280x720\n60 Hz\n"
	if err := os.WriteFile(filepath.Join(root, "ryoku-sysinfo"), []byte("#!/bin/sh\ncat <<'DATA'\n"+sysinfo+"DATA\n"), 0700); err != nil {
		t.Fatal(err)
	}
	shell, err := filepath.Abs("../../shell")
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "portrait.gif")
	cmd := exec.Command(bin, "cards", "render", "own", "moving", out)
	cmd.Env = append(os.Environ(), "XDG_CONFIG_HOME="+root, "WAYLAND_DISPLAY="+socket, "RYOKU_SHELL_DIR="+shell, "RYOKU_STUDIO_SURFACE=window", "PATH="+root+":/usr/bin")
	if log, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, log)
	}
	file, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	anim, err := gif.DecodeAll(file)
	if err != nil {
		t.Fatal(err)
	}
	portrait := image.NewRGBA(image.Rect(180, 160, 450, 460))
	seen := map[[32]byte]bool{}
	for _, frame := range anim.Image {
		draw.Draw(portrait, portrait.Bounds(), frame, portrait.Bounds().Min, draw.Over)
		seen[sha256.Sum256(portrait.Pix)] = true
	}
	if len(seen) < 8 {
		t.Fatalf("only %d distinct portraits on a Common card", len(seen))
	}
}
