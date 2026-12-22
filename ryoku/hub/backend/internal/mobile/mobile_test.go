package mobile

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type fixture struct {
	Service
	t      *testing.T
	server *httptest.Server
}

// Requests read state.json without the lock, so it must be swapped in
// whole, as the hub's atomicWrite does. os.WriteFile truncates first and
// let a concurrent upload read half a file and answer 503.
func replaceFile(path string, data []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".state-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err = errors.Join(err, f.Chmod(mode), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func setup(t *testing.T) *fixture {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("PATH", root)
	t.Setenv("XDG_DOWNLOAD_DIR", filepath.Join(root, "Downloads"))
	t.Setenv("LOCK", "unlocked")
	for cmd, script := range map[string]string{
		"gtk-launch":  `echo "$@" > "$HOME/launch"`,
		"ryotunes":    "exit 0",
		"ryoku-shell": "echo \"$LOCK\"",
		"wl-paste":    "/usr/bin/cat \"$HOME/contents\"",
		"wl-copy":     "/usr/bin/cat > \"$HOME/contents\"",
		"wpctl":       "echo \"$@\" > \"$HOME/args\"; echo 'Volume: 0.25 [MUTED]'",
		"playerctl":   "echo Playing; echo Title; echo Artist",
		"ryogami":     "exit 0",
	} {
		if err := os.WriteFile(filepath.Join(root, cmd), []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	s := Service{
		CardTool: "ryoku-hub",
		Dir:      filepath.Join(root, "private"),
		Write:    replaceFile,
		Look:     func() Look { return Look{Style: "fluent", Dark: true, Accent: "#abcdef"} },
		Output:   func(cmd *exec.Cmd, n int64) ([]byte, error) { return cmd.Output() },
	}
	f := &fixture{Service: s, t: t}
	if f.command("status")["running"] != false {
		t.Fatal("service unexpectedly running")
	}
	lock, err := s.acquire()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lock.Close() })
	cert, err := s.identity()
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.identity()
	if err != nil || !bytes.Equal(cert.Certificate[0], again.Certificate[0]) {
		t.Fatal("identity rotated", err)
	}
	if err := s.change(func(st *state) error {
		st.Loopback = true
		st.Port = 47618
		st.Pin = hash(string(cert.Certificate[0]))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	f.server = httptest.NewTLSServer(s.handler())
	t.Cleanup(f.server.Close)
	return f
}

func (f *fixture) command(args ...string) map[string]any {
	f.t.Helper()
	var out bytes.Buffer
	if err := f.Run(args, &out); err != nil {
		f.t.Fatal(err)
	}
	var result map[string]any
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		f.t.Fatal(err)
	}
	return result
}

func (f *fixture) call(token, method, path, data string) (int, string) {
	f.t.Helper()
	return f.request(token, method, path, strings.NewReader(data), nil)
}

func (f *fixture) request(token, method, path string, data io.Reader, headers map[string]string) (int, string) {
	f.t.Helper()
	req, err := http.NewRequest(method, f.server.URL+"/v1/"+path, data)
	if err != nil {
		f.t.Error(err)
		return 0, ""
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	r, err := f.server.Client().Do(req)
	if err != nil {
		f.t.Error(err)
		return 0, ""
	}
	defer r.Body.Close()
	body, err := io.ReadAll(r.Body)
	if err != nil {
		f.t.Error(err)
	}
	return r.StatusCode, string(body)
}

func (f *fixture) expect(code int, token, method, path, data string) string {
	f.t.Helper()
	got, text := f.call(token, method, path, data)
	if got != code {
		f.t.Fatalf("%s %s got %d, want %d", method, path, got, code)
	}
	return text
}

func (f *fixture) invite() string {
	qr, err := url.Parse(f.command("pair", "--host", "10.0.2.2")["uri"].(string))
	if err != nil || qr.Host != "pair" || qr.Query().Get("host") != "10.0.2.2" || len(qr.Query().Get("pin")) != 64 {
		f.t.Fatal("bad pairing URI")
	}
	return `{"name":"Ryoku","code":"` + qr.Query().Get("code") + `"}`
}

func (f *fixture) pair() (string, string) {
	var creds struct{ Token, ID string }
	if json.Unmarshal([]byte(f.expect(200, "", "POST", "pair", f.invite())), &creds) != nil || !validID(creds.ID) || len(creds.Token) != 43 {
		f.t.Fatal("pairing failed")
	}
	return creds.Token, creds.ID
}

func TestPairOnce(t *testing.T) {
	f := setup(t)
	cancelled := f.invite()
	f.command("cancel")
	f.expect(401, "", "POST", "pair", cancelled)
	expired := f.invite()
	if err := f.change(func(st *state) error { st.Expires = 1; return nil }); err != nil {
		t.Fatal(err)
	}
	f.expect(401, "", "POST", "pair", expired)
	invite := f.invite()
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			code, _ := f.call("", "POST", "pair", invite)
			if code != 200 && code != 401 {
				t.Errorf("redeem got %d", code)
			}
		})
	}
	wg.Wait()
	state := f.command("status")
	if len(state["devices"].([]any)) != 1 || state["pairing"] != false || state["keys"] != nil {
		t.Fatal("invitation reused or key leaked")
	}
	token, id := f.pair()
	f.expect(401, "", "GET", "status", "")
	f.expect(401, secret(), "GET", "status", "")
	f.command("revoke", id)
	f.expect(401, token, "GET", "status", "")
}

