package main

// The locked box: where a received card's QML runs. Two bubblewrap sandboxes share one folder
// with a Wayland socket. Weston runs in the first, with no home and no display hardware, and
// the card's QML runs in the second as weston's only client. Neither can reach the network,
// the user's files, D-Bus, the user's Wayland socket or sound. ryoku-hub supervises both
// from inside one systemd scope, which holds the memory, task and CPU limits.
import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// The render and play caps are variables only so tests can shorten them.
var (
	cardboxRenderSeconds = 30
	cardboxPlaySeconds   = 30 * 60
)

const (
	cardboxWestonConf  = "weston.ini"
	cardboxWestonTitle = "WL Untrusted card" // weston wants output names to start with WL
	// play: nothing but the card, which fills the window, and no shortcuts of weston's own
	cardboxWestonIni = "[output]\nname=" + cardboxWestonTitle + "\n" +
		"[shell]\npanel-position=none\nlocking=false\nbackground-color=0xff000000\n" +
		"startup-animation=none\nanimation=none\nclose-animation=none\nbinding-modifier=none\n" +
		"[input-method]\npath=\n"
	cardboxWidth       = 315
	cardboxHeight      = 440
	cardboxFrames      = 24
	cardboxLoopSeconds = 3
)

// cardboxModules is every Qt module a card may import. Nothing else is bound, so any other
// import simply does not load in the box. This matches cardfileDrawingImports.
var cardboxModules = []string{
	"builtins.qmltypes", "jsroot.qmltypes", "QtQml/libqmlplugin.so", "QtQml/plugins.qmltypes", "QtQml/qmldir", "QtQml/Models", "QML", "QtQuick/qmldir", "QtQuick/plugins.qmltypes",
	"QtQuick/libqtquick2plugin.so", "QtQuick/Shapes", "QtQuick/Effects", "QtQuick/Particles", "QtQuick/Window",
	"QtQuick3D", "QtMultimedia", "Qt5Compat/GraphicalEffects",
}

// cardboxJob is what the supervisor needs. It is written by ryoku-hub, never by a card.
type cardboxJob struct {
	Mode    string `json:"mode"` // render or play
	Bwrap   string `json:"bwrap"`
	Weston  string `json:"weston"`
	QtDir   string `json:"qtDir"` // for example /usr/lib/qt6
	Card    string `json:"card"`  // the unpacked card, bound read only
	Host    string `json:"host"`  // the folder holding Host.qml, bound read only
	Out     string `json:"out"`   // the only writable folder the card sees
	Sock    string `json:"sock"`  // weston's socket folder
	Outer   string `json:"outer"` // play: the user's Wayland socket, an absolute path
	Seconds int    `json:"seconds"`
	Arg     string `json:"arg"` // the one JSON argument of Host.qml
	Width   int    `json:"width"`
	Height  int    `json:"height"`
}

