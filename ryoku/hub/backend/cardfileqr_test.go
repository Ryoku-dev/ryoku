package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCardfileAcceptNeedsTheHashOfTheCheckedFile(t *testing.T) {
	a := cfEnv(t)
	sealed, qr := cfSeal(t, a, cfGood(t, a))
	f := filepath.Join(t.TempDir(), "c.ryocard")
	os.WriteFile(f, sealed, 0600)
	dir, _ := cardfileCardsDir()
	stored := func() bool { _, e := os.Stat(filepath.Join(dir, cardfileStoreID(a.id, "Ember Card"))); return e == nil }

	checked, e := cfRunRaw(t, qr, "check", f)
	if e != nil || checked["sha256"] != cardfileHash(sealed) {
		t.Fatal("the check must print the file's hash", e, checked["sha256"])
	}
	if _, e := cfRunRaw(t, qr, "accept", f); e == nil || stored() {
		t.Fatal("accept worked without a hash")
	}
	if _, e := cfRunRaw(t, qr, "accept", "--hash", strings.Repeat("0", 64), f); e == nil || stored() {
		t.Fatal("accept worked with the wrong hash")
	}
	// the file changes after the person saw its report: the old hash no longer fits
	other, qr2 := cfSeal(t, a, cfGood(t, a, cfFile{name: "a.txt", body: "x"}))
	os.WriteFile(f, other, 0600)
	if _, e := cfRunRaw(t, qr2, "accept", "--hash", checked["sha256"].(string), f); e == nil || stored() {
		t.Fatal("accept took a file that changed since the check")
	}
	if _, e := cfRunRaw(t, qr2, "accept", "--hash", cardfileHash(other), f); e != nil || !stored() {
		t.Fatal("accept refused the file whose hash was given", e)
	}
}

func TestCardfileQRDrawAndRead(t *testing.T) {
	for _, tool := range []string{"qrencode", "zbarimg"} {
		if _, e := exec.LookPath(tool); e != nil {
			t.Skip(tool, "is not installed")
		}
	}
	a := cfEnv(t)
	_, qr := cfSeal(t, a, cfGood(t, a))
	png := filepath.Join(t.TempDir(), "qr.png")
	if _, e := cfRunRaw(t, qr, "qr", png); e != nil {
		t.Fatal(e)
	}
	got, e := cfRunRaw(t, "", "qr-read", png)
	if e != nil || got["text"] != qr {
		t.Fatal("the QR did not read back", e, got)
	}
	// the screen scan the binder uses: the key comes back on stdout and never reaches the clipboard
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "wl-copy"), []byte("#!/bin/sh\ntouch "+bin+"/copied\n"), 0700)
	for _, name := range []string{"notify-send", "xdg-open"} {
		os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"), 0700)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH")+":/usr/bin")
	scan, e := exec.Command("bash", "../../shell/scripts/ryoku-cmd-qr-scan", "--print", "--file", png).Output()
	if _, copied := os.Stat(bin + "/copied"); e != nil || strings.TrimSpace(string(scan)) != qr || copied == nil {
		t.Fatal("the scan must print the QR and leave the clipboard alone", e, string(scan), copied)
	}
	if _, e := cfRunRaw(t, "hello", "qr", png+"2"); e == nil {
		t.Fatal("drew a QR for text that is not a card's")
	}
	plain := filepath.Join(t.TempDir(), "plain.png")
	if out, e := exec.Command("qrencode", "-o", plain, "just text").CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	if _, e := cfRunRaw(t, "", "qr-read", plain); e == nil {
		t.Fatal("read a QR that holds no card")
	}
}

// The QR text holds the card's key, so no command line may carry it.
func TestCardfileQRTextNeverInArgv(t *testing.T) {
	a := cfEnv(t)
	_, qr := cfSeal(t, a, cfGood(t, a))
	var seen []string
	oldQR := cardfileQRDrawHook
	cardfileQRDrawHook = func(argv []string) { seen = argv }
	t.Cleanup(func() { cardfileQRDrawHook = oldQR })
	cfRunRaw(t, qr, "qr", filepath.Join(t.TempDir(), "q.png"))
	for _, arg := range seen {
		if strings.Contains(arg, qr) || strings.Contains(arg, "ryocard:") {
			t.Fatal("QR text in argv", arg)
		}
	}
	if len(seen) == 0 {
		t.Fatal("hook not called")
	}
}
