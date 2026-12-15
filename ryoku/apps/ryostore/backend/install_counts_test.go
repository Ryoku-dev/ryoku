package main

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestExplicitInstallCounts(t *testing.T) {
	for _, name := range []string{"fresh", "desktop", "part", "unrequested", "disabled", "late-opt-in", "opt-out", "symlink", "mirror", "adoption", "migration", "error", "broken-helper"} {
		t.Run(name, func(t *testing.T) {
			f := newShellFixture(t)
			t.Setenv("RYOSTORE_APP_PREVIEW", "")
			f.addSplitItem("split", "1.0.0", splitShell(), splitFiles(), splitParts(), nil)
			cache := f.cache()
			if name != "mirror" {
				// Match the real source without making a network request.
				cache.base = defaultCatalogBase
				dir := filepath.Join(f.home, "files", "Ryoku-dev", "ryostore")
				if err := os.MkdirAll(dir, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(f.catalogue, filepath.Join(dir, "main")); err != nil {
					t.Fatal(err)
				}
				cache.client.Transport = http.NewFileTransport(http.Dir(filepath.Join(f.home, "files")))
				cache.download = cache.client
			}
			marker := filepath.Join(storeStateDir(), "install-counts", "enabled")
			if name != "disabled" && name != "late-opt-in" {
				writeShellTestFile(t, marker, "yes\n", 0600)
				if name == "symlink" {
					if err := os.Rename(marker, marker+".real"); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(marker+".real", marker); err != nil {
						t.Fatal(err)
					}
				}
			}
			stub := filepath.Join(f.home, "ryostore-content")
			log := filepath.Join(f.home, "calls")
			t.Setenv("TEST_COUNTS_LOG", log)
			writeShellTestFile(t, stub, "#!/bin/sh\necho \"$*\" >> \"$TEST_COUNTS_LOG\"\nexit 1\n", 0700)
			old := installCountHelper
			installCountHelper = func() string { return stub }
			t.Cleanup(func() { installCountHelper = old })
			provider := newShellItemProvider("subshells", cache)
			args := []string{"subshells", "split"}
			switch name {
			case "desktop":
				args = append(args, "--part", partDesktop)
			case "part":
				args = append(args, "--part", partBar)
			case "migration":
				writeLegacyInstall(t, "split")
			case "adoption":
				dst, _, err := productDestination("subshells", "split")
				if err != nil {
					t.Fatal(err)
				}
				writeShellTestFile(t, filepath.Join(dst, "manifest.json"), "{}", 0600)
			case "broken-helper":
				if err := os.Remove(stub); err != nil {
					t.Fatal(err)
				}
			case "late-opt-in", "opt-out":
				old := writeProductRevision
				writeProductRevision = func(revision StoreRevision) error {
					if name == "late-opt-in" {
						writeShellTestFile(t, marker, "yes\n", 0600)
					} else {
						_ = os.Remove(marker)
					}
					return old(revision)
				}
				t.Cleanup(func() { writeProductRevision = old })
			case "error":
				old := writeProductRevision
				writeProductRevision = func(StoreRevision) error { return os.ErrPermission }
				t.Cleanup(func() { writeProductRevision = old })
			}
			for range 2 {
				var err error
				if name == "unrequested" {
					err = provider.Install(context.Background(), "split")
				} else {
					err = runInstall([]Provider{provider}, args)
				}
				if (err != nil) != (name == "error") {
					t.Fatalf("install returned %v", err)
				}
			}
			data, err := os.ReadFile(log)
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			want := ""
			if name == "fresh" || name == "desktop" {
				want = "record-install subshells split\n"
			}
			if string(data) != want {
				t.Fatalf("helper calls: %q, want %q", data, want)
			}
		})
	}
}
