package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"
)

func writeJPEG(t *testing.T, path string, c color.Color) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// isolateRyogami points HOME and every XDG directory at the test's temp root,
// so no run can reach the machine's real wallpapers, trash or state.
func isolateRyogami(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, key := range []string{"HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME"} {
		dir := filepath.Join(root, strings.ToLower(key))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv(key, dir)
	}
	return root
}

// recorder captures the events emitted by an Optimizer run and closes done when
// the terminal finished event arrives.
type recorder struct {
	mu        sync.Mutex
	events    []recorded
	done      chan struct{}
	firstFile chan struct{}
	once      sync.Once
}

type recorded struct {
	event string
	data  map[string]interface{}
}

func newRecorder() *recorder {
	return &recorder{done: make(chan struct{}), firstFile: make(chan struct{}, 1)}
}

func (r *recorder) emit(event string, data map[string]interface{}) {
	r.mu.Lock()
	r.events = append(r.events, recorded{event: event, data: data})
	r.mu.Unlock()
	if p, ok := data["progress"].(int); ok && p >= 1 {
		select {
		case r.firstFile <- struct{}{}:
		default:
		}
	}
	if event == "ryogami.wall.optimize.finished" || event == "ryogami.wall.convert.finished" {
		r.once.Do(func() { close(r.done) })
	}
}

func (r *recorder) snapshot() []recorded {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]recorded, len(r.events))
	copy(out, r.events)
	return out
}

func TestOptimizeEligibilityFilter(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.png", "b.JPG", "c.jpeg", "d.gif", "e.webp", "f.txt", "g.mp4", "h.MOV"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Nested directories are not descended into (mirrors scan_dir_by_ext).
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "nested.png"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	imgs := scanDirByExt(dir, imageOptimizeExts)
	wantImgs := []string{"a.png", "b.JPG", "c.jpeg", "d.gif"}
	if !sameBaseSet(imgs, wantImgs) {
		t.Fatalf("image eligibility: want %v, got %v", wantImgs, baseNames(imgs))
	}

	vids := scanDirByExt(dir, videoConvertExts)
	wantVids := []string{"g.mp4", "h.MOV"}
	if !sameBaseSet(vids, wantVids) {
		t.Fatalf("video eligibility: want %v, got %v", wantVids, baseNames(vids))
	}
}

func TestOptimizeRunConvertsPNGs(t *testing.T) {
	if !haveMagick() {
		t.Skip("magick not installed")
	}
	isolateRyogami(t)
	wall := t.TempDir()
	writePNG(t, filepath.Join(wall, "a.png"), color.RGBA{200, 20, 20, 255})
	writePNG(t, filepath.Join(wall, "b.png"), color.RGBA{20, 200, 20, 255})

	rec := newRecorder()
	o := NewOptimizer(wall, t.TempDir(), rec.emit)

	if err := o.Start(kindOptimize, "balanced", "1080p", nil); err != nil {
		t.Fatalf("start: %v", err)
	}

	select {
	case <-rec.done:
	case <-time.After(60 * time.Second):
		t.Fatal("run did not finish in time")
	}

	webps, _ := filepath.Glob(filepath.Join(wall, "*.webp"))
	if len(webps) != 2 {
		t.Fatalf("want 2 webp outputs, got %v", webps)
	}
	pngs, _ := filepath.Glob(filepath.Join(wall, "*.png"))
	if len(pngs) != 0 {
		t.Fatalf("originals should be removed, still present: %v", pngs)
	}

	events := rec.snapshot()
	if len(events) < 2 {
		t.Fatalf("want progress + finished events, got %d", len(events))
	}
	if events[0].event != "ryogami.wall.optimize.progress" {
		t.Fatalf("first event should be progress, got %q", events[0].event)
	}
	last := events[len(events)-1]
	if last.event != "ryogami.wall.optimize.finished" {
		t.Fatalf("last event should be finished, got %q", last.event)
	}
	if last.data["optimized"] != 2 {
		t.Fatalf("finished optimized: want 2, got %v", last.data["optimized"])
	}
	// finished must arrive after every progress event.
	for _, e := range events[:len(events)-1] {
		if e.event == "ryogami.wall.optimize.finished" {
			t.Fatal("finished emitted before the last event")
		}
	}
}

func TestOptimizeCancelStopsEarly(t *testing.T) {
	if !haveMagick() {
		t.Skip("magick not installed")
	}
	isolateRyogami(t)
	wall := t.TempDir()
	const n = 8
	for i := range n {
		writePNG(t, filepath.Join(wall, string(rune('a'+i))+".png"), color.RGBA{uint8(i * 20), 30, 40, 255})
	}

	rec := newRecorder()
	o := NewOptimizer(wall, t.TempDir(), rec.emit)

	if err := o.Start(kindOptimize, "balanced", "1080p", nil); err != nil {
		t.Fatalf("start: %v", err)
	}

	// Cancel once the first file has been processed, then let the run wind down.
	select {
	case <-rec.firstFile:
	case <-time.After(30 * time.Second):
		t.Fatal("no file processed before timeout")
	}
	o.Cancel(kindOptimize)

	select {
	case <-rec.done:
	case <-time.After(30 * time.Second):
		t.Fatal("cancelled run did not emit finished")
	}

	st := o.Status(kindOptimize)
	if st["running"] != false {
		t.Fatalf("job should not be running after finish")
	}
	if st["total"] != n {
		t.Fatalf("total: want %d, got %v", n, st["total"])
	}
	if st["progress"].(int) >= n {
		t.Fatalf("cancel should have stopped before all %d files, progress=%v", n, st["progress"])
	}
}

