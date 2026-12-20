package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// shellDir (RYOKU_SHELL_DIR): run components straight out of a repo checkout
// (qs -p <dir>/quickshell/<name>) instead of an installed config under
// ~/.config. empty in a deployed setup.
var shellDir = os.Getenv("RYOKU_SHELL_DIR")

var frameBarMenuIDs = map[string]bool{
	"theme":     true,
	"wallpaper": true,
	"weather":   true,
}

func menuID(cmd string) (string, bool) {
	fields := strings.Fields(cmd)
	if len(fields) != 2 || fields[0] != "menu" {
		return "", false
	}
	id := fields[1]
	// Strip any "#page" suffix before checking the catalog; the full id
	// (including the suffix) is returned so QML receives the deep-link page.
	baseID := id
	if h := strings.IndexByte(id, '#'); h >= 0 {
		baseID = id[:h]
	}
	if !frameBarMenuIDs[baseID] {
		return "", false
	}
	return id, true
}

// qsSelect: qs config selector for a component. by repo path in dev, by config
// name when deployed. The Hub lives outside the shell's quickshell tree, and
// Card Studio inside the Hub's, where -c cannot reach a nested config.
func qsSelect(name string) []string {
	if name == "studio-classic" {
		return []string{"-p", filepath.Join(qsSelect("studio")[1], "classic.qml")}
	}
	if shellDir != "" {
		switch name {
		case "hub":
			return []string{"-p", filepath.Join(shellDir, "..", "hub", "quickshell")}
		case "studio":
			return []string{"-p", filepath.Join(shellDir, "..", "hub", "quickshell", "studio")}
		}
		return []string{"-p", filepath.Join(shellDir, "quickshell", name)}
	}
	if name == "studio" {
		return []string{"-p", filepath.Join(filepath.Dir(ryokuConfigDir()), "quickshell", "hub", "studio")}
	}
	return []string{"-c", name}
}

// only a shell that is starting or reloading gets retried, a missing target or function never does
func ipcCall(config, target, fn, arg string) string {
	if arg == "" {
		return ipcCallN(config, target, fn)
	}
	return ipcCallN(config, target, fn, arg)
}

// ipcCallN = ipcCall for IpcHandler functions that take more than one arg.
// Empty trailing args still go positionally.
func ipcCallN(config, target, fn string, args ...string) string {
	if _, err := ipcInvoke(config, target, fn, "", args); err != nil {
		return "err qs ipc " + config + "/" + fn + ": " + err.Error()
	}
	return "ok"
}

// shellIpc invokes a "shell" IpcHandler function on the running shell. A
// package var so tests can capture the emitted call in place of a live
// Quickshell.
var shellIpc = func(fn string, args ...string) string {
	return ipcCallN("shell", "shell", fn, args...)
}

// Lock proof is scoped to the selected login1 session and one qylock
// generation. A stale process, marker, or delayed callback from another
// compositor instance can never authorize this session's suspend.
func validSessionID(id string) bool {
	if id == "" {
		return false
	}
	for _, r := range id {
		if (r < 'a' || r > 'z') &&
			(r < 'A' || r > 'Z') &&
			(r < '0' || r > '9') &&
			r != '_' && r != '.' && r != '-' {
			return false
		}
	}
	return true
}

func lockSessionID() string {
	id := os.Getenv("XDG_SESSION_ID")
	if !validSessionID(id) {
		return ""
	}
	return id
}

func lockProofPath(suffix string) string {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = "/tmp"
	}
	return filepath.Join(dir, "qylock."+lockSessionID()+"."+suffix)
}

func lockMarker() string     { return lockProofPath("locked") }
func lockExpected() string   { return lockProofPath("expected") }
func lockProofGuard() string { return lockProofPath("proof.lock") }

