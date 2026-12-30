package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

func init() {
	registerAvailability("videoOptimize", func(*daemon) bool {
		return hasEncoder("libx265")
	})
}

// A listed hardware HEVC encoder is not enough: Fedora advertises VA-API and
// QSV encoders even when the installed driver rejects HEVC at runtime.
func videoOptimizeAvailable(encoders codecSet) bool {
	return hasEncoderIn(encoders, "libx265")
}

func videoOptimizeUnavailableError() error {
	return errors.New("Video optimisation is unavailable because this system's ffmpeg has no libx265 encoder")
}

// Optimizer runs the two batch media pipelines the picker drives: re-encoding
// wallpaper images to webp (optimize) and transcoding videos to HEVC/mp4
// (convert). It is a faithful port of the Rust daemon's wall/optimize module,
// minus the sqlite bookkeeping that daemon never grew: eligibility here is
// purely by extension (already-webp images fall out of the image scan) plus the
// runtime codec probe that lets an already-HEVC video be skipped.
type Optimizer struct {
	wallDir  string
	videoDir string
	emit     func(event string, data map[string]interface{})
	repoint  func(oldPath, newPath string)
	scans    sync.Locker // the daemon's scan lock, held across a swap

	mu   sync.Mutex
	jobs map[string]*jobState
}

// jobState tracks one in-flight (or last-finished) run. It mirrors the Rust
// BatchJobState counters; cancel tears down the run's context so an in-flight
// magick/ffmpeg is killed too.
type jobState struct {
	running     bool
	progress    int
	total       int
	currentFile string
	succeeded   int
	skipped     int
	failed      int
	cancel      context.CancelFunc
}

const (
	kindOptimize = "optimize"
	kindConvert  = "convert"
)

// Per-command ceilings. magick on a single image is quick; a full HEVC encode
// of a 4K clip is not, so the convert budget is generous. Both derive from the
// run's cancel context, so optimize.cancel/video_convert.cancel kill the child.
const (
	imageCmdTimeout = 180 * time.Second
	gifCmdTimeout   = 10 * time.Minute
	videoCmdTimeout = 60 * time.Minute
	probeCmdTimeout = 30 * time.Second
)

var imageOptimizeExts = []string{"png", "jpg", "jpeg", "gif"}
var videoConvertExts = []string{"mp4", "webm", "mkv", "avi", "mov"}

type imagePreset struct{ quality int }

var imagePresets = map[string]imagePreset{
	"light":    {quality: 82},
	"balanced": {quality: 88},
	"quality":  {quality: 94},
}

type videoPreset struct {
	crf     int
	maxrate string
	bufsize string
}

var videoPresets = map[string]videoPreset{
	"light":    {crf: 28, maxrate: "6M", bufsize: "12M"},
	"balanced": {crf: 26, maxrate: "10M", bufsize: "20M"},
	"quality":  {crf: 23, maxrate: "16M", bufsize: "32M"},
}

type resolution struct{ maxW, maxH int }

var resolutions = map[string]resolution{
	"1080p": {maxW: 1920, maxH: 1080},
	"2k":    {maxW: 2560, maxH: 1440},
	"4k":    {maxW: 3840, maxH: 2160},
}

// NewOptimizer wires the two source directories and the event sink. Main hands
// the result into the RPC switch.
func NewOptimizer(wallDir, videoDir string, emit func(event string, data map[string]interface{})) *Optimizer {
	return &Optimizer{
		wallDir:  wallDir,
		videoDir: videoDir,
		emit:     emit,
		jobs: map[string]*jobState{
			kindOptimize: {},
			kindConvert:  {},
		},
	}
}

func (o *Optimizer) setDirs(wall, video string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.wallDir, o.videoDir = wall, video
}

// Start validates the request, refuses a second concurrent run of the same
// kind, then launches the pipeline in the background (mirroring the Rust
// dispatcher's tokio::spawn). The RPC returns {started:true} on a nil error.
// A nil files list processes the whole source directory.
func (o *Optimizer) Start(kind, preset, resolutionKey string, files []string) error {
	res, ok := resolutions[resolutionKey]
	if !ok {
		return fmt.Errorf("unknown resolution: %s", resolutionKey)
	}
	switch kind {
	case kindOptimize:
		if _, ok := imagePresets[preset]; !ok {
			return fmt.Errorf("unknown preset: %s", preset)
		}
	case kindConvert:
		if _, ok := videoPresets[preset]; !ok {
			return fmt.Errorf("unknown preset: %s", preset)
		}
		if !videoOptimizeAvailable(ffmpegCodecs().encoders) {
			return videoOptimizeUnavailableError()
		}
	default:
		return fmt.Errorf("unknown kind: %s", kind)
	}

	o.mu.Lock()
	js := o.jobs[kind]
	if js.running {
		o.mu.Unlock()
		return errors.New("already running")
	}
	ctx, cancel := context.WithCancel(context.Background())
	*js = jobState{running: true, cancel: cancel}
	o.mu.Unlock()

	go o.run(ctx, kind, preset, res, files)
	return nil
}

