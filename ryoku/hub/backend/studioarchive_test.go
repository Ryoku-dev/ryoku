package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"hash/crc32"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestStudioArchiveEditableCopy(t *testing.T) {
	studioTestHome(t)
	id, dir := studioTestCreate(t, "Night pool")
	p := studioNewProject("Night pool")
	p.Card.Sticker.Enabled = true
	p.Card.Scene.Preset = "pond"
	a := studioTestLayer("art")
	a.Kind = "image"
	a.Motion = []studioMotion{{Preset: "bob", Amount: .3, Speed: 1}}
	got, err := studioImportBytes(dir, testPNGBytes(t, 48, 64))
	if err != nil {
		t.Fatal(err)
	}
	a.Src = got.Asset
	b := studioTestLayer("tree")
	b.Kind = "image"
	b.Src, err = studioKeepAsset(dir, []byte(`<svg viewBox="0 0 30 50"><rect width="30" height="50" fill="#ffaa11"/></svg>`), "svg")
	if err != nil {
		t.Fatal(err)
	}
	p.Layers = []studioLayer{a, b}
	unused, err := studioKeepAsset(dir, []byte("private, discarded art"), "png")
	if err != nil {
		t.Fatal(err)
	}
	p.Assets = map[string]studioAsset{a.Src: got.studioAsset, unused: got.studioAsset}
	if err = studioWrite(dir, p); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "pool.ryokuproject")
	export := []string{"export-project", id, path}
	if _, err := studioCommand(export, nil); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil || bytes.Contains(before, []byte(unused)) || bytes.Contains(before, []byte("discarded art")) {
		t.Fatal("archive includes unused artwork", err)
	}
	if _, err := studioCommand(export, nil); err == nil {
		t.Fatal("overwrote an existing file")
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(after, before) {
		t.Fatal("original modified")
	}
	var previous string
	for range 2 {
		out, err := studioCommand([]string{"import-project", path}, nil)
		if err != nil {
			t.Fatal(err)
		}
		other := out.(map[string]string)["id"]
		q, _, err := studioLoad(other)
		if err != nil || other == previous || other == id || len(q.Assets) != 2 || len(q.Layers) != 2 || q.Card.Scene.Preset != "pond" || !reflect.DeepEqual(q.Layers[0].Motion, a.Motion) || q.Assets[q.Layers[0].Src].Height != 64 || q.Assets[q.Layers[1].Src].Width != 30 {
			t.Fatalf("edited copy: %+v %v", q, err)
		}
		if err = studioRename(other, "Copy"); err != nil {
			t.Fatal(err)
		}
		previous = other
	}
	original, _, err := studioLoad(id)
	if err != nil || original.Name != "Night pool" || studioWornLive() != nil {
		t.Fatal("import altered the original or changed what the reader is wearing", err)
	}
}

func TestStudioArchiveRefusesUnsafeContents(t *testing.T) {
	studioTestHome(t)
	path := filepath.Join(t.TempDir(), "bad.ryokuproject")
	refuse := func(p studioProject, entries ...rawZipEntry) {
		t.Helper()
		body, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		entries = append(entries, rawZipEntry{name: "project.json", data: body})
		if err := os.WriteFile(path, rawZip(t, entries...), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := studioImportProject(path); err == nil {
			t.Fatal("accepted unsafe project")
		}
		if projects, err := studioList(); err != nil || len(projects) > 0 {
			t.Fatal("failed import left a project behind", err)
		}
	}
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, studioArchiveLimit+1); err != nil {
		t.Fatal(err)
	}
	if _, err := studioImportProject(path); err == nil {
		t.Fatal("import exceeded the archive limit")
	}
	p := studioNewProject("Sketch")
	for _, name := range []string{"../project.json", "project.json", "qml/Script.qml", "assets/aaaaaaaaaaaaaaaa.png", "assets/../evil.qml"} {
		refuse(p, rawZipEntry{name: name, data: []byte("unused")})
	}
	p.Face = "Script.qml"
	refuse(p)
	p.Face = ""
	p.QML = map[string]string{"Script.qml": "1234abcd"}
	refuse(p)
	p.QML = nil
	l := studioTestLayer("layer")
	l.Kind = "qml"
	l.Src = "Script.qml"
	p.Layers = []studioLayer{l}
	refuse(p)
	p.Layers[0].Kind = "image"
	p.Layers[0].Src = "../../image.png"
	refuse(p)
	for ext, body := range map[string][]byte{"svg": []byte(`<svg viewBox="0 0 2 2"><script>alert(0)</script></svg>`), "png": []byte("invalid picture")} {
		sum := sha256.Sum256(body)
		src := hex.EncodeToString(sum[:8]) + "." + ext
		p.Layers[0].Src = src
		refuse(p)
		refuse(p, rawZipEntry{name: "assets/" + src, data: body})
	}
}

func TestStudioArchiveNoQMLorSymlinks(t *testing.T) {
	studioTestHome(t)
	id, dir := studioTestCreate(t, "Code")
	path := filepath.Join(t.TempDir(), "file.ryokuproject")
	if err := os.Symlink("absent.ryokuproject", path); err != nil {
		t.Fatal(err)
	}
	if _, err := studioExportProject(id, path); err == nil {
		t.Fatal("followed output link")
	}
	if _, err := studioImportProject(path); err == nil {
		t.Fatal("followed input link")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "Mine.qml")
	if err := os.WriteFile(file, []byte("import QtQuick\nItem {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := studioImportQML(id, file); err != nil {
		t.Fatal(err)
	}
	if _, err := studioExportProject(id, path); err == nil {
		t.Fatal("exported QML")
	}
}

type rawZipEntry struct {
	name  string
	data  []byte
	flags uint16
	junk  []byte
}

// Hand-laid archives for layout faults no ordinary writer produces.
func rawZip(t *testing.T, entries ...rawZipEntry) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, e := range entries {
		f, err := w.CreateRaw(&zip.FileHeader{Name: e.name, Method: zip.Store, Flags: e.flags, CRC32: crc32.ChecksumIEEE(e.data), CompressedSize64: uint64(len(e.data)), UncompressedSize64: uint64(len(e.data))})
		if err != nil {
			t.Fatal(err)
		}
		f.Write(e.data)
		f.Write(e.junk)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func testPNGBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
