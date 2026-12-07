package browser

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"ryoku/oni/wire"
)

// EngineChrome is the Engine name of Oni's own Chrome for Testing.
const EngineChrome = "chrome-for-testing"

// pathBrowsers are the Chromium-family programs Oni looks for on PATH, in
// order. Each speaks the Chrome DevTools Protocol.
var pathBrowsers = []string{
	"chromium", "chromium-browser", "google-chrome-stable", "google-chrome", "chrome",
	"brave-browser", "brave", "microsoft-edge-stable", "thorium-browser",
}

var (
	errNoEngine    = wire.NewError(wire.CodeUnavailable, "No Chromium-family browser was found. Install Chromium, or Chrome for Testing in Oni's settings.")
	errEngineStart = wire.NewError(wire.CodeUnavailable, "Oni's browser did not start. The details are in Oni's own log.")
)

// engine is the browser program Oni starts.
type engine struct {
	name string // EngineChrome or the program's path
	exe  string
	// shell is a headless-only build that takes no --headless option.
	shell bool
}

// browserProc is one running browser Oni started and the bridge that
// carries its DevTools pipe into the bridge's own network namespace.
type browserProc struct {
	cmd  *exec.Cmd
	done chan struct{}
	tail *tailBuffer
	// bridge serves cdp inside its namespace; ns is its pid, which
	// agent-browser joins; lifeline ends it when closed.
	bridge     *exec.Cmd
	bridgeDone chan struct{}
	lifeline   *os.File
	cdp        string
	ns         int
}

var errNoNamespace = wire.NewError(wire.CodeUnsupported, "This system does not let Oni give its browser a private network namespace, so browser use cannot start. Oni does not open a browser control port anyone on this machine could reach.")

// startEngine starts e with Oni's profile and its DevTools on a pipe, then
// the bridge, and returns once the browser answered through the bridge.
// No TCP port is opened outside the bridge's namespace.
func startEngine(ctx context.Context, e engine, lay layout, bridge []string, timeout time.Duration) (*browserProc, error) {
	for _, dir := range []string{lay.profile(), lay.home(), lay.downloads()} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	os.Remove(filepath.Join(lay.profile(), "DevToolsActivePort"))
	// toBrowser carries commands to the browser's fd 3, fromBrowser its
	// replies from its fd 4.
	toR, toW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	fromR, fromW, err := os.Pipe()
	if err != nil {
		toR.Close()
		toW.Close()
		return nil, err
	}
	defer toR.Close()
	defer toW.Close()
	defer fromR.Close()
	defer fromW.Close()
	args := []string{
		"--user-data-dir=" + lay.profile(),
		"--remote-debugging-pipe",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-crash-reporter",
		"--disable-breakpad",
		"--password-store=basic",
		"--use-mock-keychain",
		"--disable-background-networking",
		"--disable-component-update",
		"--disable-sync",
		"--disable-default-apps",
		"--disable-features=Translate,MediaRouter,OptimizationHints",
		"--mute-audio",
		"about:blank",
	}
	if !e.shell {
		args = append([]string{"--headless=new"}, args...)
	}
	cmd := exec.Command(e.exe, args...)
	cmd.Dir = lay.home()
	cmd.Env = engineEnv(lay)
	tail := &tailBuffer{limit: 8 << 10}
	cmd.Stdout, cmd.Stderr = tail, tail
	cmd.ExtraFiles = []*os.File{toR, fromW}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p := &browserProc{cmd: cmd, done: make(chan struct{}), tail: tail}
	go func() {
		cmd.Wait()
		close(p.done)
	}()
	if err := p.startBridge(ctx, bridge, fromR, toW, timeout); err != nil {
		p.stop(lay)
		return nil, err
	}
	return p, nil
}

