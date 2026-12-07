package tools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unsafe"
)

const toolOutputLimit = 16 << 10

type toolExecResult struct {
	Stdout          string `json:"stdout"`
	Stderr          string `json:"stderr"`
	ExitCode        int    `json:"exit_code"`
	StdoutTruncated bool   `json:"stdout_truncated"`
	StderrTruncated bool   `json:"stderr_truncated"`
}

type limitedToolOutput struct {
	buf       bytes.Buffer
	truncated bool
}

func (w *limitedToolOutput) Write(p []byte) (int, error) {
	n := len(p)
	remaining := toolOutputLimit - w.buf.Len()
	if remaining < len(p) {
		w.truncated = true
		p = p[:remaining]
	}
	_, _ = w.buf.Write(p)
	return n, nil
}

// toolExec runs an approved program as the user, outside any shield, in the
// caller's working directory, or in the daemon's when the caller gave none,
// with credentials kept out of its environment. It runs in its own process
// group, which cancellation kills whole.
func toolExec(ctx context.Context, program string, args []string, cwd string) (any, error) {
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Dir = cwd
	cmd.Env = childEnv()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second
	var stdout, stderr limitedToolOutput
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	result := toolExecResult{Stdout: stdout.buf.String(), Stderr: stderr.buf.String(), StdoutTruncated: stdout.truncated, StderrTruncated: stderr.truncated}
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return nil, fmt.Errorf("execute %q: %w", program, err)
		}
		result.ExitCode = exit.ExitCode()
	}
	return result, nil
}

type appProcessIdentity struct {
	executable  string
	args        []string
	desktopPath string
	// narrower are the fixed arguments of other entries that run the same
	// program with more arguments; a process that carries them is theirs.
	narrower [][]string
}

// Parse the desktop Exec grammar without invoking a shell. Field codes can only
// appear after the fixed identity arguments; unsupported launchers fail closed.
func appIdentity(command string) (appProcessIdentity, error) {
	var words []string
	var word strings.Builder
	quoted, escaped, started := false, false, false
	for _, r := range command {
		if escaped {
			word.WriteRune(r)
			escaped = false
			started = true
			continue
		}
		if r == '\\' {
			escaped = true
			started = true
			continue
		}
		if r == '"' {
			quoted = !quoted
			started = true
			continue
		}
		if unicode.IsSpace(r) && !quoted {
			if started {
				words = append(words, word.String())
				word.Reset()
				started = false
			}
			continue
		}
		word.WriteRune(r)
		started = true
	}
	if escaped || quoted {
		return appProcessIdentity{}, invalid("invalid desktop Exec")
	}
	if started {
		words = append(words, word.String())
	}
	if len(words) == 0 || strings.Contains(words[0], "%") {
		return appProcessIdentity{}, invalid("desktop entry has no identifiable executable")
	}
	base := filepath.Base(words[0])
	switch base {
	case "sh", "bash", "dash", "zsh", "env", "flatpak", "snap", "gio", "gtk-launch":
		return appProcessIdentity{}, invalid(fmt.Sprintf("desktop launcher %q cannot identify an application process safely", base))
	}
	path, err := exec.LookPath(words[0])
	if err != nil {
		return appProcessIdentity{}, fmt.Errorf("desktop executable: %w", err)
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return appProcessIdentity{}, fmt.Errorf("desktop executable: %w", err)
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return appProcessIdentity{}, err
	}
	identity := appProcessIdentity{executable: path}
	field := false
	for _, arg := range words[1:] {
		if strings.Contains(arg, "%") {
			field = true
			continue
		}
		if field {
			return appProcessIdentity{}, invalid("desktop Exec has arguments after field codes")
		}
		identity.args = append(identity.args, arg)
	}
	return identity, nil
}

func identityOverlaps(a, b appProcessIdentity) bool {
	if a.executable != b.executable {
		return false
	}
	for i := 0; i < len(a.args) && i < len(b.args); i++ {
		if a.args[i] != b.args[i] {
			return false
		}
	}
	return true
}

