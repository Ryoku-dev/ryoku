package main

// The host side of the locked box: open a stored card, unpack it into a private folder, run the
// box, and treat whatever comes out as hostile before the shell sees any of it.
import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

const cardboxFileMax = 8 << 20

var (
	cardboxOutName = regexp.MustCompile(`^(poster|frame-[0-9]{3})\.png$`)
	pngMagic       = []byte("\x89PNG\r\n\x1a\n")
	// Replaced in tests; accept calls it after storing a card.
	cardboxRenderCard = cardboxRenderStored
)

type cardboxTools struct{ bwrap, weston, qtDir, host string }

// cardboxFind refuses to go on without every part of the box: a received card is never drawn unboxed.
func cardboxFind() (t cardboxTools, err error) {
	if t.bwrap, err = exec.LookPath("bwrap"); err != nil {
		return t, errors.New("the locked box needs bubblewrap (bwrap); a received card is never drawn without it")
	}
	if t.weston, err = exec.LookPath("weston"); err != nil {
		return t, errors.New("the locked box needs weston; a received card is never drawn without it")
	}
	if t.weston, err = filepath.EvalSymlinks(t.weston); err != nil {
		return t, err
	}
	for _, d := range []string{"/usr/lib/qt6", "/usr/lib64/qt6"} {
		if st, e := os.Stat(d + "/bin/qml"); e == nil && st.Mode().IsRegular() {
			t.qtDir = d
			break
		}
	}
	if t.qtDir == "" {
		return t, errors.New("the locked box needs the Qt qml tool in /usr/lib/qt6/bin")
	}
	if !strings.HasPrefix(t.weston, "/usr/") {
		return t, errors.New("the locked box needs weston under /usr")
	}
	var tried []string
	if shell := os.Getenv("RYOKU_SHELL_DIR"); shell != "" {
		tried = append(tried, filepath.Join(shell, "..", "hub", "quickshell", "cardbox"))
	}
	tried = append(tried, filepath.Join(filepath.Dir(profileDir()), "quickshell", "hub", "cardbox"))
	for _, d := range tried {
		if studioRegular(filepath.Join(d, "Host.qml")) {
			t.host, err = filepath.EvalSymlinks(d)
			return t, err
		}
	}
	return t, fmt.Errorf("the box's host QML is not at %s; run ryoku update", strings.Join(tried, " or "))
}

const cardboxLockName = ".lock"

// cardboxRoot holds the private run folders. Each run holds a lock on its folder for as long as it
// lives, so a folder whose lock is free belongs to a run that was killed: it is swept here, at
// the start of the next render or play. A folder without a lock file is swept when a minute old.
func cardboxRoot() (string, error) {
	root := filepath.Join(cacheHome(), "ryoku", "cardbox")
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", err
	}
	old, _ := filepath.Glob(filepath.Join(root, "box-*"))
	for _, d := range old {
		f, err := os.Open(filepath.Join(d, cardboxLockName))
		if err != nil {
			if st, e := os.Lstat(d); e == nil && time.Since(st.ModTime()) > time.Minute {
				_ = os.RemoveAll(d)
			}
			continue
		}
		if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
			_ = os.RemoveAll(d)
		}
		f.Close()
	}
	return root, nil
}

type cardboxOpened struct {
	id    string
	dir   string
	zip   []byte
	entry cardManifest
}

// cardboxOpen opens a stored card and runs every check again, as accept did.
func cardboxOpen(id string) (cardboxOpened, error) {
	var o cardboxOpened
	if !cardfileCardIDPattern.MatchString(id) {
		return o, errors.New("not a card id")
	}
	cards, err := cardfileCardsDir()
	if err != nil {
		return o, err
	}
	o.id, o.dir = id, filepath.Join(cards, id)
	qr, err := readBoundedFile(filepath.Join(o.dir, "card.qr"), 1024)
	if err != nil {
		return o, errors.New("this card is not in your binder")
	}
	r, _ := cardfileLoad(filepath.Join(o.dir, "card.ryocard"), string(qr))
	if !r.OK || r.Manifest == nil || cardfileStoreID(r.Manifest.CardID, r.Manifest.Name) != id {
		return o, errors.New("this card no longer passes its checks")
	}
	o.zip, o.entry = r.zip, *r.Manifest
	return o, nil
}