// startBridge runs the bridge in a new user and network namespace with the
// browser's pipe ends and waits for its "ready <port>".
func (p *browserProc) startBridge(ctx context.Context, argv []string, from, to *os.File, timeout time.Duration) error {
	lifeR, lifeW, err := os.Pipe()
	if err != nil {
		return err
	}
	defer lifeR.Close()
	out, outW, err := os.Pipe()
	if err != nil {
		lifeW.Close()
		return err
	}
	defer out.Close()
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Args[0] = "onid"
	cmd.Env = []string{"ONID_ROLE=" + BridgeRole}
	cmd.Stdin = lifeR
	cmd.Stdout = outW
	cmd.Stderr = p.tail
	cmd.ExtraFiles = []*os.File{from, to}
	uid, gid := os.Getuid(), os.Getgid()
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags:  syscall.CLONE_NEWUSER | syscall.CLONE_NEWNET,
		UidMappings: []syscall.SysProcIDMap{{ContainerID: uid, HostID: uid, Size: 1}},
		GidMappings: []syscall.SysProcIDMap{{ContainerID: gid, HostID: gid, Size: 1}},
		// lo comes up down in a new namespace; the bridge needs this one
		// capability, inside its own namespace only, to bring it up.
		AmbientCaps: []uintptr{unix.CAP_NET_ADMIN},
		Setpgid:     true,
		Pdeathsig:   syscall.SIGKILL,
	}
	err = cmd.Start()
	outW.Close()
	if err != nil {
		lifeW.Close()
		fmt.Fprintf(p.tail, "\nthe bridge did not start: %v", err)
		return errNoNamespace
	}
	p.bridge, p.lifeline, p.ns, p.bridgeDone = cmd, lifeW, cmd.Process.Pid, make(chan struct{})
	go func() {
		cmd.Wait()
		close(p.bridgeDone)
	}()
	line := make(chan string, 1)
	go func() {
		s, _ := bufio.NewReader(out).ReadString('\n')
		line <- s
	}()
	select {
	case s := <-line:
		port, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(s, "ready ")))
		if !strings.HasPrefix(s, "ready ") || err != nil || port <= 0 || port > 65535 {
			return fmt.Errorf("the browser bridge did not get ready: %s", p.tail.String())
		}
		p.cdp = "ws://127.0.0.1:" + strconv.Itoa(port) + bridgePath
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(timeout):
		return fmt.Errorf("the browser bridge was not ready in %s: %s", timeout, p.tail.String())
	}
}

// engineEnv is the browser's whole environment: the daemon's PATH and
// locale, and a home of Oni's own, so no launcher reads the person's flags
// file or writes into their configuration. There is no display: the
// browser is headless.
func engineEnv(lay layout) []string {
	home := lay.home()
	env := []string{
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"XDG_CACHE_HOME=" + filepath.Join(home, ".cache"),
		"XDG_DATA_HOME=" + filepath.Join(home, ".local", "share"),
		"PATH=" + os.Getenv("PATH"),
	}
	for _, name := range []string{"LANG", "LANGUAGE", "LC_ALL", "LC_CTYPE", "LC_MESSAGES", "TZ"} {
		if v, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+v)
		}
	}
	return env
}

// stop ends the browser's process group, politely first, then any process
// still running with Oni's profile, then the bridge.
func (p *browserProc) stop(lay layout) {
	if p == nil {
		return
	}
	pgid := p.cmd.Process.Pid
	syscall.Kill(-pgid, syscall.SIGTERM)
	select {
	case <-p.done:
	case <-time.After(3 * time.Second):
		syscall.Kill(-pgid, syscall.SIGKILL)
		<-p.done
	}
	syscall.Kill(-pgid, syscall.SIGKILL)
	killProfileProcesses(lay.profile())
	if p.bridge != nil {
		p.lifeline.Close()
		select {
		case <-p.bridgeDone:
		case <-time.After(2 * time.Second):
			syscall.Kill(-p.bridge.Process.Pid, syscall.SIGKILL)
			<-p.bridgeDone
		}
	}
}

