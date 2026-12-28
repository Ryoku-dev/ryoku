package main

import (
	"bytes"
	"crypto/md5"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/png"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
)

func studioTestHome(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
}

func studioTestCreate(t *testing.T, name string) (string, string) {
	t.Helper()
	id, dir, err := studioCreate(name, "", false)
	if err != nil {
		t.Fatal(err)
	}
	return id, dir
}

func studioTestSave(id string, p studioProject) error {
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = studioCommand([]string{"save", id}, bytes.NewReader(raw))
	return err
}

func studioTestLayer(id string) studioLayer {
	return studioLayer{ID: id, Name: "Skull", Plane: "art1", Kind: "icon", Src: "game/skull", Font: "display", X: 0.5, Y: 0.5, W: 0.4, H: 0.4, Opacity: 1, Color: "#ffffff", Outline: studioOutline{Color: "#000000"}, Visible: true, Motion: []studioMotion{}}
}

func TestStudioSaveLoadRoundTrip(t *testing.T) {
	studioTestHome(t)
	id, _ := studioTestCreate(t, "Round trip")
	p, _, err := studioLoad(id)
	if err != nil {
		t.Fatal(err)
	}
	p.Loop = 29.0 / 12
	p.Card.Effects = []designEffect{{ID: "embers", Strength: 0.6, Speed: 1, Color: "#FF7A1A"}}
	p.Card.Words = designWords{Tagline: "Forged in fire", Epithet: "Smith"}
	spin := studioTestLayer("l3f9a")
	spin.Motion = []studioMotion{{Preset: "spin", Amount: 1, Speed: 2, Phase: 0.25}}
	words := studioLayer{ID: "l0001", Plane: "emblem", Kind: "text", Text: "力", Font: "mono", X: 0.5, Y: 0.5, W: 1, H: 1, Opacity: 0.8, Color: "#FFAA00", Outline: studioOutline{Width: 0.05, Color: "#000000"}, Visible: true, Group: "g12ab", Motion: []studioMotion{}}
	p.Layers = []studioLayer{spin, words}
	if err = studioTestSave(id, p); err != nil {
		t.Fatal(err)
	}
	got, _, err := studioLoad(id)
	if err != nil {
		t.Fatal(err)
	}
	p.Card.Effects[0].Color = "#ff7a1a"
	p.Layers[1].Color = "#ffaa00"
	if !reflect.DeepEqual(got, p) {
		t.Fatalf("round trip changed the project:\n%+v\n%+v", got, p)
	}
	p.Layers[0].SkewX = 90
	p.Layers[0].Motion[0].Speed = 9
	if err = studioTestSave(id, p); err != nil {
		t.Fatal(err)
	}
	got, _, _ = studioLoad(id)
	if got.Layers[0].SkewX != 60 || got.Layers[0].Motion[0].Speed != 4 {
		t.Fatal("ranges were not held", got.Layers[0])
	}
}