// Cancel signals a running job to stop; a cancelled run still emits its
// finished event with the tally of what it managed to do.
func (o *Optimizer) Cancel(kind string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if js, ok := o.jobs[kind]; ok && js.cancel != nil {
		js.cancel()
	}
}

// Status snapshots the counters for the given kind. The success key is named
// "optimized" for images and "converted" for videos, matching the picker's
// per-service parse.
func (o *Optimizer) Status(kind string) map[string]interface{} {
	o.mu.Lock()
	defer o.mu.Unlock()
	js, ok := o.jobs[kind]
	if !ok {
		js = &jobState{}
	}
	return statusPayload(kind, js)
}

func (o *Optimizer) run(ctx context.Context, kind, preset string, res resolution, files []string) {
	if files == nil {
		o.mu.Lock()
		wall, video := o.wallDir, o.videoDir
		o.mu.Unlock()
		if kind == kindOptimize {
			files = scanDirByExt(wall, imageOptimizeExts)
		} else {
			files = scanDirByExt(video, videoConvertExts)
		}
	}

	o.mu.Lock()
	js := o.jobs[kind]
	js.total = len(files)
	o.emitProgress(kind, js)
	o.mu.Unlock()

	if len(files) == 0 {
		o.finish(kind)
		return
	}

	for _, src := range files {
		if ctx.Err() != nil {
			break
		}

		o.mu.Lock()
		js.currentFile = filepath.Base(src)
		o.mu.Unlock()

		var outcome string
		if kind == kindOptimize {
			outcome = o.optimizeOne(ctx, src, imagePresets[preset].quality, res)
		} else {
			outcome = o.convertOne(ctx, src, videoPresets[preset], res)
		}

		o.mu.Lock()
		switch outcome {
		case "ok":
			js.succeeded++
		case "skip":
			js.skipped++
		default:
			js.failed++
		}
		js.progress++
		o.emitProgress(kind, js)
		o.mu.Unlock()
	}

	o.finish(kind)
}

func (o *Optimizer) finish(kind string) {
	o.mu.Lock()
	js := o.jobs[kind]
	js.running = false
	js.currentFile = ""
	o.emitFinished(kind, js)
	o.mu.Unlock()
}

// variables so a test can act like a drive that knows neither
var (
	renameNoreplace = renameat2Noreplace
	linkPath        = os.Link
)

// fails with EEXIST when new is taken, old kernels say ENOSYS and most FUSE or NFS drives EINVAL
func renameat2Noreplace(old, new string) error {
	var nr uintptr
	switch runtime.GOARCH {
	case "amd64":
		nr = 316
	case "arm64":
		nr = 276
	default:
		return syscall.ENOSYS
	}
	o, err := syscall.BytePtrFromString(old)
	if err != nil {
		return err
	}
	n, err := syscall.BytePtrFromString(new)
	if err != nil {
		return err
	}
	const renameNoreplaceFlag = 1
	// ^99 is AT_FDCWD (-100), syscall does not export it
	const atFDCWD = ^uintptr(99)
	_, _, errno := syscall.Syscall6(nr, atFDCWD, uintptr(unsafe.Pointer(o)),
		atFDCWD, uintptr(unsafe.Pointer(n)), renameNoreplaceFlag, 0)
	if errno != 0 {
		return errno
	}
	return nil
}

