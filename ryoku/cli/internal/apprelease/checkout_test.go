package apprelease

import (
	"archive/tar"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func addCheckoutIcon(t *testing.T, tw *tar.Writer) {
	t.Helper()
	if err := tw.WriteHeader(&tar.Header{Name: "usr/share/" + checkoutIcon, Mode: 0644, Size: 6}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("<svg/>")); err != nil {
		t.Fatal(err)
	}
}

func testCheckoutExtractor(t *testing.T, bin string) {
	t.Helper()
	reader := "/usr/bin/bsdtar"
	if _, err := os.Stat(reader); err != nil {
		reader = "/usr/bin/tar"
	}
	if err := os.Symlink(reader, filepath.Join(bin, "bsdtar")); err != nil {
		t.Fatal(err)
	}
}

func TestCheckoutReleaseAvoidsLegacyPackageOwnership(t *testing.T) {
	for _, scenario := range []string{"legacy", "foreign", "bad checksum"} {
		t.Run(scenario, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local/share"))
			var payload bytes.Buffer
			tarball := tar.NewWriter(&payload)
			body := []byte("#!/bin/sh\nprintf 'native fleet dashboard\\n'\n")
			if err := tarball.WriteHeader(&tar.Header{Name: "usr/bin/ryoport", Mode: 0o755, Size: int64(len(body))}); err != nil {
				t.Fatal(err)
			}
			if _, err := tarball.Write(body); err != nil {
				t.Fatal(err)
			}
			addCheckoutIcon(t, tarball)
			if err := tarball.Close(); err != nil {
				t.Fatal(err)
			}
			f := &fixture{repo: Ryoport.Repo, tag: "v1.0.0", pkgAsset: "ryoport-1.0.0-1-x86_64.pkg.tar.zst", pkgBytes: payload.Bytes()}
			if scenario == "bad checksum" {
				f.shaOverride = strings.Repeat("0", 64)
			}
			server := f.server()
			defer server.Close()
			var rec recorder
			c := newClient(t, server, f, "", pkgMeta{Name: "ryoport", Version: "1.0.0-1", Arch: wantArch}, nil, &rec)
			c.app = Ryoport
			c.listFiles = func(context.Context, string) ([]string, error) {
				return []string{"/usr/bin/ryoport", "/usr/bin/ryovm"}, nil
			}
			bin := filepath.Join(home, "fakebin")
			if err := os.MkdirAll(bin, 0o755); err != nil {
				t.Fatal(err)
			}
			testCheckoutExtractor(t, bin)
			owner := "ryoku-desktop"
			if scenario == "foreign" {
				owner = "other-package"
			}
			if err := os.WriteFile(filepath.Join(bin, "pacman"), []byte("#!/bin/sh\n[ \"$1\" = -Ql ] || exit 2\necho "+owner+" /usr/bin/ryoport\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
			c.fileOwners = packageOwners
			c.legacyInstall = func(ctx context.Context, path, version string) error {
				return installCheckoutRyoport(ctx, home, path, version, false)
			}
			st, err := c.Ensure(context.Background())
			if atomic.LoadInt32(&rec.installs) != 0 {
				t.Fatal("attempted a system package transaction")
			}
			if scenario != "legacy" {
				if err == nil || checkoutRyoportVersion(home) != "" {
					t.Fatalf("untrusted/conflicting package deployed: %+v, %v", st, err)
				}
				return
			}
			if err != nil || !st.Updated || checkoutRyoportVersion(home) != "1.0.0-1" {
				t.Fatalf("Ensure = %+v, %v", st, err)
			}
			for _, name := range checkoutCommands {
				out, err := exec.Command(filepath.Join(home, ".local/bin", name)).CombinedOutput()
				if err != nil || string(out) != "native fleet dashboard\n" {
					t.Fatalf("%s: %v: %s", name, err, out)
				}
			}
			active := filepath.Join(home, ".local/share/applications", CheckoutDesktopID)
			if data, err := os.ReadFile(active); err != nil || string(data) != visibleDesktop {
				t.Fatalf("active launcher: %q, %v", data, err)
			}
			desktop := filepath.Join(home, ".local/share/applications/ryovm.desktop")
			data, err := os.ReadFile(desktop)
			if err != nil || !strings.Contains(string(data), "Hidden=true\n") || strings.Contains(string(data), "qs -c") {
				t.Fatalf("launcher = %q, %v", data, err)
			}
			custom := filepath.Join(home, ".local/bin/ryossh")
			if err := os.Remove(custom); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(custom, []byte("custom"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := removeCheckoutRyoport(home, filepath.Join(home, ".local/share")); err != nil {
				t.Fatal(err)
			}
			if checkoutRyoportVersion(home) != "" {
				t.Fatal("retirement left the user release installed")
			}
			if data, err := os.ReadFile(custom); err != nil || string(data) != "custom" {
				t.Fatal("retirement removed the user's replacement command")
			}
			if _, err := os.Stat(desktop); !os.IsNotExist(err) {
				t.Fatal("retirement left the old launcher override")
			}
		})
	}
}

func TestCheckoutPreservesAccountOverridesAndRollsBack(t *testing.T) {
	for _, mode := range []string{"restore", "collision", "automatic", "old launcher"} {
		t.Run(mode, func(t *testing.T) {
			home := t.TempDir()
			extractor := t.TempDir()
			testCheckoutExtractor(t, extractor)
			t.Setenv("PATH", extractor+":"+os.Getenv("PATH"))
			data := filepath.Join(home, "custom/data")
			t.Setenv("HOME", home)
			t.Setenv("XDG_DATA_HOME", data)
			archive := filepath.Join(home, "ryoport.tar")
			f, err := os.Create(archive)
			if err != nil {
				t.Fatal(err)
			}
			tw := tar.NewWriter(f)
			payload := "replacement"
			if err := tw.WriteHeader(&tar.Header{Name: "usr/bin/ryoport", Mode: 0755, Size: int64(len(payload))}); err != nil {
				t.Fatal(err)
			}
			if _, err := tw.Write([]byte(payload)); err != nil {
				t.Fatal(err)
			}
			addCheckoutIcon(t, tw)
			if err := tw.Close(); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
			bin := filepath.Join(home, ".local/bin/ryoport")
			alias := filepath.Join(home, ".local/bin/ryossh")
			canonical := filepath.Join(data, "applications", CheckoutDesktopID)
			legacy := filepath.Join(data, "applications", LegacyDesktopID)
			if mode == "old launcher" {
				accountFile(t, legacy, checkoutDesktop)
			} else {
				accountFile(t, bin, "user command")
				accountFile(t, canonical, "user desktop")
				accountFile(t, legacy, "user mask")
				if err := os.Symlink("ryoport", alias); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "collision" {
				accountFile(t, canonical+".before-ryoku-ryoport", "earlier backup")
			}
			err = installCheckoutRyoport(context.Background(), home, archive, "2.0.0-1", mode != "automatic")
			if mode == "collision" || mode == "automatic" {
				if err == nil || CheckoutRyoportVersion() != "" {
					t.Fatalf("unwanted install: %v", err)
				}
			} else {
				if err != nil || CheckoutRyoportVersion() != "2.0.0-1" {
					t.Fatalf("install: %v", err)
				}
				sameContents(t, canonical, visibleDesktop)
				sameContents(t, filepath.Join(data, checkoutIcon), "<svg/>")
				sameContents(t, legacy, legacyMask)
				sameContents(t, alias, payload)
				if err := UninstallCheckoutRyoport(); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "old launcher" {
				if body, err := os.ReadFile(legacy); err != nil || !strings.Contains(string(body), "Hidden=true") {
					t.Fatalf("old launcher exposed again: %s %v", body, err)
				}
				return
			}
			sameContents(t, bin, "user command")
			sameContents(t, canonical, "user desktop")
			sameContents(t, legacy, "user mask")
			if target, err := os.Readlink(alias); err != nil || target != "ryoport" {
				t.Fatalf("alias changed: %q %v", target, err)
			}
		})
	}
}

func TestCheckoutDependenciesUsePacmanTestOnly(t *testing.T) {
	bin := t.TempDir()
	accountFile(t, filepath.Join(bin, "bsdtar"), "#!/bin/sh\n[ \"$*\" = '-xOf app.pkg .PKGINFO' ] || exit 1\nprintf 'depend = wayland\\ndepend = openssh>=9\\noptdepend = other\\n'\n")
	accountFile(t, filepath.Join(bin, "pacman"), "#!/bin/sh\n[ \"$*\" = '-T -- wayland openssh>=9' ] || exit 1\n[ -n \"$MISSING\" ] || exit 0\necho openssh\nexit 127\n")
	t.Setenv("PATH", bin)
	t.Setenv("MISSING", "")
	if err := checkCheckoutDependencies(context.Background(), "app.pkg"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MISSING", "yes")
	if err := checkCheckoutDependencies(context.Background(), "app.pkg"); err == nil || !strings.Contains(err.Error(), "openssh") {
		t.Fatalf("missing dependency: %v", err)
	}
}
