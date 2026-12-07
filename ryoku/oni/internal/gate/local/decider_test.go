package local

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// TestMain turns this test binary into a stand-in llama-server when it is
// run with the decider's command line: it serves /health, and /argv and
// /env say how it was started.
func TestMain(m *testing.M) {
	if slices.Contains(os.Args, "--alias") && slices.Contains(os.Args, DeciderAlias) {
		fakeServer(os.Args[1:])
		return
	}
	os.Exit(m.Run())
}

func fakeServer(args []string) {
	port := args[slices.Index(args, "--port")+1]
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{"status":"ok"}`) })
	mux.HandleFunc("/argv", func(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode(args) })
	mux.HandleFunc("/env", func(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode(os.Environ()) })
	_ = http.ListenAndServe("127.0.0.1:"+port, mux)
}

// The decider runs loopback only, a 1,024-token window read in one batch,
// one slot, the web app off and sleep after two idle minutes.
func TestDeciderArgs(t *testing.T) {
	got := strings.Join(DeciderArgs("/m/julia.gguf", 4242, 4), " ")
	want := "-m /m/julia.gguf --alias decider --host 127.0.0.1 --port 4242 -c 1024 -b 1024 -ub 1024 -np 1 -t 4 --sleep-idle-seconds 120 --no-webui"
	if got != want {
		t.Fatalf("args\n%s\nwant\n%s", got, want)
	}
}

// A model file must be named by its full path, exist, and be at most
// 600 MB.
func TestCheckModelRefusesWhatIsNoDecisionModel(t *testing.T) {
	dir := t.TempDir()
	sized := func(name string, size int64) string {
		path := filepath.Join(dir, name)
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Truncate(size); err != nil {
			t.Fatal(err)
		}
		f.Close()
		return path
	}
	if err := CheckModel(sized("fits.gguf", DeciderMaxBytes)); err != nil {
		t.Fatalf("a file of exactly 600 MB was refused: %v", err)
	}
	for path, want := range map[string]string{
		sized("chat.gguf", DeciderMaxBytes+1): "up to 600 MB",
		"julia.gguf":                          "full path",
		filepath.Join(dir, "missing.gguf"):    "no decision model file",
		dir:                                   "not a model file",
	} {
		if err := CheckModel(path); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want it to say %q", path, err, want)
		}
	}
}

func getJSON(t *testing.T, url string, out any) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		t.Fatal(err)
	}
}

// The runtime starts the server with the decider's command line and none of
// the daemon's environment, waits until it answers, keeps one server for
// one model, and stops it; a model over the limit or a server that is not
// there starts nothing.
func TestRuntimeStartsAndStops(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	model := filepath.Join(t.TempDir(), "julia.gguf")
	if err := os.WriteFile(model, []byte("GGUF"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ONI_TEST_SECRET", "never-passed-on") // rashin-reviewer:allow secret-fixture
	var r DeciderRuntime
	defer r.Stop()
	url, err := r.Start(context.Background(), DeciderConfig{Binary: self, Model: model})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(url, "http://127.0.0.1:") {
		t.Fatalf("the decider answers at %s", url)
	}
	var args []string
	getJSON(t, url+"/argv", &args)
	port, _ := strconv.Atoi(strings.TrimPrefix(url, "http://127.0.0.1:"))
	if !slices.Equal(args, DeciderArgs(model, port, deciderThreads())) {
		t.Fatalf("started with %q", args)
	}
	var env []string
	getJSON(t, url+"/env", &env)
	if slices.ContainsFunc(env, func(v string) bool { return strings.HasPrefix(v, "ONI_TEST_SECRET=") }) || len(env) > 3 {
		t.Fatalf("the server saw the daemon's environment: %q", env)
	}
	st := r.Status()
	if !st.Running || st.PID == 0 || st.URL != url || st.Model != model || st.RSS <= 0 {
		t.Fatalf("status = %+v", st)
	}
	if again, err := r.Start(context.Background(), DeciderConfig{Binary: self, Model: model}); err != nil || again != url {
		t.Fatalf("a second start made another server: %s, %v", again, err)
	}
	pid := st.PID
	r.Stop()
	if st := r.Status(); st.Running || r.URL() != "" {
		t.Fatalf("after stop: %+v", st)
	}
	if err := syscall.Kill(pid, 0); err == nil {
		t.Fatalf("the server %d still runs after stop", pid)
	}

	big := filepath.Join(t.TempDir(), "chat.gguf")
	f, _ := os.Create(big)
	_ = f.Truncate(DeciderMaxBytes + 1)
	f.Close()
	if _, err := r.Start(context.Background(), DeciderConfig{Binary: self, Model: big}); err == nil || !strings.Contains(err.Error(), "up to 600 MB") {
		t.Fatalf("a model over the limit: %v", err)
	}
	if _, err := r.Start(context.Background(), DeciderConfig{Binary: filepath.Join(t.TempDir(), "llama-server"), Model: model}); err == nil || !strings.Contains(err.Error(), "no runnable llama-server") {
		t.Fatalf("a missing server: %v", err)
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := r.Start(context.Background(), DeciderConfig{Model: model}); err == nil || !strings.Contains(err.Error(), "not found on PATH") {
		t.Fatalf("no llama-server on PATH: %v", err)
	}
	if st := r.Status(); st.Running || st.Error == "" {
		t.Fatalf("a failed start: %+v", st)
	}
}

// A server that ends on its own is noticed: the runtime reports it and
// gives no address.
func TestRuntimeNoticesTheServerEnding(t *testing.T) {
	self, _ := os.Executable()
	model := filepath.Join(t.TempDir(), "julia.gguf")
	_ = os.WriteFile(model, []byte("GGUF"), 0o600)
	var r DeciderRuntime
	defer r.Stop()
	if _, err := r.Start(context.Background(), DeciderConfig{Binary: self, Model: model}); err != nil {
		t.Fatal(err)
	}
	_ = syscall.Kill(r.Status().PID, syscall.SIGKILL)
	deadline := time.Now().Add(5 * time.Second)
	for r.URL() != "" {
		if time.Now().After(deadline) {
			t.Fatal("a killed server still reads as running")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if st := r.Status(); st.Running || !strings.Contains(st.Error, "ended") {
		t.Fatalf("status = %+v", st)
	}
}

// A preset downloads into place only when its size and SHA-256 match the
// pin; a file already there with the pinned hash is not fetched again; a
// mismatch leaves nothing behind.
func TestDownloadChecksThePin(t *testing.T) {
	body := []byte(strings.Repeat("decision model ", 1000))
	sum := sha256.Sum256(body)
	var reads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reads.Add(1)
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	dir := t.TempDir()
	preset := DeciderPreset{ID: "test", Name: "Test", File: "test.gguf", URL: srv.URL + "/test.gguf", SHA256: hex.EncodeToString(sum[:]), Size: int64(len(body))}
	var told int64
	path, err := download(context.Background(), srv.Client(), preset, dir, func(done, total int64) { told = done })
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != string(body) || told != int64(len(body)) {
		t.Fatalf("downloaded %d bytes, told %d", len(got), told)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatalf("the model file is %v", info.Mode())
	}
	if _, err := download(context.Background(), srv.Client(), preset, dir, nil); err != nil || reads.Load() != 1 {
		t.Fatalf("a file already in place was fetched again: %d reads, %v", reads.Load(), err)
	}
	for name, bad := range map[string]DeciderPreset{
		"hash": {ID: "x", Name: "Bad hash", File: "bad.gguf", URL: preset.URL, SHA256: strings.Repeat("0", 64), Size: preset.Size},
		"size": {ID: "y", Name: "Bad size", File: "short.gguf", URL: preset.URL, SHA256: preset.SHA256, Size: preset.Size + 10},
		"big":  {ID: "z", Name: "Too big", File: "big.gguf", URL: preset.URL, SHA256: preset.SHA256, Size: DeciderMaxBytes + 1},
	} {
		if _, err := download(context.Background(), srv.Client(), bad, dir, nil); err == nil {
			t.Fatalf("%s: a file that does not match its pin was kept", name)
		}
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != "test.gguf" {
		t.Fatalf("left behind: %v", entries)
	}
}

// The presets are pinned to one revision and fit the limit.
func TestPresetsArePinned(t *testing.T) {
	for _, p := range DeciderPresets {
		if len(p.SHA256) != 64 || p.Size <= 0 || p.Size > DeciderMaxBytes || !strings.Contains(p.URL, "/resolve/") || strings.Contains(p.URL, "/resolve/main/") || !strings.HasSuffix(p.URL, "/"+p.File) {
			t.Errorf("preset %+v is not pinned", p)
		}
		if got, ok := FindPreset(p.ID); !ok || got.URL != p.URL {
			t.Errorf("FindPreset(%s) = %+v, %v", p.ID, got, ok)
		}
	}
}