// publishFile never replaces a file it did not make. The claim at the end can still leave an
// empty file when a kill hits right there, but some network drives know nothing better.
func publishFile(tmp, final string) string {
	if f, err := os.Open(tmp); err == nil {
		err = f.Sync()
		f.Close()
		if err != nil {
			os.Remove(tmp)
			return "fail"
		}
	}
	err := renameNoreplace(tmp, final)
	for errors.Is(err, syscall.EINTR) { // os.Rename does this on its own
		err = renameNoreplace(tmp, final)
	}
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, syscall.EEXIST):
		os.Remove(tmp)
		return "skip"
	case errors.Is(err, syscall.EINVAL), errors.Is(err, syscall.ENOSYS), errors.Is(err, syscall.EOPNOTSUPP):
		// this drive does not know it, try a link
	default:
		os.Remove(tmp)
		return "fail"
	}
	switch err := linkPath(tmp, final); {
	case err == nil:
		os.Remove(tmp)
		return "ok"
	case errors.Is(err, syscall.EEXIST):
		os.Remove(tmp)
		return "skip"
	default:
		// network drives refuse links with all kinds of errors, so still try the claim
	}
	claim, err := os.OpenFile(final, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		os.Remove(tmp)
		if os.IsExist(err) {
			return "skip"
		}
		return "fail"
	}
	claim.Close()
	if err := os.Rename(tmp, final); err != nil {
		os.Remove(final)
		os.Remove(tmp)
		return "fail"
	}
	return "ok"
}

// holdScans waits out a running scan: it would store what it read before the
// swap over what repoint moved, and the favourite goes with it.
func (o *Optimizer) holdScans() (release func()) {
	if o.scans == nil {
		return func() {}
	}
	o.scans.Lock()
	return o.scans.Unlock
}

// optimizeOne re-encodes one image to webp beside the source and moves the
// original to the trash, as skwd does. Static images go through magick; animated
// gifs through ffmpeg's libwebp_anim, exactly as the Rust pipeline split.
func (o *Optimizer) optimizeOne(ctx context.Context, src string, quality int, res resolution) string {
	stem := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	dir := filepath.Dir(src)
	final := filepath.Join(dir, stem+".webp")
	// A name another picture already holds is left alone, encoder never started.
	if _, err := os.Lstat(final); err == nil {
		return "skip"
	}
	// Hidden, so the scanners skip it, and named by luck rather than by the
	// source, so nothing the person made can ever stand in its place.
	tmp, release, err := ryogamiTemp(dir, "webp")
	if err != nil {
		return "fail"
	}
	defer release()

	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(src), "."))
	if ext == "gif" {
		err = runCmd(ctx, gifCmdTimeout, "ffmpeg", buildGifArgs(src, tmp, quality, res)...)
	} else {
		err = runCmd(ctx, imageCmdTimeout, "magick", buildMagickArgs(src, tmp, quality, res)...)
	}
	if err != nil {
		os.Remove(tmp)
		return "fail"
	}

	// The original leaves last. Until the trash takes it, the saved state
	// already names the webp, and both files are on disk, so an interrupt or a
	// refused trash never leaves the wallpaper pointing at a missing file.
	defer o.holdScans()()
	if outcome := publishFile(tmp, final); outcome != "ok" {
		return outcome
	}
	if o.repoint != nil {
		o.repoint(src, final)
	}
	if err := trashOriginal(src); err != nil {
		return "fail"
	}
	return "ok"
}

// convertOne probes the source; a clip that is already HEVC and within the
// target resolution is skipped. Otherwise it transcodes to HEVC/mp4 beside the
// source under a hash-suffixed name, moves the saved state onto it, and only
// then removes the original.
func (o *Optimizer) convertOne(ctx context.Context, src string, p videoPreset, res resolution) string {
	stem := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	dir := filepath.Dir(src)
	if len(stem) > 242 {
		// the hash-suffixed landing name has to fit the limit too; cut between
		// letters, because FAT and exFAT refuse a name split inside one
		stem = strings.ToValidUTF8(stem[:242], "")
	}
	destName := fmt.Sprintf("%s_%s.mp4", stem, hashPrefix(src))
	final := filepath.Join(dir, destName)
	// A clip already holding the landing name is left alone, probe and all.
	if _, err := os.Lstat(final); err == nil {
		return "skip"
	}
	codec, w, h, err := probeVideo(ctx, src)
	if err != nil {
		return "fail"
	}
	if codec == "hevc" && w <= res.maxW && h <= res.maxH {
		return "skip"
	}

	// The part file is ours alone: a random hidden name, and ffmpeg's -y writes
	// into the file that already exists.
	tmp, release, err := ryogamiTemp(dir, "mp4")
	if err != nil {
		return "fail"
	}
	defer release()

	if err := runCmd(ctx, videoCmdTimeout, "ffmpeg", buildConvertArgs(src, tmp, p, res)...); err != nil {
		os.Remove(tmp)
		return "fail"
	}
	// The source is deleted, not trashed, so the state moves onto the new clip
	// while both files exist, and the claim never lands on a foreign file.
	defer o.holdScans()()
	if outcome := publishFile(tmp, final); outcome != "ok" {
		return outcome
	}
	if o.repoint != nil {
		o.repoint(src, final)
	}
	os.Remove(src)
	return "ok"
}

