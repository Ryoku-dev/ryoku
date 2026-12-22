package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestStudioLinkedRender(t *testing.T) {
	home := studioCLIHome(t)
	id, _, err := studioCreate("Test", "", false)
	if err != nil {
		t.Fatal(err)
	}
	// Capture the renderer request without running a compositor or publishing.
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	t.Setenv("PATH", home)
	if err := os.WriteFile(filepath.Join(home, "qs"), []byte("#!/bin/sh\nprintf '%s' \"$RYOKU_STUDIO_JOB\" > \"$HOME/job\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	request := filepath.Join(home, "job")
	reject := func(reason string, args ...string) {
		t.Helper()
		_, err := studioCommand(args, nil)
		if err == nil || !strings.Contains(err.Error(), reason) {
			t.Errorf("studio %v: want %q, got %v", args, reason, err)
		}
		if _, err := os.Stat(request); !os.IsNotExist(err) {
			t.Fatal("invalid render reached Quickshell")
		}
	}
	reject("Free canvas", "render", id, "print.png", "--linked")
	studioSay(t, "set", id, "card.sticker.enabled=true")
	reject("whole", "render", id, "print.png", "--plane", "sticker", "--linked")
	reject("whole", "render", id, "print.gif", "--linked", "--plane", "art0")
	reject("PNG", "render", id, "print.ryokucard", "--linked")
	reject("usage", "pack", id, "--linked")
	reject("usage", "submit", id, "--linked")

	for _, tc := range []struct {
		args   []string
		linked bool
	}{
		{[]string{"render", id, "print.png", "--linked"}, true},
		{[]string{"render", id, "print.gif", "--front", "--linked"}, true},
		{[]string{"render", id, "print.png", "--front"}, false},
		{[]string{"render", id, "print.gif"}, false},
		{[]string{"render", id, "print.ryokucard"}, false},
		{[]string{"pack", id}, false},
	} {
		_, _ = studioCommand(tc.args, nil) // The stub exits before drawing.
		raw, err := os.ReadFile(request)
		if err != nil {
			t.Fatalf("studio %v: missing job: %v", tc.args, err)
		}
		var job struct{ Linked bool }
		if err := json.Unmarshal(raw, &job); err != nil || job.Linked != tc.linked {
			t.Fatalf("studio %v: linked=%t: %v", tc.args, job.Linked, err)
		}
		if err = os.Remove(request); err != nil {
			t.Fatal(err)
		}
	}

	face := filepath.Join(home, "Face.qml")
	if err = os.WriteFile(face, []byte("import QtQuick\nItem {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	studioSay(t, "import", id, face)
	studioSay(t, "set", id, "face=Face.qml")
	reject("custom face", "render", id, "print.png", "--linked")
}

func TestStudioRenderBaseAndCopy(t *testing.T) {
	home := studioCLIHome(t)
	id, dir := studioTestCreate(t, "Render")
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "private cache"))
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	t.Setenv("PATH", home+":"+os.Getenv("PATH"))
	for name, script := range map[string]string{
		"qs": `#!/bin/sh
answer=$(printf '%s' "$RYOKU_STUDIO_JOB" | sed 's/.*"answer":"\([^"]*\)".*/\1/')
printf original > "$HOME/out.png"
printf '{}' > "$answer"
`,
		"wl-copy": `#!/bin/sh
[ "$*" = "--type text/uri-list" ] || exit 1
cat > "$HOME/clipboard"
`,
	} {
		if err := os.WriteFile(filepath.Join(home, name), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(home, "out.png")
	base, _ := studioMD5(dir)
	args := []string{"render", id, out, "--copy", "--base", base}
	lock, err := studioLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	done := make(chan error, 1)
	go func() {
		_, err := studioCommand(args, nil)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("render bypassed the lock: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	if err := studioWrite(dir, studioNewProject("Changed")); err != nil {
		t.Fatal(err)
	}
	lock.Close()
	if err := <-done; err == nil || err.Error() != "changed" {
		t.Fatalf("rendered a stale project: %v", err)
	}
	sum, _ := studioMD5(dir)
	got := captureStdout(t, func() { err = runStudio(args) })
	if err == nil || got != fmt.Sprintf(`{"error":"changed","md5":"%s"}`+"\n", sum) || studioRegular(out) {
		t.Fatalf("stale render: %s, %v", got, err)
	}
	args[len(args)-1] = sum
	if result := studioSay(t, args...); !strings.Contains(result, `"copied":true`) {
		t.Fatal(result)
	}
	if err := os.Remove(out); err != nil {
		t.Fatal(err)
	}
	uri, _ := os.ReadFile(filepath.Join(home, "clipboard"))
	u, err := url.Parse(strings.TrimSpace(string(uri)))
	if err != nil || u.Scheme != "file" || filepath.Dir(u.Path) != filepath.Join(os.Getenv("XDG_CACHE_HOME"), "ryoku", "card-share") {
		t.Fatalf("clipboard URI: %q, %v", uri, err)
	}
	if data, err := os.ReadFile(u.Path); err != nil || string(data) != "original" {
		t.Fatalf("clipboard file: %s, %v", data, err)
	}
}

// A checked render no longer holds the project while it draws: saves land at
// once, and the renderer refuses the revision it loads when it moved on.
func TestStudioRenderBaseLetsSavesThrough(t *testing.T) {
	home := studioCLIHome(t)
	id, dir := studioTestCreate(t, "Render")
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	t.Setenv("PATH", home+":"+os.Getenv("PATH"))
	// RenderBody.qml compares the md5 it loaded with the job's base.
	if err := os.WriteFile(filepath.Join(home, "qs"), []byte(`#!/bin/sh
field() { printf '%s' "$RYOKU_STUDIO_JOB" | sed -n 's/.*"'"$1"'":"\([^"]*\)".*/\1/p'; }
field base > "$HOME/base"
touch "$HOME/started"
while [ ! -e "$HOME/go" ]; do sleep 0.02; done
set -- $(md5sum "$XDG_DATA_HOME/ryoku/card-studio/projects/$(field project)/project.json")
if [ "$1" = "$(cat "$HOME/base")" ]; then printf '{}'; else printf '{"error":"changed"}'; fi > "$(field answer)"
`), 0700); err != nil {
		t.Fatal(err)
	}
	base, _ := studioMD5(dir)
	out := filepath.Join(home, "out.png")
	done := make(chan error, 1)
	go func() {
		_, err := studioCommand([]string{"render", id, out, "--base", base}, nil)
		done <- err
	}()
	waitFile := func(name string) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); !studioRegular(filepath.Join(home, name)); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("%s never appeared", name)
			}
		}
	}
	waitFile("started")
	draft := studioNewProject("Saved while drawing")
	raw, _ := json.Marshal(draft)
	saved := make(chan any, 1)
	go func() {
		v, err := studioCommand([]string{"save", id, "--base", base}, strings.NewReader(string(raw)))
		if err != nil {
			v = err
		}
		saved <- v
	}()
	var answer any
	select {
	case answer = <-saved:
	case <-time.After(2 * time.Second):
	}
	if err := os.WriteFile(filepath.Join(home, "go"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if answer == nil {
		t.Fatal("a save waited for the render to finish")
	}
	sum, _ := studioMD5(dir)
	if got, ok := answer.(map[string]any); !ok || got["md5"] != sum {
		t.Fatalf("save during a render: %v", answer)
	}
	if got, _ := os.ReadFile(filepath.Join(home, "base")); strings.TrimSpace(string(got)) != base {
		t.Fatalf("renderer got base %q, want %q", got, base)
	}
	err := <-done
	if conflict, ok := err.(studioConflict); !ok || conflict.code != "changed" || conflict.md5 != sum || studioRegular(out) {
		t.Fatalf("render of a revision saved after its check: %v", err)
	}
}

func TestStudioRenderTermination(t *testing.T) {
	if ready := os.Getenv("TEST_STUDIO_PIDS"); ready != "" {
		home := studioCLIHome(t)
		id, _ := studioTestCreate(t, "Cancel")
		t.Setenv("WAYLAND_DISPLAY", "wayland-test")
		t.Setenv("PATH", home+":"+os.Getenv("PATH"))
		if err := os.WriteFile(filepath.Join(home, "qs"), []byte(`#!/bin/sh
sleep 30 &
echo "$$ $!" > "$TEST_STUDIO_PIDS"
wait
`), 0700); err != nil {
			t.Fatal(err)
		}
		_, err := studioCommand([]string{"render", id, filepath.Join(home, "out.png")}, nil)
		if err == nil || err.Error() != "context canceled" {
			t.Fatalf("expected cancellation, got %v", err)
		}
		return
	}
	// SIGTERM cancels the renderer's group. SIGKILL leaves the caller no
	// time for that, and the group must still die with it.
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL} {
		ready := filepath.Join(t.TempDir(), "pids")
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestStudioRenderTermination$")
		cmd.Env = append(os.Environ(), "TEST_STUDIO_PIDS="+ready, "TMPDIR="+t.TempDir())
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		var qs, child int
		deadline := time.Now().Add(5 * time.Second)
		for {
			data, _ := os.ReadFile(ready)
			if n, _ := fmt.Sscan(string(data), &qs, &child); n == 2 {
				break
			}
			if time.Now().After(deadline) {
				cmd.Process.Kill()
				t.Fatal("renderer never started")
			}
			time.Sleep(10 * time.Millisecond)
		}
		if err := cmd.Process.Signal(sig); err != nil {
			t.Fatal(err)
		}
		if err := cmd.Wait(); err != nil && sig == syscall.SIGTERM {
			t.Fatal(err)
		}
		for _, pid := range []int{qs, child} {
			for {
				stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
				if os.IsNotExist(err) || strings.Contains(string(stat), ") Z ") {
					break
				}
				if time.Now().After(deadline) {
					syscall.Kill(pid, syscall.SIGKILL)
					t.Fatalf("renderer process %d survived %v", pid, sig)
				}
				time.Sleep(10 * time.Millisecond)
			}
		}
	}
}

// fakeLoopQS stands in for the renderer: it saves the job and, unless it is told to fail, writes
// `frames` small PNGs (two alternating pictures) into the job's frames folder and the answer
func fakeLoopQS(t *testing.T, home string, frames int, answer string) {
	t.Helper()
	fakeLoopQSAt(t, home, frames, 8, 12, answer)
}

// fakeLoopQSAt writes its frames at w x h, as a screen's scale leaves a grab
func fakeLoopQSAt(t *testing.T, home string, frames, w, h int, answer string) {
	t.Helper()
	for i, c := range []color.NRGBA{{200, 0, 0, 255}, {0, 0, 200, 255}} {
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, fmt.Sprintf("pic%d.png", i)), buf.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	script := fmt.Sprintf(`#!/bin/sh
printf '%%s' "$RYOKU_STUDIO_JOB" > "$HOME/job"
answer=$(printf '%%s' "$RYOKU_STUDIO_JOB" | sed 's/.*"answer":"\([^"]*\)".*/\1/')
dir=$(printf '%%s' "$RYOKU_STUDIO_JOB" | sed 's/.*"frames":"\([^"]*\)".*/\1/')
i=0
while [ $i -lt %d ] && [ -d "$dir" ]; do
  cp "$HOME/pic$((i %% 2)).png" "$dir/$(printf %%04d $i).png"
  i=$((i+1))
done
printf '%%s' '%s' > "$answer"
`, frames, answer)
	if err := os.WriteFile(filepath.Join(home, "qs"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
}

func TestStudioRenderWebPLoop(t *testing.T) {
	home := studioCLIHome(t)
	id, dir := studioTestCreate(t, "Loop")
	tmp := filepath.Join(home, "tmp")
	if err := os.Mkdir(tmp, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", tmp)
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	t.Setenv("PATH", home+":"+os.Getenv("PATH"))
	out := filepath.Join(home, "loop.webp")
	clean := func() {
		t.Helper()
		for _, d := range []string{tmp, home} {
			left, _ := filepath.Glob(filepath.Join(d, "*ryoku-*loop-*"))
			if len(left) > 0 {
				t.Errorf("temp files left behind: %v", left)
			}
		}
	}
	_, encErr := exec.LookPath("img2webp")
	haveEncoder := encErr == nil

	t.Run("face", func(t *testing.T) {
		fakeLoopQS(t, home, 12, `{"frames":12,"width":8,"height":12,"loop":1,"problems":[{"problem":"face did not load"}]}`)
		var answer map[string]any
		if err := json.Unmarshal([]byte(studioSay(t, "render", id, out)), &answer); err != nil {
			t.Fatal(err)
		}
		for key, want := range map[string]float64{"fps": 12, "frames": 12, "width": 8, "height": 12, "loop": 1} {
			if answer[key] != want {
				t.Errorf("%s = %v, want %v", key, answer[key], want)
			}
		}
		problems, _ := answer["problems"].([]any)
		if answer["file"] != out || len(problems) != 1 {
			t.Errorf("answer: %v", answer)
		}
		raw, _ := os.ReadFile(path.Join(home, "job"))
		var job studioRenderJob
		if err := json.Unmarshal(raw, &job); err != nil || job.Action != "loop" || job.Plane != "" || job.Frames == "" {
			t.Errorf("job: %s, %v", raw, err)
		}
		clean()
		if !haveEncoder {
			t.Skip("img2webp is not installed, so the written WebP was not checked")
		}
		data, err := os.ReadFile(out)
		if err != nil || int(answer["bytes"].(float64)) != len(data) {
			t.Fatalf("file: %d bytes, %v", len(data), err)
		}
		asset, err := studioWebPAsset(data)
		if err != nil || asset.Frames != 12 || asset.Width != 8 || asset.Height != 12 {
			t.Errorf("webp: %+v, %v", asset, err)
		}
	})

	t.Run("plane", func(t *testing.T) {
		fakeLoopQS(t, home, 12, `{"frames":12,"width":8,"height":12,"loop":1}`)
		var answer map[string]any
		if err := json.Unmarshal([]byte(studioSay(t, "render", id, out, "--plane", "art0")), &answer); err != nil {
			t.Fatal(err)
		}
		if p, ok := answer["problems"].([]any); !ok || len(p) != 0 {
			t.Errorf("problems must be an empty list: %v", answer["problems"])
		}
		raw, _ := os.ReadFile(path.Join(home, "job"))
		if !strings.Contains(string(raw), `"plane":"art0"`) || !strings.Contains(string(raw), `"action":"loop"`) {
			t.Errorf("job: %s", raw)
		}
		clean()
	})

	// Qt grabs at the window's scale: the 8x12 asked for comes back 11x16 on a 4/3 screen
	// (630x880 came back 840x1173 on the owner's), and is scaled back; another shape is refused.
	t.Run("scaled screen", func(t *testing.T) {
		os.Remove(out)
		fakeLoopQSAt(t, home, 12, 11, 16, `{"frames":12,"width":8,"height":12,"loop":1}`)
		var answer map[string]any
		if err := json.Unmarshal([]byte(studioSay(t, "render", id, out)), &answer); err != nil {
			t.Fatal(err)
		}
		if answer["width"] != 8.0 || answer["height"] != 12.0 {
			t.Errorf("answer: %v", answer)
		}
		clean()
		if haveEncoder {
			data, _ := os.ReadFile(out)
			if asset, err := studioWebPAsset(data); err != nil || asset.Frames != 12 || asset.Width != 8 || asset.Height != 12 {
				t.Errorf("webp: %+v, %v", asset, err)
			}
		}
		os.Remove(out)
		fakeLoopQSAt(t, home, 12, 8, 8, `{"frames":12,"width":8,"height":12,"loop":1}`)
		if _, err := studioCommand([]string{"render", id, out}, nil); err == nil || !strings.Contains(err.Error(), "frame 0 is not a 8x12 picture") || studioRegular(out) {
			t.Errorf("a frame of another shape: %v", err)
		}
		clean()
	})

	t.Run("refused", func(t *testing.T) {
		os.Remove(filepath.Join(home, "job"))
		for reason, args := range map[string][]string{
			"--linked":      {"render", id, out, "--linked"},
			"unknown plane": {"render", id, out, "--plane", "nope"},
			"sticker plane": {"render", id, out, "--plane", "sticker"},
			"--front":       {"render", id, out, "--front"},
			"--copy":        {"render", id, out, "--copy"},
			"folder":        {"render", id, filepath.Join(home, "none", "x.webp")},
		} {
			if _, err := studioCommand(args, nil); err == nil {
				t.Errorf("%s: %v was accepted", reason, args)
			}
		}
		if _, err := os.Stat(filepath.Join(home, "job")); !os.IsNotExist(err) {
			t.Error("a refused render reached Quickshell")
		}
		clean()
	})

	t.Run("stale base", func(t *testing.T) {
		os.Remove(out)
		fakeLoopQS(t, home, 12, `{"frames":12,"width":8,"height":12,"loop":1}`)
		sum, _ := studioMD5(dir)
		stale := strings.Repeat("0", 32)
		var err error
		got := captureStdout(t, func() { err = runStudio([]string{"render", id, out, "--base", stale}) })
		if err == nil || got != fmt.Sprintf(`{"error":"changed","md5":"%s"}`+"\n", sum) || studioRegular(out) {
			t.Fatalf("stale loop: %s, %v", got, err)
		}
		if result := studioSay(t, "render", id, out, "--base", sum); !strings.Contains(result, `"frames":12`) {
			t.Error(result)
		}
		clean()
	})

	t.Run("failures leave nothing", func(t *testing.T) {
		os.Remove(out)
		for name, c := range map[string]struct {
			frames int
			answer string
		}{
			"renderer error": {12, `{"error":"the card could not be drawn"}`},
			"missing frames": {5, `{"frames":12,"width":8,"height":12,"loop":1}`},
			"wrong size":     {12, `{"frames":12,"width":9,"height":12,"loop":1}`},
			"no frames":      {0, `{"frames":0,"width":8,"height":12,"loop":1}`},
		} {
			fakeLoopQS(t, home, c.frames, c.answer)
			if _, err := studioCommand([]string{"render", id, out}, nil); err == nil {
				t.Errorf("%s: no error", name)
			}
			if studioRegular(out) {
				t.Errorf("%s: wrote a file", name)
			}
			clean()
		}
	})
}

// A SIGTERM while the frames are being encoded must end the run through its cleanups: the
// frame folder and the half-written WebP go, and the encoder does not outlive it.
func TestStudioRenderLoopTerminatedWhileEncoding(t *testing.T) {
	if work := os.Getenv("TEST_STUDIO_WORK"); work != "" {
		home := studioCLIHome(t)
		id, _ := studioTestCreate(t, "Encode")
		t.Setenv("WAYLAND_DISPLAY", "wayland-test")
		t.Setenv("PATH", home+":"+os.Getenv("PATH"))
		fakeLoopQS(t, home, 12, `{"frames":12,"width":8,"height":12,"loop":1}`)
		stub := "#!/bin/sh\necho $$ > \"$TEST_STUDIO_WORK/started\"\nexec sleep 30\n"
		if err := os.WriteFile(filepath.Join(home, "img2webp"), []byte(stub), 0700); err != nil {
			t.Fatal(err)
		}
		_, err := studioCommand([]string{"render", id, filepath.Join(work, "out", "loop.webp")}, nil)
		if err == nil {
			t.Fatal("a terminated encode reported success")
		}
		return
	}
	work := t.TempDir()
	for _, d := range []string{"out", "tmp"} {
		if err := os.Mkdir(filepath.Join(work, d), 0700); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestStudioRenderLoopTerminatedWhileEncoding$")
	cmd.Env = append(os.Environ(), "TEST_STUDIO_WORK="+work, "TMPDIR="+filepath.Join(work, "tmp"))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var pid int
	deadline := time.Now().Add(10 * time.Second)
	for {
		data, _ := os.ReadFile(filepath.Join(work, "started"))
		if n, _ := fmt.Sscan(string(data), &pid); n == 1 {
			break
		}
		if time.Now().After(deadline) {
			cmd.Process.Kill()
			t.Fatal("the encoder never started")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("the run did not end cleanly: %v", err)
	}
	for _, pattern := range []string{"tmp/ryoku-studio-loop-*", "out/.ryoku-loop-*", "out/*"} {
		if left, _ := filepath.Glob(filepath.Join(work, pattern)); len(left) > 0 {
			t.Errorf("%s left behind: %v", pattern, left)
		}
	}
	syscall.Kill(pid, syscall.SIGKILL)
}

func TestStudioWebPCapability(t *testing.T) {
	caps, _ := studioSchema().(map[string]any)["capabilities"].([]string)
	if !slices.Contains(caps, "render-webp") {
		t.Error("render-webp is not announced")
	}
}