func TestStudioSaveBase(t *testing.T) {
	studioTestHome(t)
	id, dir := studioTestCreate(t, "Original")
	path := filepath.Join(dir, "project.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	base := fmt.Sprintf("%x", md5.Sum(raw))
	args := []string{"save", id, "--base", base}
	candidate := bytes.Replace(raw, []byte("Original"), []byte("Local"), 1)
	got, err := studioCommand(args, bytes.NewReader(candidate))
	if err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(saved, candidate) || !reflect.DeepEqual(got, map[string]any{"ok": true, "md5": fmt.Sprintf("%x", md5.Sum(saved))}) {
		t.Fatalf("save: %v, disk %s, %v", got, saved, err)
	}

	in, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	args[3] = fmt.Sprintf("%x", md5.Sum(saved))
	studioSay(t, "set", id, "name=Outside")
	disk, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stdin
	os.Stdin = in
	defer func() { os.Stdin = previous }()
	out := captureStdout(t, func() { err = runStudio(args) })
	if err == nil || out != fmt.Sprintf(`{"error":"conflict","md5":"%x"}`+"\n", md5.Sum(disk)) {
		t.Fatalf("stale save: %q, %v", out, err)
	}
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(after, disk) {
		t.Fatalf("stale save replaced the outside edit: %s, %v", after, err)
	}
}

func TestStudioSaveBaseAndSetWaitForProjectLock(t *testing.T) {
	studioTestHome(t)
	id, dir := studioTestCreate(t, "Original")
	raw, err := os.ReadFile(filepath.Join(dir, "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	lock, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}

	plain := make(chan error, 1)
	save := make(chan error, 1)
	set := make(chan error, 1)
	go func() {
		_, err := studioCommand([]string{"save", id}, strings.NewReader("{}"))
		plain <- err
	}()
	go func() {
		_, err := studioCommand([]string{"save", id, "--base", fmt.Sprintf("%x", md5.Sum(raw))}, bytes.NewReader(raw))
		save <- err
	}()
	go func() {
		_, err := studioCommand([]string{"set", id, "name=Outside"}, nil)
		set <- err
	}()
	select {
	case err := <-plain:
		t.Fatalf("plain save bypassed the lock: %v", err)
	case err := <-save:
		t.Fatalf("save bypassed the lock: %v", err)
	case err := <-set:
		t.Fatalf("set bypassed the lock: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	if err := <-plain; err == nil {
		t.Fatal("invalid plain save succeeded")
	}
	if err := <-set; err != nil {
		t.Fatal(err)
	}
	if err := <-save; err != nil && err.Error() != "conflict" {
		t.Fatal(err)
	}
	if p, _, err := studioLoad(id); err != nil || p.Name != "Outside" {
		t.Fatalf("lost the concurrent set: %q, %v", p.Name, err)
	}
}

func TestStudioSaveCopyKeepsDraftAndAssets(t *testing.T) {
	studioTestHome(t)
	id, dir := studioTestCreate(t, "Disk")
	const asset = "1234567890abcdef.png"
	if err := os.WriteFile(filepath.Join(dir, "assets", asset), []byte("picture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "music.opus"), []byte("clip"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "thumb.png"), []byte("thumb"), 0600); err != nil {
		t.Fatal(err)
	}
	draft := studioNewProject("Unsaved")
	draft.Card.Words.Tagline = "draft"
	layer := studioTestLayer("image")
	layer.Kind, layer.Src = "image", asset
	draft.Layers = []studioLayer{layer}
	raw, _ := json.Marshal(draft)
	args := []string{"save", id, "--copy", "--name", "Recovered"}
	if _, err := studioCommand(args, strings.NewReader(`{"unknown":true}`)); err == nil {
		t.Fatal("accepted an invalid draft")
	}
	out, err := studioCommand(args, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	copy := out.(studioRecovery)
	if copy.ID == id || copy.Dir != filepath.Join(studioRoot(), copy.ID) {
		t.Fatal(copy)
	}
	if content, err := os.ReadFile(filepath.Join(copy.Dir, "thumb.png")); err != nil || string(content) != "thumb" || len(copy.Dropped) != 0 {
		t.Fatalf("thumb = %q, %v, dropped %v", content, err, copy.Dropped)
	}
	got, _, err := studioLoad(copy.ID)
	if err != nil || got.Name != "Recovered" || got.Card.Words.Tagline != "draft" {
		t.Fatalf("draft = %+v, %v", got, err)
	}
	saved, err := os.ReadFile(filepath.Join(copy.Dir, "project.json"))
	if err != nil || fmt.Sprintf("%x", md5.Sum(saved)) != copy.MD5 {
		t.Fatalf("digest = %q, %v", copy.MD5, err)
	}
	if content, err := os.ReadFile(filepath.Join(copy.Dir, "assets", asset)); err != nil || string(content) != "picture" {
		t.Fatalf("asset = %q, %v", content, err)
	}
	// a recovered draft keeps its music clip, as a duplicate does
	if content, err := os.ReadFile(filepath.Join(copy.Dir, "music.opus")); err != nil || string(content) != "clip" {
		t.Fatalf("music = %q, %v", content, err)
	}
	if original, _, err := studioLoad(id); err != nil || original.Name != "Disk" || len(original.Layers) != 0 {
		t.Fatal("copy changed the original")
	}
	if projects, err := studioList(); err != nil || len(projects) != 2 {
		t.Fatal("failed draft left a project behind")
	}
}

// one lost picture takes its own layer with it, not the design: words and other pictures stay
func TestStudioRescueLeavesOutWhatIsMissing(t *testing.T) {
	studioTestHome(t)
	id, dir := studioTestCreate(t, "Hills")
	p, _, err := studioLoad(id)
	if err != nil {
		t.Fatal(err)
	}
	p.Assets = map[string]studioAsset{}
	for i, name := range []string{"0123456789abcdef.png", "fedcba9876543210.png"} {
		if err := os.WriteFile(filepath.Join(dir, "assets", name), []byte("mine"), 0o600); err != nil {
			t.Fatal(err)
		}
		p.Assets[name] = studioAsset{Width: 4, Height: 4, Frames: 1, Durations: []int{0}}
		layer := studioTestLayer(fmt.Sprintf("picture%d", i))
		layer.Kind, layer.Src = "image", name
		p.Layers = append(p.Layers, layer)
	}
	words := studioTestLayer("words")
	words.Kind, words.Src, words.Text, words.Font = "text", "", "Mine", "display"
	p.Layers = append(p.Layers, words)
	if err := studioWrite(dir, p); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "assets", "0123456789abcdef.png")); err != nil {
		t.Fatal(err)
	}
	// the windows read these words to offer the copy
	if _, _, err := studioLoad(id); err == nil || !strings.Contains(err.Error(), `unknown picture "`) {
		t.Fatalf("load: %v", err)
	}
	out, err := studioCommand([]string{"rescue", id, "Hills 2"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := studioLoad(out.(studioRecovery).ID)
	if err != nil || got.Name != "Hills 2" || len(got.Layers) != 2 || got.Layers[0].ID != "picture1" || got.Layers[1].Text != "Mine" {
		t.Fatalf("copy: %+v %v", got, err)
	}
	if list, _ := studioList(); len(list) != 2 {
		t.Fatal("the old design is gone")
	}
}

func TestStudioSaveRejectsInvalidProjects(t *testing.T) {
	studioTestHome(t)
	id, dir := studioTestCreate(t, "Strict")
	before, err := os.ReadFile(filepath.Join(dir, "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(p *studioProject){
		"bad colour":     func(p *studioProject) { p.Card.Palette.Accent = "#ff7a1" },
		"long loop":      func(p *studioProject) { p.Loop = 7 },
		"unknown effect": func(p *studioProject) { p.Card.Effects = []designEffect{{ID: "sparkle", Color: "#ffffff"}} },
		"too many layers": func(p *studioProject) {
			for i := range studioLayerLimit + 1 {
				p.Layers = append(p.Layers, studioTestLayer(fmt.Sprintf("l%d", i)))
			}
		},
		"duplicate layer id": func(p *studioProject) { p.Layers = []studioLayer{studioTestLayer("l1"), studioTestLayer("l1")} },
		"unknown preset": func(p *studioProject) {
			l := studioTestLayer("l1")
			l.Motion = []studioMotion{{Preset: "teleport", Amount: 1, Speed: 1}}
			p.Layers = []studioLayer{l}
		},
		"library id": func(p *studioProject) {
			l := studioTestLayer("l1")
			l.Src = "../skull"
			p.Layers = []studioLayer{l}
		},
		"image not in assets": func(p *studioProject) {
			l := studioTestLayer("l1")
			l.Kind, l.Src = "image", "0123456789abcdef.png"
			p.Layers = []studioLayer{l}
		},
		"asset not in assets": func(p *studioProject) {
			p.Assets = map[string]studioAsset{"0123456789abcdef.webp": {Width: 4, Height: 4, Frames: 2, Durations: []int{100, 100}}}
		},
	}
	for name, mutate := range cases {
		p := studioNewProject("Strict")
		mutate(&p)
		if err := studioTestSave(id, p); err == nil {
			t.Errorf("%s: saved", name)
		}
	}
	if _, err := studioCommand([]string{"save", id}, strings.NewReader(`{"version":1,"name":"x","loop":2,"extra":true}`)); err == nil {
		t.Error("unknown field saved")
	}
	after, _ := os.ReadFile(filepath.Join(dir, "project.json"))
	if !bytes.Equal(before, after) {
		t.Fatal("a refused save changed project.json")
	}
}

func TestStudioListNewestFirst(t *testing.T) {
	studioTestHome(t)
	older, olderDir := studioTestCreate(t, "Older")
	newer, newerDir := studioTestCreate(t, "Newer")
	now := time.Now()
	if err := os.Chtimes(filepath.Join(olderDir, "project.json"), now.Add(-time.Hour), now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(newerDir, "project.json"), now, now); err != nil {
		t.Fatal(err)
	}
	list, err := studioList()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != newer || list[1].ID != older || list[0].Name != "Newer" || list[0].Thumb != "" {
		t.Fatalf("list order: %+v", list)
	}
	if err = studioDelete(older); err != nil {
		t.Fatal(err)
	}
	if list, _ = studioList(); len(list) != 1 {
		t.Fatal("deleted project still listed")
	}
}

// a deleted design waits in the Trash with its pictures, and one restored there is a design again
func TestStudioDeleteGoesToTrash(t *testing.T) {
	studioTestHome(t)
	trash := filepath.Join(dataHome(), "Trash")
	var dirs []string
	for range 2 {
		id, dir := studioTestCreate(t, "Red moon / sea")
		if err := os.WriteFile(filepath.Join(dir, "assets", "0123456789abcdef.png"), []byte("mine"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := studioDelete(id); err != nil {
			t.Fatal(err)
		}
		dirs = append(dirs, dir)
	}
	if list, _ := studioList(); len(list) != 0 {
		t.Fatalf("still listed: %+v", list)
	}
	for i, name := range []string{"Red moon _ sea", "Red moon _ sea 2"} {
		info, err := os.ReadFile(filepath.Join(trash, "info", name+".trashinfo"))
		if err != nil {
			t.Fatal(err)
		}
		path := strings.TrimPrefix(strings.Split(string(info), "\n")[1], "Path=")
		if path, err = url.PathUnescape(path); err != nil || path != dirs[i] {
			t.Fatalf("%s goes back to %q, want %q", name, path, dirs[i])
		}
		if raw, err := os.ReadFile(filepath.Join(trash, "files", name, "assets", "0123456789abcdef.png")); err != nil || string(raw) != "mine" {
			t.Fatalf("picture: %q %v", raw, err)
		}
		if err := os.Rename(filepath.Join(trash, "files", name), path); err != nil {
			t.Fatal(err)
		}
	}
	if list, _ := studioList(); len(list) != 2 {
		t.Fatalf("restored designs: %+v", list)
	}
}

// a designs folder that is a shortcut to another disk: rename cannot reach the Trash from there
func TestStudioDeleteGoesToTrashFromAnotherDisk(t *testing.T) {
	studioTestHome(t)
	var here, there syscall.Stat_t
	away, err := os.MkdirTemp("/var/tmp", "ryoku-studio-disk-")
	if err != nil {
		t.Skip("no second place to write to:", err)
	}
	t.Cleanup(func() { os.RemoveAll(away) })
	if err = os.MkdirAll(filepath.Join(dataHome(), "ryoku"), 0o700); err != nil {
		t.Fatal(err)
	}
	if syscall.Stat(dataHome(), &here) != nil || syscall.Stat(away, &there) != nil || here.Dev == there.Dev {
		t.Skip("/var/tmp is on the same disk as the test's home")
	}
	if err = os.Symlink(away, filepath.Join(dataHome(), "ryoku", "card-studio")); err != nil {
		t.Fatal(err)
	}
	id, dir := studioTestCreate(t, "Far")
	picture := filepath.Join("assets", "0123456789abcdef.png")
	if err = os.WriteFile(filepath.Join(dir, picture), []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err = studioDelete(id); err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(filepath.Join(dataHome(), "Trash", "files", "Far", picture)); err != nil || string(raw) != "mine" {
		t.Fatalf("picture in the Trash: %q %v", raw, err)
	}
	if _, err = os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatal("the design is still in its place", err)
	}
	// a copy that cannot be finished leaves the design whole and nothing half in the Trash
	id, dir = studioTestCreate(t, "Stuck")
	locked := filepath.Join(dir, picture)
	if err = os.WriteFile(locked, []byte("mine"), 0); err != nil {
		t.Fatal(err)
	}
	if err = studioDelete(id); err == nil {
		t.Fatal("a picture nobody can read was deleted")
	}
	if _, err = os.Lstat(locked); err != nil {
		t.Fatal("the design lost a picture:", err)
	}
	for _, sub := range []string{"files/Stuck", "info/Stuck.trashinfo"} {
		if _, err = os.Lstat(filepath.Join(dataHome(), "Trash", sub)); !os.IsNotExist(err) {
			t.Errorf("%s was left in the Trash", sub)
		}
	}
}

func TestStudioDuplicateCopiesAssets(t *testing.T) {
	studioTestHome(t)
	id, dir := studioTestCreate(t, "Original")
	asset := "0123456789abcdef.png"
	raw, err := studioPNG(image.NewNRGBA(image.Rect(0, 0, 4, 4)), png.BestSpeed)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "assets", asset), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	p, _, _ := studioLoad(id)
	l := studioTestLayer("l1")
	l.Kind, l.Src, l.Color = "image", asset, ""
	p.Layers = []studioLayer{l}
	p.Assets = map[string]studioAsset{asset: {Width: 4, Height: 4, Frames: 1, Durations: []int{0}}}
	if err = studioTestSave(id, p); err != nil {
		t.Fatal(err)
	}
	copyID, err := studioDuplicate(id)
	if err != nil {
		t.Fatal(err)
	}
	copied, copyDir, err := studioLoad(copyID)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(copyDir, "assets", asset))
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatal("asset not copied", err)
	}
	if copied.Name != "Original copy" || len(copied.Layers) != 1 || copied.Layers[0].Src != asset {
		t.Fatalf("copy differs: %+v", copied)
	}
}

func studioTestFrame(t *testing.T, framesDir, plane string, index int, w, h int, box image.Rectangle) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, box, image.NewUniform(color.NRGBA{255, 122, 26, 255}), image.Point{}, draw.Src)
	dir := filepath.Join(framesDir, plane)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := studioWritePNG(filepath.Join(dir, fmt.Sprintf("%04d.png", index)), img, png.BestSpeed); err != nil {
		t.Fatal(err)
	}
}

// the bake that used to be refused: a moving background, three moving art planes, still text
// and a still emblem over a two-second loop
func TestStudioBakeMakesValidPack(t *testing.T) {
	if _, err := exec.LookPath("img2webp"); err != nil {
		t.Skip("img2webp is not installed")
	}
	studioTestHome(t)
	id, _ := studioTestCreate(t, "Baked")
	p, _, _ := studioLoad(id)
	p.Loop = 2
	p.Card.Effects = []designEffect{{ID: "embers", Strength: 0.6, Speed: 1, Color: "#ff7a1a"}}
	if err := studioTestSave(id, p); err != nil {
		t.Fatal(err)
	}
	framesDir, err := studioFrames(id)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 24 {
		studioTestFrame(t, framesDir, "background", i, 630, 880, image.Rect(20*i, 20*i, 20*i+120, 20*i+120))
		for k, plane := range []string{"art0", "art1", "art2"} {
			studioTestFrame(t, framesDir, plane, i, 560, 390, image.Rect(20*i, 60*k, 20*i+60, 60*k+60))
		}
	}
	studioTestFrame(t, framesDir, "art3", 0, 1120, 780, image.Rect(100, 600, 1000, 700))
	studioTestFrame(t, framesDir, "emblem", 0, 512, 512, image.Rect(100, 100, 400, 400))
	bake := `{"fps":12,"planes":{"background":{"frames":24,"width":630,"height":880},"art0":{"frames":24,"width":560,"height":390},` +
		`"art1":{"frames":24},"art2":{"frames":24},"art3":{"frames":1,"width":1120,"height":780},"emblem":{"frames":1}}}`
	if err = os.WriteFile(filepath.Join(framesDir, "bake.json"), []byte(bake), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := studioBake(id)
	if err != nil {
		t.Fatal(err)
	}
	if !result.OK || result.Error != "" || result.Planes["background"].Frames < 2 || result.Planes["art3"].Frames != 1 || result.Planes["emblem"].Frames != 1 || result.Stored <= result.Bytes {
		t.Fatalf("bake result: %+v", result)
	}
	pack, err := designReadPack(result.Pack)
	if err != nil {
		t.Fatal(err)
	}
	spec, err := designValidate(pack)
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.Card.Art) != 4 || spec.Card.Glow == "" || !strings.HasSuffix(spec.Card.Background, "background.webp") || !strings.HasSuffix(spec.Card.Art[3].Image, "art3.png") || spec.Badge.Title != "Baked" {
		t.Fatalf("pack spec: %+v", spec)
	}
	if !designAnimatedWebP(pack.files["background.webp"]) || !designAnimatedWebP(pack.files["art1.webp"]) {
		t.Fatal("moving planes are not animated WebPs")
	}
}

func TestStudioBakeTooMuchMotionNamesPlane(t *testing.T) {
	studioTestHome(t)
	id, _ := studioTestCreate(t, "Heavy")
	p, _, _ := studioLoad(id)
	p.Loop = 6
	if err := studioTestSave(id, p); err != nil {
		t.Fatal(err)
	}
	framesDir, err := studioFrames(id)
	if err != nil {
		t.Fatal(err)
	}
	planes := []string{}
	for _, name := range []string{"background", "art0", "art1", "art2", "art3", "frame", "emblem"} {
		planes = append(planes, fmt.Sprintf("%q:{\"frames\":72}", name))
	}
	if err = os.WriteFile(filepath.Join(framesDir, "bake.json"), []byte(`{"fps":12,"planes":{`+strings.Join(planes, ",")+`}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := studioBake(id)
	if err != nil {
		t.Fatal(err)
	}
	if result.OK || result.Heaviest != "background" || !strings.Contains(result.Error, "too much motion") || !strings.Contains(result.Error, "the background") || !strings.Contains(result.Error, "shorter loop") {
		t.Fatalf("over-budget bake: %+v", result)
	}
	if _, err = os.Lstat(filepath.Join(framesDir, "..", "pack")); !os.IsNotExist(err) {
		t.Fatal("a refused bake left a pack")
	}
}

func TestStudioBakeRequestSizesFollowMotion(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		planes string
		ok     bool
	}{
		{`"art1":{"frames":24,"width":560,"height":390}`, true},
		{`"art1":{"frames":1,"width":1120,"height":780}`, true},
		{`"emblem":{"frames":24,"width":256,"height":256}`, true},
		{`"art1":{"frames":24}`, true},
		{`"art1":{"frames":24,"width":1120,"height":780}`, false},
		{`"background":{"frames":1,"width":630,"height":880}`, false},
		{`"frame":{"frames":24,"width":630}`, false},
	} {
		if err := os.WriteFile(filepath.Join(dir, "bake.json"), []byte(`{"fps":12,"planes":{`+c.planes+`}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := studioReadBakeRequest(dir, 2); (err == nil) != c.ok {
			t.Fatalf("%s: err %v, want ok %v", c.planes, err, c.ok)
		}
	}
}

func TestStudioImportAnimatedGIF(t *testing.T) {
	for _, tool := range []string{"bwrap", "img2webp", "dwebp", "cwebp"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
	}
	studioTestHome(t)
	id, dir := studioTestCreate(t, "Imported")
	palette := color.Palette{color.NRGBA{}, color.NRGBA{R: 255, A: 255}, color.NRGBA{G: 255, A: 255}, color.NRGBA{B: 255, A: 255}}
	anim := &gif.GIF{Config: image.Config{ColorModel: palette, Width: 40, Height: 30}}
	for i := range 3 {
		frame := image.NewPaletted(image.Rect(0, 0, 40, 30), palette)
		for j := range frame.Pix {
			frame.Pix[j] = uint8(1 + i)
		}
		anim.Image = append(anim.Image, frame)
		anim.Delay = append(anim.Delay, []int{7, 11, 5}[i])
	}
	var raw bytes.Buffer
	if err := gif.EncodeAll(&raw, anim); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "moving.gif")
	if err := os.WriteFile(path, raw.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	before, _ := studioMD5(dir)
	var entry studioImported
	if err := json.Unmarshal([]byte(studioSay(t, "import", id, path, "--file-only")), &entry); err != nil {
		t.Fatal(err)
	}
	if after, err := studioMD5(dir); err != nil || after != before || !studioHasAsset(dir, entry.Asset) {
		t.Fatal("file-only import must leave the project alone and keep the picture", err)
	}
	if _, err := studioCommand([]string{"import", id, "face.qml", "--file-only"}, nil); err == nil {
		t.Fatal("file-only accepted QML")
	}
	// paste --add rewrites project.json, which a file-only caller saves itself.
	for _, args := range [][]string{{"import", id, "shape.svg", "--file-only"}, {"import", id, "shape.svg"}} {
		_, err := studioCommand(args, nil)
		want := "studio paste " + id + " --add < shape.svg"
		if len(args) == 4 {
			want = "studio paste " + id + " < shape.svg"
		}
		if err == nil || !strings.HasSuffix(err.Error(), want) {
			t.Fatalf("%v: %v, want %q", args, err, want)
		}
	}
	got, err := studioImport(id, path)
	if !reflect.DeepEqual(entry, got) {
		t.Fatalf("file-only lost the animation: %+v vs %+v", entry, got)
	}
	if err != nil {
		t.Fatal(err)
	}
	if got.Frames != 3 || !reflect.DeepEqual(got.Durations, []int{70, 110, 50}) || got.Width != 40 || got.Height != 30 || !strings.HasSuffix(got.Asset, ".webp") {
		t.Fatalf("import: %+v", got)
	}
	stored, err := os.ReadFile(filepath.Join(dir, "assets", got.Asset))
	if err != nil || !designAnimatedWebP(stored) {
		t.Fatal("stored asset is not an animated WebP", err)
	}
	video := filepath.Join(t.TempDir(), "clip.mp4")
	if err = os.WriteFile(video, append([]byte("\x00\x00\x00\x18ftypisom"), make([]byte, 64)...), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err = studioImport(id, video); err == nil || err.Error() != "Pick a picture or a GIF" {
		t.Fatal("video import not refused plainly", err)
	}
}

// a design whose project.json was cut short or emptied was left out of the list without a word
func TestStudioListShowsDamagedDesigns(t *testing.T) {
	studioTestHome(t)
	good, _ := studioTestCreate(t, "Good")
	cut, cutDir := studioTestCreate(t, "Cut \"short\"")
	empty, emptyDir := studioTestCreate(t, "Empty")
	path := filepath.Join(cutDir, "project.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, raw[:len(raw)/2], 0o600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(emptyDir, "project.json"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	list, err := studioList()
	if err != nil || len(list) != 3 || list[0].ID != good || list[0].Damaged {
		t.Fatalf("the sound design is not first: %+v, %v", list, err)
	}
	for _, item := range list[1:] {
		want := map[string]string{cut: `Cut "short"`, empty: ""}[item.ID]
		if !item.Damaged || item.Name != want {
			t.Errorf("%+v, want damaged and named %q", item, want)
		}
	}
	if err = studioDelete(empty); err != nil {
		t.Fatal("a damaged design cannot be deleted:", err)
	}
}

// the picture window offers BMP, and wallpapers are often AVIF or links to a file elsewhere
func TestStudioImportTakesEveryPictureItOffers(t *testing.T) {
	needTools(t, "ffmpeg", "ffprobe")
	studioTestHome(t)
	id, _ := studioTestCreate(t, "Pictures")
	dir := t.TempDir()
	for _, name := range []string{"a.png", "a.jpg", "a.bmp", "a.avif", "link.png"} {
		path := filepath.Join(dir, name)
		if name == "link.png" {
			if err := os.Symlink(filepath.Join(dir, "a.png"), path); err != nil {
				t.Fatal(err)
			}
		} else if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc=size=64x48", "-frames:v", "1", path).CombinedOutput(); err != nil {
			if name == "a.avif" {
				t.Logf("no AVIF encoder here: %s", out)
				continue
			}
			t.Fatalf("%s: %v %s", name, err, out)
		}
		got, err := studioImport(id, path)
		if err != nil || got.Width != 64 || got.Height != 48 {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}

// a new design from a picture that cannot be read used to stay behind, empty
func TestStudioCreateFromAPicture(t *testing.T) {
	studioTestHome(t)
	dir := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	good := filepath.Join(dir, "100% me.png")
	if err := studioWritePNG(good, image.NewNRGBA(image.Rect(0, 0, 64, 48)), png.BestSpeed); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{write("broken.png", "\x89PNG\r\n\x1a\nnot a picture"), write("text.jpg", "hello"), write("bad.svg", "<p>no drawing</p>"), write("bad.aseprite", "no"), filepath.Join(dir, "gone.png")} {
		if got, err := studioCommand([]string{"create", "--name", "Mine", "--picture", bad}, nil); err == nil {
			t.Errorf("%s made a design: %v", bad, got)
		}
		if left, _ := os.ReadDir(studioRoot()); len(left) != 0 {
			t.Fatalf("%s left %v behind", bad, left)
		}
	}
	if _, err := os.Stat(filepath.Join(dataHome(), "Trash")); err == nil {
		t.Error("a design that never was went to the Trash")
	}
	for _, path := range []string{good, write("ok.svg", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 9 9"><path d="M0 0h9v9z"/></svg>`)} {
		raw, err := studioCommand([]string{"create", "--picture", path}, nil)
		if err != nil {
			t.Fatal(path, err)
		}
		got := raw.(map[string]any)
		if picture, ok := got["picture"].(studioImported); path == good && (!ok || picture.Width != 64) {
			t.Fatalf("no picture in the answer: %+v", got)
		} else if path == good {
			if _, err := os.Stat(filepath.Join(got["dir"].(string), "assets", picture.Asset)); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// a design with only its emblem drawn used to leave the card's window empty
func TestStudioBakeShowsTheEmblemWhereThereIsNoArt(t *testing.T) {
	studioTestHome(t)
	id, _ := studioTestCreate(t, "My emblem")
	framesDir, err := studioFrames(id)
	if err != nil {
		t.Fatal(err)
	}
	studioTestFrame(t, framesDir, "emblem", 0, 512, 512, image.Rect(100, 100, 400, 400))
	if err = os.WriteFile(filepath.Join(framesDir, "bake.json"), []byte(`{"fps":12,"planes":{"emblem":{"frames":1}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := studioBake(id)
	if err != nil || !result.OK {
		t.Fatalf("bake: %+v, %v", result, err)
	}
	art, err := studioDecodeFrame(filepath.Join(result.Pack, "art0.png"))
	if err != nil {
		t.Fatal(err)
	}
	if art.NRGBAAt(560, 390).A == 0 || art.NRGBAAt(20, 20).A != 0 {
		t.Fatal("the emblem is not in the middle of the card's window")
	}
}

func TestStudioRecoverMissingPictures(t *testing.T) {
	studioTestHome(t)
	id, dir := studioTestCreate(t, "Disk")
	const asset = "1234567890abcdef.png"
	draft := studioNewProject("Draft")
	draft.Assets = map[string]studioAsset{asset: {Width: 1, Height: 1, Frames: 1, Durations: []int{0}}}
	picture, child := studioTestLayer("parent"), studioTestLayer("child")
	picture.Kind, picture.Src, child.ParentPart = "image", asset, picture.ID
	draft.Layers = []studioLayer{picture, child}
	raw, _ := json.Marshal(draft)
	for _, gone := range []bool{false, true} {
		if gone {
			if err := studioDelete(id); err != nil {
				t.Fatal(err)
			}
		}
		answer, err := studioCommand([]string{"save", id, "--copy"}, bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		var copy struct {
			ID      string
			Dropped []string
		}
		data, _ := json.Marshal(answer)
		if err := json.Unmarshal(data, &copy); err != nil || !reflect.DeepEqual(copy.Dropped, []string{asset, picture.ID}) {
			t.Fatalf("missing picture and layer not listed: %s, %v", data, err)
		}
		p, _, err := studioLoad(copy.ID)
		if err != nil || p.Name != "Draft" || len(p.Assets) != 0 || len(p.Layers) != 1 || p.Layers[0].ID != child.ID || p.Layers[0].ParentPart != "" {
			t.Fatalf("recovered draft: %+v, %v", p, err)
		}
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatal("recovery recreated the old project")
	}
	if err := os.Symlink(t.TempDir(), dir); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"../invalid", id} {
		if _, err := studioCommand([]string{"save", bad, "--copy"}, bytes.NewReader(raw)); err == nil {
			t.Fatal("accepted unsafe source", bad)
		}
	}
}

// One file a recovery cannot copy is left out and listed; the copy still
// happens, since Save mine as a copy is the only way to keep the draft.
func TestStudioRecoverSkipsFilesItCannotCopy(t *testing.T) {
	studioTestHome(t)
	id, dir := studioTestCreate(t, "Disk")
	const kept, heavy = "1234567890abcdef.png", "fedcba0987654321.png"
	if err := os.WriteFile(filepath.Join(dir, "assets", kept), []byte("picture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "qml"), 0700); err != nil {
		t.Fatal(err)
	}
	// a music clip has its own, smaller bound
	for name, size := range map[string]int64{filepath.Join("assets", heavy): maxPictureBytes + 1, filepath.Join("qml", "clip.mp4"): maxPictureBytes + 1, "music.opus": maxMusicBytes + 1} {
		f, err := os.Create(filepath.Join(dir, name))
		if err == nil {
			err = f.Truncate(size)
			f.Close()
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	draft := studioNewProject("Draft")
	draft.Assets = map[string]studioAsset{}
	var layers []studioLayer
	for i, src := range []string{kept, heavy} {
		draft.Assets[src] = studioAsset{Width: 1, Height: 1, Frames: 1, Durations: []int{0}}
		l := studioTestLayer(fmt.Sprintf("l%d", i))
		l.Kind, l.Src = "image", src
		layers = append(layers, l)
	}
	draft.Layers = layers
	raw, _ := json.Marshal(draft)
	answer, err := studioCommand([]string{"save", id, "--copy"}, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	copy := answer.(studioRecovery)
	if want := []string{"clip.mp4", heavy, layers[1].ID, "music.opus"}; !reflect.DeepEqual(copy.Dropped, want) {
		t.Fatalf("dropped %v, want %v", copy.Dropped, want)
	}
	p, _, err := studioLoad(copy.ID)
	if err != nil || len(p.Layers) != 1 || p.Layers[0].Src != kept || len(p.Assets) != 1 {
		t.Fatalf("recovered draft: %+v, %v", p, err)
	}
	for name, want := range map[string]bool{filepath.Join("assets", kept): true, filepath.Join("assets", heavy): false, filepath.Join("qml", "clip.mp4"): false, "music.opus": false} {
		if studioRegular(filepath.Join(copy.Dir, name)) != want {
			t.Errorf("%s copied: %v", name, !want)
		}
	}
}

// A recovered copy carries the video as a duplicate does. One it cannot copy
// is left out and listed, as music.opus is; a duplicate still refuses it.
func TestStudioRecoverKeepsOrListsTheVideo(t *testing.T) {
	studioTestHome(t)
	id, dir := studioTestCreate(t, "Cinema")
	source := movieFixture(t, "take.mp4", "testsrc2=s=96x54:r=4:d=1", "-c:v", "libx264")
	saved := videoTestCall(t, "set", id, "300", videoTestCall(t, "inspect", id, source).Revision)
	raw, err := os.ReadFile(filepath.Join(dir, "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	recover := func() studioRecovery {
		answer, err := studioCommand([]string{"save", id, "--copy"}, bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		return answer.(studioRecovery)
	}
	if kept := recover(); len(kept.Dropped) != 0 || videoTestCall(t, "get", kept.ID).Revision != saved.Revision {
		t.Fatalf("the recovered copy lost its video: %+v", kept)
	}
	// a damaged cover no longer verifies, so the video cannot travel
	if err = os.WriteFile(filepath.Join(dir, "video", "poster.png"), []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	lost := recover()
	if !reflect.DeepEqual(lost.Dropped, []string{"video"}) || videoTestCall(t, "get", lost.ID) != nil {
		t.Fatalf("damaged video: %+v", lost)
	}
	if _, err = os.Lstat(filepath.Join(lost.Dir, "video")); !os.IsNotExist(err) {
		t.Fatal("part of the video stayed in the copy", err)
	}
	if _, err = studioDuplicate(id); err != errVideoChanged {
		t.Fatal("a duplicate carried a damaged video", err)
	}
}

func TestStudioLoadWithBaseAndQMLImport(t *testing.T) {
	home := studioCLIHome(t)
	id, dir := studioTestCreate(t, "Studio")
	data, _ := json.MarshalIndent(studioNewProject("External"), "", "  ")
	if err := os.WriteFile(filepath.Join(dir, "project.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	var loaded struct {
		Project studioProject
		MD5     string
	}
	if err := json.Unmarshal([]byte(studioSay(t, "load", id, "--with-base")), &loaded); err != nil ||
		loaded.MD5 != fmt.Sprintf("%x", md5.Sum(data)) || loaded.Project.Name != "External" {
		t.Fatal("base must describe the original bytes", err)
	}
	path := filepath.Join(home, "Rain.qml")
	if err := os.WriteFile(path, []byte("import QtQuick\nItem {}"), 0600); err != nil {
		t.Fatal(err)
	}
	answer, err := studioImportQML(id, path)
	disk, _ := studioMD5(dir)
	if err != nil || answer["base"] != loaded.MD5 || answer["md5"] != disk || disk == loaded.MD5 {
		t.Fatal("QML import lost its revisions", answer, err)
	}
}
