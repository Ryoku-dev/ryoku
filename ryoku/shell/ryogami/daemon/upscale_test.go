package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// mockUpscaler builds an Upscaler whose exec seam is fully faked, so the branch
// logic runs with no external binary present.
func mockUpscaler(t *testing.T, lookOK map[string]bool, runOut func(name string, args ...string) (string, error)) *Upscaler {
	t.Helper()
	return &Upscaler{
		stateDir: t.TempDir(),
		lookPath: func(name string) (string, error) {
			if lookOK[name] {
				return "/usr/bin/" + name, nil
			}
			return "", fmt.Errorf("not found: %s", name)
		},
		runOut: func(_ context.Context, _ time.Duration, name string, args ...string) ([]byte, error) {
			s, err := runOut(name, args...)
			return []byte(s), err
		},
	}
}

func argsHave(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

func TestNormalizeUpscaleKind(t *testing.T) {
	cases := []struct {
		kind, input, want string
	}{
		{"", "a.png", upscaleKindImage},
		{"", "a.jpg", upscaleKindImage},
		{"", "clip.mp4", upscaleKindVideo},
		{"", "clip.WEBM", upscaleKindVideo},
		{"", "clip.mkv", upscaleKindVideo},
		{"", "clip.mov", upscaleKindVideo},
		{"image", "clip.mp4", upscaleKindImage}, // explicit wins over the extension
		{"video", "a.png", upscaleKindVideo},
		{"bogus", "a.png", "bogus"}, // passed through so Start can reject it
	}
	for _, c := range cases {
		if got := normalizeUpscaleKind(c.kind, c.input); got != c.want {
			t.Fatalf("normalizeUpscaleKind(%q,%q)=%q want %q", c.kind, c.input, got, c.want)
		}
	}
}

func TestUpscaleArgBuilders(t *testing.T) {
	w := buildWaifu2xArgs("in.png", "out.png", 2, 1)
	want := []string{"-i", "in.png", "-o", "out.png", "-s", "2", "-n", "2", "-g", "1", "-m", waifu2xModel}
	if !reflect.DeepEqual(w, want) {
		t.Fatalf("waifu2x args:\n got %v\nwant %v", w, want)
	}
	// scale is a parameter, not the hardcoded 2.
	if got := buildWaifu2xArgs("d/in", "d/out", 4, 0); !argsHave(got, "4") || !argsHave(got, "d/in") {
		t.Fatalf("waifu2x scale/dir not applied: %v", got)
	}

	ex := buildExtractArgs("clip.mp4", "d/in/%08d.png")
	wantEx := []string{"-y", "-i", "clip.mp4", "-qscale:v", "1", "-qmin", "1", "-qmax", "1", "-fps_mode", "passthrough", "d/in/%08d.png"}
	if !reflect.DeepEqual(ex, wantEx) {
		t.Fatalf("extract args:\n got %v\nwant %v", ex, wantEx)
	}

	as, err := buildAssembleArgs(codecSet{"libx264": true}, "d/out/%08d.png", "clip.mp4", "final.mp4", "30/1", 1920)
	if err != nil {
		t.Fatal(err)
	}
	wantAs := []string{"-y", "-framerate", "30/1", "-i", "d/out/%08d.png", "-i", "clip.mp4", "-map", "0:v:0", "-map", "1:a:0?", "-c:a", "copy", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-movflags", "+faststart", "final.mp4"}
	if !reflect.DeepEqual(as, wantAs) {
		t.Fatalf("assemble args:\n got %v\nwant %v", as, wantAs)
	}
}

// The extract the way the daemon really runs it, on a real film of uneven frame
// times: a person's clip is not metronomic, and every frame of it must come out
// exactly once. Only a machine without ffmpeg skips this.
func TestExtractRealFilmOnceEach(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "vfr.mp4")
	// Five frames at ten a second joined to four at four a second: the frame
	// times cannot be even across the join. mpeg4 would demand a coarser
	// timebase than this gives it, so the fixture encodes as H.264.
	mk := exec.Command("ffmpeg", "-y", "-v", "error",
		"-f", "lavfi", "-i", "testsrc=size=64x64:rate=10:duration=0.5",
		"-f", "lavfi", "-i", "testsrc=size=64x64:rate=4:duration=1",
		"-filter_complex", "[0:v]settb=AVTB[a];[1:v]settb=AVTB[b];[a][b]concat=n=2:v=1",
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "30", "-pix_fmt", "yuv420p", src)
	if out, err := mk.CombinedOutput(); err != nil {
		t.Fatalf("cannot make the film: %v\n%s", err, out)
	}
	pout, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v:0",
		"-count_frames", "-show_entries", "stream=nb_read_frames", "-of", "csv=p=0", src).Output()
	if err != nil {
		t.Fatalf("cannot count the film: %v", err)
	}
	want, err := strconv.Atoi(strings.TrimSpace(string(pout)))
	if err != nil || want < 6 {
		t.Fatalf("the film should hold at least six frames, ffprobe says %q", strings.TrimSpace(string(pout)))
	}
	// Guard the fixture: if the gaps are all one size nothing is being tested.
	tout, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v:0",
		"-show_entries", "frame=best_effort_timestamp_time", "-of", "csv=p=0", src).Output()
	if err != nil {
		t.Fatalf("cannot read the frame times: %v", err)
	}
	var times []float64
	for _, line := range strings.Fields(string(tout)) {
		v, err := strconv.ParseFloat(line, 64)
		if err != nil {
			t.Fatalf("frame time %q: %v", line, err)
		}
		times = append(times, v)
	}
	if len(times) != want {
		t.Fatalf("ffprobe counted %d frames but timed %d", want, len(times))
	}
	uneven := false
	for i := 2; i < len(times); i++ {
		if math.Abs((times[i]-times[i-1])-(times[1]-times[0])) > 1e-6 {
			uneven = true
		}
	}
	if !uneven {
		t.Fatal("the film came out metronomic; the fixture needs work")
	}
	frames := filepath.Join(dir, "in")
	if err := os.MkdirAll(frames, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("ffmpeg", buildExtractArgs(src, filepath.Join(frames, "%08d.png"))...).CombinedOutput(); err != nil {
		t.Fatalf("the extract failed: %v\n%s", err, out)
	}
	if got := countPNGs(frames); got != want {
		t.Fatalf("the film has %d frames, the extract holds %d", want, got)
	}
}