func withLockProofGuard(fn func() error) error {
	guard, err := os.OpenFile(lockProofGuard(), os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open qylock proof guard: %w", err)
	}
	defer guard.Close()
	if err := syscall.Flock(int(guard.Fd()), syscall.LOCK_EX); err != nil {
		return fmt.Errorf("lock qylock proof guard: %w", err)
	}
	defer syscall.Flock(int(guard.Fd()), syscall.LOCK_UN) //nolint:errcheck
	return fn()
}

// clearCurrentLockProof shares proof.sh's advisory lock. prepareUnlock calls it
// while holding the suspend transaction mutex, so no suspend request can accept
// the authenticated generation between guard restoration and invalidation.
func clearCurrentLockProof() error {
	return withLockProofGuard(func() error {
		if err := os.Remove(lockMarker()); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("clear qylock proof: %w", err)
		}
		return nil
	})
}

// clearInvalidLockProof rechecks marker, expectation and live owner under the
// same flock used by proof.sh. A recovered client can publish a new proof
// between polling iterations without an old mismatch deleting that new marker.
func clearInvalidLockProof() error {
	return withLockProofGuard(func() error {
		token := readLockProof(lockMarker())
		if token != "" && readLockProof(lockExpected()) == token &&
			qylockProcessMatches(lockSessionID(), token) {
			return nil
		}
		if err := os.Remove(lockMarker()); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("clear invalid qylock proof: %w", err)
		}
		return nil
	})
}

func processEnvironmentValue(data []byte, key string) string {
	prefix := []byte(key + "=")
	for _, field := range bytes.Split(data, []byte{0}) {
		if bytes.HasPrefix(field, prefix) {
			return string(field[len(prefix):])
		}
	}
	return ""
}

func qylockProcessPIDs(session, token string) []int {
	if session == "" {
		return nil
	}
	pattern := lockClientPattern
	if token == "" {
		pattern = lockClientOrWrapperPattern
		if script := os.Getenv("RYOKU_QYLOCK_LOCK_SCRIPT"); script != "" {
			pattern += `|(^| )` + regexp.QuoteMeta(script) + `( |$)`
		}
	}
	var matches []int
	for _, value := range currentUserProcessIDs(pattern) {
		env, err := os.ReadFile(filepath.Join("/proc", value, "environ"))
		if err != nil || processEnvironmentValue(env, "XDG_SESSION_ID") != session {
			continue
		}
		if token != "" && processEnvironmentValue(env, "QYLOCK_PROOF_TOKEN") != token {
			continue
		}
		pid, err := strconv.Atoi(value)
		if err == nil {
			matches = append(matches, pid)
		}
	}
	return matches
}

func qylockProcessMatches(session, token string) bool {
	return len(qylockProcessPIDs(session, token)) != 0
}

func readLockProof(path string) string {
	value, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(value))
}

func currentLockProofValid() bool {
	valid := false
	if err := withLockProofGuard(func() error {
		token := readLockProof(lockMarker())
		valid = token != "" &&
			readLockProof(lockExpected()) == token &&
			qylockProcessMatches(lockSessionID(), token)
		return nil
	}); err != nil {
		return false
	}
	return valid
}

// lockWait bounds an ordinary IPC lock request. Suspend requests pass their
// live logind deadline directly to ensureSessionLocked.
var (
	lockWait           = 3 * time.Second
	lockPoll           = 50 * time.Millisecond
	lockRequestMu      sync.Mutex
	lockProcessRunning = func() bool { return qylockProcessMatches(lockSessionID(), "") }
	lockProcessPID     = func() int {
		pids := qylockProcessPIDs(lockSessionID(), "")
		if len(pids) == 0 {
			return 0
		}
		return pids[0]
	}
	lockProofValid = currentLockProofValid
	lockStarter    = spawnLocker
)

// lockClientPattern matches live and retained-stage qylock clients. Proof
// validation also checks the selected session and generation token through
// /proc.
const lockClientPattern = "quickshell.*(quickshell-lockscreen|qylock-next/lockscreen).*/lock_shell[.]qml"
const lockClientOrWrapperPattern = lockClientPattern + `|(^| )([^ ]*/)?(quickshell-lockscreen|qylock-next/lockscreen)/lock[.]sh( |$)|(^| )([^ ]*/)?ryoku-qylock-lock( |$)`

