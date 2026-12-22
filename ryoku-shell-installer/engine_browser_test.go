package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBrowserChoiceOnlySeedsXDG(t *testing.T) {
	bin := t.TempDir()
	stub := "#!/bin/sh\nprintf '%s\\n' \"$@\" >>\"$XDG_CALLS\"\nexit \"${XDG_STATUS:-0}\"\n"
	if err := os.WriteFile(filepath.Join(bin, "xdg-mime"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	for _, tc := range []struct {
		name, browser, installed, want string
		existing, failXDG              bool
	}{
		{"firefox", "firefox", "firefox.desktop", "firefox.desktop", false, false},
		{"chromium", "chromium", "chromium.desktop", "chromium.desktop", true, false},
		{"fedora-firefox", "firefox", "org.mozilla.firefox.desktop", "org.mozilla.firefox.desktop", false, false},
		{"fedora-chromium", "chromium", "chromium-browser.desktop", "chromium-browser.desktop", false, false},
		{"zen", "zen", "zen.desktop", "zen.desktop", false, false},
		{"zen-browser", "zen", "zen-browser.desktop", "zen-browser.desktop", true, false},
		{"zen-app-id", "zen", "app.zen_browser.zen.desktop", "app.zen_browser.zen.desktop", false, false},
		{"none-skips-installed", "none", "firefox.desktop", "", true, false},
		{"missing", "zen", "firefox.desktop", "", false, false},
		{"xdg-failure", "chromium", "chromium.desktop", "chromium.desktop", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, apps := t.TempDir(), t.TempDir()
			t.Setenv("HOME", home)
			calls := filepath.Join(home, "calls")
			t.Setenv("XDG_CALLS", calls)
			t.Setenv("XDG_STATUS", "0")
			if tc.failXDG {
				t.Setenv("XDG_STATUS", "1")
			}
			if err := os.WriteFile(filepath.Join(apps, tc.installed), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			store := filepath.Join(home, ".config", "ryoku", "desktop.json")
			const before = `{"desktop":{"apps":{"browser":"my-browser --private", "files":"my-files"}}}`
			if tc.existing {
				if err := os.MkdirAll(filepath.Dir(store), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(store, []byte(before), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			e := &engine{p: &plan{browser: tc.browser}, f: &facts{homeDir: home}}
			if err := e.setDefaultBrowser(apps); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(calls)
			if tc.want == "" {
				if !os.IsNotExist(err) {
					t.Fatalf("unexpected xdg-mime call: %q, err %v", data, err)
				}
			} else if want := "default\n" + tc.want + "\nx-scheme-handler/http\nx-scheme-handler/https\ntext/html\n"; err != nil || string(data) != want {
				t.Fatalf("xdg-mime arguments = %q, want %q (err %v)", data, want, err)
			}
			data, err = os.ReadFile(store)
			if tc.existing {
				if err != nil || string(data) != before {
					t.Fatalf("browser choice changed explicit roles: %q, err %v", data, err)
				}
			} else if !os.IsNotExist(err) {
				t.Fatalf("browser choice created a desktop override: %q, err %v", data, err)
			}
		})
	}
}