func TestWaifu2xOrderList(t *testing.T) {
	// discrete first, then the last-good pref, then all indices, de-duplicated.
	if got := waifu2xOrderList("2", "1"); !reflect.DeepEqual(got, []int{2, 1, 0, 3}) {
		t.Fatalf("order with disc+pref: %v", got)
	}
	// no discrete/pref: the plain 0..3 sweep.
	if got := waifu2xOrderList("", ""); !reflect.DeepEqual(got, []int{0, 1, 2, 3}) {
		t.Fatalf("order bare: %v", got)
	}
	// junk indices are dropped.
	if got := waifu2xOrderList("9", "x"); !reflect.DeepEqual(got, []int{0, 1, 2, 3}) {
		t.Fatalf("order with junk: %v", got)
	}
}

func TestParseDiscreteGPU(t *testing.T) {
	// dGPU at index 1, integrated iGPU at 0 -> pick 1.
	banner := "[0 AMD Radeon Graphics (RADV PHOENIX)]\n[1 NVIDIA GeForce RTX 4060]\n"
	if got := parseDiscreteGPU(banner); got != "1" {
		t.Fatalf("discrete pick: got %q want 1", got)
	}
	// only an integrated GPU -> none.
	if got := parseDiscreteGPU("[0 Intel Iris Xe Graphics]"); got != "" {
		t.Fatalf("integrated-only should yield no discrete, got %q", got)
	}
	// no banner at all.
	if got := parseDiscreteGPU("waifu2x-ncnn-vulkan usage..."); got != "" {
		t.Fatalf("no banner should yield no discrete, got %q", got)
	}
}

func TestUpscaleVerdictShape(t *testing.T) {
	v := upscaleVerdict("sharp", "image", 2400, 2160, "", "")
	if v["result"] != "sharp" || v["kind"] != "image" || v["px"] != 2400 || v["cap"] != 2160 {
		t.Fatalf("verdict core wrong: %v", v)
	}
	if _, has := v["out"]; has {
		t.Fatalf("empty out should be omitted: %v", v)
	}
	if _, has := v["why"]; has {
		t.Fatalf("empty why should be omitted: %v", v)
	}
	done := upscaleVerdict("done", "video", 0, 0, "/x/clip.mp4", "")
	if done["out"] != "/x/clip.mp4" {
		t.Fatalf("out not carried: %v", done)
	}
	fail := upscaleVerdict("error", "video", 0, 0, "", "gpu")
	if fail["why"] != "gpu" {
		t.Fatalf("why not carried: %v", fail)
	}
}