// lockSession locks the screen with qylock, the in-session lock Ryoku ships.
// The shell has no lock surface of its own.
func lockSession() string {
	if err := ensureSessionLocked(time.Now().Add(lockWait)); err != nil {
		return "err lock: " + err.Error()
	}
	return "ok"
}

// ensureSessionLocked serializes the full launch-to-secure handshake. The
// process-local mutex closes the daemon race; lock.sh's flock closes the same
// race against another launcher process.
func ensureSessionLocked(deadline time.Time) error {
	lockRequestMu.Lock()
	defer lockRequestMu.Unlock()

	if lockSessionID() == "" {
		return fmt.Errorf("cannot identify the graphical login1 session")
	}
	marker := lockMarker()
	running := lockProcessRunning()
	if running && lockProofValid() {
		return nil
	}
	if !deadline.After(time.Now()) {
		return fmt.Errorf("secure lock deadline already expired")
	}
	started := false
	if !running {
		// A marker with no live locker is stale and must not make an unlocked
		// session look secure.
		_ = clearInvalidLockProof()
		if err := lockStarter(0); err != nil {
			return fmt.Errorf("start qylock: %w", err)
		}
		started = true
	}

	for {
		if _, err := os.Stat(marker); err == nil {
			if lockProofValid() {
				return nil
			}
			_ = clearInvalidLockProof()
		}
		if !lockProcessRunning() && !started {
			if err := lockStarter(0); err != nil {
				return fmt.Errorf("restart qylock after pending unlock: %w", err)
			}
			started = true
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return fmt.Errorf("qylock did not confirm compositor security before the deadline")
		}
		pause := lockPoll
		if remaining < pause {
			pause = remaining
		}
		time.Sleep(pause)
	}
}

// spawnLocker starts the long-lived qylock wrapper. The wrapper handles client
// crashes while it lives; the daemon watchdog relaunches this wrapper if the
// whole launcher disappears before an authenticated unlock.
func spawnLocker(_ int) error {
	launcher, err := exec.LookPath("ryoku-qylock-lock")
	if err != nil {
		return err
	}
	// Hold the wrapper until it has left the shell cgroup, before it forks the lock client.
	sh, err := exec.LookPath("sh")
	if err != nil {
		cmd := exec.Command(launcher)
		if err := cmd.Start(); err != nil {
			return err
		}
		go func() { _ = cmd.Wait() }()
		return nil
	}
	gate, release, err := os.Pipe()
	if err != nil {
		return err
	}
	cmd := exec.Command(sh, "-c", lockerGateScript, launcher)
	cmd.ExtraFiles = []*os.File{gate}
	if err := cmd.Start(); err != nil {
		gate.Close()
		release.Close()
		return err
	}
	gate.Close()
	go func() { _ = cmd.Wait() }()
	// The gate opens whatever the move returns: a locker left in the shell's
	// cgroup still locks, it is only exposed to the old failure.
	if err := lockerDetach(cmd.Process.Pid); err != nil {
		lockerDetachFailed(err)
	}
	release.Close()
	return nil
}

// lockerGateScript waits for the gate pipe (fd 3) to close, then drops it and
// becomes the launcher, so the wrapper keeps its own argv and process.
const lockerGateScript = `read -r _ <&3; exec 3<&-; exec "$0" "$@"`

func hostUserServiceActive(unit string) bool {
	return exec.Command("ryoku-host", "svc", "is-active", unit).Run() == nil
}

func stopHostUserService(unit string) error {
	err := exec.Command("ryoku-host", "svc", "stop", unit).Run()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 4 {
		return nil
	}
	return err
}

func stateDir() string {
	if d := os.Getenv("XDG_STATE_HOME"); d != "" {
		return d
	}
	return filepath.Join(os.Getenv("HOME"), ".local", "state")
}
