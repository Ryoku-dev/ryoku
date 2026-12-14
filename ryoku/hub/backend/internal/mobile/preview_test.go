package mobile

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSystemStats(t *testing.T) {
	prev := parseTicks("cpu  20 3 7 40 5 1 1 3 5 2")
	now := parseTicks("cpu  30 3 7 60 10 1 6 3 8 2")
	if now.usage(prev) != 38 || now.usage(cpuTicks{}) != -1 || now.usage(now) != -1 || prev.usage(now) != -1 {
		t.Fatal("counter deltas including idle and iowait must exclude guest ticks")
	}
	used, total := memoryUsage("MemTotal:  4096 kB\nMemFree:  100 kB\nMemAvailable:  1500 kB\n")
	if used != 2596*1024 || total != 4096*1024 {
		t.Fatalf("memory usage: %d of %d", used, total)
	}
	if _, total := memoryUsage("MemTotal: 4096 kB"); total != 0 {
		t.Fatal("missing available memory reported as full")
	}
}

func TestPhonePreview(t *testing.T) {
	f := setup(t)
	token, id := f.pair()
	path := filepath.Join(os.Getenv("HOME"), "private-photo")
	f.Wallpaper = func() string { return path }
	calls := 0
	output := f.Output
	f.Output = func(cmd *exec.Cmd, limit int64) ([]byte, error) {
		if filepath.Base(cmd.Path) != "ffmpeg" {
			return output(cmd, limit)
		}
		calls++
		raw, err := io.ReadAll(cmd.Stdin)
		if err != nil || len(raw) != 1 {
			return nil, io.ErrUnexpectedEOF
		}
		img := image.NewGray(image.Rect(0, 0, 4, 4))
		img.SetGray(1, 1, color.Gray{Y: raw[0]})
		var b bytes.Buffer
		err = jpeg.Encode(&b, img, nil)
		return b.Bytes(), err
	}
	f.server = httptest.NewTLSServer(f.handler())
	t.Cleanup(f.server.Close)
	status := func() map[string]any {
		text := f.expect(200, token, "GET", "status", "")
		var info map[string]any
		if strings.Contains(text, path) || json.Unmarshal([]byte(text), &info) != nil {
			t.Fatal("bad preview status")
		}
		return info
	}
	save := func(value byte) {
		if err := os.WriteFile(path+".tmp", []byte{value}, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(path+".tmp", path); err != nil {
			t.Fatal(err)
		}
	}
	f.expect(401, "", "GET", "wallpaper", "")
	f.expect(404, token, "GET", "wallpaper", "")
	save(255)
	first := status()
	if first["wallpaper"] == "" || first["cpu"] == nil || first["memoryTotal"] == nil || first["diskTotal"] == nil {
		t.Fatal("missing stats or revision")
	}
	poster := f.expect(200, token, "GET", "wallpaper", "")
	if _, err := jpeg.Decode(strings.NewReader(poster)); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatal("unchanged wallpaper was converted again")
	}
	save(0)
	if status()["wallpaper"] == first["wallpaper"] || f.expect(200, token, "GET", "wallpaper", "") == poster || calls != 2 {
		t.Fatal("stale wallpaper after replacement")
	}
	f.command("allow", "preview", "off")
	f.expect(403, token, "GET", "wallpaper", "")
	if info := status(); info["cpu"] != nil || info["wallpaper"] != nil {
		t.Fatal("preview disabled but stats visible")
	}
	f.command("allow", "preview", "on")
	t.Setenv("LOCK", "locked")
	f.expect(403, token, "GET", "wallpaper", "")
	if info := status(); info["memoryTotal"] != nil || info["wallpaper"] != nil {
		t.Fatal("locked desktop exposed preview")
	}
	t.Setenv("LOCK", "unlocked")
	if err := os.Rename(path, path+".target"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path+".target", path); err != nil {
		t.Fatal(err)
	}
	f.expect(404, token, "GET", "wallpaper", "")
	f.command("revoke", id)
	f.expect(401, token, "GET", "wallpaper", "")
}
