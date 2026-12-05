package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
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

func toolFullAccess() bool {
	dir, err := os.UserConfigDir()
	if err != nil {
		return false
	}
	f, err := os.Open(filepath.Join(dir, "ryoku", "shell.json"))
	if err != nil {
		return false
	}
	defer f.Close()
	var settings struct {
		Oni struct {
			FullAccess bool `json:"fullAccess"`
		} `json:"oni"`
	}
	return json.NewDecoder(io.LimitReader(f, 1024*1024)).Decode(&settings) == nil && settings.Oni.FullAccess
}

// authorizeToolExec fails closed unless the current desktop session explicitly
// approves this exact argv. Closing the socket also abandons a pending prompt.
func authorizeToolExec(ctx context.Context, program string, args []string) error {
	argv := make([]string, 0, 1+len(args))
	argv = append(argv, program)
	argv = append(argv, args...)
	result, err := shellBusCall(ctx, "oni-exec", "oni.machine.authorize", struct {
		Argv []string `json:"argv"`
	}{argv})
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("execution approval unavailable or denied; open an Oni assistant session: %w", err)
	}
	var approval struct {
		Allowed bool `json:"allowed"`
	}
	if json.Unmarshal(result, &approval) != nil || !approval.Allowed {
		return errors.New("execution approval unavailable or denied; open an Oni assistant session")
	}
	return ctx.Err()
}

func toolExec(ctx context.Context, program string, args []string) (any, error) {
	if program == "" {
		return nil, errors.New("usage: exec <program> [args...]")
	}
	if !toolFullAccess() {
		if err := authorizeToolExec(ctx, program, args); err != nil {
			return nil, err
		}
	}
	cmd := exec.CommandContext(ctx, program, args...)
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
		return appProcessIdentity{}, errors.New("invalid desktop Exec")
	}
	if started {
		words = append(words, word.String())
	}
	if len(words) == 0 || strings.Contains(words[0], "%") {
		return appProcessIdentity{}, errors.New("desktop entry has no identifiable executable")
	}
	base := filepath.Base(words[0])
	switch base {
	case "sh", "bash", "dash", "zsh", "env", "flatpak", "snap", "gio", "gtk-launch":
		return appProcessIdentity{}, fmt.Errorf("desktop launcher %q cannot identify an application process safely", base)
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
			return appProcessIdentity{}, errors.New("desktop Exec has arguments after field codes")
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

func closeToolApp(ctx context.Context, requested string) (any, error) {
	var matches []toolApp
	stopped, err := scanToolApps(ctx, func(app toolApp) bool {
		if strings.EqualFold(app.Name, requested) || app.ID == requested || strings.TrimSuffix(app.ID, ".desktop") == requested {
			matches = append(matches, app)
		}
		return true
	})
	if err != nil {
		return nil, err
	}
	if stopped {
		return nil, errors.New("application scan limit exceeded")
	}
	if len(matches) == 0 {
		return nil, fmt.Errorf("application %q not found", requested)
	}
	if len(matches) != 1 {
		return nil, fmt.Errorf("application %q is ambiguous; specify a desktop ID", requested)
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
	var conflict string
	stopped, err = scanToolApps(ctx, func(other toolApp) bool {
		if other.ID != app.ID {
			if otherIdentity, e := appIdentity(other.command); e == nil && identityOverlaps(identity, otherIdentity) {
				conflict = other.ID
				return false
			}
		}
		return true
	})
	if err != nil {
		return nil, err
	}
	if conflict != "" {
		return nil, fmt.Errorf("application process identity is ambiguous with %q", conflict)
	}
	if stopped {
		return nil, errors.New("application scan limit exceeded")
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
		if !match {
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
		return nil, fmt.Errorf("application %q has no running process", id)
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
