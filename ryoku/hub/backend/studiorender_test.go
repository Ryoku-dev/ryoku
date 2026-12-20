package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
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
	ready := filepath.Join(t.TempDir(), "pids")
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestStudioRenderTermination$")
	cmd.Env = append(os.Environ(), "TEST_STUDIO_PIDS="+ready)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	var qs, child int
	deadline := time.Now().Add(5 * time.Second)
	for {
		data, _ := os.ReadFile(ready)
		if n, _ := fmt.Sscan(string(data), &qs, &child); n == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("renderer never started")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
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
				t.Fatalf("renderer process %d survived SIGTERM", pid)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}