// alive reports whether both the browser and its bridge still run.
func (p *browserProc) alive() bool {
	select {
	case <-p.done:
		return false
	case <-p.bridgeDone:
		return false
	default:
		return true
	}
}

// killProfileProcesses kills this user's processes whose command line names
// Oni's profile, the helpers a browser may leave outside its group.
func killProfileProcesses(profile string) {
	for _, pid := range ownPids() {
		cmdline, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "cmdline"))
		if err == nil && NamesProfile(cmdline, profile) {
			syscall.Kill(pid, syscall.SIGKILL)
		}
	}
}

// NamesProfile reports whether a /proc cmdline passes --user-data-dir with
// exactly profile. Chromium rewrites its helpers' titles into one line with
// spaces, so the option may end in a NUL, a space or the end of the text.
func NamesProfile(cmdline []byte, profile string) bool {
	want := []byte("--user-data-dir=" + profile)
	for rest := cmdline; ; {
		i := bytes.Index(rest, want)
		if i < 0 {
			return false
		}
		after := rest[i+len(want):]
		if len(after) == 0 || after[0] == 0 || after[0] == ' ' {
			return true
		}
		rest = after
	}
}

// ownPids lists the processes of the current user, other than this one.
func ownPids() []int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	uid := uint32(os.Getuid())
	self := os.Getpid()
	var pids []int
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == self {
			continue
		}
		info, err := os.Stat(filepath.Join("/proc", e.Name()))
		if err != nil {
			continue
		}
		if st, ok := info.Sys().(*syscall.Stat_t); ok && st.Uid == uid {
			pids = append(pids, pid)
		}
	}
	return pids
}

// processRSS sums the resident memory of pid and every descendant, in bytes.
func processRSS(root int) int64 {
	children := map[int][]int{}
	for _, pid := range ownPids() {
		if ppid, ok := parentPid(pid); ok {
			children[ppid] = append(children[ppid], pid)
		}
	}
	var total int64
	queue := []int{root}
	seen := map[int]bool{}
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		if seen[pid] {
			continue
		}
		seen[pid] = true
		total += rssOf(pid)
		queue = append(queue, children[pid]...)
	}
	return total
}

func parentPid(pid int) (int, bool) {
	b, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return 0, false
	}
	i := bytes.LastIndexByte(b, ')')
	if i < 0 {
		return 0, false
	}
	fields := strings.Fields(string(b[i+1:]))
	if len(fields) < 2 {
		return 0, false
	}
	ppid, err := strconv.Atoi(fields[1])
	return ppid, err == nil
}

func rssOf(pid int) int64 {
	f, err := os.Open(filepath.Join("/proc", strconv.Itoa(pid), "status"))
	if err != nil {
		return 0
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		if rest, ok := strings.CutPrefix(s.Text(), "VmRSS:"); ok {
			fields := strings.Fields(rest)
			if len(fields) > 0 {
				kb, _ := strconv.ParseInt(fields[0], 10, 64)
				return kb << 10
			}
		}
	}
	return 0
}

// findEngine picks the browser: Oni's Chrome for Testing when it is
// installed, else the first Chromium-family program on PATH.
func findEngine(lay layout, pin ChromeArtifact, havePin bool, lookPath func(string) (string, error)) (engine, error) {
	if havePin {
		exe := lay.chromeExe(pin)
		if _, err := os.Lstat(exe); err == nil {
			return engine{name: EngineChrome, exe: exe, shell: true}, nil
		}
	}
	for _, name := range pathBrowsers {
		if p, err := lookPath(name); err == nil {
			return engine{name: p, exe: p}, nil
		}
	}
	return engine{}, errNoEngine
}

// tailBuffer keeps the last bytes a process wrote, for the log.
type tailBuffer struct {
	mu    sync.Mutex
	buf   []byte
	limit int
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if over := len(t.buf) - t.limit; over > 0 {
		t.buf = append(t.buf[:0], t.buf[over:]...)
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(t.buf))
}
