package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A worker that ends must not lose its last word: the daemon reaps it only
// after the stdout reader saw the verdict. And a video job's frame folder,
// made by the daemon, must not outlive the job, even when SIGKILL skipped the
// worker's own cleanup.

func waitUntil(d time.Duration, f func() bool) bool {
	deadline := time.Now().Add(d)
	for {
		if f() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func fakeWorkerScript(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "worker.sh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	old := workerBinaryPath
	workerBinaryPath = func() (string, error) { return path, nil }
	t.Cleanup(func() { workerBinaryPath = old })
	return path
}

func TestWorkerVerdictsAllArrive(t *testing.T) {
	fakeWorkerScript(t, `echo '{"event":"progress","data":{"phase":"enhance","progress":1,"total":2}}'
echo '{"event":"progress","data":{"phase":"assemble","progress":2,"total":2}}'
echo '{"verdict":{"result":"done","kind":"image","out":"/tmp/x.png"}}'`)
	runVerdictLoop(t, 80, "workers")
}

// The grace is for a tool that outlives the worker, counted from the worker's
// exit: a job that runs past it (real ones last minutes) must still get its
// verdict through. Counted from the start, the pipe closed 20 ms in.
func TestVerdictSurvivesAJobLongerThanTheGrace(t *testing.T) {
	old := workerPipeGrace
	workerPipeGrace = 20 * time.Millisecond
	t.Cleanup(func() { workerPipeGrace = old })
	fakeWorkerScript(t, `sleep 0.1
echo '{"verdict":{"result":"done","kind":"image","out":"/tmp/x.png"}}'`)
	runVerdictLoop(t, 100, "workers of a job past the grace")
}

// runVerdictLoop spawns n workers one after another and fails if any of them
// lost its verdict; the lost count is in the failure message.
func runVerdictLoop(t *testing.T, n int, what string) {
	t.Helper()
	lost := 0
	for i := 0; i < n; i++ {
		wp, err := spawnWorkerProcess(upscaleSpec{Input: "a.png", Kind: "image", Scale: 2})
		if err != nil {
			t.Fatal(err)
		}
		saw := make(chan bool, 1)
		go func() {
			hit := false
			for ev := range wp.events {
				if ev.Verdict != nil {
					hit = true
				}
			}
			saw <- hit
		}()
		<-wp.done
		if !<-saw {
			lost++
		}
		wp.kill()
	}
	if lost != 0 {
		t.Fatalf("%d of %d %s lost their verdict", lost, n, what)
	}
}

// A tool spawned by the worker can outlive it and still hold stdout open. The
// daemon must not wait for the reader forever, and a stop must not either.

func TestWorkerJobEndsWhileAToolHoldsStdout(t *testing.T) {
	fakeWorkerScript(t, `sleep 30 &
echo '{"verdict":{"result":"done","kind":"image","out":"/tmp/x.png"}}'`)
	old := workerPipeGrace
	workerPipeGrace = 200 * time.Millisecond
	t.Cleanup(func() { workerPipeGrace = old })
	wp, err := spawnWorkerProcess(upscaleSpec{Input: "a.png", Kind: "image", Scale: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(wp.kill)
	select {
	case <-wp.done:
	case <-time.After(5 * time.Second):
		t.Fatal("the job hung on the stdout a tool still holds")
	}
	saw := false
	for ev := range wp.events {
		if ev.Verdict != nil {
			saw = true
		}
	}
	if !saw {
		t.Fatal("the verdict was lost while waiting out the tool")
	}
}

func TestStoppedWorkerEndsWithStdoutHolder(t *testing.T) {
	fakeWorkerScript(t, `sleep 30 &
echo holding
sleep 30`)
	wp, err := spawnWorkerProcess(upscaleSpec{Input: "a.png", Kind: "video", Scale: 2})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	wp.kill()
	select {
	case <-wp.done:
	case <-time.After(3 * time.Second):
		t.Fatal("stop never ended the worker's job")
	}
}

func videoFakeBin(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	files := map[string]string{
		"ffmpeg": `#!/bin/sh
# Stand-in ffmpeg keyed off the input file name: extract fills the frame
# dir and marks it; the slow and failing names stop or fail that stage.
case " $* " in
*" -encoders "*) printf ' VFS..D libx264 x264\n'; exit 0;;
*" -decoders "*) printf ' VFS..D h264 H.264\n'; exit 0;;
esac
for a in "$@"; do case "$a" in *-fps_mode) extract=1;; esac; done
if [ -n "$extract" ]; then
	pat=""; prev=""; src=""
	for a in "$@"; do
		case "$a" in *%08d.png) pat="$a";; esac
		[ "$prev" = "-i" ] && src="$a"
		prev="$a"
	done
	d=$(dirname "$pat")
	i=1
	while [ $i -le 3 ]; do printf PNG > "$d/0000000$i.png"; i=$((i+1)); done
	printf '%s\n' "$src" > "$d/.src"
	case "$src" in
		*stopextract*) sleep 30;;
		*slowfinish*) sleep 2;;
		*failextract*) rm -f "$d"/0000000*.png; exit 1;;
	esac
	exit 0
fi
prev=""; n=0; orig=""; last=""
for a in "$@"; do
	if [ "$prev" = "-i" ]; then n=$((n+1)); [ $n -eq 2 ] && orig="$a"; fi
	last="$a"
	prev="$a"
done
case "$orig" in
	*stopassemble*) sleep 30;;
	*failassemble*) exit 1;;
esac
printf FILM > "$last"
`,
		"waifu2x-ncnn-vulkan": `#!/bin/sh
# Stand-in waifu2x: dir mode sharpens a marked extract and honours the
# stage markers; file mode is the GPU probe and prints a banner.
i=""; o=""; prev=""
for a in "$@"; do
	case "$prev" in -i) i="$a";; -o) o="$a";; esac
	prev="$a"
done
if [ -d "$i" ]; then
	src=$(cat "$i/.src" 2>/dev/null)
	case "$src" in *failenhance*) exit 1;; esac
	mkdir -p "$o"
	for p in "$i"/0000000*.png; do cp "$p" "$o/$(basename "$p")"; done
	case "$src" in
		*stopenhance*) sleep 30;;
		*slowfinish*) sleep 2;;
	esac
	exit 0
fi
printf SHARP > "$o"
echo '[0 AMD Radeon RX 7800 XT]' >&2
`,
		"identify": "#!/bin/sh\necho 0.5\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return bin
}

func startVideoJob(t *testing.T, videos, stage string) *Upscaler {
	t.Helper()
	u := NewUpscaler(filepath.Join(t.TempDir(), "state"), func(ev string, data map[string]interface{}) {})
	src := filepath.Join(videos, stage+".mp4")
	if err := os.WriteFile(src, []byte("FILM"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := u.Start(src, "video", 2); err != nil {
		t.Fatal(err)
	}
	return u
}

// videoRoot gives one run its videos dir and stand-in tools; the PATH edit
// carries into the worker child the daemon spawns.
func videoRoot(t *testing.T) string {
	t.Helper()
	root := isolateRyogami(t)
	videos := filepath.Join(root, "videos")
	if err := os.MkdirAll(videos, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", videoFakeBin(t)+":"+os.Getenv("PATH"))
	return videos
}

func jobFilesUnchanged(t *testing.T, videos, stage string) {
	t.Helper()
	names := []string{"keep.bin", stage + ".mp4"}
	sort.Strings(names)
	if got := folderLists(t, videos); got != strings.Join(names, " ") {
		t.Fatalf("the person's files changed: %s", got)
	}
	b, err := os.ReadFile(filepath.Join(videos, stage+".mp4"))
	if err != nil || string(b) != "FILM" {
		t.Fatalf("the person's film was overwritten: %v", err)
	}
}

func jobWork(u *Upscaler) string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.job.work
}

func TestStoppedVideoStageLeavesNoFrameFolder(t *testing.T) {
	for _, stage := range []string{"stopextract", "stopenhance", "stopassemble"} {
		t.Run(stage, func(t *testing.T) {
			videos := videoRoot(t)
			keep := filepath.Join(videos, "keep.bin")
			if err := os.WriteFile(keep, []byte("KEEP"), 0o644); err != nil {
				t.Fatal(err)
			}
			u := startVideoJob(t, videos, stage)
			if !waitUntil(20*time.Second, func() bool {
				ph, _ := u.Status()["phase"].(string)
				return ph == stage[len("stop"):]
			}) {
				t.Fatalf("never reached the %s stage: %v", stage, u.Status())
			}
			// The frames must live in the folder the daemon handed over, or the
			// cleanup below guards nothing the worker really made. The phase is
			// visible the moment the folder is ours; the frames land a breath
			// later, under load.
			if !waitUntil(10*time.Second, func() bool {
				return countPNGs(filepath.Join(jobWork(u), "in")) > 0
			}) {
				t.Fatal("the worker did not use the frame folder it was given")
			}
			u.Cancel()
			if !waitUntil(20*time.Second, func() bool { r, _ := u.Status()["running"].(bool); return !r }) {
				t.Fatal("the job never settled after the stop")
			}
			wd := jobWork(u)
			if wd == "" {
				t.Fatal("the job recorded no frame folder")
			}
			if !waitUntil(10*time.Second, func() bool { _, err := os.Stat(wd); return err != nil }) {
				t.Fatalf("the frame folder is still there: %s", wd)
			}
			jobFilesUnchanged(t, videos, stage)
		})
	}
}

func TestFailedVideoStageLeavesNoFrameFolder(t *testing.T) {
	for _, stage := range []string{"failextract", "failenhance", "failassemble"} {
		t.Run(stage, func(t *testing.T) {
			videos := videoRoot(t)
			keep := filepath.Join(videos, "keep.bin")
			if err := os.WriteFile(keep, []byte("KEEP"), 0o644); err != nil {
				t.Fatal(err)
			}
			u := startVideoJob(t, videos, stage)
			if !waitUntil(30*time.Second, func() bool { r, _ := u.Status()["running"].(bool); return !r }) {
				t.Fatalf("the job never settled: %v", u.Status())
			}
			verdict, _ := u.Status()["verdict"].(map[string]interface{})
			if verdict["result"] != "error" {
				t.Fatalf("verdict = %v, want an error", verdict)
			}
			wd := jobWork(u)
			if wd != "" && !waitUntil(10*time.Second, func() bool { _, err := os.Stat(wd); return err != nil }) {
				t.Fatalf("the frame folder is still there: %s", wd)
			}
			jobFilesUnchanged(t, videos, stage)
		})
	}
}

func TestStoppedVideoJobLeavesTheOtherRunAlone(t *testing.T) {
	videos := videoRoot(t)
	uA := startVideoJob(t, videos, "stopenhance")
	uB := startVideoJob(t, videos, "slowfinish")
	if !waitUntil(20*time.Second, func() bool { ph, _ := uA.Status()["phase"].(string); return ph == "enhance" }) {
		t.Fatalf("A never reached enhance: %v", uA.Status())
	}
	wdA, wdB := jobWork(uA), jobWork(uB)
	if wdA == "" || wdB == "" || wdA == wdB {
		t.Fatalf("the jobs share or lost their folder: %q %q", wdA, wdB)
	}
	uA.Cancel()
	if !waitUntil(10*time.Second, func() bool { _, err := os.Stat(wdA); return err != nil }) {
		t.Fatalf("A's folder is still there: %s", wdA)
	}
	// B is still sharpening (its fakes sleep two seconds per stage): its
	// frames must be untouched while A is cleaned up.
	mid := filepath.Join(wdB, "in")
	if !waitUntil(5*time.Second, func() bool { return countPNGs(mid) > 0 }) {
		t.Fatalf("B's frames vanished: %v", uB.Status())
	}
	if !waitUntil(30*time.Second, func() bool { r, _ := uB.Status()["running"].(bool); return !r }) {
		t.Fatalf("B never settled: %v", uB.Status())
	}
	verdict, _ := uB.Status()["verdict"].(map[string]interface{})
	if verdict["result"] != "done" {
		t.Fatalf("B's verdict = %v, want done", verdict)
	}
	if !waitUntil(10*time.Second, func() bool { _, err := os.Stat(wdB); return err != nil }) {
		t.Fatalf("B's folder outlived its job: %s", wdB)
	}
}

func TestWorkPathReplacedByLinkKeepsThePersonsFolder(t *testing.T) {
	root := t.TempDir()
	persons := filepath.Join(root, "persons")
	inside := filepath.Join(persons, "photo.png")
	if err := os.MkdirAll(persons, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inside, []byte("KEEP"), 0o644); err != nil {
		t.Fatal(err)
	}
	wd, err := newWorkDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(wd.path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(persons, wd.path); err != nil {
		t.Fatal(err)
	}
	wd.remove()
	if fi, err := os.Lstat(wd.path); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the replacement link was not left alone: %v", err)
	}
	if b, err := os.ReadFile(inside); err != nil || string(b) != "KEEP" {
		t.Fatal("the person's folder was emptied through the link")
	}
	wd2, err := newWorkDir()
	if err != nil {
		t.Fatal(err)
	}
	wd2.remove()
	if _, err := os.Stat(wd2.path); !os.IsNotExist(err) {
		t.Fatalf("our own folder was not removed: %v", err)
	}
}

// A stopped worker's cleanup runs once, after its whole process group is
// gone: a tool of the group can be about to write, and a sweep that lands
// first misses the file it leaves. A group that never ends keeps both the
// files and the frame folder.
func TestRetireWaitsForTheGroupBeforeSweeping(t *testing.T) {
	// The fake worker lives 0.2 s; the tool it leaves behind makes a working
	// file and its record TOOL_LATE seconds in, and (TOOL_HOLD) keeps the
	// group alive after that.
	fakeWorkerScript(t, `tool() {
[ -n "$TOOL_LATE" ] && sleep "$TOOL_LATE"
printf '%s\n' "$TOOL_FILE" > "$TOOL_REC"
printf PNG > "$TOOL_FILE"
: > "$TOOL_FILE.made"
[ -n "$TOOL_HOLD" ] && sleep "$TOOL_HOLD"
}
tool >/dev/null 2>&1 &
sleep 0.2`)
	run := func(t *testing.T, late, hold string, dirWait time.Duration) (workerProcess, *workDir, string, string) {
		t.Helper()
		wd, err := newWorkDir()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(workingRecordsDir(), 0o755); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(t.TempDir(), ".ryogami-9.png")
		rec := filepath.Join(workingRecordsDir(), "job-late")
		t.Setenv("TOOL_FILE", file)
		t.Setenv("TOOL_REC", rec)
		t.Setenv("TOOL_LATE", late)
		t.Setenv("TOOL_HOLD", hold)
		old, oldGrace := workDirWait, workerPipeGrace
		workDirWait = dirWait
		workerPipeGrace = 300 * time.Millisecond
		t.Cleanup(func() {
			workDirWait, workerPipeGrace = old, oldGrace
			os.RemoveAll(rec)
			os.RemoveAll(wd.path)
		})
		wp, err := spawnWorkerProcess(upscaleSpec{Input: "a.png", Kind: "image", Scale: 2})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(wp.kill)
		retireWorker(wp, wd)
		return wp, wd, file, rec
	}
	gone := func(p string) func() bool {
		return func() bool { _, err := os.Stat(p); return os.IsNotExist(err) }
	}

	t.Run("files made after the reaped worker are swept too", func(t *testing.T) {
		wp, wd, file, rec := run(t, "1", "", 10*time.Second)
		<-wp.done
		// The file itself can be swept before a look at it; its mark stays.
		if !waitUntil(5*time.Second, func() bool { _, err := os.Stat(file + ".made"); return err == nil }) {
			t.Fatal("the tool never made its file")
		}
		// The tool ends with the group; everything must go now.
		if !waitUntil(10*time.Second, func() bool {
			return gone(file)() && gone(rec)() && gone(wd.path)()
		}) {
			t.Fatalf("a file made after an early sweep was left behind: file=%v rec=%v folder=%v",
				!gone(file)(), !gone(rec)(), !gone(wd.path)())
		}
	})

	t.Run("a group that outwaits the cap keeps both", func(t *testing.T) {
		wp, wd, file, rec := run(t, "0.1", "30", 300*time.Millisecond)
		<-wp.done
		if !waitUntil(5*time.Second, func() bool { _, err := os.Stat(file); return err == nil }) {
			t.Fatal("the tool never made its file")
		}
		// Past the wait, with a live tool: the cleanup gave up, so nothing
		// of the running job goes.
		time.Sleep(2 * time.Second)
		for _, p := range []string{file, rec, wd.path} {
			if _, err := os.Stat(p); err != nil {
				t.Fatalf("%s went while a tool of the group was still alive: %v", p, err)
			}
		}
	})
}

// A restart or update of Ryogami ends only the daemon (KillMode=process), so
// the worker is left alone with both pipes dead. Its next progress line then
// hits the closed stdout: without the SIGPIPE trap the write kills it before
// its frame-folder defers run, and the frames outlive the film.
func TestDeadDaemonStillLeavesNoStrandedFrames(t *testing.T) {
	videos := videoRoot(t)
	keep := filepath.Join(videos, "keep.bin")
	if err := os.WriteFile(keep, []byte("KEEP"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(videos, "slowfinish.mp4")
	if err := os.WriteFile(src, []byte("FILM"), 0o644); err != nil {
		t.Fatal(err)
	}
	wd, err := newWorkDir()
	if err != nil {
		t.Fatal(err)
	}
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "upscale-worker", src, "video", "2", wd.path)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stdin, cmd.Stdout = inR, outW
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	inR.Close()
	outW.Close()
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	t.Cleanup(func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		inW.Close()
		outR.Close()
		os.RemoveAll(wd.path)
	})
	if !waitUntil(20*time.Second, func() bool { return countPNGs(filepath.Join(wd.path, "in")) > 0 }) {
		t.Fatal("the worker made no frames in the folder it was given")
	}
	// Both pipes end at once, as a kill of the daemon leaves them.
	inW.Close()
	outR.Close()
	var werr error
	select {
	case werr = <-ended:
	case <-time.After(10 * time.Second):
		t.Fatal("the worker never ended after its daemon's pipes closed")
	}
	if werr != nil && strings.Contains(werr.Error(), "broken pipe") {
		t.Fatalf("the closed stdout killed the worker before its cleanup: %v", werr)
	}
	if !waitUntil(5*time.Second, func() bool { _, err := os.Stat(wd.path); return err != nil }) {
		t.Fatalf("the frame folder outlived the worker: %s", wd.path)
	}
	jobFilesUnchanged(t, videos, "slowfinish")
}

func TestWorkerRemovesTheFrameFolderItWasGiven(t *testing.T) {
	// In-process, with the ordinary stand-ins: a worker that ends by itself
	// still takes the daemon's frame folder with it.
	dir := t.TempDir()
	src := filepath.Join(dir, "clip.mkv")
	writeFilm(t, src, "PERSON")
	fakeTools(t)
	seedOutputs(t, nil)
	u := mockUpscaler(t, map[string]bool{"ffmpeg": true, "waifu2x-ncnn-vulkan": true}, clipProbes)
	work := filepath.Join(dir, "wd")
	if v := u.enhanceVideo(context.Background(), src, 2, work); v["result"] != "done" {
		t.Fatalf("verdict: %v", v)
	}
	if _, err := os.Stat(work); !os.IsNotExist(err) {
		t.Fatalf("the worker left the folder it was given: %v", err)
	}
}

func TestHandedFolderKeepsWhatTheWorkerDidNotMake(t *testing.T) {
	// The folder came from outside (the worker CLI takes a path), so the
	// worker may only clear its own in/ and out/. It makes those
	// with Mkdir: a name already taken ends the job untouched instead.
	clip := func(t *testing.T) (string, string, string) {
		t.Helper()
		dir := t.TempDir()
		src := filepath.Join(dir, "clip.mkv")
		writeFilm(t, src, "PERSON")
		fakeTools(t)
		seedOutputs(t, nil)
		return dir, src, filepath.Join(dir, "wd")
	}
	survivor := func(t *testing.T, path string) {
		t.Helper()
		if b, err := os.ReadFile(path); err != nil || string(b) != "PIC" {
			t.Fatalf("%s did not survive the job: %q %v", path, b, err)
		}
	}

	t.Run("a finished job leaves the stranger's photo", func(t *testing.T) {
		_, src, work := clip(t)
		if err := os.Mkdir(work, 0o755); err != nil {
			t.Fatal(err)
		}
		photo := filepath.Join(work, "photo.png")
		if err := os.WriteFile(photo, []byte("PIC"), 0o644); err != nil {
			t.Fatal(err)
		}
		film := filepath.Join(work, "final.mp4")
		if err := os.WriteFile(film, []byte("PIC"), 0o644); err != nil {
			t.Fatal(err)
		}
		u := mockUpscaler(t, map[string]bool{"ffmpeg": true, "waifu2x-ncnn-vulkan": true}, clipProbes)
		if v := u.enhanceVideo(context.Background(), src, 2, work); v["result"] != "done" {
			t.Fatalf("verdict: %v", v)
		}
		survivor(t, photo)
		survivor(t, film)
		for _, left := range []string{filepath.Join(work, "in"), filepath.Join(work, "out")} {
			if _, err := os.Stat(left); !os.IsNotExist(err) {
				t.Fatalf("the worker left what it made: %s", left)
			}
		}
	})

	t.Run("a taken name ends the job with the photo inside untouched", func(t *testing.T) {
		_, src, work := clip(t)
		photo := filepath.Join(work, "in", "photo.png")
		if err := os.MkdirAll(filepath.Dir(photo), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(photo, []byte("PIC"), 0o644); err != nil {
			t.Fatal(err)
		}
		u := mockUpscaler(t, map[string]bool{"ffmpeg": true, "waifu2x-ncnn-vulkan": true}, clipProbes)
		v := u.enhanceVideo(context.Background(), src, 2, work)
		if v["result"] != "error" || v["why"] != "io" {
			t.Fatalf("verdict: %v", v)
		}
		survivor(t, photo)
		if _, err := os.Stat(filepath.Join(work, "out")); !os.IsNotExist(err) {
			t.Fatal("the worker made an out/ it never cleaned")
		}
	})
}
