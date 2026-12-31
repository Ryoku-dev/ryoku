package main

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	wm "ryoku-wm"
)

func TestLiveFps(t *testing.T) {
	cases := []struct {
		name string
		tier string
		src  liveShape
		want string
	}{
		{"low is capped", "low", liveShape{fps: 60}, "24"},
		{"medium caps 60 to 30", "medium", liveShape{fps: 60}, "30"},
		{"24fps is never padded", "medium", liveShape{fps: 24}, "24"},
		{"high keeps 60", "high", liveShape{fps: 60}, "60"},
		{"high keeps a 30fps source at 30", "high", liveShape{fps: 30}, "30"},
		{"ntsc rates round up", "high", liveShape{fps: 59.94}, "60"},
		{"unreadable rate falls back to 30", "high", liveShape{}, "30"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := liveFps(tc.tier, tc.src); got != tc.want {
				t.Fatalf("liveFps(%q, %+v) = %q, want %q", tc.tier, tc.src, got, tc.want)
			}
		})
	}
}

func TestLiveCacheUnneeded(t *testing.T) {
	fits := liveShape{codec: "h264", pixFmt: "yuv420p", width: 1920, fps: 30}
	if !liveCacheUnneeded(fits, 2048, "30") {
		t.Fatal("a fitting h264 clip should bypass the cache")
	}
	hevc := fits
	hevc.codec = "hevc"
	if liveCacheUnneeded(hevc, 2048, "30") {
		t.Fatal("hevc should prefer an existing cache")
	}
	tenBit := fits
	tenBit.pixFmt = "yuv420p10le"
	if liveCacheUnneeded(tenBit, 2048, "30") {
		t.Fatal("10-bit should prefer an existing cache")
	}
	wide := fits
	wide.width = 3840
	if liveCacheUnneeded(wide, 2048, "30") {
		t.Fatal("a 4K clip should prefer an existing downscaled cache")
	}
	fast := fits
	fast.fps = 60
	if liveCacheUnneeded(fast, 2048, "30") {
		t.Fatal("a 60fps clip should prefer an existing capped cache")
	}
}

