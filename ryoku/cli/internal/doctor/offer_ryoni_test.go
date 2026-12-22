package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// withOfferState is a pacman box from before Ryoni shipped: it is not
// installed, nothing was ever said about it, and the repository serves it.
func withOfferState(t *testing.T, present map[string]bool) {
	t.Helper()
	withShippedAppTestState(t, present)
	oldDownload, oldLive, oldRetry := ryoniDownload, liveImage, offerRetry
	ryoniDownload = func() (int, bool) { return 356, true }
	liveImage = func() bool { return false }
	offerRetry = 0
	t.Cleanup(func() { ryoniDownload, liveImage, offerRetry = oldDownload, oldLive, oldRetry })
	t.Setenv("HOME", t.TempDir())
	t.Setenv("RYOKU_APPS_FILE", filepath.Join(t.TempDir(), "apps.json"))
}

func TestRyoniOfferRule(t *testing.T) {
	choose := func(choice string) func(*testing.T) {
		return func(t *testing.T) {
			if err := os.WriteFile(os.Getenv("RYOKU_APPS_FILE"), []byte(`{"ryoni": "`+choice+`"}`), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, tc := range map[string]struct {
		set    func(*testing.T)
		offer  bool
		ledger bool
	}{
		"an old install without it":             {func(*testing.T) {}, true, false},
		"Void, Fedora, NixOS":                   {func(*testing.T) { hasPacman = func() bool { return false } }, false, false},
		"pacman without the package to install": {func(*testing.T) { ryoniDownload = func() (int, bool) { return 0, false } }, false, false},
		"the live image":                        {func(*testing.T) { liveImage = func() bool { return true } }, false, false},
		"already installed":                     {func(*testing.T) { appInstalled = func(pkg string) bool { return pkg == "ryoni" } }, false, true},
		"its own installer's copy": {func(t *testing.T) {
			bin := filepath.Join(os.Getenv("HOME"), ".local/bin")
			if err := os.MkdirAll(bin, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(bin, "ryoku-ryoni"), nil, 0o755); err != nil {
				t.Fatal(err)
			}
		}, false, true},
		"removed in Settings":                {choose("removed"), false, false},
		"turned off in Settings":             {choose("off"), false, false},
		"unticked in the installer, or told": {func(*testing.T) { recordProvisioned("ryoni") }, false, true},
	} {
		t.Run(name, func(t *testing.T) {
			withOfferState(t, nil)
			tc.set(t)
			if _, offer := ryoniOffer(); offer != tc.offer {
				t.Errorf("offer = %v, want %v", offer, tc.offer)
			}
			if provisioned()["ryoni"] != tc.ledger {
				t.Errorf("ledger = %v, want %v", provisioned(), tc.ledger)
			}
		})
	}
}

// fakeCommands puts a notify-send with this body and a ryoku-shell on PATH and
// returns the file both log to.
func fakeCommands(t *testing.T, notify string) string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	for name, body := range map[string]string{
		"notify-send": `echo "notify $*" >>` + log + "\n" + notify,
		"ryoku-shell": `echo "shell $*" >>` + log,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	return log
}

func TestOfferRyoniOnce(t *testing.T) {
	for name, tc := range map[string]struct {
		answer string
		shell  string
	}{
		"the button opens the page": {"echo 7; echo open", "shell hub open ryoku-apps"},
		"dismissed or ignored":      {"echo 7", ""},
	} {
		t.Run(name, func(t *testing.T) {
			withOfferState(t, nil)
			log := fakeCommands(t, tc.answer)
			for range 2 {
				if err := OfferRyoni(); err != nil {
					t.Fatal(err)
				}
			}
			body, _ := os.ReadFile(log)
			if strings.Count(string(body), "notify ") != 1 || !strings.Contains(string(body), "356 MB") {
				t.Errorf("want one notification with the size, got:\n%s", body)
			}
			if got := strings.Contains(string(body), "shell "); got != (tc.shell != "") || !strings.Contains(string(body), tc.shell) {
				t.Errorf("want %q after the answer, got:\n%s", tc.shell, body)
			}
		})
	}
}

// A desktop that never took the notification has not offered anything.
func TestOfferRyoniUnseenIsNotSpent(t *testing.T) {
	withOfferState(t, nil)
	fakeCommands(t, "echo 0; exit 1") // what libnotify prints with nobody listening
	if err := OfferRyoni(); err != nil {
		t.Fatal(err)
	}
	if provisioned()["ryoni"] {
		t.Error("recorded as offered although nothing was shown")
	}
}

func TestParseDownloadSize(t *testing.T) {
	if size, ok := parseDownloadSize("Name            : ryoni\nDownload Size   : 356.02 MiB\nInstalled Size  : 866.84 MiB\n"); !ok || size != 356 {
		t.Errorf("size = %d, %v", size, ok)
	}
	if _, ok := parseDownloadSize("Name : ryoni\n"); ok {
		t.Error("no size is not a size")
	}
}