type cardboxHostArg struct {
	Mode   string            `json:"mode"`
	Entry  string            `json:"entry"`
	Width  int               `json:"width"`
	Height int               `json:"height"`
	Loop   float64           `json:"loop"`
	Frames int               `json:"frames"`
	Settle int               `json:"settle"`
	Colors map[string]string `json:"colors"`
	Card   struct {
		Name    string `json:"name"`
		Tagline string `json:"tagline"`
		Epithet string `json:"epithet"`
		Width   int    `json:"width"`
		Height  int    `json:"height"`
	} `json:"card"`
	Planes map[string]string `json:"planes"`
}

// cardboxStage unpacks the card into a fresh private folder and returns the job for the box.
func cardboxStage(o cardboxOpened, mode string, t cardboxTools, seconds int) (job cardboxJob, cleanup func(), err error) {
	root, err := cardboxRoot()
	if err != nil {
		return job, nil, err
	}
	work, err := os.MkdirTemp(root, "box-")
	if err != nil {
		return job, nil, err
	}
	lock, err := os.OpenFile(filepath.Join(work, cardboxLockName), os.O_RDWR|os.O_CREATE, 0600)
	if err == nil {
		err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	}
	cleanup = func() { _ = os.RemoveAll(work); lock.Close() }
	fail := func(e error) (cardboxJob, func(), error) { cleanup(); return job, nil, e }
	if err != nil {
		return fail(err)
	}
	for _, d := range []string{"out", "sock"} {
		if err = os.Mkdir(filepath.Join(work, d), 0700); err != nil {
			return fail(err)
		}
	}
	if err = cardfileExtract(o.zip, filepath.Join(work, "card")); err != nil {
		return fail(err)
	}
	a := cardboxHostArg{Mode: mode, Entry: o.entry.Entry, Frames: cardboxFrames, Settle: 800}
	a.Card.Name, a.Card.Width, a.Card.Height = o.entry.Name, 630, 880
	cardboxFaceData(&a, o.zip, filepath.Join(work, "card"))
	job = cardboxJob{Mode: mode, Bwrap: t.bwrap, Weston: t.weston, QtDir: t.qtDir, Card: filepath.Join(work, "card"), Host: t.host,
		Out: filepath.Join(work, "out"), Sock: filepath.Join(work, "sock"), Seconds: seconds, Width: cardboxWidth, Height: cardboxHeight}
	if mode == "play" {
		job.Width, job.Height = 472, 660
		conf := "[output]\nname=" + cardboxWestonTitle + "\n"
		if err = os.WriteFile(filepath.Join(work, "sock", cardboxWestonConf), []byte(conf), 0600); err != nil {
			return fail(err)
		}
	}
	a.Width, a.Height = job.Width, job.Height
	raw, err := json.Marshal(a)
	if err != nil {
		return fail(err)
	}
	job.Arg = string(raw)
	return job, cleanup, nil
}

