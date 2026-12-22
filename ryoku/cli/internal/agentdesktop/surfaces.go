package agentdesktop

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var errSecure = errors.New("a password prompt, a question or a panel of the desktop itself (launcher, sidebar, clipboard) or the lock screen is open, so nothing can be typed or clicked. The owner has to answer or close it themselves. Ask them to, then continue")

// secureOpen reports whether a password or a question of Ryoku's own is up. The
// shell writes a file for each (shell/ipc/secure.go) and the lock screen has
// its proof files; the focused window says nothing, a layer takes the keys.
func secureOpen() bool {
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if runtime == "" {
		return false
	}
	marks, _ := filepath.Glob(filepath.Join(runtime, "ryoku-agent", "secure-*"))
	for _, mark := range marks {
		body, err := os.ReadFile(mark)
		if os.IsNotExist(err) {
			continue
		}
		pid, bad := strconv.Atoi(strings.TrimSpace(string(body)))
		// one left by a shell that died counts for nothing; one that cannot
		// be read, or is still being written, counts
		if err != nil || bad != nil || pid <= 0 || syscall.Kill(pid, 0) != syscall.ESRCH {
			return true
		}
	}
	locks, _ := filepath.Glob(filepath.Join(runtime, "qylock.*.expected"))
	for _, lock := range locks {
		info, err := os.Stat(lock)
		if err != nil {
			continue
		}
		body, err := os.ReadFile(lock)
		if err != nil || time.Since(info.ModTime()) < 10*time.Second || lockerAlive(strings.TrimSpace(string(body))) {
			return true
		}
	}
	return lockerRuns()
}

// lockers are the lock screens an owner may use instead of Ryoku's.
var lockers = map[string]bool{"hyprlock": true, "swaylock": true, "gtklock": true, "waylock": true, "qylock": true}

var lockSeen struct {
	sync.Mutex
	at   time.Time
	runs bool
}

// lockerRuns looks through the processes at most twice a second.
func lockerRuns() bool {
	lockSeen.Lock()
	defer lockSeen.Unlock()
	if time.Since(lockSeen.at) < 500*time.Millisecond {
		return lockSeen.runs
	}
	lockSeen.runs = false
	names, _ := filepath.Glob(procDir + "/[0-9]*/comm")
	for _, name := range names {
		if body, err := os.ReadFile(name); err == nil && lockers[strings.TrimSpace(string(body))] {
			lockSeen.runs = true
			break
		}
	}
	lockSeen.at = time.Now()
	return lockSeen.runs
}

// procDir is where the processes are; tests swap it.
var procDir = "/proc"

// lockerAlive looks for the lock screen started with this token.
func lockerAlive(token string) bool {
	if token == "" {
		return false
	}
	want := []byte("QYLOCK_PROOF_TOKEN=" + token + "\x00")
	envs, _ := filepath.Glob("/proc/[0-9]*/environ")
	for _, env := range envs {
		if body, err := os.ReadFile(env); err == nil && bytes.Contains(body, want) {
			return true
		}
	}
	return false
}