func TestDesktop(t *testing.T) {
	f := setup(t)
	token, _ := f.pair()
	var info snapshot
	if json.Unmarshal([]byte(f.expect(200, token, "GET", "status", "")), &info) != nil || !info.HasPlayer || !info.CanLaunchTunes || !info.Playing || info.Volume != 25 || !info.Muted || info.Style != "fluent" {
		t.Fatal("invalid desktop snapshot")
	}
	f.expect(200, token, "POST", "clipboard", `{"text":"力\n \t"}`)
	if !strings.Contains(f.expect(200, token, "GET", "clipboard", ""), `"力\n \t"`) {
		t.Fatal("clipboard changed")
	}
	f.expect(400, token, "POST", "clipboard", `{"text":"`+strings.Repeat("a", clipLimit+1)+`"}`)
	f.expect(200, token, "POST", "clipboard", `{"text":"ryokuhub://pair"}`)
	f.expect(422, token, "GET", "clipboard", "")
	f.command("allow", "clipboard", "off")
	f.expect(403, token, "GET", "clipboard", "")
	f.expect(403, token, "POST", "clipboard", `{"text":"x"}`)
	f.expect(200, token, "POST", "control", `{"action":"openTunes"}`)
	if b, err := os.ReadFile(filepath.Join(os.Getenv("HOME"), "launch")); err != nil || string(b) != "ryotunes\n" {
		t.Fatal("unexpected music command", err)
	}
	f.expect(400, token, "POST", "control", `{"action":"shutdown"}`)
	f.expect(400, token, "POST", "control", `{"action":"volume","value":101}`)
	f.expect(200, token, "POST", "control", `{"action":"volume","value":32}`)
	b, err := os.ReadFile(filepath.Join(os.Getenv("HOME"), "args"))
	if err != nil || string(b) != "set-volume @DEFAULT_AUDIO_SINK@ 32%\n" {
		t.Fatal("unexpected control", err)
	}
	t.Setenv("LOCK", "locked")
	f.expect(403, token, "POST", "control", `{"action":"next"}`)
	if json.Unmarshal([]byte(f.expect(200, token, "GET", "status", "")), &info) != nil || info.Controls || info.Files || info.NowPlaying != "" {
		t.Fatal("locked session exposed controls")
	}
	f.expect(200, token, "DELETE", "pair", "")
	f.expect(401, token, "GET", "status", "")
}

func TestFiles(t *testing.T) {
	f := setup(t)
	token, id := f.pair()
	other, _ := f.pair()
	for _, name := range []string{"", "..", ".hidden", "../a", "/etc/file", "bad\\file", "line\nfeed", "\x00"} {
		f.expect(400, token, "POST", "files?name="+url.QueryEscape(name), "bad")
	}
	for _, contents := range []string{"original", "new"} {
		f.expect(200, token, "POST", "files?name=photo.png", contents)
	}
	dir := filepath.Join(os.Getenv("XDG_DOWNLOAD_DIR"), "Ryoku Hub")
	path := filepath.Join(dir, "photo.png")
	b, err := os.ReadFile(filepath.Join(dir, "photo (1).png"))
	if err != nil || string(b) != "new" {
		t.Fatal("no safe duplicate", err)
	}
	if f.Run([]string{"send", path}, io.Discard) == nil {
		t.Fatal("sent to ambiguous target")
	}
	item := f.command("send", path, id)
	endpoint := "files/" + item["id"].(string)
	f.expect(404, other, "GET", endpoint, "")
	f.expect(404, other, "DELETE", endpoint, "")
	if f.expect(200, token, "GET", endpoint, "") != "original" {
		t.Fatal("file was overwritten")
	}
	f.expect(200, token, "DELETE", endpoint, "")
	f.expect(404, token, "GET", endpoint, "")
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	f.command("allow", "files", "off")
	f.expect(403, token, "POST", "files?name=photo.png", "")
}

func TestRepeatPair(t *testing.T) {
	f := setup(t)
	old, id := f.pair()
	f.command("allow", "input", "off")
	f.command("allow", "reviews", "off", id)
	before := f.access(old)
	path := filepath.Join(os.Getenv("HOME"), "picture")
	if err := os.WriteFile(path, []byte("shared"), 0600); err != nil {
		t.Fatal(err)
	}
	file := f.command("send", path)
	var next struct{ ID, Token string }
	if err := json.Unmarshal([]byte(f.expect(200, old, "POST", "pair", f.invite())), &next); err != nil {
		t.Fatal(err)
	}
	if next.ID != id || next.Token == old || len(f.command("status")["devices"].([]any)) != 1 {
		t.Fatal("device duplicated on rotation")
	}
	f.expect(401, old, "GET", "status", "")
	if after := f.access(next.Token); after != before || after.Input || after.Reviews {
		t.Fatalf("access changed on pairing renewal: %+v", after)
	}
	f.expect(200, next.Token, "GET", "files/"+file["id"].(string), "")
}