// The init hook also runs in the test binary, so tests exercise the real supervisor.
func init() {
	if len(os.Args) > 1 && os.Args[1] == "__card-box" {
		if os.Getenv("RYOKU_CARD_BOX") != "1" {
			os.Exit(2)
		}
		var job cardboxJob
		err := json.NewDecoder(os.Stdin).Decode(&job)
		if err == nil {
			err = cardboxSupervise(job)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
}

func cardboxBase() []string {
	args := []string{
		"--unshare-all", "--unshare-user", "--disable-userns", "--die-with-parent", "--new-session", "--cap-drop", "ALL", "--clearenv",
		"--setenv", "HOME", "/tmp", "--setenv", "XDG_RUNTIME_DIR", "/sock", "--setenv", "LANG", "C.UTF-8",
		"--ro-bind", "/usr", "/usr", "--symlink", "usr/lib", "/lib", "--symlink", "usr/lib", "/lib64", "--symlink", "usr/bin", "/bin",
		"--proc", "/proc", "--dev", "/dev", "--size", "67108864", "--tmpfs", "/tmp",
		"--ro-bind", "/etc/fonts", "/etc/fonts", "--ro-bind", "/etc/ld.so.cache", "/etc/ld.so.cache",
	}
	// Machine and host identifiers a card has no use for. /proc/<pid>/mountinfo of the box's own
	// processes still names the host's root device: that one leak is accepted and documented.
	for _, f := range cardboxProcMasked {
		args = append(args, "--ro-bind", "/dev/null", f)
	}
	return args
}

var cardboxProcMasked = []string{"/proc/cpuinfo", "/proc/meminfo", "/proc/version", "/proc/sys/kernel/random/boot_id",
	"/proc/sys/kernel/hostname", "/proc/1/cmdline", "/proc/1/mountinfo", "/proc/1/environ"}

func cardboxWestonArgs(j cardboxJob) []string {
	args := append(cardboxBase(), cardboxHideQt5()...)
	args = append(args, "--tmpfs", "/usr/bin", "--tmpfs", j.QtDir, "--ro-bind", j.Weston, "/usr/bin/weston", "--bind", j.Sock, "/sock")
	size := []string{"--width=" + strconv.Itoa(j.Width), "--height=" + strconv.Itoa(j.Height)}
	backend := []string{"--backend=headless"}
	if j.Mode == "play" {
		args = append(args, "--ro-bind", j.Outer, "/outer")
		backend = []string{"--backend=wayland", "--display=/outer"}
	}
	args = append(args, "--", "/usr/bin/weston")
	args = append(args, backend...)
	args = append(args, size...)
	if j.Mode == "play" {
		// The outer window is titled "Weston Compositor - <output name>" by weston itself, out of
		// the card's reach. The config names the output. Not the kiosk shell: under Weston 16 it
		// draws before the desktop has answered, and the desktop closes the window for it.
		return append(args, "--renderer=pixman", "--shell=desktop", "--socket=card", "--config=/sock/"+cardboxWestonConf, "--idle-time=0")
	}
	return append(args, "--renderer=pixman", "--shell=kiosk", "--socket=card", "--no-config", "--idle-time=0")
}

// cardboxHideQt5 empties the Qt 5.15 tree (modules and plugins) that sits beside Qt 6 and is
// bound with /usr, so a card cannot import it by file path.
func cardboxHideQt5() (args []string) {
	for _, d := range []string{"/usr/lib/qt", "/usr/lib64/qt"} {
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			args = append(args, "--tmpfs", d)
		}
	}
	return args
}

func cardboxQmlArgs(j cardboxJob) []string {
	args := append(cardboxBase(), "--tmpfs", "/usr/bin", "--tmpfs", "/usr/local", "--tmpfs", "/usr/share")
	args = append(args, "--tmpfs", j.QtDir+"/bin", "--ro-bind", j.QtDir+"/bin/qml", j.QtDir+"/bin/qml", "--tmpfs", j.QtDir+"/qml")
	for _, dir := range []string{"/usr/share/fonts", "/usr/share/fontconfig", "/usr/share/glvnd", "/usr/share/X11/xkb"} {
		args = append(args, "--ro-bind-try", dir, dir)
	}
	args = append(args, cardboxHideQt5()...)
	for _, m := range cardboxModules {
		args = append(args, "--ro-bind-try", j.QtDir+"/qml/"+m, j.QtDir+"/qml/"+m)
	}
	args = append(args, "--ro-bind", j.Sock, "/sock", "--ro-bind", j.Card, "/card", "--ro-bind", j.Host, "/host")
	if j.Mode == "play" {
		args = append(args, "--size", "1048576", "--tmpfs", "/out") // a play keeps nothing, so a card gets no disk
	} else {
		args = append(args, "--bind", j.Out, "/out") // capped by cardboxWatch
	}
	for k, v := range map[string]string{
		"WAYLAND_DISPLAY": "card", "QT_QPA_PLATFORM": "wayland", "LIBGL_ALWAYS_SOFTWARE": "1", "QSG_RHI_BACKEND": "opengl",
		"QML_DISABLE_DISK_CACHE": "1", "QT_FORCE_STDERR_LOGGING": "1", "QT_LOGGING_RULES": "*.debug=false;qml.debug=true;js.debug=true",
	} {
		args = append(args, "--setenv", k, v)
	}
	return append(args, "--", j.QtDir+"/bin/qml", "/host/Host.qml", "--", j.Arg)
}

type cardbox struct {
	cmd  *exec.Cmd
	done chan error
	log  *mediaDiagnostic
}

// startCardbox runs bwrap with the seccomp filter on file descriptor 3, in its own process group.
func startCardbox(bwrap string, args []string, filter []byte) (*cardbox, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	_, err = w.Write(filter)
	w.Close()
	if err != nil {
		r.Close()
		return nil, err
	}
	b := &cardbox{log: &mediaDiagnostic{}, done: make(chan error, 1)}
	b.cmd = exec.Command(bwrap, append([]string{"--seccomp", "3"}, args...)...)
	b.cmd.Env = []string{"PATH=/usr/bin:/bin"}
	b.cmd.ExtraFiles = []*os.File{r}
	b.cmd.Stdout, b.cmd.Stderr = b.log, b.log
	b.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	err = b.cmd.Start()
	r.Close()
	if err != nil {
		return nil, err
	}
	go func() { b.done <- b.cmd.Wait() }()
	return b, nil
}

// kill ends the whole group. The sandbox's init dies with bwrap, which takes its namespace along.
func (b *cardbox) kill() {
	if b == nil {
		return
	}
	_ = syscall.Kill(-b.cmd.Process.Pid, syscall.SIGKILL)
	select {
	case err := <-b.done:
		b.done <- err
	case <-time.After(3 * time.Second):
	}
}

const (
	cardboxMemoryMax = 1536 << 20 // the scope's MemoryMax; enforced here too, since the rlimit fallback has none
	cardboxTasksMax  = 512
)

// cardboxTree returns the resident bytes and the thread count of pid and everything under it.
func cardboxTree(roots ...int) (rss int64, threads int) {
	kids := map[int][]int{}
	stats := map[int]int{}
	dirs, _ := filepath.Glob("/proc/[0-9]*/stat")
	for _, f := range dirs {
		raw, err := os.ReadFile(f)
		i := bytes.LastIndexByte(raw, ')')
		if err != nil || i < 0 {
			continue
		}
		var pid int
		fmt.Sscanf(filepath.Base(filepath.Dir(f)), "%d", &pid)
		// after the command name: state ppid pgrp session tty tpgid flags minflt cminflt majflt cmajflt utime stime cutime cstime priority nice threads
		fields := strings.Fields(string(raw[i+1:]))
		if len(fields) < 18 {
			continue
		}
		ppid, _ := strconv.Atoi(fields[1])
		kids[ppid] = append(kids[ppid], pid)
		stats[pid], _ = strconv.Atoi(fields[17])
	}
	page := int64(os.Getpagesize())
	for todo := roots; len(todo) > 0; {
		pid := todo[len(todo)-1]
		todo = append(todo[:len(todo)-1], kids[pid]...)
		threads += stats[pid]
		if raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/statm"); err == nil {
			var size, res int64
			fmt.Sscanf(string(raw), "%d %d", &size, &res)
			rss += res * page
		}
	}
	return rss, threads
}