func TestOptimizeStartRejectsSecondRun(t *testing.T) {
	o := NewOptimizer(t.TempDir(), t.TempDir(), nil)
	o.mu.Lock()
	o.jobs[kindOptimize].running = true
	o.mu.Unlock()
	if err := o.Start(kindOptimize, "balanced", "1080p", nil); err == nil {
		t.Fatal("second concurrent run should be rejected")
	}
	if err := o.Start(kindOptimize, "nope", "1080p", nil); err == nil {
		t.Fatal("unknown preset should error")
	}
	if err := o.Start(kindOptimize, "balanced", "nope", nil); err == nil {
		t.Fatal("unknown resolution should error")
	}
}

func baseNames(paths []string) []string {
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = filepath.Base(p)
	}
	return out
}

func sameBaseSet(paths, want []string) bool {
	got := baseNames(paths)
	if len(got) != len(want) {
		return false
	}
	seen := map[string]bool{}
	for _, g := range got {
		seen[g] = true
	}
	for _, w := range want {
		if !seen[w] {
			return false
		}
	}
	return true
}

// Auto-optimise hands the optimizer only the new arrivals; the rest of the
// library keeps its originals.
func TestAutoOptimizeTouchesOnlyNewImages(t *testing.T) {
	if !haveMagick() {
		t.Skip("magick not installed")
	}
	isolateRyogami(t)
	wall := t.TempDir()
	existing := filepath.Join(wall, "existing.png")
	arrival := filepath.Join(wall, "arrival.png")
	writePNG(t, existing, color.RGBA{200, 20, 20, 255})
	writePNG(t, arrival, color.RGBA{20, 200, 20, 255})

	rec := newRecorder()
	o := NewOptimizer(wall, t.TempDir(), rec.emit)
	files := optimizableImages([]Entry{{Type: "static", Path: arrival}, {Type: "video", Path: filepath.Join(wall, "clip.mp4")}})
	if err := o.Start(kindOptimize, "balanced", "1080p", files); err != nil {
		t.Fatalf("start: %v", err)
	}
	select {
	case <-rec.done:
	case <-time.After(60 * time.Second):
		t.Fatal("run did not finish in time")
	}

	if !fileExists(existing) {
		t.Fatal("an image already in the library was re-encoded")
	}
	if fileExists(arrival) || !fileExists(filepath.Join(wall, "arrival.webp")) {
		t.Fatal("the new image was not optimised")
	}
}

// The saved wallpaper state must name a file that exists at every instant of
// the swap: repoint lands after the rename, before the original is trashed.
func TestOptimizeRepointsBeforeTrash(t *testing.T) {
	if !haveMagick() {
		t.Skip("magick not installed")
	}
	root := isolateRyogami(t)
	wall := filepath.Join(root, "wall")
	writePNG(t, filepath.Join(wall, "a.png"), color.RGBA{200, 20, 20, 255})

	rec := newRecorder()
	o := NewOptimizer(wall, filepath.Join(root, "videos"), rec.emit)
	var origAt, newAt bool
	o.repoint = func(oldPath, newPath string) {
		origAt, newAt = fileExists(oldPath), fileExists(newPath)
	}
	if err := o.Start(kindOptimize, "balanced", "1080p", nil); err != nil {
		t.Fatalf("start: %v", err)
	}
	select {
	case <-rec.done:
	case <-time.After(60 * time.Second):
		t.Fatal("run did not finish in time")
	}

	if !origAt || !newAt {
		t.Fatalf("at repoint original=%v webp=%v: both must exist while the state moves", origAt, newAt)
	}
	// The happy path ends where it did before: webp kept, original in the trash.
	if fileExists(filepath.Join(wall, "a.png")) {
		t.Fatal("the original was not trashed")
	}
	if !fileExists(filepath.Join(wall, "a.webp")) {
		t.Fatal("the webp is missing")
	}
	trashed, _ := filepath.Glob(filepath.Join(root, "xdg_data_home", "ryogami", "trash", "*-a.png"))
	if len(trashed) != 1 {
		t.Fatalf("want the original in the trash once, got %v", trashed)
	}
	if st := o.Status(kindOptimize); st["optimized"] != 1 {
		t.Fatalf("finished optimized: want 1, got %v", st["optimized"])
	}
}