func TestUpscaleStatusShape(t *testing.T) {
	u := NewUpscaler(t.TempDir(), nil)
	st := u.Status()
	for _, k := range []string{"running", "phase", "progress", "total", "file", "kind", "verdict"} {
		if _, ok := st[k]; !ok {
			t.Fatalf("status missing key %q: %v", k, st)
		}
	}
	if st["running"] != false {
		t.Fatalf("fresh job should not be running: %v", st["running"])
	}
	if st["progress"] != 0 || st["total"] != 0 {
		t.Fatalf("fresh counters should be zero: %v", st)
	}
	// A fresh job carries no verdict; on the wire that is JSON null.
	if b, _ := json.Marshal(st); !strings.Contains(string(b), `"verdict":null`) {
		t.Fatalf("fresh verdict should marshal to null: %s", b)
	}
}

func TestUpscaleStartRejects(t *testing.T) {
	u := NewUpscaler(t.TempDir(), nil)

	if err := u.Start("", "", defaultUpscaleScale); err == nil {
		t.Fatal("empty input should error")
	}
	if err := u.Start("a.png", "bogus", defaultUpscaleScale); err == nil {
		t.Fatal("unknown kind should error")
	}

	// A concurrent run is refused; setting running directly avoids spawning exec.
	u.mu.Lock()
	u.job.running = true
	u.mu.Unlock()
	if err := u.Start("a.png", "image", defaultUpscaleScale); err == nil {
		t.Fatal("second concurrent run should be rejected")
	}
}

// The early-exit branches of the enhance paths must resolve to the right verdict
// without any binary, driven entirely through the mocked exec seam.
func TestEnhanceImageBranches(t *testing.T) {
	ctx := context.Background()

	// unreadable source -> error/read.
	u := mockUpscaler(t, map[string]bool{"waifu2x-ncnn-vulkan": true}, func(name string, args ...string) (string, error) {
		return "0", nil // identify %h -> 0
	})
	if v := u.enhanceImage(ctx, "x.png", 2); v["result"] != "error" || v["why"] != "read" {
		t.Fatalf("unreadable: %v", v)
	}

	// already 4K -> sharp, no tool needed.
	u = mockUpscaler(t, map[string]bool{}, func(name string, args ...string) (string, error) {
		return "2160", nil
	})
	if v := u.enhanceImage(ctx, "x.png", 2); v["result"] != "sharp" || v["px"] != 2160 || v["cap"] != waifu2xImageSharpCap {
		t.Fatalf("sharp: %v", v)
	}

	// enhanceable but no waifu2x installed -> unsupported.
	u = mockUpscaler(t, map[string]bool{}, func(name string, args ...string) (string, error) {
		return "1080", nil
	})
	if v := u.enhanceImage(ctx, "x.png", 2); v["result"] != "unsupported" {
		t.Fatalf("unsupported: %v", v)
	}
}

func TestEnhanceVideoBranches(t *testing.T) {
	ctx := context.Background()

	// ffmpeg missing -> error/tools.
	u := mockUpscaler(t, map[string]bool{}, func(name string, args ...string) (string, error) {
		return "", fmt.Errorf("unexpected %s", name)
	})
	if v := u.enhanceVideo(ctx, "clip.mp4", 2, ""); v["result"] != "error" || v["why"] != "tools" {
		t.Fatalf("tools: %v", v)
	}

	// ffmpeg present, waifu2x missing -> unsupported.
	u = mockUpscaler(t, map[string]bool{"ffmpeg": true}, func(name string, args ...string) (string, error) {
		return "", fmt.Errorf("unexpected %s", name)
	})
	if v := u.enhanceVideo(ctx, "clip.mp4", 2, ""); v["result"] != "unsupported" {
		t.Fatalf("unsupported: %v", v)
	}

	// both present, source already at/over the screen cap -> sharp. No compositor,
	// so the cap falls back to 1920; a 3000px-wide clip clears it.
	seedOutputs(t, nil)
	u = mockUpscaler(t, map[string]bool{"ffmpeg": true, "waifu2x-ncnn-vulkan": true}, func(name string, args ...string) (string, error) {
		switch name {
		case "ffprobe":
			if argsHave(args, "stream=width") {
				return "3000", nil
			}
			return "", nil
		}
		return "", fmt.Errorf("unexpected %s", name)
	})
	v := u.enhanceVideo(ctx, "clip.mp4", 2, "")
	if v["result"] != "sharp" || v["px"] != 3000 || v["cap"] != 1920 {
		t.Fatalf("sharp: %v", v)
	}
}

// ---- whole runs, with shell stand-ins for ffmpeg and waifu2x ----------------