// cardboxWatch ends a run that grows past its limits: memory and threads of the two sandboxes,
// and in a render the size and count of what the card writes to its out folder. The systemd scope
// holds the same memory and task limits; this is the whole defence when there is no scope, and
// the only cap on the out folder, which lives on the user's disk.
func cardboxWatch(ctx context.Context, j cardboxJob, pids func() []int) <-chan error {
	over := make(chan error, 1)
	go func() {
		for tick := time.NewTicker(150 * time.Millisecond); ; {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			if rss, threads := cardboxTree(pids()...); rss > cardboxMemoryMax || threads > cardboxTasksMax {
				over <- errors.New("the locked box was stopped: it used more memory or threads than a card may")
				return
			}
			if j.Mode != "render" {
				continue
			}
			var total int64
			entries, _ := os.ReadDir(j.Out)
			for _, e := range entries {
				if info, err := e.Info(); err == nil {
					total += info.Size()
				}
			}
			if len(entries) > cardboxFrames+1 || total > mediaOutputLimit {
				over <- errors.New("the locked box was stopped: the card wrote more than a render makes")
				return
			}
		}
	}()
	return over
}

// cardboxSupervise runs inside the limited scope. It returns when the card ends (render), when
// the window closes (play), at the deadline, or when either sandbox dies.
func cardboxSupervise(j cardboxJob) error {
	// Pdeathsig fires when the thread that started the child exits, so stay on one thread.
	runtime.LockOSThread()
	filter, err := cardboxSeccomp(runtime.GOARCH)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, time.Duration(j.Seconds)*time.Second)
	defer cancel()

	weston, err := startCardbox(j.Bwrap, cardboxWestonArgs(j), filter)
	if err != nil {
		return err
	}
	defer weston.kill()
	socket := filepath.Join(j.Sock, "card")
	for ready := false; !ready; {
		if _, e := os.Stat(socket); e == nil {
			ready = true
			break
		}
		select {
		case <-weston.done:
			return fmt.Errorf("the locked box's compositor did not start: %s", weston.log)
		case <-ctx.Done():
			return errors.New("the locked box's compositor did not start in time")
		case <-time.After(50 * time.Millisecond):
		}
	}
	card, err := startCardbox(j.Bwrap, cardboxQmlArgs(j), filter)
	if err != nil {
		return err
	}
	defer card.kill()
	over := cardboxWatch(ctx, j, func() []int { return []int{weston.cmd.Process.Pid, card.cmd.Process.Pid} })
	select {
	case err = <-over:
		return err
	case err = <-card.done:
		if j.Mode == "play" {
			return errors.New("the card stopped: " + card.log.String())
		}
		if err != nil {
			return fmt.Errorf("the card could not be drawn: %s", card.log)
		}
		return nil
	case <-weston.done:
		if j.Mode == "play" {
			return nil // the window was closed
		}
		return fmt.Errorf("the locked box's compositor stopped: %s", weston.log)
	case <-ctx.Done():
		if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return errors.New("the locked box was stopped, most likely by its memory limit")
		}
		if j.Mode == "play" {
			return nil // the play time is up
		}
		return errors.New("drawing the card took too long")
	}
}

