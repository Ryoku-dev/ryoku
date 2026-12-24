package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// A .ryokuproject is an editable copy. Only the project and pictures still
// referenced by layers travel. No preview, credentials, print, QML or history.
const studioArchiveLimit = 32 << 20

func studioArchiveSources(p studioProject) ([]string, error) {
	const noCode = "editable copies cannot include QML layers or custom QML faces"
	if p.Face != "" || len(p.QML) > 0 {
		return nil, errors.New(noCode)
	}
	if len(p.Layers) > studioLayerLimit || len(p.Assets) > studioAssetLimit {
		return nil, errors.New("too many project layers or pictures")
	}
	names := []string{}
	seen := map[string]bool{}
	for _, layer := range p.Layers {
		if layer.Kind == "qml" {
			return nil, errors.New(noCode)
		}
		if layer.Kind != "image" || seen[layer.Src] {
			continue
		}
		if !studioAssetPattern.MatchString(layer.Src) {
			return nil, errors.New("invalid project picture name")
		}
		names = append(names, layer.Src)
		seen[layer.Src] = true
	}
	sort.Strings(names)
	return names, nil
}

func studioArchiveDigest(name string, data []byte) bool {
	sum := sha256.Sum256(data)
	return name == hex.EncodeToString(sum[:8])+filepath.Ext(name)
}

func studioExportProject(id, path string) (map[string]string, error) {
	if !strings.EqualFold(filepath.Ext(path), ".ryokuproject") {
		return nil, errors.New("use a .ryokuproject filename")
	}
	p, dir, err := studioLoad(id)
	if err != nil {
		return nil, err
	}
	raw, err := studioArchive(p, dir)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return nil, err
	}
	_, err = f.Write(raw)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(path)
		return nil, err
	}
	return map[string]string{"path": path}, nil
}

func studioArchive(p studioProject, dir string) ([]byte, error) {
	names, err := studioArchiveSources(p)
	if err != nil {
		return nil, err
	}
	if len(names) > 0 {
		info, err := os.Lstat(filepath.Join(dir, "assets"))
		if err != nil || !info.IsDir() {
			return nil, errors.New("unsafe project pictures folder")
		}
	}
	// The importer rebuilds sizes, frame counts and timings from inspected bytes.
	p.Assets = nil
	manifest, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	if len(manifest) > studioProjectLimit {
		return nil, errors.New("project.json exceeds 256 KB")
	}
	var buf bytes.Buffer
	zipOut := zip.NewWriter(&buf)
	write := func(name string, data []byte) error {
		if len(data)+buf.Len() > studioArchiveLimit {
			return errors.New("editable copy exceeds 32 MB")
		}
		w, err := zipOut.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	if err = write("project.json", manifest); err != nil {
		return nil, err
	}
	for _, name := range names {
		data, err := readChosenFile(filepath.Join(dir, "assets", name), maxPictureBytes, "a project picture")
		if err != nil {
			return nil, err
		}
		if !studioArchiveDigest(name, data) {
			return nil, errors.New("a project picture changed on disk")
		}
		if err = write("assets/"+name, data); err != nil {
			return nil, err
		}
	}
	if err = zipOut.Close(); err != nil {
		return nil, err
	}
	if buf.Len() > studioArchiveLimit {
		return nil, errors.New("editable copy exceeds 32 MB")
	}
	return buf.Bytes(), nil
}

// Require the exact, uncompressed layout written above. No archive name is
// ever used as a destination path, even inside the temporary project.
func studioReadArchive(raw []byte) (studioProject, map[string]*zip.File, error) {
	var p studioProject
	r, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil || len(r.File) > studioAssetLimit+1 {
		return p, nil, errors.New("invalid or oversized project archive")
	}
	files := map[string]*zip.File{}
	total := uint64(0)
	for _, f := range r.File {
		name, asset := strings.CutPrefix(f.Name, "assets/")
		limit := uint64(maxPictureBytes)
		if name == "project.json" {
			limit = studioProjectLimit
		} else if strings.HasSuffix(name, ".svg") {
			limit = studioSVGOutputLimit
		}
		if (!asset && name != "project.json") || (asset && !studioAssetPattern.MatchString(name)) || files[name] != nil ||
			!f.Mode().IsRegular() || f.Method != zip.Store || f.Flags&1 != 0 || f.CompressedSize64 != f.UncompressedSize64 ||
			f.UncompressedSize64 > limit {
			return p, nil, errors.New("invalid or duplicate project entry")
		}
		total += f.UncompressedSize64
		if total > studioArchiveLimit {
			return p, nil, errors.New("editable copy exceeds 32 MB")
		}
		files[name] = f
	}
	if files["project.json"] == nil {
		return p, nil, errors.New("missing project.json")
	}
	manifest, err := studioArchiveBytes(files["project.json"])
	if err != nil {
		return p, nil, err
	}
	delete(files, "project.json")
	decoder := json.NewDecoder(bytes.NewReader(manifest))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&p) != nil || decoder.Decode(new(any)) != io.EOF || len(p.Assets) != 0 {
		return p, nil, errors.New("invalid project.json")
	}
	names, err := studioArchiveSources(p)
	if err != nil {
		return p, nil, err
	}
	if len(names) != len(files) {
		return p, nil, errors.New("project pictures do not match its layers")
	}
	for _, name := range names {
		if files[name] == nil {
			return p, nil, errors.New("missing project picture")
		}
	}
	return p, files, nil
}

