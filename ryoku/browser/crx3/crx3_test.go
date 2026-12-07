package main

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"
)

func TestPackVerifyRoundTrip(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "ext")
	if err := os.MkdirAll(filepath.Join(src, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(src, "manifest.json"), []byte(`{"name":"x"}`), 0o644)
	os.WriteFile(filepath.Join(src, "src", "a.js"), []byte("1"), 0o644)
	keyPath := filepath.Join(dir, "k.pem")
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600)

	out := filepath.Join(dir, "x.crx")
	if err := run(keyPath, src, out, "", false); err != nil {
		t.Fatal(err)
	}
	crx, _ := os.ReadFile(out)
	id, archive, err := Verify(crx)
	if err != nil {
		t.Fatal(err)
	}
	pub, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if id != ID(pub) {
		t.Fatalf("id %s, want %s", id, ID(pub))
	}
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil || len(zr.File) != 2 || zr.File[0].Name != "manifest.json" || zr.File[1].Name != "src/a.js" {
		t.Fatalf("archive: %v %v", err, zr)
	}
	// Same tree, same archive bytes.
	again, _ := ZipDir(src)
	if !bytes.Equal(again, archive) {
		t.Fatal("zip is not deterministic")
	}
	// A changed archive must not verify.
	crx[len(crx)-1] ^= 0xff
	if _, _, err := Verify(crx); err == nil {
		t.Fatal("tampered crx verified")
	}
}

// The id derivation must match Chromium's for the key pinned in the
// manifest (a public key, so it lives in the repo).
func TestIDMatchesManifestKey(t *testing.T) {
	pub, err := base64.StdEncoding.DecodeString("MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEAqA8r6W6+xjUF6nEryKMzschgC8EVqZR+ao8OW/Ny6mSbhIqt6W0cUbpkN/hMk9+Byin4xo+vKcNW3dFscA+7z/8LbJpN7XrR+HAZG56YXEbEYgB9nf+/iRA7GuZB947M4oqLnfypU3kAr7hUrnmVO8/heNghSWXLqRrJjQkomehH0/Aas86IuzFYxWdCNicMNixwLir5cfHYrH3s3PvCjBce1K/g5ZQkKjU6PHtN+nV/8/m3NkwVFmsHl1LYko4oAMG7EVz2+FS2m0SbRClrpxk+u5MhPptne5bTfXW9qu+BjCtLHUn+mooC2wY8qoPhGoWJkJyZTFCgGganWcZo6QIDAQAB")
	if err != nil {
		t.Fatal(err)
	}
	if got := ID(pub); got != "mcmfbdeecgccbnlekdmalihgmpbplcij" {
		t.Fatalf("id = %s", got)
	}
}
