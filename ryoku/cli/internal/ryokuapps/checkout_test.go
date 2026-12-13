package ryokuapps

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"ryoku-cli/internal/apprelease"
	"ryoku-cli/internal/host"
)

func TestRyoportCheckoutList(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	for _, tc := range []struct {
		name, line                  string
		manager                     host.PackageManager
		packaged, account           string
		checkout, installed, update bool
	}{
		{"missing", "unstable-dev", host.Pacman, "", "", true, false, false},
		{"old", "testing", host.Pacman, "", "1.0.1-1", true, true, true},
		{"current", "unstable", host.Pacman, "", "2.0.0-1", true, true, false},
		{"packaged", "testing", host.Pacman, "2.0.0-1", "1.0.1-1", false, true, false},
		{"stable", "main", host.Pacman, "", "1.0.1-1", false, false, false},
		{"native", "testing", host.DNF, "", "1.0.1-1", false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := Lister{Packages: fakePackages{manager: tc.manager, installed: map[string]string{"ryoport": tc.packaged}}, Line: tc.line,
				Checkout: func() (string, bool) {
					if !tc.checkout {
						t.Fatal("consulted checkout over package or unsupported channel")
					}
					return tc.account, true
				},
				Latest: func(_ context.Context, app apprelease.App) (string, error) {
					if app.Name != "ryoport" {
						return "", nil
					}
					if app.Prerelease() {
						return "2.0.0-1", nil
					}
					return "1.0.1-1", nil
				},
			}
			report, err := l.List(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			row := rowByID(t, report, "ryoport")
			if row.Installed != tc.installed || row.Update != tc.update || row.Checkout != tc.checkout || row.DesktopID != apprelease.CheckoutDesktopID || !row.Removable {
				t.Fatalf("Ryoport = %+v", row)
			}
			if rowByID(t, report, "ryotunes").Checkout {
				t.Fatal("checkout escaped the Ryoport row")
			}
		})
	}
}

func TestCheckoutActions(t *testing.T) {
	for _, action := range []string{"install", "update", "remove"} {
		t.Run(action, func(t *testing.T) {
			h, out, _ := testHelper(t, host.Pacman, "")
			h.Line = "unstable-dev"
			h.Query = func(string, ...string) (string, int) { t.Fatal("checkout ran a package transaction"); return "", 1 }
			called := false
			h.Release = func(_ context.Context, app apprelease.App, update bool, opts apprelease.Options) (apprelease.Status, error) {
				if app.Name != "ryoport" || app.Epoch != "" || !app.Prerelease() || update != (action == "update") || action == "remove" {
					t.Fatalf("wrong release %+v, update %t", app, update)
				}
				called = true
				opts.Resolved("1.0.1-1", "2.0.0-1")
				return apprelease.Status{Installed: "1.0.1-1", Latest: "2.0.0-1", Updated: true}, nil
			}
			removed := false
			code := h.checkout([]string{action, "ryoport"}, func() (string, bool) { return "1.0.1-1", true }, func() error { removed = true; return nil })
			events := readEvents(t, out)
			if code != exitOK || called == removed || removed != (action == "remove") || !lastDone(t, events).OK || len(events[0].Steps) != 1 || events[0].Steps[0].Name != "ryoport" || events[0].Steps[0].Manager != "apprelease" {
				t.Fatalf("exit %d, release %t, removal %t, events %+v", code, called, removed, events)
			}
		})
	}
}

func TestCheckoutRefusesOtherAppsAndOwners(t *testing.T) {
	for _, tc := range []struct {
		args, line string
		account    bool
		code       int
	}{
		{"install ryotunes", "testing", true, exitUsage},
		{"install ryoport extra", "testing", true, exitUsage},
		{"remove ryoport", "testing", false, exitRefused},
		{"install ryoport", "main", true, exitRefused},
		{"remove ryoport", "testing", true, exitRefused},
	} {
		h, out, _ := testHelper(t, host.Pacman, "")
		h.Line = tc.line
		got := h.checkout(strings.Fields(tc.args), func() (string, bool) { return "", tc.account }, func() error { t.Fatal("removed app"); return nil })
		if got != tc.code || lastDone(t, readEvents(t, out)).OK {
			t.Fatalf("%s: code %d", tc.args, got)
		}
	}
	for _, args := range [][]string{{"reconcile"}, {"reconcile", "ryoni"}, {"reconcile", "ryotunes", "other"}} {
		var out, stderr bytes.Buffer
		if code := Main(args, &out, &stderr); code != exitUsage || out.Len() != 0 {
			t.Fatalf("args=%v, code=%d", args, code)
		}
	}
}

func TestCheckoutCancelsVerifiedDownload(t *testing.T) {
	h, out, _ := testHelper(t, host.Pacman, "")
	h.Line = "testing"
	h.Stdin = strings.NewReader("cancel\n")
	h.Release = func(ctx context.Context, _ apprelease.App, _ bool, _ apprelease.Options) (apprelease.Status, error) {
		select {
		case <-ctx.Done():
			return apprelease.Status{}, ctx.Err()
		case <-time.After(2 * time.Second):
			t.Fatal("download did not stop")
			return apprelease.Status{}, nil
		}
	}
	if code := h.checkout([]string{"--stdin-cancel", "install", "ryoport"}, func() (string, bool) { return "", true }, nil); code != exitCancelled || lastDone(t, readEvents(t, out)).OK {
		t.Fatalf("cancel exit %d", code)
	}
}

func TestRyoportPackageReleaseUsesCallerLine(t *testing.T) {
	for _, line := range []string{"main", "unstable-dev"} {
		for _, verb := range []string{"install", "update"} {
			h, out, _ := testHelper(t, host.Pacman, "")
			h.Line = line
			h.Release = func(_ context.Context, app apprelease.App, update bool, opts apprelease.Options) (apprelease.Status, error) {
				if app.Name != "ryoport" || app.Prerelease() != (line == "unstable-dev") || update != (verb == "update") {
					t.Fatalf("%s %s received %+v, update=%t", line, verb, app, update)
				}
				opts.Resolved("", "1.0.1-1")
				return apprelease.Status{Installed: "1.0.1-1", Updated: true}, nil
			}
			if code := h.Run([]string{"ryoku", verb, "ryoport"}); code != exitOK || !lastDone(t, readEvents(t, out)).OK {
				t.Fatalf("exit %d", code)
			}
		}
	}
}