func TestLivewallSourceStartsFromOriginalUntilCacheExists(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	src := filepath.Join(t.TempDir(), "four-k.mp4")
	if err := os.WriteFile(src, []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}
	shape := liveShape{codec: "h264", pixFmt: "yuv420p", width: 3840, fps: 30}
	if got := livewallSource(src, shape, 1920, "30"); got != src {
		t.Fatalf("source = %q, want original %q", got, src)
	}
	out := livewallCachePath(src, shape, 1920, "30")
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, []byte("cache"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := livewallSource(src, shape, 1920, "30"); got != out {
		t.Fatalf("source = %q, want cache %q", got, out)
	}
}

func TestLivewallSourcePrefersWiderCopyOverOriginal(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	src := filepath.Join(t.TempDir(), "four-k [loop].mp4")
	if err := os.WriteFile(src, []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}
	shape := liveShape{codec: "av1", pixFmt: "yuv420p", width: 3840, fps: 60}
	write := func(capW int, fps string) string {
		out := livewallCachePath(src, shape, capW, fps)
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(out, []byte("cache"), 0o644); err != nil {
			t.Fatal(err)
		}
		return out
	}
	write(1280, "24")
	write(3840, "20")
	if got := livewallSource(src, shape, 1440, "24"); got != src {
		t.Fatalf("source = %q, want the original: nothing wide and fast enough", got)
	}
	faster := write(2560, "30")
	if got := livewallSource(src, shape, 1440, "24"); got != faster {
		t.Fatalf("source = %q, want the faster copy %q", got, faster)
	}
	write(2560, "24")
	wide := write(1920, "24")
	if got := livewallSource(src, shape, 1440, "24"); got != wide {
		t.Fatalf("source = %q, want the smallest wider copy %q", got, wide)
	}
}

func TestLiveFit(t *testing.T) {
	if got := liveFit("Contain"); got != "fit" {
		t.Fatalf("Contain = %q, want fit", got)
	}
	for _, cf := range []string{"Cover", "Fill", "ScaleDown", ""} {
		if got := liveFit(cf); got != "fill" {
			t.Fatalf("liveFit(%q) = %q, want fill", cf, got)
		}
	}
}

func fakeLiveTools(t *testing.T, marker string, exitFast bool) {
	t.Helper()
	fakeLiveToolsShape(t, marker, exitFast,
		"codec_name=h264\npix_fmt=yuv420p\nwidth=1280\nr_frame_rate=30/1\n")
}

func fakeLiveToolsShape(t *testing.T, marker string, exitFast bool, shape string) {
	t.Helper()
	dir := t.TempDir()
	player := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + marker + "\n"
	if exitFast {
		player += "exit 0\n"
	} else {
		player += "sleep 30\n"
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write("ryogami-live", player)
	write("ffprobe", "#!/bin/sh\nprintf '"+shape+"'\n")
	write("pkill", "#!/bin/sh\nexit 0\n")
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	// The seam's logical widths: DP-1 is a 2560-pixel panel at 1.25.
	seedOutputs(t, []wm.Output{
		{Name: "DP-1", Width: 2048, Scale: 1.25},
		{Name: "DP-2", Width: 1920, Scale: 1.0},
	})
}

// The seam reports logical widths. The live player decodes at the panel's
// physical pixels (logical times scale) and the upscaler compares against the
// logical width, so a 2560-pixel panel at 1.25 caps the player at 2560 and the
// upscaler at 2048.
func TestCapWidthsReadLogicalOutputs(t *testing.T) {
	seedOutputs(t, []wm.Output{
		{Name: "eDP-1", Width: 2048, Height: 1280, Scale: 1.25},
		{Name: "HDMI-A-1", Width: 1920, Height: 1080, Scale: 1},
	})
	if got := liveCapWidth("high"); got != 2560 {
		t.Errorf("liveCapWidth(high) = %d, want the panel's 2560 physical pixels", got)
	}
	if got := liveCapWidth("low"); got != 1920 {
		t.Errorf("liveCapWidth(low) = %d, want the low tier's 1920 ceiling", got)
	}
	if got := (&Upscaler{}).screenCap(); got != 2048 {
		t.Errorf("screenCap = %d, want the 2048 logical width", got)
	}
}

// seedOutputs pins the output cache so liveSlots/liveCapWidth read a known
// monitor set instead of probing a compositor the test has none of.
func seedOutputs(t *testing.T, outs []wm.Output) {
	t.Helper()
	outputs.mu.Lock()
	outputs.outs = outs
	outputs.probed = true
	outputs.mu.Unlock()
	t.Cleanup(func() {
		outputs.mu.Lock()
		outputs.outs = nil
		outputs.probed = false
		outputs.mu.Unlock()
	})
}

func readMarker(t *testing.T, marker string) []string {
	t.Helper()
	data, err := os.ReadFile(marker)
	if err != nil {
		return nil
	}
	var lines []string
	sc := bufio.NewScanner(strings.NewReader(string(data)))
	for sc.Scan() {
		if l := strings.TrimSpace(sc.Text()); l != "" {
			lines = append(lines, l)
		}
	}
	return lines
}

func waitFor(t *testing.T, cond func() bool) bool {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return cond()
}

func clip(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "clip.mp4")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestVideoPlayStartsBeforeUncachedTranscode(t *testing.T) {
	noTranscodeSettle(t)
	marker := filepath.Join(t.TempDir(), "argv")
	fakeLiveToolsShape(t, marker, false,
		"codec_name=h264\npix_fmt=yuv420p\nwidth=3840\nr_frame_rate=30/1\n")
	p := newVideoPlayer()
	defer p.Stop()
	src := clip(t)
	started := make(chan transcodeSpec, 1)
	release := make(chan struct{})
	p.transcode = func(ctx context.Context, spec transcodeSpec) error {
		started <- spec
		select {
		case <-release:
			return os.WriteFile(spec.dst, []byte("cache"), 0o644)
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	p.Play([]string{"DP-1"}, src, "fill", "medium", nil)
	if !waitFor(t, func() bool { return len(readMarker(t, marker)) == 1 }) {
		t.Fatal("player waited for the transcode")
	}
	if got := readMarker(t, marker)[0]; !strings.HasPrefix(got, src+" ") {
		t.Fatalf("first player used %q, want source %q", got, src)
	}
	var spec transcodeSpec
	select {
	case spec = <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("background transcode did not start")
	}
	if !spec.idle {
		t.Fatal("background transcode was not low priority")
	}
	cache := livewallCachePath(src,
		liveShape{codec: "h264", pixFmt: "yuv420p", width: 3840, fps: 30}, 2560, "30")
	if fileExists(cache) {
		t.Fatal("cache appeared before the transcode completed")
	}
	close(release)
	if !waitFor(t, func() bool { return fileExists(cache) }) {
		t.Fatal("completed transcode did not populate the cache")
	}
}

func TestVideoPlayStillCopiesExactWidthWhileBiggerCopyPlays(t *testing.T) {
	noTranscodeSettle(t)
	marker := filepath.Join(t.TempDir(), "argv")
	fakeLiveToolsShape(t, marker, false,
		"codec_name=av1\npix_fmt=yuv420p\nwidth=3840\nr_frame_rate=30/1\n")
	p := newVideoPlayer()
	defer p.Stop()
	src := clip(t)
	shape := liveShape{codec: "av1", pixFmt: "yuv420p", width: 3840, fps: 30}
	bigger := livewallCachePath(src, shape, 3840, "30")
	exact := livewallCachePath(src, shape, 2560, "30")
	if err := os.MkdirAll(filepath.Dir(bigger), 0o755); err != nil {
		t.Fatal(err)
	}
	// The second file is an unfinished exact copy: it must not count as one.
	for _, path := range []string{bigger, exact + ".tmp.1-1.mp4"} {
		if err := os.WriteFile(path, []byte("cache"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	specs := make(chan transcodeSpec, 2)
	p.transcode = func(ctx context.Context, spec transcodeSpec) error {
		specs <- spec
		return os.WriteFile(spec.dst, []byte("cache"), 0o644)
	}

	p.Play([]string{"DP-1"}, src, "fill", "medium", nil)
	if !waitFor(t, func() bool { return len(readMarker(t, marker)) == 1 }) {
		t.Fatal("player never spawned")
	}
	if got, want := readMarker(t, marker)[0], bigger+" 2560 fill DP-1"; got != want {
		t.Fatalf("player argv = %q, want the bigger copy %q", got, want)
	}
	select {
	case spec := <-specs:
		if spec.src != src || spec.maxWidth != 2560 || spec.fps != 30 {
			t.Fatalf("transcode = %+v, want %q at 2560 wide, 30 fps", spec, src)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the exact-width copy was never made")
	}
	if !waitFor(t, func() bool { return fileExists(exact) }) {
		t.Fatal("completed transcode did not populate the exact-width copy")
	}

	p.Play([]string{"DP-1"}, src, "fill", "medium", nil)
	if !waitFor(t, func() bool { return len(readMarker(t, marker)) == 2 }) {
		t.Fatal("second player never spawned")
	}
	if got, want := readMarker(t, marker)[1], exact+" 2560 fill DP-1"; got != want {
		t.Fatalf("next player argv = %q, want the exact copy %q", got, want)
	}
}

func TestVideoPlaySupersedesUncachedTranscode(t *testing.T) {
	noTranscodeSettle(t)
	marker := filepath.Join(t.TempDir(), "argv")
	fakeLiveToolsShape(t, marker, false,
		"codec_name=h264\npix_fmt=yuv420p\nwidth=3840\nr_frame_rate=30/1\n")
	p := newVideoPlayer()
	defer p.Stop()
	dir := t.TempDir()
	first := filepath.Join(dir, "first.mp4")
	second := filepath.Join(dir, "second.mp4")
	for _, path := range []string{first, second} {
		if err := os.WriteFile(path, []byte("video"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	started := make(chan struct{})
	cancelled := make(chan struct{})
	p.transcode = func(ctx context.Context, spec transcodeSpec) error {
		if spec.src != first {
			return os.WriteFile(spec.dst, []byte("cache"), 0o644)
		}
		close(started)
		<-ctx.Done()
		close(cancelled)
		return ctx.Err()
	}

	p.Play([]string{"DP-1"}, first, "fill", "medium", nil)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("first transcode did not start")
	}
	p.Play([]string{"DP-1"}, second, "fill", "medium", nil)
	select {
	case <-cancelled:
	case <-time.After(3 * time.Second):
		t.Fatal("superseded transcode was not cancelled")
	}
	cache := livewallCachePath(first,
		liveShape{codec: "h264", pixFmt: "yuv420p", width: 3840, fps: 30}, 2560, "30")
	if fileExists(cache) {
		t.Fatal("cancelled transcode populated the cache")
	}
}

func TestVideoPlayOnOneOutputKeepsAnotherTranscode(t *testing.T) {
	noTranscodeSettle(t)
	marker := filepath.Join(t.TempDir(), "argv")
	fakeLiveToolsShape(t, marker, false,
		"codec_name=h264\npix_fmt=yuv420p\nwidth=3840\nr_frame_rate=30/1\n")
	p := newVideoPlayer()
	defer p.Stop()
	dir := t.TempDir()
	first := filepath.Join(dir, "first.mp4")
	second := filepath.Join(dir, "second.mp4")
	for _, path := range []string{first, second} {
		if err := os.WriteFile(path, []byte("video"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	started, release := make(chan struct{}), make(chan struct{})
	result := make(chan error, 1)
	seedOutputs(t, []wm.Output{
		{Name: "DP-1", Width: 2560, Height: 1440, Scale: 1},
		{Name: "DP-2", Width: 2560, Height: 1440, Scale: 1},
	})
	p.transcode = func(ctx context.Context, spec transcodeSpec) error {
		if spec.src != first {
			return os.WriteFile(spec.dst, []byte("cache"), 0o644)
		}
		close(started)
		select {
		case <-release:
		case <-ctx.Done():
		}
		result <- ctx.Err()
		return ctx.Err()
	}

	p.Play([]string{"DP-1"}, first, "fill", "medium", nil)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("first transcode did not start")
	}
	p.Play([]string{"DP-2"}, second, "fill", "medium", nil)
	close(release)
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("another output's play cancelled the transcode: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("first transcode never finished")
	}
}

// heldTranscode makes every copy of src block until cancelled and hands each
// one's context to the test; copies of other clips finish at once.
func heldTranscode(p *videoPlayer, src string) <-chan context.Context {
	held := make(chan context.Context, 1)
	p.transcode = func(ctx context.Context, spec transcodeSpec) error {
		if spec.src != src {
			return os.WriteFile(spec.dst, []byte("cache"), 0o644)
		}
		held <- ctx
		<-ctx.Done()
		return ctx.Err()
	}
	return held
}

func startedTranscode(t *testing.T, held <-chan context.Context) context.Context {
	t.Helper()
	select {
	case ctx := <-held:
		return ctx
	case <-time.After(3 * time.Second):
		t.Fatal("transcode did not start")
		return nil
	}
}

func TestVideoStopOutputsKeepsAnotherTranscode(t *testing.T) {
	noTranscodeSettle(t)
	marker := filepath.Join(t.TempDir(), "argv")
	fakeLiveToolsShape(t, marker, false,
		"codec_name=h264\npix_fmt=yuv420p\nwidth=3840\nr_frame_rate=30/1\n")
	p := newVideoPlayer()
	defer p.Stop()
	first, second := clip(t), clip(t)
	held := heldTranscode(p, first)
	seedOutputs(t, []wm.Output{{Name: "DP-1", Width: 2048, Scale: 1.25}, {Name: "DP-2", Width: 1920, Scale: 1}})

	p.Play([]string{"DP-1"}, first, "fill", "medium", nil)
	ctx := startedTranscode(t, held)
	p.Play([]string{"DP-2"}, second, "fill", "medium", nil)

	p.StopOutputs([]string{"DP-2"})
	if err := ctx.Err(); err != nil {
		t.Fatalf("stopping another output cancelled the transcode: %v", err)
	}
	p.StopOutputs([]string{"DP-1"})
	if ctx.Err() == nil {
		t.Fatal("stopping its own output left the transcode running")
	}
}

func TestVideoStopOutputsDropsUnpluggedOutputFromTranscode(t *testing.T) {
	noTranscodeSettle(t)
	marker := filepath.Join(t.TempDir(), "argv")
	fakeLiveToolsShape(t, marker, false,
		"codec_name=h264\npix_fmt=yuv420p\nwidth=3840\nr_frame_rate=30/1\n")
	p := newVideoPlayer()
	defer p.Stop()
	first := clip(t)
	held := heldTranscode(p, first)
	two := []wm.Output{{Name: "DP-1", Width: 2048, Scale: 1.25}, {Name: "DP-2", Width: 1920, Scale: 1}}
	seedOutputs(t, two)

	p.Play([]string{"DP-2"}, first, "fill", "medium", nil)
	ctx := startedTranscode(t, held)
	seedOutputs(t, two[:1])
	p.StopOutputs([]string{"DP-1"})
	if ctx.Err() == nil {
		t.Fatal("the copy for an unplugged output was left running")
	}
}

func TestVideoPlayDropsUnpluggedOutputFromTranscode(t *testing.T) {
	two := []wm.Output{{Name: "DP-1", Width: 2048, Scale: 1.25}, {Name: "DP-2", Width: 1920, Scale: 1}}
	cases := []struct {
		name      string
		connected []wm.Output
		cancelled bool
	}{
		{"still plugged keeps the copy", two, false},
		{"unplugged cancels the copy", two[:1], true},
		{"unreadable monitor list keeps the copy", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			noTranscodeSettle(t)
			marker := filepath.Join(t.TempDir(), "argv")
			fakeLiveToolsShape(t, marker, false,
				"codec_name=h264\npix_fmt=yuv420p\nwidth=3840\nr_frame_rate=30/1\n")
			p := newVideoPlayer()
			defer p.Stop()
			first, second := clip(t), clip(t)
			held := heldTranscode(p, first)

			p.Play([]string{"DP-1", "DP-2"}, first, "fill", "medium", nil)
			ctx := startedTranscode(t, held)
			seedOutputs(t, tc.connected)
			p.Play([]string{"DP-1"}, second, "fill", "medium", nil)
			if got := ctx.Err() != nil; got != tc.cancelled {
				t.Fatalf("copy cancelled = %v, want %v", got, tc.cancelled)
			}
		})
	}
}

func TestVideoPlayExplicitOutputs(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "argv")
	fakeLiveTools(t, marker, false)
	p := newVideoPlayer()
	defer p.Stop()
	c := clip(t)

	p.Play([]string{"DP-1", "DP-2"}, c, "fill", "medium", nil)
	if !waitFor(t, func() bool { return len(readMarker(t, marker)) == 2 }) {
		t.Fatalf("players did not spawn: %q", readMarker(t, marker))
	}
	// The two players write their argv markers concurrently, so the file order
	// is not the spawn order; compare as a set.
	got := readMarker(t, marker)
	sort.Strings(got)
	// A 1280-wide direct-playable clip: no transcode, source path verbatim,
	// medium cap resolved from the fake monitors' physical width (2048 logical
	// at 1.25 is a 2560-pixel panel; the player decodes at panel pixels).
	want := []string{c + " 2560 fill DP-1", c + " 2560 fill DP-2"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("spawn argv[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	if !p.Playing() {
		t.Fatal("Playing() = false with live players")
	}
	path, outs := p.Current()
	if path != c || len(outs) != 2 {
		t.Fatalf("Current() = %q %q", path, outs)
	}
}

func TestVideoPlayReplacesOnlyTargetOutput(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "argv")
	fakeLiveTools(t, marker, false)
	p := newVideoPlayer()
	defer p.Stop()
	first := clip(t)
	second := clip(t)

	p.Play([]string{"DP-1"}, first, "fill", "medium", nil)
	p.Play([]string{"DP-2"}, first, "fill", "medium", nil)
	if !waitFor(t, func() bool { return len(readMarker(t, marker)) == 2 }) {
		t.Fatalf("initial players did not spawn: %q", readMarker(t, marker))
	}
	p.Play([]string{"DP-1"}, second, "fill", "medium", nil)
	if !waitFor(t, func() bool { return len(readMarker(t, marker)) == 3 }) {
		t.Fatalf("replacement player did not spawn: %q", readMarker(t, marker))
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.procs["DP-1"] == nil || p.procs["DP-1"].file != second {
		t.Fatalf("DP-1 player = %+v, want replacement %q", p.procs["DP-1"], second)
	}
	if p.procs["DP-2"] == nil || p.procs["DP-2"].file != first {
		t.Fatalf("DP-2 player = %+v, want original %q", p.procs["DP-2"], first)
	}
}

func TestVideoPlayBroadcastSpansMonitors(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "argv")
	fakeLiveTools(t, marker, false)
	p := newVideoPlayer()
	defer p.Stop()
	c := clip(t)

	p.Play(nil, c, "fit", "medium", nil)
	if !waitFor(t, func() bool { return len(readMarker(t, marker)) == 2 }) {
		t.Fatalf("broadcast did not span both monitors: %q", readMarker(t, marker))
	}
	got := readMarker(t, marker)
	sort.Strings(got)
	want := []string{c + " 2560 fit DP-1", c + " 2560 fit DP-2"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("spawn argv[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	_, outs := p.Current()
	if len(outs) != 1 || outs[0] != "*" {
		t.Fatalf("Current outputs = %q, want [*]", outs)
	}
}

func TestVideoStopEndsPlayback(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "argv")
	fakeLiveTools(t, marker, false)
	p := newVideoPlayer()
	c := clip(t)

	p.Play([]string{"DP-1"}, c, "fill", "medium", nil)
	if !waitFor(t, func() bool { return p.Playing() }) {
		t.Fatal("player never spawned")
	}
	p.Stop()
	if !waitFor(t, func() bool { return !p.Playing() }) {
		t.Fatal("Stop left players tracked")
	}
	if path, outs := p.Current(); path != "" || len(outs) != 0 {
		t.Fatalf("Current after Stop = %q %q", path, outs)
	}
}

func TestVideoStopCancelsInFlightLaunch(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "argv")
	fakeLiveTools(t, marker, false)
	dir := t.TempDir()
	// A stalling ffprobe holds Play inside the async prepare stage.
	if err := os.WriteFile(filepath.Join(dir, "ffprobe"),
		[]byte("#!/bin/sh\nsleep 0.4\nprintf 'codec_name=h264\\npix_fmt=yuv420p\\nwidth=1280\\nr_frame_rate=30/1\\n'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	p := newVideoPlayer()
	defer p.Stop()
	c := clip(t)

	p.Play([]string{"DP-1"}, c, "fill", "medium", nil)
	p.Stop() // switch away before the probe lands
	time.Sleep(700 * time.Millisecond)
	if lines := readMarker(t, marker); len(lines) != 0 {
		t.Fatalf("stale generation spawned a player: %q", lines)
	}
}

func TestVideoCrashIsUntracked(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "argv")
	fakeLiveTools(t, marker, true) // player exits immediately
	p := newVideoPlayer()
	defer p.Stop()
	c := clip(t)

	p.Play([]string{"DP-1"}, c, "fill", "medium", nil)
	if !waitFor(t, func() bool { return len(readMarker(t, marker)) == 1 }) {
		t.Fatal("player never spawned")
	}
	if !waitFor(t, func() bool { return !p.Playing() }) {
		t.Fatal("crashed player still tracked")
	}
}

func TestVideoReadyHandshake(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "argv")
	fakeLiveTools(t, marker, false)
	dir := t.TempDir()
	// A player that paints (READY), lives briefly, then dies.
	body := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + marker + "\necho READY\nsleep 0.3\nexit 1\n"
	if err := os.WriteFile(filepath.Join(dir, "ryogami-live"), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	p := newVideoPlayer()
	defer p.Stop()

	flips := make(chan bool, 4)
	p.Play([]string{"DP-1"}, clip(t), "fill", "medium", func(l bool) { flips <- l })
	select {
	case l := <-flips:
		if !l {
			t.Fatal("first flip = false, want true on READY")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("READY never yielded the painter")
	}
	select {
	case l := <-flips:
		if l {
			t.Fatal("second flip = true, want false when the player dies")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("player death never brought the still back")
	}
}

func noTranscodeSettle(t *testing.T) {
	old := liveTranscodeSettle
	liveTranscodeSettle = 0
	t.Cleanup(func() { liveTranscodeSettle = old })
}