// fakeTools puts stand-ins for ffmpeg and waifu2x-ncnn-vulkan on PATH: the
// extract leaves three frames, the GPU pass copies them over, the assemble writes
// a film whose bytes are FILM. No real tool runs and no GPU is touched.
func fakeTools(t *testing.T) {
	t.Helper()
	bin := t.TempDir()
	scripts := map[string]string{
		"ffmpeg": `#!/bin/sh
last=
for a in "$@"; do last="$a"; done
case " $* " in
*" -encoders "*) printf ' VFS..D libx264 x264\n';;
*" -decoders "*) printf ' VFS..D h264 H.264\n';;
*" -fps_mode "*)
	d=${last%/*}
	n=1
	while [ $n -le 3 ]; do printf FRAME > "$d/0000000$n.png"; n=$((n+1)); done;;
*) printf FILM > "$last";;
esac
`,
		"waifu2x-ncnn-vulkan": `#!/bin/sh
in=
out=
prev=
for a in "$@"; do
	case "$prev" in
	-i) in="$a";;
	-o) out="$a";;
	esac
	prev="$a"
done
if [ -d "$in" ]; then
	for p in "$in"/*.png; do printf SHARP > "$out/${p##*/}"; done
else
	printf SHARP > "$out"
fi
`,
	}
	for name, body := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
}

// clipProbes answers every probe of a 1280x720 clip: under the fallback 1920 cap,
// so a run goes on to sharpen it, and bright enough to pass the sanity check.
func clipProbes(name string, args ...string) (string, error) {
	switch name {
	case "ffprobe":
		switch {
		case argsHave(args, "stream=width"):
			return "1280", nil
		case argsHave(args, "r_frame_rate"):
			return "30/1", nil
		}
		return "0", nil
	case "identify":
		if argsHave(args, "%h") {
			return "720", nil
		}
		return "0.5", nil
	}
	return "", nil
}

// runVideo drives one clip all the way through enhanceVideo with the stand-ins.
func runVideo(t *testing.T, src string) map[string]interface{} {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	if !hasEncoder("libx264") && !hasEncoder("libopenh264") {
		t.Skip("ffmpeg has no CPU H.264 encoder")
	}
	fakeTools(t)
	seedOutputs(t, nil)
	u := mockUpscaler(t, map[string]bool{"ffmpeg": true, "waifu2x-ncnn-vulkan": true}, clipProbes)
	return u.enhanceVideo(context.Background(), src, 2, "")
}

func writeFilm(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func filmBytes(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", filepath.Base(path), err)
	}
	return string(b)
}

// folderLists dir's entries in order, so a run that must clean up after itself is
// checked in one line.
func folderLists(t *testing.T, dir string) string {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(ents))
	for _, e := range ents {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return strings.Join(names, " ")
}

func TestEnhanceVideoFreeName(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "clip.mkv")
	writeFilm(t, src, "PERSON")
	v := runVideo(t, src)
	out := filepath.Join(dir, "clip.mp4")
	if v["result"] != "done" || v["out"] != out {
		t.Fatalf("verdict: %v", v)
	}
	if got := filmBytes(t, out); got != "FILM" {
		t.Fatalf("published film holds %q", got)
	}
	if got := folderLists(t, dir); got != "clip.mkv clip.mp4" {
		t.Fatalf("left behind: %s", got)
	}
}

func TestEnhanceVideoSkipsAnotherFilm(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "clip.mkv")
	writeFilm(t, src, "PERSON")
	taken := filepath.Join(dir, "clip.mp4")
	writeFilm(t, taken, "OTHER")
	v := runVideo(t, src)
	out := filepath.Join(dir, "clip-2.mp4")
	if v["result"] != "done" || v["out"] != out {
		t.Fatalf("verdict: %v", v)
	}
	if got := filmBytes(t, taken); got != "OTHER" {
		t.Fatalf("the other film now holds %q", got)
	}
	if got := folderLists(t, dir); got != "clip-2.mp4 clip.mkv clip.mp4" {
		t.Fatalf("left behind: %s", got)
	}
}

func TestEnhanceVideoSkipsTheClipItSharpened(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "own.mp4")
	writeFilm(t, src, "PERSON")
	v := runVideo(t, src)
	out := filepath.Join(dir, "own-2.mp4")
	if v["result"] != "done" || v["out"] != out {
		t.Fatalf("verdict: %v", v)
	}
	if got := filmBytes(t, src); got != "PERSON" {
		t.Fatalf("the clip that was sharpened now holds %q", got)
	}
}

func TestEnhanceVideoSkipsANameThatIsALink(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.mkv")
	writeFilm(t, src, "PERSON")
	keep := filepath.Join(dir, "keep.mp4")
	writeFilm(t, keep, "PERSON")
	link := filepath.Join(dir, "a.mp4")
	if err := os.Symlink("keep.mp4", link); err != nil {
		t.Fatal(err)
	}
	v := runVideo(t, src)
	out := filepath.Join(dir, "a-2.mp4")
	if v["result"] != "done" || v["out"] != out {
		t.Fatalf("verdict: %v", v)
	}
	if got := filmBytes(t, keep); got != "PERSON" {
		t.Fatalf("the film behind the link now holds %q", got)
	}
	if tgt, err := os.Readlink(link); err != nil || tgt != "keep.mp4" {
		t.Fatalf("the link a.mp4 now points at %q (err %v)", tgt, err)
	}
}

