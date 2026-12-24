package main

// A card file made from a design that has no QML of its own carries the design too, as data under
// design/: project.json, its pictures, the song, the video. Whoever adds the card gets them rebuilt
// beside the sealed file, each through the importer a picked file goes through, so Card Studio can
// draw the card live and start a design of their own from it. A receiver that does not know the
// folder plays Card.qml and the baked planes, as before.

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const cardDesignDir = "design"

type cardDesignVideo struct {
	PosterMS int `json:"posterMs"`
}

// studioCardDesign puts the design into the card folder. Only code keeps a design home.
func studioCardDesign(p studioProject, dir, stage string, clip []byte, posterMS int) error {
	if _, err := studioArchiveSources(p); err != nil {
		return nil
	}
	p.From = ""
	if who := studioMaker(); p.By == "" {
		p.By = who
	} else if p.By != who {
		p.From = who
	}
	raw, err := studioArchive(p, dir)
	if err != nil {
		return err
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return err
	}
	to := filepath.Join(stage, cardDesignDir)
	if err = os.MkdirAll(filepath.Join(to, "assets"), 0700); err != nil {
		return err
	}
	for _, f := range zr.File {
		data, e := studioArchiveBytes(f)
		if e == nil {
			e = os.WriteFile(filepath.Join(to, filepath.FromSlash(f.Name)), data, 0600)
		}
		if e != nil {
			return e
		}
	}
	if clip == nil {
		return nil
	}
	note, _ := json.Marshal(cardDesignVideo{posterMS})
	if err = os.WriteFile(filepath.Join(to, "video.mp4"), clip, 0600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(to, "video.json"), note, 0600)
}

// studioMaker is the name the person wrote on their own card, or nothing: a login name that was
// never written on a card is not given away.
func studioMaker() string {
	raw, err := readProfileFile(profileConfigPath(), maxProfileBytes)
	if err != nil {
		return ""
	}
	var profile struct {
		Text struct {
			Name string `json:"name"`
		} `json:"text"`
	}
	if json.Unmarshal(raw, &profile) != nil {
		return ""
	}
	return cardfileCap(profile.Text.Name, 24)
}

type cardDesign struct {
	project  studioProject
	files    map[string]*zip.File
	music    []byte
	video    []byte
	posterMS int
}

// cardfileDesign reads the design inside an opened card with the strict reader of a .ryokuproject.
// nil and no error means the card carries none.
func cardfileDesign(zipb []byte, m *cardManifest) (*cardDesign, error) {
	zr, err := zip.NewReader(bytes.NewReader(zipb), int64(len(zipb)))
	if err != nil {
		return nil, err
	}
	var d cardDesign
	var archive bytes.Buffer
	out := zip.NewWriter(&archive)
	for _, f := range zr.File {
		name, ok := strings.CutPrefix(f.Name, cardDesignDir+"/")
		if !ok || f.Mode().IsDir() {
			continue
		}
		limit := int64(studioArchiveLimit)
		if name == "video.mp4" {
			limit = maxVideoBytes
		} else if name == "video.json" {
			limit = 1024
		}
		body := cardfileZipFile(zipb, f.Name, limit)
		if body == nil || archive.Len()+len(body) > studioArchiveLimit+1<<20 {
			return nil, errors.New("the design inside is too large")
		}
		switch name {
		case "video.mp4":
			d.video = body
			continue
		case "video.json":
			var note cardDesignVideo
			if json.Unmarshal(body, &note) != nil || note.PosterMS < 0 || note.PosterMS > 60000 {
				return nil, errors.New("the design's video cannot be read")
			}
			d.posterMS = note.PosterMS
			continue
		}
		w, e := out.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if e == nil {
			_, e = w.Write(body)
		}
		if e != nil {
			return nil, e
		}
	}
	if err = out.Close(); err != nil {
		return nil, err
	}
	if archive.Len() <= 22 { // an empty archive: only its end record
		return nil, nil
	}
	if d.project, d.files, err = studioReadArchive(archive.Bytes()); err != nil {
		return nil, err
	}
	if m != nil && m.Music != "" && d.video == nil {
		d.music = cardfileZipFile(zipb, m.Music, maxMusicBytes)
	}
	return &d, nil
}