// hasArgs reports whether argv, without the program, starts with any of the
// argument lists.
func hasArgs(argv []string, lists [][]string) bool {
	for _, list := range lists {
		if len(argv) >= len(list) && slices.Equal(argv[:len(list)], list) {
			return true
		}
	}
	return false
}

func closeToolApp(ctx context.Context, requested string, hidden []string) (any, error) {
	var matches []toolApp
	stopped, err := scanToolApps(ctx, hidden, func(app toolApp) bool {
		if strings.EqualFold(app.Name, requested) || app.ID == requested || strings.TrimSuffix(app.ID, ".desktop") == requested {
			matches = append(matches, app)
		}
		return true
	})
	if err != nil {
		return nil, err
	}
	if stopped {
		return nil, tooLarge("application scan limit exceeded")
	}
	if len(matches) == 0 {
		return nil, notFound(fmt.Sprintf("application %q not found", requested))
	}
	if len(matches) != 1 {
		return nil, invalid(fmt.Sprintf("application %q is ambiguous; specify a desktop ID", requested))
	}
	app := matches[0]
	identity, err := appIdentity(app.command)
	if err != nil {
		return nil, err
	}
	identity.desktopPath, err = filepath.EvalSymlinks(app.path)
	if err != nil {
		return nil, fmt.Errorf("desktop entry: %w", err)
	}
	// The overlap check sees every entry, hidden ones included, so a hidden
	// application can never be mistaken for this one; its name stays out of
	// the error. An entry that runs the same program with more fixed
	// arguments (thunar and thunar --bulk-rename) owns the processes that
	// carry them, and one with fewer is the less specific of the two; only an
	// entry with the very same command line cannot be told apart.
	var conflict string
	stopped, err = scanToolApps(ctx, nil, func(other toolApp) bool {
		if other.ID == app.ID {
			return true
		}
		otherIdentity, e := appIdentity(other.command)
		if e != nil || !identityOverlaps(identity, otherIdentity) {
			return true
		}
		switch {
		case len(otherIdentity.args) > len(identity.args):
			identity.narrower = append(identity.narrower, otherIdentity.args)
		case len(otherIdentity.args) == len(identity.args):
			conflict = other.ID
			if underHidden(other.path, hidden) {
				conflict = "another application"
			}
			return false
		}
		return true
	})
	if err != nil {
		return nil, err
	}
	if conflict != "" {
		return nil, invalid(fmt.Sprintf("application process identity is ambiguous with %q", conflict))
	}
	if stopped {
		return nil, tooLarge("application scan limit exceeded")
	}
	return stopAppProcesses(ctx, app.ID, identity)
}

