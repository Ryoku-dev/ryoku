package tools

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDesktopVisualCapturePrivateQuotaAndCleanup(t *testing.T) {
	dir := t.TempDir()
	fixture := filepath.Join(dir, "fixture.png")
	f, err := os.Create(fixture)
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.Set(1, 0, color.RGBA{R: 255, A: 255})
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "grim"), []byte("#!/bin/sh\nexec /usr/bin/cat \"$VISUAL_FIXTURE\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("VISUAL_FIXTURE", fixture)
	runtime := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", runtime)
	captures := filepath.Join(runtime, "onid", "captures")
	if err := os.Mkdir(filepath.Join(runtime, "onid"), 0o700); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(captures, "capture-left-by-a-crash.png")
	toolTestFile(t, stale, "old screen", 0o600)
	t.Cleanup(func() {
		if err := CleanupCaptures(); err != nil {
			t.Error(err)
		}
	})
	value, err := desktopVisualAction(context.Background(), []string{"screenshot"})
	if err != nil {
		t.Fatal(err)
	}
	result := value.(map[string]any)
	if result["width"] != 2 || result["height"] != 1 || result["scope"] != "entire visible desktop" {
		t.Fatalf("wrong capture metadata: %#v", result)
	}
	path, ok := result["path"].(string)
	if !ok || !filepath.IsAbs(path) {
		t.Fatalf("invalid screenshot path: %#v", result["path"])
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("file mode: %v, %v", info, err)
	}
	if filepath.Dir(path) != captures {
		t.Fatalf("capture %s is not in %s", path, captures)
	}
	parent, err := os.Stat(captures)
	if err != nil || parent.Mode().Perm() != 0700 {
		t.Fatalf("directory mode: %v, %v", parent, err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("a capture from an earlier run was kept: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(original) {
		t.Fatal("capture bytes changed")
	}
	for i := 1; i < desktopVisualFileLimit; i++ {
		if _, err := desktopVisualAction(context.Background(), []string{"screenshot"}); err != nil {
			t.Fatal(err)
		}
	}
	next, err := desktopVisualAction(context.Background(), []string{"screenshot"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("oldest screenshot not retired: %v", err)
	}
	path = next.(map[string]any)["path"].(string)
	if err := CleanupCaptures(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("screenshot survived cleanup: %v", err)
	}
}

func TestDesktopVisualTextUsesStdin(t *testing.T) {
	dir := t.TempDir()
	request := filepath.Join(dir, "request")
	argv := filepath.Join(dir, "argv")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$VISUAL_ARGV\"\nexec /usr/bin/cat > \"$VISUAL_REQUEST\"\n"
	if err := os.WriteFile(filepath.Join(dir, "onid-keyboard"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("VISUAL_ARGV", argv)
	t.Setenv("VISUAL_REQUEST", request)
	text := "private input\nsecond line"
	value, err := desktopVisualAction(context.Background(), []string{"type", text})
	if err != nil {
		t.Fatal(err)
	}
	if value.(map[string]any)["submitted"] != true {
		t.Fatalf("unexpected result: %#v", value)
	}
	got, err := os.ReadFile(request)
	if err != nil || string(got) != text {
		t.Fatalf("stdin: %q, %v", got, err)
	}
	cmdline, err := os.ReadFile(argv)
	if err != nil || string(cmdline) != "type\n-\n" {
		t.Fatalf("keyboard arguments: %q, %v", cmdline, err)
	}
}

func TestDesktopVisualRejectsInvalidKeysAndCancellation(t *testing.T) {
	for _, args := range [][]string{{"key", "--help"}, {"key", "Return", "ctrl", "ctrl"}, {"key", "Return", "unknown"}, {"type", ""}, {"type", "bad\x00text"}} {
		if _, err := desktopVisualAction(context.Background(), args); err == nil {
			t.Errorf("accepted %q", args)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := desktopVisualAction(ctx, []string{"screenshot"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestDesktopVisualKeyUsesModifiers(t *testing.T) {
	dir := t.TempDir()
	argv := filepath.Join(dir, "argv")
	toolTestFile(t, filepath.Join(dir, "onid-keyboard"), "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$VISUAL_ARGV\"\n", 0700)
	t.Setenv("PATH", dir)
	t.Setenv("VISUAL_ARGV", argv)
	if _, err := desktopVisualAction(context.Background(), []string{"key", "a", "ctrl", "shift"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(argv)
	if err != nil || string(data) != "key\na\nctrl\nshift\n" {
		t.Fatalf("keyboard arguments: %q, %v", data, err)
	}
}

func TestDesktopVisualCancelsRunningInput(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "started")
	if err := os.WriteFile(filepath.Join(dir, "onid-keyboard"), []byte("#!/bin/sh\n: > \"$VISUAL_STARTED\"\nexec /usr/bin/sleep 30\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("VISUAL_STARTED", marker)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := desktopVisualAction(ctx, []string{"type", strings.Repeat("x", 4096)})
		done <- err
	}()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("input process did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("input process survived cancellation")
	}
}

func TestDesktopVisualBufferLimit(t *testing.T) {
	var out desktopVisualBuffer
	if _, err := out.Write(make([]byte, desktopVisualImageLimit+1)); err == nil || !out.exceeded {
		t.Fatal("oversized screenshot accepted")
	}
}

func TestDesktopVisualPointerArguments(t *testing.T) {
	for _, args := range [][]string{
		{"move", "1"}, {"move", "0", "0"}, {"move", "4097", "0"},
		{"move", "nan", "2"}, {"scroll", "0", "-4097"}, {"scroll", "1", "2", "3"},
		{"click", "4"}, {"click", "LEFT"}, {"click"},
	} {
		if _, err := desktopVisualAction(context.Background(), args); err == nil {
			t.Errorf("accepted %q", args)
		}
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "argv")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$VISUAL_ARGV\"\n"
	if err := os.WriteFile(filepath.Join(dir, "onid-pointer"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("VISUAL_ARGV", log)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"move", "-12", "35"}, "move\n-12\n35\n"},
		{[]string{"scroll", "2", "-3"}, "scroll\n2\n-3\n"},
		{[]string{"click", "right"}, "click\nright\n"},
	} {
		if !desktopVisualHandles(tc.args) {
			t.Fatalf("not dispatched: %v", tc.args)
		}
		result, err := desktopVisualAction(context.Background(), tc.args)
		if err != nil {
			t.Fatal(err)
		}
		if result.(map[string]any)["submitted"] != true {
			t.Fatalf("unexpected result: %v", result)
		}
		data, err := os.ReadFile(log)
		if err != nil || string(data) != tc.want {
			t.Fatalf("pointer argv %q: %q, %v", tc.args, data, err)
		}
	}
}