// cardfileKeepDesign rebuilds the design in the card's own folder. Nothing in it is used as it came:
// pictures, song and video are decoded in the media sandbox and written anew.
func cardfileKeepDesign(card string, d *cardDesign) error {
	tmp, err := os.MkdirTemp(card, ".design-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err = os.Mkdir(filepath.Join(tmp, "assets"), 0700); err != nil {
		return err
	}
	if err = studioRebuild(tmp, d.project, d.files); err != nil {
		return err
	}
	if d.video != nil {
		if err = videoShape(d.video); err != nil {
			return err
		}
		clip, info, e := videoConvert("encode", bytes.NewReader(d.video))
		if e != nil {
			return e
		}
		if _, e = storeStudioVideo(filepath.Join(tmp, "video"), info, clip, min(d.posterMS, info.DurationMS-1)); e != nil {
			return e
		}
	} else if d.music != nil {
		song, preview := filepath.Join(tmp, "song"), filepath.Join(tmp, "song.wav")
		if err = os.WriteFile(song, d.music, 0600); err != nil {
			return err
		}
		info, e := inspectSong(song, preview)
		if e == nil {
			_, e = saveSong(preview, filepath.Join(tmp, "music.opus"), []string{"0", fmt.Sprint(min(info.DurationMS, 60000))})
		}
		if e != nil {
			return e
		}
		if err = os.Remove(song); err != nil {
			return err
		}
	}
	return os.Rename(tmp, filepath.Join(card, cardDesignDir))
}

// cardfileProgram reports whether the card holds code of its maker's. A card Studio drew holds
// exactly one code file, and it is one of the faces Studio writes.
func cardfileProgram(zipb []byte, m *cardManifest) bool {
	zr, err := zip.NewReader(bytes.NewReader(zipb), int64(len(zipb)))
	if err != nil || m == nil {
		return true
	}
	for _, f := range zr.File {
		base := strings.ToLower(path.Base(f.Name))
		switch path.Ext(base) {
		case ".qml", ".js", ".mjs", ".qsb":
			if f.Name != m.Entry {
				return true
			}
		default:
			if base == "qmldir" {
				return true
			}
		}
	}
	face := string(cardfileZipFile(zipb, m.Entry, 64<<10))
	return face != studioCardQML && face != studioCardBareQML
}

// cardfileDesignRows says what the file is, in the words the person needs: a program or not, and
// whether the design comes with it.
func cardfileDesignRows(r *cardfileReport, zipb []byte) {
	if r.Program = cardfileProgram(zipb, r.Manifest); r.Program {
		r.add("program", "Holds a program", "warn", "The maker wrote code for this card. It runs only inside a locked box.")
	} else {
		r.add("program", "No program", "pass", "Pictures, words and motion. The maker wrote no code for this card.")
	}
	d, err := cardfileDesign(zipb, r.Manifest)
	switch {
	case err != nil:
		r.add("design", "Design", "warn", "The design inside cannot be read, so the card can be looked at but not used.")
	case d != nil:
		r.Design = true
		r.By, r.From = cardfileCap(d.project.By, 24), cardfileCap(d.project.From, 24)
		r.add("design", "Design", "pass", "The design comes with the card. You can use it on your own card and change your copy.")
	}
}

// studioImportCard starts a design of the person's own from a card they accepted. The maker's name
// stays on it.
func studioImportCard(id string) (map[string]string, error) {
	if !cardfileCardIDPattern.MatchString(id) {
		return nil, errors.New("not a card id")
	}
	cards, err := cardfileCardsDir()
	if err != nil {
		return nil, err
	}
	if _, _, ok := cardfileStoredMeta(cards, id); !ok {
		return nil, errors.New("this card is no longer in your binder")
	}
	src := filepath.Join(cards, id, cardDesignDir)
	raw, err := readBoundedFile(filepath.Join(src, "project.json"), studioProjectLimit)
	if err != nil {
		return nil, errors.New("this card came without its design. Ask the maker to send the design again from an updated Card Studio")
	}
	p, err := studioDecode(raw, src)
	if err != nil {
		return nil, err
	}
	p.From = ""
	made, dir, err := studioInstall(func(tmp string) error {
		if err := studioCopyFiles(src, tmp, nil); err != nil {
			return err
		}
		return studioWrite(tmp, p)
	})
	if err != nil {
		return nil, err
	}
	return map[string]string{"id": made, "dir": dir}, nil
}

// studioCardCover makes the video's thumbnail the card's background for a receiver that plays the
// baked planes: cut to the card's shape, since a plane is stretched to fill it.
func studioCardCover(poster, to string) error {
	raw, err := readPictureFile(poster)
	if err != nil {
		return err
	}
	img, err := decodePicture(raw)
	if err != nil {
		return err
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w*88 > h*63 {
		w = h * 63 / 88
	} else {
		h = w * 88 / 63
	}
	cut := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(cut, cut.Bounds(), img, b.Min.Add(image.Pt((b.Dx()-w)/2, (b.Dy()-h)/2)), draw.Src)
	if err = os.MkdirAll(to, 0700); err != nil {
		return err
	}
	return studioWritePNG(filepath.Join(to, "background.png"), cut, png.DefaultCompression)
}