func TestEnhanceVideoCountsPastTakenNames(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "clip.mkv")
	writeFilm(t, src, "PERSON")
	for _, n := range []string{"clip.mp4", "clip-2.mp4"} {
		writeFilm(t, filepath.Join(dir, n), "OTHER")
	}
	v := runVideo(t, src)
	if v["result"] != "done" || v["out"] != filepath.Join(dir, "clip-3.mp4") {
		t.Fatalf("verdict: %v", v)
	}
}

func TestEnhanceVideoStopsCounting(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "clip.mkv")
	writeFilm(t, src, "PERSON")
	// clip.mp4 plus clip-2 ... clip-clipNameTries: every name on the ladder is taken.
	writeFilm(t, filepath.Join(dir, "clip.mp4"), "OTHER")
	for n := 2; n <= clipNameTries; n++ {
		writeFilm(t, filepath.Join(dir, fmt.Sprintf("clip-%d.mp4", n)), "OTHER")
	}
	v := runVideo(t, src)
	if v["result"] != "error" || v["why"] != "io" {
		t.Fatalf("verdict: %v", v)
	}
	if got := filmBytes(t, filepath.Join(dir, "clip.mp4")); got != "OTHER" {
		t.Fatalf("the first film now holds %q", got)
	}
	if strings.Contains(folderLists(t, dir), "ryogami") {
		t.Fatalf("left behind: %s", folderLists(t, dir))
	}
}

// A directory as the finished film: the copy opens it, dies reading it, and leaves
// the hidden temp behind unless the failure path clears it.
func TestPublishClipLeavesNothingOnABrokenCopy(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "clip.mkv")
	writeFilm(t, src, "PERSON")
	broken := filepath.Join(dir, "broken")
	if err := os.Mkdir(broken, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := publishClip(broken, src); got != "" {
		t.Fatalf("published to %q", got)
	}
	if got := folderLists(t, dir); got != "broken clip.mkv" {
		t.Fatalf("left behind: %s", got)
	}
}

// The name the old code gave its temp file could belong to the person: a link or
// a file of theirs. The run must publish beside it and touch neither of them.
func TestPublishClipLeavesTheOldHiddenNameAlone(t *testing.T) {
	film := filepath.Join(t.TempDir(), "final.mp4")
	writeFilm(t, film, "FILM")
	hidden := ".clip.mkv.ryogami.mp4"

	dir := t.TempDir()
	src := filepath.Join(dir, "clip.mkv")
	writeFilm(t, src, "PERSON")
	keep := filepath.Join(dir, "keep.mp4")
	writeFilm(t, keep, "KEEP")
	ghost := filepath.Join(dir, hidden)
	if err := os.Symlink("keep.mp4", ghost); err != nil {
		t.Fatal(err)
	}
	if got := publishClip(film, src); got != filepath.Join(dir, "clip.mp4") {
		t.Fatalf("published to %q", got)
	}
	if got := filmBytes(t, filepath.Join(dir, "clip.mp4")); got != "FILM" {
		t.Fatalf("published film holds %q", got)
	}
	if fi, err := os.Lstat(filepath.Join(dir, "clip.mp4")); err != nil || !fi.Mode().IsRegular() {
		t.Fatalf("clip.mp4 is not an ordinary file (err %v)", err)
	}
	if got := filmBytes(t, keep); got != "KEEP" {
		t.Fatalf("the film behind the link now holds %q", got)
	}
	if tgt, err := os.Readlink(ghost); err != nil || tgt != "keep.mp4" {
		t.Fatalf("the link now points at %q (err %v)", tgt, err)
	}
	if got := folderLists(t, dir); got != ".clip.mkv.ryogami.mp4 clip.mkv clip.mp4 keep.mp4" {
		t.Fatalf("left behind: %s", got)
	}

	dir = t.TempDir()
	src = filepath.Join(dir, "clip.mkv")
	writeFilm(t, src, "PERSON")
	theirs := filepath.Join(dir, hidden)
	writeFilm(t, theirs, "THEIRS")
	if got := publishClip(film, src); got != filepath.Join(dir, "clip.mp4") {
		t.Fatalf("published to %q", got)
	}
	if got := filmBytes(t, theirs); got != "THEIRS" {
		t.Fatalf("the person's file now holds %q", got)
	}
	if got := folderLists(t, dir); got != ".clip.mkv.ryogami.mp4 clip.mkv clip.mp4" {
		t.Fatalf("left behind: %s", got)
	}
}