// cardboxCollect reads what the box left in its out folder. The card can write there, so every
// name, type, size and count is checked, and nothing is followed that is not a plain file.
func cardboxCollect(dir string, frames int) (poster []byte, shots [][]byte, err error) {
	d, err := os.Open(dir)
	if err != nil {
		return nil, nil, err
	}
	defer d.Close()
	entries, err := d.ReadDir(frames + 2)
	if err != nil && err != io.EOF {
		return nil, nil, err
	}
	if len(entries) > frames+1 {
		return nil, nil, errors.New("the box left more pictures than a render makes")
	}
	byName := map[string][]byte{}
	var total int64
	for _, e := range entries {
		name := e.Name()
		if !cardboxOutName.MatchString(name) {
			return nil, nil, fmt.Errorf("the box left an unexpected file %q", cardfileCap(name, 40))
		}
		p := filepath.Join(dir, name)
		st, e := os.Lstat(p)
		if e != nil || !st.Mode().IsRegular() {
			return nil, nil, fmt.Errorf("%s is not a plain file", name)
		}
		if st.Size() > cardboxFileMax {
			return nil, nil, fmt.Errorf("%s is larger than %d MiB", name, cardboxFileMax>>20)
		}
		if total += st.Size(); total > mediaOutputLimit {
			return nil, nil, errors.New("the box's pictures are larger than the output limit")
		}
		raw, e := readBoundedFile(p, cardboxFileMax)
		if e != nil {
			return nil, nil, fmt.Errorf("%s cannot be read", name)
		}
		if !bytes.HasPrefix(raw, pngMagic) {
			return nil, nil, fmt.Errorf("%s is not a PNG picture", name)
		}
		byName[name] = raw
	}
	if poster = byName["poster.png"]; poster == nil {
		return nil, nil, errors.New("the box made no poster")
	}
	for i := 0; i < frames; i++ {
		raw := byName[fmt.Sprintf("frame-%03d.png", i)]
		if raw == nil {
			return nil, nil, fmt.Errorf("the box made %d of %d frames", len(byName)-1, frames)
		}
		shots = append(shots, raw)
	}
	return poster, shots, nil
}

// cardboxReencode passes the box's pictures through the media worker, one by one, and builds the
// tile loop from the worker's own PNGs. The shell decodes only what comes out of here.
func cardboxReencode(ctx context.Context, scratch string, poster []byte, shots [][]byte, w, h int) (posterOut, loop []byte, err error) {
	one := func(raw []byte) ([]byte, error) {
		m, e := inspectMedia(ctx, raw, false)
		if e != nil {
			return nil, e
		}
		if m.Extension != "png" || m.Width != w || m.Height != h {
			return nil, errors.New("the box drew a picture of the wrong size")
		}
		return m.Data, nil
	}
	if posterOut, err = one(poster); err != nil {
		return nil, nil, err
	}
	var files []string
	var delays []int
	for i, raw := range shots {
		clean, e := one(raw)
		if e != nil {
			return nil, nil, e
		}
		p := filepath.Join(scratch, fmt.Sprintf("%03d.png", i))
		if e = os.WriteFile(p, clean, 0600); e != nil {
			return nil, nil, e
		}
		files, delays = append(files, p), append(delays, 1000*cardboxLoopSeconds/len(shots))
	}
	loop, err = studioAnimatedWebP(ctx, files, delays, filepath.Join(scratch, "loop.webp"), maxMovingBytes, true)
	return posterOut, loop, err
}

// cardboxRenderStored draws a stored card in the box and writes poster.png and loop.webp into its
// folder. The result, good or not, is recorded in render.json so the binder can show a flag.
func cardboxRenderStored(id string) (err error) {
	var o cardboxOpened
	defer func() {
		if o.dir == "" {
			return
		}
		note := map[string]any{"ok": err == nil, "at": time.Now().UTC().Format(time.RFC3339)}
		if err != nil {
			note["error"] = err.Error()
		}
		raw, _ := json.Marshal(note)
		_ = atomicWrite(filepath.Join(o.dir, "render.json"), raw, 0600)
	}()
	if o, err = cardboxOpen(id); err != nil {
		return err
	}
	t, err := cardboxFind()
	if err != nil {
		return err
	}
	job, cleanup, err := cardboxStage(o, "render", t, cardboxRenderSeconds)
	if err != nil {
		return err
	}
	defer cleanup()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, time.Duration(cardboxRenderSeconds+15)*time.Second)
	defer cancel()
	if err = cardboxRun(ctx, job); err != nil {
		return err
	}
	poster, shots, err := cardboxCollect(job.Out, cardboxFrames)
	if err != nil {
		return err
	}
	scratch := filepath.Join(filepath.Dir(job.Out), "loop")
	if err = os.Mkdir(scratch, 0700); err != nil {
		return err
	}
	posterOut, loop, err := cardboxReencode(ctx, scratch, poster, shots, job.Width, job.Height)
	if err != nil {
		return err
	}
	if err = atomicWrite(filepath.Join(o.dir, "poster.png"), posterOut, 0600); err != nil {
		return err
	}
	return atomicWrite(filepath.Join(o.dir, "loop.webp"), loop, 0600)
}

