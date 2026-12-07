package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"ryoku/oni/client"
	"ryoku/oni/wire"
)

// daemonSecret is a secret-looking variable onid's own environment carries
// and nothing it starts may see.
const (
	daemonSecretName  = "ONI_E2E_DAEMON_TOKEN"
	daemonSecretValue = "sk-daemon-0f3c9b27e1d84a65b2c7"
)

// home is one scenario's throwaway world: a home folder, a private runtime
// directory, a workspace and the built programs linked into the home, so a
// shield, which hides /dev/shm, still shows them read-only.
type home struct {
	t       *testing.T
	root    string
	dir     string
	runtime string
	work    string
	bin     string

	daemonLog *lockedBuffer
	// extraEnv is more of onid's environment, for one scenario's needs.
	extraEnv []string

	mu      sync.Mutex
	outputs []capturedOutput
	pids    map[int]string
}

type capturedOutput struct {
	label string
	text  string
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)

// newHome makes the world and points this test process at it, so the Go
// client reaches this scenario's sockets and nothing else. oni is the
// shell.json "oni" object.
func newHome(t *testing.T, oni map[string]any) *home {
	t.Helper()
	needRun(t)
	root := filepath.Join(scratch, unsafeName.ReplaceAllString(t.Name(), "_"))
	h := &home{
		t: t, root: root,
		dir:       filepath.Join(root, "home"),
		runtime:   filepath.Join(root, "run"),
		work:      filepath.Join(root, "work"),
		daemonLog: &lockedBuffer{},
		pids:      map[int]string{},
	}
	h.bin = filepath.Join(h.dir, ".local", "bin")
	for _, dir := range []string{root, h.dir, h.runtime, h.work, h.bin,
		filepath.Join(h.dir, ".config", "ryoku"), filepath.Join(h.dir, ".local", "share"),
		filepath.Join(h.dir, ".local", "state"), filepath.Join(h.dir, ".cache")} {
		must(t, os.MkdirAll(dir, 0o700))
		must(t, os.Chmod(dir, 0o700))
	}
	entries, err := os.ReadDir(bin)
	must(t, err)
	for _, e := range entries {
		must(t, os.Link(filepath.Join(bin, e.Name()), filepath.Join(h.bin, e.Name())))
	}
	h.writeSettings(map[string]any{"oni": oni})
	for _, kv := range h.baseEnv() {
		name, value, _ := strings.Cut(kv, "=")
		t.Setenv(name, value)
	}
	for _, name := range []string{"WAYLAND_DISPLAY", "DBUS_SESSION_BUS_ADDRESS", "ONI_SESSION", "CODEX_HOME", "CLAUDE_CONFIG_DIR", "PI_CODING_AGENT_DIR", "PI_CONFIG_DIR"} {
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
	daemonPath := client.DaemonPath
	client.DaemonPath = func() (string, error) { return filepath.Join(h.bin, "onid"), nil }
	t.Cleanup(func() { client.DaemonPath = daemonPath })
	t.Cleanup(h.reap)
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("onid and keeper output:\n%s", h.daemonLog.String())
		}
	})
	return h
}

// baseEnv is the whole environment every process of the scenario starts
// from: nothing of the person's own session.
func (h *home) baseEnv() []string {
	return []string{
		"HOME=" + h.dir,
		"USER=" + os.Getenv("USER"),
		"LOGNAME=" + os.Getenv("USER"),
		"LANG=C.UTF-8",
		"PATH=" + h.bin + ":/usr/local/bin:/usr/bin:/bin",
		"XDG_RUNTIME_DIR=" + h.runtime,
		"XDG_CONFIG_HOME=" + filepath.Join(h.dir, ".config"),
		"XDG_DATA_HOME=" + filepath.Join(h.dir, ".local", "share"),
		"XDG_STATE_HOME=" + filepath.Join(h.dir, ".local", "state"),
		"XDG_CACHE_HOME=" + filepath.Join(h.dir, ".cache"),
	}
}

// daemonEnv is what the shell hands onid, plus one secret-looking variable
// that must never reach a harness or a program.
func (h *home) daemonEnv() []string {
	env := append(h.baseEnv(), daemonSecretName+"="+daemonSecretValue)
	return append(env, h.extraEnv...)
}

// oniOn reads oni.on the way the shell's settings watcher does.
func (h *home) oniOn() bool {
	var v struct {
		Oni struct {
			On bool `json:"on"`
		} `json:"oni"`
	}
	data, err := os.ReadFile(h.settingsPath())
	return err == nil && json.Unmarshal(data, &v) == nil && v.Oni.On
}

func (h *home) settingsPath() string {
	return filepath.Join(h.dir, ".config", "ryoku", "shell.json")
}

func (h *home) writeSettings(v map[string]any) {
	data, err := json.MarshalIndent(v, "", "  ")
	must(h.t, err)
	must(h.t, os.WriteFile(h.settingsPath(), data, 0o600))
}

// settings reads shell.json back.
func (h *home) settings() map[string]any {
	var v map[string]any
	data, err := os.ReadFile(h.settingsPath())
	must(h.t, err)
	must(h.t, json.Unmarshal(data, &v))
	return v
}

// track remembers a process the scenario started, with its start time, so
// the cleanup ends exactly that process and never one that took its pid.
func (h *home) track(pid int) {
	h.mu.Lock()
	h.pids[pid] = procStart(pid)
	h.mu.Unlock()
}