// The old temp name was the clip's whole name with hidden ends, so a clip named
// near the 255-byte limit could not publish at all. The result must fit on its own.
func TestPublishClipPublishesNearTheNameLimit(t *testing.T) {
	film := filepath.Join(t.TempDir(), "final.mp4")
	writeFilm(t, film, "FILM")
	for _, n := range []int{244, 254} {
		dir := t.TempDir()
		stem := strings.Repeat("a", n-len(".mkv"))
		src := filepath.Join(dir, stem+".mkv")
		writeFilm(t, src, "PERSON")
		target := filepath.Join(dir, stem+".mp4")
		if got := publishClip(film, src); got != target {
			t.Fatalf("%d-byte name: published to %q", n, got)
		}
		if b := filmBytes(t, target); b != "FILM" {
			t.Fatalf("%d-byte name: published film holds %q", n, b)
		}
		fi, err := os.Stat(target)
		if err != nil || fi.Mode().Perm() != 0o644 {
			t.Fatalf("%d-byte name: mode %v (err %v)", n, fi.Mode(), err)
		}
		if list := folderLists(t, dir); list != filepath.Base(src)+" "+filepath.Base(target) {
			t.Fatalf("%d-byte name: left behind: %s", n, list)
		}
	}
}

// A taken name costs the look, not the copy. The film here is a pipe nobody
// writes to: any run that reaches the copy hangs on the open. All 50 names are
// held, so the count must pass every one of them without touching the film.
func TestPublishClipTakenNamesCostNoCopy(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "clip.mkv")
	writeFilm(t, src, "PERSON")
	writeFilm(t, filepath.Join(dir, "clip.mp4"), "OTHER")
	for n := 2; n <= clipNameTries; n++ {
		writeFilm(t, filepath.Join(dir, fmt.Sprintf("clip-%d.mp4", n)), "OTHER")
	}
	film := filepath.Join(t.TempDir(), "final.mp4")
	if err := syscall.Mkfifo(film, 0o600); err != nil {
		t.Skipf("no fifos here: %v", err)
	}
	done := make(chan string, 1)
	go func() { done <- publishClip(film, src) }()
	select {
	case got := <-done:
		if got != "" {
			t.Fatalf("published to %q with every name taken", got)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("a taken name sent the run to the copy: it waits on a pipe no one writes")
	}
}