func buildMagickArgs(src, dest string, quality int, res resolution) []string {
	return []string{
		"-limit", "memory", "512MiB", "-limit", "map", "1GiB",
		src, "-resize", fmt.Sprintf("%dx%d>", res.maxW, res.maxH),
		"-quality", strconv.Itoa(quality), dest,
	}
}

func buildGifArgs(src, dest string, quality int, res resolution) []string {
	vf := fmt.Sprintf("scale=min(%d\\,iw):min(%d\\,ih):force_original_aspect_ratio=decrease", res.maxW, res.maxH)
	return []string{
		"-y", "-i", src, "-vf", vf, "-c:v", "libwebp_anim",
		"-quality", strconv.Itoa(quality), "-loop", "0", "-an", dest,
	}
}

func buildConvertArgs(src, dest string, p videoPreset, res resolution) []string {
	vf := fmt.Sprintf("scale=min(%d\\,iw):min(%d\\,ih):force_original_aspect_ratio=decrease:force_divisible_by=2", res.maxW, res.maxH)
	return []string{
		"-y", "-i", src, "-c:v", "libx265", "-preset", "medium", "-crf", strconv.Itoa(p.crf),
		"-maxrate", p.maxrate, "-bufsize", p.bufsize, "-vf", vf, "-an", "-movflags", "+faststart",
		"-tag:v", "hvc1", dest,
	}
}

func probeVideo(ctx context.Context, path string) (string, int, int, error) {
	cctx, cancel := context.WithTimeout(ctx, probeCmdTimeout)
	defer cancel()
	out, err := exec.CommandContext(cctx, "ffprobe",
		"-v", "quiet", "-select_streams", "v:0", "-show_entries",
		"stream=codec_name,width,height", "-of", "csv=p=0", path).Output()
	if err != nil {
		return "", 0, 0, err
	}
	codec, w, h := parseFfprobeCSV(string(out))
	return codec, w, h, nil
}

func parseFfprobeCSV(text string) (string, int, int) {
	parts := strings.Split(strings.TrimSpace(text), ",")
	codec := ""
	if len(parts) > 0 {
		codec = parts[0]
	}
	w, h := 0, 0
	if len(parts) > 1 {
		w, _ = strconv.Atoi(strings.TrimSpace(parts[1]))
	}
	if len(parts) > 2 {
		h, _ = strconv.Atoi(strings.TrimSpace(parts[2]))
	}
	return codec, w, h
}

func runCmd(ctx context.Context, timeout time.Duration, name string, args ...string) error {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, name, args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// scanDirByExt lists the immediate files of dir whose lowercased extension is
// in exts, sorted, mirroring the Rust util::scan_dir_by_ext.
func scanDirByExt(dir string, exts []string) []string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(e.Name()), "."))
		for _, want := range exts {
			if ext == want {
				out = append(out, filepath.Join(dir, e.Name()))
				break
			}
		}
	}
	sort.Strings(out)
	return out
}

// hashPrefix is the Rust util::hash_prefix: an 8-hex FNV-ish rolling hash used
// to make converted filenames collision-resistant against the source path.
func hashPrefix(s string) string {
	var h uint64
	for _, b := range []byte(s) {
		h = h*31 + uint64(b)
	}
	return fmt.Sprintf("%08x", h&0xFFFFFFFF)
}

func (o *Optimizer) emitProgress(kind string, js *jobState) {
	if o.emit == nil {
		return
	}
	if kind == kindOptimize {
		o.emit("ryogami.wall.optimize.progress", statusPayload(kind, js))
	} else {
		o.emit("ryogami.wall.convert.progress", statusPayload(kind, js))
	}
}

func (o *Optimizer) emitFinished(kind string, js *jobState) {
	if o.emit == nil {
		return
	}
	successKey := "optimized"
	event := "ryogami.wall.optimize.finished"
	if kind == kindConvert {
		successKey = "converted"
		event = "ryogami.wall.convert.finished"
	}
	o.emit(event, map[string]interface{}{
		successKey: js.succeeded,
		"skipped":  js.skipped,
		"failed":   js.failed,
	})
}

func statusPayload(kind string, js *jobState) map[string]interface{} {
	successKey := "optimized"
	if kind == kindConvert {
		successKey = "converted"
	}
	return map[string]interface{}{
		"running":     js.running,
		"progress":    js.progress,
		"total":       js.total,
		"currentFile": js.currentFile,
		successKey:    js.succeeded,
		"skipped":     js.skipped,
		"failed":      js.failed,
	}
}