// alive reports whether pid is still the process track saw.
func (h *home) alive(pid int) bool {
	h.mu.Lock()
	start, ok := h.pids[pid]
	h.mu.Unlock()
	now := procStart(pid)
	return now != "" && (!ok || now == start)
}

func (h *home) reap() {
	h.mu.Lock()
	pids := make(map[int]string, len(h.pids))
	for pid, start := range h.pids {
		pids[pid] = start
	}
	h.mu.Unlock()
	deadline := time.Now().Add(5 * time.Second)
	for pid, start := range pids {
		for time.Now().Before(deadline) && start != "" && procStart(pid) == start {
			time.Sleep(50 * time.Millisecond)
		}
		if start != "" && procStart(pid) == start {
			h.t.Errorf("process %d of this scenario outlived it; ending it", pid)
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}
}

// procStart is a process's start time in clock ticks, or "" when it is gone.
func procStart(pid int) string {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return ""
	}
	s := string(data)
	i := strings.LastIndexByte(s, ')')
	if i < 0 {
		return ""
	}
	fields := strings.Fields(s[i+1:])
	if len(fields) < 20 || fields[0] == "Z" {
		return ""
	}
	return fields[19]
}

// procParent is a process's parent pid, or 0 when it is gone.
func procParent(pid int) int {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0
	}
	s := string(data)
	fields := strings.Fields(s[strings.LastIndexByte(s, ')')+1:])
	if len(fields) < 2 {
		return 0
	}
	ppid, _ := strconv.Atoi(fields[1])
	return ppid
}

// capture keeps output for the final secret sweep.
func (h *home) capture(label, text string) {
	h.mu.Lock()
	h.outputs = append(h.outputs, capturedOutput{label, text})
	h.mu.Unlock()
}

// result is one finished ryoni.
type result struct {
	stdout string
	stderr string
	code   int
}

func (r result) String() string {
	return "exit " + strconv.Itoa(r.code) + "\nstdout: " + r.stdout + "\nstderr: " + r.stderr
}

type runOpts struct {
	stdin string
	dir   string
	env   []string
}

// ryoni runs the CLI in the scenario's environment.
func (h *home) ryoni(opts runOpts, args ...string) result {
	h.t.Helper()
	return h.run(opts, append([]string{filepath.Join(h.bin, "ryoni")}, args...)...)
}

// run runs a program in the scenario's environment with a cleared
// environment plus opts.env.
func (h *home) run(opts runOpts, argv ...string) result {
	h.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = append(h.baseEnv(), "TERM=dumb")
	cmd.Env = append(cmd.Env, opts.env...)
	cmd.Dir = opts.dir
	if cmd.Dir == "" {
		cmd.Dir = h.work
	}
	cmd.Stdin = strings.NewReader(opts.stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = 5 * time.Second
	err := cmd.Start()
	if err != nil {
		h.t.Fatalf("could not start %s: %v", argv[0], err)
	}
	h.track(cmd.Process.Pid)
	err = cmd.Wait()
	r := result{stdout: stdout.String(), stderr: stderr.String()}
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		r.code = exit.ExitCode()
	case err != nil:
		h.t.Fatalf("%s: %v", argv[0], err)
	}
	h.capture(strings.Join(argv, " "), r.stdout+r.stderr)
	h.t.Logf("$ %s\n%s", strings.Join(argv[1:], " "), r)
	return r
}

// dial reaches one side of onid from this test process, as the app does.
func (h *home) dial(t *testing.T, side wire.Side) *client.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	conn, err := client.DialWith(ctx, side, nil)
	if err != nil {
		t.Fatalf("could not reach the %s side: %v", side, err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// call sends one request on conn.
func call(t *testing.T, conn *client.Conn, op string, args, out any) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	return conn.Call(ctx, op, args, out)
}

// mustCall sends one request and fails the test on an error.
func mustCall(t *testing.T, conn *client.Conn, op string, args, out any) {
	t.Helper()
	if err := call(t, conn, op, args, out); err != nil {
		t.Fatalf("%s: %v", op, err)
	}
}

// waitFor polls cond until it holds or the limit passes.
func waitFor(t *testing.T, limit time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out after %s waiting for %s", limit, what)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// promptLog reads what the prompt stand-in was asked.
func (h *home) promptLog() []promptEntry {
	data, err := os.ReadFile(filepath.Join(h.dir, "prompt-log.jsonl"))
	if os.IsNotExist(err) {
		return nil
	}
	must(h.t, err)
	var out []promptEntry
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		var e promptEntry
		must(h.t, json.Unmarshal([]byte(line), &e))
		out = append(out, e)
	}
	return out
}

type promptEntry struct {
	Question struct {
		Kind      string   `json:"kind"`
		Title     string   `json:"title"`
		Lines     []string `json:"lines"`
		Requester string   `json:"requester"`
		Item      string   `json:"item"`
		Target    string   `json:"target"`
		Choices   []string `json:"choices"`
		Attempt   int      `json:"attempt"`
	} `json:"question"`
	Answered string          `json:"answered"`
	Verdict  json.RawMessage `json:"verdict"`
}

// scriptPrompt sets the answers the prompt stand-in gives, in order, from
// the next question on.
func (h *home) scriptPrompt(answers ...map[string]any) {
	asked := len(h.promptLog())
	list := make([]map[string]any, asked, asked+len(answers))
	for i := range list {
		list[i] = map[string]any{"cancel": true}
	}
	list = append(list, answers...)
	data, err := json.Marshal(list)
	must(h.t, err)
	must(h.t, os.WriteFile(filepath.Join(h.dir, "prompt-script.json"), data, 0o600))
}