// A disk that refuses the claim must end the count at once: re-copying a
// gigabyte film onto the same full disk fifty times fixes nothing. The child
// holds fresh user and mount namespaces, where an unprivileged user can mount
// a tmpfs with room for exactly the root, the source and the hidden temp, so
// the claim asks for a fourth file slot and the kernel answers ENOSPC.
func TestPublishClipFailureStopsAtOnce(t *testing.T) {
	if os.Getenv("RYOGAMI_FULLDISK_CHILD") == "1" {
		fullDiskDrive(t)
		return
	}
	self, err := os.Executable()
	if err != nil {
		t.Skipf("cannot find the test binary: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, self, "-test.run", "^TestPublishClipFailureStopsAtOnce$", "-test.v")
	cmd.Env = append(os.Environ(), "RYOGAMI_FULLDISK_CHILD=1")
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
	if ctx.Err() == context.DeadlineExceeded {
		t.Fatalf("the child kept re-copying onto the full disk past its limit:\n%s", out)
	}
	if err != nil {
		t.Fatalf("full-disk child failed: %v\n%s", err, out)
	}
	if firstLineWith(string(out), "--- PASS") == "" {
		t.Fatalf("the child body never ran: %s", out)
	}
}

// fullDiskDrive (child process): the copy lands, the claim is refused. The film
// is a pipe with two writers, so a run that copies a second time blocks on the
// pipe after the writers run out and the child never reports -- the parent's
// timeout is what fails it. Only the first copy can finish inside the limit.
func fullDiskDrive(t *testing.T) {
	root := isolateRyogami(t)
	mp := filepath.Join(root, "full")
	if err := os.MkdirAll(mp, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mount("tmpfs", mp, "tmpfs", 0, "nr_inodes=3"); err != nil {
		t.Skipf("the kernel refuses the tmpfs mount: %v", err)
	}
	t.Cleanup(func() { _ = syscall.Unmount(mp, 0) })
	src := filepath.Join(mp, "clip.mkv")
	writeFilm(t, src, "PERSON")
	film := filepath.Join(root, "final.mp4")
	if err := syscall.Mkfifo(film, 0o600); err != nil {
		t.Skipf("no fifos here: %v", err)
	}
	go func() {
		for n := 0; n < 2; n++ {
			w, err := os.OpenFile(film, os.O_WRONLY, 0)
			if err != nil {
				return
			}
			_, _ = w.WriteString("FILM")
			_ = w.Close()
		}
	}()
	if got := publishClip(film, src); got != "" {
		t.Fatalf("a refusing disk published to %q", got)
	}
	if got := folderLists(t, mp); got != "clip.mkv" {
		t.Fatalf("left behind: %s", got)
	}
}

// Two writable folders on different filesystems, so a run can be made to cross one.
// /dev/shm is its own device on most Linux boxes even where /tmp is tmpfs too.
func twoDevices(t *testing.T) (string, string) {
	t.Helper()
	first, firstDev := "", uint64(0)
	for _, d := range []string{os.TempDir(), "/tmp", "/var/tmp", "/dev/shm"} {
		fi, err := os.Stat(d)
		if err != nil {
			continue
		}
		st, ok := fi.Sys().(*syscall.Stat_t)
		if !ok {
			continue
		}
		if first == "" {
			first, firstDev = d, st.Dev
		} else if st.Dev != firstDev {
			return first, d
		}
	}
	t.Skip("no two writable folders on different filesystems here")
	return "", ""
}

// The film is copied beside its name before the claim: a claim is a rename, and a
// rename cannot cross a filesystem, so a temp left in the work folder would never
// reach the name at all.
func TestEnhanceVideoAcrossFilesystems(t *testing.T) {
	workDir, clipDir := twoDevices(t)
	dir, err := os.MkdirTemp(clipDir, "ryogami-fs-")
	if err != nil {
		t.Skip("cannot write there: " + err.Error())
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	src := filepath.Join(dir, "clip.mkv")
	writeFilm(t, src, "PERSON")
	t.Setenv("TMPDIR", workDir)
	v := runVideo(t, src)
	out := filepath.Join(dir, "clip.mp4")
	if v["result"] != "done" || v["out"] != out {
		t.Fatalf("verdict: %v", v)
	}
	if got := filmBytes(t, out); got != "FILM" {
		t.Fatalf("published film holds %q", got)
	}
	if got := folderLists(t, dir); got != "clip.mkv clip.mp4" {
		t.Fatalf("left behind: %s", got)
	}
}

func TestEnhanceVideoUnwritableFolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "clip.mkv")
	writeFilm(t, src, "PERSON")
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	v := runVideo(t, src)
	if v["result"] != "error" || v["why"] != "io" {
		t.Fatalf("verdict: %v", v)
	}
	if got := folderLists(t, dir); got != "clip.mkv" {
		t.Fatalf("left behind: %s", got)
	}
}

func TestEnhanceImageKeepsAForeignUpFile(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "art.png")
	writeFilm(t, f, "PERSON")
	foreign := f + ".up.png"
	writeFilm(t, foreign, "OTHER")
	fakeTools(t)
	seedOutputs(t, nil)
	u := mockUpscaler(t, map[string]bool{"waifu2x-ncnn-vulkan": true}, clipProbes)
	v := u.enhanceImage(context.Background(), f, 2)
	if v["result"] != "done" || v["out"] != f {
		t.Fatalf("verdict: %v", v)
	}
	if got := filmBytes(t, foreign); got != "OTHER" {
		t.Fatalf("the person's .up file now holds %q", got)
	}
	if got := filmBytes(t, f); got != "SHARP" {
		t.Fatalf("the picture now holds %q", got)
	}
	if got := folderLists(t, dir); got != "art.png art.png.up.png" {
		t.Fatalf("left behind: %s", got)
	}
}

func TestParseFrameRate(t *testing.T) {
	cases := map[string]float64{"30/1": 30, "60000/1001": 60000.0 / 1001.0, "25": 25, "0/0": 0, "": 0, "junk": 0}
	for in, want := range cases {
		if got := parseFrameRate(in); got != want {
			t.Fatalf("parseFrameRate(%q)=%v want %v", in, got, want)
		}
	}
}

// The hidden temp file used to be named "." + source name + ".ryogami.png": a
// person's file or link under that name was emptied, removed or written
// through, and a long source name made the temp unnameable so the job failed.
// The cure is a random short name of our own (ryogamiTemp).
func TestEnhanceImageKeepsPersonFilesOnTheOldTempName(t *testing.T) {
	for _, mode := range []string{"link", "file"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			keep := filepath.Join(dir, "keep")
			writeFilm(t, keep, "KEEP")
			f := filepath.Join(dir, "art.png")
			writeFilm(t, f, "PERSON")
			old := filepath.Join(dir, ".art.png.ryogami.png")
			if mode == "link" {
				if err := os.Symlink(keep, old); err != nil {
					t.Fatal(err)
				}
			} else {
				writeFilm(t, old, "OTHER")
			}
			fakeTools(t)
			u := mockUpscaler(t, map[string]bool{"waifu2x-ncnn-vulkan": true}, clipProbes)
			v := u.enhanceImage(context.Background(), f, 2)
			if v["result"] != "done" {
				t.Fatalf("verdict: %v", v)
			}
			if got := filmBytes(t, keep); got != "KEEP" {
				t.Fatalf("the person's keep file now holds %q", got)
			}
			if mode == "link" {
				if fi, err := os.Lstat(old); err != nil || fi.Mode()&os.ModeSymlink == 0 {
					t.Fatalf("the person's link was removed: %v, %v", fi, err)
				}
			} else if got := filmBytes(t, old); got != "OTHER" {
				t.Fatalf("the person's file on the old name now holds %q", got)
			}
			if got := filmBytes(t, f); got != "SHARP" {
				t.Fatalf("the picture now holds %q", got)
			}
			if got := folderLists(t, dir); got != ".art.png.ryogami.png art.png keep" {
				t.Fatalf("left behind: %s", got)
			}
		})
	}
}