// A refused trash must not undo the swap: both pictures stay on disk and the
// state names the webp, so an interrupted or failing run leaves no dangling
// wallpaper. The result still counts as failed.
func TestOptimizeTrashRefusalKeepsBoth(t *testing.T) {
	if !haveMagick() {
		t.Skip("magick not installed")
	}
	root := isolateRyogami(t)
	// A plain file where the trash wants its folder makes every move refuse.
	if err := os.WriteFile(filepath.Join(root, "xdg_data_home", "ryogami"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	wall := filepath.Join(root, "wall")
	writePNG(t, filepath.Join(wall, "a.png"), color.RGBA{20, 200, 20, 255})

	rec := newRecorder()
	o := NewOptimizer(wall, filepath.Join(root, "videos"), rec.emit)
	repointed := false
	o.repoint = func(oldPath, newPath string) {
		repointed = fileExists(oldPath) && fileExists(newPath)
	}
	if err := o.Start(kindOptimize, "balanced", "1080p", nil); err != nil {
		t.Fatalf("start: %v", err)
	}
	select {
	case <-rec.done:
	case <-time.After(60 * time.Second):
		t.Fatal("run did not finish in time")
	}

	if !repointed {
		t.Fatal("the state never moved to the webp while both files existed")
	}
	if !fileExists(filepath.Join(wall, "a.png")) || !fileExists(filepath.Join(wall, "a.webp")) {
		t.Fatal("both pictures must survive a refused trash")
	}
	if st := o.Status(kindOptimize); st["optimized"] != 0 || st["failed"] != 1 {
		t.Fatalf("finished: want optimized=0 failed=1, got %v", st)
	}
}

// A name another picture holds answers skip before any encoder runs: the
// cancelled context would turn an encode into fail.
func TestOptimizeTakenNameSkipsBeforeEncode(t *testing.T) {
	root := isolateRyogami(t)
	wall := filepath.Join(root, "wall")
	src := filepath.Join(wall, "scene.png")
	writePNG(t, src, color.RGBA{200, 20, 20, 255})
	taken := filepath.Join(wall, "scene.webp")
	if err := os.WriteFile(taken, []byte("PERSON"), 0o644); err != nil {
		t.Fatal(err)
	}
	o := NewOptimizer(wall, filepath.Join(root, "videos"), nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := o.optimizeOne(ctx, src, 88, resolutions["1080p"]); got != "skip" {
		t.Fatalf("outcome: want skip, got %q", got)
	}
	if b, err := os.ReadFile(taken); err != nil || string(b) != "PERSON" {
		t.Fatalf("the existing webp was overwritten: %q, %v", b, err)
	}
	if !fileExists(src) {
		t.Fatal("the png must stay where it was")
	}
}

// scene.jpg and scene.png in one run: the jpg becomes scene.webp and loses its
// original to the trash, the png is left byte for byte. The round trip back
// through magick shows the webp holds the green jpg, not the red png.
func TestOptimizeTwoSourcesOneStem(t *testing.T) {
	if !haveMagick() {
		t.Skip("magick not installed")
	}
	root := isolateRyogami(t)
	wall := filepath.Join(root, "wall")
	jpg := filepath.Join(wall, "scene.jpg")
	pngPath := filepath.Join(wall, "scene.png")
	writeJPEG(t, jpg, color.RGBA{20, 200, 20, 255})
	writePNG(t, pngPath, color.RGBA{200, 20, 20, 255})
	pngBefore, err := os.ReadFile(pngPath)
	if err != nil {
		t.Fatal(err)
	}

	rec := newRecorder()
	o := NewOptimizer(wall, filepath.Join(root, "videos"), rec.emit)
	if err := o.Start(kindOptimize, "balanced", "1080p", nil); err != nil {
		t.Fatalf("start: %v", err)
	}
	select {
	case <-rec.done:
	case <-time.After(60 * time.Second):
		t.Fatal("run did not finish in time")
	}

	back := filepath.Join(root, "back.png")
	if err := runCmd(context.Background(), imageCmdTimeout, "magick", filepath.Join(wall, "scene.webp"), back); err != nil {
		t.Fatalf("read the webp back: %v", err)
	}
	f, err := os.Open(back)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := img.At(4, 4).RGBA()
	if !(g > r && g > b) {
		t.Fatalf("scene.webp is not the jpg's green picture: got %d,%d,%d", r>>8, g>>8, b>>8)
	}
	if after, err := os.ReadFile(pngPath); err != nil || !bytes.Equal(after, pngBefore) {
		t.Fatal("the png lost its own bytes")
	}
	if fileExists(jpg) {
		t.Fatal("the jpg original was not trashed")
	}
	trashed, _ := filepath.Glob(filepath.Join(root, "xdg_data_home", "ryogami", "trash", "*-scene.jpg"))
	if len(trashed) != 1 {
		t.Fatalf("want the jpg in the trash once, got %v", trashed)
	}
	if st := o.Status(kindOptimize); st["optimized"] != 1 || st["skipped"] != 1 {
		t.Fatalf("finished: want optimized=1 skipped=1, got %v", st)
	}
	if left, _ := filepath.Glob(filepath.Join(wall, ".scene.*.ryogami.webp")); len(left) != 0 {
		t.Fatalf("temp files left behind: %v", left)
	}
}

// The helper called alone: a final that exists is refused and keeps its bytes,
// a fresh name lands the whole file.
func TestPublishFileRefusesExisting(t *testing.T) {
	root := isolateRyogami(t)
	tmp := filepath.Join(root, ".new.ryogami.webp")
	final := filepath.Join(root, "keep.webp")
	if err := os.WriteFile(final, []byte("PERSON"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tmp, []byte("OURS"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := publishFile(tmp, final); got != "skip" {
		t.Fatalf("taken name: want skip, got %q", got)
	}
	if b, err := os.ReadFile(final); err != nil || string(b) != "PERSON" {
		t.Fatalf("the existing file changed: %q, %v", b, err)
	}
	if fileExists(tmp) {
		t.Fatal("tmp must not survive the refusal")
	}
	fresh := filepath.Join(root, "fresh.webp")
	if err := os.WriteFile(tmp, []byte("OURS"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := publishFile(tmp, fresh); got != "ok" {
		t.Fatalf("fresh name: want ok, got %q", got)
	}
	if b, err := os.ReadFile(fresh); err != nil || string(b) != "OURS" {
		t.Fatalf("the bytes did not land: %q, %v", b, err)
	}
}

// a fresh name has to stay empty until the whole file is there, on each of the three ways
func TestPublishFileEachWay(t *testing.T) {
	ways := []struct {
		name    string
		rename  func(string, string) error
		link    func(string, string) error
		wantUse string // the step this way must have landed with
	}{
		{"renameat2", nil, nil, "rename"},
		{"link", func(string, string) error { return syscall.EINVAL }, nil, "link"},
		{"claim", func(string, string) error { return syscall.ENOSYS }, func(string, string) error { return syscall.EPERM }, "claim"},
	}
	for _, w := range ways {
		t.Run(w.name, func(t *testing.T) {
			oldRename, oldLink := renameNoreplace, linkPath
			t.Cleanup(func() { renameNoreplace, linkPath = oldRename, oldLink })
			var calls []string
			var strictName string // set while a fresh name lands; steps must find it empty
			failed := map[string]bool{}
			renameStep, linkStep := oldRename, os.Link
			if w.rename != nil {
				renameStep = w.rename
			}
			if w.link != nil {
				linkStep = w.link
			}
			watch := func(step string, inner func(string, string) error) func(string, string) error {
				return func(old, new string) error {
					calls = append(calls, step)
					if new == strictName {
						if _, err := os.Lstat(new); !errors.Is(err, os.ErrNotExist) {
							t.Errorf("%s step called while something already stood at final (lstat err %v)", step, err)
						}
					}
					if b, err := os.ReadFile(old); err != nil || string(b) != "OURS" {
						t.Errorf("%s step called but tmp was not whole: %q (err %v)", step, b, err)
					}
					err := inner(old, new)
					failed[step] = err != nil
					if err == nil {
						if b, err := os.ReadFile(new); err != nil || string(b) != "OURS" {
							t.Errorf("%s step returned nil but final does not hold the whole content: %q (err %v)", step, b, err)
						}
					}
					return err
				}
			}
			renameNoreplace = watch("rename", renameStep)
			linkPath = watch("link", linkStep)
			for _, held := range []string{"file", "link", "dir"} {
				t.Run("taken-"+held, func(t *testing.T) {
					root := isolateRyogami(t)
					tmp := filepath.Join(root, ".new.ryogami.webp")
					final := filepath.Join(root, "keep.webp")
					elsewhere := filepath.Join(root, "elsewhere.bin")
					switch held {
					case "file":
						if err := os.WriteFile(final, []byte("PERSON"), 0o644); err != nil {
							t.Fatal(err)
						}
					case "link":
						if err := os.WriteFile(elsewhere, []byte("TARGET"), 0o644); err != nil {
							t.Fatal(err)
						}
						if err := os.Symlink("elsewhere.bin", final); err != nil {
							t.Fatal(err)
						}
					case "dir":
						if err := os.Mkdir(final, 0o755); err != nil {
							t.Fatal(err)
						}
						if err := os.WriteFile(filepath.Join(final, "inner"), []byte("IN"), 0o644); err != nil {
							t.Fatal(err)
						}
					}
					if err := os.WriteFile(tmp, []byte("OURS"), 0o644); err != nil {
						t.Fatal(err)
					}
					if got := publishFile(tmp, final); got != "skip" {
						t.Fatalf("taken %s: want skip, got %q", held, got)
					}
					if fileExists(tmp) {
						t.Fatalf("taken %s: tmp survived the refusal", held)
					}
					switch held {
					case "file":
						if b, err := os.ReadFile(final); err != nil || string(b) != "PERSON" {
							t.Fatalf("the person's file changed: %q, %v", b, err)
						}
					case "link":
						if tgt, err := os.Readlink(final); err != nil || tgt != "elsewhere.bin" {
							t.Fatalf("the link now points at %q (err %v)", tgt, err)
						}
						if b, err := os.ReadFile(elsewhere); err != nil || string(b) != "TARGET" {
							t.Fatalf("the file behind the link was written through: %q, %v", b, err)
						}
					case "dir":
						if fi, err := os.Lstat(final); err != nil || !fi.IsDir() {
							t.Fatalf("the folder is gone (err %v)", err)
						}
						if b, err := os.ReadFile(filepath.Join(final, "inner")); err != nil || string(b) != "IN" {
							t.Fatalf("the folder's own file changed: %q, %v", b, err)
						}
					}
				})
			}
			t.Run("fresh", func(t *testing.T) {
				root := isolateRyogami(t)
				tmp := filepath.Join(root, ".new.ryogami.webp")
				fresh := filepath.Join(root, "fresh.webp")
				strictName = fresh
				calls = nil
				defer func() { strictName = "" }()
				if err := os.WriteFile(tmp, []byte("OURS"), 0o644); err != nil {
					t.Fatal(err)
				}
				if got := publishFile(tmp, fresh); got != "ok" {
					t.Fatalf("fresh name: want ok, got %q", got)
				}
				if b, err := os.ReadFile(fresh); err != nil || string(b) != "OURS" {
					t.Fatalf("the bytes did not land: %q, %v", b, err)
				}
				if fileExists(tmp) {
					t.Fatal("tmp survived the landing")
				}
				want := []string{"rename"}
				if w.wantUse != "rename" {
					want = append(want, "link")
				}
				if strings.Join(calls, " ") != strings.Join(want, " ") {
					t.Fatalf("used steps %v, want %v", calls, want)
				}
				if failed[w.wantUse] {
					t.Fatalf("the %s step failed, yet the name landed", w.wantUse)
				}
			})
		})
	}
}

// giving up here would throw the finished film away
func TestPublishFileAsksAgainWhenInterrupted(t *testing.T) {
	calls := 0
	renameNoreplace = func(old, new string) error {
		if calls++; calls < 3 {
			return syscall.EINTR
		}
		return renameat2Noreplace(old, new)
	}
	t.Cleanup(func() { renameNoreplace = renameat2Noreplace })
	root := t.TempDir()
	tmp, final := filepath.Join(root, ".new.webp"), filepath.Join(root, "done.webp")
	if err := os.WriteFile(tmp, []byte("OURS"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := publishFile(tmp, final); got != "ok" || calls != 3 {
		t.Fatalf("want ok on the third ask, got %q after %d", got, calls)
	}
	if b, err := os.ReadFile(final); err != nil || string(b) != "OURS" {
		t.Fatalf("the film did not land: %q, %v", b, err)
	}
}

// The scene.webp vs Scene.webp pair on a casefolded folder. The body runs in a
// child holding fresh user and mount namespaces, where an unprivileged user can
// mount a tmpfs the kernel casefolds; no root is needed.
func TestOptimizeCasefoldTakenName(t *testing.T) {
	if os.Getenv("RYOGAMI_CASEFOLD_CHILD") == "1" {
		casefoldDrive(t)
		return
	}
	if runtime.GOOS != "linux" {
		t.Skip("casefolded folders are a linux feature")
	}
	self, err := os.Executable()
	if err != nil {
		t.Skipf("cannot find the test binary: %v", err)
	}
	cmd := exec.Command(self, "-test.run", "^TestOptimizeCasefoldTakenName$", "-test.v")
	cmd.Env = append(os.Environ(), "RYOGAMI_CASEFOLD_CHILD=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags: syscall.CLONE_NEWUSER | syscall.CLONE_NEWNS,
		UidMappings: []syscall.SysProcIDMap{
			{ContainerID: 0, HostID: os.Getuid(), Size: 1},
		},
		GidMappings: []syscall.SysProcIDMap{
			{ContainerID: 0, HostID: os.Getgid(), Size: 1},
		},
	}
	out, err := cmd.CombinedOutput()
	if errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
		t.Skipf("the runner refuses a private namespace: %v", err)
	}
	if line := firstLineWith(string(out), "--- SKIP"); line != "" {
		t.Skip(strings.TrimSpace(line))
	}
	if err != nil {
		t.Fatalf("casefold child failed: %v\n%s", err, out)
	}
	if firstLineWith(string(out), "--- PASS") == "" {
		t.Fatalf("the casefold body never ran: %s", out)
	}
}

func firstLineWith(out, marker string) string {
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, marker) {
			return line
		}
	}
	return ""
}

// casefoldDrive (child process) mounts a casefolded tmpfs and runs the taken
// name rule on it: Scene.webp belongs to the person, scene.png must skip.
func casefoldDrive(t *testing.T) {
	root := isolateRyogami(t)
	mp := filepath.Join(root, "cf")
	if err := os.MkdirAll(mp, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mount("tmpfs", mp, "tmpfs", 0, "casefold"); err != nil {
		t.Skipf("the kernel refuses a casefold tmpfs mount: %v", err)
	}
	t.Cleanup(func() { _ = syscall.Unmount(mp, 0) })
	wall := filepath.Join(mp, "pics")
	if err := os.MkdirAll(wall, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("chattr", "+F", wall).CombinedOutput(); err != nil {
		t.Skipf("chattr +F refused: %v %s", err, out)
	}
	if err := os.WriteFile(filepath.Join(wall, "SANE.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(wall, "sane.txt")); err != nil {
		t.Skip("the folder does not ignore case")
	}
	src := filepath.Join(wall, "scene.png")
	writePNG(t, src, color.RGBA{200, 20, 20, 255})
	taken := filepath.Join(wall, "Scene.webp")
	if err := os.WriteFile(taken, []byte("PERSON"), 0o644); err != nil {
		t.Fatal(err)
	}
	o := NewOptimizer(wall, filepath.Join(root, "videos"), nil)
	if got := o.optimizeOne(context.Background(), src, 88, resolutions["1080p"]); got != "skip" {
		t.Fatalf("casefold outcome: want skip, got %q", got)
	}
	if b, err := os.ReadFile(taken); err != nil || string(b) != "PERSON" {
		t.Fatalf("Scene.webp lost its bytes: %q, %v", b, err)
	}
	if !fileExists(src) {
		t.Fatal("scene.png must stay where it was")
	}
}

// At the moment the state moves, the webp is a whole file and the original is
// still on disk; the trash takes it only after.
func TestOptimizeRepointSeesCompleteWebP(t *testing.T) {
	if !haveMagick() {
		t.Skip("magick not installed")
	}
	root := isolateRyogami(t)
	wall := filepath.Join(root, "wall")
	src := filepath.Join(wall, "a.png")
	writePNG(t, src, color.RGBA{20, 200, 20, 255})
	o := NewOptimizer(wall, filepath.Join(root, "videos"), nil)
	var complete, orig bool
	o.repoint = func(oldPath, newPath string) {
		b, err := os.ReadFile(newPath)
		if err == nil && len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP" {
			complete = 8+int(binary.LittleEndian.Uint32(b[4:8])) == len(b)
		}
		orig = fileExists(oldPath)
	}
	if got := o.optimizeOne(context.Background(), src, 88, resolutions["1080p"]); got != "ok" {
		t.Fatalf("outcome: want ok, got %q", got)
	}
	if !complete {
		t.Fatal("at repoint the webp was not a complete RIFF file")
	}
	if !orig {
		t.Fatal("at repoint the original was already gone")
	}
	if fileExists(src) {
		t.Fatal("the original was not trashed in the end")
	}
}

// Two pictures of the same name in the trash: each keeps its own bytes and both
// hold a manifest row.
func TestTrashKeepsTwoCopiesOfOneName(t *testing.T) {
	root := isolateRyogami(t)
	src := filepath.Join(root, "wall", "scene.png")
	if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("FIRST"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := trashOriginal(src); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("SECOND"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := trashOriginal(src); err != nil {
		t.Fatal(err)
	}
	items := loadTrashManifest()
	if len(items) != 2 {
		t.Fatalf("manifest rows: want 2, got %d", len(items))
	}
	if items[0].Name != "scene.png" || items[1].Name != "scene.png" {
		t.Fatalf("manifest names: %+v", items)
	}
	if b, err := os.ReadFile(items[0].StoredPath); err != nil || string(b) != "FIRST" {
		t.Fatalf("the first trashed picture lost its bytes: %q, %v", b, err)
	}
	if b, err := os.ReadFile(items[1].StoredPath); err != nil || string(b) != "SECOND" {
		t.Fatalf("the second trashed picture lost its bytes: %q, %v", b, err)
	}
}

// The old temp name belonged to the person, not to us: scene.tmp.webp stays
// untouched while the optimise runs beside it.
func TestOptimizeKeepsForeignTmpName(t *testing.T) {
	if !haveMagick() {
		t.Skip("magick not installed")
	}
	root := isolateRyogami(t)
	wall := filepath.Join(root, "wall")
	src := filepath.Join(wall, "scene.png")
	writePNG(t, src, color.RGBA{200, 20, 20, 255})
	mine := filepath.Join(wall, "scene.tmp.webp")
	if err := os.WriteFile(mine, []byte("PERSON"), 0o644); err != nil {
		t.Fatal(err)
	}
	o := NewOptimizer(wall, filepath.Join(root, "videos"), nil)
	if got := o.optimizeOne(context.Background(), src, 88, resolutions["1080p"]); got != "ok" {
		t.Fatalf("outcome: want ok, got %q", got)
	}
	if b, err := os.ReadFile(mine); err != nil || string(b) != "PERSON" {
		t.Fatalf("the person's scene.tmp.webp was touched: %q, %v", b, err)
	}
	if !fileExists(filepath.Join(wall, "scene.webp")) {
		t.Fatal("the webp is missing")
	}
}

// A converted clip replaces the source in the saved state before the source is
// removed, so a video wallpaper never dangles. The entry and its key, the
// favourite mark, the workspace assignment, the playlist and the paint record
// all name the hash-suffixed file that actually lands.
func TestConvertRepointsVideoWallpaper(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not installed")
	}
	if !videoOptimizeAvailable(ffmpegCodecs().encoders) {
		t.Skip("ffmpeg has no libx265 encoder")
	}
	root := isolateRyogami(t)
	videos := filepath.Join(root, "videos")
	if err := os.MkdirAll(videos, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(videos, "clip.mkv")
	writeTinyClip(t, src)

	cache := filepath.Join(root, "cache")
	if err := os.MkdirAll(cache, 0o755); err != nil {
		t.Fatal(err)
	}
	d := &daemon{paintShows: map[string]string{"": src}}
	d.cfg.Paths.Cache = cache
	d.store = openStore(cache)
	d.store.replaceAll(map[string]Entry{
		"clip.mkv": {Key: "clip.mkv", Name: "clip.mkv", Type: "video", Path: src, VideoFile: src, Favourite: 1},
	})
	saveJSON(filepath.Join(cache, "outputs.json"), map[string]map[string]interface{}{
		"*": {"type": "video", "path": src},
	})
	d.playlists = newPlaylistManager(cache, d)
	d.playlists.st.Lists = []Playlist{{ID: 1, Name: "Sets", Kind: "curated", Members: []string{"clip.mkv"}}}
	d.playlists.saveLocked()
	d.workspaces = newWorkspaceManager(d)
	d.workspaces.state.Assignments = map[string]workspaceWall{"1": {Type: "video", Path: src}}
	d.workspaces.saveLocked()

	destName := "clip_" + hashPrefix(src) + ".mp4"
	dest := filepath.Join(videos, destName)
	o := NewOptimizer(filepath.Join(root, "wall"), videos, nil)
	var srcAt, destAt bool
	repoint := d.repointOptimizedWallpaper
	o.repoint = func(oldPath, newPath string) {
		srcAt, destAt = fileExists(oldPath), fileExists(newPath)
		repoint(oldPath, newPath)
	}
	if got := o.convertOne(context.Background(), src, videoPresets["balanced"], resolutions["1080p"]); got != "ok" {
		t.Fatalf("convert outcome: want ok, got %q", got)
	}
	if !srcAt || !destAt {
		t.Fatalf("at repoint source=%v new clip=%v: both must exist while the state moves", srcAt, destAt)
	}
	if fileExists(src) {
		t.Fatal("the source clip was not removed")
	}

	e, ok := d.store.get(destName)
	if !ok {
		t.Fatalf("library entry for %s is missing", destName)
	}
	if e.Name != destName || e.Path != dest || e.VideoFile != dest || e.Type != "video" {
		t.Fatalf("repointed entry = %+v", e)
	}
	if e.Favourite != 1 {
		t.Fatal("the favourite mark did not follow the entry")
	}
	outputs := map[string]map[string]interface{}{}
	loadJSON(filepath.Join(cache, "outputs.json"), &outputs)
	if got := outputs["*"]["path"]; got != dest {
		t.Fatalf("output path = %v, want %s", got, dest)
	}
	if got := outputs["*"]["type"]; got != "video" {
		t.Fatalf("output type = %v, want video", got)
	}
	wallState, err := os.ReadFile(filepath.Join(root, "xdg_state_home", "ryoku-wallpaper"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(wallState)); got != dest {
		t.Fatalf("saved wallpaper state = %q, want %q", got, dest)
	}
	if got := d.workspaces.state.Assignments["1"].Path; got != dest {
		t.Fatalf("workspace assignment path = %q, want %q", got, dest)
	}
	saved := playlistState{}
	loadJSON(filepath.Join(cache, "wallpaper", "playlists.json"), &saved)
	if got := saved.Lists[0].Members[0]; got != destName {
		t.Fatalf("playlist member = %q, want %s", got, destName)
	}
	if got := d.showing(""); got != dest {
		t.Fatalf("paint record = %q, want %q", got, dest)
	}
}

// A clip already holds the landing name: the person's file and the source keep
// their bytes, nothing repoints, and the probe and encoder never start (the
// cancelled context would answer fail if they did).
func TestConvertKeepsTakenName(t *testing.T) {
	root := isolateRyogami(t)
	videos := filepath.Join(root, "videos")
	if err := os.MkdirAll(videos, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(videos, "clip.mkv")
	if err := os.WriteFile(src, []byte("SOURCE-CLIP"), 0o644); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(videos, "clip_"+hashPrefix(src)+".mp4")
	if err := os.WriteFile(dest, []byte("PERSON"), 0o644); err != nil {
		t.Fatal(err)
	}
	o := NewOptimizer(filepath.Join(root, "wall"), videos, nil)
	repointed := false
	o.repoint = func(string, string) { repointed = true }
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := o.convertOne(ctx, src, videoPresets["balanced"], resolutions["1080p"]); got != "skip" {
		t.Fatalf("outcome: want skip, got %q", got)
	}
	if repointed {
		t.Fatal("the state moved although nothing was converted")
	}
	if b, err := os.ReadFile(dest); err != nil || string(b) != "PERSON" {
		t.Fatalf("the kept clip changed: %q, %v", b, err)
	}
	if b, err := os.ReadFile(src); err != nil || string(b) != "SOURCE-CLIP" {
		t.Fatalf("the source clip lost its bytes: %q, %v", b, err)
	}
	if left, _ := filepath.Glob(filepath.Join(videos, ".clip_*")); len(left) != 0 {
		t.Fatalf("part file left behind: %v", left)
	}
}

// fakeOptimizeTools stands in for magick, ffmpeg and ffprobe: the converters
// write their bytes into the last argument, ffprobe answers an h264 1080p clip.
// With fail set, that one tool only ever exits 1. No real tool runs.
func fakeOptimizeTools(t *testing.T, fail string) {
	t.Helper()
	bin := t.TempDir()
	scripts := map[string]string{
		"magick":  "#!/bin/sh\nlast=\nfor a in \"$@\"; do last=\"$a\"; done\nprintf WEBP > \"$last\"\n",
		"ffmpeg":  "#!/bin/sh\nlast=\nfor a in \"$@\"; do last=\"$a\"; done\nprintf HEVC > \"$last\"\n",
		"ffprobe": "#!/bin/sh\nprintf 'h264,1920,1080\\n'\n",
	}
	if fail != "" {
		scripts[fail] = "#!/bin/sh\nexit 1\n"
	}
	for name, body := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
}

// The webp temp used to be "." + source name + ".ryogami.webp": a person's
// file or link under that name was emptied, removed or written through, and a
// long source name made the temp unnameable so the job failed.
func TestOptimizeKeepsPersonFilesOnTheOldTempName(t *testing.T) {
	for _, mode := range []string{"link", "file", "fail"} {
		t.Run(mode, func(t *testing.T) {
			root := isolateRyogami(t)
			wall := filepath.Join(root, "wall")
			if err := os.MkdirAll(wall, 0o755); err != nil {
				t.Fatal(err)
			}
			src := filepath.Join(wall, "scene.png")
			writeFilm(t, src, "PERSONSRC")
			keep := filepath.Join(wall, "keep")
			writeFilm(t, keep, "KEEP")
			old := filepath.Join(wall, ".scene.png.ryogami.webp")
			if mode == "link" {
				if err := os.Symlink(keep, old); err != nil {
					t.Fatal(err)
				}
			} else {
				writeFilm(t, old, "OTHER")
			}
			fakeOptimizeTools(t, map[string]string{"fail": "magick"}[mode])
			o := NewOptimizer(wall, filepath.Join(root, "videos"), nil)
			got := o.optimizeOne(context.Background(), src, 88, resolutions["1080p"])
			if mode == "fail" {
				if got != "fail" {
					t.Fatalf("outcome: %q", got)
				}
				if _, err := os.Stat(src); err != nil {
					t.Fatalf("the source left on a failed run: %v", err)
				}
			} else if got != "ok" {
				t.Fatalf("outcome: %q", got)
			}
			if b, err := os.ReadFile(keep); err != nil || string(b) != "KEEP" {
				t.Fatalf("the person's keep file was written through: %q, %v", b, err)
			}
			if mode == "link" {
				if fi, err := os.Lstat(old); err != nil || fi.Mode()&os.ModeSymlink == 0 {
					t.Fatalf("the person's link was removed: %v, %v", fi, err)
				}
			} else if b, err := os.ReadFile(old); err != nil || string(b) != "OTHER" {
				t.Fatalf("the person's file on the old name was touched: %q, %v", b, err)
			}
			if mode != "fail" {
				if b, err := os.ReadFile(filepath.Join(wall, "scene.webp")); err != nil || string(b) != "WEBP" {
					t.Fatalf("the webp: %q, %v", b, err)
				}
				if _, err := os.Stat(src); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("the source still names the picture: %v", err)
				}
			}
			left := folderLists(t, wall)
			want := ".scene.png.ryogami.webp keep"
			if mode == "fail" {
				want += " scene.png"
			} else {
				want += " scene.webp"
			}
			if left != want {
				t.Fatalf("left behind: %s", left)
			}
		})
	}
}

func TestOptimizeWorksOnANameNearTheLimit(t *testing.T) {
	root := isolateRyogami(t)
	wall := filepath.Join(root, "wall")
	if err := os.MkdirAll(wall, 0o755); err != nil {
		t.Fatal(err)
	}
	stem := strings.Repeat("a", 246) // a 250-byte picture name; the old temp was 263
	src := filepath.Join(wall, stem+".png")
	writeFilm(t, src, "PERSONSRC")
	fakeOptimizeTools(t, "")
	o := NewOptimizer(wall, filepath.Join(root, "videos"), nil)
	if got := o.optimizeOne(context.Background(), src, 88, resolutions["1080p"]); got != "ok" {
		t.Fatalf("outcome: %q", got)
	}
	if got := folderLists(t, wall); got != stem+".webp" {
		t.Fatalf("left behind: %s", got)
	}
}

// The convert part file used to be "." + landing name + ".part.mp4", same
// trouble: a person's link or file under that name lost out, and the name
// limit stopped long jobs.
func TestConvertKeepsPersonFilesOnTheOldPartName(t *testing.T) {
	for _, mode := range []string{"link", "file", "fail"} {
		t.Run(mode, func(t *testing.T) {
			root := isolateRyogami(t)
			videos := filepath.Join(root, "videos")
			if err := os.MkdirAll(videos, 0o755); err != nil {
				t.Fatal(err)
			}
			src := filepath.Join(videos, "clip.mkv")
			writeFilm(t, src, "PERSONSRC")
			keep := filepath.Join(videos, "keep")
			writeFilm(t, keep, "KEEP")
			land := "clip_" + hashPrefix(src) + ".mp4"
			old := filepath.Join(videos, "."+land+".part.mp4")
			if mode == "link" {
				if err := os.Symlink(keep, old); err != nil {
					t.Fatal(err)
				}
			} else {
				writeFilm(t, old, "OTHER")
			}
			fakeOptimizeTools(t, map[string]string{"fail": "ffmpeg"}[mode])
			o := NewOptimizer(filepath.Join(root, "wall"), videos, nil)
			got := o.convertOne(context.Background(), src, videoPresets["balanced"], resolutions["1080p"])
			if mode == "fail" {
				if got != "fail" {
					t.Fatalf("outcome: %q", got)
				}
				if _, err := os.Stat(src); err != nil {
					t.Fatalf("the source left on a failed run: %v", err)
				}
			} else if got != "ok" {
				t.Fatalf("outcome: %q", got)
			}
			if b, err := os.ReadFile(keep); err != nil || string(b) != "KEEP" {
				t.Fatalf("the person's keep file was written through: %q, %v", b, err)
			}
			if mode == "link" {
				if fi, err := os.Lstat(old); err != nil || fi.Mode()&os.ModeSymlink == 0 {
					t.Fatalf("the person's link was removed: %v, %v", fi, err)
				}
			} else if b, err := os.ReadFile(old); err != nil || string(b) != "OTHER" {
				t.Fatalf("the person's file on the old name was touched: %q, %v", b, err)
			}
			if mode != "fail" {
				if b, err := os.ReadFile(filepath.Join(videos, land)); err != nil || string(b) != "HEVC" {
					t.Fatalf("the landing clip: %q, %v", b, err)
				}
				if _, err := os.Stat(src); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("the source still names the clip: %v", err)
				}
			}
			left := folderLists(t, videos)
			want := "." + land + ".part.mp4"
			if mode == "fail" {
				want += " clip.mkv keep"
			} else {
				want += " " + land + " keep"
			}
			if left != want {
				t.Fatalf("left behind: %s", left)
			}
		})
	}
}

func TestConvertWorksOnANameNearTheLimit(t *testing.T) {
	root := isolateRyogami(t)
	videos := filepath.Join(root, "videos")
	if err := os.MkdirAll(videos, 0o755); err != nil {
		t.Fatal(err)
	}
	stem := strings.Repeat("b", 246) // a 250-byte clip name
	src := filepath.Join(videos, stem+".mkv")
	writeFilm(t, src, "PERSONSRC")
	fakeOptimizeTools(t, "")
	o := NewOptimizer(filepath.Join(root, "wall"), videos, nil)
	if got := o.convertOne(context.Background(), src, videoPresets["balanced"], resolutions["1080p"]); got != "ok" {
		t.Fatalf("outcome: %q", got)
	}
	want := stem[:242] + "_" + hashPrefix(src) + ".mp4"
	if got := folderLists(t, videos); got != want {
		t.Fatalf("left behind: %s want %s", got, want)
	}
}

// The cut at 242 bytes splits the 82nd three-byte letter; FAT and exFAT
// refuse such a name, so the landing name must end between letters. Two-byte
// letters like ü or ж would land on the even 242 boundary and prove nothing.
func TestConvertCutsAUnicodeNameBetweenLetters(t *testing.T) {
	root := isolateRyogami(t)
	videos := filepath.Join(root, "videos")
	if err := os.MkdirAll(videos, 0o755); err != nil {
		t.Fatal(err)
	}
	stem := strings.Repeat("\u0e01", 82) // 246-byte stem, 250-byte name
	src := filepath.Join(videos, stem+".mkv")
	writeFilm(t, src, "PERSONSRC")
	fakeOptimizeTools(t, "")
	o := NewOptimizer(filepath.Join(root, "wall"), videos, nil)
	if got := o.convertOne(context.Background(), src, videoPresets["balanced"], resolutions["1080p"]); got != "ok" {
		t.Fatalf("outcome: %q", got)
	}
	want := strings.Repeat("\u0e01", 80) + "_" + hashPrefix(src) + ".mp4" // 242 bytes is 80 whole letters
	if !utf8.ValidString(want) {
		t.Fatalf("expected name itself invalid: %q", want)
	}
	if got := folderLists(t, videos); got != want {
		t.Fatalf("left behind: %s want %s", got, want)
	}
}