func studioArchiveBytes(f *zip.File) ([]byte, error) {
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return readBounded(r, int64(f.UncompressedSize64))
}

func studioArchiveAsset(dir, name string, f *zip.File) (studioImported, error) {
	data, err := studioArchiveBytes(f)
	if err != nil {
		return studioImported{}, err
	}
	if !studioArchiveDigest(name, data) {
		return studioImported{}, errors.New("project picture does not match its name")
	}
	if filepath.Ext(name) != ".svg" {
		// Use the same sandbox and canonicalization as a hand-picked picture.
		return studioImportBytes(dir, data)
	}
	svg, err := studioSanitizeSVG(string(data))
	if err != nil {
		return studioImported{}, err
	}
	asset, err := studioKeepAsset(dir, svg.Data, "svg")
	w, h := studioSVGAssetSize(svg.Width, svg.Height)
	return studioImported{asset, studioAsset{Width: w, Height: h, Frames: 1, Durations: []int{0}}}, err
}

func studioImportProject(path string) (map[string]string, error) {
	if !strings.EqualFold(filepath.Ext(path), ".ryokuproject") {
		return nil, errors.New("choose a .ryokuproject file")
	}
	raw, err := readChosenFile(path, studioArchiveLimit, "an editable project")
	if err != nil {
		return nil, err
	}
	p, files, err := studioReadArchive(raw)
	if err != nil {
		return nil, err
	}
	id, dir, err := studioInstall(func(tmp string) error { return studioRebuild(tmp, p, files) })
	if err != nil {
		return nil, err
	}
	return map[string]string{"id": id, "dir": dir}, nil
}

// studioRebuild writes a read archive into a project folder, every picture through the importer.
func studioRebuild(dir string, p studioProject, files map[string]*zip.File) error {
	p.Assets = map[string]studioAsset{}
	rebuilt := map[string]string{}
	for name, f := range files {
		asset, err := studioArchiveAsset(dir, name, f)
		if err != nil {
			return fmt.Errorf("project picture %s: %w", name, err)
		}
		p.Assets[asset.Asset] = asset.studioAsset
		rebuilt[name] = asset.Asset
	}
	for i, layer := range p.Layers {
		if layer.Kind == "image" {
			p.Layers[i].Src = rebuilt[layer.Src]
		}
	}
	return studioWrite(dir, p)
}