var (
	scopeOnce  sync.Once
	scopeWorks bool
)

// cardboxScope reports whether a systemd user scope applies memory and task limits here.
// It asks the kernel's own files from inside a probe scope, because a missing controller
// leaves the property accepted and ignored.
func cardboxScope(systemdRun string) bool {
	scopeOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		probe := `p=/sys/fs/cgroup$(cut -d: -f3 /proc/self/cgroup); echo $(cat $p/memory.max $p/memory.swap.max $p/pids.max)`
		probeCmd := exec.CommandContext(ctx, systemdRun, "--user", "--scope", "--quiet", "--collect", "-p", "MemoryMax=64M", "-p", "MemorySwapMax=0", "-p", "TasksMax=32", "--", "sh", "-c", probe)
		probeCmd.Env = []string{"PATH=/usr/bin:/bin", "XDG_RUNTIME_DIR=" + cardboxRuntimeDir()}
		out, err := probeCmd.Output()
		scopeWorks = err == nil && strings.TrimSpace(string(out)) == "67108864 0 32"
	})
	return scopeWorks
}

// cardboxLauncher is the command that runs the supervisor inside its limits: a systemd scope
// when the user manager answers, else rlimits through prlimit. It refuses to run with neither.
func cardboxLauncher(seconds int, self string) ([]string, error) {
	if sd, err := exec.LookPath("systemd-run"); err == nil && cardboxScope(sd) {
		return []string{
			sd, "--user", "--scope", "--quiet", "--collect", "-p", "MemoryMax=1536M", "-p", "MemorySwapMax=0", "-p", "TasksMax=512",
			"-p", "CPUQuota=200%", "-p", "RuntimeMaxSec=" + strconv.Itoa(seconds+30), "--", self, "__card-box",
		}, nil
	}
	if pl, err := exec.LookPath("prlimit"); err == nil {
		return []string{pl, "--cpu=" + strconv.Itoa(seconds*2), "--fsize=134217728", "--nofile=1024", "--core=0", "--", self, "__card-box"}, nil
	}
	return nil, errors.New("the locked box needs systemd-run or prlimit to limit the card; refusing to draw it without limits")
}

// cardboxRun starts the supervisor under the limits and waits for it. Cancelling ctx kills the group.
func cardboxRun(ctx context.Context, j cardboxJob) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if self, err = filepath.EvalSymlinks(self); err != nil {
		return err
	}
	argv, err := cardboxLauncher(j.Seconds, self)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(j)
	if err != nil {
		return err
	}
	cmd := mediaCommand(ctx, argv[0], argv[1:])
	// Ask the supervisor to end its sandboxes first; the wait delay then kills what is left.
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = 5 * time.Second
	cmd.Env = append(cmd.Env, "RYOKU_CARD_BOX=1", "XDG_RUNTIME_DIR="+cardboxRuntimeDir())
	cmd.Stdin = strings.NewReader(string(raw))
	var log mediaDiagnostic
	cmd.Stdout, cmd.Stderr = &log, &log
	err = cmd.Run()
	// The supervisor's own deadline is shorter than ctx's; a kill here is the backstop.
	if ctx.Err() != nil {
		return fmt.Errorf("the locked box was stopped: %w", ctx.Err())
	}
	if err != nil {
		if text := strings.TrimSpace(log.String()); text != "" {
			return errors.New(text)
		}
		return fmt.Errorf("the locked box ended without a message: %w", err)
	}
	return nil
}

// cardboxRuntimeDir is the user's runtime folder, where the user manager's bus lives. A test that
// points XDG_RUNTIME_DIR elsewhere still reaches the real manager through /run/user.
func cardboxRuntimeDir() string {
	if d := os.Getenv("XDG_RUNTIME_DIR"); d != "" {
		if _, err := os.Stat(filepath.Join(d, "bus")); err == nil {
			return d
		}
	}
	return "/run/user/" + strconv.Itoa(os.Getuid())
}
