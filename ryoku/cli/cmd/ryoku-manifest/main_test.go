package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProviderVariantMustReachManifest(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "sample")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "caps.go"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(`var caps = Caps{Packages: []string{"ryoku-desktop-sample", "sample"}}`)
	if _, err := readDirBodies(root, "caps.go"); err == nil {
		t.Fatal("accepted an inline package list that the manifest would silently skip")
	}
	write(`var compositorPackages = []string{"ryoku-desktop-sample", "sample"}`)
	if bodies, err := readDirBodies(root, "caps.go"); err != nil || bodies["sample"] == "" {
		t.Fatalf("missing provider in release inputs: %v, %v", bodies, err)
	}
}
