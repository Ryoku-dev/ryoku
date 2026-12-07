package local

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Limits of the local decider.
const (
	// DeciderMaxBytes is the largest decision model file the local decider
	// runs: a decision model is a classifier, and one past this is a chat
	// model or wastes the memory a decision never needs.
	DeciderMaxBytes = 600_000_000
	// DeciderIdleSeconds is how long llama-server keeps the model in memory
	// with no request; it then frees the weights and cache and reloads them
	// on the next decision.
	DeciderIdleSeconds = 120
	// deciderContext is the context window and batch: a routing state is the
	// last message cut to 4,000 characters plus the questions, and some
	// decision models (laya) read the whole prompt in one batch.
	deciderContext = 1024
	// deciderReady bounds how long the server may take to load the model.
	deciderReady = 60 * time.Second
	// deciderStop is how long the server has to end after it is asked to.
	deciderStop = 5 * time.Second
	// logTail is how much of the server's output is kept to explain a
	// failed start.
	logTail = 4 << 10
)

// DeciderAlias is the model id the local decider answers to.
const DeciderAlias = "decider"

// DeciderConfig is how the local decider is run.
type DeciderConfig struct {
	// Binary is the llama-server to run; empty finds llama-server on PATH.
	Binary string
	// Model is the decision model file, a GGUF.
	Model string
}

// DeciderArgs is the command line the local decider runs with: the model
// under the alias the adapter asks for, loopback only, a 1,024-token
// window read in one batch, one slot, the built-in web app off, and sleep
// after DeciderIdleSeconds without a request.
func DeciderArgs(model string, port, threads int) []string {
	window := strconv.Itoa(deciderContext)
	return []string{
		"-m", model, "--alias", DeciderAlias,
		"--host", "127.0.0.1", "--port", strconv.Itoa(port),
		"-c", window, "-b", window, "-ub", window, "-np", "1",
		"-t", strconv.Itoa(threads),
		"--sleep-idle-seconds", strconv.Itoa(DeciderIdleSeconds),
		"--no-webui",
	}
}

// deciderThreads is the CPU threads a decision takes: a classifier gains
// little past four, and the person's work keeps the rest.
func deciderThreads() int {
	return max(1, min(4, runtime.NumCPU()))
}

// CheckModel refuses a decision model file that is missing, not a regular
// file or over DeciderMaxBytes.
func CheckModel(path string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("The decision model must be given by its full path, not %q.", path)
	}
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("There is no decision model file at %s.", path)
	case err != nil:
		return fmt.Errorf("The decision model file %s cannot be read: %v.", path, err)
	case !info.Mode().IsRegular():
		return fmt.Errorf("%s is not a model file.", path)
	case info.Size() > DeciderMaxBytes:
		return fmt.Errorf("The decision model %s is %d MB; the local decider runs files up to %d MB, so it is not a decision model or wastes memory.",
			filepath.Base(path), info.Size()/1_000_000, DeciderMaxBytes/1_000_000)
	}
	return nil
}

// findServer is the llama-server to run: the path given, which must be an
// executable file, or llama-server on PATH. Oni never installs llama.cpp.
func findServer(binary string) (string, error) {
	if binary == "" {
		path, err := exec.LookPath("llama-server")
		if err != nil {
			return "", errors.New("llama-server was not found on PATH. Install llama.cpp, or give the path to llama-server.")
		}
		return path, nil
	}
	if !filepath.IsAbs(binary) {
		return "", fmt.Errorf("llama-server must be given by its full path, not %q.", binary)
	}
	info, err := os.Stat(binary)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return "", fmt.Errorf("There is no runnable llama-server at %s.", binary)
	}
	return binary, nil
}

// DeciderRuntime runs the local decider: one llama-server on loopback with
// the person's decision model. Nothing runs until Start; Stop ends it.
type DeciderRuntime struct {
	mu  sync.Mutex
	cfg DeciderConfig
	// gen counts starts and stops, so a start that a stop overtook ends the
	// server it made instead of keeping it
	gen      int
	starting bool
	proc     *process
	lastErr  string
}

// process is one running llama-server.
type process struct {
	cmd    *exec.Cmd
	url    string
	exited chan struct{}
	out    *tail
}

// DeciderStatus is what the runtime is doing.
type DeciderStatus struct {
	Running  bool
	Starting bool
	// URL is where the server answers, empty while it is not running.
	URL    string
	PID    int
	Binary string
	Model  string
	// RSS is the server's resident memory in bytes, 0 when unknown.
	RSS int64
	// Error says why the last start failed or the server ended, empty when
	// nothing went wrong.
	Error string
}

// Start runs the decider with cfg and waits until it answers, returning
// its address. A server already running with cfg is kept; one with
// another cfg is stopped first. The lock is not held while the model
// loads, so Status and Stop answer at once.
func (r *DeciderRuntime) Start(ctx context.Context, cfg DeciderConfig) (string, error) {
	r.mu.Lock()
	if r.runningLocked() && r.cfg == cfg {
		url := r.proc.url
		r.mu.Unlock()
		return url, nil
	}
	r.stopLocked()
	r.gen++
	gen := r.gen
	r.cfg, r.starting = cfg, true
	r.mu.Unlock()

	proc, err := launch(ctx, cfg)

	r.mu.Lock()
	defer r.mu.Unlock()
	if gen != r.gen {
		if proc != nil {
			terminate(proc.cmd, proc.exited)
		}
		return "", errors.New("The local decider was stopped while it started.")
	}
	r.starting = false
	if err != nil {
		r.lastErr = err.Error()
		return "", err
	}
	r.proc, r.lastErr = proc, ""
	return proc.url, nil
}