func TestEnhanceImageWorksOnANameNearTheLimit(t *testing.T) {
	dir := t.TempDir()
	name := strings.Repeat("a", 246) + ".png" // 250 bytes; the old hidden name was 264
	f := filepath.Join(dir, name)
	writeFilm(t, f, "PERSON")
	fakeTools(t)
	u := mockUpscaler(t, map[string]bool{"waifu2x-ncnn-vulkan": true}, clipProbes)
	v := u.enhanceImage(context.Background(), f, 2)
	if v["result"] != "done" {
		t.Fatalf("verdict: %v", v)
	}
	if got := filmBytes(t, f); got != "SHARP" {
		t.Fatalf("the picture now holds %q", got)
	}
	if got := folderLists(t, dir); got != name {
		t.Fatalf("left behind: %s", got)
	}
}

func TestEnhanceImageFailureHidesNothingAndKeepsThePerson(t *testing.T) {
	dir := t.TempDir()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "waifu2x-ncnn-vulkan"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	f := filepath.Join(dir, "art.png")
	writeFilm(t, f, "PERSON")
	old := filepath.Join(dir, ".art.png.ryogami.png")
	writeFilm(t, old, "OTHER")
	u := mockUpscaler(t, map[string]bool{"waifu2x-ncnn-vulkan": true}, clipProbes)
	v := u.enhanceImage(context.Background(), f, 2)
	if v["result"] != "error" || v["why"] != "gpu" {
		t.Fatalf("verdict: %v", v)
	}
	if got := filmBytes(t, old); got != "OTHER" {
		t.Fatalf("the person's file on the old name is gone: %q", got)
	}
	if got := filmBytes(t, f); got != "PERSON" {
		t.Fatalf("the picture changed on a failed run: %q", got)
	}
	if got := folderLists(t, dir); got != ".art.png.ryogami.png art.png" {
		t.Fatalf("left behind: %s", got)
	}
}

// A GPU that dies after writing a whole picture must not have it accepted as
// the next GPU's result: the temp is emptied between attempts, not renamed in
// from a dead run.
func TestEnhanceImageNeverTakesOneGPUsPictureForTheNext(t *testing.T) {
	dir := t.TempDir()
	bin := t.TempDir()
	mark := filepath.Join(bin, "first-call-seen")
	script := "#!/bin/sh\n" +
		"out=\nprev=\nfor a in \"$@\"; do\n" +
		"\tif [ \"$prev\" = -o ]; then out=\"$a\"; fi\n" +
		"\tprev=\"$a\"\n" +
		"done\n" +
		"if [ ! -e " + mark + " ]; then : > " + mark + "; printf SHARP > \"$out\"; exit 1; fi\n" +
		"exit 0\n"
	if err := os.WriteFile(filepath.Join(bin, "waifu2x-ncnn-vulkan"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	f := filepath.Join(dir, "art.png")
	writeFilm(t, f, "PERSON")
	u := mockUpscaler(t, map[string]bool{"waifu2x-ncnn-vulkan": true}, clipProbes)
	v := u.enhanceImage(context.Background(), f, 2)
	if v["result"] != "error" {
		t.Fatalf("the dead GPU's picture was taken for the next one's: %v", v)
	}
	if got := filmBytes(t, f); got != "PERSON" {
		t.Fatalf("the picture now holds %q", got)
	}
	if got := folderLists(t, dir); got != "art.png" {
		t.Fatalf("left behind: %s", got)
	}
}
