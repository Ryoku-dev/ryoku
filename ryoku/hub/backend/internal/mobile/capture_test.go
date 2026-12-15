package mobile

import (
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func cameraPhoto(t *testing.T) string {
	var data bytes.Buffer
	if err := jpeg.Encode(&data, image.NewGray(image.Rect(0, 0, 16, 16)), nil); err != nil {
		t.Fatal(err)
	}
	return data.String()
}

func (f *fixture) upload(token, path, data string) int {
	code, _ := f.request(token, "POST", path, strings.NewReader(data), map[string]string{"Content-Type": "image/jpeg"})
	return code
}

func TestCaptureDestination(t *testing.T) {
	f := setup(t)
	token, id := f.pair()
	other, _ := f.pair()
	dir := filepath.Join(t.TempDir(), "Spring trip")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if f.Run([]string{"capture", dir}, io.Discard) == nil {
		t.Fatal("accepted ambiguous phone")
	}
	offer := f.command("capture", dir, id)
	key := offer["id"].(string)
	if !validID(key) || offer["folder"] != "Spring trip" || len(offer) != 2 {
		t.Fatal("invalid desktop offer")
	}
	for _, path := range []string{"status", "events"} {
		data := f.expect(200, token, "GET", path, "")
		var event activity
		if json.Unmarshal([]byte(data), &event) != nil || event.Capture == nil || event.Capture.ID != key || event.Capture.Folder != "Spring trip" || strings.Contains(data, dir) {
			t.Fatalf("invalid or overbroad %s", path)
		}
		if strings.Contains(f.expect(200, other, "GET", path, ""), "capture") {
			t.Fatalf("%s exposed another phone's request", path)
		}
	}
	path := "capture/" + key
	photo := cameraPhoto(t)
	f.expect(404, other, "DELETE", path, "")
	f.expect(415, token, "POST", path, photo)
	if f.upload(other, path, photo) != 404 || f.upload(token, path, "invalid") != 422 || f.upload(token, path, photo[:len(photo)-5]) != 422 {
		t.Fatal("accepted wrong phone or corrupt photo")
	}
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			if code := f.upload(token, path+"?name=wrong.jpg", photo); code != 200 && code != 404 {
				t.Errorf("capture got %d", code)
			}
		})
	}
	wg.Wait()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || !strings.HasPrefix(entries[0].Name(), "Photo ") || !strings.HasSuffix(entries[0].Name(), ".jpg") {
		t.Fatal("expected one desktop-named image", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, entries[0].Name()))
	if err != nil || string(data) != photo {
		t.Fatal("photo changed", err)
	}
	if f.upload(token, path, photo) != 404 {
		t.Fatal("request was reused")
	}
}

func TestCaptureCancelOrRevoke(t *testing.T) {
	f := setup(t)
	token, id := f.pair()
	dir := t.TempDir()
	request := func() string { return "capture/" + f.command("capture", dir)["id"].(string) }
	path := request()
	f.expect(200, token, "DELETE", path, "")
	f.expect(404, token, "DELETE", path, "")
	path = request()
	replaced := request()
	f.expect(404, token, "DELETE", path, "")
	if err := f.change(func(st *state) error {
		target := st.Captures[id]
		target.Expires = 1
		st.Captures[id] = target
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	f.expect(404, token, "DELETE", replaced, "")
	path = request()
	t.Setenv("LOCK", "locked")
	f.expect(403, token, "DELETE", path, "")
	f.expect(403, token, "GET", "clipboard", "")
	f.expect(403, token, "POST", "clipboard", `{"text":"locked"}`)
	if f.Run([]string{"capture", dir}, io.Discard) == nil {
		t.Fatal("allowed camera request while locked")
	}
	var event activity
	if json.Unmarshal([]byte(f.expect(200, token, "GET", "events", "")), &event) != nil || event.Unlocked || event.Clipboard || event.Files || event.Capture != nil {
		t.Fatal("revealed activity while locked")
	}
	t.Setenv("LOCK", "unlocked")
	f.command("allow", "files", "off")
	f.expect(403, token, "DELETE", path, "")
	f.command("allow", "files", "on")
	f.expect(404, token, "DELETE", path, "")
	path = request()
	f.command("revoke", id)
	f.expect(401, token, "DELETE", path, "")
	st, err := f.read()
	if err != nil || len(st.Captures) > 0 {
		t.Fatal("capture persisted after unpair")
	}
}

func TestCaptureFolderSwap(t *testing.T) {
	f := setup(t)
	token, _ := f.pair()
	dir := filepath.Join(t.TempDir(), "selected")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := "capture/" + f.command("capture", dir)["id"].(string)
	if err := os.Rename(dir, dir+"-moved"); err != nil {
		t.Fatal(err)
	}
	replacement := t.TempDir()
	if err := os.Symlink(replacement, dir); err != nil {
		t.Fatal(err)
	}
	if f.upload(token, path, cameraPhoto(t)) != 404 {
		t.Fatal("saved after folder was swapped")
	}
	if entries, err := os.ReadDir(replacement); err != nil || len(entries) != 0 {
		t.Fatal("wrote into replacement folder")
	}
}