// launch starts llama-server with cfg and waits until it answers.
func launch(ctx context.Context, cfg DeciderConfig) (*process, error) {
	binary, err := findServer(cfg.Binary)
	if err != nil {
		return nil, err
	}
	if err := CheckModel(cfg.Model); err != nil {
		return nil, err
	}
	port, err := freePort()
	if err != nil {
		return nil, fmt.Errorf("No loopback port is free for the local decider: %v.", err)
	}
	cmd := exec.Command(binary, DeciderArgs(cfg.Model, port, deciderThreads())...)
	// the server needs nothing of the daemon's environment, and must not
	// see anything in it
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "LANG=C.UTF-8"}
	cmd.Dir = filepath.Dir(binary)
	out := &tail{}
	cmd.Stdout, cmd.Stderr = out, out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGTERM}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("llama-server could not be started: %v.", err)
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	url := "http://127.0.0.1:" + strconv.Itoa(port)
	if err := waitReady(ctx, url, exited); err != nil {
		terminate(cmd, exited)
		if line := out.last(); line != "" {
			return nil, fmt.Errorf("%s llama-server said: %s", err.Error(), line)
		}
		return nil, err
	}
	return &process{cmd: cmd, url: url, exited: exited, out: out}, nil
}

// Stop ends the decider, if it runs or starts.
func (r *DeciderRuntime) Stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.gen++
	r.starting = false
	r.stopLocked()
}

func (r *DeciderRuntime) stopLocked() {
	if r.proc == nil {
		return
	}
	terminate(r.proc.cmd, r.proc.exited)
	r.proc = nil
}

// URL is where the running decider answers, empty when it does not run or
// has ended.
func (r *DeciderRuntime) URL() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.runningLocked() {
		return ""
	}
	return r.proc.url
}

func (r *DeciderRuntime) runningLocked() bool {
	if r.proc == nil {
		return false
	}
	select {
	case <-r.proc.exited:
		r.lastErr = "llama-server ended."
		if line := r.proc.out.last(); line != "" {
			r.lastErr = "llama-server ended: " + line
		}
		r.proc = nil
		return false
	default:
		return true
	}
}

// Status is what the runtime is doing now.
func (r *DeciderRuntime) Status() DeciderStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	st := DeciderStatus{Starting: r.starting, Binary: r.cfg.Binary, Model: r.cfg.Model, Error: r.lastErr}
	if r.runningLocked() {
		st.Running, st.URL, st.PID, st.Binary = true, r.proc.url, r.proc.cmd.Process.Pid, r.proc.cmd.Path
		st.RSS = residentBytes(st.PID)
	}
	st.Error = r.lastErr
	return st
}

// terminate asks the server's process group to end, and kills it when it
// has not after deciderStop.
func terminate(cmd *exec.Cmd, exited <-chan struct{}) {
	pgid := cmd.Process.Pid
	_ = syscall.Kill(-pgid, syscall.SIGTERM)
	select {
	case <-exited:
	case <-time.After(deciderStop):
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
		<-exited
	}
}

// waitReady waits until the server's /health says it loaded the model.
func waitReady(ctx context.Context, url string, exited <-chan struct{}) error {
	ctx, cancel := context.WithTimeout(ctx, deciderReady)
	defer cancel()
	client := &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 2 * time.Second}
	defer client.CloseIdleConnections()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url+"/health", nil)
		if err != nil {
			return err
		}
		if resp, err := client.Do(req); err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		select {
		case <-exited:
			return errors.New("llama-server ended before it loaded the decision model.")
		case <-ctx.Done():
			return fmt.Errorf("llama-server did not load the decision model within %d seconds.", int(deciderReady/time.Second))
		case <-tick.C:
		}
	}
}

// freePort is a loopback port nothing listens on now.
func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// residentBytes is a process's resident memory, from /proc.
func residentBytes(pid int) int64 {
	data, err := os.ReadFile(procDir + "/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return 0
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if rest, ok := strings.CutPrefix(line, "VmRSS:"); ok {
			fields := strings.Fields(rest)
			if len(fields) > 0 {
				kb, _ := strconv.ParseInt(fields[0], 10, 64)
				return kb << 10
			}
		}
	}
	return 0
}

// tail keeps the last bytes a process wrote.
type tail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > logTail {
		t.buf = t.buf[len(t.buf)-logTail:]
	}
	return len(p), nil
}

// last is the last line that says anything.
func (t *tail) last() string {
	if t == nil {
		return ""
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	lines := bytes.Split(bytes.TrimSpace(t.buf), []byte("\n"))
	for i := len(lines) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(string(lines[i])); line != "" {
			return line
		}
	}
	return ""
}