// cardboxSong decodes the card's declared track in the media sandbox into a private WAV file.
func cardboxSong(raw []byte, path string) error {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err = f.Seek(musicHeaderSize, io.SeekStart); err != nil {
		return err
	}
	if err = musicConvert(musicInspect, bytes.NewReader(raw), f, maxSongMS*musicBytesPerMS); err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		return err
	}
	size := int(st.Size()) - musicHeaderSize
	if size < musicBytesPerMS*100 || size%4 != 0 {
		return errors.New("the card's track is too short to play")
	}
	_, err = f.WriteAt(musicHeader(size), 0)
	return err
}

// cardboxPlayTrack loops a decoded track until ctx ends. A player that fails at once stops the loop.
func cardboxPlayTrack(ctx context.Context, wav string) {
	for _, tool := range []string{"pw-play", "paplay"} {
		path, err := exec.LookPath(tool)
		if err != nil {
			continue
		}
		for ctx.Err() == nil {
			started := time.Now()
			_ = exec.CommandContext(ctx, path, wav).Run()
			if time.Since(started) < time.Second {
				return
			}
		}
		return
	}
}

// cardboxOuter is the user's Wayland socket, an absolute path.
func cardboxOuter() (string, error) {
	d := os.Getenv("WAYLAND_DISPLAY")
	if d == "" {
		return "", errors.New("playing a card needs a running Ryoku desktop; log in, then try again")
	}
	if !filepath.IsAbs(d) {
		d = filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), d)
	}
	if st, err := os.Stat(d); err != nil || st.Mode()&os.ModeSocket == 0 {
		return "", errors.New("the desktop's Wayland socket is not there")
	}
	return d, nil
}

// cardboxPlay opens a card in its own window on the user's desktop. One card plays at a time.
func cardboxPlay(id string) error {
	t, err := cardboxFind()
	if err != nil {
		return err
	}
	outer, err := cardboxOuter()
	if err != nil {
		return err
	}
	root, err := cardboxRoot()
	if err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(root, "play.lock"), os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return errors.New("another card is playing; close its window first")
	}
	o, err := cardboxOpen(id)
	if err != nil {
		return err
	}
	job, cleanup, err := cardboxStage(o, "play", t, cardboxPlaySeconds)
	if err != nil {
		return err
	}
	defer cleanup()
	job.Outer = outer
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, time.Duration(cardboxPlaySeconds+30)*time.Second)
	defer cancel()
	if o.entry.Music != "" {
		song := filepath.Join(filepath.Dir(job.Out), "song.wav")
		track := cardfileZipFile(o.zip, o.entry.Music, maxSongBytes)
		if track == nil {
			fmt.Fprintln(os.Stderr, "ryoku-hub: the card's track could not be read; it plays without sound")
		} else if err = cardboxSong(track, song); err != nil {
			fmt.Fprintln(os.Stderr, "ryoku-hub: the card's track could not be decoded; it plays without sound:", err)
		} else {
			go cardboxPlayTrack(ctx, song)
		}
	}
	return cardboxRun(ctx, job)
}

func cardfileBoxCommand(verb, id string, out io.Writer) error {
	if verb == "play" {
		if err := cardboxPlay(id); err != nil {
			return err
		}
		return cardfilePrint(out, map[string]any{"ok": true})
	}
	if err := cardboxRenderCard(id); err != nil {
		return err
	}
	dir, _ := cardfileCardsDir()
	return cardfilePrint(out, map[string]any{"ok": true, "poster": filepath.Join(dir, id, "poster.png"), "loop": filepath.Join(dir, id, "loop.webp")})
}