// pidfds pin process identity between inspection and signal delivery, avoiding
// PID reuse races. Unsupported kernels fail closed instead of using kill(pid).
func stopAppProcesses(ctx context.Context, id string, identity appProcessIdentity) (any, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	type pinned struct{ pid, fd int }
	var targets []pinned
	defer func() {
		for _, target := range targets {
			_ = syscall.Close(target.fd)
		}
	}()
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		pid, e := strconv.Atoi(entry.Name())
		if e != nil || pid <= 0 || pid == os.Getpid() {
			continue
		}
		proc := filepath.Join("/proc", entry.Name())
		info, e := os.Stat(proc)
		if e != nil {
			continue
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || stat.Uid != uint32(os.Geteuid()) {
			continue
		}
		fd, _, errno := syscall.Syscall(434, uintptr(pid), 0, 0) // pidfd_open
		if errno != 0 {
			if errno == syscall.ESRCH {
				continue
			}
			return nil, fmt.Errorf("pin process %d: %w", pid, errno)
		}
		exe, e := os.Readlink(filepath.Join(proc, "exe"))
		if e != nil || exe != identity.executable {
			syscall.Close(int(fd))
			continue
		}
		cmdline, e := os.ReadFile(filepath.Join(proc, "cmdline"))
		if e != nil {
			syscall.Close(int(fd))
			return nil, fmt.Errorf("inspect process %d: %w", pid, e)
		}
		argv := strings.Split(strings.TrimSuffix(string(cmdline), "\x00"), "\x00")
		match := len(argv) >= 1+len(identity.args)
		for i, arg := range identity.args {
			if !match || argv[i+1] != arg {
				match = false
				break
			}
		}
		if !match || hasArgs(argv[1:], identity.narrower) {
			syscall.Close(int(fd))
			continue
		}
		env, e := os.ReadFile(filepath.Join(proc, "environ"))
		if e != nil {
			syscall.Close(int(fd))
			return nil, fmt.Errorf("inspect process %d environment: %w", pid, e)
		}
		// A matching executable is sufficient when launchers provide no
		// attribution. Explicit attribution to another desktop entry is not.
		conflicting := false
		for _, item := range strings.Split(string(env), "\x00") {
			key, value, ok := strings.Cut(item, "=")
			if ok && (key == "GIO_LAUNCHED_DESKTOP_FILE" || key == "BAMF_DESKTOP_FILE_HINT") && value != "" {
				resolved, e := filepath.EvalSymlinks(value)
				if e != nil || resolved != identity.desktopPath {
					conflicting = true
				}
			}
		}
		if conflicting {
			syscall.Close(int(fd))
			continue
		}
		targets = append(targets, pinned{pid, int(fd)})
	}
	if len(targets) == 0 {
		return nil, notFound(fmt.Sprintf("application %q has no running process", id))
	}
	var signaled []int
	var failures []string
	for _, target := range targets {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("close cancelled after signaling %v: %w", signaled, err)
		}
		_, _, errno := syscall.Syscall6(424, uintptr(target.fd), uintptr(syscall.SIGTERM), 0, 0, 0, 0) // pidfd_send_signal
		if errno != 0 {
			failures = append(failures, fmt.Sprintf("%d: %v", target.pid, errno))
			continue
		}
		signaled = append(signaled, target.pid)
	}
	if len(failures) != 0 {
		return nil, fmt.Errorf("signaled %v; failed to signal %s", signaled, strings.Join(failures, ", "))
	}
	// A sent signal is not proof of exit. Poll the pinned processes briefly;
	// do not escalate if an application elects to keep running.
	type pollFD struct {
		FD              int32
		Events, Revents int16
	}
	fds := make([]pollFD, len(targets))
	for i, target := range targets {
		fds[i] = pollFD{FD: int32(target.fd), Events: 1}
	}
	deadline := time.Now().Add(time.Second)
	exited := make([]bool, len(targets))
	for {
		timeout := syscall.Timespec{}
		_, _, errno := syscall.Syscall6(syscall.SYS_PPOLL, uintptr(unsafe.Pointer(&fds[0])), uintptr(len(fds)), uintptr(unsafe.Pointer(&timeout)), 0, 0, 0)
		if errno != 0 && errno != syscall.EINTR {
			return nil, fmt.Errorf("signaled %v; checking exit: %w", signaled, errno)
		}
		allExited := true
		for i := range fds {
			if fds[i].Revents&1 != 0 {
				exited[i] = true
			}
			if !exited[i] {
				allExited = false
			}
		}
		if allExited || time.Now().After(deadline) {
			break
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("close cancelled after signaling %v: %w", signaled, ctx.Err())
		case <-time.After(25 * time.Millisecond):
		}
	}
	exitedPIDs, runningPIDs := []int{}, []int{}
	for i, target := range targets {
		if exited[i] {
			exitedPIDs = append(exitedPIDs, target.pid)
		} else {
			runningPIDs = append(runningPIDs, target.pid)
		}
	}
	return map[string]any{"desktop_id": id, "signaled_pids": signaled, "exited_pids": exitedPIDs, "still_running_pids": runningPIDs, "signal": "SIGTERM"}, nil
}
